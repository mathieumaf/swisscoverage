package api_test

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mathieumaf/swisscoverage/backend/internal/api"
	"github.com/mathieumaf/swisscoverage/backend/internal/ofcom"
	"github.com/mathieumaf/swisscoverage/backend/internal/store"
	"github.com/mathieumaf/swisscoverage/backend/internal/store/storetest"
)

// Sites in Bern, about 40 metres apart, one in Zurich and one in Lugano.
var (
	bernA = storetest.Station("Swisscom BMAO", 2600640, 1199640)
	bernB = storetest.With(storetest.Station("Salt BE_0001A", 2600680, 1199620), func(s *ofcom.MobileStation) {
		s.Technologies = []ofcom.Technology{ofcom.Technology2G}
		s.Kind = ofcom.KindIndoor
		s.Adaptive = nil
		s.Permit = &ofcom.Permit{Type: ofcom.PermitExempt}
		s.InstallationLimitValue = nil
	})
	zurich = storetest.Station("Sunrise ZH601-1", 2683328, 1247916)
	lugano = storetest.With(storetest.Station("Salt TI_3787A", 2717696, 1102456), func(s *ofcom.MobileStation) {
		s.PowerClass = ofcom.PowerHigh
		s.Permit = nil
	})
	// A label with what an address must escape.
	odd = storetest.Station("Other A/B %1?#", 2600000, 1200000)
)

type fixture struct {
	t        *testing.T
	database *store.Store
	server   *httptest.Server
}

// newAPI serves the API on an empty database with the schema applied.
func newAPI(t *testing.T) *fixture {
	t.Helper()
	writer, address := storetest.Open(t)
	reader, err := store.OpenReadOnly(context.Background(), address, 10*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(reader.Close)
	server := httptest.NewServer(api.New(reader, slog.New(slog.NewTextHandler(io.Discard, nil)), time.Minute))
	t.Cleanup(server.Close)
	return &fixture{t: t, database: writer, server: server}
}

func (f *fixture) load(publishedAt time.Time, stations ...ofcom.MobileStation) {
	f.t.Helper()
	_, err := f.database.LoadSnapshot(context.Background(),
		storetest.Snapshot(publishedAt, len(stations)), stations, false)
	if err != nil {
		f.t.Fatal(err)
	}
}

// get requests path and returns the response, its body read.
func (f *fixture) get(path string, headers ...string) (*http.Response, []byte) {
	f.t.Helper()
	request, err := http.NewRequest(http.MethodGet, f.server.URL+path, nil)
	if err != nil {
		f.t.Fatal(err)
	}
	for index := 0; index+1 < len(headers); index += 2 {
		request.Header.Set(headers[index], headers[index+1])
	}
	// Without a transport that decompresses, to see what is sent.
	transport := &http.Transport{DisableCompression: true}
	defer transport.CloseIdleConnections()
	response, err := (&http.Client{Transport: transport}).Do(request)
	if err != nil {
		f.t.Fatal(err)
	}
	defer response.Body.Close()
	body, err := io.ReadAll(response.Body)
	if err != nil {
		f.t.Fatal(err)
	}
	return response, body
}

// getJSON requests path, checks the status and decodes the body.
func (f *fixture) getJSON(path string, status int) map[string]any {
	f.t.Helper()
	response, body := f.get(path)
	if response.StatusCode != status {
		f.t.Fatalf("GET %s: got status %d, want %d: %s", path, response.StatusCode, status, body)
	}
	var decoded map[string]any
	if err := json.Unmarshal(body, &decoded); err != nil {
		f.t.Fatalf("GET %s: %v: %s", path, err, body)
	}
	return decoded
}

func wantEqual[T any](t *testing.T, what string, got, want T) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%s: got %#v, want %#v", what, got, want)
	}
}

// ids returns the id of each item of a list of stations or features.
func ids(list any) []string {
	result := []string{}
	for _, item := range list.([]any) {
		result = append(result, item.(map[string]any)["id"].(string))
	}
	return result
}

func TestListStations(t *testing.T) {
	f := newAPI(t)
	f.load(storetest.Day1, bernA, zurich, lugano)
	f.load(storetest.Day2, bernA, bernB, zurich)

	response, body := f.get("/v1/stations")
	wantEqual(t, "status", response.StatusCode, http.StatusOK)
	wantEqual(t, "content type", response.Header.Get("Content-Type"), "application/geo+json")
	var collection map[string]any
	if err := json.Unmarshal(body, &collection); err != nil {
		t.Fatal(err)
	}
	wantEqual(t, "type", collection["type"], any("FeatureCollection"))
	wantEqual(t, "attribution", collection["attribution"], any(api.Attribution))
	wantEqual(t, "snapshot", collection["snapshot"], any(map[string]any{
		"publishedAt": "2026-11-24T22:01:55.936174Z",
		"sha256":      strings.Repeat("0", 60) + "1124",
		"sites":       float64(3),
	}))
	// Ordered by label: the site that left the file is not there.
	wantEqual(t, "ids", ids(collection["features"]), []string{
		"2600680_1199620_Salt BE_0001A", "2683328_1247916_Sunrise ZH601-1", "2600640_1199640_Swisscom BMAO",
	})
	wantEqual(t, "a feature", collection["features"].([]any)[2], any(map[string]any{
		"type": "Feature",
		"id":   "2600640_1199640_Swisscom BMAO",
		"geometry": map[string]any{
			"type": "Point", "coordinates": []any{7.4470391, 46.9478443},
		},
		"properties": map[string]any{
			"name": "Swisscom BMAO", "operator": "swisscom", "kind": "outdoor",
			"powerClass": "medium", "technologies": []any{"4G", "5G"},
		},
	}))
}

