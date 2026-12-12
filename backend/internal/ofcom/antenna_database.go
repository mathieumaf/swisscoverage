package ofcom

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// This file parses the extracts of OFCOM's antenna database that the project
// obtains under the Freedom of Information Act: one Excel workbook (.xlsx) per
// operator, one sheet, one row per cell, and the columns A to AA that OFCOM's
// guide names. docs/data-sources.md describes each column and the values seen.
//
// The workbook is read with archive/zip and encoding/xml. Columns are read by
// their letter, as the guide names them: Sunrise's file leaves the headers of
// its empty columns blank.

// CellKind is the type of station a cell belongs to, as column AA gives it.
type CellKind string

const (
	CellOutdoor         CellKind = "outdoor"
	CellOutdoorLowPower CellKind = "outdoor_low_power"
	CellIndoor          CellKind = "indoor"
	CellTunnel          CellKind = "tunnel"
	CellTemporary       CellKind = "temporary"
	CellFemtocell       CellKind = "femtocell"
	CellUnknown         CellKind = "unknown"
)

var allCellKinds = [...]CellKind{
	CellOutdoor, CellOutdoorLowPower, CellIndoor, CellTunnel, CellTemporary, CellFemtocell, CellUnknown,
}

// CellKinds returns every kind of cell, in the order they are reported.
func CellKinds() []CellKind { return slices.Clone(allCellKinds[:]) }

// DataSheetExemption says why a cell's site needs no site data sheet, as
// column Z gives it in place of a date.
type DataSheetExemption string

const (
	// ExemptLowPower is a site of at most 6 W ERP.
	ExemptLowPower DataSheetExemption = "low_power"
	// ExemptTunnel is a site in a tunnel.
	ExemptTunnel DataSheetExemption = "tunnel"
	// ExemptTemporary is a temporary station.
	ExemptTemporary DataSheetExemption = "temporary"
)

var allDataSheetExemptions = [...]DataSheetExemption{ExemptLowPower, ExemptTunnel, ExemptTemporary}

// DataSheetExemptions returns every reason why no site data sheet is
// required, in the order they are reported.
func DataSheetExemptions() []DataSheetExemption { return slices.Clone(allDataSheetExemptions[:]) }

// Band is a frequency band, named after its frequency in MHz as Swiss
// regulation names it, such as "800" or "3600".
type Band string

// The bands, with the transmission frequencies of base stations in each, in
// kHz, bounds included. A frequency outside them has no band.
var bands = [...]struct {
	band     Band
	from, to int64
}{
	{"700", 738_000, 788_000},
	{"800", 791_000, 821_000},
	{"900", 925_000, 960_000},
	{"1400", 1_427_000, 1_518_000},
	{"1800", 1_805_000, 1_880_000},
	{"2100", 2_110_000, 2_170_000},
	{"2600", 2_570_000, 2_690_000},
	{"3600", 3_400_000, 3_800_000},
}

// Bands returns every band, from the lowest.
func Bands() []Band {
	all := make([]Band, len(bands))
	for index, band := range bands {
		all[index] = band.band
	}
	return all
}

// BandOf returns the band of a transmission frequency in kHz, or "" when it is
// in none.
func BandOf(frequencyKHz int64) Band {
	for _, band := range bands {
		if frequencyKHz >= band.from && frequencyKHz <= band.to {
			return band.band
		}
	}
	return ""
}

