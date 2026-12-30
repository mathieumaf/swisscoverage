package api

import (
	"context"
	"math"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/mathieumaf/swisscoverage/backend/internal/ofcom"
	"github.com/mathieumaf/swisscoverage/backend/internal/store"
)

// The cells of OFCOM's antenna database (decision 47): a station's cells, the
// cells in an area, and the files they come from. Each operator's cells are
// those of its latest file, linked to the sites of the latest snapshot when
// they are read (decisions 43 and 44).

// CellAttribution is the credit for the antenna database, which the project
// obtains under the Freedom of Information Act (docs/data-sources.md). Every
// response that shows cells or their files carries it.
const CellAttribution = "Source: Federal Office of Communications OFCOM, antenna database, " +
	"obtained under the Freedom of Information Act"

// LinkedCellAttribution is the credit for cells shown with their stations
// where only one text fits: the antenna database for the cells, and the
// public file for the stations.
const LinkedCellAttribution = CellAttribution + "; stations: " + Attribution

func registerCells(humaAPI huma.API, h handlers) {
	huma.Register(humaAPI, huma.Operation{
		OperationID: "list-station-cells",
		Method:      http.MethodGet,
		Path:        "/v1/stations/{id}/cells",
		Summary:     "A station's cells",
		Description: "The cells of the operators' latest files whose station this is, by row in their " +
			"file. A cell finds its station by the code before the space in column C, among the sites " +
			"of the latest snapshot: the nearest of that operator and code, within 100 m on the LV95 " +
			"grid. A station the latest snapshot no longer shows has none. `latestFiles` says which " +
			"file each operator's cells come from, or that it has none: a station without cells may " +
			"be one whose operator's file is missing.",
		Tags:   []string{"Cells"},
		Errors: []int{http.StatusNotFound, http.StatusUnprocessableEntity, http.StatusServiceUnavailable},
	}, h.listStationCells)

	huma.Register(humaAPI, huma.Operation{
		OperationID: "search-cells",
		Method:      http.MethodGet,
		Path:        "/v1/cells/search",
		Summary:     "Cells in a rectangle or around a point",
		Description: "The cells of the operators' latest files whose own position is inside a " +
			"rectangle, given by `bbox`, or within `radius` metres of a point, given by `lat` and " +
			"`lon`. Exactly one of the two is required. Each filter accepts several values, separated " +
			"by commas, and keeps the cells that have one of them; filters combine with each other, " +
			"and a cell without a band or a technology matches only when that filter is left out. " +
			"Results are ordered by the operator's name, then row in their file, or nearest first " +
			"around a point. Each cell gives its station among the sites of the latest snapshot, or " +
			"why it has none.",
		Tags:   []string{"Cells"},
		Errors: []int{http.StatusUnprocessableEntity, http.StatusServiceUnavailable},
	}, h.searchCells)

	huma.Register(humaAPI, huma.Operation{
		OperationID: "list-cell-files",
		Method:      http.MethodGet,
		Path:        "/v1/cells/files",
		Summary:     "The files of cells",
		Description: "The files of OFCOM's antenna database that were loaded, one per operator and " +
			"delivery, by the operator's name, then the latest state first. An operator's cells are those of " +
			"its latest file: the latest state, then the latest day received.",
		Tags:   []string{"Cells"},
		Errors: []int{http.StatusUnprocessableEntity, http.StatusServiceUnavailable},
	}, h.listCellFiles)
}

// The vocabulary of the cells.

// CellOperator is an operator whose files of cells are asked for.
type CellOperator ofcom.Operator

// Band is a frequency band.
type Band ofcom.Band

// CellKind is the type of station a cell belongs to.
type CellKind ofcom.CellKind

// DataSheetExemption says why a cell's site needs no site data sheet.
type DataSheetExemption ofcom.DataSheetExemption

// NoStation says why a cell has no station.
type NoStation store.NoSite

func (CellOperator) Schema(huma.Registry) *huma.Schema {
	return enumSchema("Swisscom, Sunrise or Salt: the operators whose files of OFCOM's antenna "+
		"database the project requests.",
		store.CellOperators())
}

func (Band) Schema(huma.Registry) *huma.Schema {
	return enumSchema("A frequency band, named after its frequency in MHz as Swiss regulation "+
		"names it.", ofcom.Bands())
}

func (CellKind) Schema(huma.Registry) *huma.Schema {
	return enumSchema("The type of station the cell belongs to, as column AA gives it: outdoor "+
		"above 6 W ERP, outdoor up to 6 W ERP, indoor, in a tunnel, temporary, a femtocell, or not "+
		"given.", ofcom.CellKinds())
}

