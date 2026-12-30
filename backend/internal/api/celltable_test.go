package api_test

import (
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mathieumaf/swisscoverage/backend/internal/api"
	"github.com/mathieumaf/swisscoverage/backend/internal/ofcom"
	"github.com/mathieumaf/swisscoverage/backend/internal/store"
	"github.com/mathieumaf/swisscoverage/backend/internal/store/storetest"
)

const linkedCellAttribution = cellAttribution + "; stations: Source: Federal Office of Communications OFCOM"

func TestDownloadCells(t *testing.T) {
	f := newAPI(t)
	f.load(storetest.Day1, bernA)
	table := func() []map[string]string { return f.table("/v1/cells.csv", "swisscoverage-cells.csv") }

	// An operator without a file is named, and has no cell: not zero.
	lines := table()
	wantEqual(t, "lines before the first file", len(lines), 3)
	for index, operator := range []string{"swisscom", "sunrise", "salt"} {
		for column, value := range lines[index] {
			want := map[string]string{"operator": operator, "attribution": linkedCellAttribution}[column]
			wantEqual(t, operator+" without a file: "+column, value, want)
		}
	}

	bare := ofcom.Cell{Code: "XXXX 1A", Station: "XXXX", Cell: "1A", Kind: ofcom.CellUnknown,
		LV95: ofcom.LV95{East: 2600640, North: 1199640}}
	f.cells(ofcom.OperatorSalt, "2026-10-12", "2026-12-11", bare)
	f.cells(ofcom.OperatorSwisscom, "2026-09-01", "2026-09-10", storetest.Cell("BMAO OLD", 2600640, 1199640))
	f.cells(ofcom.OperatorSwisscom, "2026-10-12", "2026-12-04",
		storetest.Cell("BMAO 2A", 2600643, 1199644), storetest.Cell("BMAO 1A", 2600640, 1199640))

	// The files loaded since are there, and only the latest of each operator.
	lines = table()
	wantEqual(t, "lines", len(lines), 4)
	wantEqual(t, "order", []string{lines[0]["operator"] + lines[0]["row"], lines[1]["code"], lines[2]["code"], lines[3]["code"]},
		[]string{"sunrise", "BMAO 2A", "BMAO 1A", "XXXX 1A"})
	wantEqual(t, "a cell", lines[1], map[string]string{
		"operator": "swisscom", "file": "antenna-database_swisscom_2026-10-12.xlsx",
		"state": "2026-10-12", "received": "2026-12-04", "row": "2",
		"address": "Bern Spitalgasse 33", "note": "Macrocell",
		"code": "BMAO 2A", "station_code": "BMAO", "cell_code": "2A",
		"unit": "1", "standard": "15", "technology": "4G", "row_operator": "swisscom",
		"frequency_khz": "806000", "band": "800",
		"lat": "46.9478802", "lon": "7.4470785", "east": "2600643", "north": "1199644",
		"azimuth": "120", "horizontal_diagram": "WIEN 033EA06", "vertical_diagram": "WIEN 033EA06",
		"height": "22.6", "altitude": "540", "canton": "BE", "commissioned": "2021-12-01",
		"adaptive": "false", "power_lock": "false", "sub_arrays": "1", "pci": "123",
		"start_of_operation": "2021-12-01", "installation_limit_value": "5",
		"data_sheet_date": "2021-06-03", "data_sheet_exemption": "", "kind": "outdoor",
		"station_id": "2600640_1199640_Swisscom BMAO", "distance_to_station": "5", "no_station": "",
		"snapshot": "2026-11-23T22:01:35.611529Z", "attribution": linkedCellAttribution,
	})
	// What the file leaves blank is empty, never false nor zero.
	filled := []string{}
	for column, value := range lines[3] {
		if value != "" {
			filled = append(filled, column)
		}
	}
	slices.Sort(filled)
	wantEqual(t, "the values of a bare cell", filled, []string{
		"attribution", "cell_code", "code", "east", "file", "kind", "lat", "lon", "no_station", "north",
		"operator", "received", "row", "row_operator", "snapshot", "state", "station_code",
	})
	wantEqual(t, "why it has no station", lines[3]["no_station"], "unknown_code")

	// A new snapshot links the cells again.
	f.load(storetest.Day2, zurich)
	lines = table()
	wantEqual(t, "after a snapshot", []string{lines[1]["station_id"], lines[1]["no_station"], lines[1]["snapshot"]},
		[]string{"", "unknown_code", "2026-11-24T22:01:55.936174Z"})
}

