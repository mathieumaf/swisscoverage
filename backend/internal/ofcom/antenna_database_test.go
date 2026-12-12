package ofcom

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"os"
	"strings"
	"testing"
	"testing/iotest"
)

// The samples hold real rows taken from the workbooks as the archive keeps
// them, one row or a few per shape the files are known to contain: 24 of
// Swisscom's and 21 of Sunrise's, from the delivery of 4 December 2026, and
// 17 of Salt's, from that of 11 December 2026. Each is the workbook as OFCOM
// wrote it, cut to those rows.
var antennaSamples = []struct {
	path, golden string
	rows         int
}{
	{"testdata/antenna-database-swisscom.sample.xlsx", "testdata/antenna-database-swisscom.golden.json", 24},
	{"testdata/antenna-database-sunrise.sample.xlsx", "testdata/antenna-database-sunrise.golden.json", 21},
	{"testdata/antenna-database-salt.sample.xlsx", "testdata/antenna-database-salt.golden.json", 17},
}

func parseAntennaSample(t *testing.T, path string) AntennaDatabase {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := ParseAntennaDatabase(data)
	if err != nil {
		t.Fatal(err)
	}
	return parsed
}

// cellCoded returns the first cell of a code.
func cellCoded(t *testing.T, parsed AntennaDatabase, code string) Cell {
	t.Helper()
	for _, cell := range parsed.Cells {
		if cell.Code == code {
			return cell
		}
	}
	t.Fatalf("no cell coded %s", code)
	return Cell{}
}

