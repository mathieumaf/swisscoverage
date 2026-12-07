package main

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/mathieumaf/swisscoverage/backend/internal/ofcom"
	"github.com/mathieumaf/swisscoverage/backend/internal/testdb"
)

// The import of the antenna database's workbooks, end to end: an archive
// served by a test server, with workbooks made from the parser's samples,
// loaded into a database of the test's own.

// sampleWorkbook returns the parser's sample of an operator's workbook,
// "swisscom" (24 rows) or "sunrise" (21 rows), with only the rows below the
// header that keep accepts, by their number in the sheet. A nil keep keeps
// every row.
func sampleWorkbook(t *testing.T, operator string, keep func(row int) bool) []byte {
	t.Helper()
	data := []byte(readFile(t, "../../internal/ofcom/testdata/antenna-database-"+operator+".sample.xlsx"))
	if keep == nil {
		return data
	}
	rows := regexp.MustCompile(`(?s)<row r="(\d+)"[^>]*>.*?</row>`)
	return editWorkbook(t, data, "xl/worksheets/sheet1.xml", func(sheet string) string {
		return rows.ReplaceAllStringFunc(sheet, func(row string) string {
			number, err := strconv.Atoi(rows.FindStringSubmatch(row)[1])
			if err != nil {
				t.Fatal(err)
			}
			if number == 1 || keep(number) {
				return row
			}
			return ""
		})
	})
}

// rowsUpTo keeps the rows of the sheet up to last.
func rowsUpTo(last int) func(int) bool {
	return func(row int) bool { return row <= last }
}