// Addresses, notes and codes are the source's text: a spreadsheet must not
// run one, and the table must not lose a character of it.
func TestDownloadCellsKeepsText(t *testing.T) {
	f := newAPI(t)
	f.load(storetest.Day1, bernA)
	texts := []string{
		"Genève, chemin des Résidences 15", `Rue "a", b;c`, "a\rb", "a\nb", "a\tb", " a ", "l'été", "-C",
		"=1+1", "+1", "@SUM(1)", "\t=1", "\r=1", "\n=1", "a=1", "",
	}
	cells := []ofcom.Cell{}
	for _, text := range texts {
		cells = append(cells, withCell(storetest.Cell("BMAO 1A", 2600640, 1199640), func(c *ofcom.Cell) {
			c.Address, c.Note, c.Code, c.Station, c.Cell = text, text, text, text, text
			c.HorizontalDiagram, c.VerticalDiagram = text, text
		}))
	}
	f.cells(ofcom.OperatorSwisscom, "2026-10-12", "2026-12-04", cells...)
	lines := f.table("/v1/cells.csv", "swisscoverage-cells.csv")[2:]
	wantEqual(t, "lines", len(lines), len(texts))
	for index, text := range texts {
		want := text
		if index >= 7 && index <= 13 {
			want = "'" + text
		}
		for _, column := range []string{
			"address", "note", "code", "station_code", "cell_code", "horizontal_diagram", "vertical_diagram",
		} {
			wantEqual(t, column, lines[index][column], want)
		}
	}
}

// The table is cached and compressed as the other answers are, and says its
// length, without which a file cut short would look whole.
func TestDownloadCellsCaching(t *testing.T) {
	f := newAPI(t)
	f.load(storetest.Day1, bernA)
	f.cells(ofcom.OperatorSwisscom, "2026-10-12", "2026-12-04", storetest.Cell("BMAO 1A", 2600640, 1199640))

	const path = "/v1/cells.csv"
	plain, body := f.get(path)
	compressed, gzipped := f.get(path, "Accept-Encoding", "gzip")
	for what, response := range map[string]*http.Response{"plain": plain, "gzip": compressed} {
		wantEqual(t, what+": status", response.StatusCode, http.StatusOK)
		wantEqual(t, what+": Cache-Control", response.Header.Get("Cache-Control"), "public, max-age=300")
		wantEqual(t, what+": Vary", response.Header.Get("Vary"), "Accept-Encoding")
		wantEqual(t, what+": CORS", response.Header.Get("Access-Control-Allow-Origin"), "*")
		wantEqual(t, what+": ETag", response.Header.Get("ETag"), plain.Header.Get("ETag"))
	}
	wantEqual(t, "Content-Length", plain.Header.Get("Content-Length"), strconv.Itoa(len(body)))
	wantEqual(t, "Content-Encoding", plain.Header.Get("Content-Encoding"), "")
	wantEqual(t, "Content-Length, gzipped", compressed.Header.Get("Content-Length"), strconv.Itoa(len(gzipped)))
	wantEqual(t, "Content-Encoding, gzipped", compressed.Header.Get("Content-Encoding"), "gzip")
	reader, err := gzip.NewReader(bytes.NewReader(gzipped))
	if err != nil {
		t.Fatal(err)
	}
	if decompressed, err := io.ReadAll(reader); err != nil || !bytes.Equal(decompressed, body) {
		t.Errorf("the compressed table is not the table: %v", err)
	}

	etag := plain.Header.Get("ETag")
	if !strings.HasPrefix(etag, `W/"`) {
		t.Errorf("got ETag %q, want a weak one", etag)
	}
	again, empty := f.get(path, "If-None-Match", etag)
	wantEqual(t, "status when held", again.StatusCode, http.StatusNotModified)
	wantEqual(t, "body when held", len(empty), 0)
	head, err := http.Head(f.server.URL + path)
	if err != nil {
		t.Fatal(err)
	}
	head.Body.Close()
	wantEqual(t, "status of HEAD", head.StatusCode, http.StatusOK)
	wantEqual(t, "ETag of HEAD", head.Header.Get("ETag"), etag)
	unknown, _ := f.get(path + "?operator=salt")
	wantEqual(t, "status with a parameter", unknown.StatusCode, http.StatusUnprocessableEntity)
}