func (DataSheetExemption) Schema(huma.Registry) *huma.Schema {
	return enumSchema("Column Z, when it says that no site data sheet is required, in place of a "+
		"date: why. `low_power`, a site of at most 6 W ERP; `tunnel`, a site in a tunnel; "+
		"`temporary`, a temporary station. Null otherwise.",
		ofcom.DataSheetExemptions())
}

func (NoStation) Schema(huma.Registry) *huma.Schema {
	return enumSchema("Why the cell has no station, null when it has one. Checked in this order: "+
		"`empty_code`, column C "+
		"gives no station code; `unknown_code`, no site of the latest snapshot has the cell's "+
		"operator and code; `too_far`, the nearest of them is more than 100 m away; `tie`, two of "+
		"them are equally near.", store.NoSiteReasons())
}

// The types of the responses.

// CellSource is the file a cell comes from.
type CellSource struct {
	Operator CellOperator `json:"operator" doc:"The operator whose file it is."`
	Name     string       `json:"name" doc:"The file's name in the project's archive."`
	State    string       `json:"state" format:"date" doc:"The day of the state of the data the file describes."`
	Received string       `json:"received" format:"date" doc:"The day the file was received from OFCOM."`
}

// CellFile is one operator's file, as it was loaded.
type CellFile struct {
	CellSource
	Rows   int    `json:"rows" minimum:"0" doc:"The rows of the sheet below the header that hold a value."`
	Cells  int    `json:"cells" minimum:"0" doc:"The rows read as cells. The others were left out, for a position missing or far from Switzerland."`
	SHA256 string `json:"sha256" pattern:"^[0-9a-f]{64}$" doc:"The SHA-256 of the archived file, in hexadecimal."`
}

// LatestCellFile is an operator's latest file, or null without one.
type LatestCellFile struct {
	_ struct{} `nullable:"true"`
	CellFile
}

// OperatorFile is the file an operator's cells come from.
type OperatorFile struct {
	Operator CellOperator    `json:"operator"`
	File     *LatestCellFile `json:"file" doc:"The operator's latest file, whose cells are shown. Null when none is loaded: the operator's cells are missing from every answer."`
}

// Cell is one row of an operator's file, as the parser reads it: a value left
// blank, or one the parser does not recognise, is empty or null.
type Cell struct {
	File                   CellSource          `json:"file" doc:"The file the cell comes from. Its file and row identify the cell: OFCOM gives it no identifier."`
	Row                    int                 `json:"row" minimum:"2" doc:"The cell's row in the file's sheet, the header being row 1."`
	Address                string              `json:"address" doc:"Column A: the place, without postcode, and the address."`
	Note                   string              `json:"note" doc:"Column B: a free note on the site, such as \"Macrocell\"."`
	Code                   string              `json:"code" doc:"Column C as written, such as \"HOSO 8P\": the station code, a space, then the cell."`
	StationCode            string              `json:"stationCode" doc:"The code before the space, which finds the cell's station. All of it when it has no space."`
	CellCode               string              `json:"cellCode" doc:"The code after the space."`
	Unit                   *int                `json:"unit" nullable:"true" doc:"Column D: the sequence number of the transmitting hardware."`
	Standard               *int                `json:"standard" nullable:"true" doc:"Column E: a number that goes with a band or a group of bands. It is not a channel number."`
	Technology             *Technology         `json:"technology" nullable:"true" doc:"Column F."`
	Operator               *Operator           `json:"operator" nullable:"true" doc:"Column G: the operator the row names. Null when it is blank or not recognised; the file's operator is in file."`
	FrequencyKHz           *int64              `json:"frequencyKHz" nullable:"true" doc:"Column H: the transmission frequency, in kHz."`
	Band                   *Band               `json:"band" nullable:"true" doc:"The band of the frequency. Null when the frequency is in none."`
	LV95                   LV95                `json:"lv95" doc:"Columns I and J: the cell's own position."`
	Position               Position            `json:"position" doc:"The same position in WGS84, computed with the rigorous transformation, to 7 decimals."`
	Azimuth                *float64            `json:"azimuth" nullable:"true" doc:"Column L: the main direction, in degrees."`
	HorizontalDiagram      string              `json:"horizontalDiagram" doc:"Column M: the code of the antenna's normalised horizontal diagram."`
	VerticalDiagram        string              `json:"verticalDiagram" doc:"Column N: the code of the antenna's normalised vertical diagram."`
	Height                 *float64            `json:"height" nullable:"true" doc:"Column O: the height of the antenna above ground, in metres, as written."`
	Altitude               *float64            `json:"altitude" nullable:"true" doc:"Column P: the altitude of the site, in metres."`
	Canton                 string              `json:"canton" doc:"Column Q: two letters, or FL, D or AUT for Liechtenstein, Germany or Austria. Empty when blank or another value."`
	Commissioned           *string             `json:"commissioned" nullable:"true" format:"date" doc:"Column R: the day the cell went into service."`
	Adaptive               *bool               `json:"adaptive" nullable:"true" doc:"Column S: whether the antenna is adaptive."`
	PowerLock              *bool               `json:"powerLock" nullable:"true" doc:"Column T: whether the power is locked."`
	SubArrays              *int                `json:"subArrays" nullable:"true" doc:"Column U: the number of sub-arrays the antenna uses."`
	PCI                    *int                `json:"pci" nullable:"true" doc:"Column V: the physical cell identity (4G and 5G)."`
	StartOfOperation       *string             `json:"startOfOperation" nullable:"true" format:"date" doc:"Column X: the start of operation according to the site data sheet."`
	InstallationLimitValue *float64            `json:"installationLimitValue" nullable:"true" doc:"Column Y: the installation limit value, in V/m."`
	DataSheetDate          *string             `json:"dataSheetDate" nullable:"true" format:"date" doc:"Column Z: the date of the site data sheet in force."`
	DataSheetExemption     *DataSheetExemption `json:"dataSheetExemption" nullable:"true"`
	Kind                   CellKind            `json:"kind"`
}