// editWorkbook returns a workbook whose part has been changed by edit.
func editWorkbook(t *testing.T, data []byte, part string, edit func(string) string) []byte {
	t.Helper()
	reader, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	var buffer bytes.Buffer
	writer := zip.NewWriter(&buffer)
	for _, file := range reader.File {
		opened, err := file.Open()
		if err != nil {
			t.Fatal(err)
		}
		content, err := io.ReadAll(opened)
		opened.Close()
		if err != nil {
			t.Fatal(err)
		}
		if file.Name == part {
			content = []byte(edit(string(content)))
		}
		out, err := writer.Create(file.Name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := out.Write(content); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return buffer.Bytes()
}

// addWorkbook archives a workbook as an operator's file of the state date,
// received on a day, and lists it at the end of the deliveries' index, with
// the rows the parser reads. The index lists files by day received, then
// name: tests add them in that order. It returns the line's SHA-256.
func (a *testArchive) addWorkbook(operator, state, received string, data []byte) string {
	a.t.Helper()
	parsed, err := ofcom.ParseAntennaDatabase(data)
	if err != nil {
		a.t.Fatal(err)
	}
	return a.listWorkbook(operator, state, received, data, parsed.Rows)
}

// listWorkbook is addWorkbook with the rows the index gives.
func (a *testArchive) listWorkbook(operator, state, received string, data []byte, rows int) string {
	a.t.Helper()
	release := "antenna-database-" + received
	name := "antenna-database_" + operator + "_" + state + ".xlsx"
	a.files["/releases/"+release+"/"+name] = data
	sum := sha256.Sum256(data)
	checksum := hex.EncodeToString(sum[:])
	// The archived copy lost the names Excel records: the original has
	// another checksum.
	original := sha256.Sum256(append([]byte("as sent: "), data...))
	line, err := json.Marshal(map[string]any{
		"received": received, "release": release, "file": name, "sha256": checksum,
		"content": "cells", "reference": "sample",
		"original": map[string]string{"file": operator + ".xlsx", "sha256": hex.EncodeToString(original[:])},
		"operator": operator, "state": state, "rows": rows, "columns": []string{"C", "G", "H", "I", "J"},
	})
	if err != nil {
		a.t.Fatal(err)
	}
	a.deliveries = append(a.deliveries, string(line)+"\n")
	return checksum
}

func cellCounts(t *testing.T, address string) string {
	t.Helper()
	counts := testdb.Query(t, address, `SELECT (SELECT count(*) FROM cell_file), (SELECT count(*) FROM cell)`)
	return strings.Join(counts[0], " ")
}

// The import runs as swisscoverage_ingest, which may add rows and end
// periods, and nothing else: that is enough for snapshots and workbooks.
func TestIngestLoadsTheWorkbooks(t *testing.T) {
	address := migrated(t)
	ingest := asRole(t, address, "swisscoverage_ingest")
	archive := newArchive(t)
	archive.add(23, sampleWith(t, unchanged))
	archive.addWorkbook("sunrise", "2026-09-02", "2026-10-20", sampleWorkbook(t, "sunrise", nil))
	archive.addWorkbook("swisscom", "2026-10-12", "2026-10-20", sampleWorkbook(t, "swisscom", nil))

	stdout, stderr, status := callWith(t, ingest, archive.arguments()...)

	const want = `2026-10-23T22:01:35Z: 9 sites, 9 appeared, 0 disappeared, 0 changed, 0 warnings
Loaded 1 snapshot. The database holds the 1 snapshot of the archive.
antenna-database-2026-10-20/antenna-database_sunrise_2026-09-02.xlsx: 21 rows, 21 cells, 0 warnings
antenna-database-2026-10-20/antenna-database_swisscom_2026-10-12.xlsx: 24 rows, 24 cells, 0 warnings
Loaded 2 workbooks. The database holds 2 workbooks of the antenna database.
`
	if stdout != want || stderr != "" || status != 0 {
		t.Errorf("got status %d, stderr %q and output:\n%s\nwant:\n%s", status, stderr, stdout, want)
	}
	if got := cellCounts(t, address); got != "2 45" {
		t.Errorf("got %s files and cells, want 2 files and their 45 cells", got)
	}

	// Running it again changes nothing.
	stdout, stderr, status = callWith(t, ingest, archive.arguments()...)
	const nothing = "Nothing to load: the database holds the 1 snapshot of the archive.\n" +
		"Nothing to load: the database holds 2 workbooks of the antenna database.\n"
	if stdout != nothing || stderr != "" || status != 0 {
		t.Errorf("second run: got status %d, output %q and stderr %q", status, stdout, stderr)
	}
	if got := cellCounts(t, address); got != "2 45" {
		t.Errorf("after a second run: got %s files and cells, want what the first run left", got)
	}

	// A later delivery: Swisscom's next state, and an older state of
	// Sunrise's, received late, which is kept as history. Only they load,
	// each operator's in the order of its states.
	archive.addWorkbook("sunrise", "2026-08-01", "2026-10-21", sampleWorkbook(t, "sunrise", rowsUpTo(11)))
	archive.addWorkbook("swisscom", "2026-10-15", "2026-10-21", sampleWorkbook(t, "swisscom", rowsUpTo(14)))
	stdout, stderr, status = callWith(t, ingest, archive.arguments()...)
	const wantLater = `Nothing to load: the database holds the 1 snapshot of the archive.
antenna-database-2026-10-21/antenna-database_sunrise_2026-08-01.xlsx: 10 rows, 10 cells, 0 warnings
antenna-database-2026-10-21/antenna-database_swisscom_2026-10-15.xlsx: 13 rows, 13 cells, 0 warnings
Loaded 2 workbooks. The database holds 4 workbooks of the antenna database.
`
	if stdout != wantLater || stderr != "" || status != 0 {
		t.Errorf("after a delivery: got status %d, stderr %q and output:\n%s\nwant:\n%s",
			status, stderr, stdout, wantLater)
	}
	latest := testdb.Query(t, address, `SELECT name FROM current_cell_file ORDER BY operator`)
	if len(latest) != 2 || latest[0][0] != "antenna-database_sunrise_2026-09-02.xlsx" ||
		latest[1][0] != "antenna-database_swisscom_2026-10-15.xlsx" {
		t.Errorf("got the latest files %q, want Sunrise's of 2 Sep and Swisscom's of 15 Oct", latest)
	}
}

// A workbook refused stops that workbook only: the others load, and the
// import then fails, naming each one refused, on a line of its own.
func TestIngestRefusesAWorkbookAndLoadsTheOthers(t *testing.T) {
	address := migrated(t)
	archive := newArchive(t)
	archive.add(23, sampleWith(t, unchanged))
	archive.addWorkbook("sunrise", "2026-09-02", "2026-10-20", sampleWorkbook(t, "sunrise", nil))
	archive.addWorkbook("swisscom", "2026-10-01", "2026-10-20", sampleWorkbook(t, "swisscom", nil))
	// Salt's file whose cells name Sunrise in column G.
	archive.addWorkbook("salt", "2026-10-01", "2026-10-21", sampleWorkbook(t, "sunrise", rowsUpTo(20)))
	// One file under two states: a conflict, until the index keeps one.
	twice := sampleWorkbook(t, "sunrise", rowsUpTo(15))
	archive.addWorkbook("sunrise", "2026-08-01", "2026-10-21", twice)
	archive.addWorkbook("sunrise", "2026-08-02", "2026-10-21", twice)
	// Less than half the rows of Swisscom's file before.
	dropped := archive.addWorkbook("swisscom", "2026-10-12", "2026-10-21", sampleWorkbook(t, "swisscom", rowsUpTo(6)))
	// A file that is not the one listed.
	archive.addWorkbook("swisscom", "2026-10-14", "2026-10-21", sampleWorkbook(t, "swisscom", rowsUpTo(20)))
	archive.files["/releases/antenna-database-2026-10-21/antenna-database_swisscom_2026-10-14.xlsx"] =
		sampleWorkbook(t, "swisscom", rowsUpTo(21))
	// A file with other rows than the index says.
	archive.listWorkbook("swisscom", "2026-10-16", "2026-10-21", sampleWorkbook(t, "swisscom", rowsUpTo(23)), 30)

	stdout, stderr, status := callWith(t, address, archive.arguments()...)

	const want = `2026-10-23T22:01:35Z: 9 sites, 9 appeared, 0 disappeared, 0 changed, 0 warnings
Loaded 1 snapshot. The database holds the 1 snapshot of the archive.
antenna-database-2026-10-20/antenna-database_sunrise_2026-09-02.xlsx: 21 rows, 21 cells, 0 warnings
antenna-database-2026-10-20/antenna-database_swisscom_2026-10-01.xlsx: 24 rows, 24 cells, 0 warnings
Loaded 2 workbooks. The database holds 2 workbooks of the antenna database.
`
	if stdout != want || status != 1 {
		t.Errorf("got status %d and output:\n%s\nwant:\n%s", status, stdout, want)
	}
	const day21 = "swisscoverage ingest: antenna-database-2026-10-21/antenna-database_"
	wantErrors := []string{
		day21 + "sunrise_2026-08-01.xlsx and antenna-database-2026-10-21/antenna-database_sunrise_2026-08-02.xlsx " +
			"have the same SHA-256",
		day21 + "salt_2026-10-01.xlsx is salt's file, and 19 of its cells name sunrise in column G",
		day21 + "swisscom_2026-10-12.xlsx has 5 rows, less than half the 24 of " +
			"antenna-database-2026-10-20/antenna-database_swisscom_2026-10-01.xlsx: check the file, " +
			"then run again with -allow-drop " + dropped + " to load it",
		day21 + "swisscom_2026-10-14.xlsx: antenna-database_swisscom_2026-10-14.xlsx has checksum",
		day21 + "swisscom_2026-10-16.xlsx has 22 rows, and the index says 30",
	}
	lines := strings.Split(strings.TrimSuffix(stderr, "\n"), "\n")
	if len(lines) != len(wantErrors) {
		t.Errorf("got %d lines on stderr, want %d:\n%s", len(lines), len(wantErrors), stderr)
	}
	for number, want := range wantErrors {
		if number >= len(lines) || !strings.HasPrefix(lines[number], want) {
			t.Errorf("stderr line %d: want it to start with %q, got:\n%s", number+1, want, stderr)
		}
	}
	if got := cellCounts(t, address); got != "2 45" {
		t.Errorf("got %s files and cells, want the 2 files not refused", got)
	}

	// Allowed by its SHA-256, the smaller file loads; the others are still
	// refused. The allowance of a snapshot is given beside it, and allows no
	// workbook.
	stdout, stderr, status = callWith(t, address, append(archive.arguments(),
		"-allow-drop", "2026-10-23T22:01:35.611529Z", "-allow-drop", dropped)...)
	const wantAllowed = `Nothing to load: the database holds the 1 snapshot of the archive.
antenna-database-2026-10-21/antenna-database_swisscom_2026-10-12.xlsx: 5 rows, 5 cells, 0 warnings
Loaded 1 workbook. The database holds 3 workbooks of the antenna database.
`
	if stdout != wantAllowed || status != 1 || strings.Count(stderr, "\n") != 4 ||
		strings.Contains(stderr, "-allow-drop "+dropped) {
		t.Errorf("allowed: got status %d, stderr:\n%s\noutput:\n%s\nwant:\n%s", status, stderr, stdout, wantAllowed)
	}
	if got := cellCounts(t, address); got != "3 50" {
		t.Errorf("got %s files and cells, want the allowed file loaded", got)
	}
}

// A workbook the parser refuses, here for a code over the bound of a text
// value, stops that workbook only: the file after it still loads. The
// refusal names the row, the column and the length, never the value.
func TestIngestRefusesAWorkbookTheParserRefuses(t *testing.T) {
	address := migrated(t)
	archive := newArchive(t)
	archive.add(23, sampleWith(t, unchanged))
	// Row 3's code, made of 1,001 escaped backslashes. Sunrise's file loads
	// before Swisscom's.
	long := editWorkbook(t, sampleWorkbook(t, "sunrise", nil), "xl/sharedStrings.xml", func(text string) string {
		return strings.Replace(text, "<t>AG002-2 AZ1</t>", "<t>"+strings.Repeat("_x005C_", 1001)+"</t>", 1)
	})
	archive.listWorkbook("sunrise", "2026-09-02", "2026-10-20", long, 21)
	archive.addWorkbook("swisscom", "2026-10-12", "2026-10-20", sampleWorkbook(t, "swisscom", nil))

	stdout, stderr, status := callWith(t, address, archive.arguments()...)

	const want = `2026-10-23T22:01:35Z: 9 sites, 9 appeared, 0 disappeared, 0 changed, 0 warnings
Loaded 1 snapshot. The database holds the 1 snapshot of the archive.
antenna-database-2026-10-20/antenna-database_swisscom_2026-10-12.xlsx: 24 rows, 24 cells, 0 warnings
Loaded 1 workbook. The database holds 1 workbook of the antenna database.
`
	if stdout != want || status != 1 {
		t.Errorf("got status %d and output:\n%s\nwant:\n%s", status, stdout, want)
	}
	const wantError = "swisscoverage ingest: antenna-database-2026-10-20/antenna-database_sunrise_2026-09-02.xlsx: " +
		"row 3, column C: a value of 1001 characters, more than the 1000 a value may have\n"
	if stderr != wantError {
		t.Errorf("got stderr:\n%q\nwant:\n%q", stderr, wantError)
	}
	if got := cellCounts(t, address); got != "1 24" {
		t.Errorf("got %s files and cells, want Swisscom's file only", got)
	}
}

func TestIngestChecksAllowDrop(t *testing.T) {
	archive := newArchive(t)
	for _, value := range []string{
		"yes",
		strings.Repeat("A", 64),
		strings.Repeat("0", 63),
		strings.Repeat("0", 63) + "g",
		"2026-10-24",
	} {
		_, stderr, status := call(t, "", append(archive.arguments(), "-allow-drop", value)...)
		if status != 2 || !strings.Contains(stderr, "-allow-drop takes a publication time such as "+
			"2026-11-24T22:01:55.936174Z, or a workbook's SHA-256 in lowercase hexadecimal, not") {
			t.Errorf("-allow-drop %q: got status %d and stderr %q", value, status, stderr)
		}
	}
	// An empty value allows nothing, as before.
	_, stderr, status := call(t, "", append(archive.arguments(), "-allow-drop", "")...)
	if status != 1 || !strings.Contains(stderr, "DATABASE_URL is not set") {
		t.Errorf("an empty value: got status %d and stderr %q, want it to go on to the database", status, stderr)
	}
	// A value that cannot be printed as it is is written out.
	_, stderr, status = call(t, "", append(archive.arguments(), "-allow-drop", "\x1b[2J")...)
	if status != 2 {
		t.Errorf("a control character: got status %d", status)
	}
	wantNoControl(t, "the error", stderr)
}

// asRole returns address, connecting as another role of the database.
func asRole(t *testing.T, address, role string) string {
	t.Helper()
	parsed, err := url.Parse(address)
	if err != nil {
		t.Fatal(err)
	}
	values := parsed.Query()
	values.Set("options", "-c role="+role)
	// The driver reads %20 as a space, and + as itself.
	parsed.RawQuery = strings.ReplaceAll(values.Encode(), "+", "%20")
	return parsed.String()
}

// Two runs at once: the one that finds a workbook loaded by the other while
// it downloaded says so, and goes on.
func TestIngestWorkbooksBesideAnotherRun(t *testing.T) {
	address := migrated(t)
	archive := newArchive(t)
	archive.add(23, sampleWith(t, unchanged))
	archive.addWorkbook("sunrise", "2026-09-02", "2026-10-20", sampleWorkbook(t, "sunrise", nil))
	archive.addWorkbook("swisscom", "2026-10-12", "2026-10-20", sampleWorkbook(t, "swisscom", nil))

	first := "/releases/antenna-database-2026-10-20/antenna-database_sunrise_2026-09-02.xlsx"
	serve := archive.server.Config.Handler
	var started atomic.Bool
	type result struct {
		stdout, stderr string
		status         int
	}
	others := make(chan result, 1)
	archive.server.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == first && started.CompareAndSwap(false, true) {
			stdout, stderr, status := callWith(t, address, archive.arguments()...)
			others <- result{stdout, stderr, status}
		}
		serve.ServeHTTP(w, r)
	})

	stdout, stderr, status := callWith(t, address, archive.arguments()...)

	var other result
	select {
	case other = <-others:
	default:
		t.Fatalf("the other run never started: got status %d, stderr %q and output %q", status, stderr, stdout)
	}
	if other.status != 0 || other.stderr != "" || !strings.HasSuffix(other.stdout,
		"Loaded 2 workbooks. The database holds 2 workbooks of the antenna database.\n") {
		t.Fatalf("the other run: got status %d, output %q and stderr %q", other.status, other.stdout, other.stderr)
	}
	const want = `2026-10-23T22:01:35Z: 9 sites, 9 appeared, 0 disappeared, 0 changed, 0 warnings
Loaded 1 snapshot. The database holds the 1 snapshot of the archive.
antenna-database-2026-10-20/antenna-database_sunrise_2026-09-02.xlsx: already loaded by another run
antenna-database-2026-10-20/antenna-database_swisscom_2026-10-12.xlsx: already loaded by another run
Loaded 0 workbooks. The database holds 2 workbooks of the antenna database.
`
	if stdout != want || stderr != "" || status != 0 {
		t.Errorf("got status %d, stderr %q and output:\n%s\nwant:\n%s", status, stderr, stdout, want)
	}
	if got := cellCounts(t, address); got != "2 45" {
		t.Errorf("got %s files and cells, want each loaded once", got)
	}
}