func TestCaching(t *testing.T) {
	f := newAPI(t)
	// Enough sites for the response to be worth compressing.
	many := []ofcom.MobileStation{}
	for number := range 20 {
		many = append(many, storetest.Station("Swisscom B"+strconv.Itoa(number), 2600000+float64(number), 1200000))
	}
	f.load(storetest.Day1, many...)

	response, body := f.get("/v1/stations")
	etag := response.Header.Get("ETag")
	if !strings.HasPrefix(etag, `W/"`) {
		t.Fatalf("got ETag %q, want a weak one", etag)
	}
	wantEqual(t, "Cache-Control", response.Header.Get("Cache-Control"), "public, max-age=300")
	wantEqual(t, "CORS", response.Header.Get("Access-Control-Allow-Origin"), "*")

	// A cache that holds the response revalidates it for nothing.
	again, empty := f.get("/v1/stations", "If-None-Match", `"other", `+etag)
	wantEqual(t, "status", again.StatusCode, http.StatusNotModified)
	wantEqual(t, "body", len(empty), 0)
	wantEqual(t, "ETag", again.Header.Get("ETag"), etag)
	// The strong form of the same tag matches too.
	strong, _ := f.get("/v1/stations", "If-None-Match", strings.TrimPrefix(etag, "W/"))
	wantEqual(t, "status with the strong form", strong.StatusCode, http.StatusNotModified)

	// Compressed for the clients that accept it, with the same tag.
	compressed, gzipped := f.get("/v1/stations", "Accept-Encoding", "br;q=1, gzip;q=0.5")
	wantEqual(t, "Content-Encoding", compressed.Header.Get("Content-Encoding"), "gzip")
	wantEqual(t, "ETag of the compressed body", compressed.Header.Get("ETag"), etag)
	reader, err := gzip.NewReader(bytes.NewReader(gzipped))
	if err != nil {
		t.Fatal(err)
	}
	decompressed, err := io.ReadAll(reader)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(decompressed, body) {
		t.Error("the compressed body is not the response")
	}
	refused, _ := f.get("/v1/stations", "Accept-Encoding", "gzip;q=0")
	wantEqual(t, "Content-Encoding when refused", refused.Header.Get("Content-Encoding"), "")

	// The preflight of a browser that sends If-None-Match itself.
	preflight, err := http.NewRequest(http.MethodOptions, f.server.URL+"/v1/stations", nil)
	if err != nil {
		t.Fatal(err)
	}
	preflight.Header.Set("Origin", "https://example.org")
	preflight.Header.Set("Access-Control-Request-Method", "GET")
	preflight.Header.Set("Access-Control-Request-Headers", "if-none-match")
	allowed, err := http.DefaultClient.Do(preflight)
	if err != nil {
		t.Fatal(err)
	}
	allowed.Body.Close()
	wantEqual(t, "preflight", []string{allowed.Status, allowed.Header.Get("Access-Control-Allow-Origin"),
		allowed.Header.Get("Access-Control-Allow-Headers")},
		[]string{"204 No Content", "*", "If-None-Match"})

	// gzip only when it is named, with a quality above zero.
	for header, want := range map[string]string{
		"gzip":              "gzip",
		"GZIP; q=0.1":       "gzip",
		"*":                 "",
		"*, gzip;q=0":       "",
		"*;q=0, gzip;q=1":   "gzip",
		"gzip;\tq=0":        "",
		"identity, deflate": "",
	} {
		response, _ := f.get("/v1/stations", "Accept-Encoding", header)
		wantEqual(t, "Accept-Encoding "+header, response.Header.Get("Content-Encoding"), want)
	}

	// A new snapshot is a new response.
	f.load(storetest.Day2, append(many, zurich)...)
	changed, _ := f.get("/v1/stations", "If-None-Match", etag)
	wantEqual(t, "status after an import", changed.StatusCode, http.StatusOK)
	if changed.Header.Get("ETag") == etag {
		t.Error("the ETag did not change with the data")
	}

	// Errors are not kept: what is missing may come with the next import.
	missing, _ := f.get("/v1/stations/1_2_Nobody")
	wantEqual(t, "status of a missing station", missing.StatusCode, http.StatusNotFound)
	wantEqual(t, "Cache-Control of an error", missing.Header.Get("Cache-Control"), "no-store")
	wantEqual(t, "ETag of an error", missing.Header.Get("ETag"), "")
}

func TestSearchAroundAPoint(t *testing.T) {
	f := newAPI(t)
	f.load(storetest.Day1, bernA, bernB, zurich, lugano)

	// Bern's Zytglogge, a few dozen metres from both Bern sites.
	found := f.getJSON("/v1/stations/search?lat=46.948&lon=7.4474&radius=300", http.StatusOK)
	wantEqual(t, "ids", ids(found["stations"]), []string{
		"2600640_1199640_Swisscom BMAO", "2600680_1199620_Salt BE_0001A",
	})
	wantEqual(t, "total", found["total"], any(float64(2)))
	first := found["stations"].([]any)[0].(map[string]any)
	wantEqual(t, "distance", first["distance"], any(32.5))
	wantEqual(t, "a station", first, map[string]any{
		"id": "2600640_1199640_Swisscom BMAO", "name": "Swisscom BMAO", "operator": "swisscom",
		"code": "BMAO", "lv95": map[string]any{"east": 2600640.0, "north": 1199640.0},
		"position":  map[string]any{"lat": 46.9478443, "lon": 7.4470391},
		"firstSeen": "2026-11-23T22:01:35.611529Z",
		"kind":      "outdoor", "powerClass": "medium", "technologies": []any{"4G", "5G"},
		"adaptive": true, "permit": map[string]any{"type": "site_data_sheet", "date": "2021-06-03"},
		"installationLimitValue": 5.0, "distance": 32.5,
	})
	second := found["stations"].([]any)[1].(map[string]any)
	wantEqual(t, "what the file left blank", []any{second["adaptive"], second["permit"],
		second["installationLimitValue"]}, []any{nil, map[string]any{"type": "exempt"}, nil})

	// The default radius, a kilometre, reaches neither Zurich nor Lugano.
	found = f.getJSON("/v1/stations/search?lat=46.948&lon=7.4474", http.StatusOK)
	wantEqual(t, "with the default radius", found["total"], any(float64(2)))

	found = f.getJSON("/v1/stations/search?lat=46.948&lon=7.4474&technology=2G,3G", http.StatusOK)
	wantEqual(t, "2G or 3G", ids(found["stations"]), []string{"2600680_1199620_Salt BE_0001A"})
}

