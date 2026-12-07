package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mathieumaf/swisscoverage/backend/internal/archive"
	"github.com/mathieumaf/swisscoverage/backend/internal/ofcom"
)

// realDeliveriesPath is the deliveries' index of swisscoverage-data. On 7 Dec
// 2026, at commit b8d893f, it was this file byte for byte: the delivery of 4
// Dec 2026, OFCOM's guide, then the workbooks of Sunrise and Swisscom.
const realDeliveriesPath = "../../internal/archive/testdata/deliveries.ndjson"

// The clocks the plans are made with: planClock after every day the tests
// give, unless a test checks the clock, then december7.
var (
	planClock = time.Date(2028, time.January, 1, 0, 0, 0, 0, time.UTC)
	december7 = time.Date(2026, time.December, 7, 10, 0, 0, 0, time.UTC)
)

func date(value string) time.Time {
	parsed, err := time.Parse(time.DateOnly, value)
	if err != nil {
		panic(err)
	}
	return parsed
}

func checksum(label string) string {
	sum := sha256.Sum256([]byte(label))
	return hex.EncodeToString(sum[:])
}

// workbook returns a line of the index for an operator's file. content names
// what it holds: two lines with the same content are the same file, archived
// and sent alike.
func workbook(operator, state, received string, rows int, content string) archive.DeliveryFile {
	return archive.DeliveryFile{
		Received:  date(received),
		Release:   "antenna-database-" + received,
		File:      "antenna-database_" + operator + "_" + state + ".xlsx",
		SHA256:    checksum(content + " archived"),
		Content:   archive.ContentCells,
		Reference: "BAKOM-D-03003501/274",
		Original:  archive.OriginalFile{File: content + ".xlsx", SHA256: checksum(content + " sent")},
		Operator:  operator,
		State:     date(state),
		Rows:      rows,
		Columns:   []string{"C", "F", "G", "H", "I", "J"},
	}
}

func guide(received, content string) archive.DeliveryFile {
	return archive.DeliveryFile{
		Received:  date(received),
		Release:   "antenna-database-" + received,
		File:      "antenna-database_guide_" + received + ".pdf",
		SHA256:    checksum(content + " sent"),
		Content:   archive.ContentGuide,
		Reference: "BAKOM-D-03003501/274",
		Original:  archive.OriginalFile{File: content + ".pdf", SHA256: checksum(content + " sent")},
	}
}

// loadedAs describes a line as the database holds it once loaded.
func loadedAs(file archive.DeliveryFile) loadedCellFile {
	return loadedCellFile{Operator: file.Operator, State: file.State, Received: file.Received, SHA256: file.SHA256}
}

func mustPlan(t *testing.T, index []archive.DeliveryFile, loaded ...loadedCellFile) cellFilePlan {
	t.Helper()
	return mustPlanAt(t, planClock, index, loaded...)
}

func mustPlanAt(t *testing.T, now time.Time, index []archive.DeliveryFile, loaded ...loadedCellFile) cellFilePlan {
	t.Helper()
	plan, err := planCellFiles(index, loaded, now)
	if err != nil {
		t.Fatal(err)
	}
	return plan
}

// loads returns the release and file of each file the plan loads, in order.
func loads(plan cellFilePlan) []string {
	names := []string{}
	for _, planned := range plan.Load {
		names = append(names, describeLine(planned.File))
	}
	return names
}

// refusals returns the reasons the plan gives, in order.
func refusals(plan cellFilePlan) []string {
	reasons := []string{}
	for _, refusal := range plan.Refused {
		reasons = append(reasons, refusal.Reason)
	}
	return reasons
}

