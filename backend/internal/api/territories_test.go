package api_test

import (
	"context"
	"encoding/csv"
	"net/http"
	"strings"
	"testing"

	"github.com/mathieumaf/swisscoverage/backend/internal/store/storetest"
	"github.com/mathieumaf/swisscoverage/backend/internal/testdb"
)

const bothCredits = "Source: Federal Office of Communications OFCOM; © swisstopo"

// loadBoundaries loads Bern, its lake and Zurich.
func (f *fixture) loadBoundaries() {
	f.t.Helper()
	// Any database with PostGIS writes the outlines.
	edition := storetest.Boundaries(f.t, testdb.New(f.t), "2027-01")
	if _, err := f.database.LoadBoundaries(context.Background(), edition); err != nil {
		f.t.Fatal(err)
	}
}

func TestCountsByCanton(t *testing.T) {
	f := newAPI(t)
	f.getJSON("/v1/stations/counts/cantons", http.StatusServiceUnavailable)
	f.load(storetest.Day1, bernA, bernB, zurich, lugano)
	f.getJSON("/v1/stations/counts/cantons", http.StatusServiceUnavailable)
	f.loadBoundaries()

	counts := f.getJSON("/v1/stations/counts/cantons", http.StatusOK)
	wantEqual(t, "attribution", counts["attribution"], any("Source: Federal Office of Communications OFCOM"))
	wantEqual(t, "boundaries", counts["boundaries"], any(map[string]any{"edition": "2027-01", "attribution": "© swisstopo"}))
	cantons := counts["cantons"].([]any)
	wantEqual(t, "cantons", len(cantons), 26)
	technologies := func(g2, g3, g4, g5 float64) []any {
		row := func(value string, stations float64) any {
			return map[string]any{"value": value, "stations": stations}
		}
		return []any{row("2G", g2), row("3G", g3), row("4G", g4), row("5G", g5)}
	}
	operator := func(value string, stations float64, technologies []any) any {
		return map[string]any{"value": value, "stations": stations, "technologies": technologies}
	}
	none := technologies(0, 0, 0, 0)
	wantEqual(t, "Bern", cantons[1], any(map[string]any{
		"canton": "BE", "stations": 2.0, "technologies": technologies(1, 0, 1, 1),
		"operators": []any{
			operator("swisscom", 1, technologies(0, 0, 1, 1)), operator("sunrise", 0, none),
			operator("salt", 1, technologies(1, 0, 0, 0)), operator("sbb", 0, none), operator("other", 0, none),
		},
	}))
	// The test's boundaries leave Lugano out: it counts apart, and no site is
	// lost.
	total := counts["outside"].(map[string]any)["stations"].(float64)
	wantEqual(t, "outside", total, 1)
	for _, canton := range cantons {
		total += canton.(map[string]any)["stations"].(float64)
	}
	wantEqual(t, "total", any(total), counts["snapshot"].(map[string]any)["sites"])
}

func TestCountsByMunicipality(t *testing.T) {
	f := newAPI(t)
	f.load(storetest.Day1, bernA, bernB, zurich, lugano)
	f.loadBoundaries()

	counts := f.getJSON("/v1/stations/counts/municipalities?canton=BE", http.StatusOK)
	wantEqual(t, "canton", counts["canton"], any("BE"))
	var got []any
	for _, item := range counts["municipalities"].([]any) {
		one := item.(map[string]any)
		got = append(got, one["number"], one["name"], one["kind"], one["stations"], len(one["operators"].([]any)))
	}
	wantEqual(t, "municipalities", got, []any{
		351.0, "Bern", "municipality", 2.0, 5, 9073.0, "Thunersee", "cantonal", 0.0, 5,
	})
	for _, query := range []string{"", "?canton=XX", "?canton=be", "?canton=", "?canton=BE,ZH"} {
		f.getJSON("/v1/stations/counts/municipalities"+query, http.StatusUnprocessableEntity)
	}
}

func TestDownloadCountsByPlace(t *testing.T) {
	f := newAPI(t)
	f.load(storetest.Day1, bernA, bernB, zurich, lugano)
	f.loadBoundaries()
	table := func(name string) [][]string {
		t.Helper()
		response, body := f.get("/v1/stations/counts/" + name + ".csv")
		wantEqual(t, "status", response.StatusCode, http.StatusOK)
		file := map[string]string{"cantons": "canton", "municipalities": "municipality"}[name]
		wantEqual(t, "Content-Disposition", response.Header.Get("Content-Disposition"),
			`attachment; filename="swisscoverage-`+file+`-counts.csv"`)
		rows, err := csv.NewReader(strings.NewReader(string(body))).ReadAll()
		if err != nil {
			t.Fatal(err)
		}
		return rows
	}
	snapshot := []string{"2026-11-23T22:01:35.611529Z", strings.Repeat("0", 60) + "1123", "2027-01"}
	line := func(values ...string) []string {
		return append(append(append([]string{}, snapshot...), values...), bothCredits)
	}

	cantons := table("cantons")
	wantEqual(t, "columns", cantons[0], []string{
		"published_at", "sha256", "boundaries", "canton", "operator", "stations",
		"stations_2g", "stations_3g", "stations_4g", "stations_5g", "attribution",
	})
	wantEqual(t, "cantons", len(cantons), 1+27*6)
	wantEqual(t, "Bern", cantons[7], line("BE", "all", "2", "1", "0", "1", "1"))
	wantEqual(t, "Bern's Salt", cantons[10], line("BE", "salt", "1", "1", "0", "0", "0"))
	wantEqual(t, "outside", cantons[1+26*6], line("outside", "all", "1", "0", "0", "1", "1"))

	municipalities := table("municipalities")
	wantEqual(t, "columns", municipalities[0], []string{
		"published_at", "sha256", "boundaries", "canton", "number", "kind", "name", "operator", "stations",
		"stations_2g", "stations_3g", "stations_4g", "stations_5g", "attribution",
	})
	wantEqual(t, "municipalities", len(municipalities), 1+4*6)
	wantEqual(t, "Zurich", municipalities[1], line("ZH", "261", "municipality", "Zürich", "all", "1", "0", "0", "1", "1"))
	wantEqual(t, "outside", municipalities[19], line("outside", "", "", "", "all", "1", "0", "0", "1", "1"))
}
