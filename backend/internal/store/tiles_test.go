package store_test

import (
	"bytes"
	"context"
	"math"
	"strconv"
	"testing"
	"time"

	"github.com/mathieumaf/swisscoverage/backend/internal/ofcom"
	"github.com/mathieumaf/swisscoverage/backend/internal/store"
	"github.com/mathieumaf/swisscoverage/backend/internal/store/storetest"
)

// tiles reads the cells' tiles once each, decoded.
type tiles struct {
	t        *testing.T
	database *store.Store
	read     map[store.TileID]map[string]storetest.TileLayer
}

func (s *tiles) get(id store.TileID) map[string]storetest.TileLayer {
	s.t.Helper()
	if layers, ok := s.read[id]; ok {
		return layers
	}
	tile, err := s.database.CellTile(context.Background(), id)
	if err != nil {
		s.t.Fatal(err)
	}
	if tile.Snapshot == nil {
		s.t.Fatalf("tile %v: no snapshot", id)
	}
	layers, err := storetest.DecodeTile(tile.Tile)
	if err != nil {
		s.t.Fatalf("tile %v: %v", id, err)
	}
	for name, layer := range layers {
		if layer.Version != 2 || layer.Extent != 4096 {
			s.t.Errorf("tile %v, layer %s: version %d, extent %d", id, name, layer.Version, layer.Extent)
		}
	}
	s.read[id] = layers
	return layers
}

// where returns where a position is in a tile, in its units: within 0 and
// 4096 when it is in the tile.
func where(id store.TileID, position store.WGS84) (float64, float64) {
	x, y, unitX, unitY := storetest.TileOf(id.Z, position)
	return unitX + float64(x-id.X)*4096, unitY + float64(y-id.Y)*4096
}

// inTile says whether a position is in a tile or within its margin of 64
// units, the edges of the tile and of the margin being a hair away.
func inTile(id store.TileID, position store.WGS84) (inside, near bool) {
	x, y := where(id, position)
	within := func(value, low, high float64) bool { return value > low && value < high }
	const hair = 0.01
	if within(x, -64+hair, 4096+64-hair) && within(y, -64+hair, 4096+64-hair) {
		return true, false
	}
	return false, within(x, -64-hair, 4096+64+hair) && within(y, -64-hair, 4096+64+hair)
}

// near says whether a feature is where a position is, to the unit the tile
// rounds to.
func near(id store.TileID, feature storetest.TileFeature, position store.WGS84) bool {
	x, y := where(id, position)
	return math.Abs(float64(feature.X)-x) <= 0.5001 && math.Abs(float64(feature.Y)-y) <= 0.5001
}

