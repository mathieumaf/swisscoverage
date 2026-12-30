package store_test

import (
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mathieumaf/swisscoverage/backend/internal/archive"
	"github.com/mathieumaf/swisscoverage/backend/internal/ofcom"
	"github.com/mathieumaf/swisscoverage/backend/internal/store"
	"github.com/mathieumaf/swisscoverage/backend/internal/store/storetest"
	"github.com/mathieumaf/swisscoverage/backend/internal/testdb"
)

// loadCells loads a workbook and fails the test on an error.
func loadCells(
	t *testing.T, database *store.Store, file archive.DeliveryFile, parsed ofcom.AntennaDatabase,
) store.CellFile {
	t.Helper()
	loaded, err := database.LoadCellFile(context.Background(), file, parsed)
	if err != nil {
		t.Fatal(err)
	}
	return loaded
}

// loadWorkbook loads a workbook made of cells and fails the test on an
// error.
func loadWorkbook(
	t *testing.T, database *store.Store, operator ofcom.Operator, state, received string, cells ...ofcom.Cell,
) store.CellFile {
	t.Helper()
	file, parsed := storetest.Workbook(operator, state, received, cells...)
	return loadCells(t, database, file, parsed)
}

// Every position the samples and the tests use, and more.
var switzerland = &store.Box{West: 5, South: 45, East: 11, North: 48.5}

// allCells returns every cell of the operators' latest files, page by page.
func allCells(t *testing.T, database *store.Store) store.LinkedCells {
	t.Helper()
	var all store.LinkedCells
	for offset := 0; ; offset += 7 {
		page, err := database.SearchCells(context.Background(),
			store.CellSearch{Box: switzerland, Page: store.Page{Limit: 7, Offset: offset}})
		if err != nil {
			t.Fatal(err)
		}
		cells := all.Cells
		all = page
		all.Cells = append(cells, page.Cells...)
		if len(page.Cells) < 7 {
			return all
		}
	}
}

// parsedCells returns the parser's cells, as a list read back holds them.
func parsedCells(cells []store.LinkedCell) []ofcom.Cell {
	list := []ofcom.Cell{}
	for _, cell := range cells {
		list = append(list, cell.Cell)
	}
	return list
}

func sample(t *testing.T, operator ofcom.Operator, state, received string) (archive.DeliveryFile, ofcom.AntennaDatabase) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "ofcom", "testdata", "antenna-database-"+string(operator)+".sample.xlsx"))
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := ofcom.ParseAntennaDatabase(data)
	if err != nil {
		t.Fatal(err)
	}
	file, _ := storetest.Workbook(operator, state, received)
	file.Rows = parsed.Rows
	return file, parsed
}