// Cell is one row of the antenna database. Every field holds what its column
// says, read but not corrected: a value left blank is "" or nil, and so is a
// value the parser does not recognise, with a warning.
//
// A cell is not identified by its code: one code comes in several rows, one
// per frequency. Its code and its frequency are what identifies it within a
// file. Some pairs still repeat, in rows identical to each other or in rows
// that differ in another column; the parser keeps every row.
type Cell struct {
	// Row is the row of the sheet, the header being row 1.
	Row int `json:"row"`
	// Address is column A: the place, without postcode, and the address.
	Address string `json:"address"`
	// Note is column B, a free note on the site, such as "Macrocell".
	Note string `json:"note"`
	// Code is column C as written, such as "HOSO 8P": the station code, a
	// space, then the cell. Station and Cell are its two parts; a code
	// without a space is all station.
	Code    string `json:"code"`
	Station string `json:"station"`
	Cell    string `json:"cell"`
	// Unit is column D, the sequence number of the transmitting hardware.
	Unit *int `json:"unit"`
	// Standard is column E, a number that goes with a band or a group of
	// bands. It is not a channel number, whatever the guide says.
	Standard   *int        `json:"standard"`
	Technology *Technology `json:"technology"`
	Operator   *Operator   `json:"operator"`
	// FrequencyKHz is column H, the transmission frequency, in kHz.
	FrequencyKHz *int64 `json:"frequencyKHz"`
	// Band is the band of FrequencyKHz, or "" when it has none or is not
	// known.
	Band Band `json:"band"`
	// LV95 is columns I and J. Like the public file's positions, it is left
	// to the database to convert.
	LV95 LV95 `json:"lv95"`
	// Azimuth is column L, the main direction, in degrees.
	Azimuth *float64 `json:"azimuth"`
	// HorizontalDiagram and VerticalDiagram are columns M and N, the codes of
	// the antenna's normalised diagrams.
	HorizontalDiagram string `json:"horizontalDiagram"`
	VerticalDiagram   string `json:"verticalDiagram"`
	// Height is column O, the height of the antenna above ground, in metres.
	// A few are below zero, as written.
	Height *float64 `json:"height"`
	// Altitude is column P, the altitude of the site, in metres.
	Altitude *float64 `json:"altitude"`
	// Canton is column Q as written: two letters, or FL, D, AUT or F for a
	// cell in Liechtenstein, Germany, Austria or France. It is empty when the
	// column is blank or gives another value.
	Canton string `json:"canton"`
	// Commissioned is column R, the date the cell went into service, as
	// YYYY-MM-DD. It is empty when the column gives none, or gives 1, the
	// first day of Excel's calendar, which stands for no date.
	Commissioned string `json:"commissioned"`
	// Adaptive is column S, and PowerLock column T.
	Adaptive  *bool `json:"adaptive"`
	PowerLock *bool `json:"powerLock"`
	// SubArrays is column U, the number of sub-arrays the antenna uses.
	SubArrays *int `json:"subArrays"`
	// PCI is column V, the physical cell identity (4G and 5G).
	PCI *int `json:"pci"`
	// StartOfOperation is column X, the start of operation according to the
	// site data sheet, as Commissioned is.
	StartOfOperation string `json:"startOfOperation"`
	// InstallationLimitValue is column Y, in V/m.
	InstallationLimitValue *float64 `json:"installationLimitValue"`
	// DataSheetDate is column Z, the date of the site data sheet in force, as
	// Commissioned is. When the column says that no data sheet is required,
	// DataSheetExemption says why and DataSheetDate is empty.
	DataSheetDate      string              `json:"dataSheetDate"`
	DataSheetExemption *DataSheetExemption `json:"dataSheetExemption"`
	// Kind is column AA. It is unknown when the column is blank.
	Kind CellKind `json:"kind"`
}

// AntennaDatabase is what one workbook of the antenna database contains.
type AntennaDatabase struct {
	// Rows is the number of rows below the header that hold a value: the
	// cells returned and the ones left out for their position.
	Rows int `json:"rows"`
	// Cells holds the rows, in the sheet's order, except those whose
	// position is missing or far from Switzerland.
	Cells []Cell `json:"cells"`
	// Warnings lists what the parser did not recognise or did not read, as
	// for the public file: the cell is still returned. A column the parser
	// does not read, such as K (power) once OFCOM delivers it, is reported
	// once, with the number of rows that fill it. Past maxWarnings, the
	// others are counted in a last warning, and a value a warning quotes is
	// cut after maxQuoted bytes: a crafted file cannot make them fill the
	// memory.
	Warnings []string `json:"warnings"`
}

// The workbook is bounded, so that a crafted file cannot fill the memory of
// the import that reads it, while each bound is a few times OFCOM's largest
// workbook. Each part, once decompressed: its largest sheet is about 100 MB.
// The rows: about 116,000 in that sheet. The shared strings: about 137,000.
// The text of the cells, once each shared string is put in its place, since
// many cells can repeat a long one: about 20 MB.
// The columns: Excel's last, XFD. Crafted workbooks that reach one bound
// each made the parser take at most about 800 MB; OFCOM's largest takes
// about 330 MB.
//
// Each text value the parser keeps is bounded too, in characters once Excel's
// escapes are read: about 15 times the longest in OFCOM's workbooks, an
// address of 65. That bound protects what reads the cells, the API above
// all, which holds each page of them in memory.
const (
	maxPartSize      = 256 << 20
	maxRows          = 1 << 19
	maxSharedStrings = 1 << 22
	maxText          = 256 << 20
	maxColumn        = 16383 // XFD, Excel's last column
	maxValue         = 1000
	maxWarnings      = 1000
	maxQuoted        = 100
)