// slowCells is a database whose cells take until release to read, or fail,
// by a panic.
type slowCells struct {
	api.Data
	begun   atomic.Int32
	release chan struct{}
	fail    atomic.Bool
}

func (*slowCells) CellSources(context.Context) (store.CellSources, error) {
	return store.CellSources{Snapshot: &store.Snapshot{PublishedAt: storetest.Day1}}, nil
}

func (d *slowCells) EachCell(
	ctx context.Context, begin func(store.CellSources) error, _ func(store.LinkedCell) error,
) error {
	d.begun.Add(1)
	select {
	case <-d.release:
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(10 * time.Second):
		return errors.New("never released")
	}
	if d.fail.Load() {
		panic(errBroken)
	}
	sources, _ := d.CellSources(ctx)
	return begin(sources)
}

// However many requests ask for the table, it is made once. One that gives up
// is answered 503 and leaves it being made for the next.
func TestDownloadCellsMadeOnce(t *testing.T) {
	data := &slowCells{release: make(chan struct{})}
	var log lockedBuffer
	publicAPI := api.New(data, slog.New(slog.NewTextHandler(&log, nil)), 200*time.Millisecond)
	defer publicAPI.Close()
	server := httptest.NewServer(publicAPI)
	defer server.Close()
	get := func(what string, want int) {
		response, err := http.Get(server.URL + "/v1/cells.csv")
		if err != nil {
			t.Error(err)
			return
		}
		io.Copy(io.Discard, response.Body)
		response.Body.Close()
		wantEqual(t, what, response.StatusCode, want)
	}
	together := func(what string, want int) {
		var requests sync.WaitGroup
		for range 8 {
			requests.Go(func() { get(what, want) })
		}
		requests.Wait()
	}

	together("while it is made", http.StatusServiceUnavailable)
	get("later", http.StatusServiceUnavailable)
	wantEqual(t, "tables begun", data.begun.Load(), 1)
	// It fails, by a panic: whoever waits is told, and the next request tries
	// again.
	data.fail.Store(true)
	failed := make(chan struct{})
	go func() { defer close(failed); get("when it fails", http.StatusInternalServerError) }()
	time.Sleep(50 * time.Millisecond)
	close(data.release)
	<-failed
	if !strings.Contains(log.String(), `msg="making the table of the cells" error="panic: connecting`) {
		t.Errorf("the log does not say why:\n%s", log.String())
	}
	data.fail.Store(false)
	begun := data.begun.Load()
	together("once it can be made", http.StatusOK)
	get("once it is made", http.StatusOK)
	wantEqual(t, "tables begun after the failure", data.begun.Load(), begun+1)
}

// Closing the API stops the table being made, which holds a connection.
func TestCloseStopsTheTable(t *testing.T) {
	data := &slowCells{release: make(chan struct{})}
	publicAPI := api.New(data, slog.New(slog.DiscardHandler), 5*time.Second)
	server := httptest.NewServer(publicAPI)
	defer server.Close()
	answered := make(chan int, 1)
	go func() {
		response, err := http.Get(server.URL + "/v1/cells.csv")
		if err != nil {
			t.Error(err)
			answered <- 0
			return
		}
		response.Body.Close()
		answered <- response.StatusCode
	}()
	for data.begun.Load() == 0 {
		time.Sleep(time.Millisecond)
	}
	publicAPI.Close()
	select {
	case status := <-answered:
		wantEqual(t, "status", status, http.StatusInternalServerError)
	case <-time.After(3 * time.Second):
		t.Error("the table is still being made")
	}
}
