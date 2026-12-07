package main

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"time"

	"github.com/mathieumaf/swisscoverage/backend/internal/archive"
	"github.com/mathieumaf/swisscoverage/backend/internal/ofcom"
)

// How ingest decides which of the antenna database's files to load, in which
// order, and which to refuse (decision 45). Everything here reads only the
// index, what is loaded and the counts it is given: no network, no database,
// no clock of its own.

// loadedCellFile is an operator's file the database holds.
type loadedCellFile struct {
	// Operator is "swisscom", "sunrise" or "salt".
	Operator string
	// State and Received are the file's state date and the day it was
	// received, at midnight UTC, as they were when it was loaded.
	State, Received time.Time
	// SHA256 is the checksum of the archived copy that was loaded.
	SHA256 string
}

// cellFilePlan is what ingest does with the index's workbooks.
type cellFilePlan struct {
	// Load lists the files to load, by operator, then state date, then day
	// received: an operator's latest comes last.
	Load []plannedCellFile
	// Refused lists what stops a file, in the order of the index. A file
	// refused is not loaded, the others are, and then ingest fails.
	Refused []cellFileRefusal
}

// plannedCellFile is a file to load.
type plannedCellFile struct {
	// File is the line of the index to download: the first that lists the
	// file, so its day received is the earliest of the lines that do.
	File archive.DeliveryFile
	// Baseline is the line whose rows the file's are compared with, or nil
	// when the file has none.
	Baseline *archive.DeliveryFile
}

// cellFileRefusal is a file the plan refuses, and why.
type cellFileRefusal struct {
	// File is the line the reason names first.
	File archive.DeliveryFile
	// Reason is a sentence fit for the import's error message.
	Reason string
}

// planCellFiles decides, from the index and the files loaded, which
// workbooks to load, in which order, and which to refuse. The workbooks to
// refuse depend on the index and now only, so a rebuild decides the same,
// whatever was loaded before. It fails when the database holds a file the
// index no longer lists as it was loaded: then only loading the archive into
// an empty database makes them agree again.
func planCellFiles(index []archive.DeliveryFile, loaded []loadedCellFile, now time.Time) (cellFilePlan, error) {
	lines := archive.Workbooks(index)
	analysis := analyseCellLines(lines)

	var refused []refusalAt
	refusedFile := make([]bool, len(lines))
	for _, conflict := range analysis.conflicts {
		refused = append(refused, refusalAt{conflict.first, cellFileRefusal{lines[conflict.first], conflict.reason}})
		refusedFile[analysis.file[conflict.first]] = true
		refusedFile[analysis.file[conflict.second]] = true
	}
	for line, file := range lines {
		if analysis.file[line] != line {
			continue
		}
		if reason := checkCellFileDates(file, now); reason != "" {
			refused = append(refused, refusalAt{line, cellFileRefusal{file, reason}})
			refusedFile[line] = true
		}
	}
	slices.SortStableFunc(refused, func(a, b refusalAt) int { return cmp.Compare(a.line, b.line) })

	isLoaded, err := matchLoadedCellFiles(lines, analysis, loaded)
	if err != nil {
		return cellFilePlan{}, err
	}

	var plan cellFilePlan
	for line, file := range lines {
		if analysis.file[line] != line || refusedFile[line] || isLoaded[line] {
			continue
		}
		plan.Load = append(plan.Load, plannedCellFile{File: file, Baseline: cellFileBaseline(lines, line)})
	}
	slices.SortFunc(plan.Load, func(a, b plannedCellFile) int {
		return cmp.Or(
			cmp.Compare(a.File.Operator, b.File.Operator),
			compareCellFiles(a.File, b.File),
			cmp.Compare(a.File.Release, b.File.Release),
		)
	})
	for _, refusal := range refused {
		plan.Refused = append(plan.Refused, refusal.refusal)
	}
	return plan, nil
}

type refusalAt struct {
	line    int
	refusal cellFileRefusal
}

// cellLines is what the lines of an index, or of its beginning, say once the
// same file sent again is settled.
type cellLines struct {
	// file gives, for each line, the first line that lists the same file:
	// same operator and state, and a SHA-256 in common, of the archived copy
	// or of the file as sent. The index lists files by the day they arrived,
	// so the first is received on the earliest of their days.
	file []int
	// conflicts are between files, each named by one of its lines.
	conflicts []cellConflict
	// inConflict tells, for each line, whether its file is in a conflict.
	inConflict []bool
}