// StationCell is a cell of a station.
type StationCell struct {
	Cell
	DistanceToStation float64 `json:"distanceToStation" minimum:"0" doc:"The distance between the cell's position and the station's, in metres on the LV95 grid."`
}

// FoundCell is a cell a search matched, with its station or why it has none.
type FoundCell struct {
	Cell
	StationID         *string    `json:"stationId" nullable:"true" doc:"The identifier of the cell's station, as GET /v1/stations/{id} reads it. Null when it has none."`
	DistanceToStation *float64   `json:"distanceToStation" nullable:"true" minimum:"0" doc:"The distance between the cell's position and its station's, in metres on the LV95 grid. Null without a station."`
	NoStation         *NoStation `json:"noStation" nullable:"true"`
	Distance          *float64   `json:"distance,omitempty" doc:"Around a point only: the distance from it, in metres, on the ellipsoid."`
}

// StationCellList is a page of a station's cells.
type StationCellList struct {
	Attribution         string         `json:"attribution" doc:"The credit for the cells and their files: OFCOM's antenna database, obtained under the Freedom of Information Act."`
	SnapshotAttribution string         `json:"snapshotAttribution" doc:"The credit OFCOM's terms require for the public file, whose snapshot gives the stations."`
	Snapshot            Snapshot       `json:"snapshot" doc:"The snapshot whose sites the cells were linked to: the latest."`
	LatestFiles         []OperatorFile `json:"latestFiles" doc:"For Swisscom, Sunrise and Salt, in this order, the file their cells come from, or null when none is loaded."`
	StationID           string         `json:"stationId" doc:"The station's identifier."`
	Cells               []StationCell  `json:"cells" doc:"By row in their file."`
	Total               int            `json:"total" doc:"How many cells the station has, on every page."`
	Limit               int            `json:"limit"`
	Offset              int            `json:"offset"`
}

// CellSearchResult is a page of the cells a search matched.
type CellSearchResult struct {
	Attribution         string         `json:"attribution" doc:"The credit for the cells and their files: OFCOM's antenna database, obtained under the Freedom of Information Act."`
	SnapshotAttribution string         `json:"snapshotAttribution" doc:"The credit OFCOM's terms require for the public file, whose snapshot gives the stations."`
	Snapshot            Snapshot       `json:"snapshot" doc:"The snapshot whose sites the cells were linked to: the latest."`
	LatestFiles         []OperatorFile `json:"latestFiles" doc:"For Swisscom, Sunrise and Salt, in this order, the file their cells come from, or null when none is loaded."`
	Cells               []FoundCell    `json:"cells" doc:"By the operator's name, then row in their file, or nearest first around a point."`
	Total               int            `json:"total" doc:"How many cells the search matched, on every page."`
	Limit               int            `json:"limit"`
	Offset              int            `json:"offset"`
}