// The golden files record what the parser returns for the samples: a change
// to them shows up in review as a change to the parser's behaviour.
func TestParseAntennaDatabaseGolden(t *testing.T) {
	for _, sample := range antennaSamples {
		t.Run(sample.path, func(t *testing.T) {
			var got bytes.Buffer
			encoder := json.NewEncoder(&got)
			encoder.SetEscapeHTML(false)
			encoder.SetIndent("", "  ")
			if err := encoder.Encode(parseAntennaSample(t, sample.path)); err != nil {
				t.Fatal(err)
			}
			if *update {
				if err := os.WriteFile(sample.golden, got.Bytes(), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			want, err := os.ReadFile(sample.golden)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(got.Bytes(), want) {
				t.Errorf("the parser's output differs from %s.\ngot:\n%s", sample.golden, got.Bytes())
			}
		})
	}
}

func TestParseAntennaDatabaseSamples(t *testing.T) {
	for _, sample := range antennaSamples {
		parsed := parseAntennaSample(t, sample.path)
		wantEqual(t, parsed.Rows, sample.rows)
		wantEqual(t, len(parsed.Cells), sample.rows)
		wantEqual(t, parsed.Warnings, []string{})
	}

	swisscom := parseAntennaSample(t, antennaSamples[0].path)
	t.Run("a cell as Swisscom gives it", func(t *testing.T) {
		cell := cellCoded(t, swisscom, "PRDE 1R")
		wantEqual(t, cell, Cell{
			Row:                    14,
			Address:                "Prangins rte de l'Etraz 26",
			Note:                   "Macrocell",
			Code:                   "PRDE 1R",
			Station:                "PRDE",
			Cell:                   "1R",
			Unit:                   pointer(1),
			Standard:               pointer(6),
			Technology:             pointer(Technology4G),
			Operator:               pointer(OperatorSwisscom),
			FrequencyKHz:           pointer[int64](1_829_500),
			Band:                   "1800",
			LV95:                   LV95{East: 2508420, North: 1139562},
			Azimuth:                pointer(20.0),
			HorizontalDiagram:      "WIEN 033EA03",
			VerticalDiagram:        "WIEN 004EA28",
			Height:                 pointer(11.9),
			Altitude:               pointer(422.2),
			Canton:                 "VD",
			Commissioned:           "2022-01-20",
			Adaptive:               pointer(false),
			PowerLock:              pointer(false),
			PCI:                    pointer(214),
			StartOfOperation:       "2021-06-04",
			InstallationLimitValue: pointer(6.0),
			DataSheetDate:          "2014-03-06",
			Kind:                   CellOutdoor,
		})
	})
	t.Run("dates as text, and the placeholder 1", func(t *testing.T) {
		wantEqual(t, cellCoded(t, swisscom, "XTHG 3C").Commissioned, "2024-10-21")
		wantEqual(t, cellCoded(t, swisscom, "XTHG 3C").StartOfOperation, "2024-10-18")
		wantEqual(t, cellCoded(t, swisscom, "BAHS 3O").StartOfOperation, "")
		wantEqual(t, cellCoded(t, swisscom, "BATH 5M").DataSheetDate, "")
	})
	t.Run("a height below zero, Liechtenstein, and addresses kept as written", func(t *testing.T) {
		wantEqual(t, cellCoded(t, swisscom, "BSBH -P").Height, pointer(-2.0))
		wantEqual(t, cellCoded(t, swisscom, "VZLP -O").Canton, "FL")
		wantEqual(t, cellCoded(t, swisscom, "AVBS 5O").Address, "AmbrÃ¬ 8")
		wantEqual(t, cellCoded(t, swisscom, "LOVT -P").Address, " ch. des R sis 15")
	})

	sunrise := parseAntennaSample(t, antennaSamples[1].path)
	t.Run("Sunrise's empty columns", func(t *testing.T) {
		for _, cell := range sunrise.Cells {
			if cell.Address != "" || cell.Unit != nil || cell.PowerLock != nil ||
				cell.HorizontalDiagram != "" || cell.InstallationLimitValue != nil {
				t.Errorf("row %d: got %+v, want columns A, D, M, N, T and Y empty", cell.Row, cell)
			}
		}
	})
	t.Run("the placeholder 1 as a commissioning date", func(t *testing.T) {
		wantEqual(t, cellCoded(t, sunrise, "AG163-1 AZ1").Commissioned, "")
	})
	t.Run("a frequency in kHz, outside the bands", func(t *testing.T) {
		cell := cellCoded(t, sunrise, "100012931Z 293")
		wantEqual(t, cell.FrequencyKHz, pointer[int64](18_750))
		wantEqual(t, cell.Band, "")
	})
	t.Run("no data sheet required", func(t *testing.T) {
		exemptions := map[DataSheetExemption]int{}
		for _, cell := range sunrise.Cells {
			if cell.DataSheetExemption != nil {
				exemptions[*cell.DataSheetExemption]++
				wantEqual(t, cell.DataSheetDate, "")
			}
		}
		if exemptions[ExemptLowPower] == 0 || exemptions[ExemptTunnel] == 0 {
			t.Errorf("got %v, want both exemptions", exemptions)
		}
	})
	t.Run("a blank type of station", func(t *testing.T) {
		unknown := 0
		for _, cell := range sunrise.Cells {
			if cell.Kind == CellUnknown {
				unknown++
			}
		}
		if unknown == 0 {
			t.Error("got no cell of unknown kind, want the one whose column AA is blank")
		}
	})

	salt := parseAntennaSample(t, antennaSamples[2].path)
	t.Run("a cell in France", func(t *testing.T) {
		cell := cellCoded(t, salt, "GE_1012A U1")
		wantEqual(t, cell.Canton, "F")
		wantEqual(t, cell.Address, "Ferney-Voltaire Ch. Bois Candide")
	})
	t.Run("a temporary station needs no data sheet", func(t *testing.T) {
		cell := cellCoded(t, salt, "CO_5000C L1")
		wantEqual(t, cell.Kind, CellTemporary)
		wantEqual(t, cell.DataSheetExemption, pointer(ExemptTemporary))
		wantEqual(t, cell.DataSheetDate, "")
	})
}

// workbook builds a workbook of one sheet whose rows hold the given values,
// row 1 first, as text cells. A key of extra names a part to add or replace.
func workbook(t *testing.T, rows [][]string, extra map[string]string) []byte {
	t.Helper()
	var sheet strings.Builder
	sheet.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` +
		`<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><sheetData>`)
	for index, row := range rows {
		fmt.Fprintf(&sheet, `<row r="%d">`, index+1)
		for column, value := range row {
			if value == "" {
				continue
			}
			fmt.Fprintf(&sheet, `<c r="%s%d" t="inlineStr"><is><t xml:space="preserve">%s</t></is></c>`,
				columnName(column), index+1, html.EscapeString(value))
		}
		sheet.WriteString(`</row>`)
	}
	sheet.WriteString(`</sheetData></worksheet>`)
	parts := map[string]string{
		"xl/workbook.xml": `<workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" ` +
			`xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships">` +
			`<sheets><sheet name="Tabelle1" sheetId="1" r:id="rId1"/></sheets></workbook>`,
		"xl/_rels/workbook.xml.rels": `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">` +
			`<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet1.xml"/>` +
			`</Relationships>`,
		"xl/worksheets/sheet1.xml": sheet.String(),
	}
	for name, content := range extra {
		parts[name] = content
	}
	var buffer bytes.Buffer
	archive := zip.NewWriter(&buffer)
	for name, content := range parts {
		writer, err := archive.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := writer.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := archive.Close(); err != nil {
		t.Fatal(err)
	}
	return buffer.Bytes()
}

// headers is row 1 of an extract, with the headers the parser checks.
func headers() []string {
	row := make([]string, readColumns)
	row[colCode] = "Stationscode/Zelle"
	row[colTechnology] = "Technology"
	row[colOperator] = "Operator"
	row[colEast] = "X"
	row[colNorth] = "Y"
	return row
}

// cellRow is a row of an extract that the parser reads without a warning,
// after change has edited it.
func cellRow(change func(row []string)) []string {
	row := make([]string, readColumns)
	row[colCode] = "HOSO 8P"
	row[colTechnology] = "4G"
	row[colOperator] = "Swisscom"
	row[colFrequency] = "806 MHz"
	row[colEast] = "2664925"
	row[colNorth] = "1225163"
	if change != nil {
		change(row)
	}
	return row
}

func parseRows(t *testing.T, rows ...[]string) AntennaDatabase {
	t.Helper()
	parsed, err := ParseAntennaDatabase(workbook(t, append([][]string{headers()}, rows...), nil))
	if err != nil {
		t.Fatal(err)
	}
	return parsed
}

func wantAntennaFormatError(t *testing.T, data []byte, want string) {
	t.Helper()
	parsed, err := ParseAntennaDatabase(data)
	var formatError *FormatError
	if !errors.As(err, &formatError) {
		t.Fatalf("got error %v, want a FormatError", err)
	}
	if !strings.Contains(err.Error(), want) {
		t.Errorf("got error %q, want it to contain %q", err, want)
	}
	if parsed.Cells != nil || parsed.Warnings != nil {
		t.Errorf("got %+v beside the error, want nothing", parsed)
	}
}

func TestParseAntennaDatabaseValues(t *testing.T) {
	t.Run("a value it does not recognise keeps the cell, with a warning", func(t *testing.T) {
		parsed := parseRows(t, cellRow(func(row []string) {
			row[colTechnology] = "6G"
			row[colOperator] = "Other"
			row[colFrequency] = "806.0001 MHz"
			row[colAzimuth] = "400°"
			row[colHeight] = "22 ft"
			row[colCanton] = "XX"
			row[colCommissioned] = "2021-12-01"
			row[colAdaptive] = "yes"
			row[colKind] = "Satellite"
			row[colPCI] = "1.5"
			row[colLimitValue] = "-5"
		}))
		wantEqual(t, len(parsed.Cells), 1)
		cell := parsed.Cells[0]
		if cell.Technology != nil || cell.Operator != nil || cell.FrequencyKHz != nil || cell.Azimuth != nil ||
			cell.Height != nil || cell.Commissioned != "" || cell.Adaptive != nil || cell.PCI != nil ||
			cell.InstallationLimitValue != nil {
			t.Errorf("got %+v, want each unrecognised value nil or empty", cell)
		}
		wantEqual(t, cell.Kind, CellUnknown)
		wantEqual(t, cell.Canton, "")
		wantEqual(t, parsed.Warnings, []string{
			`row 2 (HOSO 8P): unrecognised PCI "1.5"`,
			`row 2 (HOSO 8P): unrecognised technology "6G"`,
			`row 2 (HOSO 8P): unrecognised operator "Other"`,
			`row 2 (HOSO 8P): unrecognised frequency "806.0001 MHz"`,
			`row 2 (HOSO 8P): unrecognised azimuth "400°"`,
			`row 2 (HOSO 8P): unrecognised height "22 ft"`,
			`row 2 (HOSO 8P): unrecognised canton "XX"`,
			`row 2 (HOSO 8P): unrecognised commissioning date "2021-12-01"`,
			`row 2 (HOSO 8P): unrecognised adaptive mode "yes"`,
			`row 2 (HOSO 8P): unrecognised installation limit value "-5"`,
			`row 2 (HOSO 8P): unrecognised type of station "Satellite"`,
		})
	})
	t.Run("frequencies, exactly, in kHz", func(t *testing.T) {
		for text, want := range map[string]int64{
			"806 MHz":     806_000,
			"3649.98 MHz": 3_649_980,
			"2130.2 MHz":  2_130_200,
			"1.500 MHz":   1_500,
			"18750 kHz":   18_750,
		} {
			got, ok := parseFrequency(text)
			if !ok || got != want {
				t.Errorf("parseFrequency(%q) = %d, %v, want %d", text, got, ok, want)
			}
		}
		for _, text := range []string{"806", "806 Mhz", "806.0001 MHz", "18750.5 kHz", "-806 MHz", " 806 MHz", "1e3 MHz"} {
			if got, ok := parseFrequency(text); ok {
				t.Errorf("parseFrequency(%q) = %d, want it unrecognised", text, got)
			}
		}
	})
	t.Run("bands", func(t *testing.T) {
		for frequency, want := range map[int64]Band{
			780_500: "700", 806_000: "800", 955_000: "900", 1_477_000: "1400", 1_815_100: "1800",
			2_135_000: "2100", 2_585_000: "2600", 3_649_980: "3600", 18_750: "", 1_000_000: "",
		} {
			wantEqual(t, BandOf(frequency), want)
		}
	})
	t.Run("dates", func(t *testing.T) {
		for text, want := range map[string]string{
			"44672":       "2022-04-21",
			"61":          "1900-03-01",
			"2958465":     "9999-12-31",
			"01 Dec 2021": "2021-12-01",
			"1":           "",
		} {
			got, ok := parseDate(text)
			if !ok || got != want {
				t.Errorf("parseDate(%q) = %q, %v, want %q", text, got, ok, want)
			}
		}
		for _, text := range []string{"0", "60", "2958466", "44672.5", "1 Dec 2021", "2021-12-01", "31 Feb 2021"} {
			if got, ok := parseDate(text); ok {
				t.Errorf("parseDate(%q) = %q, want it unrecognised", text, got)
			}
		}
	})
	t.Run("what column Z says instead of a date", func(t *testing.T) {
		parsed := parseRows(t,
			cellRow(func(row []string) { row[colDataSheet] = "Not required for tunnel" }),
			cellRow(func(row []string) { row[colDataSheet] = "Not required for smaller or equal 6 Werp" }),
			cellRow(func(row []string) { row[colDataSheet] = "Not required for temporary" }),
			cellRow(func(row []string) { row[colDataSheet] = "45555" }),
		)
		wantEqual(t, parsed.Cells[0].DataSheetExemption, pointer(ExemptTunnel))
		wantEqual(t, parsed.Cells[1].DataSheetExemption, pointer(ExemptLowPower))
		wantEqual(t, parsed.Cells[2].DataSheetExemption, pointer(ExemptTemporary))
		wantEqual(t, parsed.Cells[3].DataSheetDate, "2024-09-20")
		wantEqual(t, parsed.Warnings, []string{})
	})
	t.Run("a code without a space is all station", func(t *testing.T) {
		cell := parseRows(t, cellRow(func(row []string) { row[colCode] = "AG001" })).Cells[0]
		wantEqual(t, cell.Station, "AG001")
		wantEqual(t, cell.Cell, "")
	})
	t.Run("a row without a code keeps the cell, with a warning", func(t *testing.T) {
		parsed := parseRows(t, cellRow(func(row []string) { row[colCode] = "" }))
		wantEqual(t, len(parsed.Cells), 1)
		wantEqual(t, parsed.Warnings, []string{"row 2: no station code"})
	})
	t.Run("a column it does not read is reported once", func(t *testing.T) {
		withValues := func(row []string) []string {
			row[colPower] = "100"
			row[colCorrection] = "-3"
			return append(row, "1", "", "", "", "", "", "7")
		}
		parsed := parseRows(t, withValues(cellRow(nil)), withValues(cellRow(nil)))
		wantEqual(t, len(parsed.Cells), 2)
		wantEqual(t, parsed.Warnings, []string{
			"column K holds values in 2 rows, which this parser does not read",
			"column W holds values in 2 rows, which this parser does not read",
			"column AB holds values in 2 rows, which this parser does not read",
			"column AH holds values in 2 rows, which this parser does not read",
		})
	})
	t.Run("blank rows are skipped", func(t *testing.T) {
		parsed := parseRows(t, make([]string, readColumns), cellRow(nil))
		wantEqual(t, parsed.Rows, 1)
		wantEqual(t, parsed.Cells[0].Row, 3)
	})
}

func TestParseAntennaDatabasePositions(t *testing.T) {
	t.Run("a row without a position is left out, with a warning", func(t *testing.T) {
		parsed := parseRows(t, cellRow(func(row []string) { row[colNorth] = "" }), cellRow(nil))
		wantEqual(t, parsed.Rows, 2)
		wantEqual(t, len(parsed.Cells), 1)
		wantEqual(t, parsed.Warnings, []string{`row 2 (HOSO 8P): no position ("2664925", ""), the cell is left out`})
	})
	t.Run("a position far from Switzerland is left out, with a warning", func(t *testing.T) {
		parsed := parseRows(t, cellRow(func(row []string) { row[colEast] = "1225163"; row[colNorth] = "2664925" }))
		wantEqual(t, len(parsed.Cells), 0)
		wantEqual(t, parsed.Warnings, []string{
			"row 2 (HOSO 8P): the position 1225163, 2664925 is far from Switzerland, the cell is left out",
		})
	})
	t.Run("many positions far from Switzerland refuse the file", func(t *testing.T) {
		rows := [][]string{headers()}
		for range maxFarStations + 1 {
			rows = append(rows, cellRow(func(row []string) { row[colEast] = "1225163"; row[colNorth] = "2664925" }))
		}
		wantAntennaFormatError(t, workbook(t, rows, nil), "more than 10 positions are far from Switzerland")
	})
}

func TestParseAntennaDatabaseWorkbook(t *testing.T) {
	t.Run("not a workbook", func(t *testing.T) {
		wantAntennaFormatError(t, []byte(`{"type":"FeatureCollection"}`), "the file is not an Excel workbook")
	})
	t.Run("a zip archive without a workbook", func(t *testing.T) {
		var buffer bytes.Buffer
		archive := zip.NewWriter(&buffer)
		if _, err := archive.Create("readme.txt"); err != nil {
			t.Fatal(err)
		}
		if err := archive.Close(); err != nil {
			t.Fatal(err)
		}
		wantAntennaFormatError(t, buffer.Bytes(), "it has no xl/workbook.xml")
	})
	t.Run("headers of another table", func(t *testing.T) {
		row := headers()
		row[colEast] = "East"
		wantAntennaFormatError(t, workbook(t, [][]string{row, cellRow(nil)}, nil),
			`expected "X" in column I, found "East"`)
	})
	t.Run("an empty sheet", func(t *testing.T) {
		wantAntennaFormatError(t, workbook(t, nil, nil), "the sheet is empty")
	})
	t.Run("several sheets", func(t *testing.T) {
		wantAntennaFormatError(t, workbook(t, [][]string{headers()}, map[string]string{
			"xl/workbook.xml": `<workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><sheets>` +
				`<sheet name="A" sheetId="1"/><sheet name="B" sheetId="2"/></sheets></workbook>`,
		}), "expected a workbook of one sheet, found 2")
	})
	t.Run("dates counted from 1904", func(t *testing.T) {
		wantAntennaFormatError(t, workbook(t, [][]string{headers()}, map[string]string{
			"xl/workbook.xml": `<workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" ` +
				`xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><workbookPr date1904="1"/>` +
				`<sheets><sheet name="Tabelle1" sheetId="1" r:id="rId1"/></sheets></workbook>`,
		}), "counts its dates from 1904")
	})
	t.Run("a sheet the workbook names but does not hold", func(t *testing.T) {
		wantAntennaFormatError(t, workbook(t, [][]string{headers()}, map[string]string{
			"xl/_rels/workbook.xml.rels": `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">` +
				`<Relationship Id="rId1" Target="/xl/worksheets/sheet9.xml"/></Relationships>`,
		}), "has no part xl/worksheets/sheet9.xml")
	})
	t.Run("shared strings, rich text and phonetic guides", func(t *testing.T) {
		sheet := `<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><sheetData>` +
			`<row r="1"><c r="C1" t="s"><v>0</v></c><c r="F1" t="s"><v>1</v></c><c r="G1" t="s"><v>2</v></c>` +
			`<c r="I1" t="s"><v>3</v></c><c r="J1" t="s"><v>4</v></c></row>` +
			// A row and cells without their reference, which Excel may leave out.
			`<row><c t="s"><v>5</v></c><c/><c t="s"><v>6</v></c></row>` +
			`<row r="3"><c r="B3" t="str"><f>"a"</f><v>a_x000D_b</v></c><c r="C3" t="s"><v>6</v></c><c r="F3" t="s"><v>7</v></c><c r="I3"><v>2664925</v></c>` +
			`<c r="J3"><f>1225000+163</f><v>1225163</v></c></row>` +
			`</sheetData></worksheet>`
		table := `<sst xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">` +
			`<si><t>Stationscode/Zelle</t></si><si><t>Technology</t></si><si><t>Operator</t></si>` +
			`<si><t>X</t></si><si><t>Y</t></si>` +
			`<si><r><t>Zü</t></r><r><t xml:space="preserve">rich </t></r><rPh sb="0" eb="1"><t>ignored</t></rPh></si>` +
			`<si><t>HOSO 8P</t></si><si><t>4G</t></si></sst>`
		data := workbook(t, nil, map[string]string{
			"xl/worksheets/sheet1.xml": sheet,
			"xl/sharedStrings.xml":     table,
		})
		parsed, err := ParseAntennaDatabase(data)
		if err != nil {
			t.Fatal(err)
		}
		// Row 2 has an address and a code, but no position.
		wantEqual(t, parsed.Rows, 2)
		wantEqual(t, parsed.Warnings, []string{`row 2 (HOSO 8P): no position ("", ""), the cell is left out`})
		wantEqual(t, len(parsed.Cells), 1)
		wantEqual(t, parsed.Cells[0].Row, 3)
		wantEqual(t, parsed.Cells[0].LV95, LV95{East: 2664925, North: 1225163})
		wantEqual(t, parsed.Cells[0].Technology, pointer(Technology4G))
		// The text of a formula, with Excel's escape of a carriage return.
		wantEqual(t, parsed.Cells[0].Note, "a\rb")
	})
	t.Run("a shared string that does not exist", func(t *testing.T) {
		wantAntennaFormatError(t, workbook(t, nil, map[string]string{
			"xl/worksheets/sheet1.xml": `<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">` +
				`<sheetData><row r="1"><c r="A1" t="s"><v>3</v></c></row></sheetData></worksheet>`,
		}), `row 1, column A: no shared string "3"`)
	})
	t.Run("rows out of order", func(t *testing.T) {
		wantAntennaFormatError(t, workbook(t, nil, map[string]string{
			"xl/worksheets/sheet1.xml": `<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">` +
				`<sheetData><row r="2"/><row r="1"/></sheetData></worksheet>`,
		}), `row "1" comes after row 2`)
	})
	t.Run("a row past Excel's last", func(t *testing.T) {
		wantAntennaFormatError(t, workbook(t, nil, map[string]string{
			"xl/worksheets/sheet1.xml": `<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">` +
				`<sheetData><row r="9223372036854775807"/><row/><row/></sheetData></worksheet>`,
		}), "has more than 524288 rows")
	})
	t.Run("more shared strings than any extract", func(t *testing.T) {
		wantAntennaFormatError(t, workbook(t, [][]string{headers()}, map[string]string{
			"xl/sharedStrings.xml": "<sst>" + strings.Repeat("<si/>", maxSharedStrings+1) + "</sst>",
		}), "holds more than 4194304 strings")
	})
	t.Run("more text than any extract", func(t *testing.T) {
		// One string of 32,767 bytes, the most a cell holds, in 8,193 rows,
		// in column K: a column the parser does not keep has no bound of its
		// own per value.
		var rows strings.Builder
		for row := 2; row <= maxText/32767+2; row++ {
			fmt.Fprintf(&rows, `<row r="%d"><c r="K%d" t="s"><v>5</v></c></row>`, row, row)
		}
		wantAntennaFormatError(t, workbook(t, nil, map[string]string{
			"xl/sharedStrings.xml": `<sst><si><t>Stationscode/Zelle</t></si><si><t>Technology</t></si>` +
				`<si><t>Operator</t></si><si><t>X</t></si><si><t>Y</t></si><si><t>` +
				strings.Repeat("a", 32767) + `</t></si></sst>`,
			"xl/worksheets/sheet1.xml": `<worksheet><sheetData><row r="1"><c r="C1" t="s"><v>0</v></c>` +
				`<c r="F1" t="s"><v>1</v></c><c r="G1" t="s"><v>2</v></c><c r="I1" t="s"><v>3</v></c>` +
				`<c r="J1" t="s"><v>4</v></c></row>` + rows.String() + `</sheetData></worksheet>`,
		}), "hold more than 256 MB of text")
	})
	t.Run("a cell past Excel's last column", func(t *testing.T) {
		// Cells without their reference are counted from the last one.
		wantAntennaFormatError(t, workbook(t, nil, map[string]string{
			"xl/worksheets/sheet1.xml": `<worksheet><sheetData><row r="1">` +
				strings.Repeat(`<c><v>1</v></c>`, maxColumn+2) + `</row></sheetData></worksheet>`,
		}), "a cell is past column XFD")
	})
	t.Run("a sheet that is not XML", func(t *testing.T) {
		wantAntennaFormatError(t, workbook(t, nil, map[string]string{
			"xl/worksheets/sheet1.xml": `<worksheet><sheetData><row>`,
		}), "xl/worksheets/sheet1.xml cannot be read")
	})
}

func TestParseAntennaDatabaseWarningsBounded(t *testing.T) {
	long := strings.Repeat("é", maxQuoted)
	rows := make([][]string, 0, maxWarnings+5)
	for range maxWarnings + 5 {
		rows = append(rows, cellRow(func(row []string) { row[colTechnology] = long }))
	}
	parsed := parseRows(t, rows...)
	wantEqual(t, len(parsed.Cells), maxWarnings+5)
	wantEqual(t, len(parsed.Warnings), maxWarnings+1)
	// The value is cut after 100 bytes, which is 50 characters of two bytes.
	wantEqual(t, parsed.Warnings[0], `row 2 (HOSO 8P): unrecognised technology "`+strings.Repeat("é", maxQuoted/2)+`…"`)
	wantEqual(t, parsed.Warnings[maxWarnings], "and 5 more warnings, not listed")
}

func TestUnescape(t *testing.T) {
	for text, want := range map[string]string{
		"Line 1_x000D_Line 2":  "Line 1\rLine 2",
		"_x005F_x000D_":        "_x000D_",
		"_x000d__x000A_":       "\r\n",
		"ch. des R sis 15":     "ch. des R sis 15",
		"_x00_ and _xZZZZ_ ok": "_x00_ and _xZZZZ_ ok",
	} {
		wantEqual(t, unescape(text), want)
	}
}

func TestQuoted(t *testing.T) {
	wantEqual(t, quoted("short"), "short")
	// A three-byte character across byte 100 is left out whole.
	wantEqual(t, quoted(strings.Repeat("a", 99)+"€"), strings.Repeat("a", 99)+"…")
}

func TestColumnNames(t *testing.T) {
	for index, name := range map[int]string{0: "A", 25: "Z", 26: "AA", 27: "AB", 701: "ZZ", 702: "AAA"} {
		wantEqual(t, columnName(index), name)
		got, ok := columnIndex(name + "12")
		if !ok || got != index {
			t.Errorf("columnIndex(%q) = %d, %v, want %d", name+"12", got, ok, index)
		}
	}
	for _, reference := range []string{"12", "", "AAAA1", "a1"} {
		if got, ok := columnIndex(reference); ok {
			t.Errorf("columnIndex(%q) = %d, want it refused", reference, got)
		}
	}
}

func TestPartBound(t *testing.T) {
	// A part is given one byte more than its bound, as openPart gives it:
	// its last byte is read, and only a byte past it is refused.
	// Each reader is read both ways: giving io.EOF after its last bytes, and
	// with them, as the readers of archive/zip may.
	for _, wrap := range []func(io.Reader) io.Reader{
		func(reader io.Reader) io.Reader { return reader },
		iotest.DataErrReader,
	} {
		read := func(content string, bound int64) error {
			reader := io.NopCloser(wrap(strings.NewReader(content)))
			_, err := io.ReadAll(&part{ReadCloser: reader, name: "x.xml", left: bound + 1})
			return err
		}
		if err := read("12345", 5); err != nil {
			t.Errorf("a part of exactly its bound: %v", err)
		}
		if err := read("123456", 5); err == nil {
			t.Error("a part past its bound was read")
		}
	}
}

func TestParseAntennaDatabaseTextBound(t *testing.T) {
	columns := []int{colAddress, colNote, colCode, colHorizontalDiagram, colVerticalDiagram, colCanton}
	for _, column := range columns {
		name := columnName(column)
		t.Run(name+" at the bound is kept", func(t *testing.T) {
			// Two bytes a character: the bound counts characters.
			value := strings.Repeat("é", maxValue)
			parsed := parseRows(t, cellRow(func(row []string) { row[column] = value }))
			wantEqual(t, len(parsed.Cells), 1)
			cell := parsed.Cells[0]
			kept := map[int]string{
				colAddress: cell.Address, colNote: cell.Note, colCode: cell.Code,
				colHorizontalDiagram: cell.HorizontalDiagram, colVerticalDiagram: cell.VerticalDiagram,
			}
			if column == colCanton {
				// Not a canton: left empty, with a warning that quotes 100 bytes.
				wantEqual(t, cell.Canton, "")
				wantEqual(t, len(parsed.Warnings), 1)
			} else {
				wantEqual(t, kept[column], value)
			}
		})
		t.Run(name+" over the bound refuses the workbook", func(t *testing.T) {
			value := strings.Repeat("é", maxValue+1)
			data := workbook(t, [][]string{headers(), cellRow(nil), cellRow(func(row []string) { row[column] = value })}, nil)
			wantAntennaFormatError(t, data,
				"row 3, column "+name+": a value of 1001 characters, more than the 1000 a value may have")
			_, err := ParseAntennaDatabase(data)
			if strings.Contains(err.Error(), "éé") {
				t.Errorf("the error quotes the value: %v", err)
			}
		})
	}

	// Excel's escapes count as the character they stand for, in inline
	// strings and in the shared ones.
	escaped := func(count int) string { return strings.Repeat(`_x005C_`, count) }
	t.Run("escapes at the bound are kept", func(t *testing.T) {
		parsed := parseRows(t, cellRow(func(row []string) { row[colAddress] = escaped(maxValue) }))
		wantEqual(t, parsed.Cells[0].Address, strings.Repeat(`\`, maxValue))
	})
	t.Run("escapes over the bound refuse the workbook", func(t *testing.T) {
		wantAntennaFormatError(t,
			workbook(t, [][]string{headers(), cellRow(func(row []string) { row[colNote] = escaped(maxValue + 1) })}, nil),
			"row 2, column B: a value of 1001 characters")
	})
	sharedSheet := func(count int) map[string]string {
		var sheet strings.Builder
		sheet.WriteString(`<worksheet><sheetData><row r="1">`)
		for column, header := range headers() {
			if header != "" {
				fmt.Fprintf(&sheet, `<c r="%s1" t="inlineStr"><is><t>%s</t></is></c>`, columnName(column), header)
			}
		}
		sheet.WriteString(`</row><row r="2"><c r="A2" t="s"><v>0</v></c>`)
		for column, value := range cellRow(nil) {
			if value != "" {
				fmt.Fprintf(&sheet, `<c r="%s2" t="inlineStr"><is><t>%s</t></is></c>`, columnName(column), value)
			}
		}
		sheet.WriteString(`</row></sheetData></worksheet>`)
		return map[string]string{
			"xl/worksheets/sheet1.xml": sheet.String(),
			"xl/sharedStrings.xml":     `<sst><si><t>` + escaped(count) + `</t></si></sst>`,
		}
	}
	t.Run("shared escapes at the bound are kept", func(t *testing.T) {
		parsed, err := ParseAntennaDatabase(workbook(t, nil, sharedSheet(maxValue)))
		if err != nil {
			t.Fatal(err)
		}
		wantEqual(t, parsed.Cells[0].Address, strings.Repeat(`\`, maxValue))
	})
	t.Run("shared escapes over the bound refuse the workbook", func(t *testing.T) {
		wantAntennaFormatError(t, workbook(t, nil, sharedSheet(maxValue+1)),
			"row 2, column A: a value of 1001 characters")
	})

	t.Run("a row left out for its position is checked too", func(t *testing.T) {
		wantAntennaFormatError(t,
			workbook(t, [][]string{headers(), cellRow(func(row []string) {
				row[colEast] = ""
				row[colAddress] = strings.Repeat("a", maxValue+1)
			})}, nil),
			"row 2, column A: a value of 1001 characters")
	})
}
