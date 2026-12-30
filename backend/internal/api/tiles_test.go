package api_test

import (
	"bytes"
	"compress/gzip"
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/mathieumaf/swisscoverage/backend/internal/api"
	"github.com/mathieumaf/swisscoverage/backend/internal/ofcom"
	"github.com/mathieumaf/swisscoverage/backend/internal/store"
	"github.com/mathieumaf/swisscoverage/backend/internal/store/storetest"
)

// tilePath is the address of the tile of zoom z that holds a position.
func tilePath(z int, position store.WGS84) string {
	x, y, _, _ := storetest.TileOf(z, position)
	return fmt.Sprintf("/v1/cells/tiles/%d/%d/%d", z, x, y)
}

// tile requests a tile, checks that it is one, and decodes it.
func (f *fixture) tile(path string) map[string]storetest.TileLayer {
	f.t.Helper()
	response, body := f.get(path)
	if response.StatusCode != http.StatusOK {
		f.t.Fatalf("GET %s: got status %d: %s", path, response.StatusCode, body)
	}
	wantEqual(f.t, path+": Content-Type", response.Header.Get("Content-Type"), "application/vnd.mapbox-vector-tile")
	layers, err := storetest.DecodeTile(body)
	if err != nil {
		f.t.Fatalf("GET %s: %v", path, err)
	}
	return layers
}

