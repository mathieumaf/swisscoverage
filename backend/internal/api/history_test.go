package api_test

import (
	"encoding/csv"
	"net/http"
	"strings"
	"testing"

	"github.com/mathieumaf/swisscoverage/backend/internal/store/storetest"
)

func TestStationCountHistory(t *testing.T) {
	f := newAPI(t)
	f.load(storetest.Day1, bernA, zurich)
	f.load(storetest.Day2, bernA, bernB, zurich, lugano)

	history := f.getJSON("/v1/stations/counts/history", http.StatusOK)
	wantEqual(t, "attribution", history["attribution"], any("Source: Federal Office of Communications OFCOM"))
	snapshots := history["snapshots"].([]any)
	wantEqual(t, "snapshots", len(snapshots), 2)

	technologies := func(g2, g3, g4, g5 float64) []any {
		row := func(value string, stations float64) any {
			return map[string]any{"value": value, "stations": stations}
		}
		return []any{row("2G", g2), row("3G", g3), row("4G", g4), row("5G", g5)}
	}
	operator := func(value string, stations float64, technologies []any) any {
		return map[string]any{"value": value, "stations": stations, "technologies": technologies}
	}
	// The oldest first, every operator and technology listed.
	wantEqual(t, "first", snapshots[0], any(map[string]any{
		"snapshot": map[string]any{
			"publishedAt": "2026-11-23T22:01:35.611529Z", "sha256": strings.Repeat("0", 60) + "1123", "sites": 2.0,
		},
		"stations": 2.0, "technologies": technologies(0, 0, 2, 2),
		"operators": []any{
			operator("swisscom", 1, technologies(0, 0, 1, 1)), operator("sunrise", 1, technologies(0, 0, 1, 1)),
			operator("salt", 0, technologies(0, 0, 0, 0)), operator("sbb", 0, technologies(0, 0, 0, 0)),
			operator("other", 0, technologies(0, 0, 0, 0)),
		},
	}))

	// The latest is what the counts of today say.
	latest, today := snapshots[1].(map[string]any), f.getJSON("/v1/stations/counts", http.StatusOK)
	for _, member := range []string{"snapshot", "stations", "technologies"} {
		wantEqual(t, member, latest[member], today[member])
	}
	wantEqual(t, "salt", latest["operators"].([]any)[2], operator("salt", 2, technologies(1, 0, 1, 1)))
}

func TestDownloadStationCounts(t *testing.T) {
	f := newAPI(t)
	f.load(storetest.Day1, bernA)
	f.load(storetest.Day2, bernA, bernB)

	response, body := f.get("/v1/stations/counts/history.csv")
	wantEqual(t, "status", response.StatusCode, http.StatusOK)
	wantEqual(t, "Content-Type", response.Header.Get("Content-Type"), "text/csv; charset=utf-8")
	wantEqual(t, "Content-Disposition", response.Header.Get("Content-Disposition"),
		`attachment; filename="swisscoverage-station-counts.csv"`)
	rows, err := csv.NewReader(strings.NewReader(string(body))).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	wantEqual(t, "rows", len(rows), 1+2*6)
	wantEqual(t, "columns", rows[0], []string{
		"published_at", "sha256", "operator", "stations",
		"stations_2g", "stations_3g", "stations_4g", "stations_5g", "attribution",
	})
	line := func(operator string, counts ...string) []string {
		snapshot := []string{"2026-11-24T22:01:55.936174Z", strings.Repeat("0", 60) + "1124", operator}
		return append(append(snapshot, counts...), "Source: Federal Office of Communications OFCOM")
	}
	wantEqual(t, "latest snapshot", rows[7:], [][]string{
		line("all", "2", "1", "0", "1", "1"), line("swisscom", "1", "0", "0", "1", "1"),
		line("sunrise", "0", "0", "0", "0", "0"), line("salt", "1", "1", "0", "0", "0"),
		line("sbb", "0", "0", "0", "0", "0"), line("other", "0", "0", "0", "0", "0"),
	})
}
