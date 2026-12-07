package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
	"unicode"

	"github.com/mathieumaf/swisscoverage/backend/internal/ofcom"
)

const (
	samplePath = "../../internal/ofcom/testdata/mobile-stations.sample.json"
	goldenPath = "../../internal/ofcom/testdata/mobile-stations.golden.json"
)

// noEnvironment stands for an environment where nothing is set.
func noEnvironment(string) string { return "" }

// call runs the program with args and returns what it printed and its exit
// status.
func call(t *testing.T, stdin string, args ...string) (stdout, stderr string, status int) {
	t.Helper()
	var out, errs bytes.Buffer
	status = run(context.Background(), args, strings.NewReader(stdin), &out, &errs, noEnvironment)
	return out.String(), errs.String(), status
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestParseSummary(t *testing.T) {
	stdout, stderr, status := call(t, "", "parse", samplePath)

	const want = `9 stations, 0 warnings

Per operator
  swisscom  4
  sunrise   1
  salt      2
  sbb       1
  other     1

Per kind
  outdoor            3
  outdoor_low_power  1
  indoor             1
  tunnel             1
  temporary          1
  unknown            2

Per technology (a station counts once for each one it carries)
  2G  2
  3G  2
  4G  7
  5G  5
`
	if stdout != want {
		t.Errorf("got:\n%s\nwant:\n%s", stdout, want)
	}
	if stderr != "" || status != 0 {
		t.Errorf("got status %d and stderr %q, want 0 and nothing", status, stderr)
	}
}

func TestParseListsWarningsAndStillSucceeds(t *testing.T) {
	changed := strings.Replace(readFile(t, samplePath),
		`"techno_en": "Technology 4G,5G"`, `"techno_en": "Technology 4G,6G"`, 1)

	stdout, stderr, status := call(t, changed, "parse", "-")

	if !strings.HasPrefix(stdout, "9 stations, 1 warnings\n") {
		t.Errorf("got:\n%s\nwant it to start with the number of warnings", stdout)
	}
	const want = "\nWarnings\n  Swisscom BIFO: unrecognised technology \"Technology 4G,6G\"\n"
	if !strings.HasSuffix(stdout, want) {
		t.Errorf("got:\n%s\nwant it to end with:%s", stdout, want)
	}
	if stderr != "" || status != 0 {
		t.Errorf("got status %d and stderr %q, want 0 and nothing", status, stderr)
	}
}

// A label that holds what drives a terminal: a sequence that clears the
// screen and sets the window's title, and a line break followed by a line
// that reads like one of the program's own.
const hostileLabel = "Swisscom \x1b[2J\x1b]0;owned\x07BIFO\r\n0 stations, 0 warnings\u009b31m\u202e"

// The same label as the commands must print it: on one line, every control
// character written out.
const hostileLabelPrinted = `Swisscom \x1b[2J\x1b]0;owned\aBIFO\r\n0 stations, 0 warnings\u009b31m\u202e`

// hostileSample returns the sample with the hostile label on its first
// station, and that station's technology changed to one that warns.
func hostileSample(t *testing.T) string {
	t.Helper()
	label, err := json.Marshal(hostileLabel)
	if err != nil {
		t.Fatal(err)
	}
	changed := strings.Replace(readFile(t, samplePath), `"station": "Swisscom BIFO"`, `"station": `+string(label), 1)
	changed = strings.Replace(changed, `"techno_en": "Technology 4G,5G"`, `"techno_en": "Technology 4G,\u001b[31m6G"`, 1)
	if !strings.Contains(changed, "owned") || !strings.Contains(changed, "6G") {
		t.Fatal("the sample no longer has the station this test changes")
	}
	return changed
}

// wantNoControl fails when text holds a control character other than the
// line breaks that end the program's own lines.
func wantNoControl(t *testing.T, what, text string) {
	t.Helper()
	for _, char := range text {
		if char != '\n' && (unicode.IsControl(char) || unicode.In(char, unicode.Zl, unicode.Zp, unicode.Bidi_Control)) {
			t.Errorf("%s holds the control character %U:\n%q", what, char, text)
			return
		}
	}
}

// What a file says reaches the terminal of whoever runs the command, and the
// log of the job that imports it: it is printed as text, never as the
// control sequences it may hold.
func TestParsePrintsLabelsAsText(t *testing.T) {
	stdout, stderr, status := call(t, hostileSample(t), "parse", "-")

	wantNoControl(t, "the output", stdout)
	const want = "\nWarnings\n  " + hostileLabelPrinted + `: unrecognised technology "Technology 4G,\x1b[31m6G"` + "\n"
	if !strings.HasSuffix(stdout, want) {
		t.Errorf("got:\n%q\nwant it to end with:\n%q", stdout, want)
	}
	// The line the label tried to add is not one: only the program's own
	// counts the stations.
	counting := 0
	for _, line := range strings.Split(stdout, "\n") {
		if strings.HasSuffix(line, " warnings") && !strings.HasPrefix(line, " ") {
			counting++
		}
	}
	if counting != 1 || !strings.HasPrefix(stdout, "9 stations, 1 warnings\n") {
		t.Errorf("got %d lines that count the stations, want the program's own only:\n%q", counting, stdout)
	}
	if stderr != "" || status != 0 {
		t.Errorf("got status %d and stderr %q, want 0 and nothing", status, stderr)
	}

	// An error names the station it stopped at.
	broken := strings.Replace(hostileSample(t), `"type": "Point"`, `"type": "Polygon"`, 1)
	stdout, stderr, status = call(t, broken, "parse", "-")
	wantNoControl(t, "the error", stderr)
	wantError := "swisscoverage parse: feature 0 (" + hostileLabelPrinted + ") has no point geometry\n"
	if stdout != "" || stderr != wantError || status != 1 {
		t.Errorf("got status %d, output %q and stderr:\n%q\nwant:\n%q", status, stdout, stderr, wantError)
	}
}

func TestParseJSON(t *testing.T) {
	want := readFile(t, goldenPath)

	fromFile, _, status := call(t, "", "parse", "-json", samplePath)
	if fromFile != want || status != 0 {
		t.Errorf("from a file: got status %d and output that differs from %s:\n%s",
			status, goldenPath, fromFile)
	}

	fromStdin, _, status := call(t, readFile(t, samplePath), "parse", "-json", "-")
	if fromStdin != want || status != 0 {
		t.Errorf("from standard input: got status %d and output that differs from %s:\n%s",
			status, goldenPath, fromStdin)
	}
}

func TestParseFailures(t *testing.T) {
	tests := []struct {
		name       string
		stdin      string
		args       []string
		wantStatus int
		wantStderr string
	}{
		{
			name:       "a file that does not exist",
			args:       []string{"parse", "testdata/missing.json"},
			wantStatus: 1,
			wantStderr: "swisscoverage parse: open testdata/missing.json",
		},
		{
			name:       "a file that is not the dataset",
			stdin:      `{"type": "Feature"}`,
			args:       []string{"parse", "-"},
			wantStatus: 1,
			wantStderr: "swisscoverage parse: expected a GeoJSON FeatureCollection\n",
		},
		{
			name:       "no file",
			args:       []string{"parse"},
			wantStatus: 2,
			wantStderr: "Usage: swisscoverage parse",
		},
		{
			name:       "two files",
			args:       []string{"parse", samplePath, samplePath},
			wantStatus: 2,
			wantStderr: "Usage: swisscoverage parse",
		},
		{
			name:       "an unknown flag",
			args:       []string{"parse", "-yaml", samplePath},
			wantStatus: 2,
			wantStderr: "flag provided but not defined: -yaml",
		},
		{
			name:       "no command",
			wantStatus: 2,
			wantStderr: "Usage: swisscoverage <command>",
		},
		{
			name:       "an unknown command",
			args:       []string{"tiles"},
			wantStatus: 2,
			wantStderr: `swisscoverage: unknown command "tiles"`,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			stdout, stderr, status := call(t, test.stdin, test.args...)

			if status != test.wantStatus {
				t.Errorf("got status %d, want %d", status, test.wantStatus)
			}
			if !strings.Contains(stderr, test.wantStderr) {
				t.Errorf("got stderr %q, want it to contain %q", stderr, test.wantStderr)
			}
			if stdout != "" {
				t.Errorf("got output %q, want none", stdout)
			}
		})
	}
}

