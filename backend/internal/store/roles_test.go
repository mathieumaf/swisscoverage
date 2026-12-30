package store_test

import (
	"context"
	"errors"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/mathieumaf/swisscoverage/backend/internal/ofcom"
	"github.com/mathieumaf/swisscoverage/backend/internal/store"
	"github.com/mathieumaf/swisscoverage/backend/internal/store/storetest"
)

// asRole returns address with each of its connections working as role, as a
// program that logs in as that role does. The test's role, which may do
// anything, keeps the right to switch.
func asRole(t *testing.T, address, role string) string {
	t.Helper()
	parsed, err := url.Parse(address)
	if err != nil {
		t.Fatal(err)
	}
	values := parsed.Query()
	values.Set("options", "-c role="+role)
	// The driver reads %20 as a space, and + as itself.
	parsed.RawQuery = strings.ReplaceAll(values.Encode(), "+", "%20")
	return parsed.String()
}

// refused runs each statement as role and fails the test for one the
// database does not refuse for lack of privilege.
func refused(t *testing.T, address, role string, statements ...string) {
	t.Helper()
	ctx := context.Background()
	conn, err := pgx.Connect(ctx, asRole(t, address, role))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close(ctx)
	for _, statement := range statements {
		_, err := conn.Exec(ctx, statement)
		var pgErr *pgconn.PgError
		if !errors.As(err, &pgErr) || pgErr.Code != "42501" {
			t.Errorf("%s as %s: got %v, want a refusal for lack of privilege", statement, role, err)
		}
	}
}

// The import's role adds snapshots, sites and periods, and ends periods.
func TestTheImportsRoleLoadsSnapshots(t *testing.T) {
	_, address := storetest.Open(t)
	ingest, err := store.Open(context.Background(), asRole(t, address, "swisscoverage_ingest"))
	if err != nil {
		t.Fatal(err)
	}
	defer ingest.Close()

	if err := ingest.CheckSchema(context.Background()); err != nil {
		t.Fatal(err)
	}
	load(t, ingest, storetest.Day1, bifo, dibh)
	moved := storetest.With(bifo, func(s *ofcom.MobileStation) { s.PowerClass = ofcom.PowerHigh })
	loaded := load(t, ingest, storetest.Day2, moved, salt)
	wantEqual(t, loaded, store.Loaded{Appeared: 1, Disappeared: 1, Changed: 1})
	if _, err := ingest.Snapshots(context.Background()); err != nil {
		t.Fatal(err)
	}
}

// The import's role adds files of cells, and lists those loaded.
func TestTheImportsRoleLoadsCells(t *testing.T) {
	_, address := storetest.Open(t)
	ingest, err := store.Open(context.Background(), asRole(t, address, "swisscoverage_ingest"))
	if err != nil {
		t.Fatal(err)
	}
	defer ingest.Close()

	loadWorkbook(t, ingest, ofcom.OperatorSwisscom, "2026-10-12", "2026-12-04",
		storetest.Cell("BIFO 1A", 2676878, 1246069))
	file, parsed := storetest.Workbook(ofcom.OperatorSwisscom, "2026-10-12", "2026-12-04",
		storetest.Cell("BIFO 1A", 2676878, 1246069))
	if _, err := ingest.LoadCellFile(context.Background(), file, parsed); !errors.Is(err, store.ErrFileAlreadyLoaded) {
		t.Errorf("loaded twice: got %v", err)
	}
	if files, err := ingest.CellFiles(context.Background()); err != nil || len(files) != 1 {
		t.Errorf("files: got %d and %v, want 1", len(files), err)
	}
}

// The import's role cannot change what is recorded, other than ending a
// period, nor the schema.
func TestTheImportsRoleRewritesNothing(t *testing.T) {
	database, address := storetest.Open(t)
	load(t, database, storetest.Day1, bifo)

	refused(t, address, "swisscoverage_ingest",
		`UPDATE station_state SET kind = 'indoor'`,
		`UPDATE station_state SET valid_from = valid_from - interval '1 day'`,
		`UPDATE station SET name = 'Another'`,
		`UPDATE snapshot SET sites = 0`,
		`DELETE FROM station_state`,
		`DELETE FROM snapshot`,
		`TRUNCATE station_state`,
		`DELETE FROM schema_migration`,
		`CREATE TABLE another (id integer)`,
		`DROP VIEW current_station`,
		`ALTER TABLE station DROP COLUMN code`,
	)
}

// Nor can it change or remove a file of cells, or a cell, once added.
func TestTheImportsRoleRewritesNoCell(t *testing.T) {
	database, address := storetest.Open(t)
	loadWorkbook(t, database, ofcom.OperatorSwisscom, "2026-10-12", "2026-12-04",
		storetest.Cell("BIFO 1A", 2676878, 1246069))

	refused(t, address, "swisscoverage_ingest",
		`UPDATE cell_file SET rows = 0`,
		`UPDATE cell SET band = '700'`,
		`DELETE FROM cell`,
		`DELETE FROM cell_file`,
		`TRUNCATE cell`,
		`SELECT count(*) FROM cell`,
		`DROP VIEW current_cell`,
		`DROP FUNCTION cell_site`,
	)
}

