package api_test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/mathieumaf/swisscoverage/backend/internal/ofcom"
	"github.com/mathieumaf/swisscoverage/backend/internal/store/storetest"
)

// changedStations loads two snapshots: Bern's Swisscom site gains power and
// moves by 5 m, Zurich's changes in place, Lugano's leaves and Bern's Salt
// site arrives.
func changedStations(f *fixture) {
	moved := storetest.With(bernA, func(s *ofcom.MobileStation) {
		s.LV95.East += 3
		s.LV95.North += 4
		s.PowerClass = ofcom.PowerHigh
	})
	changed := storetest.With(zurich, func(s *ofcom.MobileStation) { s.Permit = nil })
	f.load(storetest.Day1, bernA, zurich, lugano)
	f.load(storetest.Day2, moved, changed, bernB)
}

func TestListChanges(t *testing.T) {
	f := newAPI(t)
	changedStations(f)

	response, _ := f.get("/v1/changes?from=2026-11-23&to=2026-11-24")
	wantEqual(t, "Content-Type", response.Header.Get("Content-Type"), "application/geo+json")
	list := f.getJSON("/v1/changes?from=2026-11-23&to=2026-11-24", http.StatusOK)
	wantEqual(t, "attribution", list["attribution"], any("Source: Federal Office of Communications OFCOM"))
	wantEqual(t, "from", list["from"].(map[string]any)["publishedAt"], any("2026-11-23T22:01:35.611529Z"))
	wantEqual(t, "to", list["to"].(map[string]any)["publishedAt"], any("2026-11-24T22:01:55.936174Z"))
	wantEqual(t, "ids", ids(list["features"]), []string{
		"2600680_1199620_Salt BE_0001A", "2717696_1102456_Salt TI_3787A",
		"2683328_1247916_Sunrise ZH601-1", "2600643_1199644_Swisscom BMAO",
	})

	// The states are those the station's own response holds.
	period := func(id string, index int) map[string]any {
		history := f.getJSON("/v1/stations/"+strings.ReplaceAll(id, " ", "%20"), http.StatusOK)
		state := history["periods"].([]any)[index].(map[string]any)
		delete(state, "from")
		delete(state, "to")
		return state
	}
	properties := func(index int) map[string]any {
		return list["features"].([]any)[index].(map[string]any)["properties"].(map[string]any)
	}
	wantEqual(t, "appeared", properties(0), map[string]any{
		"name": "Salt BE_0001A", "operator": "salt", "change": "appeared", "differences": []any{},
		"after": period("2600680_1199620_Salt BE_0001A", 0),
	})
	wantEqual(t, "disappeared", properties(1), map[string]any{
		"name": "Salt TI_3787A", "operator": "salt", "change": "disappeared", "differences": []any{},
		"before": period("2717696_1102456_Salt TI_3787A", 0),
	})
	wantEqual(t, "changed", properties(2), map[string]any{
		"name": "Sunrise ZH601-1", "operator": "sunrise", "change": "changed", "differences": []any{"permit"},
		"before": period("2683328_1247916_Sunrise ZH601-1", 1),
		"after":  period("2683328_1247916_Sunrise ZH601-1", 0),
	})
	old := f.getJSON("/v1/stations/2600640_1199640_Swisscom%20BMAO", http.StatusOK)["position"].(map[string]any)
	wantEqual(t, "moved", properties(3), map[string]any{
		"name": "Swisscom BMAO", "operator": "swisscom", "change": "moved", "differences": []any{"powerClass"},
		"before": period("2600640_1199640_Swisscom BMAO", 0),
		"after":  period("2600643_1199644_Swisscom BMAO", 0),
		"movedFrom": map[string]any{
			"id": "2600640_1199640_Swisscom BMAO", "coordinates": []any{old["lon"], old["lat"]}, "distance": 5.0,
		},
	})

	// Nothing published in between: an empty list, not null.
	none := f.getJSON("/v1/changes?from=2026-11-24", http.StatusOK)
	wantEqual(t, "no change", none["features"], any([]any{}))
}

func TestCountChanges(t *testing.T) {
	f := newAPI(t)
	changedStations(f)

	// Without `to`, up to the latest snapshot.
	counts := f.getJSON("/v1/changes/counts?from=2026-11-23", http.StatusOK)
	wantEqual(t, "to", counts["to"].(map[string]any)["publishedAt"], any("2026-11-24T22:01:55.936174Z"))
	wantEqual(t, "stations", counts["stations"], any(map[string]any{
		"appeared": 1.0, "disappeared": 1.0, "moved": 1.0, "movedAndChanged": 1.0, "changed": 1.0,
	}))
	row := func(operator string, appeared, disappeared, moved, changed float64) map[string]any {
		return map[string]any{
			"value": operator, "appeared": appeared, "disappeared": disappeared,
			"moved": moved, "movedAndChanged": moved, "changed": changed,
		}
	}
	wantEqual(t, "operators", counts["operators"], any([]any{
		row("swisscom", 0, 0, 1, 0), row("sunrise", 0, 0, 0, 1), row("salt", 1, 1, 0, 0),
		row("sbb", 0, 0, 0, 0), row("other", 0, 0, 0, 0),
	}))
}

func TestChangesRefuseWhatTheyCannotAnswer(t *testing.T) {
	f := newAPI(t)
	f.load(storetest.Day1, bernA)
	for _, path := range []string{"/v1/changes", "/v1/changes/counts"} {
		for query, message := range map[string]string{
			"":                              "required query parameter is missing",
			"from=2026-11-22":               "the first snapshot was published on 2026-11-23",
			"from=2026-11-24&to=2026-11-23": "to may not be before from",
			"from=2026-02-30":               "date",
			"from=2026-11-23&to=today":      "date",
			"from=2026-11-23&to=":           "empty",
			"from=2026-11-23&operator=salt": "unknown query parameter",
		} {
			response, body := f.get(path + "?" + query)
			if response.StatusCode != http.StatusUnprocessableEntity || !strings.Contains(string(body), message) {
				t.Errorf("%s?%s: got status %d: %s", path, query, response.StatusCode, body)
			}
		}
	}
}