// What the parser returns from OFCOM's workbooks is what the database gives
// back, cell by cell and value by value.
func TestLoadCellFileKeepsEveryCell(t *testing.T) {
	database, _ := storetest.Open(t)
	swisscomFile, swisscom := sample(t, ofcom.OperatorSwisscom, "2026-10-12", "2026-12-04")
	sunriseFile, sunrise := sample(t, ofcom.OperatorSunrise, "2026-09-02", "2026-12-04")

	loaded := loadCells(t, database, swisscomFile, swisscom)
	loadCells(t, database, sunriseFile, sunrise)

	wantEqual(t, loaded, store.CellFile{
		CellSource: store.CellSource{
			Operator: ofcom.OperatorSwisscom, Name: swisscomFile.File,
			State: swisscomFile.State, Received: swisscomFile.Received,
		},
		SHA256: swisscomFile.SHA256, OriginalSHA256: swisscomFile.Original.SHA256,
		Rows: swisscom.Rows, Cells: len(swisscom.Cells),
	})
	all := allCells(t, database)
	// By operator, then row: Sunrise comes before Swisscom.
	wantEqual(t, parsedCells(all.Cells), append(append([]ofcom.Cell{}, sunrise.Cells...), swisscom.Cells...))
	wantEqual(t, all.Total, len(sunrise.Cells)+len(swisscom.Cells))
	last := all.Cells[len(all.Cells)-1]
	wantEqual(t, last.Source, loaded.CellSource)

	files, err := database.CellFiles(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	wantEqual(t, len(files), 2)
	wantEqual(t, files[1], loaded)
}

// Every value of each vocabulary of the parser fits the schema, and each
// value left blank comes back blank.
func TestLoadCellFileAcceptsEveryValueOfTheParser(t *testing.T) {
	database, _ := storetest.Open(t)
	var cells []ofcom.Cell
	add := func(change func(*ofcom.Cell)) {
		cell := storetest.Cell(fmt.Sprintf("BIFO %dA", len(cells)), 2676878, 1246069)
		change(&cell)
		cells = append(cells, cell)
	}
	for _, band := range append(ofcom.Bands(), "") {
		add(func(c *ofcom.Cell) { c.Band = band })
	}
	for _, kind := range ofcom.CellKinds() {
		add(func(c *ofcom.Cell) { c.Kind = kind })
	}
	for _, technology := range ofcom.Technologies() {
		add(func(c *ofcom.Cell) { c.Technology = &technology })
	}
	for _, exemption := range ofcom.DataSheetExemptions() {
		add(func(c *ofcom.Cell) { c.DataSheetDate, c.DataSheetExemption = "", &exemption })
	}
	add(func(c *ofcom.Cell) {
		*c = ofcom.Cell{Kind: ofcom.CellUnknown, LV95: c.LV95}
	})
	add(func(c *ofcom.Cell) {
		c.Unit, c.Standard, c.SubArrays, c.PCI = storetest.Pointer(math.MaxInt64), storetest.Pointer(-1),
			storetest.Pointer(0), storetest.Pointer(math.MinInt64)
		c.FrequencyKHz = storetest.Pointer(int64(18_750))
		c.Height = storetest.Pointer(-3.5)
		c.Commissioned, c.StartOfOperation, c.DataSheetDate = "1900-03-01", "9999-12-31", "2024-02-29"
		c.Adaptive, c.PowerLock = storetest.Pointer(true), storetest.Pointer(true)
		c.Address, c.Code, c.Station, c.Cell = "Zürich “Bahnhof” 🚉", "BIFO", "BIFO", ""
	})
	file, parsed := storetest.Workbook(ofcom.OperatorSwisscom, "2026-10-12", "2026-12-04", cells...)
	// Column G left blank, or naming an operator the parser did not know.
	parsed.Cells[len(parsed.Cells)-2].Operator = nil

	loadCells(t, database, file, parsed)

	wantEqual(t, parsedCells(allCells(t, database).Cells), parsed.Cells)
}

func TestLoadCellFileConvertsThePositionToWGS84(t *testing.T) {
	database, address := storetest.Open(t)
	loadWorkbook(t, database, ofcom.OperatorSwisscom, "2026-10-12", "2026-12-04",
		storetest.Cell("BERN 1A", 2600000, 1200000))

	position := testdb.Query(t, address, `
		SELECT abs(ST_Y(position) - 46.95108) < 0.00001, abs(ST_X(position) - 7.43864) < 0.00001,
		       ST_SRID(position)
		FROM cell`)
	wantEqual(t, position, [][]string{{"t", "t", "4326"}})
	cell := allCells(t, database).Cells[0]
	if math.Abs(cell.Position.Latitude-46.95108) > 0.00001 || math.Abs(cell.Position.Longitude-7.43864) > 0.00001 {
		t.Errorf("got %+v", cell.Position)
	}
}

// A file is loaded once, whichever of its two checksums names it.
func TestLoadCellFileRefusesAFileLoadedTwice(t *testing.T) {
	database, address := storetest.Open(t)
	file, parsed := storetest.Workbook(ofcom.OperatorSwisscom, "2026-10-12", "2026-12-04",
		storetest.Cell("BIFO 1A", 2676878, 1246069), storetest.Cell("BIFO 1A", 2676878, 1246069))
	loadCells(t, database, file, parsed)

	// A correction of the same state, received later.
	correction, corrected := storetest.Workbook(ofcom.OperatorSwisscom, "2026-10-12", "2026-12-06",
		storetest.Cell("BIFO 2A", 2676878, 1246069))
	loadCells(t, database, correction, corrected)

	again := file
	again.Received = storetest.Day3
	// The same file, listed again on the correction's day, is still received
	// on its own first day (decision 45): it conflicts with nothing.
	withTheCorrection := file
	withTheCorrection.Received = correction.Received
	archivedAgain := file
	archivedAgain.SHA256 = strings.Repeat("a", 64)
	sentAgain := file
	sentAgain.Original.SHA256 = strings.Repeat("b", 64)
	for name, same := range map[string]archive.DeliveryFile{
		"the same line": file, "received another day": again, "on the correction's day": withTheCorrection,
		"archived again": archivedAgain, "sent again": sentAgain,
	} {
		_, err := database.LoadCellFile(context.Background(), same, parsed)
		if !errors.Is(err, store.ErrFileAlreadyLoaded) {
			t.Errorf("%s: got %v, want ErrFileAlreadyLoaded", name, err)
		}
	}
	// Its checksums name the file and the correction: one file cannot be two.
	both := file
	both.Original.SHA256 = correction.Original.SHA256
	if _, err := database.LoadCellFile(context.Background(), both, parsed); err == nil ||
		!strings.Contains(err.Error(), "conflicts with") {
		t.Errorf("the checksums of two files: got %v, want a conflict", err)
	}
	wantEqual(t, testdb.Query(t, address, `SELECT (SELECT count(*) FROM cell_file), (SELECT count(*) FROM cell)`),
		[][]string{{"2", "3"}})
}

// Decision 45's conflicts: the index must keep one file, and the error names
// both.
func TestLoadCellFileRefusesConflicts(t *testing.T) {
	database, address := storetest.Open(t)
	cell := storetest.Cell("BIFO 1A", 2676878, 1246069)
	file, parsed := storetest.Workbook(ofcom.OperatorSwisscom, "2026-10-12", "2026-12-04", cell)
	loadCells(t, database, file, parsed)
	sunrise, sunriseCells := storetest.Workbook(ofcom.OperatorSunrise, "2026-09-02", "2026-12-04", cell)
	loadCells(t, database, sunrise, sunriseCells)

	sameDay, sameDayCells := storetest.Workbook(ofcom.OperatorSwisscom, "2026-10-12", "2026-12-04", cell, cell)
	sameDay.SHA256, sameDay.Original.SHA256 = strings.Repeat("a", 64), strings.Repeat("b", 64)
	otherState, otherStateCells := storetest.Workbook(ofcom.OperatorSwisscom, "2026-10-13", "2026-12-04", cell)
	otherState.SHA256 = file.SHA256
	otherOperator, otherOperatorCells := storetest.Workbook(ofcom.OperatorSunrise, "2026-10-12", "2026-12-04", cell)
	otherOperator.Original.SHA256 = file.Original.SHA256
	// One checksum is this file's, the other Sunrise's: not merely loaded.
	both, bothCells := storetest.Workbook(ofcom.OperatorSwisscom, "2026-10-12", "2026-12-04", cell)
	both.Original.SHA256 = sunrise.Original.SHA256
	loadedAs := func(f archive.DeliveryFile) string {
		return fmt.Sprintf("%s (SHA-256 %s, sent as %s), loaded for %s as of %s, received %s",
			f.File, f.SHA256, f.Original.SHA256, f.Operator,
			f.State.Format(time.DateOnly), f.Received.Format(time.DateOnly))
	}
	tests := []struct {
		file   archive.DeliveryFile
		parsed ofcom.AntennaDatabase
		want   string
	}{
		{sameDay, sameDayCells, fmt.Sprintf("SHA-256 %s, sent as %s) conflicts with %s",
			sameDay.SHA256, sameDay.Original.SHA256, loadedAs(file))},
		{otherState, otherStateCells, "conflicts with " + loadedAs(file)},
		{otherOperator, otherOperatorCells, "conflicts with " + loadedAs(file)},
		{both, bothCells, "conflicts with " + loadedAs(sunrise)},
	}
	for _, test := range tests {
		_, err := database.LoadCellFile(context.Background(), test.file, test.parsed)
		if err == nil || !strings.Contains(err.Error(), test.want) {
			t.Errorf("%s: got %v, want %q", test.file.File, err, test.want)
		}
	}
	wantEqual(t, testdb.Query(t, address, `SELECT (SELECT count(*) FROM cell_file), (SELECT count(*) FROM cell)`),
		[][]string{{"2", "2"}})
}

// What the index and the parser say must agree, or nothing is loaded.
func TestLoadCellFileRefusesWhatTheIndexDoesNotSay(t *testing.T) {
	database, address := storetest.Open(t)
	cell := storetest.Cell("BIFO 1A", 2676878, 1246069)
	tests := map[string]func(*archive.DeliveryFile, *ofcom.AntennaDatabase){
		"the parser read 1 rows, and the index says 2": func(f *archive.DeliveryFile, _ *ofcom.AntennaDatabase) {
			f.Rows = 2
		},
		"describes 2026-12-05, after the day it was received, 2026-12-04": func(f *archive.DeliveryFile, _ *ofcom.AntennaDatabase) {
			f.State = f.Received.AddDate(0, 0, 1)
		},
		`holds "guide", not cells`: func(f *archive.DeliveryFile, _ *ofcom.AntennaDatabase) {
			f.Content = archive.ContentGuide
		},
		"row 2 names the operator sunrise, not swisscom": func(_ *archive.DeliveryFile, p *ofcom.AntennaDatabase) {
			p.Cells[0].Operator = storetest.Pointer(ofcom.OperatorSunrise)
		},
		`row 2: the commissioning date "2021-02-30" is not a date`: func(_ *archive.DeliveryFile, p *ofcom.AntennaDatabase) {
			p.Cells[0].Commissioned = "2021-02-30"
		},
	}
	for want, change := range tests {
		file, parsed := storetest.Workbook(ofcom.OperatorSwisscom, "2026-10-12", "2026-12-04", cell)
		change(&file, &parsed)
		_, err := database.LoadCellFile(context.Background(), file, parsed)
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("got %v, want %q", err, want)
		}
	}
	wantEqual(t, testdb.Query(t, address, `SELECT (SELECT count(*) FROM cell_file), (SELECT count(*) FROM cell)`),
		[][]string{{"0", "0"}})
}

