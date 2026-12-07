package archive

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"
)

const (
	checksumA = "f57bc656c5fe7885895f16cb4a7369ae1b8480520d5078b9c253f0122aeda6cc"
	checksumB = "c23c52e27c91e37562e9c8ad190537ef305a7daadb7b5ac72f5a6fe7d9d5663a"
)

// Two lines as the archive writes them: the first original is named after
// its day, the second after its day and time.
const index = `{"published":"2026-11-23T22:01:35.611529Z","sha256":"` + checksumA + `","sites":22777,"release":"raw-2026","file":"mobile-stations_2026-11-23.json.gz"}
{"published":"2026-11-24T22:01:55.936174Z","sha256":"` + checksumB + `","sites":22761,"release":"raw-2026","file":"mobile-stations_2026-11-24T220155Z.json.gz"}
`

func TestParseIndex(t *testing.T) {
	snapshots, err := ParseIndex([]byte(index))
	if err != nil {
		t.Fatal(err)
	}
	want := []Snapshot{
		{
			PublishedAt: time.Date(2026, 11, 23, 22, 1, 35, 611529000, time.UTC),
			SHA256:      checksumA,
			Sites:       22777,
			Release:     "raw-2026",
			File:        "mobile-stations_2026-11-23.json.gz",
		},
		{
			PublishedAt: time.Date(2026, 11, 24, 22, 1, 55, 936174000, time.UTC),
			SHA256:      checksumB,
			Sites:       22761,
			Release:     "raw-2026",
			File:        "mobile-stations_2026-11-24T220155Z.json.gz",
		},
	}
	if !reflect.DeepEqual(snapshots, want) {
		t.Errorf("got %+v, want %+v", snapshots, want)
	}
}

// The archive accepts a publication time with any number of decimals. So
// does the index: what is beyond the microsecond is dropped.
func TestParseIndexReadsATimeWithManyDecimals(t *testing.T) {
	snapshots, err := ParseIndex([]byte(line("published", `"2026-11-23T22:01:35.611529123456Z"`)))
	if err != nil {
		t.Fatal(err)
	}
	want := time.Date(2026, 11, 23, 22, 1, 35, 611529000, time.UTC)
	if !snapshots[0].PublishedAt.Equal(want) {
		t.Errorf("got %s, want %s", snapshots[0].PublishedAt, want)
	}
}

func TestParseIndexOfNothing(t *testing.T) {
	snapshots, err := ParseIndex([]byte("\n"))
	if err != nil || len(snapshots) != 0 {
		t.Errorf("got %v and %v, want no snapshot and no error", snapshots, err)
	}
}

// line returns a line of the index with one field replaced by a JSON value.
func line(field, value string) string {
	fields := map[string]string{
		"published": `"2026-11-23T22:01:35.611529Z"`,
		"sha256":    `"` + checksumA + `"`,
		"sites":     `22777`,
		"release":   `"raw-2026"`,
		"file":      `"mobile-stations_2026-11-23.json.gz"`,
	}
	fields[field] = value
	var parts []string
	for _, name := range []string{"published", "sha256", "sites", "release", "file"} {
		if fields[name] != "" {
			parts = append(parts, `"`+name+`":`+fields[name])
		}
	}
	return "{" + strings.Join(parts, ",") + "}"
}