// The cells of OFCOM's workbooks are in the tiles, each where it stands and
// with what the map needs; and nothing else is.
func TestCellTile(t *testing.T) {
	database, _ := storetest.Open(t)
	swisscomFile, swisscom := sample(t, ofcom.OperatorSwisscom, "2026-10-12", "2026-12-04")
	sunriseFile, sunrise := sample(t, ofcom.OperatorSunrise, "2026-09-02", "2026-12-04")
	loadCells(t, database, swisscomFile, swisscom)
	loadCells(t, database, sunriseFile, sunrise)

	// Before the first snapshot, no cell has a site: no tile.
	before, err := database.CellTile(context.Background(), store.TileID{Z: 6, X: 33, Y: 22})
	if err != nil || before.Snapshot != nil || len(before.Tile) != 0 {
		t.Fatalf("before the first snapshot: got %+v and %v", before, err)
	}

	// Sites of some of the samples' codes: one where its cells are, one 50 m
	// away, and one too far.
	load(t, database, storetest.Day1,
		storetest.Station("Swisscom HOSO", 2664925, 1224405),
		storetest.Station("Sunrise AG028-1", 2648322, 1246725),
		storetest.Station("Swisscom ZBEL", 2683575, 1247838),
	)
	cells := allCells(t, database).Cells
	if len(cells) != 45 {
		t.Fatalf("got %d cells, want 45", len(cells))
	}
	linked := map[store.NoSite]int{}
	for _, cell := range cells {
		linked[cell.NoSite]++
	}
	wantEqual(t, linked, map[store.NoSite]int{"": 7, store.NoSiteUnknownCode: 37, store.NoSiteTooFar: 1})

	read := &tiles{t: t, database: database, read: map[store.TileID]map[string]storetest.TileLayer{}}

	// From zoom 12, one feature per cell, in the tile that holds it and in
	// those whose margin it is in: every tile around each cell is read.
	for z := store.CellTileCellsZoom; z <= store.CellTileMaxZoom; z++ {
		for _, cell := range cells {
			x, y, _, _ := storetest.TileOf(z, cell.Position)
			for dx := -1; dx <= 1; dx++ {
				for dy := -1; dy <= 1; dy++ {
					read.get(store.TileID{Z: z, X: x + dx, Y: y + dy})
				}
			}
		}
	}
	seen := 0
	for id, layers := range read.read {
		if _, ok := layers["positions"]; ok || len(layers) > 1 {
			t.Errorf("tile %v: layers %v, want cells only", id, layers)
		}
		features := layers["cells"].Features
		want := 0
		for _, cell := range cells {
			inside, edge := inTile(id, cell.Position)
			if edge {
				t.Fatalf("cell %d of %s is on the edge of the margin of %v: move the tile", cell.Row, cell.Source.Operator, id)
			}
			if !inside {
				continue
			}
			want++
			found := 0
			for _, feature := range features {
				if feature.Properties["operator"] == string(cell.Source.Operator) &&
					feature.Properties["row"] == int64(cell.Row) {
					found++
					seen++
					checkCellFeature(t, id, feature, cell)
				}
			}
			if found != 1 {
				t.Errorf("tile %v: cell %d of %s is there %d times", id, cell.Row, cell.Source.Operator, found)
			}
		}
		if len(features) != want {
			t.Errorf("tile %v: got %d features, want %d", id, len(features), want)
		}
	}
	if seen < 3*len(cells) {
		t.Errorf("saw %d features, want each cell once at each zoom at least", seen)
	}

	// Below zoom 12, one feature per operator, code and position, at each
	// zoom, in the tile that holds it.
	type group struct {
		operator ofcom.Operator
		code     string
		lv95     ofcom.LV95
	}
	groups := map[group][]store.LinkedCell{}
	for _, cell := range cells {
		key := group{cell.Source.Operator, cell.Cell.Station, cell.LV95}
		groups[key] = append(groups[key], cell)
	}
	if len(groups) != 38 {
		t.Fatalf("got %d groups of cells, want 38", len(groups))
	}
	for z := store.CellTileMinZoom; z < store.CellTileCellsZoom; z++ {
		counted := 0
		for key, members := range groups {
			x, y, _, _ := storetest.TileOf(z, members[0].Position)
			id := store.TileID{Z: z, X: x, Y: y}
			layers := read.get(id)
			if _, ok := layers["cells"]; ok || len(layers) != 1 {
				t.Errorf("tile %v: layers %v, want positions only", id, layers)
			}
			var matched []storetest.TileFeature
			for _, feature := range layers["positions"].Features {
				if feature.Properties["operator"] == string(key.operator) && near(id, feature, members[0].Position) {
					matched = append(matched, feature)
				}
			}
			if len(matched) != 1 {
				t.Errorf("tile %v: %v is there %d times", id, key, len(matched))
				continue
			}
			want := map[string]any{
				"operator": string(key.operator),
				"file":     members[0].Source.Name,
				"received": members[0].Source.Received.Format(time.DateOnly),
				"cells":    int64(len(members)),
			}
			for _, cell := range members {
				if cell.Band != "" {
					want["band"+string(cell.Band)] = true
				}
				if cell.Technology != nil {
					want["technology"+string(*cell.Technology)] = true
				}
			}
			if members[0].Station == nil {
				want["noStation"] = string(members[0].NoSite)
			}
			wantEqual(t, matched[0].Properties, want)
		}
		for id, layers := range read.read {
			if id.Z == z {
				counted += len(layers["positions"].Features)
			}
		}
		// The margins may repeat a group in two tiles; at zoom 6, one
		// tile holds them all.
		if z == store.CellTileMinZoom && counted != len(groups) {
			t.Errorf("zoom %d: got %d features, want %d", z, counted, len(groups))
		}
	}

	// A tile is always the same bytes, so that its ETag is too.
	for _, id := range []store.TileID{{Z: 6, X: 33, Y: 22}, {Z: 12, X: 2132, Y: 1438}} {
		first, err := database.CellTile(context.Background(), id)
		if err != nil {
			t.Fatal(err)
		}
		second, err := database.CellTile(context.Background(), id)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(first.Tile, second.Tile) {
			t.Errorf("tile %v: two readings differ", id)
		}
	}

	// A tile without cells is empty; one that does not exist is refused.
	empty, err := database.CellTile(context.Background(), store.TileID{Z: 14, X: 0, Y: 0})
	if err != nil || empty.Snapshot == nil || len(empty.Tile) != 0 {
		t.Errorf("a tile without cells: got %+v and %v", empty, err)
	}
	for _, id := range []store.TileID{
		{Z: 5, X: 16, Y: 11}, {Z: 15, X: 0, Y: 0}, {Z: 6, X: 64, Y: 0}, {Z: 6, X: 0, Y: 64},
		{Z: 6, X: -1, Y: 0}, {Z: 6, X: 0, Y: -1}, {Z: -1, X: 0, Y: 0}, {Z: 64, X: 0, Y: 0},
	} {
		if _, err := database.CellTile(context.Background(), id); err == nil {
			t.Errorf("tile %v: no error", id)
		}
		if id.Valid() {
			t.Errorf("tile %v: valid", id)
		}
	}
}

// checkCellFeature checks what a tile says of a cell.
func checkCellFeature(t *testing.T, id store.TileID, feature storetest.TileFeature, cell store.LinkedCell) {
	t.Helper()
	if !near(id, feature, cell.Position) {
		x, y := where(id, cell.Position)
		t.Errorf("tile %v, cell %d: at %d,%d, want %.1f,%.1f", id, cell.Row, feature.X, feature.Y, x, y)
	}
	want := map[string]any{
		"operator": string(cell.Source.Operator),
		"file":     cell.Source.Name,
		"received": cell.Source.Received.Format(time.DateOnly),
		"row":      int64(cell.Row),
		"kind":     string(cell.Kind),
	}
	if cell.Band != "" {
		want["band"] = string(cell.Band)
	}
	if cell.Technology != nil {
		want["technology"] = string(*cell.Technology)
	}
	if cell.Azimuth != nil {
		want["azimuth"] = *cell.Azimuth
	}
	if cell.Station != nil {
		want["stationId"] = strconv.FormatFloat(cell.Station.LV95.East, 'f', -1, 64) + "_" +
			strconv.FormatFloat(cell.Station.LV95.North, 'f', -1, 64) + "_" + cell.Station.Name
	} else {
		want["noStation"] = string(cell.NoSite)
	}
	wantEqual(t, feature.Properties, want)
}