// warnings collects the warnings of a workbook, the first maxWarnings of
// them, and counts the others.
type warnings struct {
	list []string
	more int
}

func (w *warnings) add(format string, arguments ...any) {
	if len(w.list) < maxWarnings {
		w.list = append(w.list, fmt.Sprintf(format, arguments...))
	} else {
		w.more++
	}
}

func (w *warnings) all() []string {
	if w.more > 0 {
		return append(w.list, fmt.Sprintf("and %d more warnings, not listed", w.more))
	}
	return w.list
}

// quoted cuts a value from the file to maxQuoted bytes, on a character's
// boundary, for a warning to quote.
func quoted(value string) string {
	if len(value) <= maxQuoted {
		return value
	}
	end := maxQuoted
	for end > 0 && !utf8.RuneStart(value[end]) {
		end--
	}
	return value[:end] + "…"
}

// The columns, by their index from A = 0.
const (
	colAddress = iota
	colNote
	colCode
	colUnit
	colStandard
	colTechnology
	colOperator
	colFrequency
	colEast
	colNorth
	colPower
	colAzimuth
	colHorizontalDiagram
	colVerticalDiagram
	colHeight
	colAltitude
	colCanton
	colCommissioned
	colAdaptive
	colPowerLock
	colSubArrays
	colPCI
	colCorrection
	colStartOfOperation
	colLimitValue
	colDataSheet
	colKind
	readColumns
)

// The headers the parser expects, in the columns every extract fills. A
// workbook without them is not an extract of the antenna database.
var expectedHeaders = map[int]string{
	colCode:       "Stationscode/Zelle",
	colTechnology: "Technology",
	colOperator:   "Operator",
	colEast:       "X",
	colNorth:      "Y",
}

var cellKinds = map[string]CellKind{
	"Outdoor bigger 6 Werp":           CellOutdoor,
	"Outdoor smaller or equal 6 Werp": CellOutdoorLowPower,
	"Indoor smaller or equal 6 Werp":  CellIndoor,
	"Tunnel":                          CellTunnel,
	"Temporary station":               CellTemporary,
	"Femtocell":                       CellFemtocell,
	"":                                CellUnknown,
}

var technologies = map[string]Technology{
	"2G": Technology2G,
	"3G": Technology3G,
	"4G": Technology4G,
	"5G": Technology5G,
}

var dataSheetExemptions = map[string]DataSheetExemption{
	"Not required for smaller or equal 6 Werp": ExemptLowPower,
	"Not required for tunnel":                  ExemptTunnel,
	"Not required for temporary":               ExemptTemporary,
}

// The 26 cantons, Liechtenstein, and the three neighbours seen in column Q.
var cantons = map[string]bool{
	"AG": true, "AI": true, "AR": true, "BE": true, "BL": true, "BS": true, "FR": true,
	"GE": true, "GL": true, "GR": true, "JU": true, "LU": true, "NE": true, "NW": true,
	"OW": true, "SG": true, "SH": true, "SO": true, "SZ": true, "TG": true, "TI": true,
	"UR": true, "VD": true, "VS": true, "ZG": true, "ZH": true,
	"FL": true, "D": true, "AUT": true, "F": true,
}

var (
	frequencyPattern = regexp.MustCompile(`^([0-9]+(?:\.[0-9]+)?) (MHz|kHz)$`)
	azimuthPattern   = regexp.MustCompile(`^([0-9]+(?:\.[0-9]+)?)°$`)
	metresPattern    = regexp.MustCompile(`^(-?[0-9]+(?:\.[0-9]+)?) m$`)
	serialPattern    = regexp.MustCompile(`^[0-9]+(?:\.[0-9]+)?$`)
	integerPattern   = regexp.MustCompile(`^-?[0-9]+(?:\.0+)?$`)
)

// excelEpoch is day 0 of Excel's 1900 calendar, counted the way Excel counts
// from 1 March 1900 on: Excel takes 1900 for a leap year, so its day 60 is a
// 29 February that never was, and the days before it are one off.
var excelEpoch = time.Date(1899, time.December, 30, 0, 0, 0, 0, time.UTC)

