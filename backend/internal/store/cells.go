package store

import (
	"context"
	"errors"
	"fmt"
	"math"
	"slices"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/mathieumaf/swisscoverage/backend/internal/archive"
	"github.com/mathieumaf/swisscoverage/backend/internal/ofcom"
	"github.com/mathieumaf/swisscoverage/backend/internal/store/query"
)

// The cells of OFCOM's antenna database. Each workbook loaded is kept whole,
// with every cell the parser returned from it, and no periods (decision 46).
// A cell is linked to its site when it is read, between each operator's
// latest file and the latest snapshot (decisions 43 and 44).

// CellOperators returns the operators whose workbooks are asked for, in the
// order they are reported. Every answer that shows cells says, for each of
// them, which file it shows, or that there is none.
func CellOperators() []ofcom.Operator {
	return []ofcom.Operator{ofcom.OperatorSwisscom, ofcom.OperatorSunrise, ofcom.OperatorSalt}
}

// CellSource names the file a cell comes from.
type CellSource struct {
	Operator ofcom.Operator
	// Name is the file's name in the archive.
	Name string
	// State is the day of the state of the data, and Received the day the
	// file arrived, each at midnight UTC.
	State, Received time.Time
}

// CellFile is one operator's workbook, as the database records it.
type CellFile struct {
	CellSource
	// SHA256 is the checksum of the archived file, and OriginalSHA256 that of
	// the file as OFCOM sent it, in hexadecimal.
	SHA256, OriginalSHA256 string
	// Rows counts the rows below the header that hold a value, and Cells
	// those the parser returned. The others were left out for their position.
	Rows, Cells int
}

// LatestCellFiles is each operator's latest file: the latest state, then the
// latest day received. It holds every operator of CellOperators, with nil for
// one without a file.
type LatestCellFiles map[ofcom.Operator]*CellFile

// ErrFileAlreadyLoaded is returned by LoadCellFile for a file the database
// already holds: the same operator and state, and the checksum of the
// archived file or of the original.
var ErrFileAlreadyLoaded = errors.New("the file is already loaded")