func TestHelp(t *testing.T) {
	stdout, stderr, status := call(t, "", "help")
	if !strings.Contains(stdout, "Usage: swisscoverage <command>") || stderr != "" || status != 0 {
		t.Errorf("help: got status %d, output %q and stderr %q", status, stdout, stderr)
	}

	stdout, stderr, status = call(t, "", "parse", "-h")
	if !strings.Contains(stderr, "Usage: swisscoverage parse") || stdout != "" || status != 0 {
		t.Errorf("parse -h: got status %d, output %q and stderr %q", status, stdout, stderr)
	}
}

// failingWriter refuses every write, like a closed pipe.
type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) { return 0, errors.New("the pipe is closed") }

func TestParseReportsAFailedWrite(t *testing.T) {
	for _, args := range [][]string{{"parse", samplePath}, {"parse", "-json", samplePath}} {
		var stderr bytes.Buffer
		status := run(context.Background(), args, strings.NewReader(""), failingWriter{}, &stderr, noEnvironment)

		if status != 1 || !strings.Contains(stderr.String(), "the pipe is closed") {
			t.Errorf("%v: got status %d and stderr %q, want 1 and the write error",
				args, status, stderr.String())
		}
	}
}

func TestPrintable(t *testing.T) {
	for text, want := range map[string]string{
		"":                            "",
		"Sunrise ZH601-1":             "Sunrise ZH601-1",
		"Genève, Zürich \u2264 6 W ✓": "Genève, Zürich \u2264 6 W ✓",
		`a "quoted" \ label`:          `a "quoted" \ label`,
		"\x1b[31m":                    `\x1b[31m`,
		"one\ntwo\r\tthree":           `one\ntwo\r\tthree`,
		"\x00\x7f":                    `\x00\x7f`,
		"\u0085\u009b":                `\u0085\u009b`,
		"\u2028\u2029":                `\u2028\u2029`,
		"\u202eevil\u2066":            `\u202eevil\u2066`,
		"not \xff UTF-8":              `not \xff UTF-8`,
	} {
		if got := printable(text); got != want {
			t.Errorf("printable(%q): got %q, want %q", text, got, want)
		}
	}
}