// ParseAntennaDatabase parses one workbook of the antenna database.
//
// It returns a *FormatError when data is not a workbook, when its sheet lacks
// the headers of an extract, when a text value it keeps is longer than
// maxValue characters, or when more than maxFarStations positions are far
// from Switzerland, as the public file's parser does.
func ParseAntennaDatabase(data []byte) (AntennaDatabase, error) {
	archive, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return AntennaDatabase{}, formatErrorf("the file is not an Excel workbook: %v", err)
	}
	parts := map[string]*zip.File{}
	for _, file := range archive.File {
		parts[file.Name] = file
	}
	sheetPath, err := firstSheet(parts)
	if err != nil {
		return AntennaDatabase{}, err
	}
	shared, err := readSharedStrings(parts["xl/sharedStrings.xml"])
	if err != nil {
		return AntennaDatabase{}, err
	}

	parsed := AntennaDatabase{Cells: []Cell{}}
	var warned warnings
	unread := map[int]int{}
	far := 0
	header := true
	text := 0
	err = readRows(parts[sheetPath], shared, func(number int, values map[int]string) error {
		for _, value := range values {
			text += len(value)
		}
		if text > maxText {
			return formatErrorf("the cells of %s hold more than %d MB of text", sheetPath, maxText>>20)
		}
		if header {
			header = false
			return checkHeaders(number, values)
		}
		parsed.Rows++
		if err := checkTextLengths(number, values); err != nil {
			return err
		}
		for column, value := range values {
			if value != "" && (column == colPower || column == colCorrection || column >= readColumns) {
				unread[column]++
			}
		}
		cell, ok := parseCell(number, values, &warned)
		if !ok {
			return nil
		}
		if !nearSwitzerland(cell.LV95) {
			far++
			if far > maxFarStations {
				return formatErrorf(
					"more than %d positions are far from Switzerland in %s, such as row %d at %s: "+
						"the file may have its columns swapped or another reference system",
					maxFarStations, expectedCRS, number, formatPosition(cell.LV95))
			}
			warned.add("row %d (%s): the position %s is far from Switzerland, the cell is left out",
				number, quoted(cell.Code), formatPosition(cell.LV95))
			return nil
		}
		parsed.Cells = append(parsed.Cells, cell)
		return nil
	})
	if err != nil {
		return AntennaDatabase{}, err
	}
	if header {
		return AntennaDatabase{}, formatErrorf("the sheet is empty: expected a row of headers")
	}
	columns := make([]int, 0, len(unread))
	for column := range unread {
		columns = append(columns, column)
	}
	slices.Sort(columns)
	for _, column := range columns {
		warned.add("column %s holds values in %d rows, which this parser does not read",
			columnName(column), unread[column])
	}
	parsed.Warnings = append([]string{}, warned.all()...)
	return parsed, nil
}

func checkHeaders(number int, values map[int]string) error {
	for _, column := range []int{colCode, colTechnology, colOperator, colEast, colNorth} {
		if got, want := strings.TrimSpace(values[column]), expectedHeaders[column]; got != want {
			return formatErrorf(
				`row %d, the headers: expected "%s" in column %s, found "%s": the sheet is not an extract of the antenna database`,
				number, want, columnName(column), got)
		}
	}
	return nil
}

// textColumns are the columns whose values the parser keeps as text: the
// station and the cell are parts of the code, and the canton is one of a few
// short values or nothing.
var textColumns = [...]int{
	colAddress, colNote, colCode, colHorizontalDiagram, colVerticalDiagram, colCanton,
}

// checkTextLengths refuses a row with a text value longer than maxValue
// characters: no real file comes near it, so the file is broken or crafted,
// and is not an unknown label. The error gives the row, the column and the
// length, never the value.
func checkTextLengths(number int, values map[int]string) error {
	for _, column := range textColumns {
		value := values[column]
		// A value of at most maxValue bytes has at most maxValue characters.
		if len(value) <= maxValue {
			continue
		}
		if length := utf8.RuneCountInString(value); length > maxValue {
			return formatErrorf("row %d, column %s: a value of %d characters, more than the %d a value may have",
				number, columnName(column), length, maxValue)
		}
	}
	return nil
}

