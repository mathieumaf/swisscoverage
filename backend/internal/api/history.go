package api

import (
	"bytes"
	"context"
	"encoding/csv"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/mathieumaf/swisscoverage/backend/internal/ofcom"
	"github.com/mathieumaf/swisscoverage/backend/internal/store"
)

// How many sites each snapshot shows, for charts and spreadsheets
// (decision 54).

// csvContentType is the media type of the tables to download.
const csvContentType = "text/csv; charset=utf-8"

// allOperators is what a table writes for the operators together.
const allOperators = "all"

func registerHistory(humaAPI huma.API, h handlers) {
	const what = "How many sites each snapshot publishes, the oldest snapshot first: in all, for " +
		"each operator, for each technology, and for each technology of each operator. A site counts once for each of its " +
		"technologies, so theirs do not add up to the number of sites. Every operator and technology " +
		"is listed, with zero when no site has it. OFCOM may publish no snapshot on a day. "
	const bound = "It is not paginated: the number of snapshots bounds it, usually one a day."

	huma.Register(humaAPI, huma.Operation{
		OperationID: "list-station-counts",
		Method:      http.MethodGet,
		Path:        "/v1/stations/counts/history",
		Summary:     "Counts of stations over time",
		Description: what + "GET /v1/stations/counts/history.csv gives the same as a table. " + bound,
		Tags:        []string{"Stations"},
		Errors:      []int{http.StatusUnprocessableEntity, http.StatusServiceUnavailable},
	}, h.listStationCounts)

	huma.Register(humaAPI, huma.Operation{
		OperationID: "download-station-counts",
		Method:      http.MethodGet,
		Path:        "/v1/stations/counts/history.csv",
		Summary:     "Counts of stations over time, as CSV",
		Description: what + "A CSV file (RFC 4180) in UTF-8, whose first line names the columns: " +
			"`published_at` and `sha256`, the snapshot; `operator`; `stations`, its number of sites; " +
			"one column per technology, such as `stations_5g`; and `attribution`, the credit OFCOM's " +
			"terms require. Each snapshot has one line per operator, after one whose operator is " +
			"`" + allOperators + "`, for all of them together. Read the columns by their names: " +
			"others may be added. " + bound,
		Tags:      []string{"Stations"},
		Errors:    []int{http.StatusUnprocessableEntity, http.StatusServiceUnavailable},
		Responses: tableResponses(),
	}, h.downloadStationCounts)
}

// OperatorStations is how many stations one operator runs.
type OperatorStations struct {
	Value        Operator          `json:"value"`
	Stations     int               `json:"stations" minimum:"0"`
	Technologies []TechnologyCount `json:"technologies"`
}

// SnapshotStations is how many stations one snapshot publishes.
type SnapshotStations struct {
	Snapshot     Snapshot           `json:"snapshot" doc:"The snapshot these counts come from."`
	Stations     int                `json:"stations" minimum:"0" doc:"How many sites the snapshot publishes."`
	Technologies []TechnologyCount  `json:"technologies" doc:"Every operator's together."`
	Operators    []OperatorStations `json:"operators"`
}

// StationCountHistory is how many stations every snapshot publishes.
type StationCountHistory struct {
	Attribution string             `json:"attribution" doc:"The credit OFCOM's terms require."`
	Snapshots   []SnapshotStations `json:"snapshots" doc:"The oldest first."`
}

type listStationCountsOutput struct {
	Body StationCountHistory
}

// countsHistory reads the counts, or returns the error to answer.
func (h handlers) countsHistory(ctx context.Context) ([]store.SnapshotCounts, error) {
	history, err := h.data.CountsHistory(ctx)
	if err != nil {
		return nil, h.internal(ctx, err)
	}
	if len(history) == 0 {
		return nil, noSnapshot()
	}
	return history, nil
}

func (h handlers) listStationCounts(ctx context.Context, _ *struct{}) (*listStationCountsOutput, error) {
	history, err := h.countsHistory(ctx)
	if err != nil {
		return nil, err
	}
	result := StationCountHistory{
		Attribution: Attribution,
		Snapshots:   make([]SnapshotStations, 0, len(history)),
	}
	for _, counts := range history {
		item := SnapshotStations{
			Snapshot:     snapshotOf(counts.Snapshot),
			Stations:     counts.All.Stations,
			Technologies: technologyCounts(counts.All),
		}
		for _, operator := range ofcom.Operators() {
			tally := counts.Operators[operator]
			item.Operators = append(item.Operators, OperatorStations{
				Value: Operator(operator), Stations: tally.Stations, Technologies: technologyCounts(tally),
			})
		}
		result.Snapshots = append(result.Snapshots, item)
	}
	return &listStationCountsOutput{Body: result}, nil
}

func technologyCounts(tally store.Tally) []TechnologyCount {
	var counts []TechnologyCount
	for _, value := range ofcom.Technologies() {
		counts = append(counts, TechnologyCount{Value: Technology(value), Stations: tally.Technologies[value]})
	}
	return counts
}

func (h handlers) downloadStationCounts(ctx context.Context, _ *struct{}) (*tableOutput, error) {
	history, err := h.countsHistory(ctx)
	if err != nil {
		return nil, err
	}
	header := append([]string{"published_at", "sha256", "operator", "stations"}, technologyColumns("stations_")...)
	rows := [][]string{append(header, "attribution")}
	for _, counts := range history {
		row := func(operator string, tally store.Tally) {
			line := []string{
				counts.Snapshot.PublishedAt.Format(time.RFC3339Nano), counts.Snapshot.SHA256,
				operator, strconv.Itoa(tally.Stations),
			}
			for _, technology := range ofcom.Technologies() {
				line = append(line, strconv.Itoa(tally.Technologies[technology]))
			}
			rows = append(rows, append(line, Attribution))
		}
		row(allOperators, counts.All)
		for _, operator := range ofcom.Operators() {
			row(string(operator), counts.Operators[operator])
		}
	}
	return h.table(ctx, "swisscoverage-station-counts.csv", rows)
}

// technologyColumns names a table's column of each technology.
func technologyColumns(prefix string) []string {
	var columns []string
	for _, technology := range ofcom.Technologies() {
		columns = append(columns, prefix+strings.ToLower(string(technology)))
	}
	return columns
}

// tableOutput is a table to download, as CSV.
type tableOutput struct {
	ContentType        string `header:"Content-Type" hidden:"true"`
	ContentDisposition string `header:"Content-Disposition" hidden:"true"`
	Body               []byte
}

// table answers rows, the first being the header, as a file of that name.
func (h handlers) table(ctx context.Context, name string, rows [][]string) (*tableOutput, error) {
	var body bytes.Buffer
	writer := csv.NewWriter(&body)
	writer.UseCRLF = true
	if err := writer.WriteAll(rows); err != nil {
		return nil, h.internal(ctx, err)
	}
	return &tableOutput{
		ContentType:        csvContentType,
		ContentDisposition: `attachment; filename="` + name + `"`,
		Body:               body.Bytes(),
	}, nil
}

// tableResponses describes a table in the contract.
func tableResponses() map[string]*huma.Response {
	return map[string]*huma.Response{
		"200": {
			Description: "The table.",
			Content: map[string]*huma.MediaType{
				"text/csv": {Schema: &huma.Schema{Type: huma.TypeString}},
			},
		},
	}
}