func TestParseIndexRefusesWhatItDoesNotExpect(t *testing.T) {
	tests := []struct {
		name, index, want string
	}{
		{"a line that is not JSON", "not json", "line 1: not a JSON object"},
		{"a time that is not one", line("published", `"yesterday"`), `unexpected publication time "yesterday"`},
		{"a checksum in capitals", line("sha256", `"`+strings.ToUpper(checksumA)+`"`), "unexpected checksum"},
		{"a short checksum", line("sha256", `"abc"`), `unexpected checksum "abc"`},
		{"no number of sites", line("sites", ""), "no number of sites"},
		{"a negative number of sites", line("sites", "-1"), "no number of sites"},
		{"a release that is an address", line("release", `"../../evil"`), `unexpected release "../../evil"`},
		{"a file that is a path", line("file", `"../mobile-stations_2026-11-23.json.gz"`), "unexpected file name"},
		{"a file with a query", line("file", `"mobile-stations_2026-11-23.json.gz?x=1"`), "unexpected file name"},
		{"a file on another host", line("file", `"//evil.example/mobile-stations_2026-11-23.json.gz"`), "unexpected file name"},
		{
			"two lines in the wrong order",
			line("published", `"2026-11-24T22:01:55Z"`) + "\n" + line("published", `"2026-11-23T22:01:35Z"`),
			"line 2: published at 2026-11-23T22:01:35Z, which is not after the line before",
		},
		{
			"the same time twice",
			line("sites", "1") + "\n" + line("sites", "2"),
			"line 2: published at",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			snapshots, err := ParseIndex([]byte(test.index))
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Errorf("got %v and error %v, want an error containing %q", snapshots, err, test.want)
			}
		})
	}
}

func gzipped(t *testing.T, data []byte) []byte {
	t.Helper()
	var buffer bytes.Buffer
	writer := gzip.NewWriter(&buffer)
	if _, err := writer.Write(data); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return buffer.Bytes()
}

func checksum(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// serve starts an archive that answers each path with the given body.
func serve(t *testing.T, files map[string][]byte) *Client {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, ok := files[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Write(body)
	}))
	t.Cleanup(server.Close)
	return &Client{
		IndexURL:    server.URL + "/index",
		ReleasesURL: server.URL + "/releases/",
		HTTP:        server.Client(),
	}
}

func TestClientReadsTheIndexAndAFile(t *testing.T) {
	original := []byte(`{"type":"FeatureCollection"}`)
	snapshot := Snapshot{
		SHA256:  checksum(original),
		Release: "raw-2026",
		File:    "mobile-stations_2026-11-23.json.gz",
	}
	client := serve(t, map[string][]byte{
		"/index": []byte(index),
		"/releases/raw-2026/mobile-stations_2026-11-23.json.gz": gzipped(t, original),
	})

	snapshots, err := client.Index(context.Background())
	if err != nil || len(snapshots) != 2 {
		t.Fatalf("got %d snapshots and error %v, want 2", len(snapshots), err)
	}
	data, err := client.Download(context.Background(), snapshot)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(data, original) {
		t.Errorf("got %q, want the original", data)
	}
}

func TestClientRefusesAFileThatIsNotTheOneListed(t *testing.T) {
	original := []byte(`{"type":"FeatureCollection"}`)
	listed := Snapshot{
		SHA256:  checksum(original),
		Release: "raw-2026",
		File:    "mobile-stations_2026-11-23.json.gz",
	}
	path := "/releases/raw-2026/mobile-stations_2026-11-23.json.gz"
	tests := []struct {
		name     string
		files    map[string][]byte
		snapshot Snapshot
		want     string
	}{
		{
			name:     "other content",
			files:    map[string][]byte{path: gzipped(t, []byte(`{"type":"Feature"}`))},
			snapshot: listed,
			want:     "has checksum " + checksum([]byte(`{"type":"Feature"}`)) + ", and the index says " + listed.SHA256,
		},
		{
			name:     "not gzipped",
			files:    map[string][]byte{path: original},
			snapshot: listed,
			want:     "is not a gzip file",
		},
		{
			name:     "cut short",
			files:    map[string][]byte{path: gzipped(t, original)[:20]},
			snapshot: listed,
			want:     "decompressing mobile-stations_2026-11-23.json.gz",
		},
		{
			name:     "missing",
			files:    map[string][]byte{},
			snapshot: listed,
			want:     "answered 404 Not Found",
		},
		{
			name:  "a name that would leave the releases",
			files: map[string][]byte{path: gzipped(t, original)},
			snapshot: Snapshot{
				SHA256:  listed.SHA256,
				Release: "raw-2026/../raw-2026",
				File:    listed.File,
			},
			want: "unexpected file name",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			client := serve(t, test.files)

			data, err := client.Download(context.Background(), test.snapshot)

			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Errorf("got %d bytes and error %v, want an error containing %q", len(data), err, test.want)
			}
		})
	}
}