func TestCellTiles(t *testing.T) {
	f := newAPI(t)
	// A cell first, and its tile before the first snapshot: no station to
	// link it to yet.
	f.cells(ofcom.OperatorSwisscom, "2026-10-12", "2026-12-04",
		storetest.Cell("BMAO 1A", 2600640.5, 1199640.25),
		withCell(storetest.Cell("BMAO 2A", 2600640.5, 1199640.25), func(c *ofcom.Cell) {
			c.FrequencyKHz = storetest.Pointer(int64(3_500_000))
			c.Band = "3600"
			c.Technology = storetest.Pointer(ofcom.Technology5G)
			c.Azimuth = storetest.Pointer(237.5)
		}),
		withCell(storetest.Cell("NONE 1A", 2600700, 1199640), func(c *ofcom.Cell) {
			c.FrequencyKHz, c.Band, c.Technology, c.Azimuth, c.Kind = nil, "", nil, nil, ofcom.CellIndoor
		}),
	)
	search := f.getJSON("/v1/cells/search?lat=46.948&lon=7.447&radius=500", http.StatusServiceUnavailable)
	wantEqual(t, "search before a snapshot", search["status"], any(503.0))
	response, body := f.get("/v1/cells/tiles/14/8530/5767")
	wantEqual(t, "tile before a snapshot", response.StatusCode, http.StatusServiceUnavailable)
	wantEqual(t, "Cache-Control before a snapshot", response.Header.Get("Cache-Control"), "no-store")
	wantEqual(t, "Content-Type before a snapshot", response.Header.Get("Content-Type"), "application/problem+json")
	if !strings.Contains(string(body), "no snapshot is loaded yet") {
		t.Errorf("before a snapshot: got %s", body)
	}

	// A station whose position has decimals: its identifier in a tile is
	// the one the API reads.
	station := storetest.Station("Swisscom BMAO", 2600640.5, 1199640.25)
	f.load(storetest.Day1, station, zurich)
	cells := f.getJSON("/v1/cells/search?lat=46.948&lon=7.447&radius=500", http.StatusOK)["cells"].([]any)
	position := cells[0].(map[string]any)["position"].(map[string]any)
	at := store.WGS84{Latitude: position["lat"].(float64), Longitude: position["lon"].(float64)}
	id := api.ID(store.Site{Name: station.Name, LV95: station.LV95})
	wantEqual(t, "the station's identifier", id, "2600640.5_1199640.25_Swisscom BMAO")

	path := tilePath(14, at)
	layers := f.tile(path)
	if len(layers) != 1 {
		t.Fatalf("got layers %v, want cells", layers)
	}
	properties := []map[string]any{}
	for _, feature := range layers["cells"].Features {
		properties = append(properties, feature.Properties)
	}
	file := "antenna-database_swisscom_2026-10-12.xlsx"
	wantEqual(t, "cells", properties, []map[string]any{
		{
			"operator": "swisscom", "file": file, "received": "2026-12-04", "row": int64(2),
			"band": "800", "technology": "4G",
			"azimuth": 120.0, "kind": "outdoor", "stationId": id,
		},
		{
			"operator": "swisscom", "file": file, "received": "2026-12-04", "row": int64(3),
			"band": "3600", "technology": "5G",
			"azimuth": 237.5, "kind": "outdoor", "stationId": id,
		},
		{
			"operator": "swisscom", "file": file, "received": "2026-12-04", "row": int64(4),
			"kind": "indoor", "noStation": "unknown_code",
		},
	})

	// Below zoom 12, the cells of one code at one position are one point.
	low := f.tile(tilePath(11, at))
	positions := []map[string]any{}
	for _, feature := range low["positions"].Features {
		positions = append(positions, feature.Properties)
	}
	wantEqual(t, "positions", positions, []map[string]any{
		{
			"operator": "swisscom", "file": file, "received": "2026-12-04", "cells": int64(2),
			"band800": true, "band3600": true, "technology4G": true, "technology5G": true,
		},
		{
			"operator": "swisscom", "file": file, "received": "2026-12-04", "cells": int64(1),
			"noStation": "unknown_code",
		},
	})

	// Its headers: the credit, the snapshot, and caching as for the other
	// answers.
	response, _ = f.get(path)
	wantEqual(t, "Attribution", response.Header.Get("Attribution"),
		cellAttribution+"; stations: "+api.Attribution)
	wantEqual(t, "api.LinkedCellAttribution", api.LinkedCellAttribution, response.Header.Get("Attribution"))
	wantEqual(t, "Snapshot", response.Header.Get("Snapshot"), "2026-11-23T22:01:35.611529Z")
	wantEqual(t, "exposed to browsers", response.Header.Get("Access-Control-Expose-Headers"),
		"ETag, Attribution, Snapshot")
	wantEqual(t, "Cache-Control", response.Header.Get("Cache-Control"), "public, max-age=300")
	etag := response.Header.Get("ETag")
	// A 304 gives the current snapshot too: it may change while the tile's
	// bytes, and so its ETag, do not.
	again, empty := f.get(path, "If-None-Match", etag)
	wantEqual(t, "revalidated", []any{again.StatusCode, len(empty), again.Header.Get("Snapshot")},
		[]any{http.StatusNotModified, 0, "2026-11-23T22:01:35.611529Z"})

	// A small tile is sent as it is, with the same ETag whether gzip is
	// asked for or not.
	small, smallBody := f.get(tilePath(6, at), "Accept-Encoding", "gzip")
	plain, plainBody := f.get(tilePath(6, at))
	wantEqual(t, "a small tile, uncompressed", small.Header.Get("Content-Encoding"), "")
	wantEqual(t, "a small tile", smallBody, plainBody)
	wantEqual(t, "same ETag", small.Header.Get("ETag"), plain.Header.Get("ETag"))

	// More cells, enough for gzip.
	many := []ofcom.Cell{}
	for number := range 60 {
		many = append(many, storetest.Cell(fmt.Sprintf("BMAO %dA", number), 2600640.5, 1199640.25))
	}
	f.cells(ofcom.OperatorSwisscom, "2026-11-12", "2026-12-05", many...)
	compressed, gzipped := f.get(path, "Accept-Encoding", "gzip")
	wantEqual(t, "Content-Encoding", compressed.Header.Get("Content-Encoding"), "gzip")
	if compressed.Header.Get("ETag") == etag {
		t.Error("the ETag did not change with the file")
	}
	reader, err := gzip.NewReader(bytes.NewReader(gzipped))
	if err != nil {
		t.Fatal(err)
	}
	decompressed, err := io.ReadAll(reader)
	if err != nil {
		t.Fatal(err)
	}
	layers, err = storetest.DecodeTile(decompressed)
	if err != nil {
		t.Fatal(err)
	}
	wantEqual(t, "cells of the latest file", len(layers["cells"].Features), 60)
	wantEqual(t, "their file", []any{
		layers["cells"].Features[0].Properties["file"], layers["cells"].Features[0].Properties["received"],
	}, []any{"antenna-database_swisscom_2026-11-12.xlsx", "2026-12-05"})

	// A correction of the same state has the same name: the day it was
	// received tells it apart.
	f.cells(ofcom.OperatorSwisscom, "2026-11-12", "2026-12-06", many[:2]...)
	layers = f.tile(path)
	wantEqual(t, "the correction", []any{
		len(layers["cells"].Features), layers["cells"].Features[0].Properties["file"],
		layers["cells"].Features[0].Properties["received"],
	}, []any{2, "antenna-database_swisscom_2026-11-12.xlsx", "2026-12-06"})

	// A tile without cells is empty, and cached as any other.
	response, body = f.get("/v1/cells/tiles/14/0/0")
	wantEqual(t, "an empty tile", []any{response.StatusCode, len(body), response.Header.Get("Cache-Control")},
		[]any{http.StatusOK, 0, "public, max-age=300"})
	wantEqual(t, "its type", response.Header.Get("Content-Type"), "application/vnd.mapbox-vector-tile")

	for path, location := range map[string]string{
		"/v1/cells/tiles/5/16/11":         "path.z",
		"/v1/cells/tiles/15/0/0":          "path.z",
		"/v1/cells/tiles/-1/0/0":          "path.z",
		"/v1/cells/tiles/6/64/0":          "path.x",
		"/v1/cells/tiles/6/0/64":          "path.y",
		"/v1/cells/tiles/14/16384/0":      "path.x",
		"/v1/cells/tiles/14/0/16384":      "path.y",
		"/v1/cells/tiles/14/-1/0":         "path.x",
		"/v1/cells/tiles/14/0/-1":         "path.y",
		"/v1/cells/tiles/14/a/0":          "path.x",
		"/v1/cells/tiles/14/1.5/0":        "path.x",
		"/v1/cells/tiles/14/0/1e3":        "path.y",
		"/v1/cells/tiles/14/0/0?limit=1":  "query.limit",
		"/v1/cells/tiles/99999999999/0/0": "path.z",
	} {
		response, body := f.get(path)
		if response.StatusCode != http.StatusUnprocessableEntity {
			t.Errorf("%s: got status %d, want 422: %s", path, response.StatusCode, body)
			continue
		}
		wantEqual(t, path+": Cache-Control", response.Header.Get("Cache-Control"), "no-store")
		errors := f.getJSON(path, http.StatusUnprocessableEntity)["errors"].([]any)
		if len(errors) != 1 || errors[0].(map[string]any)["location"] != location {
			t.Errorf("%s: got errors %v, want one at %s", path, errors, location)
		}
	}
	for _, path := range []string{"/v1/cells/tiles/14/0", "/v1/cells/tiles/14/0/0/0", "/v1/cells/tiles/14/0/0.mvt"} {
		response, _ := f.get(path)
		if response.StatusCode != http.StatusNotFound && response.StatusCode != http.StatusUnprocessableEntity {
			t.Errorf("%s: got status %d", path, response.StatusCode)
		}
	}
}