func wantLoads(t *testing.T, plan cellFilePlan, want ...archive.DeliveryFile) {
	t.Helper()
	names := []string{}
	for _, file := range want {
		names = append(names, describeLine(file))
	}
	if got := loads(plan); !slices.Equal(got, names) {
		t.Errorf("loads\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(names, "\n"))
	}
}

func wantNoRefusal(t *testing.T, plan cellFilePlan) {
	t.Helper()
	if len(plan.Refused) > 0 {
		t.Errorf("refuses %q", refusals(plan))
	}
}

func readRealDeliveries(t *testing.T) []archive.DeliveryFile {
	t.Helper()
	data, err := os.ReadFile(realDeliveriesPath)
	if err != nil {
		t.Fatal(err)
	}
	index, err := archive.ParseDeliveries(data)
	if err != nil {
		t.Fatal(err)
	}
	return index
}

func TestPlanCellFilesReadsTheRealIndex(t *testing.T) {
	index := readRealDeliveries(t)
	plan := mustPlanAt(t, december7, index)
	wantNoRefusal(t, plan)
	want := []string{
		"antenna-database-2026-12-04/antenna-database_sunrise_2026-09-02.xlsx",
		"antenna-database-2026-12-04/antenna-database_swisscom_2026-10-12.xlsx",
	}
	if got := loads(plan); !slices.Equal(got, want) {
		t.Fatalf("loads %q, want %q", got, want)
	}
	for _, planned := range plan.Load {
		if planned.Baseline != nil {
			t.Errorf("%s: baseline %s, want none", planned.File.File, planned.Baseline.File)
		}
	}
	// Counted as the parser counts the two files of 4 Dec 2026.
	sunrise := cellFileCounts{Rows: 60525, Cells: 60525, Operators: map[ofcom.Operator]int{ofcom.OperatorSunrise: 60525}}
	if err := checkParsedCellFile(plan.Load[0], sunrise, nil); err != nil {
		t.Errorf("Sunrise: %v", err)
	}
	swisscom := cellFileCounts{Rows: 116412, Cells: 116412, Operators: map[ofcom.Operator]int{ofcom.OperatorSwisscom: 116412}}
	if err := checkParsedCellFile(plan.Load[1], swisscom, nil); err != nil {
		t.Errorf("Swisscom: %v", err)
	}

	// Once both are loaded, nothing is left to do.
	var loaded []loadedCellFile
	for _, planned := range plan.Load {
		loaded = append(loaded, loadedAs(planned.File))
	}
	again := mustPlanAt(t, december7, index, loaded...)
	wantLoads(t, again)
	wantNoRefusal(t, again)
}

func TestPlanCellFilesAfterTheRealIndex(t *testing.T) {
	// The real index, then a delivery of March 2027 as the archive would list
	// it: Salt's first file, Swisscom's next one, and nothing from Sunrise.
	data, err := os.ReadFile(realDeliveriesPath)
	if err != nil {
		t.Fatal(err)
	}
	next := []archive.DeliveryFile{
		workbook("salt", "2027-02-01", "2027-03-01", 40000, "salt 1"),
		workbook("swisscom", "2027-01-15", "2027-03-01", 117000, "swisscom 2"),
	}
	for _, file := range next {
		line, err := json.Marshal(map[string]any{
			"received": day(file.Received), "release": file.Release, "file": file.File,
			"sha256": file.SHA256, "content": file.Content, "reference": file.Reference,
			"original": map[string]string{"file": file.Original.File, "sha256": file.Original.SHA256},
			"operator": file.Operator, "state": day(file.State), "rows": file.Rows, "columns": file.Columns,
		})
		if err != nil {
			t.Fatal(err)
		}
		data = append(append(data, line...), '\n')
	}
	index, err := archive.ParseDeliveries(data)
	if err != nil {
		t.Fatal(err)
	}
	real := archive.Workbooks(readRealDeliveries(t))
	sunrise, swisscom := real[0], real[1]

	plan, err := planCellFiles(index, []loadedCellFile{loadedAs(sunrise), loadedAs(swisscom)}, date("2027-03-02"))
	if err != nil {
		t.Fatal(err)
	}
	wantNoRefusal(t, plan)
	wantLoads(t, plan, next[0], next[1])
	if plan.Load[0].Baseline != nil {
		t.Errorf("Salt's first file: baseline %s, want none", plan.Load[0].Baseline.File)
	}
	if baseline := plan.Load[1].Baseline; baseline == nil || baseline.SHA256 != swisscom.SHA256 {
		t.Errorf("Swisscom's next file: baseline %v, want the file of 2026-10-12", baseline)
	}
}

func TestPlanCellFilesLeavesTheGuideAside(t *testing.T) {
	swisscom := workbook("swisscom", "2026-10-12", "2026-12-04", 100, "swisscom")
	// A guide is never loaded, and nothing it holds is compared with the
	// workbooks', not even a checksum.
	sameBytes := guide("2026-12-04", "swisscom")
	sameBytes.SHA256 = swisscom.SHA256
	plan := mustPlan(t, []archive.DeliveryFile{guide("2026-12-04", "guide"), sameBytes, swisscom})
	wantNoRefusal(t, plan)
	wantLoads(t, plan, swisscom)

	onlyGuides := mustPlan(t, []archive.DeliveryFile{guide("2026-12-04", "guide")})
	wantLoads(t, onlyGuides)
	wantNoRefusal(t, onlyGuides)
}

func TestPlanCellFilesSameFileAgain(t *testing.T) {
	first := workbook("swisscom", "2026-10-12", "2026-12-04", 100, "october")

	t.Run("same archived copy", func(t *testing.T) {
		again := workbook("swisscom", "2026-10-12", "2027-01-10", 100, "october")
		plan := mustPlan(t, []archive.DeliveryFile{first, again})
		wantNoRefusal(t, plan)
		// One file, received on the earliest of its days.
		wantLoads(t, plan, first)

		// Loaded once, it is not loaded again.
		loaded := mustPlan(t, []archive.DeliveryFile{first, again}, loadedAs(first))
		wantLoads(t, loaded)
		wantNoRefusal(t, loaded)
	})

	t.Run("same file as sent", func(t *testing.T) {
		// Archived again, another way: only the original's checksum is the
		// same.
		again := workbook("swisscom", "2026-10-12", "2027-01-10", 100, "october rearchived")
		again.Original = first.Original
		plan := mustPlan(t, []archive.DeliveryFile{first, again})
		wantNoRefusal(t, plan)
		wantLoads(t, plan, first)

		// The database may hold either archived copy: it holds the file.
		for _, held := range []archive.DeliveryFile{first, again} {
			copyHeld := loadedAs(held)
			copyHeld.Received = first.Received
			loaded := mustPlan(t, []archive.DeliveryFile{first, again}, copyHeld)
			wantLoads(t, loaded)
		}
	})

	t.Run("settled before anything else", func(t *testing.T) {
		// Sent again on the day a correction arrives: the copy is received
		// on 4 Dec, so it is not a second file of 10 Jan, and nothing
		// conflicts.
		again := workbook("swisscom", "2026-10-12", "2027-01-10", 100, "october")
		corrected := workbook("swisscom", "2026-10-12", "2027-01-10", 100, "october corrected")
		corrected.Release = again.Release
		corrected.File = again.File
		plan := mustPlan(t, []archive.DeliveryFile{first, again, corrected})
		wantNoRefusal(t, plan)
		wantLoads(t, plan, first, corrected)
	})

	t.Run("whatever the days", func(t *testing.T) {
		// A file of another state sent between the two copies changes
		// nothing.
		between := workbook("swisscom", "2026-11-20", "2026-12-20", 100, "november")
		again := workbook("swisscom", "2026-10-12", "2027-01-10", 100, "october")
		plan := mustPlan(t, []archive.DeliveryFile{first, between, again})
		wantNoRefusal(t, plan)
		wantLoads(t, plan, first, between)
	})
}

func TestPlanCellFilesOrdersAnOperatorsFilesByStateThenDayReceived(t *testing.T) {
	october := workbook("swisscom", "2026-10-12", "2026-12-04", 100, "october")
	sunrise := workbook("sunrise", "2026-09-02", "2026-12-04", 100, "sunrise")
	// Received later, of an older state.
	september := workbook("swisscom", "2026-09-01", "2026-12-10", 100, "september")
	november := workbook("swisscom", "2026-11-20", "2026-12-20", 100, "november")
	// Same state as november, received later: a correction.
	corrected := workbook("swisscom", "2026-11-20", "2027-01-05", 100, "november corrected")
	index := []archive.DeliveryFile{october, sunrise, september, november, corrected}

	plan := mustPlan(t, index)
	wantNoRefusal(t, plan)
	// By operator, then state, then day received: each operator's latest
	// comes last.
	wantLoads(t, plan, sunrise, september, october, november, corrected)
	latest := plan.Load[len(plan.Load)-1].File
	if latest.SHA256 != corrected.SHA256 {
		t.Errorf("Swisscom's latest is %s, want the correction", describeLine(latest))
	}

	for _, test := range []struct {
		a, b archive.DeliveryFile
		want int
	}{
		{october, november, -1},
		{september, october, -1},
		{november, corrected, -1},
		{corrected, november, 1},
		{october, october, 0},
	} {
		if got := compareCellFiles(test.a, test.b); got != test.want {
			t.Errorf("compareCellFiles(%s, %s) = %d, want %d",
				describeLine(test.a), describeLine(test.b), got, test.want)
		}
	}
}

func TestPlanCellFilesLoadsAnOlderFileAsHistory(t *testing.T) {
	october := workbook("swisscom", "2026-10-12", "2026-12-04", 100, "october")
	// Arrives after October's file is loaded, of an older state.
	september := workbook("swisscom", "2026-09-01", "2026-12-10", 100, "september")
	plan := mustPlan(t, []archive.DeliveryFile{october, september}, loadedAs(october))
	wantNoRefusal(t, plan)
	wantLoads(t, plan, september)
	if plan.Load[0].Baseline != nil {
		t.Errorf("baseline %s, want none: no file before September's", plan.Load[0].Baseline.File)
	}
}

func TestPlanCellFilesTakesACorrectionAsTheLatest(t *testing.T) {
	original := workbook("sunrise", "2026-09-02", "2026-12-04", 100, "original")
	corrected := workbook("sunrise", "2026-09-02", "2026-12-18", 98, "corrected")
	plan := mustPlan(t, []archive.DeliveryFile{original, corrected}, loadedAs(original))
	wantNoRefusal(t, plan)
	wantLoads(t, plan, corrected)
	// Compared with the file it corrects.
	if baseline := plan.Load[0].Baseline; baseline == nil || baseline.SHA256 != original.SHA256 {
		t.Errorf("baseline %v, want the original", baseline)
	}
	if compareCellFiles(corrected, original) <= 0 {
		t.Error("the correction does not come after the original")
	}
}

func TestPlanCellFilesRefusesConflicts(t *testing.T) {
	sunrise := workbook("sunrise", "2026-09-02", "2026-12-04", 100, "sunrise")

	t.Run("two files of one operator, state and day received", func(t *testing.T) {
		a := workbook("swisscom", "2026-10-12", "2026-12-04", 100, "a")
		b := workbook("swisscom", "2026-10-12", "2026-12-04", 100, "b")
		plan := mustPlan(t, []archive.DeliveryFile{sunrise, a, b})
		// Neither is loaded; the rest is.
		wantLoads(t, plan, sunrise)
		want := []string{"antenna-database-2026-12-04/antenna-database_swisscom_2026-10-12.xlsx (SHA-256 " +
			a.SHA256 + ") and antenna-database-2026-12-04/antenna-database_swisscom_2026-10-12.xlsx (SHA-256 " +
			b.SHA256 + ") are two files of swisscom's state of 2026-10-12, both received on 2026-12-04: " +
			"until the index keeps one, neither is loaded, unless it already is"}
		if got := refusals(plan); !slices.Equal(got, want) {
			t.Errorf("refuses %q, want %q", got, want)
		}
	})

	t.Run("one SHA-256 under two states", func(t *testing.T) {
		october := workbook("swisscom", "2026-10-12", "2026-12-04", 100, "october")
		mislabelled := workbook("swisscom", "2026-11-20", "2027-01-10", 100, "october")
		plan := mustPlan(t, []archive.DeliveryFile{sunrise, october, mislabelled})
		wantLoads(t, plan, sunrise)
		want := []string{"antenna-database-2026-12-04/antenna-database_swisscom_2026-10-12.xlsx and " +
			"antenna-database-2027-01-10/antenna-database_swisscom_2026-11-20.xlsx have the same SHA-256, " +
			october.SHA256 + ", for two operators or states: until the index keeps one, neither is loaded, " +
			"unless it already is"}
		if got := refusals(plan); !slices.Equal(got, want) {
			t.Errorf("refuses %q, want %q", got, want)
		}
	})

	t.Run("one SHA-256 under two operators", func(t *testing.T) {
		swisscom := workbook("swisscom", "2026-09-02", "2026-12-04", 100, "sunrise")
		plan := mustPlan(t, []archive.DeliveryFile{sunrise, swisscom})
		wantLoads(t, plan)
		if got := refusals(plan); len(got) != 1 || !strings.Contains(got[0], sunrise.File+" and ") ||
			!strings.Contains(got[0], swisscom.File+" have the same SHA-256") {
			t.Errorf("refuses %q, want one refusal naming both", got)
		}
	})

	t.Run("an archived copy that is another's file as sent", func(t *testing.T) {
		october := workbook("swisscom", "2026-10-12", "2026-12-04", 100, "october")
		other := workbook("swisscom", "2026-11-20", "2027-01-10", 100, "november")
		other.SHA256 = october.Original.SHA256
		plan := mustPlan(t, []archive.DeliveryFile{october, other})
		wantLoads(t, plan)
		if len(plan.Refused) != 1 {
			t.Errorf("refuses %q, want one refusal", refusals(plan))
		}
	})

	t.Run("each conflict named once", func(t *testing.T) {
		october := workbook("swisscom", "2026-10-12", "2026-12-04", 100, "october")
		mislabelled := workbook("swisscom", "2026-11-20", "2027-01-10", 100, "october")
		mislabelledAgain := workbook("swisscom", "2026-11-20", "2027-02-01", 100, "october")
		plan := mustPlan(t, []archive.DeliveryFile{october, mislabelled, mislabelledAgain})
		wantLoads(t, plan)
		if len(plan.Refused) != 1 {
			t.Errorf("sent again: refuses %q, want one refusal", refusals(plan))
		}

		// Two files of Swisscom's, one sharing its checksum with Sunrise's,
		// then a line that makes them one file.
		p := workbook("swisscom", "2026-10-12", "2026-12-04", 100, "p")
		q := workbook("swisscom", "2026-10-12", "2026-12-05", 100, "q")
		o := workbook("sunrise", "2026-09-02", "2026-12-06", 100, "o")
		o.SHA256 = q.SHA256
		r := workbook("swisscom", "2026-10-12", "2026-12-07", 100, "r")
		r.SHA256, r.Original.SHA256 = p.SHA256, q.SHA256
		joined := mustPlan(t, []archive.DeliveryFile{p, q, o, r})
		wantLoads(t, joined)
		if len(joined.Refused) != 1 {
			t.Errorf("joined later: refuses %q, want one refusal", refusals(joined))
		}
	})

	t.Run("every file in conflict named", func(t *testing.T) {
		a := workbook("swisscom", "2026-09-01", "2026-12-04", 100, "a")
		d := workbook("swisscom", "2026-10-01", "2026-12-05", 100, "d")
		// Archived as a's copy, sent as d's file.
		c := workbook("swisscom", "2026-11-01", "2026-12-06", 100, "c")
		c.SHA256, c.Original.SHA256 = a.SHA256, d.Original.SHA256
		plan := mustPlan(t, []archive.DeliveryFile{a, d, c})
		wantLoads(t, plan)
		got := refusals(plan)
		if len(got) != 2 ||
			!strings.HasPrefix(got[0], describeLine(a)+" and "+describeLine(c)) ||
			!strings.HasPrefix(got[1], describeLine(d)+" and "+describeLine(c)) {
			t.Errorf("refuses %q, want a with c, then d with c", got)
		}
	})

	t.Run("one of them loaded", func(t *testing.T) {
		october := workbook("swisscom", "2026-10-12", "2026-12-04", 100, "october")
		mislabelled := workbook("swisscom", "2026-11-20", "2027-01-10", 100, "october")
		index := []archive.DeliveryFile{sunrise, october, mislabelled}
		for _, held := range []archive.DeliveryFile{october, mislabelled} {
			plan := mustPlan(t, index, loadedAs(held))
			// The other is not loaded, and the import still fails, naming
			// both.
			wantLoads(t, plan, sunrise)
			if len(plan.Refused) != 1 {
				t.Errorf("%s loaded: refuses %q, want one refusal", held.File, refusals(plan))
			}
		}
	})

	t.Run("a file sent again is not in conflict with itself", func(t *testing.T) {
		october := workbook("swisscom", "2026-10-12", "2026-12-04", 100, "october")
		again := workbook("swisscom", "2026-10-12", "2027-01-10", 100, "october")
		mislabelled := workbook("swisscom", "2026-11-20", "2027-02-01", 100, "october")
		plan := mustPlan(t, []archive.DeliveryFile{october, again, mislabelled})
		wantLoads(t, plan)
		// One conflict, between two files, named once.
		if len(plan.Refused) != 1 {
			t.Errorf("refuses %q, want one refusal", refusals(plan))
		}
	})
}

func TestPlanCellFilesKeepsAnOperatorADeliveryLeavesOut(t *testing.T) {
	swisscom := workbook("swisscom", "2026-10-12", "2026-12-04", 100, "swisscom")
	sunrise := workbook("sunrise", "2026-09-02", "2026-12-04", 100, "sunrise")
	// The next delivery holds Sunrise's file only.
	nextSunrise := workbook("sunrise", "2027-02-01", "2027-03-01", 100, "sunrise next")
	index := []archive.DeliveryFile{sunrise, swisscom, nextSunrise}
	plan := mustPlan(t, index, loadedAs(sunrise), loadedAs(swisscom))
	wantNoRefusal(t, plan)
	// Nothing of Swisscom's is loaded, refused or ended.
	wantLoads(t, plan, nextSunrise)
}

func TestPlanCellFilesRefusesImpossibleDates(t *testing.T) {
	sunrise := workbook("sunrise", "2026-09-02", "2026-12-04", 100, "sunrise")

	t.Run("a state after the day received", func(t *testing.T) {
		ahead := workbook("swisscom", "2026-12-05", "2026-12-04", 100, "ahead")
		plan := mustPlan(t, []archive.DeliveryFile{sunrise, ahead})
		wantLoads(t, plan, sunrise)
		want := []string{"antenna-database-2026-12-04/antenna-database_swisscom_2026-12-05.xlsx describes " +
			"the state of 2026-12-05, after the day it was received, 2026-12-04"}
		if got := refusals(plan); !slices.Equal(got, want) {
			t.Errorf("refuses %q, want %q", got, want)
		}
	})

	t.Run("a state on the day received", func(t *testing.T) {
		same := workbook("swisscom", "2026-12-04", "2026-12-04", 100, "same day")
		plan := mustPlan(t, []archive.DeliveryFile{sunrise, same})
		wantNoRefusal(t, plan)
		wantLoads(t, plan, sunrise, same)
	})

	t.Run("received more than a day ahead of the clock", func(t *testing.T) {
		// The clock passed in reads 7 Dec 2026, 10:00 UTC.
		tomorrow := workbook("swisscom", "2026-10-12", "2026-12-08", 100, "tomorrow")
		later := workbook("swisscom", "2026-10-13", "2026-12-09", 100, "later")
		index := []archive.DeliveryFile{sunrise, tomorrow, later}
		plan := mustPlanAt(t, december7, index)
		wantLoads(t, plan, sunrise, tomorrow)
		want := []string{"antenna-database-2026-12-09/antenna-database_swisscom_2026-10-13.xlsx was received " +
			"on 2026-12-09, more than a day ahead of this machine's clock"}
		if got := refusals(plan); !slices.Equal(got, want) {
			t.Errorf("refuses %q, want %q", got, want)
		}

		// The same index, a day later.
		dayLater := mustPlanAt(t, december7.Add(24*time.Hour), index)
		wantNoRefusal(t, dayLater)
		wantLoads(t, dayLater, sunrise, tomorrow, later)
	})
}

func TestPlanCellFilesFailsWhenTheDatabaseIsNotTheIndexs(t *testing.T) {
	october := workbook("swisscom", "2026-10-12", "2026-12-04", 100, "october")
	index := []archive.DeliveryFile{october}

	unlisted := loadedAs(workbook("swisscom", "2026-10-12", "2026-12-04", 100, "removed"))
	otherDay := loadedAs(october)
	otherDay.Received = date("2026-12-05")
	otherState := loadedAs(october)
	otherState.State = date("2026-10-13")
	for _, test := range []struct {
		name   string
		loaded []loadedCellFile
		want   string
	}{
		{"a file the index does not list", []loadedCellFile{unlisted},
			"the database holds swisscom's file of state 2026-10-12 with SHA-256 " + unlisted.SHA256 +
				", and the archive's index does not list it: load the archive into an empty database"},
		{"a file under another state", []loadedCellFile{otherState}, "the archive's index does not list it"},
		{"a file received another day", []loadedCellFile{otherDay},
			"the database holds swisscom's file of state 2026-10-12 with SHA-256 " + october.SHA256 +
				" as received on 2026-12-05, and the archive's index says 2026-12-04: " +
				"load the archive into an empty database"},
		{"a file twice", []loadedCellFile{loadedAs(october), loadedAs(october)},
			"the database holds antenna-database-2026-12-04/antenna-database_swisscom_2026-10-12.xlsx twice"},
	} {
		t.Run(test.name, func(t *testing.T) {
			_, err := planCellFiles(index, test.loaded, planClock)
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Errorf("got %v, want %q", err, test.want)
			}
		})
	}
}