// LoadCellFile records an operator's workbook, as the archive's index lists
// it, and every cell the parser returned from it, in one transaction:
// readers see the file whole, or not at all. What is recorded is never
// changed afterwards (decision 19). Which files to load, and in which order,
// is the import's to decide (decision 45); this refuses a file that cannot be
// what the index and the parser say:
//
//   - a file already loaded, with ErrFileAlreadyLoaded;
//   - a file with a checksum loaded under another operator or state, or of
//     the same operator, state and day received as one loaded;
//   - a line of the index that is not a workbook, or whose state is after
//     the day it was received;
//   - parsed rows that are not as many as the index says;
//   - a cell whose column G names another operator than the file's.
func (s *Store) LoadCellFile(
	ctx context.Context, file archive.DeliveryFile, parsed ofcom.AntennaDatabase,
) (CellFile, error) {
	if file.Content != archive.ContentCells {
		return CellFile{}, fmt.Errorf("%s holds %q, not cells", file.File, file.Content)
	}
	state, received := day(file.State), day(file.Received)
	if state.After(received) {
		return CellFile{}, fmt.Errorf("%s describes %s, after the day it was received, %s",
			file.File, formatDay(state), formatDay(received))
	}
	if parsed.Rows != file.Rows {
		return CellFile{}, fmt.Errorf("%s: the parser read %d rows, and the index says %d",
			file.File, parsed.Rows, file.Rows)
	}
	loaded := CellFile{
		CellSource: CellSource{
			Operator: ofcom.Operator(file.Operator),
			Name:     file.File,
			State:    state,
			Received: received,
		},
		SHA256:         file.SHA256,
		OriginalSHA256: file.Original.SHA256,
		Rows:           parsed.Rows,
		Cells:          len(parsed.Cells),
	}
	for _, cell := range parsed.Cells {
		if cell.Operator != nil && *cell.Operator != loaded.Operator {
			return CellFile{}, fmt.Errorf("%s: row %d names the operator %s, not %s",
				file.File, cell.Row, *cell.Operator, loaded.Operator)
		}
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return CellFile{}, fmt.Errorf("starting the import: %w", err)
	}
	defer tx.Rollback(context.WithoutCancel(ctx))
	queries := query.New(tx)

	if err := queries.LockImport(ctx); err != nil {
		return CellFile{}, fmt.Errorf("waiting for another import: %w", err)
	}
	known, err := queries.FindCellFiles(ctx, query.FindCellFilesParams{
		Sha256: loaded.SHA256, OriginalSha256: loaded.OriginalSHA256,
		Operator: string(loaded.Operator), StateDate: pgDay(loaded.State), Received: pgDay(loaded.Received),
	})
	if err != nil {
		return CellFile{}, fmt.Errorf("looking for the file among those loaded: %w", err)
	}
	// The same file is settled first (decision 45): a file of its operator
	// and state that shares a checksum with it, received on whichever day.
	// A checksum under another operator or state, or a second such file, is
	// a conflict; so is another file on its day, unless it is loaded already.
	conflict := func(row query.FindCellFilesRow) error {
		return fmt.Errorf("%s (SHA-256 %s, sent as %s) conflicts with "+
			"%s (SHA-256 %s, sent as %s), loaded for %s as of %s, received %s: the index must keep one of them",
			loaded.Name, loaded.SHA256, loaded.OriginalSHA256,
			row.Name, row.Sha256, row.OriginalSha256, row.Operator,
			formatDay(row.StateDate.Time), formatDay(row.Received.Time))
	}
	var same, sameDay []query.FindCellFilesRow
	for _, row := range known {
		checksums := []string{row.Sha256, row.OriginalSha256}
		shares := slices.Contains(checksums, loaded.SHA256) || slices.Contains(checksums, loaded.OriginalSHA256)
		ours := ofcom.Operator(row.Operator) == loaded.Operator && row.StateDate.Time.Equal(loaded.State)
		switch {
		case shares && ours:
			same = append(same, row)
		case shares:
			return CellFile{}, conflict(row)
		default:
			sameDay = append(sameDay, row)
		}
	}
	switch {
	case len(same) > 1:
		return CellFile{}, conflict(same[1])
	case len(same) == 1:
		return CellFile{}, ErrFileAlreadyLoaded
	case len(sameDay) > 0:
		return CellFile{}, conflict(sameDay[0])
	}

	fileID, err := queries.InsertCellFile(ctx, query.InsertCellFileParams{
		Operator:       string(loaded.Operator),
		StateDate:      pgDay(loaded.State),
		Received:       pgDay(loaded.Received),
		Name:           loaded.Name,
		Sha256:         loaded.SHA256,
		OriginalSha256: loaded.OriginalSHA256,
		Rows:           int32(loaded.Rows),
		Cells:          int32(loaded.Cells),
	})
	if err != nil {
		return CellFile{}, fmt.Errorf("recording the file: %w", err)
	}

	rows := make([]query.CopyCellsParams, 0, len(parsed.Cells))
	for _, cell := range parsed.Cells {
		row, err := cellRow(fileID, cell)
		if err != nil {
			return CellFile{}, fmt.Errorf("%s: %w", file.File, err)
		}
		rows = append(rows, row)
	}
	if _, err := queries.CopyCells(ctx, rows); err != nil {
		return CellFile{}, fmt.Errorf("copying the cells: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return CellFile{}, fmt.Errorf("saving the file: %w", err)
	}
	return loaded, nil
}

// CellFiles returns every file loaded, by operator, then state and day
// received.
func (s *Store) CellFiles(ctx context.Context) ([]CellFile, error) {
	rows, err := query.New(s.pool).ListCellFiles(ctx)
	if err != nil {
		return nil, fmt.Errorf("listing the files of cells: %w", err)
	}
	files := make([]CellFile, 0, len(rows))
	for _, row := range rows {
		files = append(files, cellFile(row.Operator, row.Name, row.StateDate, row.Received,
			row.Sha256, row.OriginalSha256, row.Rows, row.Cells))
	}
	return files, nil
}

// cellRow turns one of the parser's cells into a row to copy.
func cellRow(fileID int64, cell ofcom.Cell) (query.CopyCellsParams, error) {
	// The header is row 1.
	if cell.Row < 2 || cell.Row > math.MaxInt32 {
		return query.CopyCellsParams{}, fmt.Errorf("unexpected row %d", cell.Row)
	}
	row := query.CopyCellsParams{
		FileID:                 fileID,
		SheetRow:               int32(cell.Row),
		Address:                cell.Address,
		Note:                   cell.Note,
		Code:                   cell.Code,
		StationCode:            cell.Station,
		CellCode:               cell.Cell,
		Unit:                   pgInt(cell.Unit),
		Standard:               pgInt(cell.Standard),
		Technology:             pgText(cell.Technology),
		Operator:               pgText(cell.Operator),
		FrequencyKhz:           pgInt(cell.FrequencyKHz),
		Band:                   pgText(nonEmpty(cell.Band)),
		East:                   cell.LV95.East,
		North:                  cell.LV95.North,
		Azimuth:                pgFloat(cell.Azimuth),
		HorizontalDiagram:      cell.HorizontalDiagram,
		VerticalDiagram:        cell.VerticalDiagram,
		Height:                 pgFloat(cell.Height),
		Altitude:               pgFloat(cell.Altitude),
		Canton:                 cell.Canton,
		Adaptive:               pgBool(cell.Adaptive),
		PowerLock:              pgBool(cell.PowerLock),
		SubArrays:              pgInt(cell.SubArrays),
		Pci:                    pgInt(cell.PCI),
		InstallationLimitValue: pgFloat(cell.InstallationLimitValue),
		DataSheetExemption:     pgText(cell.DataSheetExemption),
		Kind:                   string(cell.Kind),
	}
	dates := []struct {
		value, what string
		into        *pgtype.Date
	}{
		{cell.Commissioned, "commissioning date", &row.Commissioned},
		{cell.StartOfOperation, "start of operation", &row.StartOfOperation},
		{cell.DataSheetDate, "date of the site data sheet", &row.DataSheetDate},
	}
	for _, date := range dates {
		if date.value == "" {
			continue
		}
		parsed, err := time.Parse(time.DateOnly, date.value)
		if err != nil {
			return query.CopyCellsParams{}, fmt.Errorf("row %d: the %s %q is not a date", cell.Row, date.what, date.value)
		}
		*date.into = pgDay(parsed)
	}
	return row, nil
}

// NoSite says why a cell has no site (decision 43), checked in this order.
type NoSite string

const (
	// NoSiteEmptyCode: column C gives no station code.
	NoSiteEmptyCode NoSite = "empty_code"
	// NoSiteUnknownCode: no site of the latest snapshot has the cell's
	// operator and code.
	NoSiteUnknownCode NoSite = "unknown_code"
	// NoSiteTooFar: the nearest of them is more than 100 m away.
	NoSiteTooFar NoSite = "too_far"
	// NoSiteTie: two of them are equally near.
	NoSiteTie NoSite = "tie"
)

// NoSiteReasons returns every reason a cell may have no site, in the order
// they are checked.
func NoSiteReasons() []NoSite {
	return []NoSite{NoSiteEmptyCode, NoSiteUnknownCode, NoSiteTooFar, NoSiteTie}
}

// StoredCell is a cell of a file loaded, as the parser returned it, with its
// position in WGS84. Its source and its row name it.
type StoredCell struct {
	Source CellSource
	ofcom.Cell
	Position WGS84
}

// LinkedCell is a cell of an operator's latest file, with its site among
// those of the latest snapshot.
type LinkedCell struct {
	StoredCell
	// Station is the cell's site. It is nil when the cell has none, and
	// NoSite then says why.
	Station *Site
	NoSite  NoSite
	// Distance is between the cell and Station, in metres on the LV95 grid,
	// and zero without a station.
	Distance float64
	// FromCenter is in metres, from the point of a search around a point,
	// on the ellipsoid. It is zero otherwise.
	FromCenter float64
}

// LinkedCells is a page of cells linked to their sites.
type LinkedCells struct {
	// Snapshot is the one whose sites the cells were linked to, the latest.
	// It is nil before the first import, when no cell has a site.
	Snapshot *Snapshot
	// Files is each operator's latest file, whose cells these are.
	Files LatestCellFiles
	// Cells is by operator, then row in their file, or nearest first around
	// a point.
	Cells []LinkedCell
	// Total counts every cell on every page.
	Total int
}

// CellSearch says which cells of the operators' latest files to return, by
// their own position. Exactly one of Box and Around is set. A filter left
// empty matches every cell; a cell without a band or a technology matches
// only a filter left empty. Operators filters by the file's operator.
type CellSearch struct {
	Box          *Box
	Around       *Around
	Operators    []ofcom.Operator
	Bands        []ofcom.Band
	Technologies []ofcom.Technology
	Kinds        []ofcom.CellKind
	Page
}

// CellFilePage is a page of the files loaded.
type CellFilePage struct {
	// Files is by operator, then the latest state and day received first.
	Files []CellFile
	// Total counts every file loaded.
	Total int
	// Latest is each operator's latest file.
	Latest LatestCellFiles
}

// StationCells returns a page of the cells whose site, as decision 43 finds
// it, is the site of the given label and position, by row in their file. It
// returns false when no snapshot ever showed that site, and no cells when
// the latest snapshot no longer shows it.
func (s *Store) StationCells(ctx context.Context, site Site, page Page) (LinkedCells, bool, error) {
	var result LinkedCells
	found := false
	err := s.read(ctx, func(queries *query.Queries) error {
		var err error
		if result.Snapshot, err = latestSnapshot(ctx, queries); err != nil {
			return err
		}
		if result.Files, err = latestCellFiles(ctx, queries); err != nil {
			return err
		}
		result.Cells = []LinkedCell{}
		rows, err := queries.GetStation(ctx, query.GetStationParams{
			Name: site.Name, East: site.LV95.East, North: site.LV95.North,
		})
		if err != nil {
			return fmt.Errorf("reading the site: %w", err)
		}
		if len(rows) == 0 {
			return nil
		}
		found = true
		station := rows[0]
		if !station.Published {
			return nil
		}
		linked := Site{Name: station.Name, LV95: ofcom.LV95{East: station.East, North: station.North}}
		result.Cells, result.Total, err = paged(page, func(page Page) ([]LinkedCell, int, error) {
			cells, err := queries.ListStationCells(ctx, query.ListStationCellsParams{
				Operator: station.Operator, Code: station.Code, StationID: station.ID,
				RowLimit: int32(page.Limit), RowOffset: int32(page.Offset),
			})
			if err != nil {
				return nil, 0, fmt.Errorf("reading the cells of the site: %w", err)
			}
			list := make([]LinkedCell, 0, len(cells))
			total := 0
			for _, row := range cells {
				total = int(row.Total)
				list = append(list, LinkedCell{
					StoredCell: storedCell(row.CurrentCell),
					Station:    &linked,
					Distance:   row.Distance,
				})
			}
			return list, total, nil
		})
		return err
	})
	return result, found, err
}

// SearchCells returns a page of the cells of the operators' latest files that
// match search, each with its site or why it has none.
func (s *Store) SearchCells(ctx context.Context, search CellSearch) (LinkedCells, error) {
	if (search.Box == nil) == (search.Around == nil) {
		return LinkedCells{}, fmt.Errorf("a search needs a rectangle or a circle, and not both")
	}
	var result LinkedCells
	err := s.read(ctx, func(queries *query.Queries) error {
		var err error
		if result.Snapshot, err = latestSnapshot(ctx, queries); err != nil {
			return err
		}
		if result.Files, err = latestCellFiles(ctx, queries); err != nil {
			return err
		}
		result.Cells, result.Total, err = paged(search.Page, func(page Page) ([]LinkedCell, int, error) {
			return searchCellsPage(ctx, queries, search, page)
		})
		return err
	})
	return result, err
}

// CellFilePage returns a page of the files loaded, by operator, then the
// latest state and day received first, and each operator's latest file.
func (s *Store) CellFilePage(ctx context.Context, page Page) (CellFilePage, error) {
	var result CellFilePage
	err := s.read(ctx, func(queries *query.Queries) error {
		var err error
		if result.Latest, err = latestCellFiles(ctx, queries); err != nil {
			return err
		}
		result.Files, result.Total, err = paged(page, func(page Page) ([]CellFile, int, error) {
			rows, err := queries.ListCellFilesPage(ctx, query.ListCellFilesPageParams{
				RowLimit: int32(page.Limit), RowOffset: int32(page.Offset),
			})
			if err != nil {
				return nil, 0, fmt.Errorf("listing the files of cells: %w", err)
			}
			files := make([]CellFile, 0, len(rows))
			total := 0
			for _, row := range rows {
				total = int(row.Total)
				files = append(files, cellFile(row.Operator, row.Name, row.StateDate, row.Received,
					row.Sha256, row.OriginalSha256, row.Rows, row.Cells))
			}
			return files, total, nil
		})
		return err
	})
	return result, err
}

// CellCounts says how many cells each operator's latest file holds.
type CellCounts struct {
	// Latest is each operator's latest file, which gives its number of cells.
	Latest LatestCellFiles
	// Technologies may have no entry for an operator without a file, nor for a
	// technology without a cell. A cell that states no technology is in none.
	Technologies map[ofcom.Operator]map[ofcom.Technology]int
}

// CellCounts returns how many cells each operator's latest file holds, by
// technology.
func (s *Store) CellCounts(ctx context.Context) (CellCounts, error) {
	result := CellCounts{Technologies: map[ofcom.Operator]map[ofcom.Technology]int{}}
	err := s.read(ctx, func(queries *query.Queries) error {
		var err error
		if result.Latest, err = latestCellFiles(ctx, queries); err != nil {
			return err
		}
		rows, err := queries.CountCurrentCells(ctx)
		if err != nil {
			return fmt.Errorf("counting the cells of each operator: %w", err)
		}
		for _, row := range rows {
			operator := ofcom.Operator(row.FileOperator)
			if result.Technologies[operator] == nil {
				result.Technologies[operator] = map[ofcom.Technology]int{}
			}
			result.Technologies[operator][ofcom.Technology(row.Technology)] = int(row.Cells)
		}
		return nil
	})
	return result, err
}

// CellSources is what the cells of the latest files are read from: the same
// sources give the same cells, linked to the same sites.
type CellSources struct {
	// Snapshot is the one whose sites the cells are linked to, the latest. It
	// is nil before the first import.
	Snapshot *Snapshot
	// Files is each operator's latest file.
	Files LatestCellFiles
}

// CellSources returns the latest snapshot and each operator's latest file.
func (s *Store) CellSources(ctx context.Context) (CellSources, error) {
	var result CellSources
	err := s.read(ctx, func(queries *query.Queries) error {
		var err error
		result, err = cellSources(ctx, queries)
		return err
	})
	return result, err
}

// How many cells EachCell reads at once: about 1 MB, and at most about 20 MB
// at the 7,000 characters the parser keeps of a cell.
const cellBatch = 1000

// EachCell calls begin with the sources of the cells, then visit with every
// cell of the operators' latest files, each with its site or why it has none:
// in the order of CellOperators, then by row. It holds a batch of cells at a
// time, and one connection until it returns, so neither function may wait for
// a client. It stops at the first error either returns.
func (s *Store) EachCell(
	ctx context.Context, begin func(CellSources) error, visit func(LinkedCell) error,
) error {
	return s.read(ctx, func(queries *query.Queries) error {
		sources, err := cellSources(ctx, queries)
		if err != nil {
			return err
		}
		if err := begin(sources); err != nil {
			return err
		}
		for _, operator := range CellOperators() {
			if err := eachCellOf(ctx, queries, operator, visit); err != nil {
				return err
			}
		}
		return nil
	})
}

// eachCellOf calls visit with every cell of an operator's latest file.
func eachCellOf(
	ctx context.Context, queries *query.Queries, operator ofcom.Operator, visit func(LinkedCell) error,
) error {
	type place struct {
		code        string
		east, north float64
	}
	found, err := queries.ListCurrentCellSites(ctx, string(operator))
	if err != nil {
		return fmt.Errorf("finding the sites of the cells of %s: %w", operator, err)
	}
	sites := make(map[place]query.ListCurrentCellSitesRow, len(found))
	for _, site := range found {
		sites[place{site.StationCode, site.East, site.North}] = site
	}
	// The header is row 1.
	after := int32(1)
	for {
		rows, err := queries.ListCurrentCells(ctx, query.ListCurrentCellsParams{
			Operator: string(operator), After: after, RowLimit: cellBatch,
		})
		if err != nil {
			return fmt.Errorf("reading the cells of %s after row %d: %w", operator, after, err)
		}
		for _, row := range rows {
			cell := row.CurrentCell
			after = cell.SheetRow
			// Read in the same transaction as the cells: each has its own.
			site, ok := sites[place{cell.StationCode, cell.East, cell.North}]
			if !ok {
				return fmt.Errorf("%s: no answer for the site of row %d", cell.FileName, cell.SheetRow)
			}
			if err := visit(linkedCell(cell,
				site.StationName, site.StationEast, site.StationNorth, site.Distance, site.NoSite)); err != nil {
				return err
			}
		}
		if len(rows) < cellBatch {
			return nil
		}
	}
}

func cellSources(ctx context.Context, queries *query.Queries) (CellSources, error) {
	var sources CellSources
	var err error
	if sources.Snapshot, err = latestSnapshot(ctx, queries); err != nil {
		return CellSources{}, err
	}
	sources.Files, err = latestCellFiles(ctx, queries)
	return sources, err
}

func latestCellFiles(ctx context.Context, queries *query.Queries) (LatestCellFiles, error) {
	rows, err := queries.LatestCellFiles(ctx)
	if err != nil {
		return nil, fmt.Errorf("reading the latest files of cells: %w", err)
	}
	latest := LatestCellFiles{}
	for _, operator := range CellOperators() {
		latest[operator] = nil
	}
	for _, row := range rows {
		file := cellFile(row.Operator, row.Name, row.StateDate, row.Received,
			row.Sha256, row.OriginalSha256, row.Rows, row.Cells)
		latest[file.Operator] = &file
	}
	return latest, nil
}

// searchCellsPage reads one page of a search of cells.
func searchCellsPage(ctx context.Context, queries *query.Queries, search CellSearch, page Page) (
	[]LinkedCell, int, error,
) {
	operators := texts(search.Operators)
	bands := texts(search.Bands)
	technologies := texts(search.Technologies)
	kinds := texts(search.Kinds)
	cells := []LinkedCell{}
	total := 0
	var err error
	if search.Box != nil {
		var rows []query.SearchCellsInBoxRow
		rows, err = queries.SearchCellsInBox(ctx, query.SearchCellsInBoxParams{
			West: search.Box.West, South: search.Box.South,
			East: search.Box.East, North: search.Box.North,
			Operators: operators, Bands: bands, Technologies: technologies, Kinds: kinds,
			RowLimit: int32(page.Limit), RowOffset: int32(page.Offset),
		})
		for _, row := range rows {
			total = int(row.Total)
			cells = append(cells, linkedCell(row.CurrentCell,
				row.StationName, row.StationEast, row.StationNorth, row.Distance, row.NoSite))
		}
	} else {
		var rows []query.SearchCellsAroundRow
		rows, err = queries.SearchCellsAround(ctx, query.SearchCellsAroundParams{
			Latitude: search.Around.Center.Latitude, Longitude: search.Around.Center.Longitude,
			Radius:    search.Around.Radius,
			Operators: operators, Bands: bands, Technologies: technologies, Kinds: kinds,
			RowLimit: int32(page.Limit), RowOffset: int32(page.Offset),
		})
		for _, row := range rows {
			total = int(row.Total)
			cell := linkedCell(row.CurrentCell,
				row.StationName, row.StationEast, row.StationNorth, row.Distance, row.NoSite)
			cell.FromCenter = row.FromCenter
			cells = append(cells, cell)
		}
	}
	if err != nil {
		return nil, 0, fmt.Errorf("searching the cells: %w", err)
	}
	return cells, total, nil
}

// linkedCell returns a cell with what cell_site found: a site, or why there
// is none.
func linkedCell(
	cc query.CurrentCell, stationName string, stationEast, stationNorth, distance float64, noSite string,
) LinkedCell {
	cell := LinkedCell{StoredCell: storedCell(cc), NoSite: NoSite(noSite)}
	if noSite == "" {
		cell.Station = &Site{Name: stationName, LV95: ofcom.LV95{East: stationEast, North: stationNorth}}
		cell.Distance = distance
	}
	return cell
}

// storedCell returns a cell as the current_cell view gives it.
func storedCell(cc query.CurrentCell) StoredCell {
	cell := StoredCell{
		Source: CellSource{
			Operator: ofcom.Operator(cc.FileOperator),
			Name:     cc.FileName,
			State:    cc.StateDate.Time.UTC(),
			Received: cc.Received.Time.UTC(),
		},
		Cell: ofcom.Cell{
			Row:                    int(cc.SheetRow),
			Address:                cc.Address,
			Note:                   cc.Note,
			Code:                   cc.Code,
			Station:                cc.StationCode,
			Cell:                   cc.CellCode,
			Unit:                   fromInt[int](cc.Unit),
			Standard:               fromInt[int](cc.Standard),
			Technology:             fromText[ofcom.Technology](cc.Technology),
			Operator:               fromText[ofcom.Operator](cc.Operator),
			FrequencyKHz:           fromInt[int64](cc.FrequencyKhz),
			LV95:                   ofcom.LV95{East: cc.East, North: cc.North},
			Azimuth:                fromFloat(cc.Azimuth),
			HorizontalDiagram:      cc.HorizontalDiagram,
			VerticalDiagram:        cc.VerticalDiagram,
			Height:                 fromFloat(cc.Height),
			Altitude:               fromFloat(cc.Altitude),
			Canton:                 cc.Canton,
			Commissioned:           fromDay(cc.Commissioned),
			Adaptive:               fromBool(cc.Adaptive),
			PowerLock:              fromBool(cc.PowerLock),
			SubArrays:              fromInt[int](cc.SubArrays),
			PCI:                    fromInt[int](cc.Pci),
			StartOfOperation:       fromDay(cc.StartOfOperation),
			InstallationLimitValue: fromFloat(cc.InstallationLimitValue),
			DataSheetDate:          fromDay(cc.DataSheetDate),
			DataSheetExemption:     fromText[ofcom.DataSheetExemption](cc.DataSheetExemption),
			Kind:                   ofcom.CellKind(cc.Kind),
		},
		Position: WGS84{Latitude: cc.Latitude, Longitude: cc.Longitude},
	}
	if cc.Band.Valid {
		cell.Band = ofcom.Band(cc.Band.String)
	}
	return cell
}

func cellFile(
	operator, name string, state, received pgtype.Date, sha256, originalSHA256 string, rows, cells int32,
) CellFile {
	return CellFile{
		CellSource: CellSource{
			Operator: ofcom.Operator(operator),
			Name:     name,
			State:    state.Time.UTC(),
			Received: received.Time.UTC(),
		},
		SHA256:         sha256,
		OriginalSHA256: originalSHA256,
		Rows:           int(rows),
		Cells:          int(cells),
	}
}

// day returns the day of t, at midnight UTC.
func day(t time.Time) time.Time {
	year, month, date := t.UTC().Date()
	return time.Date(year, month, date, 0, 0, 0, 0, time.UTC)
}

func formatDay(t time.Time) string { return t.UTC().Format(time.DateOnly) }

func pgDay(t time.Time) pgtype.Date { return pgtype.Date{Time: day(t), Valid: true} }

func fromDay(d pgtype.Date) string {
	if !d.Valid {
		return ""
	}
	return d.Time.Format(time.DateOnly)
}

func pgInt[T int | int64](value *T) pgtype.Int8 {
	if value == nil {
		return pgtype.Int8{}
	}
	return pgtype.Int8{Int64: int64(*value), Valid: true}
}

func fromInt[T int | int64](value pgtype.Int8) *T {
	if !value.Valid {
		return nil
	}
	result := T(value.Int64)
	return &result
}

func pgText[T ~string](value *T) pgtype.Text {
	if value == nil {
		return pgtype.Text{}
	}
	return pgtype.Text{String: string(*value), Valid: true}
}

func fromText[T ~string](value pgtype.Text) *T {
	if !value.Valid {
		return nil
	}
	result := T(value.String)
	return &result
}

func nonEmpty[T ~string](value T) *T {
	if value == "" {
		return nil
	}
	return &value
}

func pgFloat(value *float64) pgtype.Float8 {
	if value == nil {
		return pgtype.Float8{}
	}
	return pgtype.Float8{Float64: *value, Valid: true}
}

func fromFloat(value pgtype.Float8) *float64 {
	if !value.Valid {
		return nil
	}
	return &value.Float64
}

func pgBool(value *bool) pgtype.Bool {
	if value == nil {
		return pgtype.Bool{}
	}
	return pgtype.Bool{Bool: *value, Valid: true}
}

func fromBool(value pgtype.Bool) *bool {
	if !value.Valid {
		return nil
	}
	return &value.Bool
}