func TestClientReportsAnIndexItCannotRead(t *testing.T) {
	client := serve(t, map[string][]byte{"/index": []byte("not json\n")})
	if _, err := client.Index(context.Background()); err == nil ||
		!strings.Contains(err.Error(), "reading the archive's index: line 1") {
		t.Errorf("an index that is not one: got %v", err)
	}

	client = serve(t, map[string][]byte{})
	if _, err := client.Index(context.Background()); err == nil ||
		!strings.Contains(err.Error(), "answered 404 Not Found") {
		t.Errorf("a missing index: got %v", err)
	}
}

func TestClientStopsReadingAtTheLimit(t *testing.T) {
	client := serve(t, map[string][]byte{"/index": []byte("123456")})
	url := client.IndexURL

	if data, err := client.get(context.Background(), url, 6); err != nil || string(data) != "123456" {
		t.Errorf("at the limit: got %q and %v", data, err)
	}
	if _, err := client.get(context.Background(), url, 5); err == nil ||
		!strings.Contains(err.Error(), "more than 5 bytes") {
		t.Errorf("over the limit: got %v", err)
	}
}

func TestReadAtMost(t *testing.T) {
	data, err := readAtMost(strings.NewReader("12345"), 5)
	if err != nil || string(data) != "12345" {
		t.Errorf("at the limit: got %q and %v", data, err)
	}
	if _, err := readAtMost(strings.NewReader("123456"), 5); err == nil ||
		!strings.Contains(err.Error(), "more than 5 bytes") {
		t.Errorf("over the limit: got %v", err)
	}
}