// What a workbook holds must not move a terminal's cursor, nor add a line
// that reads like one of the program's own. XML cannot hold most control
// characters, but it holds line breaks, C1 controls and the marks that
// reverse the order of text.
func TestIngestPrintsWorkbookValuesAsText(t *testing.T) {
	address := migrated(t)
	archive := newArchive(t)
	archive.add(23, sampleWith(t, unchanged))
	const hostile = "Balloon&#13;&#10;Loaded 9 workbooks.\u009b31m\u202e"
	workbook := editWorkbook(t, sampleWorkbook(t, "swisscom", nil), "xl/sharedStrings.xml", func(text string) string {
		return strings.Replace(text, "<t>Indoor smaller or equal 6 Werp</t>",
			`<t xml:space="preserve">`+hostile+`</t>`, 1)
	})
	archive.addWorkbook("swisscom", "2026-10-12", "2026-10-20", workbook)

	stdout, stderr, status := callWith(t, address, archive.arguments()...)

	if status != 0 || !strings.Contains(stdout,
		"antenna-database_swisscom_2026-10-12.xlsx: 24 rows, 24 cells, 4 warnings\n") {
		t.Errorf("got status %d and output %q", status, stdout)
	}
	wantNoControl(t, "the warnings", stderr)
	const want = "antenna-database-2026-10-20/antenna-database_swisscom_2026-10-12.xlsx: warning: "
	// The four cells of that kind, each on a line of its own.
	lines := strings.Split(strings.TrimSuffix(stderr, "\n"), "\n")
	if len(lines) != 4 {
		t.Errorf("got stderr:\n%q\nwant four lines", stderr)
	}
	for _, line := range lines {
		if !strings.HasPrefix(line, want) || !strings.HasSuffix(line,
			`: unrecognised type of station "Balloon\r\nLoaded 9 workbooks.\u009b31m\u202e"`) {
			t.Errorf("got the line %q, want it to start with %q and quote the kind written out", line, want)
		}
	}
	kinds := testdb.Query(t, address, `SELECT count(*) FROM cell WHERE kind = 'unknown'`)
	if kinds[0][0] == "0" {
		t.Errorf("got no cell of unknown kind, want the cells of the hostile kind kept as unknown")
	}
}

