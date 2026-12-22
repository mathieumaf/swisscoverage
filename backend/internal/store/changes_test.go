package store_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/mathieumaf/swisscoverage/backend/internal/ofcom"
	"github.com/mathieumaf/swisscoverage/backend/internal/store"
	"github.com/mathieumaf/swisscoverage/backend/internal/store/storetest"
)

// compare returns what changed between two days as "kind name" lines, with
// how far a site moved and the values that differ. No day stands for the
// latest snapshot.
func compare(t *testing.T, database *store.Store, from, to string) (store.Comparison, []string) {
	t.Helper()
	parse := func(day string) time.Time {
		parsed, err := time.Parse(time.DateOnly, day)
		if err != nil {
			t.Fatal(err)
		}
		return parsed
	}
	var last *time.Time
	if to != "" {
		day := parse(to)
		last = &day
	}
	comparison, err := database.Compare(context.Background(), parse(from), last)
	if err != nil {
		t.Fatal(err)
	}
	lines := []string{}
	for _, change := range comparison.Changes {
		line := fmt.Sprintf("%s %s", change.Kind, change.Name)
		if change.From != nil {
			line += fmt.Sprintf(" %v m from %v", change.From.Distance, change.From.LV95.East)
		}
		if differences := change.Differences(); len(differences) > 0 {
			line += fmt.Sprint(" ", differences)
		}
		lines = append(lines, line)
	}
	return comparison, lines
}

// A site that moved is recognised by its label and its distance, and only
// where nothing else could be the same site.
func TestCompareRecognisesMoves(t *testing.T) {
	at := func(name string, east float64) ofcom.MobileStation {
		return storetest.Station(name, 2600000+east, 1200000)
	}
	upgraded := storetest.With(at("Swisscom B", 11), func(s *ofcom.MobileStation) {
		s.PowerClass = ofcom.PowerHigh
		s.Permit = nil
	})
	database, _ := storetest.Open(t)
	load(t, database, storetest.Day1,
		at("Swisscom A", 0), at("Swisscom B", 0), at("Swisscom C", 0), at("Swisscom D", 0),
		at("Swisscom E", 0), at("Swisscom F", 0), at("Swisscom F", 500), at("Swisscom G", 0),
		at("Swisscom H", 0), at("Swisscom H", 4), at("Swisscom I", 0), at("Swisscom J", 0),
		at("Swisscom L", 0),
	)
	load(t, database, storetest.Day2,
		at("Swisscom A", 1),                       // moved, nothing else
		upgraded,                                  // moved, with other values
		at("Swisscom C", 100),                     // as far as a move goes
		at("Swisscom D", 101),                     // too far
		at("Swisscom E", -1), at("Swisscom E", 1), // equally near: no telling
		at("Swisscom F", 1), at("Swisscom F", 502), // each to its own
		at("Swisscom G", 3), at("Swisscom G", 10), // the nearer one
		at("Swisscom H", 5),                      // from the nearer one
		at("Swisscom I", 0), at("Swisscom I", 1), // still there: the other is new
		storetest.Station("Swisscom K", 2600000, 1200000), // another label, where J was
		// Equally near too, though the roots of 7²+6² and 9²+2² may round apart.
		storetest.Station("Swisscom L", 2600007, 1200006), storetest.Station("Swisscom L", 2600009, 1200002),
	)

	_, lines := compare(t, database, "2026-11-23", "2026-11-24")
	wantEqual(t, lines, []string{
		"moved Swisscom A 1 m from 2.6e+06",
		"moved Swisscom B 11 m from 2.6e+06 [powerClass permit]",
		"moved Swisscom C 100 m from 2.6e+06",
		"disappeared Swisscom D",
		"appeared Swisscom D",
		"appeared Swisscom E",
		"disappeared Swisscom E",
		"appeared Swisscom E",
		"moved Swisscom F 1 m from 2.6e+06",
		"moved Swisscom F 2 m from 2.6005e+06",
		"moved Swisscom G 3 m from 2.6e+06",
		"appeared Swisscom G",
		"disappeared Swisscom H",
		"moved Swisscom H 1 m from 2.600004e+06",
		"appeared Swisscom I",
		"disappeared Swisscom J",
		"appeared Swisscom K",
		"disappeared Swisscom L",
		"appeared Swisscom L",
		"appeared Swisscom L",
	})
}

// What each change holds of the site before and after.
func TestCompareGivesBothStates(t *testing.T) {
	database, _ := storetest.Open(t)
	high := storetest.With(bifo, func(s *ofcom.MobileStation) {
		s.PowerClass = ofcom.PowerHigh
		s.Adaptive = nil
	})
	load(t, database, storetest.Day1, bifo, dibh)
	load(t, database, storetest.Day2, high, salt)

	comparison, lines := compare(t, database, "2026-11-23", "")
	wantEqual(t, lines, []string{
		"appeared Salt TI_3787A", "changed Swisscom BIFO [powerClass adaptive]", "disappeared Swisscom DIBH",
	})
	appeared, changed, disappeared := comparison.Changes[0], comparison.Changes[1], comparison.Changes[2]
	wantEqual(t, []bool{appeared.Before == nil, disappeared.After == nil}, []bool{true, true})
	wantEqual(t, []ofcom.PowerClass{changed.Before.PowerClass, changed.After.PowerClass},
		[]ofcom.PowerClass{bifo.PowerClass, ofcom.PowerHigh})
	wantEqual(t, *changed.Before.Permit, *bifo.Permit)
	wantEqual(t, disappeared.Before.Technologies, dibh.Technologies)
}

// A day is one in Switzerland, and stands for the last snapshot published
// that day or before.
func TestCompareReadsDaysInSwitzerland(t *testing.T) {
	database, _ := storetest.Open(t)
	comparison, _ := compare(t, database, "2026-11-23", "")
	wantEqual(t, comparison, store.Comparison{Changes: []store.Change{}})

	winter := time.Date(2026, 11, 23, 22, 1, 0, 0, time.UTC)
	// 00:01 on 2 July, in summer time.
	summer := time.Date(2027, 7, 1, 22, 1, 0, 0, time.UTC)
	later := summer.Add(10 * time.Hour)
	load(t, database, winter, bifo)
	load(t, database, summer, bifo, dibh)
	load(t, database, later, bifo, dibh, salt)

	for _, test := range []struct {
		from, to string
		between  []time.Time
		changes  int
	}{
		{"2026-11-23", "2027-07-01", []time.Time{winter, winter}, 0},
		{"2026-11-23", "2027-07-02", []time.Time{winter, later}, 2},
		{"2027-07-01", "", []time.Time{winter, later}, 2},
		{"2027-07-02", "2030-01-01", []time.Time{later, later}, 0},
	} {
		comparison, lines := compare(t, database, test.from, test.to)
		wantEqual(t, []time.Time{comparison.From.PublishedAt, comparison.To.PublishedAt}, test.between)
		wantEqual(t, len(lines), test.changes)
	}

	before, lines := compare(t, database, "2026-11-22", "2027-07-02")
	wantEqual(t, before.From == nil, true)
	wantEqual(t, before.FirstDay, "2026-11-23")
	wantEqual(t, lines, []string{})
}