// testdata/deliveries.ndjson is the index of swisscoverage-data at commit
// d6d708c, as it lists the delivery of 4 Dec 2026: OFCOM's guide, then the
// workbooks of Sunrise and Swisscom.
func realDeliveries(t *testing.T) []byte {
	t.Helper()
	data, err := os.ReadFile("testdata/deliveries.ndjson")
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func day(year int, month time.Month, d int) time.Time {
	return time.Date(year, month, d, 0, 0, 0, 0, time.UTC)
}

func TestParseDeliveriesReadsTheRealIndex(t *testing.T) {
	files, err := ParseDeliveries(realDeliveries(t))
	if err != nil {
		t.Fatal(err)
	}
	want := []DeliveryFile{
		{
			Received:  day(2026, time.December, 4),
			Release:   "antenna-database-2026-12-04",
			File:      "antenna-database_guide_2026-12-04.pdf",
			SHA256:    "415a8fc33c7bcbda15b3f5c6c01a3853245d9b2b8570957317db871c8c0c61aa",
			Content:   ContentGuide,
			Reference: "BAKOM-D-03003501/274",
			Original: OriginalFile{
				File:   "2026-12-04 Erläuterungen der Tabelle aus der ANT-DB.pdf",
				SHA256: "415a8fc33c7bcbda15b3f5c6c01a3853245d9b2b8570957317db871c8c0c61aa",
			},
		},
		{
			Received:  day(2026, time.December, 4),
			Release:   "antenna-database-2026-12-04",
			File:      "antenna-database_sunrise_2026-09-02.xlsx",
			SHA256:    "31f38d87207a229ecc817e4b96470d78bcec35e8c8d3c54aa9896b6a69fca8ba",
			Content:   ContentCells,
			Reference: "BAKOM-D-03003501/274",
			Original: OriginalFile{
				File:   "Betriebsdaten_Sunrise_3G_4G_5G_SUI_260902.xlsx",
				SHA256: "2041b0fe82b68db8e58801546fc9f2e78ef1db1d7a448c1a4a81a7f45f4cb33c",
			},
			Operator: "sunrise",
			State:    day(2026, time.September, 2),
			Rows:     60525,
			Columns:  []string{"B", "C", "E", "F", "G", "H", "I", "J", "L", "O", "P", "Q", "R", "S", "U", "V", "X", "Z", "AA"},
		},
		{
			Received:  day(2026, time.December, 4),
			Release:   "antenna-database-2026-12-04",
			File:      "antenna-database_swisscom_2026-10-12.xlsx",
			SHA256:    "861a540e55306f2855cf9113ed55ce3735deefbb97763f8be5795dab06c99b2c",
			Content:   ContentCells,
			Reference: "BAKOM-D-03003501/274",
			Original: OriginalFile{
				File:   "Swisscom_Betriebsdaten_4G_5G_SUI_261012.xlsx",
				SHA256: "a80648fad2c25d377e1ad1a67fd299d6f6de080f878088e406cf091cdbcc3b73",
			},
			Operator: "swisscom",
			State:    day(2026, time.October, 12),
			Rows:     116412,
			Columns: []string{"A", "B", "C", "D", "E", "F", "G", "H", "I", "J", "L", "M", "N", "O", "P", "Q", "R", "S",
				"T", "U", "V", "X", "Y", "Z", "AA"},
		},
	}
	if !reflect.DeepEqual(files, want) {
		t.Errorf("got %+v, want %+v", files, want)
	}

	workbooks := Workbooks(files)
	if len(workbooks) != 2 || workbooks[0].Operator != "sunrise" || workbooks[1].Operator != "swisscom" {
		t.Errorf("Workbooks: got %+v, want Sunrise's then Swisscom's", workbooks)
	}
}

// An index that lists nothing is refused, as the archive's check.sh refuses
// it: an empty answer is not an archive without deliveries.
func TestParseDeliveriesOfNothing(t *testing.T) {
	for _, index := range []string{"", "\n"} {
		files, err := ParseDeliveries([]byte(index))
		if err == nil || !strings.Contains(err.Error(), "the index lists no file") {
			t.Errorf("%q: got %v and %v, want an error", index, files, err)
		}
	}
	if workbooks := Workbooks(nil); len(workbooks) != 0 {
		t.Errorf("Workbooks of nothing: got %v", workbooks)
	}
}

const (
	workbookSum = "861a540e55306f2855cf9113ed55ce3735deefbb97763f8be5795dab06c99b2c"
	originalSum = "a80648fad2c25d377e1ad1a67fd299d6f6de080f878088e406cf091cdbcc3b73"
)

// workbookLine returns the index's line for Swisscom's workbook, with the
// given fields replaced by JSON values, or removed when the value is empty.
func workbookLine(changes map[string]string) string {
	fields := map[string]string{
		"received":  `"2026-12-04"`,
		"release":   `"antenna-database-2026-12-04"`,
		"file":      `"antenna-database_swisscom_2026-10-12.xlsx"`,
		"sha256":    `"` + workbookSum + `"`,
		"content":   `"cells"`,
		"reference": `"BAKOM-D-03003501/274"`,
		"operator":  `"swisscom"`,
		"state":     `"2026-10-12"`,
		"rows":      `116412`,
		"columns":   `["A","B","C"]`,
		"original":  `{"file":"Swisscom_Betriebsdaten_4G_5G_SUI_261012.xlsx","sha256":"` + originalSum + `"}`,
	}
	return deliveryLine(fields, changes)
}

// guideLine returns the index's line for OFCOM's guide, changed the same way.
func guideLine(changes map[string]string) string {
	fields := map[string]string{
		"received":  `"2026-12-04"`,
		"release":   `"antenna-database-2026-12-04"`,
		"file":      `"antenna-database_guide_2026-12-04.pdf"`,
		"sha256":    `"` + originalSum + `"`,
		"content":   `"guide"`,
		"reference": `"BAKOM-D-03003501/274"`,
		"original":  `{"file":"guide.pdf","sha256":"` + originalSum + `"}`,
	}
	return deliveryLine(fields, changes)
}

func deliveryLine(fields, changes map[string]string) string {
	for name, value := range changes {
		fields[name] = value
	}
	var parts []string
	for _, name := range []string{"received", "release", "file", "sha256", "content", "reference",
		"operator", "state", "rows", "columns", "original", "extra"} {
		if fields[name] != "" {
			parts = append(parts, `"`+name+`":`+fields[name])
		}
	}
	return "{" + strings.Join(parts, ",") + "}"
}

func TestParseDeliveriesAcceptsTheLinesOfTheTest(t *testing.T) {
	files, err := ParseDeliveries([]byte(guideLine(nil) + "\n" + workbookLine(nil) + "\n"))
	if err != nil || len(files) != 2 {
		t.Fatalf("got %+v and %v, want two files", files, err)
	}
}

// What the archive's check.sh accepts and changes no meaning is read as
// written: a refusal would stop every import.
func TestParseDeliveriesAcceptsWhatTheArchiveAccepts(t *testing.T) {
	long := strings.Repeat("Erläuterungen ", 30) + ".xlsx"
	index := workbookLine(map[string]string{
		"reference": `" BAKOM-D-03003501/274 "`,
		"original":  `{"file":"` + long + `","sha256":"` + originalSum + `"}`,
		"columns":   `["C","C"]`,
	})
	files, err := ParseDeliveries([]byte(index))
	if err != nil {
		t.Fatal(err)
	}
	if files[0].Reference != " BAKOM-D-03003501/274 " || files[0].Original.File != long ||
		!reflect.DeepEqual(files[0].Columns, []string{"C", "C"}) {
		t.Errorf("got %+v, want the values as written", files[0])
	}
}

func TestParseDeliveriesRefusesWhatItDoesNotExpect(t *testing.T) {
	type changes = map[string]string
	tests := []struct {
		name, index, want string
	}{
		{"a line that is not JSON", "not json", "line 1: not a line of the index"},
		{"two objects on a line", workbookLine(nil) + workbookLine(nil), "more than one JSON object"},
		{"a line that is not an object", `["cells"]`, "not a JSON object"},
		{"a field without a value", `{"received":}`, "not a line of the index: invalid character"},
		{"a line cut short", `{"received":"2026-12-04"`, "not a line of the index: unexpected end of JSON input"},
		{"a line that is not UTF-8", workbookLine(changes{"reference": "\"BAKOM\xff\""}), "not UTF-8"},
		{"an empty line between two", guideLine(nil) + "\n\n" + workbookLine(nil), "line 2: empty"},
		{"an empty line at the end", guideLine(nil) + "\n\n", "line 2: empty"},
		{"a field it does not know", workbookLine(changes{"extra": `true`}), `unknown field "extra"`},
		{"a field in capitals", strings.Replace(workbookLine(nil), `"sha256"`, `"SHA256"`, 1), `unknown field "SHA256"`},
		{"a field given twice", strings.Replace(workbookLine(nil), `"content"`, `"rows":1,"content"`, 1),
			`field "rows" given twice`},
		{"a field of the original given twice", workbookLine(changes{
			"original": `{"file":"a.xlsx","sha256":"` + originalSum + `","file":"b.xlsx"}`,
		}), `the original: field "file" given twice`},
		{"an original that is not an object", workbookLine(changes{"original": `"a.xlsx"`}),
			"the original: not a JSON object"},
		{"a field of the original it does not know", workbookLine(changes{
			"original": `{"file":"a.xlsx","sha256":"` + originalSum + `","size":1}`,
		}), `unknown field "size"`},
		{"a day that is not one", workbookLine(changes{"received": `"2026-12-32"`}), `unexpected day received "2026-12-32"`},
		{"no day", workbookLine(changes{"received": ""}), `unexpected day received ""`},
		{"a release of another day", workbookLine(changes{"release": `"antenna-database-2026-12-05"`}),
			`unexpected release "antenna-database-2026-12-05" for a file received 2026-12-04`},
		{"a release that is an address", workbookLine(changes{"release": `"../../evil"`}), `unexpected release "../../evil"`},
		{"a file that is a path", workbookLine(changes{"file": `"../antenna-database_swisscom_2026-10-12.xlsx"`}),
			"unexpected file name"},
		{"a file with a query", workbookLine(changes{"file": `"antenna-database_swisscom_2026-10-12.xlsx?x=1"`}),
			"unexpected file name"},
		{"a file on another host", workbookLine(changes{"file": `"//evil.example/antenna-database_swisscom_2026-10-12.xlsx"`}),
			"unexpected file name"},
		{"a checksum in capitals", workbookLine(changes{"sha256": `"` + strings.ToUpper(workbookSum) + `"`}),
			"unexpected checksum"},
		{"a short checksum", workbookLine(changes{"sha256": `"abc"`}), `unexpected checksum "abc"`},
		{"no reference", workbookLine(changes{"reference": ""}), `unexpected reference ""`},
		{"no original", workbookLine(changes{"original": ""}), "no original file"},
		{"a null original", workbookLine(changes{"original": "null"}), "no original file"},
		{"an original without a name", workbookLine(changes{"original": `{"sha256":"` + originalSum + `"}`}),
			`unexpected original file name ""`},
		{"an original without a checksum", workbookLine(changes{"original": `{"file":"a.xlsx"}`}),
			`unexpected checksum "" of the original`},
		{"a content it does not know", workbookLine(changes{"content": `"map"`}), `unexpected content "map"`},
		{"no content", workbookLine(changes{"content": ""}), `unexpected content ""`},
		{"a workbook as sent", workbookLine(changes{"sha256": `"` + originalSum + `"`}),
			"a workbook whose checksum is that of the original"},
		{"an operator it does not know", workbookLine(changes{"operator": `"upc"`}), `unexpected operator "upc"`},
		{"no operator", workbookLine(changes{"operator": ""}), "unexpected operator none"},
		{"no state", workbookLine(changes{"state": ""}), "no state date"},
		{"a state that is not a day", workbookLine(changes{"state": `"2026-02-30"`}), `unexpected state date "2026-02-30"`},
		{"a workbook named after another state", workbookLine(changes{"state": `"2026-10-13"`}),
			`a workbook named "antenna-database_swisscom_2026-10-12.xlsx", not "antenna-database_swisscom_2026-10-13.xlsx"`},
		{"a workbook named after another operator", workbookLine(changes{"operator": `"salt"`}),
			`not "antenna-database_salt_2026-10-12.xlsx"`},
		{"a workbook that is a PDF", workbookLine(changes{"file": `"antenna-database_swisscom_2026-10-12.pdf"`}),
			`not "antenna-database_swisscom_2026-10-12.xlsx"`},
		{"no rows", workbookLine(changes{"rows": ""}), "no number of rows"},
		{"zero rows", workbookLine(changes{"rows": "0"}), "no number of rows"},
		{"a fraction of a row", workbookLine(changes{"rows": "1.5"}), "not a line of the index"},
		{"rows as text", workbookLine(changes{"rows": `"12"`}), "not a line of the index"},
		{"no columns", workbookLine(changes{"columns": ""}), "no columns"},
		{"an empty list of columns", workbookLine(changes{"columns": "[]"}), "no columns"},
		{"a column in lower case", workbookLine(changes{"columns": `["a"]`}), `unexpected column "a"`},
		{"a column of three letters", workbookLine(changes{"columns": `["AAA"]`}), `unexpected column "AAA"`},
		{"a column that is not text", workbookLine(changes{"columns": `["C",null]`}), `unexpected column ""`},
		{"a guide with an operator", guideLine(changes{"operator": `"swisscom"`}),
			`a guide with the field "operator" of a workbook`},
		{"a guide with rows", guideLine(changes{"rows": "1"}), `a guide with the field "rows" of a workbook`},
		{"a guide with no rows", guideLine(changes{"rows": "null"}), `a guide with the field "rows" of a workbook`},
		{"a guide that is a workbook", guideLine(changes{"file": `"antenna-database_guide_2026-12-04.xlsx"`}),
			"not a PDF"},
		{"a guide changed", guideLine(changes{"sha256": `"` + workbookSum + `"`}),
			"a guide whose checksum is not that of the original"},
		{
			"two lines in the wrong order of names",
			workbookLine(nil) + "\n" + guideLine(nil),
			"line 2: antenna-database_guide_2026-12-04.pdf received 2026-12-04 comes after " +
				"antenna-database_swisscom_2026-10-12.xlsx received 2026-12-04",
		},
		{
			"two lines in the wrong order of days",
			guideLine(changes{
				"received": `"2026-12-05"`, "release": `"antenna-database-2026-12-05"`,
				"file": `"antenna-database_guide_2026-12-05.pdf"`,
			}) + "\n" + guideLine(nil),
			"line 2: antenna-database_guide_2026-12-04.pdf received 2026-12-04 comes after",
		},
		{"a file listed twice", guideLine(nil) + "\n" + guideLine(nil), "line 2: antenna-database_guide_2026-12-04.pdf"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			files, err := ParseDeliveries([]byte(test.index))
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Errorf("got %+v and error %v, want an error containing %q", files, err, test.want)
			}
		})
	}
}