// parseCell reads one row. It returns false, with a warning, for a row
// without a position, which cannot be placed.
func parseCell(number int, values map[int]string, warned *warnings) (Cell, bool) {
	code := values[colCode]
	where := fmt.Sprintf("row %d", number)
	if code != "" {
		where += " (" + quoted(code) + ")"
	}
	warn := func(what, value string) {
		warned.add(`%s: unrecognised %s "%s"`, where, what, quoted(value))
	}

	east, eastOK := parseNumber(values[colEast])
	north, northOK := parseNumber(values[colNorth])
	if !eastOK || !northOK {
		warned.add(`%s: no position ("%s", "%s"), the cell is left out`,
			where, quoted(values[colEast]), quoted(values[colNorth]))
		return Cell{}, false
	}

	station, cellName, _ := strings.Cut(code, " ")
	if code == "" {
		warned.add("%s: no station code", where)
	}
	cell := Cell{
		Row:               number,
		Address:           values[colAddress],
		Note:              values[colNote],
		Code:              code,
		Station:           station,
		Cell:              cellName,
		LV95:              LV95{East: east, North: north},
		HorizontalDiagram: values[colHorizontalDiagram],
		VerticalDiagram:   values[colVerticalDiagram],
		Kind:              CellUnknown,
	}

	integer := func(column int, what string) *int {
		value := values[column]
		if value == "" {
			return nil
		}
		parsed, ok := parseInteger(value)
		if !ok {
			warn(what, value)
			return nil
		}
		return &parsed
	}
	cell.Unit = integer(colUnit, "hardware number")
	cell.Standard = integer(colStandard, "standard")
	cell.SubArrays = integer(colSubArrays, "number of sub-arrays")
	cell.PCI = integer(colPCI, "PCI")

	if value := values[colTechnology]; value != "" {
		if technology, ok := technologies[value]; ok {
			cell.Technology = &technology
		} else {
			warn("technology", value)
		}
	}
	if value := values[colOperator]; value != "" {
		if operator, ok := operators[value]; ok {
			cell.Operator = &operator
		} else {
			warn("operator", value)
		}
	}
	if value := values[colFrequency]; value != "" {
		if frequency, ok := parseFrequency(value); ok {
			cell.FrequencyKHz = &frequency
			cell.Band = BandOf(frequency)
		} else {
			warn("frequency", value)
		}
	}
	if value := values[colAzimuth]; value != "" {
		if match := azimuthPattern.FindStringSubmatch(value); match != nil {
			if azimuth, ok := parseNumber(match[1]); ok && azimuth <= 360 {
				cell.Azimuth = &azimuth
			} else {
				warn("azimuth", value)
			}
		} else {
			warn("azimuth", value)
		}
	}
	metres := func(column int, what string) *float64 {
		value := values[column]
		if value == "" {
			return nil
		}
		if match := metresPattern.FindStringSubmatch(value); match != nil {
			if parsed, ok := parseNumber(match[1]); ok {
				return &parsed
			}
		}
		warn(what, value)
		return nil
	}
	cell.Height = metres(colHeight, "height")
	cell.Altitude = metres(colAltitude, "altitude")
	if value := values[colCanton]; cantons[value] {
		cell.Canton = value
	} else if value != "" {
		warn("canton", value)
	}

	date := func(column int, what string) string {
		value := values[column]
		if value == "" {
			return ""
		}
		parsed, ok := parseDate(value)
		if !ok {
			warn(what, value)
		}
		return parsed
	}
	cell.Commissioned = date(colCommissioned, "commissioning date")
	cell.StartOfOperation = date(colStartOfOperation, "start of operation")
	if value := values[colDataSheet]; value != "" {
		if exemption, ok := dataSheetExemptions[value]; ok {
			cell.DataSheetExemption = &exemption
		} else {
			cell.DataSheetDate = date(colDataSheet, "date of the site data sheet")
		}
	}

	flag := func(column int, what string) *bool {
		switch value := values[column]; value {
		case "":
			return nil
		case "0", "1":
			on := value == "1"
			return &on
		default:
			warn(what, value)
			return nil
		}
	}
	cell.Adaptive = flag(colAdaptive, "adaptive mode")
	cell.PowerLock = flag(colPowerLock, "power lock")

	if value := values[colLimitValue]; value != "" {
		if limit, ok := parseNumber(value); ok && limit >= 0 {
			cell.InstallationLimitValue = &limit
		} else {
			warn("installation limit value", value)
		}
	}

	if kind, ok := cellKinds[values[colKind]]; ok {
		cell.Kind = kind
	} else {
		warn("type of station", values[colKind])
	}
	return cell, true
}

