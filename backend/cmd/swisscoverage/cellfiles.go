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
	// One pass: before each line is added, the analysis describes the lines
	// above it, which is all its baseline reads.
	analysis := newCellLines(lines)
	baselines := make([]*archive.DeliveryFile, len(lines))
	for line := range lines {
		baselines[line] = analysis.baseline(line)
		analysis.add(line)
	}

	var refused []refusalAt
	refusedFile := make([]bool, len(lines))
	for _, conflict := range analysis.conflicts() {
		refused = append(refused, refusalAt{conflict.first, cellFileRefusal{lines[conflict.first], conflict.reason}})
		refusedFile[analysis.file(conflict.first)] = true
		refusedFile[analysis.file(conflict.second)] = true
	}
	for line, file := range lines {
		if analysis.file(line) != line {
			continue
		}
		if reason := checkCellFileDates(file, now); reason != "" {
			refused = append(refused, refusalAt{line, cellFileRefusal{file, reason}})
			refusedFile[line] = true
		}
	}
	slices.SortFunc(refused, func(a, b refusalAt) int {
		return cmp.Or(cmp.Compare(a.line, b.line), cmp.Compare(a.refusal.Reason, b.refusal.Reason))
	})

	isLoaded, err := matchLoadedCellFiles(lines, analysis, loaded)
	if err != nil {
		return cellFilePlan{}, err
	}

	var plan cellFilePlan
	for line, file := range lines {
		if analysis.file(line) != line || refusedFile[line] || isLoaded[line] {
			continue
		}
		plan.Load = append(plan.Load, plannedCellFile{File: file, Baseline: baselines[line]})
	}
	slices.SortFunc(plan.Load, func(a, b plannedCellFile) int {
		return cmp.Or(cmp.Compare(a.File.Operator, b.File.Operator), compareCellFiles(a.File, b.File))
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

// cellLines settles, line after line, what the workbook lines of an index
// say: which lines are one file, and which files are in conflict. Once the
// lines above one are added, it describes them as if they were the whole
// index.
type cellLines struct {
	lines []archive.DeliveryFile
	// parent leads each line added to the first line that lists the same
	// file: same operator and state, and a SHA-256 in common, of the archived
	// copy or of the file as sent. The index lists files by the day they
	// arrived, so the first is received on the earliest of their days.
	parent []int
	// bySum lists the lines added, by each of their checksums.
	bySum map[string][]int
	// sharesSum tells, by first line, whether a file has a checksum in common
	// with a file of another operator or state. Such files never become one,
	// so it stays true. sumConflicts names each such file at least once,
	// with at most one conflict per checksum of each line.
	sharesSum    []bool
	sumConflicts []cellConflict
	// firsts lists the first lines of the files added, by operator, state
	// and day received: two or more are in conflict.
	firsts map[seriesDay]map[int]bool
}

type seriesDay struct{ operator, state, received string }

type cellConflict struct {
	first, second int
	reason        string
}

func newCellLines(lines []archive.DeliveryFile) *cellLines {
	analysis := &cellLines{
		lines:     lines,
		parent:    make([]int, len(lines)),
		bySum:     map[string][]int{},
		sharesSum: make([]bool, len(lines)),
		firsts:    map[seriesDay]map[int]bool{},
	}
	for line := range lines {
		analysis.parent[line] = line
	}
	return analysis
}

// file returns the first line of a line's file.
func (c *cellLines) file(line int) int {
	for c.parent[line] != line {
		c.parent[line] = c.parent[c.parent[line]]
		line = c.parent[line]
	}
	return line
}

func (c *cellLines) key(line int) seriesDay {
	file := c.lines[line]
	return seriesDay{file.Operator, day(file.State), day(file.Received)}
}

// add takes in the next line of the index.
func (c *cellLines) add(line int) {
	file := c.lines[line]
	if c.firsts[c.key(line)] == nil {
		c.firsts[c.key(line)] = map[int]bool{}
	}
	c.firsts[c.key(line)][line] = true
	sums := []string{file.SHA256}
	if file.Original.SHA256 != file.SHA256 {
		sums = append(sums, file.Original.SHA256)
	}
	for _, sum := range sums {
		named := false
		for _, other := range c.bySum[sum] {
			if sameSeries(c.lines[other], file) {
				c.join(other, line)
				continue
			}
			c.sharesSum[c.file(other)] = true
			c.sharesSum[c.file(line)] = true
			if !named {
				named = true
				c.sumConflicts = append(c.sumConflicts, cellConflict{other, line, fmt.Sprintf(
					"%s and %s have the same SHA-256, %s, for two operators or states: "+
						"until the index keeps one, neither is loaded, unless it already is",
					describeLine(c.lines[other]), describeLine(file), sum)})
			}
		}
		c.bySum[sum] = append(c.bySum[sum], line)
	}
}

// join makes two lines one file, whose first line is the smaller.
func (c *cellLines) join(a, b int) {
	a, b = c.file(a), c.file(b)
	if a == b {
		return
	}
	first, other := min(a, b), max(a, b)
	c.parent[other] = first
	c.sharesSum[first] = c.sharesSum[first] || c.sharesSum[other]
	delete(c.firsts[c.key(other)], other)
}

// inConflict tells whether the file of a line added is in a conflict.
func (c *cellLines) inConflict(line int) bool {
	first := c.file(line)
	return c.sharesSum[first] || len(c.firsts[c.key(first)]) > 1
}

// conflicts returns the conflicts between the files added, each naming two
// of their lines: every file in a conflict is named at least once, and each
// pair of files once.
func (c *cellLines) conflicts() []cellConflict {
	var conflicts []cellConflict
	named := map[[2]int]bool{}
	for _, conflict := range c.sumConflicts {
		a, b := c.file(conflict.first), c.file(conflict.second)
		pair := [2]int{min(a, b), max(a, b)}
		if !named[pair] {
			named[pair] = true
			conflicts = append(conflicts, conflict)
		}
	}
	for _, firsts := range c.firsts {
		if len(firsts) < 2 {
			continue
		}
		sorted := slices.Sorted(maps.Keys(firsts))
		a := c.lines[sorted[0]]
		for _, second := range sorted[1:] {
			b := c.lines[second]
			conflicts = append(conflicts, cellConflict{sorted[0], second, fmt.Sprintf(
				"%s (SHA-256 %s) and %s (SHA-256 %s) are two files of %s's state of %s, both received on %s: "+
					"until the index keeps one, neither is loaded, unless it already is",
				describeLine(a), a.SHA256, describeLine(b), b.SHA256, a.Operator, day(a.State), day(a.Received))})
		}
	}
	return conflicts
}

// baseline returns the line whose rows a line's file are compared with,
// once the lines above it, and only those, are added: among them, those of
// its operator not in conflict with another, that come before it by state
// date, then day received, the latest. A line added at the end of the index
// never changes it.
func (c *cellLines) baseline(line int) *archive.DeliveryFile {
	file := c.lines[line]
	var baseline *archive.DeliveryFile
	for candidate := range line {
		// The first line of each file: its day received is the file's.
		other := c.lines[candidate]
		if other.Operator != file.Operator || c.file(candidate) != candidate || c.inConflict(candidate) ||
			compareCellFiles(other, file) >= 0 {
			continue
		}
		if baseline == nil || compareCellFiles(other, *baseline) > 0 {
			baseline = &c.lines[candidate]
		}
	}
	return baseline
}

// sameSeries tells whether two lines are of one operator and state.
func sameSeries(a, b archive.DeliveryFile) bool {
	return a.Operator == b.Operator && a.State.Equal(b.State)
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
	lines []archive.DeliveryFile, analysis *cellLines, loaded []loadedCellFile,
) ([]bool, error) {
	isLoaded := make([]bool, len(lines))
	for _, held := range loaded {
		match := -1
		for line, file := range lines {
			if file.Operator == held.Operator && file.State.Equal(held.State) && file.SHA256 == held.SHA256 {
				match = analysis.file(line)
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
		if string(operator) != file.Operator {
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
