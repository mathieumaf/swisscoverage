package main

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"strconv"

	"github.com/mathieumaf/swisscoverage/backend/internal/ofcom"
)

const parseUsage = `Usage: swisscoverage parse [-json] <file>

Reads a file of OFCOM's mobile stations and prints the number of stations,
the counts per operator, kind and technology, and every warning: a value the
parser did not recognise, or a station left out for its position. The file is "-" to read standard input.

A workbook of OFCOM's antenna database, as the project obtains it on request,
is read too: the command prints its number of cells, the counts per operator,
technology, band and kind, the rows that repeat a cell, and every warning.

Warnings do not change the exit status: the file was read.

Arguments:
`

// runParse is the "parse" command. It reads one file and writes nothing but
// its output.
func runParse(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("parse", flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.Usage = func() {
		fmt.Fprint(stderr, parseUsage)
		flags.PrintDefaults()
	}
	asJSON := flags.Bool("json", false, "print every station and every warning as JSON")
	if status, ok := parseArgs(flags, args, 1); !ok {
		return status
	}

	data, err := readSource(flags.Arg(0), stdin)
	if err != nil {
		fmt.Fprintf(stderr, "swisscoverage parse: %s\n", printable(err.Error()))
		return 1
	}
	// The buffered writer keeps the first error of a write and returns it
	// when it is flushed.
	output := bufio.NewWriter(stdout)
	// A workbook is a zip archive, which starts with these four bytes; the
	// public file is JSON.
	if bytes.HasPrefix(data, []byte("PK\x03\x04")) {
		var parsed ofcom.AntennaDatabase
		parsed, err = ofcom.ParseAntennaDatabase(data)
		if err == nil && *asJSON {
			err = writeJSON(output, parsed)
		} else if err == nil {
			writeAntennaSummary(output, parsed)
		}
	} else {
		var parsed ofcom.MobileStations
		parsed, err = ofcom.ParseMobileStations(data)
		if err == nil && *asJSON {
			err = writeJSON(output, parsed)
		} else if err == nil {
			writeSummary(output, parsed)
		}
	}
	if err == nil {
		err = output.Flush()
	}
	if err != nil {
		fmt.Fprintf(stderr, "swisscoverage parse: %s\n", printable(err.Error()))
		return 1
	}
	return 0
}

func readSource(path string, stdin io.Reader) ([]byte, error) {
	if path == "-" {
		return io.ReadAll(stdin)
	}
	return os.ReadFile(path)
}

// writeJSON prints what the parser returns as it is, for comparing two
// versions of the parser on the same file.
func writeJSON(output io.Writer, parsed any) error {
	encoder := json.NewEncoder(output)
	// Labels are printed as published, without turning "<", ">" and "&"
	// into escape sequences.
	encoder.SetEscapeHTML(false)
	encoder.SetIndent("", "  ")
	return encoder.Encode(parsed)
}

// writeSummary prints what a person needs to judge a file at a glance.
func writeSummary(output io.Writer, parsed ofcom.MobileStations) {
	perOperator := map[ofcom.Operator]int{}
	perKind := map[ofcom.StationKind]int{}
	perTechnology := map[ofcom.Technology]int{}
	for _, station := range parsed.Stations {
		perOperator[station.Operator]++
		perKind[station.Kind]++
		for _, technology := range station.Technologies {
			perTechnology[technology]++
		}
	}

	fmt.Fprintf(output, "%d stations, %d warnings\n", len(parsed.Stations), len(parsed.Warnings))

	writeCounts(output, "Per operator", ofcom.Operators(), perOperator)
	writeCounts(output, "Per kind", ofcom.StationKinds(), perKind)
	writeCounts(output, "Per technology (a station counts once for each one it carries)",
		ofcom.Technologies(), perTechnology)

	writeWarnings(output, parsed.Warnings)
}

// writeAntennaSummary prints what a person needs to judge a workbook of the
// antenna database at a glance, and the rows that give a cell more than once:
// a cell is its code and its frequency. Rows are compared on what the parser
// reads of them: two rows that differ only in a column it does not read, which
// a warning names, count as identical.
func writeAntennaSummary(output io.Writer, parsed ofcom.AntennaDatabase) {
	perOperator := map[ofcom.Operator]int{}
	perTechnology := map[ofcom.Technology]int{}
	perBand := map[ofcom.Band]int{}
	perKind := map[ofcom.CellKind]int{}
	identical := 0
	seen := map[[sha256.Size]byte]bool{}
	contents := map[string]map[[sha256.Size]byte]bool{}
	for _, cell := range parsed.Cells {
		if cell.Operator != nil {
			perOperator[*cell.Operator]++
		}
		if cell.Technology != nil {
			perTechnology[*cell.Technology]++
		}
		perBand[cell.Band]++
		perKind[cell.Kind]++

		// A row without its code or its frequency names no cell.
		if cell.Code == "" || cell.FrequencyKHz == nil {
			continue
		}
		// Rows are compared by a digest of what the parser reads, row number
		// aside: a value can be long, and many rows can repeat it.
		cell.Row = 0
		// Marshalling a cell cannot fail: it holds strings, numbers and
		// pointers to them.
		content, _ := json.Marshal(cell)
		digest := sha256.Sum256(content)
		if seen[digest] {
			identical++
		}
		seen[digest] = true
		key := cell.Code + "\x00" + strconv.FormatInt(*cell.FrequencyKHz, 10)
		if contents[key] == nil {
			contents[key] = map[[sha256.Size]byte]bool{}
		}
		contents[key][digest] = true
	}
	differing := 0
	for _, variants := range contents {
		if len(variants) > 1 {
			differing++
		}
	}

	listed, unlisted := antennaWarnings(parsed)
	fmt.Fprintf(output, "%d cells, %d warnings\n", len(parsed.Cells), len(listed)+unlisted)
	writeCounts(output, "Per operator", ofcom.Operators(), perOperator)
	writeCounts(output, "Per technology", ofcom.Technologies(), perTechnology)
	bands := append(ofcom.Bands(), "")
	perBand["none"] = perBand[""]
	bands[len(bands)-1] = "none"
	writeCounts(output, "Per band, in MHz (none: a frequency outside the bands, or no frequency)", bands, perBand)
	writeCounts(output, "Per kind", ofcom.CellKinds(), perKind)
	fmt.Fprintf(output, "\nRepeated cells (a cell is its code and its frequency)\n"+
		"  rows that read the same as an earlier one  %d\n"+
		"  cells in rows that read differently        %d\n", identical, differing)
	writeWarnings(output, parsed.Warnings)
}

// antennaWarnings returns the warnings the parser lists for a workbook, and
// how many it leaves out: past its limit, it counts those in a last one,
// which is not a warning itself.
func antennaWarnings(parsed ofcom.AntennaDatabase) (listed []string, unlisted int) {
	listed = parsed.Warnings
	if n := len(listed); n > 0 {
		var more int
		if _, err := fmt.Sscanf(listed[n-1], "and %d more warnings, not listed", &more); err == nil {
			return listed[:n-1], more
		}
	}
	return listed, 0
}

func writeWarnings(output io.Writer, warnings []string) {
	if len(warnings) > 0 {
		fmt.Fprint(output, "\nWarnings\n")
		for _, warning := range warnings {
			fmt.Fprintf(output, "  %s\n", printable(warning))
		}
	}
}

// writeCounts prints one line per value, in the order given, with the names
// aligned on the left and the counts on the right.
func writeCounts[V ~string](output io.Writer, title string, values []V, counts map[V]int) {
	nameWidth, countWidth := 0, 0
	for _, value := range values {
		nameWidth = max(nameWidth, len(value))
		countWidth = max(countWidth, len(strconv.Itoa(counts[value])))
	}
	fmt.Fprintf(output, "\n%s\n", title)
	for _, value := range values {
		fmt.Fprintf(output, "  %-*s  %*d\n", nameWidth, value, countWidth, counts[value])
	}
}