func TestCellFileBaseline(t *testing.T) {
	baselineOf := func(t *testing.T, index []archive.DeliveryFile, file archive.DeliveryFile) *archive.DeliveryFile {
		t.Helper()
		for _, planned := range mustPlan(t, index).Load {
			if planned.File.SHA256 == file.SHA256 {
				return planned.Baseline
			}
		}
		t.Fatalf("%s is not loaded", describeLine(file))
		return nil
	}
	wantBaseline := func(t *testing.T, got *archive.DeliveryFile, want *archive.DeliveryFile) {
		t.Helper()
		switch {
		case want == nil && got != nil:
			t.Errorf("baseline %s, want none", describeLine(*got))
		case want != nil && (got == nil || got.SHA256 != want.SHA256):
			t.Errorf("baseline %v, want %s", got, describeLine(*want))
		}
	}

	september := workbook("swisscom", "2026-09-01", "2026-12-04", 100, "september")
	october := workbook("swisscom", "2026-10-12", "2026-12-10", 100, "october")
	sunrise := workbook("sunrise", "2026-11-01", "2026-12-15", 100, "sunrise")
	november := workbook("swisscom", "2026-11-20", "2026-12-20", 100, "november")

	t.Run("the latest before it, of its operator", func(t *testing.T) {
		index := []archive.DeliveryFile{september, october, sunrise, november}
		wantBaseline(t, baselineOf(t, index, november), &october)
		wantBaseline(t, baselineOf(t, index, october), &september)
		wantBaseline(t, baselineOf(t, index, september), nil)
		wantBaseline(t, baselineOf(t, index, sunrise), nil)
	})

	t.Run("before it by state, not by line", func(t *testing.T) {
		// Received after November's, of an older state: not its baseline,
		// and its own is September's.
		late := workbook("swisscom", "2026-10-01", "2027-01-05", 100, "late")
		index := []archive.DeliveryFile{september, october, november, late}
		wantBaseline(t, baselineOf(t, index, november), &october)
		wantBaseline(t, baselineOf(t, index, late), &september)
	})

	t.Run("of the same state, received before it", func(t *testing.T) {
		corrected := workbook("swisscom", "2026-10-12", "2027-01-05", 100, "october corrected")
		index := []archive.DeliveryFile{september, october, november, corrected}
		wantBaseline(t, baselineOf(t, index, corrected), &october)
	})

	t.Run("only lines above it", func(t *testing.T) {
		// Received after November's, of a state between September's and
		// November's: below November's line, so not its baseline.
		late := workbook("swisscom", "2026-10-01", "2027-01-05", 100, "late")
		index := []archive.DeliveryFile{september, november, late}
		wantBaseline(t, baselineOf(t, index, november), &september)
	})

	t.Run("lines in conflict above it are left out", func(t *testing.T) {
		a := workbook("swisscom", "2026-10-12", "2026-12-10", 100, "october a")
		b := workbook("swisscom", "2026-10-12", "2026-12-10", 100, "october b")
		index := []archive.DeliveryFile{september, a, b, november}
		wantBaseline(t, baselineOf(t, index, november), &september)
	})

	t.Run("a conflict below it changes nothing", func(t *testing.T) {
		mislabelled := workbook("swisscom", "2026-12-01", "2027-01-10", 100, "october")
		index := []archive.DeliveryFile{september, october, november, mislabelled}
		wantBaseline(t, baselineOf(t, index, november), &october)
	})

	t.Run("a line added at the end changes no baseline", func(t *testing.T) {
		index := []archive.DeliveryFile{september, october, sunrise, november}
		before := mustPlan(t, index)
		for _, added := range []archive.DeliveryFile{
			workbook("swisscom", "2026-10-15", "2027-01-10", 100, "added"),
			workbook("swisscom", "2026-10-12", "2027-01-10", 100, "october"),
			workbook("swisscom", "2026-08-01", "2027-01-10", 100, "september"),
		} {
			after := mustPlan(t, append(slices.Clone(index), added))
			for _, planned := range before.Load {
				for _, now := range after.Load {
					if now.File.SHA256 == planned.File.SHA256 && !reflect.DeepEqual(now.Baseline, planned.Baseline) {
						t.Errorf("adding %s changes the baseline of %s", describeLine(added), describeLine(planned.File))
					}
				}
			}
		}
	})

	t.Run("a line put above may change it", func(t *testing.T) {
		// Archived late, under the earlier day it was received.
		archivedLate := workbook("swisscom", "2026-11-01", "2026-12-12", 100, "archived late")
		index := []archive.DeliveryFile{september, october, archivedLate, sunrise, november}
		wantBaseline(t, baselineOf(t, index, november), &archivedLate)
	})
}