// Snapshots and workbooks are two series, linked only when read: a snapshot
// that stops the import does not stop the workbooks, and both are named.
func TestIngestLoadsTheWorkbooksWhenASnapshotFails(t *testing.T) {
	address := migrated(t)
	archive := newArchive(t)
	archive.add(23, sampleWith(t, unchanged))
	delete(archive.files, "/releases/raw-2026/mobile-stations_2026-10-23.json.gz")
	archive.addWorkbook("swisscom", "2026-10-12", "2026-10-20", sampleWorkbook(t, "swisscom", nil))

	stdout, stderr, status := callWith(t, address, archive.arguments()...)

	const want = `antenna-database-2026-10-20/antenna-database_swisscom_2026-10-12.xlsx: 24 rows, 24 cells, 0 warnings
Loaded 1 workbook. The database holds 1 workbook of the antenna database.
`
	if stdout != want || status != 1 || strings.Count(stderr, "\n") != 1 ||
		!strings.Contains(stderr, "mobile-stations_2026-10-23.json.gz: ") ||
		!strings.Contains(stderr, "answered 404 Not Found") {
		t.Errorf("got status %d, stderr %q and output:\n%s\nwant:\n%s", status, stderr, stdout, want)
	}
	if got := cellCounts(t, address); got != "1 24" {
		t.Errorf("got %s files and cells, want the workbook loaded", got)
	}
}