// parseNumber reads a decimal number, as Excel writes a cell's value or as
// it is written in a text. Only finite numbers are accepted.
func parseNumber(text string) (float64, bool) {
	value, err := strconv.ParseFloat(text, 64)
	if err != nil || value != value || value > 1e300 || value < -1e300 {
		return 0, false
	}
	return value, true
}

func parseInteger(text string) (int, bool) {
	if !integerPattern.MatchString(text) {
		return 0, false
	}
	whole, _, _ := strings.Cut(text, ".")
	value, err := strconv.Atoi(whole)
	return value, err == nil
}

// parseFrequency reads "806 MHz", "3649.98 MHz" or "18750 kHz" as kHz,
// exactly: a frequency finer than a kHz is not recognised.
func parseFrequency(text string) (int64, bool) {
	match := frequencyPattern.FindStringSubmatch(text)
	if match == nil {
		return 0, false
	}
	digits := 0
	if match[2] == "MHz" {
		digits = 3
	}
	whole, fraction, _ := strings.Cut(match[1], ".")
	fraction = strings.TrimRight(fraction, "0")
	if len(fraction) > digits || len(whole) > 12 {
		return 0, false
	}
	fraction += strings.Repeat("0", digits-len(fraction))
	value, err := strconv.ParseInt(whole+fraction, 10, 64)
	return value, err == nil
}

// parseDate reads a date as the extracts write it: a day number of Excel's
// calendar, such as 44672 for 21 April 2022, or a text such as "01 Dec 2021".
// It returns it as YYYY-MM-DD. The day number 1 stands for no date: it is
// recognised, and returns "".
func parseDate(text string) (string, bool) {
	if serialPattern.MatchString(text) {
		serial, ok := parseNumber(text)
		if !ok || serial != float64(int(serial)) {
			return "", false
		}
		if serial == 1 {
			return "", true
		}
		// Day 61 is 1 March 1900, the first one Excel counts right, and
		// 2,958,465 is 31 December 9999, its last.
		if serial < 61 || serial > 2_958_465 {
			return "", false
		}
		return excelEpoch.AddDate(0, 0, int(serial)).Format(time.DateOnly), true
	}
	date, err := time.Parse("02 Jan 2006", text)
	if err != nil {
		return "", false
	}
	return date.Format(time.DateOnly), true
}

// columnName returns the letters of a column, from A = 0.
func columnName(index int) string {
	name := ""
	for index++; index > 0; index = (index - 1) / 26 {
		name = string(rune('A'+(index-1)%26)) + name
	}
	return name
}

// columnIndex returns the column of a cell reference such as "AA12", from
// A = 0, or false.
func columnIndex(reference string) (int, bool) {
	index := 0
	letters := 0
	for _, char := range reference {
		if char < 'A' || char > 'Z' {
			break
		}
		index = index*26 + int(char-'A'+1)
		letters++
		if letters > 3 {
			return 0, false
		}
	}
	if letters == 0 {
		return 0, false
	}
	return index - 1, true
}

// firstSheet returns the path of the workbook's only sheet. A workbook with
// several sheets is refused: the parser would read one and miss the others.
func firstSheet(parts map[string]*zip.File) (string, error) {
	var workbook struct {
		Properties struct {
			Date1904 string `xml:"date1904,attr"`
		} `xml:"workbookPr"`
		Sheets []struct {
			Name string `xml:"name,attr"`
			ID   string `xml:"http://schemas.openxmlformats.org/officeDocument/2006/relationships id,attr"`
		} `xml:"sheets>sheet"`
	}
	if err := decodePart(parts["xl/workbook.xml"], "xl/workbook.xml", &workbook); err != nil {
		return "", err
	}
	if len(workbook.Sheets) != 1 {
		return "", formatErrorf("expected a workbook of one sheet, found %d", len(workbook.Sheets))
	}
	// The extracts use Excel's 1900 calendar. In the other, every day number
	// is four years off.
	if workbook.Properties.Date1904 == "1" || workbook.Properties.Date1904 == "true" {
		return "", formatErrorf("the workbook counts its dates from 1904, which this parser does not read")
	}
	var relationships struct {
		Relationships []struct {
			ID     string `xml:"Id,attr"`
			Target string `xml:"Target,attr"`
		} `xml:"Relationship"`
	}
	if err := decodePart(parts["xl/_rels/workbook.xml.rels"], "xl/_rels/workbook.xml.rels", &relationships); err != nil {
		return "", err
	}
	for _, relationship := range relationships.Relationships {
		if relationship.ID != workbook.Sheets[0].ID {
			continue
		}
		target := relationship.Target
		if strings.HasPrefix(target, "/") {
			target = path.Clean(target[1:])
		} else {
			target = path.Join("xl", target)
		}
		if parts[target] == nil {
			return "", formatErrorf("the workbook has no part %s for its sheet", target)
		}
		return target, nil
	}
	return "", formatErrorf("the workbook does not say where its sheet is")
}