// CellFileList is a page of the files loaded.
type CellFileList struct {
	Attribution string         `json:"attribution" doc:"The credit for the cells and their files: OFCOM's antenna database, obtained under the Freedom of Information Act."`
	LatestFiles []OperatorFile `json:"latestFiles" doc:"For Swisscom, Sunrise and Salt, in this order, the file their cells come from, or null when none is loaded."`
	Files       []CellFile     `json:"files" doc:"By the operator's name, then the latest state and day received first."`
	Total       int            `json:"total" doc:"How many files were loaded, on every page."`
	Limit       int            `json:"limit"`
	Offset      int            `json:"offset"`
}

func day(t time.Time) string { return t.UTC().Format(time.DateOnly) }

func cellSourceOf(source store.CellSource) CellSource {
	return CellSource{
		Operator: CellOperator(source.Operator),
		Name:     source.Name,
		State:    day(source.State),
		Received: day(source.Received),
	}
}

func cellFileOf(file store.CellFile) CellFile {
	return CellFile{
		CellSource: cellSourceOf(file.CellSource),
		Rows:       file.Rows,
		Cells:      file.Cells,
		SHA256:     file.SHA256,
	}
}

// latestFilesOf lists the operators whose files are asked for, each with its
// latest file or none.
func latestFilesOf(latest store.LatestCellFiles) []OperatorFile {
	list := make([]OperatorFile, 0, len(store.CellOperators()))
	for _, operator := range store.CellOperators() {
		item := OperatorFile{Operator: CellOperator(operator)}
		if file := latest[operator]; file != nil {
			item.File = &LatestCellFile{CellFile: cellFileOf(*file)}
		}
		list = append(list, item)
	}
	return list
}

// optional returns nil for a value the file left blank.
func optional[T ~string](value string) *T {
	if value == "" {
		return nil
	}
	result := T(value)
	return &result
}

// converted returns the value as the API's type, or nil.
func converted[T ~string, F ~string](value *F) *T {
	if value == nil {
		return nil
	}
	result := T(*value)
	return &result
}

func cellOf(cell store.StoredCell) Cell {
	return Cell{
		File:                   cellSourceOf(cell.Source),
		Row:                    cell.Row,
		Address:                cell.Address,
		Note:                   cell.Note,
		Code:                   cell.Code,
		StationCode:            cell.Station,
		CellCode:               cell.Cell.Cell,
		Unit:                   cell.Unit,
		Standard:               cell.Standard,
		Technology:             converted[Technology](cell.Technology),
		Operator:               converted[Operator](cell.Operator),
		FrequencyKHz:           cell.FrequencyKHz,
		Band:                   optional[Band](string(cell.Band)),
		LV95:                   LV95{East: cell.LV95.East, North: cell.LV95.North},
		Position:               Position{Latitude: roundDegrees(cell.Position.Latitude), Longitude: roundDegrees(cell.Position.Longitude)},
		Azimuth:                cell.Azimuth,
		HorizontalDiagram:      cell.HorizontalDiagram,
		VerticalDiagram:        cell.VerticalDiagram,
		Height:                 cell.Height,
		Altitude:               cell.Altitude,
		Canton:                 cell.Canton,
		Commissioned:           optional[string](cell.Commissioned),
		Adaptive:               cell.Adaptive,
		PowerLock:              cell.PowerLock,
		SubArrays:              cell.SubArrays,
		PCI:                    cell.PCI,
		StartOfOperation:       optional[string](cell.StartOfOperation),
		InstallationLimitValue: cell.InstallationLimitValue,
		DataSheetDate:          optional[string](cell.DataSheetDate),
		DataSheetExemption:     converted[DataSheetExemption](cell.DataSheetExemption),
		Kind:                   CellKind(cell.Kind),
	}
}

// foundCellOf returns a cell with its station, or why it has none.
func foundCellOf(cell store.LinkedCell) FoundCell {
	item := FoundCell{Cell: cellOf(cell.StoredCell)}
	if cell.Station != nil {
		id := ID(*cell.Station)
		distance := metres(cell.Distance)
		item.StationID, item.DistanceToStation = &id, &distance
	} else {
		reason := NoStation(cell.NoSite)
		item.NoStation = &reason
	}
	return item
}

// metres rounds a distance to the decimetre.
func metres(value float64) float64 { return math.Round(value*10) / 10 }

// 6. A station's cells.

type listStationCellsInput struct {
	// As for the station itself.
	ID string `path:"id" maxLength:"1000" example:"2683328_1247916_Sunrise ZE416-1" pattern:"^-?[0-9]+(\\.[0-9]+)?_-?[0-9]+(\\.[0-9]+)?_[\\s\\S]+$" doc:"The station's identifier, as east_north_label, such as 2683000_1247000_Sunrise ZH601-1, percent-encoded in the path."`
	Paging
}