// A file full of surprises does not flood the output: the first 20 warnings
// are printed, then how many more there are.
func TestPrintWarningsStopsAtTheLimit(t *testing.T) {
	var warnings []string
	for number := range 23 {
		warnings = append(warnings, fmt.Sprintf("warning %d", number+1))
	}
	var stderr bytes.Buffer
	printWarnings(&stderr, "2026-10-23T22:01:35Z", warnings, []string{"Salt TI_3787A at 2705499, 1132611"}, 0)

	lines := strings.Split(strings.TrimSuffix(stderr.String(), "\n"), "\n")
	if len(lines) != 21 {
		t.Fatalf("got %d lines, want 20 warnings and a last line:\n%s", len(lines), stderr.String())
	}
	for index, want := range map[int]string{
		0:  "2026-10-23T22:01:35Z: warning: warning 1",
		19: "2026-10-23T22:01:35Z: warning: warning 20",
		20: "2026-10-23T22:01:35Z: and 4 more warnings",
	} {
		if lines[index] != want {
			t.Errorf("line %d: got %q, want %q", index+1, lines[index], want)
		}
	}

	// Past its own limit, the antenna parser counts what it leaves out in a
	// last warning: the count is of warnings, not of that line.
	parsed := ofcom.AntennaDatabase{Warnings: append(warnings, "and 500 more warnings, not listed")}
	listed, unlisted := antennaWarnings(parsed)
	if len(listed) != 23 || unlisted != 500 {
		t.Errorf("got %d warnings listed and %d not, want 23 and 500", len(listed), unlisted)
	}
	stderr.Reset()
	printWarnings(&stderr, "file.xlsx", listed, nil, unlisted)
	if !strings.HasSuffix(stderr.String(), "\nfile.xlsx: and 503 more warnings\n") {
		t.Errorf("got:\n%s\nwant the 3 listed and the 500 not counted in the last line", stderr.String())
	}
}