type cellConflict struct {
	first, second int
	reason        string
}

func analyseCellLines(lines []archive.DeliveryFile) cellLines {
	analysis := cellLines{file: make([]int, len(lines)), inConflict: make([]bool, len(lines))}
	for line := range lines {
		analysis.file[line] = line
	}
	// The lines that are one file. The first line of a file is the smallest,
	// so that following file twice always reaches it.
	var root func(int) int
	root = func(line int) int {
		if analysis.file[line] == line {
			return line
		}
		return root(analysis.file[line])
	}
	for second := range lines {
		for first := range second {
			if sameSeries(lines[first], lines[second]) && sharedSHA256(lines[first], lines[second]) != "" {
				a, b := root(first), root(second)
				analysis.file[max(a, b)] = min(a, b)
			}
		}
	}
	for line := range lines {
		analysis.file[line] = root(line)
	}

	seen := map[[2]int]bool{}
	conflict := func(first, second int, reason string) {
		files := [2]int{min(analysis.file[first], analysis.file[second]), max(analysis.file[first], analysis.file[second])}
		if seen[files] {
			return
		}
		seen[files] = true
		analysis.conflicts = append(analysis.conflicts, cellConflict{first, second, reason})
	}
	for second, b := range lines {
		for first := range second {
			a := lines[first]
			switch {
			case analysis.file[first] == analysis.file[second]:
				// One file.
			case sameSeries(a, b):
				// Two files of one state, both first of their file, received
				// the same day.
				if analysis.file[first] == first && analysis.file[second] == second && a.Received.Equal(b.Received) {
					conflict(first, second, fmt.Sprintf("%s and %s are two files of %s's state of %s, "+
						"both received on %s: neither is loaded until the index keeps one",
						describeLine(a), describeLine(b), a.Operator, day(a.State), day(a.Received)))
				}
			default:
				if sum := sharedSHA256(a, b); sum != "" {
					conflict(first, second, fmt.Sprintf("%s and %s have the same SHA-256, %s, for two "+
						"operators or states: neither is loaded until the index keeps one",
						describeLine(a), describeLine(b), sum))
				}
			}
		}
	}
	for _, c := range analysis.conflicts {
		for line := range lines {
			if analysis.file[line] == analysis.file[c.first] || analysis.file[line] == analysis.file[c.second] {
				analysis.inConflict[line] = true
			}
		}
	}
	return analysis
}

// sameSeries tells whether two lines are of one operator and state.
func sameSeries(a, b archive.DeliveryFile) bool {
	return a.Operator == b.Operator && a.State.Equal(b.State)
}

// sharedSHA256 returns a checksum two lines have in common, of the archived
// copy or of the file as sent, or "" when they have none.
func sharedSHA256(a, b archive.DeliveryFile) string {
	for _, sum := range []string{a.SHA256, a.Original.SHA256} {
		if sum == b.SHA256 || sum == b.Original.SHA256 {
			return sum
		}
	}
	return ""
}

// compareCellFiles orders two files of one operator: by state date, then
// day received. The latest is the greatest.
func compareCellFiles(a, b archive.DeliveryFile) int {
	return cmp.Or(a.State.Compare(b.State), a.Received.Compare(b.Received))
}

// checkCellFileDates returns why a file's dates refuse it, or "": a state
// date after the day received, or a day received more than a day ahead of
// now.
func checkCellFileDates(file archive.DeliveryFile, now time.Time) string {
	switch {
	case file.State.After(file.Received):
		return fmt.Sprintf("%s describes the state of %s, after the day it was received, %s",
			describeLine(file), day(file.State), day(file.Received))
	case file.Received.After(now.Add(clockMargin)):
		return fmt.Sprintf("%s was received on %s, more than a day ahead of this machine's clock",
			describeLine(file), day(file.Received))
	}
	return ""
}

