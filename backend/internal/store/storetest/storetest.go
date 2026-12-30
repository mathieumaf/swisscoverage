// Package storetest holds what the tests of the store and of the API share: a
// store on a database of its own with the schema applied, sites with ordinary
// values, and the snapshots that load them. Only tests import it.
package storetest

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/mathieumaf/swisscoverage/backend/internal/archive"
	"github.com/mathieumaf/swisscoverage/backend/internal/boundaries"
	"github.com/mathieumaf/swisscoverage/backend/internal/ofcom"
	"github.com/mathieumaf/swisscoverage/backend/internal/store"
	"github.com/mathieumaf/swisscoverage/backend/internal/testdb"
)

// Three publication times, a day apart, as OFCOM's files have them.
var (
	Day1 = time.Date(2026, 11, 23, 22, 1, 35, 611529000, time.UTC)
	Day2 = time.Date(2026, 11, 24, 22, 1, 55, 936174000, time.UTC)
	Day3 = time.Date(2026, 11, 25, 22, 2, 7, 0, time.UTC)
)

// Open returns a store on an empty database with the schema applied, and the
// address of that database, for assertions and for other connections.
func Open(t *testing.T) (*store.Store, string) {
	t.Helper()
	address := testdb.New(t)
	database, err := store.Open(context.Background(), address)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(database.Close)
	if _, err := database.Migrate(context.Background()); err != nil {
		t.Fatal(err)
	}
	return database, address
}

// Pointer returns the address of a copy of value.
func Pointer[T any](value T) *T { return &value }

// Station returns a site with ordinary values, which a test then changes. The
// operator is the first word of the label.
func Station(name string, east, north float64) ofcom.MobileStation {
	operator, code, _ := strings.Cut(name, " ")
	return ofcom.MobileStation{
		Name:                   name,
		Operator:               ofcom.Operator(strings.ToLower(operator)),
		Code:                   code,
		Kind:                   ofcom.KindOutdoor,
		PowerClass:             ofcom.PowerMedium,
		Technologies:           []ofcom.Technology{ofcom.Technology4G, ofcom.Technology5G},
		Adaptive:               Pointer(true),
		Permit:                 &ofcom.Permit{Type: ofcom.PermitSiteDataSheet, Date: "2021-06-03"},
		InstallationLimitValue: Pointer(5.0),
		LV95:                   ofcom.LV95{East: east, North: north},
	}
}

// With returns a copy of a station after change has edited it.
func With(original ofcom.MobileStation, change func(*ofcom.MobileStation)) ofcom.MobileStation {
	change(&original)
	return original
}

// Snapshot returns a snapshot whose checksum depends on its time only.
func Snapshot(publishedAt time.Time, sites int) store.Snapshot {
	checksum := strings.Repeat("0", 60) + publishedAt.Format("0102")
	return store.Snapshot{PublishedAt: publishedAt, SHA256: checksum, Sites: sites}
}

// Boundaries returns an edition of three territories: Bern, a square
// kilometre around its main station, whose east edge a part of a lake shares;
// and Zurich, a square kilometre around its own. address is a database with
// PostGIS, which writes the outlines.
func Boundaries(t *testing.T, address, edition string) boundaries.Edition {
	t.Helper()
	square := func(east, north int) []byte {
		t.Helper()
		row := testdb.Query(t, address, `SELECT encode(ST_AsTWKB(ST_Multi(
			ST_MakeEnvelope($1::int, $2::int, $1::int + 1000, $2::int + 1000)), 2), 'hex')`, east, north)
		outline, err := hex.DecodeString(row[0][0])
		if err != nil {
			t.Fatal(err)
		}
		return outline
	}
	return boundaries.Edition{
		Name: edition, Source: "a test", SHA256: strings.Repeat("0", 64),
		Territories: []boundaries.Territory{
			{Number: 261, Canton: "ZH", Kind: boundaries.Municipality, Name: "Zürich", Outline: square(2683000, 1247000)},
			{Number: 351, Canton: "BE", Kind: boundaries.Municipality, Name: "Bern", Outline: square(2600000, 1199000)},
			{Number: 9073, Canton: "BE", Kind: boundaries.Cantonal, Name: "Thunersee", Outline: square(2601000, 1199000)},
		},
	}
}

// Cell returns a cell with ordinary values, which a test then changes. Its
// code is "<station> <cell>"; Workbook numbers its row.
func Cell(code string, east, north float64) ofcom.Cell {
	station, cell, _ := strings.Cut(code, " ")
	return ofcom.Cell{
		Address:                "Bern Spitalgasse 33",
		Note:                   "Macrocell",
		Code:                   code,
		Station:                station,
		Cell:                   cell,
		Unit:                   Pointer(1),
		Standard:               Pointer(15),
		Technology:             Pointer(ofcom.Technology4G),
		FrequencyKHz:           Pointer(int64(806_000)),
		Band:                   "800",
		LV95:                   ofcom.LV95{East: east, North: north},
		Azimuth:                Pointer(120.0),
		HorizontalDiagram:      "WIEN 033EA06",
		VerticalDiagram:        "WIEN 033EA06",
		Height:                 Pointer(22.6),
		Altitude:               Pointer(540.0),
		Canton:                 "BE",
		Commissioned:           "2021-12-01",
		Adaptive:               Pointer(false),
		PowerLock:              Pointer(false),
		SubArrays:              Pointer(1),
		PCI:                    Pointer(123),
		StartOfOperation:       "2021-12-01",
		InstallationLimitValue: Pointer(5.0),
		DataSheetDate:          "2021-06-03",
		Kind:                   ofcom.CellOutdoor,
	}
}

// Workbook returns an operator's workbook as the archive's index lists it,
// as of state and received on received (both YYYY-MM-DD), and as the parser
// returns it: cells, numbered from row 2 in their order, each naming the
// operator. Its checksums depend on the operator and both days.
func Workbook(operator ofcom.Operator, state, received string, cells ...ofcom.Cell) (
	archive.DeliveryFile, ofcom.AntennaDatabase,
) {
	name := fmt.Sprintf("antenna-database_%s_%s.xlsx", operator, state)
	file := archive.DeliveryFile{
		Received:  day(received),
		Release:   "antenna-database-" + received,
		File:      name,
		SHA256:    checksum("archived " + name + " " + received),
		Content:   archive.ContentCells,
		Reference: "BAKOM-D-03003501/274",
		Original:  archive.OriginalFile{File: name, SHA256: checksum("original " + name + " " + received)},
		Operator:  string(operator),
		State:     day(state),
		Rows:      len(cells),
		Columns:   []string{"A", "C", "F", "G", "H", "I", "J"},
	}
	parsed := ofcom.AntennaDatabase{Rows: len(cells), Cells: make([]ofcom.Cell, 0, len(cells)), Warnings: []string{}}
	for index, cell := range cells {
		cell.Row = index + 2
		if cell.Operator == nil {
			cell.Operator = Pointer(operator)
		}
		parsed.Cells = append(parsed.Cells, cell)
	}
	return file, parsed
}

func day(value string) time.Time {
	parsed, err := time.Parse(time.DateOnly, value)
	if err != nil {
		panic(err)
	}
	return parsed
}

func checksum(text string) string {
	sum := sha256.Sum256([]byte(text))
	return hex.EncodeToString(sum[:])
}