func decodePart(file *zip.File, name string, into any) error {
	if file == nil {
		return formatErrorf("the file is not an Excel workbook: it has no %s", name)
	}
	reader, err := openPart(file)
	if err != nil {
		return err
	}
	defer reader.Close()
	if err := xml.NewDecoder(reader).Decode(into); err != nil {
		return formatErrorf("%s cannot be read: %v", name, err)
	}
	return nil
}

// part is a part of the workbook being decompressed, which fails once it
// gives more than maxPartSize bytes.
type part struct {
	io.ReadCloser
	name string
	left int64
}

func openPart(file *zip.File) (*part, error) {
	reader, err := file.Open()
	if err != nil {
		return nil, formatErrorf("%s cannot be read: %v", file.Name, err)
	}
	// One byte more than the bound: a part of exactly maxPartSize bytes ends
	// with io.EOF, and only a byte past it is refused.
	return &part{ReadCloser: reader, name: file.Name, left: maxPartSize + 1}, nil
}

func (p *part) Read(buffer []byte) (int, error) {
	if p.left <= 0 {
		return 0, formatErrorf("%s is larger than %d MB once decompressed", p.name, maxPartSize>>20)
	}
	if int64(len(buffer)) > p.left {
		buffer = buffer[:p.left]
	}
	read, err := p.ReadCloser.Read(buffer)
	p.left -= int64(read)
	// A reader may give its last bytes with io.EOF: the byte past the
	// bound is refused in the same call.
	if p.left <= 0 {
		return 0, formatErrorf("%s is larger than %d MB once decompressed", p.name, maxPartSize>>20)
	}
	return read, err
}

// readSharedStrings returns the workbook's table of strings, which cells
// refer to by their index. A workbook without strings has none.
func readSharedStrings(file *zip.File) ([]string, error) {
	if file == nil {
		return nil, nil
	}
	reader, err := openPart(file)
	if err != nil {
		return nil, err
	}
	defer reader.Close()
	decoder := xml.NewDecoder(reader)
	var table []string
	for {
		token, err := decoder.Token()
		if errors.Is(err, io.EOF) {
			return table, nil
		}
		if err != nil {
			return nil, readError(file.Name, err)
		}
		if start, ok := token.(xml.StartElement); ok && start.Name.Local == "si" {
			if len(table) == maxSharedStrings {
				return nil, formatErrorf("%s holds more than %d strings", file.Name, maxSharedStrings)
			}
			text, err := readText(decoder, start)
			if err != nil {
				return nil, readError(file.Name, err)
			}
			table = append(table, text)
		}
	}
}

// readText returns the text of an element whose start was just read: the
// text of its <t> elements, those of phonetic guides (<rPh>) left out.
func readText(decoder *xml.Decoder, start xml.StartElement) (string, error) {
	var text strings.Builder
	inText, phonetic := 0, 0
	for depth := 1; depth > 0; {
		token, err := decoder.Token()
		if err != nil {
			return "", err
		}
		switch token := token.(type) {
		case xml.StartElement:
			depth++
			switch token.Name.Local {
			case "t":
				inText++
			case "rPh":
				phonetic++
			}
		case xml.EndElement:
			depth--
			switch token.Name.Local {
			case "t":
				inText--
			case "rPh":
				phonetic--
			}
		case xml.CharData:
			if inText > 0 && phonetic == 0 {
				text.Write(token)
			}
		}
	}
	return unescape(text.String()), nil
}

// escaped is how Excel writes, in a string, a character XML cannot hold,
// such as a carriage return (_x000D_), and an underscore that would
// otherwise read as the start of one (_x005F_).
var escaped = regexp.MustCompile(`_x[0-9A-Fa-f]{4}_`)

