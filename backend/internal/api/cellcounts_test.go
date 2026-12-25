package api_test

import (
	"encoding/csv"
	"net/http"
	"strings"
	"testing"

	"github.com/mathieumaf/swisscoverage/backend/internal/ofcom"
	"github.com/mathieumaf/swisscoverage/backend/internal/store/storetest"
)

func TestCellCounts(t *testing.T) {
	f := newAPI(t)
	none := func(operator string) any {
		return map[string]any{"operator": operator, "file": nil, "technologies": []any{}}
	}
	// Without a file, a number of cells is unknown, not zero.
	wantEqual(t, "before the first file", f.getJSON("/v1/cells/counts", http.StatusOK), map[string]any{
		"attribution": cellAttribution, "operators": []any{none("swisscom"), none("sunrise"), none("salt")},
	})

	cell := func(technology *ofcom.Technology) ofcom.Cell {
		cell := storetest.Cell("BMAO 1A", 2600640, 1199640)
		cell.Technology = technology
		return cell
	}
	g4, g5 := storetest.Pointer(ofcom.Technology4G), storetest.Pointer(ofcom.Technology5G)
	f.cells(ofcom.OperatorSwisscom, "2026-09-01", "2026-09-10", cell(g4), cell(g4), cell(g4))
	latest := f.cells(ofcom.OperatorSwisscom, "2026-10-12", "2026-12-04", cell(g4), cell(g5), cell(g5), cell(nil))
	f.cells(ofcom.OperatorSalt, "2026-10-12", "2026-12-11", cell(g4))

	operators := f.getJSON("/v1/cells/counts", http.StatusOK)["operators"].([]any)
	technologies := func(g4, g5 float64) []any {
		return []any{
			map[string]any{"value": "2G", "cells": 0.0}, map[string]any{"value": "3G", "cells": 0.0},
			map[string]any{"value": "4G", "cells": g4}, map[string]any{"value": "5G", "cells": g5},
		}
	}
	wantEqual(t, "swisscom", operators[0], any(map[string]any{
		"operator": "swisscom",
		"file": map[string]any{
			"operator": "swisscom", "name": "antenna-database_swisscom_2026-10-12.xlsx",
			"state": "2026-10-12", "received": "2026-12-04", "rows": 4.0, "cells": 4.0, "sha256": latest.SHA256,
		},
		"technologies": technologies(1, 2),
	}))
	wantEqual(t, "sunrise", operators[1], none("sunrise"))
	wantEqual(t, "salt", operators[2].(map[string]any)["technologies"], any(technologies(1, 0)))

	response, body := f.get("/v1/cells/counts.csv")
	wantEqual(t, "status", response.StatusCode, http.StatusOK)
	wantEqual(t, "Content-Type", response.Header.Get("Content-Type"), "text/csv; charset=utf-8")
	wantEqual(t, "Content-Disposition", response.Header.Get("Content-Disposition"),
		`attachment; filename="swisscoverage-cell-counts.csv"`)
	rows, err := csv.NewReader(strings.NewReader(string(body))).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	wantEqual(t, "lines", len(rows), 4)
	wantEqual(t, "table", rows[:3], [][]string{
		{
			"operator", "file", "state", "received", "sha256", "cells",
			"cells_2g", "cells_3g", "cells_4g", "cells_5g", "attribution",
		},
		{
			"swisscom", "antenna-database_swisscom_2026-10-12.xlsx", "2026-10-12", "2026-12-04", latest.SHA256,
			"4", "0", "0", "1", "2", cellAttribution,
		},
		{"sunrise", "", "", "", "", "", "", "", "", "", cellAttribution},
	})
}
