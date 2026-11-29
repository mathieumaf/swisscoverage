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

// The API's role reads everything the API serves, and writes nothing, even on
// a connection that is not read-only.
func TestTheAPIsRoleOnlyReads(t *testing.T) {
	database, address := storetest.Open(t)
	load(t, database, storetest.Day1, bifo, dibh)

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

	refused(t, address, "swisscoverage_api",
		`INSERT INTO snapshot (published_at, sha256, sites) VALUES (now(), repeat('0', 64), 0)`,
		`UPDATE station_state SET valid_to = now()`,
		`DELETE FROM station`,
		`SELECT count(*) FROM incoming_station`,
		`CREATE TABLE another (id integer)`,
	)
}