// A later delivery, with Salt's workbook, follows the first one.
func TestParseDeliveriesReadsALaterDelivery(t *testing.T) {
	later := workbookLine(map[string]string{
		"received": `"2027-01-15"`, "release": `"antenna-database-2027-01-15"`,
		"file": `"antenna-database_salt_2026-12-31.xlsx"`, "operator": `"salt"`, "state": `"2026-12-31"`,
	})
	files, err := ParseDeliveries(append(realDeliveries(t), later+"\n"...))
	if err != nil {
		t.Fatal(err)
	}
	if n := len(files); n != 4 || files[3].Operator != "salt" || !files[3].State.Equal(day(2026, time.December, 31)) ||
		files[3].Release != "antenna-database-2027-01-15" {
		t.Errorf("got %+v, want Salt's workbook last", files)
	}
}

func TestClientReadsTheDeliveriesAndAWorkbook(t *testing.T) {
	workbook := []byte("PK\x03\x04 a workbook")
	listed := DeliveryFile{
		Release: "antenna-database-2026-12-04",
		File:    "antenna-database_swisscom_2026-10-12.xlsx",
		SHA256:  checksum(workbook),
		Content: ContentCells,
	}
	client := serve(t, map[string][]byte{
		"/deliveries": realDeliveries(t),
		"/releases/antenna-database-2026-12-04/antenna-database_swisscom_2026-10-12.xlsx": workbook,
	})
	client.DeliveriesURL = client.IndexURL[:len(client.IndexURL)-len("/index")] + "/deliveries"

	files, err := client.Deliveries(context.Background())
	if err != nil || len(files) != 3 {
		t.Fatalf("got %d files and error %v, want 3", len(files), err)
	}
	data, err := client.DownloadWorkbook(context.Background(), listed)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(data, workbook) {
		t.Errorf("got %q, want the workbook", data)
	}
}