const (
	antennaSamplePath = "../../internal/ofcom/testdata/antenna-database-sunrise.sample.xlsx"
	antennaGoldenPath = "../../internal/ofcom/testdata/antenna-database-sunrise.golden.json"
)

func TestParseAntennaDatabaseSummary(t *testing.T) {
	stdout, stderr, status := call(t, "", "parse", antennaSamplePath)

	const want = `21 cells, 0 warnings

Per operator
  swisscom   0
  sunrise   21
  salt       0
  sbb        0
  other      0

Per technology
  2G   0
  3G   1
  4G   6
  5G  14

Per band, in MHz (none: a frequency outside the bands, or no frequency)
  700    0
  800    4
  900    2
  1400   1
  1800   0
  2100   0
  2600   1
  3600  12
  none   1

Per kind
  outdoor            14
  outdoor_low_power   1
  indoor              1
  tunnel              1
  temporary           0
  femtocell           2
  unknown             2

Repeated cells (a cell is its code and its frequency)
  rows that read the same as an earlier one  3
  cells in rows that read differently        1
`
	if stdout != want {
		t.Errorf("got:\n%s\nwant:\n%s", stdout, want)
	}
	if stderr != "" || status != 0 {
		t.Errorf("got status %d and stderr %q, want 0 and nothing", status, stderr)
	}
}

// A workbook is told from the public file by its first bytes, on standard
// input too, and -json prints what the parser returns.
func TestParseAntennaDatabaseJSON(t *testing.T) {
	want := readFile(t, antennaGoldenPath)
	fromFile, _, status := call(t, "", "parse", "-json", antennaSamplePath)
	if fromFile != want || status != 0 {
		t.Errorf("parse -json <file>: got status %d and output that differs from %s", status, antennaGoldenPath)
	}
	fromStdin, _, status := call(t, readFile(t, antennaSamplePath), "parse", "-json", "-")
	if fromStdin != want || status != 0 {
		t.Errorf("parse -json -: got status %d and output that differs from %s", status, antennaGoldenPath)
	}
}

func TestParseAntennaDatabaseFailure(t *testing.T) {
	// The first bytes of a zip archive, and nothing after them.
	stdout, stderr, status := call(t, "PK\x03\x04", "parse", "-")
	if stdout != "" || status != 1 || !strings.HasPrefix(stderr, "swisscoverage parse: the file is not an Excel workbook") {
		t.Errorf("got status %d, output %q and stderr %q", status, stdout, stderr)
	}
}

func TestAntennaSummaryRepeats(t *testing.T) {
	frequency := int64(806000)
	other := int64(1829500)
	cell := func(code string, frequency *int64, canton string) ofcom.Cell {
		return ofcom.Cell{Code: code, FrequencyKHz: frequency, Canton: canton, Kind: ofcom.CellUnknown}
	}
	var output bytes.Buffer
	writeAntennaSummary(&output, ofcom.AntennaDatabase{Cells: []ofcom.Cell{
		cell("A 1", &frequency, "VD"),
		cell("A 1", &frequency, "VD"), // the same as the first
		cell("A 1", &frequency, "GE"), // the same cell, read differently
		cell("A 1", &other, "VD"),     // another cell
		cell("B 1", nil, "VD"),        // no frequency: no cell,
		cell("B 1", nil, "VD"),        // so not a repeat either
		cell("", &frequency, "VD"),    // no code
		cell("", &frequency, "VD"),
	}})
	want := "  rows that read the same as an earlier one  1\n" +
		"  cells in rows that read differently        1\n"
	if !strings.Contains(output.String(), want) {
		t.Errorf("got\n%s\nwant it to contain\n%s", output.String(), want)
	}
}

func TestAntennaSummaryCountsWarningsLeftOut(t *testing.T) {
	var output bytes.Buffer
	writeAntennaSummary(&output, ofcom.AntennaDatabase{
		Warnings: []string{"row 2: one", "and 5 more warnings, not listed"},
	})
	if !strings.HasPrefix(output.String(), "0 cells, 6 warnings\n") {
		t.Errorf("got %q", output.String())
	}
}