func TestLoadCellFileIsAllOrNothing(t *testing.T) {
	database, address := storetest.Open(t)
	good := storetest.Cell("BIFO 1A", 2676878, 1246069)
	broken := good
	broken.Kind = "balloon"
	file, parsed := storetest.Workbook(ofcom.OperatorSwisscom, "2026-10-12", "2026-12-04", good, broken)

	if _, err := database.LoadCellFile(context.Background(), file, parsed); err == nil {
		t.Fatal("a value the schema does not know was accepted")
	}

	wantEqual(t, testdb.Query(t, address, `SELECT (SELECT count(*) FROM cell_file), (SELECT count(*) FROM cell)`),
		[][]string{{"0", "0"}})
	// And the next import works.
	parsed.Cells[1].Kind = ofcom.CellUnknown
	loadCells(t, database, file, parsed)
}

// The cases of decision 43, each with a code of its own.
func TestCellsFindTheirSite(t *testing.T) {
	database, _ := storetest.Open(t)
	const east, north = 2600000.0, 1200000.0
	site := func(name string, dx, dy float64) ofcom.MobileStation {
		return storetest.Station(name, east+dx, north+dy)
	}
	ended := site("Swisscom ENDS", 9000, 0)
	load(t, database, storetest.Day1, ended)
	load(t, database, storetest.Day2,
		site("Swisscom SAME", 0, 0),
		site("Swisscom NEAR", 1000, 0),
		site("Swisscom FARS", 2000, 0),
		site("Swisscom TIES", 3000, 0), site("Swisscom TIES", 3010, 0),
		site("Swisscom MANY", 4000, 0), site("Swisscom MANY", 4050, 0), site("Swisscom MANY", 4100, 0),
		// Another operator's site of the same code, where the cell is.
		site("Sunrise OTHR", 5000, 0),
		// Positions with decimals, equally far from the cell, though their
		// squares differ in their last bits.
		site("Swisscom DECI", 6000.1, 0), site("Swisscom DECI", 6000.3, 0),
		// Exactly 100 m, and a hair further: the first wins, within the bound.
		site("Swisscom EDGE", 7100, 0), site("Swisscom EDGE", 7000.0005, 100),
		// Equally far, by decimals that are not halves.
		site("Swisscom SYMM", 8000.0006, 1.0006), site("Swisscom SYMM", 7999.9996, -1.0004),
	)
	cell := func(code string, dx, dy float64) ofcom.Cell {
		return storetest.Cell(code, east+dx, north+dy)
	}
	loadWorkbook(t, database, ofcom.OperatorSwisscom, "2026-10-12", "2026-12-04",
		cell("SAME 1A", 0, 0),
		cell("NEAR 1A", 1001, 1),
		cell("FARS 1A", 2100, 0),   // 100 m: the bound is included
		cell("FARS 2A", 2060, 80),  // 100 m as well
		cell("FARS 3A", 2071, 71),  // 100.4 m
		cell("TIES 1A", 3005, 0),   // 5 m from both
		cell("TIES 2A", 3005, 200), // equally far from both, and too far: the distance is checked first
		cell("TIES 3A", 3004, 0),   // nearer one of them
		cell("MANY 1A", 4040, 0),   // nearest the second of three
		cell("OTHR 1A", 5000, 0),   // a position alone never links
		cell("ENDS 1A", 9000, 0),   // the latest snapshot no longer has it
		cell("DECI 1A", 6000.2, 0), // a tie
		cell("EDGE 1A", 7000, 0),
		cell("SYMM 1A", 8000.0001, 0.0001), // a tie
		cell("", 0, 0),                     // no code
		cell(" 1A", 0, 0),                  // no code before the space
		cell("SAME", 0, 0),                 // a code that is all station
	)

	type link struct {
		Station  string
		Distance float64
		NoSite   store.NoSite
	}
	got := map[string]link{}
	all := allCells(t, database)
	for _, c := range all.Cells {
		found := link{NoSite: c.NoSite}
		if c.Station != nil {
			found.Station = fmt.Sprintf("%s at %+.0f %+.0f", c.Station.Name, c.Station.LV95.East-east, c.Station.LV95.North-north)
			found.Distance = math.Round(c.Distance*1000) / 1000
		}
		got[c.Code] = found
	}
	wantEqual(t, got, map[string]link{
		"SAME 1A": {Station: "Swisscom SAME at +0 +0"},
		"NEAR 1A": {Station: "Swisscom NEAR at +1000 +0", Distance: 1.414},
		"FARS 1A": {Station: "Swisscom FARS at +2000 +0", Distance: 100},
		"FARS 2A": {Station: "Swisscom FARS at +2000 +0", Distance: 100},
		"FARS 3A": {NoSite: store.NoSiteTooFar},
		"TIES 1A": {NoSite: store.NoSiteTie},
		"TIES 2A": {NoSite: store.NoSiteTooFar},
		"TIES 3A": {Station: "Swisscom TIES at +3000 +0", Distance: 4},
		"MANY 1A": {Station: "Swisscom MANY at +4050 +0", Distance: 10},
		"OTHR 1A": {NoSite: store.NoSiteUnknownCode},
		"ENDS 1A": {NoSite: store.NoSiteUnknownCode},
		"DECI 1A": {NoSite: store.NoSiteTie},
		"EDGE 1A": {Station: "Swisscom EDGE at +7100 +0", Distance: 100},
		"SYMM 1A": {NoSite: store.NoSiteTie},
		"":        {NoSite: store.NoSiteEmptyCode},
		" 1A":     {NoSite: store.NoSiteEmptyCode},
		"SAME":    {Station: "Swisscom SAME at +0 +0"},
	})
	if all.Snapshot == nil || !all.Snapshot.PublishedAt.Equal(storetest.Day2) {
		t.Errorf("got the snapshot %+v, want the latest", all.Snapshot)
	}
	// Read all at once, each cell finds the same site.
	_, cells := eachCell(t, database)
	wantEqual(t, cells, all.Cells)
}