func TestCheckParsedCellFile(t *testing.T) {
	october := workbook("swisscom", "2026-10-12", "2026-12-04", 800, "october")
	november := workbook("swisscom", "2026-11-20", "2026-12-20", 400, "november")
	planned := plannedCellFile{File: november, Baseline: &october}
	bigger := workbook("swisscom", "2026-10-12", "2026-12-04", 801, "october")
	dropped := plannedCellFile{File: november, Baseline: &bigger}
	counts := func(rows, cells int, operators map[ofcom.Operator]int) cellFileCounts {
		return cellFileCounts{Rows: rows, Cells: cells, Operators: operators}
	}
	swisscom := func(cells int) map[ofcom.Operator]int {
		return map[ofcom.Operator]int{ofcom.OperatorSwisscom: cells}
	}
	allowed := []string{checksum("other"), november.SHA256}
	name := "antenna-database-2026-12-20/antenna-database_swisscom_2026-11-20.xlsx"
	dropReason := name + " has 400 rows, less than half the 801 of antenna-database-2026-12-04/" +
		"antenna-database_swisscom_2026-10-12.xlsx: check the file, then run again with -allow-drop " +
		november.SHA256 + " to load it"
	fewReason := name + " has 199 cells for 400 rows, less than half: check the file, then run again with " +
		"-allow-drop " + november.SHA256 + " to load it"

	for _, test := range []struct {
		name      string
		planned   plannedCellFile
		counts    cellFileCounts
		allowDrop []string
		want      string
	}{
		{"as the index says", planned, counts(400, 400, swisscom(400)), nil, ""},
		{"no baseline", plannedCellFile{File: november}, counts(400, 400, swisscom(400)), nil, ""},
		{"half the baseline's rows", planned, counts(400, 400, swisscom(400)), nil, ""},
		{"cells left out for their position", planned, counts(400, 390, swisscom(390)), nil, ""},
		{"cells without a known operator", planned, counts(400, 400, swisscom(10)), nil, ""},
		{"no operator counted", planned, counts(400, 400, nil), nil, ""},
		{"half the rows as cells", planned, counts(400, 200, swisscom(200)), nil, ""},

		{"rows other than the index's", planned, counts(401, 401, swisscom(401)), nil,
			name + " has 401 rows, and the index says 400"},
		{"rows other than the index's, even allowed", planned, counts(401, 401, swisscom(401)), allowed,
			name + " has 401 rows, and the index says 400"},
		{"another known operator in column G", planned,
			counts(400, 400, map[ofcom.Operator]int{ofcom.OperatorSwisscom: 399, ofcom.OperatorSalt: 1}), nil,
			name + " is swisscom's file, and 1 of its cells name salt in column G"},
		{"another known operator, even allowed", planned,
			counts(400, 400, map[ofcom.Operator]int{ofcom.OperatorSBB: 2}), allowed,
			name + " is swisscom's file, and 2 of its cells name sbb in column G"},
		{"a sudden drop", dropped, counts(400, 400, swisscom(400)), nil, dropReason},
		{"a sudden drop, other files allowed", dropped, counts(400, 400, swisscom(400)),
			[]string{bigger.SHA256, november.Original.SHA256}, dropReason},
		{"a sudden drop, allowed", dropped, counts(400, 400, swisscom(400)), allowed, ""},
		{"too few cells", planned, counts(400, 199, swisscom(199)), nil, fewReason},
		{"too few cells, allowed", planned, counts(400, 199, swisscom(199)), allowed, ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := checkParsedCellFile(test.planned, test.counts, test.allowDrop)
			switch {
			case test.want == "" && err != nil:
				t.Errorf("refused: %v", err)
			case test.want != "" && (err == nil || err.Error() != test.want):
				t.Errorf("got %v, want %q", err, test.want)
			}
		})
	}
}