func TestSearchInABox(t *testing.T) {
	f := newAPI(t)
	f.load(storetest.Day1, bernA, bernB, zurich, lugano)
	// All of Switzerland.
	const country = "/v1/stations/search?bbox=5.9,45.8,10.5,47.9"

	found := f.getJSON(country, http.StatusOK)
	wantEqual(t, "everything", ids(found["stations"]), []string{
		"2600680_1199620_Salt BE_0001A", "2717696_1102456_Salt TI_3787A",
		"2683328_1247916_Sunrise ZH601-1", "2600640_1199640_Swisscom BMAO",
	})
	if _, ok := found["stations"].([]any)[0].(map[string]any)["distance"]; ok {
		t.Error("a station found in a box has a distance")
	}

	for query, want := range map[string][]string{
		"&operator=salt":                 {"2600680_1199620_Salt BE_0001A", "2717696_1102456_Salt TI_3787A"},
		"&operator=salt&powerClass=high": {"2717696_1102456_Salt TI_3787A"},
		"&kind=indoor,tunnel":            {"2600680_1199620_Salt BE_0001A"},
		"&operator=sbb":                  {},
	} {
		found := f.getJSON(country+query, http.StatusOK)
		wantEqual(t, query, ids(found["stations"]), want)
	}

	// Bern only.
	found = f.getJSON("/v1/stations/search?bbox=7.4,46.9,7.5,47", http.StatusOK)
	wantEqual(t, "Bern", ids(found["stations"]), []string{
		"2600680_1199620_Salt BE_0001A", "2600640_1199640_Swisscom BMAO",
	})

	// Edges are included, exactly: a rectangle reduced to the point of a
	// site finds it, and one that stops just short of it does not.
	published, err := f.database.Published(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	exact := published.Stations[0]
	lon, lat := exact.Position.Longitude, exact.Position.Latitude
	format := func(value float64) string { return strconv.FormatFloat(value, 'g', -1, 64) }
	point := fmt.Sprintf("/v1/stations/search?bbox=%s,%s,%s,%s", format(lon), format(lat), format(lon), format(lat))
	wantEqual(t, "a point", ids(f.getJSON(point, http.StatusOK)["stations"]), []string{api.ID(exact.Site)})
	short := fmt.Sprintf("/v1/stations/search?bbox=%s,%s,%s,%s",
		format(lon-1), format(lat), format(math.Nextafter(lon, 0)), format(lat))
	wantEqual(t, "just short", ids(f.getJSON(short, http.StatusOK)["stations"]), []string{})

	// Pages, and a page past the end that still says how many there are.
	page := f.getJSON(country+"&limit=1&offset=2", http.StatusOK)
	wantEqual(t, "page", ids(page["stations"]), []string{"2683328_1247916_Sunrise ZH601-1"})
	wantEqual(t, "page counts", []any{page["total"], page["limit"], page["offset"]},
		[]any{4.0, 1.0, 2.0})
	past := f.getJSON(country+"&offset=10", http.StatusOK)
	wantEqual(t, "past the end", []any{ids(past["stations"]), past["total"]}, []any{[]string{}, 4.0})
}

func TestSearchRefusesWhatItCannotAnswer(t *testing.T) {
	f := newAPI(t)
	f.load(storetest.Day1, bernA)

	for _, query := range []string{
		"",
		"bbox=7,46,8",
		"bbox=7,46,8,47,9",
		"bbox=8,46,7,47",
		"bbox=7,47,8,46",
		"bbox=7,95,8,96",
		"bbox=NaN,46,8,47",
		"bbox=7,46,8,47&lat=46.9&lon=7.4",
		"lat=46.9",
		"lon=7.4",
		"lat=91&lon=7.4",
		"lat=NaN&lon=7.4",
		"lat=46.9&lon=7.4&radius=0",
		"lat=46.9&lon=7.4&radius=50001",
		"lat=46.9&lon=7.4&limit=0",
		"lat=46.9&lon=7.4&limit=1001",
		"lat=46.9&lon=7.4&offset=-1",
		"lat=46.9&lon=7.4&operator=orange",
		"lat=46.9&lon=7.4&technology=6G",
		"lat=46.9&lon=7.4&kind=outdoor,attic",
		"lat=46.9&lon=7.4&powerClass=huge",
		"lat=46.9&lon=7.4&operators=salt",
		"lat=north&lon=7.4",
		// Empty, which would count as absent: here, as zero.
		"lat=&lon=",
		"lat=46.9&lon=",
		"bbox=&lat=46.9&lon=7.4",
		"lat=46.9&lon=7.4&operator=",
		// Twice, of which only the first would count.
		"lat=46.9&lon=7.4&operator=salt&operator=sunrise",
		// Not a number JSON can carry back in the error.
		"lat=Inf&lon=7.4",
		"lat=46.9&lon=-Inf",
		"lat=46.9&lon=7.4&radius=Inf",
		"bbox=NaN,46,8",
		"bbox=7,46,8,Inf",
		// A query string that does not decode.
		"lat=46.9&lon=7.4&%zz=1",
	} {
		response, body := f.get("/v1/stations/search?" + query)
		var problem map[string]any
		if response.StatusCode != http.StatusUnprocessableEntity ||
			response.Header.Get("Content-Type") != "application/problem+json" ||
			json.Unmarshal(body, &problem) != nil || problem["status"] != 422.0 {
			t.Errorf("%q: got status %d (%s): %s", query, response.StatusCode,
				response.Header.Get("Content-Type"), body)
		}
	}
	// The other routes check their parameters too.
	for _, path := range []string{
		"/v1/stations?bbox=1,2,3,4", "/v1/stations/counts?x=1", "/v1/snapshots?limit=",
	} {
		response, body := f.get(path)
		if response.StatusCode != http.StatusUnprocessableEntity {
			t.Errorf("%s: got status %d: %s", path, response.StatusCode, body)
		}
	}
}

// slowData answers nothing until the request gives up.
type slowData struct{ api.Data }

func (slowData) Counts(ctx context.Context) (store.Counts, error) {
	<-ctx.Done()
	return store.Counts{}, ctx.Err()
}

// A request that takes too long is stopped, and answered like any error.
func TestTimeout(t *testing.T) {
	server := httptest.NewServer(api.New(slowData{}, slog.New(slog.DiscardHandler), 50*time.Millisecond))
	defer server.Close()
	response, err := http.Get(server.URL + "/v1/stations/counts")
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	body, _ := io.ReadAll(response.Body)
	wantEqual(t, "status", response.StatusCode, http.StatusServiceUnavailable)
	wantEqual(t, "Content-Type", response.Header.Get("Content-Type"), "application/problem+json")
	wantEqual(t, "Cache-Control", response.Header.Get("Cache-Control"), "no-store")
	wantEqual(t, "CORS", response.Header.Get("Access-Control-Allow-Origin"), "*")
	if !strings.Contains(string(body), "the request took too long") {
		t.Errorf("got %s", body)
	}
}

// brokenData fails every read, with an error that names the database.
type brokenData struct{}

var errBroken = errors.New("connecting to postgres://reader:hunter2@db.internal:5432/swisscoverage")

func (brokenData) Published(context.Context) (store.Published, error) {
	return store.Published{}, errBroken
}

func (brokenData) Search(context.Context, store.Search) (store.Found, error) {
	return store.Found{}, errBroken
}

func (brokenData) History(context.Context, store.Site, store.Page) (store.History, bool, error) {
	return store.History{}, false, errBroken
}

func (brokenData) Counts(context.Context) (store.Counts, error) {
	return store.Counts{}, errBroken
}

func (brokenData) CountsHistory(context.Context) ([]store.SnapshotCounts, error) {
	return nil, errBroken
}

func (brokenData) SnapshotPage(context.Context, store.Page) (store.SnapshotPage, error) {
	return store.SnapshotPage{}, errBroken
}

func (brokenData) Compare(context.Context, time.Time, *time.Time) (store.Comparison, error) {
	return store.Comparison{}, errBroken
}

func (brokenData) StationCells(context.Context, store.Site, store.Page) (store.LinkedCells, bool, error) {
	return store.LinkedCells{}, false, errBroken
}

func (brokenData) SearchCells(context.Context, store.CellSearch) (store.LinkedCells, error) {
	return store.LinkedCells{}, errBroken
}

func (brokenData) CellFilePage(context.Context, store.Page) (store.CellFilePage, error) {
	return store.CellFilePage{}, errBroken
}

func (brokenData) TerritoryCounts(context.Context) (store.TerritoryCounts, error) {
	return store.TerritoryCounts{}, errBroken
}
func (brokenData) CellCounts(context.Context) (store.CellCounts, error) {
	return store.CellCounts{}, errBroken
}

func (brokenData) CellTile(context.Context, store.TileID) (store.CellTile, error) {
	return store.CellTile{}, errBroken
}

func (brokenData) CellSources(context.Context) (store.CellSources, error) {
	return store.CellSources{}, errBroken
}

func (brokenData) EachCell(context.Context, func(store.CellSources) error, func(store.LinkedCell) error) error {
	return errBroken
}

// lockedBuffer is a log the handlers write while the test reads it.
type lockedBuffer struct {
	mutex  sync.Mutex
	buffer bytes.Buffer
}

func (b *lockedBuffer) Write(data []byte) (int, error) {
	b.mutex.Lock()
	defer b.mutex.Unlock()
	return b.buffer.Write(data)
}

func (b *lockedBuffer) String() string {
	b.mutex.Lock()
	defer b.mutex.Unlock()
	return b.buffer.String()
}

// An error the client cannot act on is logged, and answered 500 without its
// details, in a response that is not cached.
func TestInternalErrors(t *testing.T) {
	var log lockedBuffer
	server := httptest.NewServer(api.New(brokenData{}, slog.New(slog.NewTextHandler(&log, nil)), time.Minute))
	defer server.Close()

	for _, path := range []string{
		"/v1/stations",
		"/v1/stations.csv",
		"/v1/stations/search?lat=46.9&lon=7.4",
		"/v1/stations/2600640_1199640_Swisscom%20BMAO",
		"/v1/stations/counts",
		"/v1/stations/counts/history",
		"/v1/stations/counts/history.csv",
		"/v1/snapshots",
		"/v1/changes?from=2026-11-23",
		"/v1/changes/counts?from=2026-11-23",
		"/v1/stations/2600640_1199640_Swisscom%20BMAO/cells",
		"/v1/cells/search?lat=46.9&lon=7.4",
		"/v1/cells/files",
		"/v1/cells.csv",
		"/v1/cells/counts",
		"/v1/stations/counts/cantons",
		"/v1/stations/counts/cantons.csv",
		"/v1/stations/counts/municipalities?canton=BE",
		"/v1/stations/counts/municipalities.csv",
		"/v1/cells/counts.csv",
		"/v1/cells/tiles/14/8530/5767",
	} {
		response, err := http.Get(server.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(response.Body)
		response.Body.Close()
		wantEqual(t, path+": status", response.StatusCode, http.StatusInternalServerError)
		wantEqual(t, path+": Content-Type", response.Header.Get("Content-Type"), "application/problem+json")
		wantEqual(t, path+": Cache-Control", response.Header.Get("Cache-Control"), "no-store")
		wantEqual(t, path+": ETag", response.Header.Get("ETag"), "")
		var problem map[string]any
		if err := json.Unmarshal(body, &problem); err != nil {
			t.Fatalf("%s: %v: %s", path, err, body)
		}
		wantEqual(t, path+": detail", problem["detail"], any("the request could not be answered"))
		for _, secret := range []string{"hunter2", "db.internal", "postgres"} {
			if strings.Contains(string(body), secret) {
				t.Errorf("%s: the answer shows %q: %s", path, secret, body)
			}
		}
	}

	logged := log.String()
	if got := strings.Count(logged, "level=ERROR"); got != 21 {
		t.Errorf("got %d errors logged, want one per request:\n%s", got, logged)
	}
	if !strings.Contains(logged, "hunter2@db.internal") {
		t.Errorf("the log does not hold the error:\n%s", logged)
	}
}

// The API only reads: any other method is refused, and the refusal is not
// cached.
func TestOtherMethods(t *testing.T) {
	server := httptest.NewServer(api.New(brokenData{}, slog.New(slog.DiscardHandler), time.Minute))
	defer server.Close()

	for _, method := range []string{http.MethodPost, http.MethodPut, http.MethodDelete, http.MethodPatch} {
		for _, path := range []string{"/v1/stations", "/v1/stations/counts", "/v1/openapi.json"} {
			request, err := http.NewRequest(method, server.URL+path, strings.NewReader("{}"))
			if err != nil {
				t.Fatal(err)
			}
			response, err := http.DefaultClient.Do(request)
			if err != nil {
				t.Fatal(err)
			}
			response.Body.Close()
			what := method + " " + path
			wantEqual(t, what+": status", response.StatusCode, http.StatusMethodNotAllowed)
			wantEqual(t, what+": Cache-Control", response.Header.Get("Cache-Control"), "no-store")
			wantEqual(t, what+": ETag", response.Header.Get("ETag"), "")
			wantEqual(t, what+": CORS", response.Header.Get("Access-Control-Allow-Origin"), "*")
		}
	}
}

func TestStationHistory(t *testing.T) {
	f := newAPI(t)
	f.load(storetest.Day1, bernA, zurich, odd)
	f.load(storetest.Day2, storetest.With(bernA, func(s *ofcom.MobileStation) {
		s.Technologies = []ofcom.Technology{ofcom.Technology5G}
	}), odd)
	f.load(storetest.Day3, storetest.With(bernA, func(s *ofcom.MobileStation) {
		s.Technologies = []ofcom.Technology{ofcom.Technology5G}
	}), zurich)

	history := f.getJSON("/v1/stations/"+url.PathEscape("2600640_1199640_Swisscom BMAO"), http.StatusOK)
	wantEqual(t, "station", []any{history["id"], history["name"], history["published"], history["total"]},
		[]any{"2600640_1199640_Swisscom BMAO", "Swisscom BMAO", true, 2.0})
	wantEqual(t, "attribution", history["attribution"], any(api.Attribution))
	periods := history["periods"].([]any)
	wantEqual(t, "latest period", periods[0].(map[string]any)["from"], any("2026-11-24T22:01:55.936174Z"))
	wantEqual(t, "latest period's end", periods[0].(map[string]any)["to"], nil)
	wantEqual(t, "latest technologies", periods[0].(map[string]any)["technologies"], any([]any{"5G"}))
	wantEqual(t, "first period", []any{periods[1].(map[string]any)["from"], periods[1].(map[string]any)["to"]},
		[]any{"2026-11-23T22:01:35.611529Z", "2026-11-24T22:01:55.936174Z"})

	// Zurich left the file for a day and came back.
	zurichHistory := f.getJSON("/v1/stations/2683328_1247916_Sunrise%20ZH601-1?limit=1", http.StatusOK)
	wantEqual(t, "Zurich", []any{zurichHistory["total"], len(zurichHistory["periods"].([]any)),
		zurichHistory["periods"].([]any)[0].(map[string]any)["from"]},
		[]any{2.0, 1, "2026-11-25T22:02:07Z"})
	past := f.getJSON("/v1/stations/2683328_1247916_Sunrise%20ZH601-1?offset=5", http.StatusOK)
	wantEqual(t, "past the end", []any{past["total"], len(past["periods"].([]any))}, []any{2.0, 0})

	// A site that left the file is still known, and its id reads back
	// whatever its label holds.
	id := ids(f.getJSON("/v1/stations/search?bbox=5.9,45.8,10.5,47.9&operator=other", http.StatusOK)["stations"])
	wantEqual(t, "the odd site is gone", id, []string{})
	gone := f.getJSON("/v1/stations/"+url.PathEscape("2600000_1200000_Other A/B %1?#"), http.StatusOK)
	wantEqual(t, "gone", []any{gone["id"], gone["name"], gone["published"]},
		[]any{"2600000_1200000_Other A/B %1?#", "Other A/B %1?#", false})

	for path, status := range map[string]int{
		"/v1/stations/2600640_1199641_Swisscom%20BMAO":             http.StatusNotFound,
		"/v1/stations/2600640_1199640_Swisscom%20BMA":              http.StatusNotFound,
		"/v1/stations/Swisscom%20BMAO":                             http.StatusUnprocessableEntity,
		"/v1/stations/2600640_Swisscom%20BMAO":                     http.StatusUnprocessableEntity,
		"/v1/stations/2600640_1199640_":                            http.StatusUnprocessableEntity,
		"/v1/stations/2600640_1199640_" + strings.Repeat("x", 985): http.StatusUnprocessableEntity,
		"/v1/stations/2600640_1199640_Swisscom%20BMAO?limit=0":     http.StatusUnprocessableEntity,
	} {
		response, body := f.get(path)
		if response.StatusCode != status {
			t.Errorf("%s: got status %d, want %d: %s", path, response.StatusCode, status, body)
		}
	}
}

// An identifier whose label no site can have, because the database holds
// text and cannot hold these bytes, names no station: it is answered 404 like
// any other unknown one, and is not an error of the server's to log.
func TestStationIdentifierThatIsNotText(t *testing.T) {
	writer, address := storetest.Open(t)
	reader, err := store.OpenReadOnly(context.Background(), address, 10*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(reader.Close)
	var log lockedBuffer
	server := httptest.NewServer(api.New(reader, slog.New(slog.NewTextHandler(&log, nil)), time.Minute))
	t.Cleanup(server.Close)
	_, err = writer.LoadSnapshot(context.Background(), storetest.Snapshot(storetest.Day1, 1),
		[]ofcom.MobileStation{bernA}, false)
	if err != nil {
		t.Fatal(err)
	}

	for _, label := range []string{
		"%00",               // NUL
		"Swisscom%00BMAO",   // NUL inside a label
		"%FF",               // not UTF-8
		"Swisscom%20%C3%28", // a sequence cut short
		"%ED%A0%80",         // a surrogate, which UTF-8 does not encode
	} {
		path := "/v1/stations/2600640_1199640_" + label
		response, err := http.Get(server.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(response.Body)
		response.Body.Close()
		if response.StatusCode != http.StatusNotFound {
			t.Errorf("%s: got status %d, want 404: %s", path, response.StatusCode, body)
		}
		wantEqual(t, path+": Cache-Control", response.Header.Get("Cache-Control"), "no-store")
	}
	if logged := log.String(); logged != "" {
		t.Errorf("the requests were logged as errors of the server:\n%s", logged)
	}

	// The station itself still reads.
	response, err := http.Get(server.URL + "/v1/stations/2600640_1199640_Swisscom%20BMAO")
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	wantEqual(t, "the station", response.StatusCode, http.StatusOK)
}

// Every identifier the API lists reads back into its station, whatever the
// label holds: line breaks, separators a pattern's . refuses in one dialect
// or another, and as many characters as the parser reads without a warning,
// at a position written with every decimal a float64 keeps.
func TestStationIdentifierReadsBack(t *testing.T) {
	f := newAPI(t)
	long := storetest.Station("Sunrise "+strings.Repeat("📡", ofcom.MaxNameLength-8), 2833999.123456789, 1295999.987654321)
	stations := []ofcom.MobileStation{
		storetest.Station("Sunrise line\nbreak", 2676878, 1246069),
		storetest.Station("Salt CR\rLF\r\n", 2600010, 1200010),
		storetest.Station("Other \u2028\u2029\t\v\f\u0085", 2600020, 1200020),
		storetest.Station("Swisscom \n", 2600030, 1200030),
		long,
	}
	f.load(storetest.Day1, stations...)

	_, body := f.get("/v1/stations")
	var collection map[string]any
	if err := json.Unmarshal(body, &collection); err != nil {
		t.Fatal(err)
	}
	listed := ids(collection["features"])
	wantEqual(t, "listed", len(listed), len(stations))
	for _, id := range listed {
		path := "/v1/stations/" + url.PathEscape(id)
		read := f.getJSON(path, http.StatusOK)
		wantEqual(t, strconv.Quote(id), read["id"], any(id))
	}

	longID := "2833999.123456789_1295999.987654321_" + long.Name
	wantEqual(t, "the long id", slices.Contains(listed, longID), true)
	// One character more than the contract allows is refused.
	response, _ := f.get("/v1/stations/" + url.PathEscape("1_2_"+strings.Repeat("📡", 1000-3)))
	wantEqual(t, "too long", response.StatusCode, http.StatusUnprocessableEntity)
	response, _ = f.get("/v1/stations/" + url.PathEscape("1_2_"+strings.Repeat("📡", 1000-4)))
	wantEqual(t, "as long as allowed", response.StatusCode, http.StatusNotFound)
}

func TestCounts(t *testing.T) {
	f := newAPI(t)
	f.load(storetest.Day1, bernA, bernB, zurich, lugano)

	counts := f.getJSON("/v1/stations/counts", http.StatusOK)
	wantEqual(t, "stations", counts["stations"], any(4.0))
	byValue := func(list any) map[string]float64 {
		result := map[string]float64{}
		for _, item := range list.([]any) {
			result[item.(map[string]any)["value"].(string)] = item.(map[string]any)["stations"].(float64)
		}
		return result
	}
	wantEqual(t, "operators", byValue(counts["operators"]), map[string]float64{
		"swisscom": 1, "sunrise": 1, "salt": 2, "sbb": 0, "other": 0,
	})
	wantEqual(t, "kinds", byValue(counts["kinds"]), map[string]float64{
		"outdoor": 3, "outdoor_low_power": 0, "indoor": 1, "tunnel": 0, "temporary": 0, "unknown": 0,
	})
	wantEqual(t, "power classes", byValue(counts["powerClasses"]), map[string]float64{
		"very_low": 0, "low": 0, "medium": 3, "high": 1, "unknown": 0,
	})
	// A site counts once for each of its technologies.
	wantEqual(t, "technologies", byValue(counts["technologies"]), map[string]float64{
		"2G": 1, "3G": 0, "4G": 3, "5G": 3,
	})
	// In the order of the vocabulary.
	wantEqual(t, "order", counts["operators"].([]any)[0].(map[string]any)["value"], any("swisscom"))
}

func TestSnapshots(t *testing.T) {
	f := newAPI(t)
	empty := f.getJSON("/v1/snapshots", http.StatusOK)
	wantEqual(t, "before the first import", []any{empty["snapshots"], empty["total"]}, []any{[]any{}, 0.0})

	f.load(storetest.Day1, bernA)
	f.load(storetest.Day2, bernA, zurich)
	list := f.getJSON("/v1/snapshots", http.StatusOK)
	wantEqual(t, "snapshots", list["snapshots"], any([]any{
		map[string]any{"publishedAt": "2026-11-24T22:01:55.936174Z", "sha256": strings.Repeat("0", 60) + "1124", "sites": 2.0},
		map[string]any{"publishedAt": "2026-11-23T22:01:35.611529Z", "sha256": strings.Repeat("0", 60) + "1123", "sites": 1.0},
	}))
	page := f.getJSON("/v1/snapshots?limit=1&offset=1", http.StatusOK)
	wantEqual(t, "second page", []any{len(page["snapshots"].([]any)), page["total"]}, []any{1, 2.0})
	past := f.getJSON("/v1/snapshots?offset=2", http.StatusOK)
	wantEqual(t, "past the end", []any{past["snapshots"], past["total"]}, []any{[]any{}, 2.0})
}

// Before the first import there is nothing to serve, and the API says so.
func TestBeforeTheFirstImport(t *testing.T) {
	f := newAPI(t)
	for _, path := range []string{
		"/v1/stations", "/v1/stations.csv", "/v1/stations/counts", "/v1/stations/search?lat=46.9&lon=7.4",
		"/v1/changes?from=2026-11-23", "/v1/changes/counts?from=2026-11-23",
		"/v1/stations/counts/history", "/v1/stations/counts/history.csv",
	} {
		response, body := f.get(path)
		if response.StatusCode != http.StatusServiceUnavailable {
			t.Errorf("%s: got status %d: %s", path, response.StatusCode, body)
		}
	}
	response, _ := f.get("/v1/stations/2600640_1199640_Swisscom%20BMAO")
	wantEqual(t, "a station", response.StatusCode, http.StatusNotFound)
}

// The API serves its own contract, and nothing it does not describe.
func TestContract(t *testing.T) {
	f := newAPI(t)
	f.load(storetest.Day1, bernA)
	response, body := f.get("/v1/openapi.json")
	wantEqual(t, "status", response.StatusCode, http.StatusOK)
	wantEqual(t, "Content-Type", response.Header.Get("Content-Type"), "application/openapi+json")
	contract, err := api.New(nil, slog.New(slog.DiscardHandler), 0).OpenAPI()
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(body, contract) {
		t.Error("the served contract is not the one `swisscoverage openapi` prints")
	}

	for _, path := range []string{
		"/", "/docs", "/schemas/Snapshot.json", "/v1/", "/v1/nothing",
		"/v1/openapi.yaml", "/v1/openapi-3.0.json",
	} {
		response, _ := f.get(path)
		wantEqual(t, path, response.StatusCode, http.StatusNotFound)
	}
	response, _ = f.get("/v1/stations/counts", "Accept", "application/cbor")
	wantEqual(t, "another format", response.Header.Get("Content-Type"), "application/json")
}

// cells loads an operator's workbook made of cells, numbered from row 2.
func (f *fixture) cells(operator ofcom.Operator, state, received string, cells ...ofcom.Cell) store.CellFile {
	f.t.Helper()
	file, parsed := storetest.Workbook(operator, state, received, cells...)
	loaded, err := f.database.LoadCellFile(context.Background(), file, parsed)
	if err != nil {
		f.t.Fatal(err)
	}
	return loaded
}

// latestFiles is what a response says of each operator's latest file: its
// name, or nil without one.
func latestFiles(response map[string]any) map[string]any {
	result := map[string]any{}
	order := []string{}
	for _, item := range response["latestFiles"].([]any) {
		entry := item.(map[string]any)
		operator := entry["operator"].(string)
		order = append(order, operator)
		if file, ok := entry["file"].(map[string]any); ok {
			result[operator] = file["name"]
		} else {
			result[operator] = entry["file"]
		}
	}
	result["order"] = strings.Join(order, ",")
	return result
}

// codes returns column C of each cell of a list.
func codes(list any) []string {
	result := []string{}
	for _, item := range list.([]any) {
		result = append(result, item.(map[string]any)["code"].(string))
	}
	return result
}

// withCell returns a copy of a cell after change has edited it.
func withCell(cell ofcom.Cell, change func(*ofcom.Cell)) ofcom.Cell {
	change(&cell)
	return cell
}

// The antenna database's credit, as docs/data-sources.md writes it.
const cellAttribution = "Source: Federal Office of Communications OFCOM, antenna database, " +
	"obtained under the Freedom of Information Act"

func TestStationCells(t *testing.T) {
	f := newAPI(t)
	gone := storetest.Station("Swisscom GONE", 2601000, 1200000)
	f.load(storetest.Day1, bernA, zurich, gone)
	f.load(storetest.Day2, bernA, zurich)
	swisscom := f.cells(ofcom.OperatorSwisscom, "2026-10-12", "2026-12-04",
		storetest.Cell("BMAO 1A", 2600640, 1199640),
		withCell(storetest.Cell("BMAO 2A", 2600641.5, 1199640), func(c *ofcom.Cell) {
			c.FrequencyKHz = storetest.Pointer(int64(3_500_000))
			c.Band = "3600"
			c.Technology = storetest.Pointer(ofcom.Technology5G)
		}),
		storetest.Cell("BMAO 9A", 2600640, 1199800), // too far
		storetest.Cell("GONE 1A", 2601000, 1200000),
		storetest.Cell("BMAO 3A", 2600640, 1199641),
	)
	f.cells(ofcom.OperatorSunrise, "2026-09-02", "2026-12-04", storetest.Cell("ZH601-1 A", 2683328, 1247916))

	const path = "/v1/stations/2600640_1199640_Swisscom%20BMAO/cells"
	list := f.getJSON(path, http.StatusOK)
	wantEqual(t, "attributions", []any{list["attribution"], list["snapshotAttribution"]},
		[]any{cellAttribution, api.Attribution})
	wantEqual(t, "api.CellAttribution", api.CellAttribution, cellAttribution)
	wantEqual(t, "snapshot", list["snapshot"].(map[string]any)["publishedAt"], any("2026-11-24T22:01:55.936174Z"))
	wantEqual(t, "latest files", latestFiles(list), map[string]any{
		"order":    "swisscom,sunrise,salt",
		"swisscom": "antenna-database_swisscom_2026-10-12.xlsx",
		"sunrise":  "antenna-database_sunrise_2026-09-02.xlsx",
		"salt":     nil,
	})
	wantEqual(t, "Salt has none", list["latestFiles"].([]any)[2], any(map[string]any{"operator": "salt", "file": nil}))
	wantEqual(t, "Swisscom's file", list["latestFiles"].([]any)[0].(map[string]any)["file"], any(map[string]any{
		"operator": "swisscom", "name": "antenna-database_swisscom_2026-10-12.xlsx",
		"state": "2026-10-12", "received": "2026-12-04", "rows": 5.0, "cells": 5.0,
		"sha256": swisscom.SHA256,
	}))
	wantEqual(t, "station", list["stationId"], any("2600640_1199640_Swisscom BMAO"))
	// By row: the cell too far away is not the station's.
	wantEqual(t, "cells", codes(list["cells"]), []string{"BMAO 1A", "BMAO 2A", "BMAO 3A"})
	wantEqual(t, "page", []any{list["total"], list["limit"], list["offset"]}, []any{3.0, 100.0, 0.0})
	wantEqual(t, "a cell", list["cells"].([]any)[0], any(map[string]any{
		"file": map[string]any{
			"operator": "swisscom", "name": "antenna-database_swisscom_2026-10-12.xlsx",
			"state": "2026-10-12", "received": "2026-12-04",
		},
		"row": 2.0, "address": "Bern Spitalgasse 33", "note": "Macrocell",
		"code": "BMAO 1A", "stationCode": "BMAO", "cellCode": "1A",
		"unit": 1.0, "standard": 15.0, "technology": "4G", "operator": "swisscom",
		"frequencyKHz": 806000.0, "band": "800",
		"lv95":     map[string]any{"east": 2600640.0, "north": 1199640.0},
		"position": map[string]any{"lat": 46.9478443, "lon": 7.4470391},
		"azimuth":  120.0, "horizontalDiagram": "WIEN 033EA06", "verticalDiagram": "WIEN 033EA06",
		"height": 22.6, "altitude": 540.0, "canton": "BE", "commissioned": "2021-12-01",
		"adaptive": false, "powerLock": false, "subArrays": 1.0, "pci": 123.0,
		"startOfOperation": "2021-12-01", "installationLimitValue": 5.0,
		"dataSheetDate": "2021-06-03", "dataSheetExemption": nil, "kind": "outdoor",
		"distanceToStation": 0.0,
	}))
	second := list["cells"].([]any)[1].(map[string]any)
	wantEqual(t, "the second cell", []any{second["row"], second["band"], second["technology"], second["distanceToStation"]},
		[]any{3.0, "3600", "5G", 1.5})

	// Pages, and a page past the end that still says how many there are.
	page := f.getJSON(path+"?limit=1&offset=1", http.StatusOK)
	wantEqual(t, "second page", []any{codes(page["cells"]), page["total"], page["limit"], page["offset"]},
		[]any{[]string{"BMAO 2A"}, 3.0, 1.0, 1.0})
	past := f.getJSON(path+"?offset=10", http.StatusOK)
	wantEqual(t, "past the end", []any{codes(past["cells"]), past["total"]}, []any{[]string{}, 3.0})

	// Another operator's station, and its own file.
	sunrise := f.getJSON("/v1/stations/2683328_1247916_Sunrise%20ZH601-1/cells", http.StatusOK)
	wantEqual(t, "Zurich", codes(sunrise["cells"]), []string{"ZH601-1 A"})
	wantEqual(t, "Zurich's file", sunrise["cells"].([]any)[0].(map[string]any)["file"], any(map[string]any{
		"operator": "sunrise", "name": "antenna-database_sunrise_2026-09-02.xlsx",
		"state": "2026-09-02", "received": "2026-12-04",
	}))

	// A station the latest snapshot no longer shows has no cells, and is
	// still known.
	left := f.getJSON("/v1/stations/2601000_1200000_Swisscom%20GONE/cells", http.StatusOK)
	wantEqual(t, "a station gone", []any{left["cells"], left["total"], left["stationId"]},
		[]any{[]any{}, 0.0, "2601000_1200000_Swisscom GONE"})

	// Cached as the other responses are.
	response, _ := f.get(path)
	wantEqual(t, "Cache-Control", response.Header.Get("Cache-Control"), "public, max-age=300")
	again, _ := f.get(path, "If-None-Match", response.Header.Get("ETag"))
	wantEqual(t, "revalidated", again.StatusCode, http.StatusNotModified)

	for path, status := range map[string]int{
		"/v1/stations/2600640_1199641_Swisscom%20BMAO/cells":                  http.StatusNotFound,
		"/v1/stations/1_2_Nothing/cells":                                      http.StatusNotFound,
		"/v1/stations/Swisscom%20BMAO/cells":                                  http.StatusUnprocessableEntity,
		"/v1/stations/2600640_1199640_" + strings.Repeat("x", 985) + "/cells": http.StatusUnprocessableEntity,
		path + "?limit=0":         http.StatusUnprocessableEntity,
		path + "?limit=1001":      http.StatusUnprocessableEntity,
		path + "?offset=-1":       http.StatusUnprocessableEntity,
		path + "?limit=":          http.StatusUnprocessableEntity,
		path + "?limit=1&limit=2": http.StatusUnprocessableEntity,
		path + "?band=800":        http.StatusUnprocessableEntity,
		"/v1/stations/2600640_1199640_Swisscom%20BMAO%00/cells": http.StatusNotFound,
	} {
		response, body := f.get(path)
		if response.StatusCode != status {
			t.Errorf("%s: got status %d, want %d: %s", path, response.StatusCode, status, body)
		}
		wantEqual(t, path+": Cache-Control", response.Header.Get("Cache-Control"), "no-store")
	}
	// An identifier whose label holds a slash, percent-encoded, reads back.
	f.load(storetest.Day3, bernA, odd)
	oddCells := f.getJSON("/v1/stations/"+url.PathEscape(api.ID(store.Site{Name: odd.Name, LV95: odd.LV95}))+"/cells",
		http.StatusOK)
	wantEqual(t, "the odd station", []any{oddCells["stationId"], oddCells["total"]}, []any{"2600000_1200000_Other A/B %1?#", 0.0})
}

// The cells of a search, with what decision 43 found for each: a station, or
// why there is none.
func TestSearchCells(t *testing.T) {
	f := newAPI(t)
	tieWest := storetest.Station("Sunrise TIE", 2600400, 1199640)
	tieEast := storetest.Station("Sunrise TIE", 2600500, 1199640)
	f.load(storetest.Day1, bernA, zurich, tieWest, tieEast)
	f.cells(ofcom.OperatorSwisscom, "2026-10-12", "2026-12-04",
		storetest.Cell("BMAO 1A", 2600640, 1199640),
		withCell(storetest.Cell("BMAO 2A", 2600641, 1199640), func(c *ofcom.Cell) {
			c.FrequencyKHz = storetest.Pointer(int64(3_500_000))
			c.Band = "3600"
			c.Technology = storetest.Pointer(ofcom.Technology5G)
			c.Kind = ofcom.CellIndoor
		}),
		storetest.Cell("BMAO 9A", 2600640, 1199800),
		storetest.Cell("NONE 1A", 2600700, 1199640),
		withCell(storetest.Cell("", 2600650, 1199640), func(c *ofcom.Cell) {
			c.FrequencyKHz, c.Band, c.Technology, c.Kind = nil, "", nil, ofcom.CellUnknown
		}),
	)
	f.cells(ofcom.OperatorSunrise, "2026-09-02", "2026-12-04",
		storetest.Cell("TIE 1A", 2600450, 1199640),
		storetest.Cell("ZH601-1 A", 2683328, 1247916),
	)
	const country = "/v1/cells/search?bbox=5.9,45.8,10.5,47.9"

	// By operator, then row in their file.
	found := f.getJSON(country, http.StatusOK)
	wantEqual(t, "attributions", []any{found["attribution"], found["snapshotAttribution"]},
		[]any{cellAttribution, api.Attribution})
	wantEqual(t, "snapshot", found["snapshot"].(map[string]any)["publishedAt"], any("2026-11-23T22:01:35.611529Z"))
	wantEqual(t, "latest files", latestFiles(found), map[string]any{
		"order":    "swisscom,sunrise,salt",
		"swisscom": "antenna-database_swisscom_2026-10-12.xlsx",
		"sunrise":  "antenna-database_sunrise_2026-09-02.xlsx",
		"salt":     nil,
	})
	wantEqual(t, "everything", codes(found["cells"]),
		[]string{"TIE 1A", "ZH601-1 A", "BMAO 1A", "BMAO 2A", "BMAO 9A", "NONE 1A", ""})
	wantEqual(t, "total", found["total"], any(7.0))
	links := map[string][]any{}
	for _, item := range found["cells"].([]any) {
		cell := item.(map[string]any)
		if _, ok := cell["distance"]; ok {
			t.Errorf("%s: a cell found in a box has a distance", cell["code"])
		}
		links[cell["code"].(string)] = []any{cell["stationId"], cell["distanceToStation"], cell["noStation"]}
	}
	wantEqual(t, "stations", links, map[string][]any{
		"TIE 1A":    {nil, nil, "tie"},
		"ZH601-1 A": {"2683328_1247916_Sunrise ZH601-1", 0.0, nil},
		"BMAO 1A":   {"2600640_1199640_Swisscom BMAO", 0.0, nil},
		"BMAO 2A":   {"2600640_1199640_Swisscom BMAO", 1.0, nil},
		"BMAO 9A":   {nil, nil, "too_far"},
		"NONE 1A":   {nil, nil, "unknown_code"},
		"":          {nil, nil, "empty_code"},
	})
	blank := found["cells"].([]any)[6].(map[string]any)
	wantEqual(t, "what the file left blank", []any{blank["band"], blank["technology"], blank["frequencyKHz"], blank["kind"],
		blank["file"].(map[string]any)["name"], blank["row"]},
		[]any{nil, nil, nil, "unknown", "antenna-database_swisscom_2026-10-12.xlsx", 6.0})

	for query, want := range map[string][]string{
		"&band=3600":                      {"BMAO 2A"},
		"&band=800,3600&operator=sunrise": {"TIE 1A", "ZH601-1 A"},
		"&operator=swisscom,salt":         {"BMAO 1A", "BMAO 2A", "BMAO 9A", "NONE 1A", ""},
		"&operator=salt":                  {},
		"&technology=5G":                  {"BMAO 2A"},
		"&technology=2G,3G":               {},
		"&kind=indoor,unknown":            {"BMAO 2A", ""},
		"&band=900":                       {},
	} {
		wantEqual(t, query, codes(f.getJSON(country+query, http.StatusOK)["cells"]), want)
	}

	// Around a point, nearest first, each with its distance from it.
	around := f.getJSON("/v1/cells/search?lat=46.948&lon=7.4474&radius=300", http.StatusOK)
	wantEqual(t, "around", codes(around["cells"]), []string{"", "BMAO 2A", "BMAO 1A", "NONE 1A", "BMAO 9A", "TIE 1A"})
	nearest := around["cells"].([]any)[2].(map[string]any)
	wantEqual(t, "distances", []any{nearest["distance"], nearest["distanceToStation"]}, []any{32.5, 0.0})
	near := f.getJSON("/v1/cells/search?lat=46.948&lon=7.4474&radius=100&band=800", http.StatusOK)
	wantEqual(t, "near, on 800", codes(near["cells"]), []string{"BMAO 1A", "NONE 1A"})

	// Pages.
	page := f.getJSON(country+"&limit=2&offset=2", http.StatusOK)
	wantEqual(t, "page", []any{codes(page["cells"]), page["total"], page["limit"], page["offset"]},
		[]any{[]string{"BMAO 1A", "BMAO 2A"}, 7.0, 2.0, 2.0})
	past := f.getJSON(country+"&offset=10", http.StatusOK)
	wantEqual(t, "past the end", []any{codes(past["cells"]), past["total"]}, []any{[]string{}, 7.0})
}

func TestSearchCellsRefusesWhatItCannotAnswer(t *testing.T) {
	f := newAPI(t)
	f.load(storetest.Day1, bernA)

	for _, query := range []string{
		"",
		"bbox=7,46,8",
		"bbox=8,46,7,47",
		"bbox=NaN,46,8,47",
		"bbox=7,46,8,47&lat=46.9&lon=7.4",
		"lat=46.9",
		"lon=7.4",
		"lat=91&lon=7.4",
		"lat=46.9&lon=7.4&radius=0",
		"lat=46.9&lon=7.4&radius=50001",
		"lat=46.9&lon=7.4&radius=Inf",
		"lat=46.9&lon=7.4&limit=0",
		"lat=46.9&lon=7.4&limit=1001",
		"lat=46.9&lon=7.4&offset=-1",
		"lat=46.9&lon=7.4&band=850",
		"lat=46.9&lon=7.4&band=800,",
		"lat=46.9&lon=7.4&operator=orange",
		"lat=46.9&lon=7.4&operator=sbb",
		"lat=46.9&lon=7.4&operator=salt,sunrise,swisscom,salt",
		"lat=46.9&lon=7.4&technology=6G",
		"lat=46.9&lon=7.4&kind=outdoor,attic",
		"lat=46.9&lon=7.4&kind=femtocell,femtocell,femtocell,femtocell,femtocell,femtocell,femtocell,femtocell",
		"lat=46.9&lon=7.4&bands=800",
		"lat=46.9&lon=7.4&powerClass=high",
		"lat=46.9&lon=7.4&band=",
		"lat=46.9&lon=7.4&band=800&band=900",
		"lat=46.9&lon=7.4&%zz=1",
	} {
		response, body := f.get("/v1/cells/search?" + query)
		var problem map[string]any
		if response.StatusCode != http.StatusUnprocessableEntity ||
			response.Header.Get("Content-Type") != "application/problem+json" ||
			json.Unmarshal(body, &problem) != nil || problem["status"] != 422.0 {
			t.Errorf("%q: got status %d (%s): %s", query, response.StatusCode,
				response.Header.Get("Content-Type"), body)
		}
		wantEqual(t, query+": Cache-Control", response.Header.Get("Cache-Control"), "no-store")
	}
	for _, path := range []string{"/v1/cells/files?limit=1001", "/v1/cells/files?offset=", "/v1/cells/files?operator=salt"} {
		response, body := f.get(path)
		if response.StatusCode != http.StatusUnprocessableEntity {
			t.Errorf("%s: got status %d: %s", path, response.StatusCode, body)
		}
	}
}

func TestCellFiles(t *testing.T) {
	f := newAPI(t)
	empty := f.getJSON("/v1/cells/files", http.StatusOK)
	wantEqual(t, "before the first file", []any{empty["attribution"], empty["files"], empty["total"], latestFiles(empty)},
		[]any{cellAttribution, []any{}, 0.0, map[string]any{
			"order": "swisscom,sunrise,salt", "swisscom": nil, "sunrise": nil, "salt": nil,
		}})
	if _, ok := empty["snapshot"]; ok {
		t.Error("the files link no cell to a site, and name a snapshot")
	}

	older := f.cells(ofcom.OperatorSwisscom, "2026-10-12", "2026-12-04", storetest.Cell("BMAO 1A", 2600640, 1199640))
	f.cells(ofcom.OperatorSunrise, "2026-09-02", "2026-12-04", storetest.Cell("ZH601-1 A", 2683328, 1247916))
	newer := f.cells(ofcom.OperatorSwisscom, "2027-03-01", "2027-03-10",
		storetest.Cell("BMAO 1A", 2600640, 1199640), storetest.Cell("BMAO 2A", 2600640, 1199640))
	// A late file of an older state is kept, and is not the latest.
	f.cells(ofcom.OperatorSwisscom, "2026-11-01", "2027-03-11", storetest.Cell("BMAO 1A", 2600640, 1199640))

	list := f.getJSON("/v1/cells/files", http.StatusOK)
	names := func(list any) []string {
		result := []string{}
		for _, item := range list.([]any) {
			result = append(result, item.(map[string]any)["name"].(string))
		}
		return result
	}
	// By operator, then the latest state first.
	wantEqual(t, "files", names(list["files"]), []string{
		"antenna-database_sunrise_2026-09-02.xlsx",
		"antenna-database_swisscom_2027-03-01.xlsx",
		"antenna-database_swisscom_2026-11-01.xlsx",
		"antenna-database_swisscom_2026-10-12.xlsx",
	})
	wantEqual(t, "total", list["total"], any(4.0))
	wantEqual(t, "latest files", latestFiles(list), map[string]any{
		"order":    "swisscom,sunrise,salt",
		"swisscom": "antenna-database_swisscom_2027-03-01.xlsx",
		"sunrise":  "antenna-database_sunrise_2026-09-02.xlsx",
		"salt":     nil,
	})
	wantEqual(t, "a file", list["files"].([]any)[3], any(map[string]any{
		"operator": "swisscom", "name": "antenna-database_swisscom_2026-10-12.xlsx",
		"state": "2026-10-12", "received": "2026-12-04", "rows": 1.0, "cells": 1.0,
		"sha256": older.SHA256,
	}))
	wantEqual(t, "the latest", list["latestFiles"].([]any)[0].(map[string]any)["file"].(map[string]any)["sha256"],
		any(newer.SHA256))

	page := f.getJSON("/v1/cells/files?limit=1&offset=1", http.StatusOK)
	wantEqual(t, "page", []any{names(page["files"]), page["total"], page["limit"], page["offset"]},
		[]any{[]string{"antenna-database_swisscom_2027-03-01.xlsx"}, 4.0, 1.0, 1.0})
	past := f.getJSON("/v1/cells/files?offset=10", http.StatusOK)
	wantEqual(t, "past the end", []any{names(past["files"]), past["total"]}, []any{[]string{}, 4.0})
}

// Before the first snapshot, the cells cannot be linked to their stations:
// the endpoints that link answer 503, even when files are loaded. Before the
// first file, every list is empty and every operator has none.
func TestCellsBeforeTheFirstImport(t *testing.T) {
	f := newAPI(t)
	linking := []string{
		"/v1/stations/2600640_1199640_Swisscom%20BMAO/cells",
		"/v1/cells/search?lat=46.948&lon=7.4474",
		"/v1/cells.csv",
	}
	check := func(when string) {
		t.Helper()
		for _, path := range linking {
			response, body := f.get(path)
			if response.StatusCode != http.StatusServiceUnavailable ||
				!strings.Contains(string(body), "no snapshot is loaded yet") {
				t.Errorf("%s, %s: got status %d: %s", when, path, response.StatusCode, body)
			}
			wantEqual(t, when+", "+path+": Cache-Control", response.Header.Get("Cache-Control"), "no-store")
		}
	}
	check("before anything")
	f.cells(ofcom.OperatorSwisscom, "2026-10-12", "2026-12-04", storetest.Cell("BMAO 1A", 2600640, 1199640))
	check("with a file only")
	wantEqual(t, "the files", f.getJSON("/v1/cells/files", http.StatusOK)["total"], any(1.0))

	// A snapshot, and no file.
	g := newAPI(t)
	g.load(storetest.Day1, bernA)
	for _, path := range linking[:2] {
		answer := g.getJSON(path, http.StatusOK)
		wantEqual(t, path, []any{answer["cells"], answer["total"], latestFiles(answer)}, []any{
			[]any{}, 0.0,
			map[string]any{"order": "swisscom,sunrise,salt", "swisscom": nil, "sunrise": nil, "salt": nil},
		})
	}
}
