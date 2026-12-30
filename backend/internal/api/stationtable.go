package api

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"
)

// Every station published today, as a table to download (decision 57).

func registerStationTable(humaAPI huma.API, h handlers) {
	huma.Register(humaAPI, huma.Operation{
		OperationID: "download-stations",
		Method:      http.MethodGet,
		Path:        "/v1/stations.csv",
		Summary:     "Every station published today, as CSV",
		Description: "Every site of the latest snapshot, one per line, ordered by label and position, " +
			"with all that the snapshot publishes about it. A CSV file (RFC 4180) in UTF-8, whose first " +
			"line names the columns: `id`, `name`, `operator` and `code`; `lat` and `lon`, the position " +
			"in WGS84; `east` and `north`, the same as published, in LV95; `kind`; `power_class`; " +
			"`technologies`, separated by spaces, such as `4G 5G`; `adaptive`, `true` or `false`; " +
			"`permit_type` and `permit_date`; `installation_limit_value`, in V/m; `first_seen`; " +
			"`published_at` and `sha256`, the snapshot; and `attribution`, the credit OFCOM's terms " +
			"require. Each value about the station is the one GET /v1/stations/{id} gives, `unknown` " +
			"included, and is empty where that one is null, absent or an empty list. One exception: a " +
			"`name` or `code` that a spreadsheet would run as a formula, because it starts with `=`, " +
			"`+`, `-`, `@`, a tab or a line break, has an apostrophe before it; `id` ends with the " +
			"label as published. Read the columns by " +
			"their names: others may be added. It is not paginated: the dataset bounds it, at about " +
			"23,000 sites.",
		Tags:      []string{"Stations"},
		Errors:    []int{http.StatusUnprocessableEntity, http.StatusServiceUnavailable},
		Responses: tableResponses(),
	}, h.downloadStations)
}

func (h handlers) downloadStations(ctx context.Context, _ *struct{}) (*tableOutput, error) {
	published, err := h.data.Published(ctx)
	if err != nil {
		return nil, h.internal(ctx, err)
	}
	if published.Snapshot == nil {
		return nil, noSnapshot()
	}
	publishedAt := published.Snapshot.PublishedAt.Format(time.RFC3339Nano)
	rows := make([][]string, 0, 1+len(published.Stations))
	rows = append(rows, []string{
		"id", "name", "operator", "code", "lat", "lon", "east", "north", "kind", "power_class",
		"technologies", "adaptive", "permit_type", "permit_date", "installation_limit_value",
		"first_seen", "published_at", "sha256", "attribution",
	})
	for _, item := range published.Stations {
		station, state := stationOf(item.Station), stateOf(item.State)
		technologies := make([]string, 0, len(state.Technologies))
		for _, technology := range state.Technologies {
			technologies = append(technologies, string(technology))
		}
		var adaptive, permitType, permitDate, limitValue string
		if state.Adaptive != nil {
			adaptive = strconv.FormatBool(*state.Adaptive)
		}
		if state.Permit != nil {
			permitType, permitDate = string(state.Permit.Type), state.Permit.Date
		}
		if state.InstallationLimitValue != nil {
			limitValue = decimal(*state.InstallationLimitValue)
		}
		rows = append(rows, []string{
			station.ID, notFormula(station.Name), string(station.Operator), notFormula(station.Code),
			decimal(station.Position.Latitude), decimal(station.Position.Longitude),
			decimal(station.LV95.East), decimal(station.LV95.North),
			string(state.Kind), string(state.PowerClass),
			strings.Join(technologies, " "), adaptive, permitType, permitDate, limitValue,
			station.FirstSeen.Format(time.RFC3339Nano), publishedAt, published.Snapshot.SHA256, Attribution,
		})
	}
	return h.table(ctx, "swisscoverage-stations.csv", rows)
}

// decimal writes a number in full, without exponent.
func decimal(value float64) string {
	return strconv.FormatFloat(value, 'f', -1, 64)
}

// notFormula returns a text of the source for a table's cell. A spreadsheet
// runs a cell that starts with one of these characters; an apostrophe before
// it makes it text.
func notFormula(text string) string {
	if text != "" && strings.ContainsRune("=+-@\t\r\n", rune(text[0])) {
		return "'" + text
	}
	return text
}