func TestCountCellFile(t *testing.T) {
	swisscom, salt := ofcom.OperatorSwisscom, ofcom.OperatorSalt
	parsed := ofcom.AntennaDatabase{
		Rows:  5,
		Cells: []ofcom.Cell{{Operator: &swisscom}, {Operator: &swisscom}, {Operator: &salt}, {}},
	}
	got := countCellFile(parsed)
	want := cellFileCounts{Rows: 5, Cells: 4, Operators: map[ofcom.Operator]int{swisscom: 2, salt: 1}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestPlanCellFilesIsTheSameWhateverWasLoaded(t *testing.T) {
	// Every rule at once, the clock on 7 Dec 2026: files of an operator out
	// of order, a file sent again, a correction, a conflict, a state after
	// its day, and a file received ahead of the clock.
	index := []archive.DeliveryFile{
		workbook("sunrise", "2026-09-02", "2026-12-04", 600, "sunrise"),
		workbook("swisscom", "2026-10-12", "2026-12-04", 1000, "october"),
		workbook("swisscom", "2026-09-01", "2026-12-05", 900, "september"),
		workbook("sunrise", "2026-09-02", "2026-12-06", 610, "sunrise corrected"),
		workbook("swisscom", "2026-10-12", "2026-12-06", 1000, "october"),
		workbook("salt", "2026-12-10", "2026-12-07", 300, "salt ahead"),
		workbook("sunrise", "2026-11-01", "2026-12-07", 300, "september"),
		workbook("swisscom", "2026-11-20", "2026-12-07", 450, "november"),
		workbook("salt", "2026-11-30", "2026-12-08", 300, "salt"),
		workbook("salt", "2026-12-01", "2026-12-09", 300, "salt later"),
	}
	full := mustPlanAt(t, december7, index)

	// What the full plan says, rule by rule.
	wantLoads(t, full, index[8], index[0], index[3], index[1], index[7])
	if got := refusals(full); len(got) != 3 ||
		!strings.HasPrefix(got[0], describeLine(index[2])+" and "+describeLine(index[6])+" have the same SHA-256") ||
		!strings.HasPrefix(got[1], describeLine(index[5])+" describes the state") ||
		!strings.HasPrefix(got[2], describeLine(index[9])+" was received") {
		t.Errorf("refuses %q", got)
	}
	baselines := map[string]string{}
	for _, planned := range full.Load {
		if planned.Baseline != nil {
			baselines[describeLine(planned.File)] = describeLine(*planned.Baseline)
		}
	}
	// The conflict above it leaves September's file out of November's
	// baseline, and Sunrise's correction is compared with its original.
	wantBaselines := map[string]string{
		describeLine(index[3]): describeLine(index[0]),
		describeLine(index[7]): describeLine(index[1]),
	}
	if !reflect.DeepEqual(baselines, wantBaselines) {
		t.Errorf("baselines %q, want %q", baselines, wantBaselines)
	}

	// Each file whose dates are possible may have been loaded already, the
	// two in conflict included, in any combination.
	var candidates []archive.DeliveryFile
	for _, planned := range full.Load {
		candidates = append(candidates, planned.File)
	}
	candidates = append(candidates, index[2], index[6])
	for subset := range 1 << len(candidates) {
		var loaded []loadedCellFile
		held := map[string]bool{}
		for bit, file := range candidates {
			if subset&(1<<bit) != 0 {
				loaded = append(loaded, loadedAs(file))
				held[file.SHA256+file.Operator] = true
			}
		}
		plan := mustPlanAt(t, december7, index, loaded...)
		if !reflect.DeepEqual(plan.Refused, full.Refused) {
			t.Fatalf("with %d loaded: refuses %q, want %q", len(loaded), refusals(plan), refusals(full))
		}
		var want []plannedCellFile
		for _, planned := range full.Load {
			if !held[planned.File.SHA256+planned.File.Operator] {
				want = append(want, planned)
			}
		}
		if !reflect.DeepEqual(plan.Load, want) {
			t.Fatalf("with %d loaded: loads %q", len(loaded), loads(plan))
		}
	}
}