// heldTiles holds each tile below zoom 12 until release is closed, whatever
// the request, and says on started when it begins one. It gives up after
// 10 s, so that a test that never releases fails rather than hangs.
type heldTiles struct {
	api.Data
	started chan store.TileID
	release chan struct{}
}

func (d heldTiles) CellTile(_ context.Context, id store.TileID) (store.CellTile, error) {
	if id.Z < store.CellTileCellsZoom {
		d.started <- id
		select {
		case <-d.release:
		case <-time.After(10 * time.Second):
			return store.CellTile{}, fmt.Errorf("tile %v never released", id)
		}
	}
	return store.CellTile{Snapshot: &store.Snapshot{PublishedAt: time.Date(2026, 11, 23, 0, 0, 0, 0, time.UTC)}}, nil
}

// Tiles below zoom 12, each of up to the whole country, are made two at a
// time: a third waits its turn, and is answered 503 when the request's time
// is up, without reaching the database, or made once a turn comes. Other
// tiles do not wait.
func TestWideTilesWaitTheirTurn(t *testing.T) {
	data := heldTiles{started: make(chan store.TileID, 3), release: make(chan struct{})}
	server := httptest.NewServer(api.New(data, slog.New(slog.DiscardHandler), 300*time.Millisecond))
	defer server.Close()
	get := func(path string) int {
		response, err := http.Get(server.URL + path)
		if err != nil {
			t.Error(err)
			return 0
		}
		defer response.Body.Close()
		io.Copy(io.Discard, response.Body)
		return response.StatusCode
	}

	held := make(chan int, 2)
	for _, path := range []string{"/v1/cells/tiles/6/33/22", "/v1/cells/tiles/11/1072/717"} {
		go func() { held <- get(path) }()
	}
	for range 2 {
		select {
		case <-data.started:
		case status := <-held:
			t.Fatalf("a tile answered %d before it was begun", status)
		case <-time.After(5 * time.Second):
			t.Fatal("the two tiles were not begun")
		}
	}
	wantEqual(t, "a third, once its time is up", get("/v1/cells/tiles/8/134/89"), http.StatusServiceUnavailable)
	wantEqual(t, "tiles begun", len(data.started), 0)
	wantEqual(t, "a tile of zoom 12", get("/v1/cells/tiles/12/2134/1431"), http.StatusOK)

	// One more waits, and is made once the two are done, within its time.
	waiting := make(chan int, 1)
	go func() { waiting <- get("/v1/cells/tiles/7/66/45") }()
	select {
	case status := <-waiting:
		t.Fatalf("a tile waiting its turn answered %d at once", status)
	case <-time.After(100 * time.Millisecond):
	}
	close(data.release)
	for range 2 {
		wantEqual(t, "the two held", <-held, http.StatusOK)
	}
	wantEqual(t, "the one waiting", <-waiting, http.StatusOK)
}
