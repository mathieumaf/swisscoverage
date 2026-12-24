package store_test

import (
	"context"
	"testing"

	"github.com/mathieumaf/swisscoverage/backend/internal/ofcom"
	"github.com/mathieumaf/swisscoverage/backend/internal/store"
	"github.com/mathieumaf/swisscoverage/backend/internal/store/storetest"
)

// Each snapshot's counts are those of the sites it holds, whether a site
// appears, changes technology, changes something else, leaves or comes back.
func TestCountsHistory(t *testing.T) {
	database, _ := storetest.Open(t)
	history := func() []store.SnapshotCounts {
		t.Helper()
		result, err := database.CountsHistory(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		return result
	}
	wantEqual(t, len(history()), 0)

	only5G := storetest.With(bifo, func(s *ofcom.MobileStation) {
		s.Technologies = []ofcom.Technology{ofcom.Technology5G}
	})
	stronger := storetest.With(salt, func(s *ofcom.MobileStation) { s.PowerClass = ofcom.PowerHigh })
	// The parser leaves the list empty when it recognises no technology.
	none := storetest.With(sbb, func(s *ofcom.MobileStation) { s.Technologies = nil })
	days := [][]ofcom.MobileStation{
		{bifo, dibh, salt},
		{only5G, stronger, none},
		{only5G, stronger, none},
		{only5G, dibh, stronger},
	}
	day4 := storetest.Day3.AddDate(0, 0, 1)
	load(t, database, storetest.Day1, days[0]...)
	load(t, database, storetest.Day2, days[1]...)
	load(t, database, storetest.Day3, days[2]...)
	load(t, database, day4, days[3]...)

	got := history()
	wantEqual(t, len(got), len(days))
	for index, stations := range days {
		// Counted from the stations loaded, one by one.
		all, operators := map[string]int{}, map[ofcom.Operator]map[string]int{}
		for _, station := range stations {
			if operators[station.Operator] == nil {
				operators[station.Operator] = map[string]int{}
			}
			for _, count := range []map[string]int{all, operators[station.Operator]} {
				count["all"]++
				for _, technology := range station.Technologies {
					count[string(technology)]++
				}
			}
		}
		counts := got[index]
		wantEqual(t, counts.Snapshot.Sites, len(stations))
		check := func(tally store.Tally, want map[string]int) {
			t.Helper()
			wantEqual(t, tally.Stations, want["all"])
			for _, technology := range ofcom.Technologies() {
				wantEqual(t, tally.Technologies[technology], want[string(technology)])
			}
		}
		check(counts.All, all)
		for _, operator := range ofcom.Operators() {
			check(counts.Operators[operator], operators[operator])
		}
	}
	wantEqual(t, got[0].Snapshot.PublishedAt, storetest.Day1)
	wantEqual(t, got[3].Snapshot.PublishedAt, day4)
}
