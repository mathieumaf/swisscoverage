package api

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"runtime/debug"
	"strconv"
	"sync"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humago"

	"github.com/mathieumaf/swisscoverage/backend/internal/store"
)

// Every cell of the operators' latest files, as a table to download
// (decision 58).

func registerCellTable(humaAPI huma.API, h handlers) {
	huma.Register(humaAPI, huma.Operation{
		OperationID: "download-cells",
		Method:      http.MethodGet,
		Path:        "/v1/cells.csv",
		Summary:     "Every cell of the latest files, as CSV",
		Description: "Every cell of the latest file of Swisscom, Sunrise and Salt, in this order, then " +
			"by row in the file, with all that the file says of it and its station. A CSV file (RFC " +
			"4180) in UTF-8, whose first line names the columns: `operator`, `file`, `state` and " +
			"`received`, the file the cell comes from and its days; `row`, the cell's row in it; " +
			"`address`, `note`, `code`, `station_code`, `cell_code`, `unit`, `standard` and " +
			"`technology`; `row_operator`, the operator the row names; `frequency_khz` and `band`; " +
			"`lat` and `lon`, the cell's position in WGS84; `east` and `north`, the same as " +
			"delivered, in LV95; `azimuth`, `horizontal_diagram`, `vertical_diagram`, `height`, " +
			"`altitude`, `canton`, `commissioned`, `adaptive`, `power_lock`, `sub_arrays`, `pci`, " +
			"`start_of_operation`, `installation_limit_value`, `data_sheet_date`, " +
			"`data_sheet_exemption` and `kind`; `station_id`, the cell's station, which is the `id` " +
			"of a line of GET /v1/stations.csv, `distance_to_station`, in metres, and `no_station`, " +
			"why it has none; `snapshot`, the publication time of the snapshot whose sites the cells " +
			"were linked to; and `attribution`, the credit for the data. Each value is the one " +
			"GET /v1/cells/search gives, and is empty where that one is null or empty. One " +
			"exception: an `address`, a `note`, a code or a diagram that a spreadsheet would run as " +
			"a formula, because it starts with `=`, `+`, `-`, `@`, a tab or a line break, has an " +
			"apostrophe before it, such as the cell code `'-C`; GET /v1/cells/search gives it as delivered. " +
			"An operator without a file has one line, before the cells, with only its name and the " +
			"credit: how many cells it has is unknown. Read the columns by their names: others may be " +
			"added. The file is large, about 250,000 lines and over 100 MB: ask for it with " +
			"`Accept-Encoding: gzip`, which takes a tenth of that. It is complete when it has the " +
			"length `Content-Length` says. It is made once for each state of the data, which can " +
			"take several seconds: when a request has waited too long, the answer is 503, and asking " +
			"again a little later gives the file.",
		Tags:      []string{"Cells"},
		Errors:    []int{http.StatusUnprocessableEntity, http.StatusServiceUnavailable},
		Responses: tableResponses(),
	}, h.downloadCells)
}

type downloadCellsOutput struct {
	ContentType        string `header:"Content-Type" hidden:"true"`
	ContentDisposition string `header:"Content-Disposition" hidden:"true"`
	Body               func(huma.Context)
}

func (h handlers) downloadCells(ctx context.Context, _ *struct{}) (*downloadCellsOutput, error) {
	file, err := h.cellTable.get(ctx)
	if err != nil {
		return nil, h.internal(ctx, err)
	}
	if file == nil {
		return nil, noSnapshot()
	}
	return &downloadCellsOutput{
		ContentType:        csvContentType,
		ContentDisposition: attachment("swisscoverage-cells.csv"),
		Body: func(ctx huma.Context) {
			// Sent by withCaching, once this request's time no longer counts.
			_, w := humago.Unwrap(ctx)
			w.(*recorder).file = file
		},
	}, nil
}

// How long making the table may take. It is no request's time: a request that
// gives up leaves the table being made for the next one.
const cellTableTimeout = 2 * time.Minute

// cellTable keeps the table of the cells, gzipped, for every request that
// asks for it. It is made when first asked for, and again once a snapshot or
// a file was loaded since: one at a time, so that any number of requests take
// one connection to the database and one table's memory, and a slow client
// neither.
type cellTable struct {
	data   Data
	logger *slog.Logger
	// Ends with the API.
	ctx context.Context

	mutex sync.Mutex
	// The last table made, and the sources it was made from.
	file    *storedFile
	sources string
	// The table being made, or nil.
	making *cellTableMaking
}

// cellTableMaking is a table being made. err is set before done is closed.
type cellTableMaking struct {
	done chan struct{}
	err  error
}

// get returns the table of the cells as the database holds them now, or nil
// before the first snapshot.
func (t *cellTable) get(ctx context.Context) (*storedFile, error) {
	for {
		sources, err := t.data.CellSources(ctx)
		if err != nil {
			return nil, err
		}
		if sources.Snapshot == nil {
			return nil, nil
		}
		file, making := t.madeFrom(sourcesKey(sources))
		if file != nil {
			return file, nil
		}
		select {
		case <-making.done:
			if making.err != nil {
				return nil, making.err
			}
			// Made from what the database held when it began, which an import
			// may have changed since: compared again.
		case <-ctx.Done():
			return nil, fmt.Errorf("waiting for the table of the cells: %w", ctx.Err())
		}
	}
}