// matchLoadedCellFiles tells, for each first line of a file, whether the
// database holds that file. It fails when the database holds a file the index
// does not list, holds it as received another day, or holds it twice.
func matchLoadedCellFiles(
	lines []archive.DeliveryFile, analysis cellLines, loaded []loadedCellFile,
) ([]bool, error) {
	isLoaded := make([]bool, len(lines))
	for _, held := range loaded {
		match := -1
		for line, file := range lines {
			if file.Operator == held.Operator && file.State.Equal(held.State) && file.SHA256 == held.SHA256 {
				match = analysis.file[line]
				break
			}
		}
		heldName := fmt.Sprintf("%s's file of state %s with SHA-256 %s", held.Operator, day(held.State), held.SHA256)
		switch {
		case match < 0:
			return nil, fmt.Errorf("the database holds %s, and the archive's index does not list it: "+
				"load the archive into an empty database", heldName)
		case !lines[match].Received.Equal(held.Received):
			return nil, fmt.Errorf("the database holds %s as received on %s, and the archive's index "+
				"says %s: load the archive into an empty database",
				heldName, day(held.Received), day(lines[match].Received))
		case isLoaded[match]:
			return nil, fmt.Errorf("the database holds %s twice: load the archive into an empty database",
				describeLine(lines[match]))
		}
		isLoaded[match] = true
	}
	return isLoaded, nil
}

// cellFileBaseline returns the line whose rows a file's are compared with:
// among the lines above it, those of its operator not in conflict with
// another line above it, that come before it by state date, then day
// received, the latest. It reads only the lines above, so a line added at
// the end of the index never changes it.
func cellFileBaseline(lines []archive.DeliveryFile, line int) *archive.DeliveryFile {
	file := lines[line]
	above := analyseCellLines(lines[:line])
	var baseline *archive.DeliveryFile
	for candidate := range line {
		// The first line of each file: its day received is the file's.
		if above.file[candidate] != candidate || above.inConflict[candidate] {
			continue
		}
		other := lines[candidate]
		if other.Operator != file.Operator || compareCellFiles(other, file) >= 0 {
			continue
		}
		if baseline == nil || compareCellFiles(other, *baseline) > 0 {
			baseline = &lines[candidate]
		}
	}
	return baseline
}

// cellFileCounts is what the parser made of a workbook, counted.
type cellFileCounts struct {
	// Rows is the parser's rows, the ones left out for their position
	// included.
	Rows int
	// Cells is the number of cells the parser returns.
	Cells int
	// Operators counts the cells by the known operator column G names.
	Operators map[ofcom.Operator]int
}

// countCellFile counts what the parser made of a workbook.
func countCellFile(parsed ofcom.AntennaDatabase) cellFileCounts {
	counts := cellFileCounts{Rows: parsed.Rows, Cells: len(parsed.Cells), Operators: map[ofcom.Operator]int{}}
	for _, cell := range parsed.Cells {
		if cell.Operator != nil {
			counts.Operators[*cell.Operator]++
		}
	}
	return counts
}

// checkParsedCellFile checks a planned file once parsed, and returns why it
// is refused, or nil: its rows must be the index's; no cell may name another
// known operator than the file's; and, unless allowDrop lists its SHA-256,
// its rows must be at least half its baseline's, and its cells at least half
// its rows.
func checkParsedCellFile(planned plannedCellFile, counts cellFileCounts, allowDrop []string) error {
	file := planned.File
	if counts.Rows != file.Rows {
		return fmt.Errorf("%s has %d rows, and the index says %d", describeLine(file), counts.Rows, file.Rows)
	}
	for _, operator := range slices.Sorted(maps.Keys(counts.Operators)) {
		if string(operator) != file.Operator && counts.Operators[operator] > 0 {
			return fmt.Errorf("%s is %s's file, and %d of its cells name %s in column G",
				describeLine(file), file.Operator, counts.Operators[operator], operator)
		}
	}
	if slices.Contains(allowDrop, file.SHA256) {
		return nil
	}
	if baseline := planned.Baseline; baseline != nil && 2*counts.Rows < baseline.Rows {
		return fmt.Errorf("%s has %d rows, less than half the %d of %s: check the file, then run again "+
			"with -allow-drop %s to load it", describeLine(file), counts.Rows, baseline.Rows,
			describeLine(*baseline), file.SHA256)
	}
	if 2*counts.Cells < counts.Rows {
		return fmt.Errorf("%s has %d cells for %d rows, less than half: check the file, then run again "+
			"with -allow-drop %s to load it", describeLine(file), counts.Cells, counts.Rows, file.SHA256)
	}
	return nil
}

// describeLine names a line of the index: its release, then its file.
func describeLine(file archive.DeliveryFile) string {
	return file.Release + "/" + file.File
}

// day writes a day as YYYY-MM-DD.
func day(value time.Time) string {
	return value.Format(time.DateOnly)
}
