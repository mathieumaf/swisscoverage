package store_test

import (
	"context"
	"sync"
	"testing"

	"github.com/mathieumaf/swisscoverage/backend/internal/boundaries"
	"github.com/mathieumaf/swisscoverage/backend/internal/ofcom"
	"github.com/mathieumaf/swisscoverage/backend/internal/store"
	"github.com/mathieumaf/swisscoverage/backend/internal/store/storetest"
	"github.com/mathieumaf/swisscoverage/backend/internal/testdb"
)

func territoryCounts(t *testing.T, database *store.Store) store.TerritoryCounts {
	t.Helper()
	counts, err := database.TerritoryCounts(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return counts
}

// Each site counts once, whether it is inside a territory, on the line
// between two of them, or in none; and only while it is published.
func TestTerritoryCounts(t *testing.T) {
	database, address := storetest.Open(t)
	bern := storetest.Station("Swisscom BMAO", 2600640, 1199640)
	line := storetest.Station("Salt BE_0001A", 2601000, 1199500)
	lake := storetest.Station("Sunrise BE001-1", 2601001, 1199500)
	// A code without an operator, near the border.
	abroad := storetest.With(storetest.Station("DTM-SCHL", 2711218, 1281042), func(s *ofcom.MobileStation) {
		s.Operator, s.Technologies = ofcom.OperatorOther, nil
	})

	if counts := territoryCounts(t, database); counts.Snapshot != nil || counts.Edition != "" {
		t.Errorf("before anything is loaded: got %+v", counts)
	}
	load(t, database, storetest.Day1, bern, line, lake, abroad)
	if counts := territoryCounts(t, database); counts.Snapshot == nil || counts.Edition != "" || counts.Territories != nil {
		t.Errorf("before the boundaries are loaded: got %+v", counts)
	}
	loadBoundaries(t, database, storetest.Boundaries(t, address, "2027-01"), true)

	numbers := func(counts store.TerritoryCounts) (stations [4]int) {
		for index, territory := range counts.Territories {
			stations[index] = territory.All.Stations
		}
		stations[3] = counts.Outside.All.Stations
		return stations
	}
	counts := territoryCounts(t, database)
	// Zurich, Bern, its lake, and outside.
	wantEqual(t, numbers(counts), [4]int{0, 2, 1, 1})
	wantEqual(t, counts.Territories[1].Name, "Bern")
	wantEqual(t, counts.Territories[1].Operators[ofcom.OperatorSalt].Technologies[ofcom.Technology5G], 1)
	wantEqual(t, counts.Territories[1].All.Technologies[ofcom.Technology5G], 2)
	wantEqual(t, counts.Outside.Operators[ofcom.OperatorOther].Stations, 1)
	wantEqual(t, len(counts.Outside.All.Technologies), 0)

	// The next snapshot's counts, not those kept. Many ask at once.
	load(t, database, storetest.Day2, bern, abroad)
	var group sync.WaitGroup
	for range 8 {
		group.Go(func() {
			counts, err := database.TerritoryCounts(context.Background())
			if err != nil || numbers(counts) != [4]int{0, 1, 0, 1} {
				t.Errorf("after another snapshot: got %v and %v", numbers(counts), err)
			}
		})
	}
	group.Wait()

	// So are those of another edition.
	next := storetest.Boundaries(t, address, "2028-01")
	next.Territories = next.Territories[:1]
	loadBoundaries(t, database, next, true)
	counts = territoryCounts(t, database)
	wantEqual(t, counts.Edition, "2028-01")
	wantEqual(t, numbers(counts), [4]int{0, 0, 0, 2})
}

func loadBoundaries(t *testing.T, database *store.Store, edition boundaries.Edition, want bool) {
	t.Helper()
	loaded, err := database.LoadBoundaries(context.Background(), edition)
	if err != nil {
		t.Fatal(err)
	}
	if loaded != want {
		t.Errorf("boundaries %s: got loaded %v, want %v", edition.Name, loaded, want)
	}
}

// Only a later edition replaces the one loaded, and one that fails leaves it.
func TestLoadBoundaries(t *testing.T) {
	database, address := storetest.Open(t)
	editions := func() [][]string {
		return testdb.Query(t, address, `SELECT edition, (SELECT count(*) FROM territory) FROM boundary_edition`)
	}
	loadBoundaries(t, database, storetest.Boundaries(t, address, "2027-04"), true)
	loadBoundaries(t, database, storetest.Boundaries(t, address, "2027-04"), false)
	loadBoundaries(t, database, storetest.Boundaries(t, address, "2027-01"), false)
	wantEqual(t, editions(), [][]string{{"2027-04", "3"}})

	broken := storetest.Boundaries(t, address, "2028-01")
	broken.Territories[1].Outline = []byte{1, 2, 3}
	if loaded, err := database.LoadBoundaries(context.Background(), broken); err == nil || loaded {
		t.Errorf("an outline that does not read: got loaded %v and %v", loaded, err)
	}
	wantEqual(t, editions(), [][]string{{"2027-04", "3"}})
}

// The boundaries the program holds put real sites where they are, those near
// a border included, and cover the country without a gap.
func TestTheProgramsBoundaries(t *testing.T) {
	database, address := storetest.Open(t)
	edition, err := boundaries.Read()
	if err != nil {
		t.Fatal(err)
	}
	loadBoundaries(t, database, edition, true)

	// Labels and positions published on 23 December 2026, but for the two
	// enclaves and Vaduz: a point in each.
	for _, place := range []struct {
		name        string
		east, north float64
		want        string
	}{
		{"Swisscom BMAO", 2600640, 1199640, "Bern"},
		// 2 cm from Bottmingen.
		{"Sunrise BS002-5", 2611315, 1264157, "Basel"},
		{"Sunrise ZH645-4, across the Rhine", 2674679, 1269824, ""},
		{"Büsingen am Hochrhein", 2694212, 1283970, ""},
		{"Campione d'Italia", 2718657, 1092423, ""},
		{"Vaduz", 2757879, 1223405, ""},
	} {
		got := ""
		for _, row := range testdb.Query(t, address, `
			SELECT DISTINCT t.name FROM territory t JOIN territory_part USING (number)
			WHERE ST_Intersects(outline, ST_SetSRID(ST_MakePoint($1::float8, $2::float8), 2056))`, place.east, place.north) {
			got += row[0]
		}
		if got != place.want {
			t.Errorf("%s: got %q, want %q", place.name, got, place.want)
		}
	}
	// The area of Switzerland that the same file gives, 4,129,069 ha.
	area := testdb.Query(t, address, `SELECT round(sum(ST_Area(outline)) / 1e6) FROM territory_part`)
	wantEqual(t, area, [][]string{{"41291"}})
}