// madeFrom returns the table if it was made from these sources, or else the
// table being made, which it begins if none is.
func (t *cellTable) madeFrom(sources string) (*storedFile, *cellTableMaking) {
	t.mutex.Lock()
	defer t.mutex.Unlock()
	if t.file != nil && t.sources == sources {
		return t.file, nil
	}
	if t.making == nil {
		making := &cellTableMaking{done: make(chan struct{})}
		t.making = making
		go func() {
			ctx, cancel := context.WithTimeout(t.ctx, cellTableTimeout)
			defer cancel()
			file, sources, err := makeCellTable(ctx, t.data)
			if err != nil && t.ctx.Err() == nil {
				// Whoever asked may be gone.
				t.logger.Error("making the table of the cells", "error", err)
			}
			t.mutex.Lock()
			defer t.mutex.Unlock()
			if err == nil {
				t.file, t.sources = file, sources
			}
			t.making, making.err = nil, err
			close(making.done)
		}()
	}
	return nil, t.making
}

// sourcesKey tells apart the sources of two tables.
func sourcesKey(sources store.CellSources) string {
	key := fmt.Sprint(*sources.Snapshot)
	for _, operator := range store.CellOperators() {
		if file := sources.Files[operator]; file != nil {
			key += fmt.Sprint(*file)
		}
	}
	return key
}

var cellColumns = []string{
	"operator", "file", "state", "received", "row", "address", "note", "code", "station_code",
	"cell_code", "unit", "standard", "technology", "row_operator", "frequency_khz", "band", "lat",
	"lon", "east", "north", "azimuth", "horizontal_diagram", "vertical_diagram", "height",
	"altitude", "canton", "commissioned", "adaptive", "power_lock", "sub_arrays", "pci",
	"start_of_operation", "installation_limit_value", "data_sheet_date", "data_sheet_exemption",
	"kind", "station_id", "distance_to_station", "no_station", "snapshot", "attribution",
}

// makeCellTable reads every cell and writes the table, compressed as it goes.
func makeCellTable(ctx context.Context, data Data) (_ *storedFile, _ string, err error) {
	// Outside a request, where net/http recovers, a panic would stop the
	// program.
	defer func() {
		if cause := recover(); cause != nil {
			err = fmt.Errorf("panic: %v\n%s", cause, debug.Stack())
		}
	}()
	writer := newFileWriter()
	var line []byte
	write := func(fields []string) error {
		line = appendRecord(line[:0], fields)
		_, err := writer.Write(line)
		return err
	}
	var key, snapshot string
	err = data.EachCell(ctx, func(sources store.CellSources) error {
		if sources.Snapshot == nil {
			return fmt.Errorf("no snapshot is loaded")
		}
		key = sourcesKey(sources)
		snapshot = sources.Snapshot.PublishedAt.Format(time.RFC3339Nano)
		if err := write(cellColumns); err != nil {
			return err
		}
		for _, latest := range latestFilesOf(sources.Files) {
			if latest.File != nil {
				continue
			}
			missing := make([]string, len(cellColumns))
			missing[0], missing[len(missing)-1] = string(latest.Operator), LinkedCellAttribution
			if err := write(missing); err != nil {
				return err
			}
		}
		return nil
	}, func(cell store.LinkedCell) error {
		return write(cellRecord(foundCellOf(cell), snapshot))
	})
	if err != nil {
		return nil, "", err
	}
	file, err := writer.close()
	return file, key, err
}

// cellRecord writes a cell under cellColumns.
func cellRecord(cell FoundCell, snapshot string) []string {
	return []string{
		string(cell.File.Operator), cell.File.Name, cell.File.State, cell.File.Received, strconv.Itoa(cell.Row),
		notFormula(cell.Address), notFormula(cell.Note), notFormula(cell.Code), notFormula(cell.StationCode),
		notFormula(cell.CellCode), whole(cell.Unit), whole(cell.Standard), text(cell.Technology),
		text(cell.Operator), whole(cell.FrequencyKHz), text(cell.Band), decimal(cell.Position.Latitude),
		decimal(cell.Position.Longitude), decimal(cell.LV95.East), decimal(cell.LV95.North),
		optionalDecimal(cell.Azimuth), notFormula(cell.HorizontalDiagram), notFormula(cell.VerticalDiagram),
		optionalDecimal(cell.Height), optionalDecimal(cell.Altitude), cell.Canton, text(cell.Commissioned),
		trueOrFalse(cell.Adaptive), trueOrFalse(cell.PowerLock), whole(cell.SubArrays), whole(cell.PCI),
		text(cell.StartOfOperation), optionalDecimal(cell.InstallationLimitValue), text(cell.DataSheetDate),
		text(cell.DataSheetExemption), string(cell.Kind), text(cell.StationID),
		optionalDecimal(cell.DistanceToStation), text(cell.NoStation), snapshot, LinkedCellAttribution,
	}
}