type listStationCellsOutput struct {
	Body StationCellList
}

func (h handlers) listStationCells(ctx context.Context, input *listStationCellsInput) (*listStationCellsOutput, error) {
	site, ok := parseID(input.ID)
	if !ok {
		return nil, huma.Error404NotFound("no station has this identifier")
	}
	cells, found, err := h.data.StationCells(ctx, site, input.page())
	if err != nil {
		return nil, h.internal(ctx, err)
	}
	// Before the first import no station is known: the station may be one
	// the import will load.
	if cells.Snapshot == nil {
		return nil, noSnapshot()
	}
	if !found {
		return nil, huma.Error404NotFound("no station has this identifier")
	}
	result := StationCellList{
		Attribution:         CellAttribution,
		SnapshotAttribution: Attribution,
		Snapshot:            snapshotOf(*cells.Snapshot),
		LatestFiles:         latestFilesOf(cells.Files),
		StationID:           ID(site),
		Cells:               make([]StationCell, 0, len(cells.Cells)),
		Total:               cells.Total,
		Limit:               input.Limit,
		Offset:              input.Offset,
	}
	for _, cell := range cells.Cells {
		result.Cells = append(result.Cells, StationCell{
			Cell:              cellOf(cell.StoredCell),
			DistanceToStation: metres(cell.Distance),
		})
	}
	return &listStationCellsOutput{Body: result}, nil
}

// 7. Cells in a rectangle or around a point.

type searchCellsInput struct {
	Area
	Operator   []CellOperator `query:"operator" maxItems:"3" doc:"Keeps the cells of the files of one of these operators."`
	Band       []Band         `query:"band" maxItems:"8" doc:"Keeps the cells in one of these bands."`
	Technology []Technology   `query:"technology" maxItems:"4" doc:"Keeps the cells of one of these technologies."`
	Kind       []CellKind     `query:"kind" maxItems:"7" doc:"Keeps the cells of one of these kinds."`
	Paging
}

// Resolve checks what the tags on the fields cannot say.
func (input *searchCellsInput) Resolve(ctx huma.Context) []error {
	return input.check(ctx)
}

type searchCellsOutput struct {
	Body CellSearchResult
}

func (h handlers) searchCells(ctx context.Context, input *searchCellsInput) (*searchCellsOutput, error) {
	search := store.CellSearch{Page: input.page()}
	search.Box, search.Around = input.selection()
	for _, value := range input.Operator {
		search.Operators = append(search.Operators, ofcom.Operator(value))
	}
	for _, value := range input.Band {
		search.Bands = append(search.Bands, ofcom.Band(value))
	}
	for _, value := range input.Technology {
		search.Technologies = append(search.Technologies, ofcom.Technology(value))
	}
	for _, value := range input.Kind {
		search.Kinds = append(search.Kinds, ofcom.CellKind(value))
	}

	found, err := h.data.SearchCells(ctx, search)
	if err != nil {
		return nil, h.internal(ctx, err)
	}
	if found.Snapshot == nil {
		return nil, noSnapshot()
	}
	result := CellSearchResult{
		Attribution:         CellAttribution,
		SnapshotAttribution: Attribution,
		Snapshot:            snapshotOf(*found.Snapshot),
		LatestFiles:         latestFilesOf(found.Files),
		Cells:               make([]FoundCell, 0, len(found.Cells)),
		Total:               found.Total,
		Limit:               input.Limit,
		Offset:              input.Offset,
	}
	for _, cell := range found.Cells {
		item := foundCellOf(cell)
		if search.Around != nil {
			distance := metres(cell.FromCenter)
			item.Distance = &distance
		}
		result.Cells = append(result.Cells, item)
	}
	return &searchCellsOutput{Body: result}, nil
}

// 8. The files of cells.

type listCellFilesInput struct {
	Paging
}

type listCellFilesOutput struct {
	Body CellFileList
}

func (h handlers) listCellFiles(ctx context.Context, input *listCellFilesInput) (*listCellFilesOutput, error) {
	page, err := h.data.CellFilePage(ctx, input.page())
	if err != nil {
		return nil, h.internal(ctx, err)
	}
	result := CellFileList{
		Attribution: CellAttribution,
		LatestFiles: latestFilesOf(page.Latest),
		Files:       make([]CellFile, 0, len(page.Files)),
		Total:       page.Total,
		Limit:       input.Limit,
		Offset:      input.Offset,
	}
	for _, file := range page.Files {
		result.Files = append(result.Files, cellFileOf(file))
	}
	return &listCellFilesOutput{Body: result}, nil
}