// unescape returns text with each of Excel's escapes replaced by its
// character, read from left to right as Excel reads them.
func unescape(text string) string {
	if !strings.Contains(text, "_x") {
		return text
	}
	return escaped.ReplaceAllStringFunc(text, func(escape string) string {
		code, _ := strconv.ParseUint(escape[2:6], 16, 32)
		return string(rune(code))
	})
}

// readRows reads the sheet row by row and calls row with each row's number
// and its values by column, blank cells left out. Rows without any value are
// skipped.
func readRows(file *zip.File, shared []string, row func(number int, values map[int]string) error) error {
	reader, err := openPart(file)
	if err != nil {
		return err
	}
	defer reader.Close()
	decoder := xml.NewDecoder(reader)
	number := 0
	for {
		token, err := decoder.Token()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return readError(file.Name, err)
		}
		start, ok := token.(xml.StartElement)
		if !ok || start.Name.Local != "row" {
			continue
		}
		number++
		if given := attribute(start, "r"); given != "" {
			parsed, err := strconv.Atoi(given)
			if err != nil || parsed < number {
				return formatErrorf("%s: row %q comes after row %d", file.Name, given, number-1)
			}
			number = parsed
		}
		if number > maxRows {
			return formatErrorf("%s has more than %d rows", file.Name, maxRows)
		}
		values, err := readRow(decoder, shared, number)
		if err != nil {
			return readError(file.Name, err)
		}
		if len(values) == 0 {
			continue
		}
		if err := row(number, values); err != nil {
			return err
		}
	}
}

// readRow reads the cells of a row whose start was just read.
func readRow(decoder *xml.Decoder, shared []string, number int) (map[int]string, error) {
	values := map[int]string{}
	column := -1
	for {
		token, err := decoder.Token()
		if err != nil {
			return nil, err
		}
		switch token := token.(type) {
		case xml.EndElement:
			if token.Name.Local == "row" {
				return values, nil
			}
		case xml.StartElement:
			if token.Name.Local != "c" {
				if err := decoder.Skip(); err != nil {
					return nil, err
				}
				continue
			}
			column++
			if reference := attribute(token, "r"); reference != "" {
				index, ok := columnIndex(reference)
				if !ok || index < column {
					return nil, fmt.Errorf("row %d: cell %q is out of order", number, reference)
				}
				column = index
			}
			if column > maxColumn {
				return nil, fmt.Errorf("row %d: a cell is past column XFD, Excel's last", number)
			}
			value, err := readValue(decoder, token, shared)
			if err != nil {
				return nil, fmt.Errorf("row %d, column %s: %w", number, columnName(column), err)
			}
			// Kept as written, spaces included: Swisscom's addresses have a
			// few at their start.
			if value != "" {
				values[column] = value
			}
		}
	}
}

// readValue returns the value of a cell whose start was just read, as text.
func readValue(decoder *xml.Decoder, start xml.StartElement, shared []string) (string, error) {
	kind := attribute(start, "t")
	var raw string
	for {
		token, err := decoder.Token()
		if err != nil {
			return "", err
		}
		switch token := token.(type) {
		case xml.EndElement:
			if token.Name.Local != "c" {
				continue
			}
			if kind == "str" {
				// The text a formula gives, escaped as a string is.
				return unescape(raw), nil
			}
			if kind != "s" || raw == "" {
				return raw, nil
			}
			index, err := strconv.Atoi(strings.TrimSpace(raw))
			if err != nil || index < 0 || index >= len(shared) {
				return "", fmt.Errorf("no shared string %q", raw)
			}
			return shared[index], nil
		case xml.StartElement:
			switch token.Name.Local {
			case "v":
				var value string
				if err := decoder.DecodeElement(&value, &token); err != nil {
					return "", err
				}
				raw = value
			case "is":
				text, err := readText(decoder, token)
				if err != nil {
					return "", err
				}
				raw = text
			default:
				// A formula, whose result is in <v>, or an extension.
				if err := decoder.Skip(); err != nil {
					return "", err
				}
			}
		}
	}
}

func attribute(element xml.StartElement, name string) string {
	for _, attr := range element.Attr {
		if attr.Name.Space == "" && attr.Name.Local == name {
			return attr.Value
		}
	}
	return ""
}

func readError(name string, err error) error {
	var formatError *FormatError
	if errors.As(err, &formatError) {
		return err
	}
	return formatErrorf("%s cannot be read: %v", name, err)
}