func TestClientRefusesAWorkbookThatIsNotTheOneListed(t *testing.T) {
	workbook := []byte("PK\x03\x04 a workbook")
	listed := DeliveryFile{
		Release: "antenna-database-2026-12-04",
		File:    "antenna-database_swisscom_2026-10-12.xlsx",
		SHA256:  checksum(workbook),
		Content: ContentCells,
	}
	path := "/releases/antenna-database-2026-12-04/antenna-database_swisscom_2026-10-12.xlsx"
	with := func(change func(*DeliveryFile)) DeliveryFile {
		file := listed
		change(&file)
		return file
	}
	tests := []struct {
		name  string
		files map[string][]byte
		file  DeliveryFile
		want  string
	}{
		{
			name:  "other content",
			files: map[string][]byte{path: []byte("PK\x03\x04 another workbook")},
			file:  listed,
			want: "has checksum " + checksum([]byte("PK\x03\x04 another workbook")) +
				", and the index says " + listed.SHA256,
		},
		{
			name:  "cut short",
			files: map[string][]byte{path: workbook[:5]},
			file:  listed,
			want:  "has checksum " + checksum(workbook[:5]),
		},
		{
			name:  "missing",
			files: map[string][]byte{},
			file:  listed,
			want:  "answered 404 Not Found",
		},
		{
			name:  "the guide",
			files: map[string][]byte{path: workbook},
			file:  with(func(f *DeliveryFile) { f.Content = ContentGuide }),
			want:  "is not a workbook",
		},
		{
			name:  "a release that would leave the releases",
			files: map[string][]byte{path: workbook},
			file:  with(func(f *DeliveryFile) { f.Release = "antenna-database-2026-12-04/../antenna-database-2026-12-04" }),
			want:  "unexpected file name",
		},
		{
			name:  "a file that is a path",
			files: map[string][]byte{path: workbook},
			file:  with(func(f *DeliveryFile) { f.File = "../" + listed.File }),
			want:  "unexpected file name",
		},
		{
			name:  "a PDF",
			files: map[string][]byte{path: workbook},
			file:  with(func(f *DeliveryFile) { f.File = "antenna-database_swisscom_2026-10-12.pdf" }),
			want:  "unexpected file name",
		},
		{
			name:  "no checksum to compare with",
			files: map[string][]byte{path: workbook},
			file:  with(func(f *DeliveryFile) { f.SHA256 = "" }),
			want:  `unexpected checksum ""`,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			client := serve(t, test.files)

			data, err := client.DownloadWorkbook(context.Background(), test.file)

			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Errorf("got %d bytes and error %v, want an error containing %q", len(data), err, test.want)
			}
		})
	}
}