// eachCell returns what EachCell gives.
func eachCell(t *testing.T, database *store.Store) (store.CellSources, []store.LinkedCell) {
	t.Helper()
	var sources store.CellSources
	cells := []store.LinkedCell{}
	err := database.EachCell(context.Background(),
		func(s store.CellSources) error { sources = s; return nil },
		func(cell store.LinkedCell) error { cells = append(cells, cell); return nil })
	if err != nil {
		t.Fatal(err)
	}
	return sources, cells
}

// Every cell of each operator's latest file is given once, in order, however
// many batches it takes and whatever rows are missing.
func TestEachCell(t *testing.T) {
	database, _ := storetest.Open(t)
	load(t, database, storetest.Day1, storetest.Station("Swisscom BMAO", 2600640, 1199640))
	loadWorkbook(t, database, ofcom.OperatorSwisscom, "2026-09-01", "2026-09-10", storetest.Cell("OLD 1A", 2600640, 1199640))
	loadWorkbook(t, database, ofcom.OperatorSalt, "2026-10-12", "2026-12-11", storetest.Cell("BMAO 1A", 2600640, 1199640))
	// Two whole batches: nothing is read after the last.
	file, parsed := storetest.Workbook(ofcom.OperatorSwisscom, "2026-10-12", "2026-12-04",
		slices.Repeat([]ofcom.Cell{storetest.Cell("BMAO 1A", 2600640, 1199640)}, 10_000)...)
	for index := range parsed.Cells {
		// Rows left out by the parser.
		parsed.Cells[index].Row = 2 + 3*index
	}
	loadCells(t, database, file, parsed)

	sources, cells := eachCell(t, database)
	wantEqual(t, sources.Snapshot.PublishedAt, storetest.Day1)
	wantEqual(t, sources.Files[ofcom.OperatorSwisscom].Cells, 10_000)
	if sources.Files[ofcom.OperatorSunrise] != nil {
		t.Error("Sunrise has a file")
	}
	again, err := database.CellSources(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	wantEqual(t, again, sources)

	wantEqual(t, len(cells), 10_001)
	for index, cell := range cells[:10_000] {
		if cell.Source.Operator != ofcom.OperatorSwisscom || cell.Row != 2+3*index || cell.Station == nil {
			t.Fatalf("cell %d is %+v", index, cell)
		}
	}
	wantEqual(t, cells[10_000].Source.Operator, ofcom.OperatorSalt)
	wantEqual(t, cells[10_000].NoSite, store.NoSiteUnknownCode)

	// An error of the reader's stops it.
	stop := errors.New("stop")
	visited := 0
	err = database.EachCell(context.Background(), func(store.CellSources) error { return nil },
		func(store.LinkedCell) error { visited++; return stop })
	if !errors.Is(err, stop) || visited != 1 {
		t.Errorf("got %v after %d cells", err, visited)
	}
}

// A site's cells are those whose site it is, and no other.
func TestStationCells(t *testing.T) {
	database, _ := storetest.Open(t)
	first := storetest.Station("Swisscom MANY", 2600000, 1200000)
	second := storetest.Station("Swisscom MANY", 2600050, 1200000)
	gone := storetest.Station("Swisscom GONE", 2601000, 1200000)
	load(t, database, storetest.Day1, first, second, gone)
	load(t, database, storetest.Day2, first, second)
	loadWorkbook(t, database, ofcom.OperatorSwisscom, "2026-10-12", "2026-12-04",
		storetest.Cell("MANY 1A", 2600040, 1200000),
		storetest.Cell("MANY 2A", 2600001, 1200000),
		storetest.Cell("MANY 3A", 2600060, 1200000),
		storetest.Cell("MANY 4A", 2600025, 1200000), // a tie
		storetest.Cell("GONE 1A", 2601000, 1200000),
	)
	ctx := context.Background()
	codes := func(site ofcom.MobileStation, page store.Page) ([]string, int, bool) {
		t.Helper()
		cells, found, err := database.StationCells(ctx, store.Site{Name: site.Name, LV95: site.LV95}, page)
		if err != nil {
			t.Fatal(err)
		}
		list := []string{}
		for _, cell := range cells.Cells {
			if cell.Station == nil || cell.Station.Name != site.Name || cell.Station.LV95 != site.LV95 {
				t.Errorf("%s: got the site %+v", cell.Code, cell.Station)
			}
			list = append(list, fmt.Sprintf("%s %.0f", cell.Code, cell.Distance))
		}
		return list, cells.Total, found
	}

	list, total, found := codes(second, store.Page{Limit: 10})
	wantEqual(t, list, []string{"MANY 1A 10", "MANY 3A 10"})
	wantEqual(t, []any{total, found}, []any{2, true})
	list, total, _ = codes(second, store.Page{Limit: 1, Offset: 1})
	wantEqual(t, list, []string{"MANY 3A 10"})
	wantEqual(t, total, 2)
	list, total, _ = codes(second, store.Page{Limit: 1, Offset: 5})
	wantEqual(t, list, []string{})
	wantEqual(t, total, 2)
	list, _, _ = codes(first, store.Page{Limit: 10})
	wantEqual(t, list, []string{"MANY 2A 1"})

	// A site the latest snapshot no longer shows has no cells; one never
	// shown is not found.
	list, total, found = codes(gone, store.Page{Limit: 10})
	wantEqual(t, []any{list, total, found}, []any{[]string{}, 0, true})
	_, _, found = codes(storetest.Station("Swisscom NONE", 2600000, 1200000), store.Page{Limit: 10})
	wantEqual(t, found, false)
}

// An operator's cells are those of its latest file: the latest state, then
// the latest day received. A late file of an older state is kept, and shows
// nothing.
func TestCellsComeFromEachOperatorsLatestFile(t *testing.T) {
	database, _ := storetest.Open(t)
	ctx := context.Background()
	empty, err := database.SearchCells(ctx, store.CellSearch{Box: switzerland, Page: store.Page{Limit: 10}})
	if err != nil {
		t.Fatal(err)
	}
	wantEqual(t, empty, store.LinkedCells{
		Files: store.LatestCellFiles{"swisscom": nil, "sunrise": nil, "salt": nil},
		Cells: []store.LinkedCell{},
	})

	cell := func(code string) ofcom.Cell { return storetest.Cell(code, 2600000, 1200000) }
	swisscom := ofcom.OperatorSwisscom
	loadWorkbook(t, database, swisscom, "2026-09-01", "2026-09-10", cell("SEPT 1A"))
	october := loadWorkbook(t, database, swisscom, "2026-10-12", "2026-12-04", cell("OCTO 1A"))
	loadWorkbook(t, database, swisscom, "2026-08-01", "2026-12-05", cell("AUGU 1A"))
	sunrise := loadWorkbook(t, database, ofcom.OperatorSunrise, "2026-09-02", "2026-12-04",
		cell("SUNR 1A"), cell("SUNR 2A"))

	latest := func() []string {
		t.Helper()
		found, err := database.SearchCells(ctx, store.CellSearch{Box: switzerland, Page: store.Page{Limit: 10}})
		if err != nil {
			t.Fatal(err)
		}
		list := []string{}
		for _, cell := range found.Cells {
			list = append(list, cell.Source.Name+" "+cell.Code)
		}
		if found.Files["salt"] != nil {
			t.Errorf("got a file for Salt: %+v", found.Files["salt"])
		}
		return list
	}
	wantEqual(t, latest(), []string{
		"antenna-database_sunrise_2026-09-02.xlsx SUNR 1A",
		"antenna-database_sunrise_2026-09-02.xlsx SUNR 2A",
		"antenna-database_swisscom_2026-10-12.xlsx OCTO 1A",
	})

	// A correction: the same state, other content, received later.
	correction, parsed := storetest.Workbook(swisscom, "2026-10-12", "2026-12-06", cell("CORR 1A"))
	corrected := loadCells(t, database, correction, parsed)
	wantEqual(t, latest()[2], "antenna-database_swisscom_2026-10-12.xlsx CORR 1A")

	page, err := database.CellFilePage(ctx, store.Page{Limit: 3, Offset: 1})
	if err != nil {
		t.Fatal(err)
	}
	wantEqual(t, page.Total, 5)
	wantEqual(t, page.Files, []store.CellFile{corrected, october, files(t, database)[2]})
	wantEqual(t, page.Latest, store.LatestCellFiles{"swisscom": &corrected, "sunrise": &sunrise, "salt": nil})
	wantEqual(t, page.Files[2].Name, "antenna-database_swisscom_2026-09-01.xlsx")
	page, err = database.CellFilePage(ctx, store.Page{Limit: 3})
	if err != nil {
		t.Fatal(err)
	}
	wantEqual(t, page.Files[0], sunrise)
	page, err = database.CellFilePage(ctx, store.Page{Limit: 3, Offset: 9})
	if err != nil {
		t.Fatal(err)
	}
	wantEqual(t, []any{len(page.Files), page.Total}, []any{0, 5})
}

func files(t *testing.T, database *store.Store) []store.CellFile {
	t.Helper()
	list, err := database.CellFiles(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return list
}

func TestSearchCells(t *testing.T) {
	database, address := storetest.Open(t)
	load(t, database, storetest.Day1, storetest.Station("Swisscom BERN", 2600000, 1200000))
	at := func(code string, dx float64, change func(*ofcom.Cell)) ofcom.Cell {
		cell := storetest.Cell(code, 2600000+dx, 1200000)
		change(&cell)
		return cell
	}
	same := func(*ofcom.Cell) {}
	loadWorkbook(t, database, ofcom.OperatorSwisscom, "2026-10-12", "2026-12-04",
		at("BERN 1A", 30, same),
		at("BERN 2A", 10, func(c *ofcom.Cell) { c.Band, c.Technology = "3600", storetest.Pointer(ofcom.Technology5G) }),
		at("BERN 3A", 20, func(c *ofcom.Cell) { c.Band, c.Technology = "", nil }),
		at("BERN 4A", 5000, same),
	)
	loadWorkbook(t, database, ofcom.OperatorSunrise, "2026-09-02", "2026-12-04",
		at("ZH001 1", 0, func(c *ofcom.Cell) { c.Kind = ofcom.CellIndoor }),
	)
	ctx := context.Background()
	search := func(search store.CellSearch) ([]string, int) {
		t.Helper()
		if search.Limit == 0 {
			search.Limit = 10
		}
		found, err := database.SearchCells(ctx, search)
		if err != nil {
			t.Fatal(err)
		}
		list := []string{}
		for _, cell := range found.Cells {
			line := cell.Code
			if search.Around != nil {
				line += fmt.Sprintf(" %.0f", cell.FromCenter)
			}
			list = append(list, line)
		}
		return list, found.Total
	}
	published, err := database.Published(ctx)
	if err != nil {
		t.Fatal(err)
	}
	near := &store.Around{Center: published.Stations[0].Position, Radius: 100}

	list, total := search(store.CellSearch{Around: near})
	wantEqual(t, list, []string{"ZH001 1 0", "BERN 2A 10", "BERN 3A 20", "BERN 1A 30"})
	wantEqual(t, total, 4)
	list, total = search(store.CellSearch{Around: near, Page: store.Page{Limit: 2, Offset: 2}})
	wantEqual(t, list, []string{"BERN 3A 20", "BERN 1A 30"})
	wantEqual(t, total, 4)
	list, total = search(store.CellSearch{Around: near, Page: store.Page{Limit: 2, Offset: 8}})
	wantEqual(t, []any{list, total}, []any{[]string{}, 4})

	list, _ = search(store.CellSearch{Box: switzerland, Bands: []ofcom.Band{"3600", "700"}})
	wantEqual(t, list, []string{"BERN 2A"})
	list, _ = search(store.CellSearch{Box: switzerland, Technologies: []ofcom.Technology{ofcom.Technology4G}})
	wantEqual(t, list, []string{"ZH001 1", "BERN 1A", "BERN 4A"})
	list, _ = search(store.CellSearch{Box: switzerland, Kinds: []ofcom.CellKind{ofcom.CellIndoor}})
	wantEqual(t, list, []string{"ZH001 1"})
	list, _ = search(store.CellSearch{Box: switzerland, Operators: []ofcom.Operator{ofcom.OperatorSwisscom}})
	wantEqual(t, list, []string{"BERN 1A", "BERN 2A", "BERN 3A", "BERN 4A"})
	// The box's edges are included; a box may be a point.
	point := testdb.Query(t, address, `SELECT ST_X(position), ST_Y(position) FROM cell WHERE code = 'BERN 4A'`)
	var longitude, latitude float64
	fmt.Sscan(point[0][0], &longitude)
	fmt.Sscan(point[0][1], &latitude)
	list, _ = search(store.CellSearch{Box: &store.Box{West: longitude, South: latitude, East: longitude, North: latitude}})
	wantEqual(t, list, []string{"BERN 4A"})

	if _, err := database.SearchCells(ctx, store.CellSearch{Page: store.Page{Limit: 1}}); err == nil {
		t.Error("a search without an area was accepted")
	}
}
