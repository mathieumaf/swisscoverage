package api

import (
	"context"
	"net/http"
	"strconv"

	"github.com/danielgtaylor/huma/v2"

	"github.com/mathieumaf/swisscoverage/backend/internal/ofcom"
	"github.com/mathieumaf/swisscoverage/backend/internal/store"
)

// How many cells each operator's latest file holds (decision 56).

func registerCellCounts(humaAPI huma.API, h handlers) {
	const what = "How many cells the latest file of each operator holds, in all and for each " +
		"technology. A cell is a row of the file: one frequency of an antenna, in one direction. An " +
		"antenna that transmits on several frequencies counts once for each, so this is not a number " +
		"of antennas. A cell whose technology is blank or not recognised counts only in all. "

	huma.Register(humaAPI, huma.Operation{
		OperationID: "count-cells",
		Method:      http.MethodGet,
		Path:        "/v1/cells/counts",
		Summary:     "Counts of cells",
		Description: what + "The files do not all describe the same day: each operator's says which. " +
			"GET /v1/cells/counts.csv gives the same as a table.",
		Tags:   []string{"Cells"},
		Errors: []int{http.StatusUnprocessableEntity, http.StatusServiceUnavailable},
	}, h.countCells)

	huma.Register(humaAPI, huma.Operation{
		OperationID: "download-cell-counts",
		Method:      http.MethodGet,
		Path:        "/v1/cells/counts.csv",
		Summary:     "Counts of cells, as CSV",
		Description: what + "A CSV file (RFC 4180) in UTF-8, whose first line names the columns: " +
			"`operator`; `file`, `state`, `received` and `sha256`, the file and its days, as " +
			"GET /v1/cells/files gives them; `cells`, its number of cells; one column per technology, " +
			"such as `cells_5g`; and `attribution`, the credit for the antenna database. An operator " +
			"without a file has a line with only its name and the credit. Read the columns by their " +
			"names: others may be added.",
		Tags:      []string{"Cells"},
		Errors:    []int{http.StatusUnprocessableEntity, http.StatusServiceUnavailable},
		Responses: tableResponses(),
	}, h.downloadCellCounts)
}

// TechnologyCells is how many cells use one technology.
type TechnologyCells struct {
	Value Technology `json:"value"`
	Cells int        `json:"cells" minimum:"0"`
}

// OperatorCells is how many cells one operator's latest file holds.
type OperatorCells struct {
	Operator     CellOperator      `json:"operator"`
	File         *LatestCellFile   `json:"file" doc:"The operator's latest file, whose cells are counted: its cells is their number. Null when none is loaded: how many cells the operator has is then unknown."`
	Technologies []TechnologyCells `json:"technologies" doc:"Every technology, with zero when no cell of the file has it. Empty without a file."`
}

// CellCounts is how many cells each operator's latest file holds.
type CellCounts struct {
	Attribution string          `json:"attribution" doc:"The credit for the cells and their files: OFCOM's antenna database, obtained under the Freedom of Information Act."`
	Operators   []OperatorCells `json:"operators" doc:"Swisscom, Sunrise and Salt, in this order."`
}

type countCellsOutput struct {
	Body CellCounts
}

func (h handlers) countCells(ctx context.Context, _ *struct{}) (*countCellsOutput, error) {
	counts, err := h.data.CellCounts(ctx)
	if err != nil {
		return nil, h.internal(ctx, err)
	}
	return &countCellsOutput{Body: cellCountsOf(counts)}, nil
}

func cellCountsOf(counts store.CellCounts) CellCounts {
	result := CellCounts{Attribution: CellAttribution}
	for _, latest := range latestFilesOf(counts.Latest) {
		item := OperatorCells{Operator: latest.Operator, File: latest.File, Technologies: []TechnologyCells{}}
		if latest.File != nil {
			for _, value := range ofcom.Technologies() {
				item.Technologies = append(item.Technologies, TechnologyCells{
					Value: Technology(value), Cells: counts.Technologies[ofcom.Operator(latest.Operator)][value],
				})
			}
		}
		result.Operators = append(result.Operators, item)
	}
	return result
}

func (h handlers) downloadCellCounts(ctx context.Context, _ *struct{}) (*tableOutput, error) {
	counts, err := h.data.CellCounts(ctx)
	if err != nil {
		return nil, h.internal(ctx, err)
	}
	header := append([]string{"operator", "file", "state", "received", "sha256", "cells"}, technologyColumns("cells_")...)
	rows := [][]string{append(header, "attribution")}
	for _, item := range cellCountsOf(counts).Operators {
		line := make([]string, len(header))
		line[0] = string(item.Operator)
		if file := item.File; file != nil {
			line = []string{line[0], file.Name, file.State, file.Received, file.SHA256, strconv.Itoa(file.Cells)}
			for _, technology := range item.Technologies {
				line = append(line, strconv.Itoa(technology.Cells))
			}
		}
		rows = append(rows, append(line, CellAttribution))
	}
	return h.table(ctx, "swisscoverage-cell-counts.csv", rows)
}