// A workbook larger than the bound is refused before its checksum is
// computed, and the download stops there.
func TestClientStopsAWorkbookAtTheLimit(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		chunk := make([]byte, 1<<20)
		for range maxWorkbookBytes>>20 + 8 {
			if _, err := w.Write(chunk); err != nil {
				return
			}
		}
	}))
	t.Cleanup(server.Close)
	client := &Client{ReleasesURL: server.URL, HTTP: server.Client()}
	file := DeliveryFile{
		Release: "antenna-database-2026-12-04",
		File:    "antenna-database_swisscom_2026-10-12.xlsx",
		SHA256:  workbookSum,
		Content: ContentCells,
	}

	_, err := client.DownloadWorkbook(context.Background(), file)

	if err == nil || !strings.Contains(err.Error(), "more than 67108864 bytes") {
		t.Errorf("got %v, want an error about the bound", err)
	}
}

func TestClientReportsADeliveriesIndexItCannotRead(t *testing.T) {
	client := serve(t, map[string][]byte{"/index": []byte("not json\n")})
	client.DeliveriesURL = client.IndexURL
	if _, err := client.Deliveries(context.Background()); err == nil ||
		!strings.Contains(err.Error(), "reading the deliveries' index: line 1") {
		t.Errorf("an index that is not one: got %v", err)
	}

	client = serve(t, map[string][]byte{})
	client.DeliveriesURL = client.IndexURL
	if _, err := client.Deliveries(context.Background()); err == nil ||
		!strings.Contains(err.Error(), "answered 404 Not Found") {
		t.Errorf("a missing index: got %v", err)
	}

	client.DeliveriesURL = ""
	if _, err := client.Deliveries(context.Background()); err == nil ||
		!strings.Contains(err.Error(), "no address given") {
		t.Errorf("no address: got %v", err)
	}
}