// The API's role reads everything the API serves, and writes nothing, even on
// a connection that is not read-only.
func TestTheAPIsRoleOnlyReads(t *testing.T) {
	database, address := storetest.Open(t)
	load(t, database, storetest.Day1, bifo, dibh)
	loadWorkbook(t, database, ofcom.OperatorSwisscom, "2026-10-12", "2026-12-04",
		storetest.Cell("BIFO 1A", bifo.LV95.East, bifo.LV95.North))

	api, err := store.OpenReadOnly(context.Background(), asRole(t, address, "swisscoverage_api"), time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer api.Close()
	ctx := context.Background()
	if err := api.CheckSchema(ctx); err != nil {
		t.Fatal(err)
	}
	if published, err := api.Published(ctx); err != nil || len(published.Stations) != 2 {
		t.Errorf("published: got %d stations and %v, want 2", len(published.Stations), err)
	}
	around := &store.Around{Center: store.WGS84{Latitude: 46.948, Longitude: 7.4474}, Radius: 50_000}
	if _, err := api.Search(ctx, store.Search{Around: around, Page: store.Page{Limit: 10}}); err != nil {
		t.Errorf("search: %v", err)
	}
	site := store.Site{Name: bifo.Name, LV95: bifo.LV95}
	if _, found, err := api.History(ctx, site, store.Page{Limit: 10}); err != nil || !found {
		t.Errorf("history: got found %v and %v, want the site", found, err)
	}
	if _, err := api.Counts(ctx); err != nil {
		t.Errorf("counts: %v", err)
	}
	if _, err := api.SnapshotPage(ctx, store.Page{Limit: 10}); err != nil {
		t.Errorf("snapshots: %v", err)
	}
	if cells, _, err := api.StationCells(ctx, site, store.Page{Limit: 10}); err != nil || len(cells.Cells) != 1 {
		t.Errorf("a station's cells: got %d and %v, want 1", len(cells.Cells), err)
	}
	if _, err := api.SearchCells(ctx, store.CellSearch{Around: around, Page: store.Page{Limit: 10}}); err != nil {
		t.Errorf("cells around a point: %v", err)
	}
	box := &store.Box{West: 5, South: 45, East: 11, North: 48.5}
	found, err := api.SearchCells(ctx, store.CellSearch{Box: box, Page: store.Page{Limit: 10}})
	if err != nil || len(found.Cells) != 1 || found.Cells[0].Station == nil {
		t.Fatalf("cells in a box: got %+v and %v, want 1 with its site", found.Cells, err)
	}
	if files, err := api.CellFilePage(ctx, store.Page{Limit: 10}); err != nil || files.Total != 1 {
		t.Errorf("files of cells: got %+v and %v, want 1", files, err)
	}
	if counts, err := api.CellCounts(ctx); err != nil || len(counts.Technologies) != 1 {
		t.Errorf("counts of cells: got %+v and %v, want those of 1 operator", counts, err)
	}
	if _, err := database.LoadBoundaries(ctx, storetest.Boundaries(t, address, "2027-01")); err != nil {
		t.Fatal(err)
	}
	if counts, err := api.TerritoryCounts(ctx); err != nil || len(counts.Territories) != 3 {
		t.Errorf("counts by territory: got %+v and %v, want 3 territories", counts, err)
	}
	// Both layers of the tiles, with the whole country in one.
	x, y, _, _ := storetest.TileOf(14, found.Cells[0].Position)
	for _, id := range []store.TileID{{Z: 6, X: 33, Y: 22}, {Z: 14, X: x, Y: y}} {
		if tile, err := api.CellTile(ctx, id); err != nil || len(tile.Tile) == 0 {
			t.Errorf("tile %v: got %d bytes and %v, want the cell", id, len(tile.Tile), err)
		}
	}

	refused(t, address, "swisscoverage_api",
		`INSERT INTO snapshot (published_at, sha256, sites) VALUES (now(), repeat('0', 64), 0)`,
		`UPDATE station_state SET valid_to = now()`,
		`DELETE FROM station`,
		`SELECT count(*) FROM incoming_station`,
		`CREATE TABLE another (id integer)`,
		`INSERT INTO cell_file (operator, state_date, received, name, sha256, original_sha256, rows, cells)
		 VALUES ('salt', '2026-12-01', '2026-12-01', 'x', repeat('0', 64), repeat('1', 64), 0, 0)`,
		`INSERT INTO cell (file_id, sheet_row, address, note, code, station_code, cell_code, east, north,
		                   horizontal_diagram, vertical_diagram, canton, kind)
		 SELECT id, 99, '', '', '', '', '', 2600000, 1200000, '', '', '', 'unknown' FROM cell_file`,
		`UPDATE cell SET band = '700'`,
		`DELETE FROM cell_file`,
		`UPDATE territory SET canton = 'ZH'`,
		`DELETE FROM territory_part`,
		`DELETE FROM boundary_edition`,
	)
}
