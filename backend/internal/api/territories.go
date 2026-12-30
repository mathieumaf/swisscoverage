package api

import (
	"context"
	"net/http"
	"strconv"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/mathieumaf/swisscoverage/backend/internal/boundaries"
	"github.com/mathieumaf/swisscoverage/backend/internal/ofcom"
	"github.com/mathieumaf/swisscoverage/backend/internal/store"
)

// How many sites each canton and each municipality has (decision 59).

// BoundaryAttribution is the credit that swisstopo's terms of use require
// for the boundaries.
const BoundaryAttribution = "© swisstopo"

// outside is what a table writes in place of a canton, for the sites outside
// Switzerland.
const outside = "outside"

func registerTerritories(humaAPI huma.API, h handlers) {
	const what = "How many sites of the latest snapshot stand in "
	const how = "in all, for each operator, for each technology, and for each technology of each " +
		"operator. OFCOM does not publish where a site stands but its position: the boundaries of " +
		"swisstopo's swissBOUNDARIES3D, in the edition given, say it. A site counts once for each " +
		"of its technologies, so theirs do not add up to the number of sites. Every operator and " +
		"technology is listed, with zero when no site has it. "
	const outsideToo = "OFCOM publishes a few sites outside Switzerland, in Liechtenstein or just " +
		"across the border: they are counted apart, so that the cantons and they add up to the " +
		"number of sites of the snapshot. "
	const territories = "Each canton's parts that belong to no municipality, such as lakes, are " +
		"listed too, so that all add up to the canton's number of sites. "
	const table = "A CSV file (RFC 4180) in UTF-8, whose first line names the columns: " +
		"`published_at` and `sha256`, the snapshot; `boundaries`, their edition; "
	const counts = "`operator`; `stations`, its number of sites; one column per technology, such as " +
		"`stations_5g`; and `attribution`, the credits OFCOM's and swisstopo's terms require. Each "
	const lines = " has one line per operator, after one whose operator is `" + allOperators +
		"`, for all of them together. Read the columns by their names: others may be added. "
	errors := []int{http.StatusUnprocessableEntity, http.StatusServiceUnavailable}

	huma.Register(humaAPI, huma.Operation{
		OperationID: "count-stations-by-canton",
		Method:      http.MethodGet,
		Path:        "/v1/stations/counts/cantons",
		Summary:     "Counts of stations per canton",
		Description: what + "each canton: " + how + outsideToo +
			"GET /v1/stations/counts/cantons.csv gives the same as a table.",
		Tags:   []string{"Stations"},
		Errors: errors,
	}, h.countByCanton)

	huma.Register(humaAPI, huma.Operation{
		OperationID: "download-station-counts-by-canton",
		Method:      http.MethodGet,
		Path:        "/v1/stations/counts/cantons.csv",
		Summary:     "Counts of stations per canton, as CSV",
		Description: what + "each canton: " + how + outsideToo + table +
			"`canton`, or `" + outside + "`; " + counts + "canton" + lines,
		Tags:      []string{"Stations"},
		Errors:    errors,
		Responses: tableResponses(),
	}, h.downloadByCanton)

	huma.Register(humaAPI, huma.Operation{
		OperationID: "count-stations-by-municipality",
		Method:      http.MethodGet,
		Path:        "/v1/stations/counts/municipalities",
		Summary:     "Counts of stations per municipality of a canton",
		Description: what + "each municipality of a canton: " + how + territories +
			"GET /v1/stations/counts/municipalities.csv gives those of every canton, as a table.",
		Tags:   []string{"Stations"},
		Errors: errors,
	}, h.countByMunicipality)

	huma.Register(humaAPI, huma.Operation{
		OperationID: "download-station-counts-by-municipality",
		Method:      http.MethodGet,
		Path:        "/v1/stations/counts/municipalities.csv",
		Summary:     "Counts of stations per municipality, as CSV",
		Description: what + "each municipality of Switzerland: " + how + territories + outsideToo + table +
			"`canton`, or `" + outside + "`, whose next three columns are empty; `number`, `kind` and " +
			"`name`, the municipality; " + counts + "municipality" + lines +
			"It is not paginated: Switzerland has about 2,100 municipalities.",
		Tags:      []string{"Stations"},
		Errors:    errors,
		Responses: tableResponses(),
	}, h.downloadByMunicipality)
}

// Canton is the code of a canton.
type Canton string

func (Canton) Schema(huma.Registry) *huma.Schema {
	return enumSchema("The two letters of a canton.", boundaries.Cantons())
}

// TerritoryKind is what a territory is.
type TerritoryKind boundaries.Kind

func (TerritoryKind) Schema(huma.Registry) *huma.Schema {
	return enumSchema("`municipality`, or a territory that belongs to none: `cantonal`, a part of a "+
		"canton such as a lake, or `common`, what several municipalities own together.", boundaries.Kinds())
}

// Boundaries is where the outlines of the municipalities come from.
type Boundaries struct {
	Edition     string `json:"edition" pattern:"^[0-9]{4}-[0-9]{2}$" example:"2027-01" doc:"The edition of swissBOUNDARIES3D: the year and month the municipalities are those of."`
	Attribution string `json:"attribution" doc:"The credit swisstopo's terms require."`
}

// PlaceStations is how many stations a place has.
type PlaceStations struct {
	Stations     int                `json:"stations" minimum:"0"`
	Technologies []TechnologyCount  `json:"technologies" doc:"Every operator's together."`
	Operators    []OperatorStations `json:"operators"`
}

// CantonStations is how many stations one canton has.
type CantonStations struct {
	Canton Canton `json:"canton"`
	PlaceStations
}

// CantonCounts is how many stations each canton has.
type CantonCounts struct {
	Attribution string           `json:"attribution" doc:"The credit OFCOM's terms require. That of the boundaries is with them."`
	Snapshot    Snapshot         `json:"snapshot" doc:"The snapshot whose sites are counted."`
	Boundaries  Boundaries       `json:"boundaries"`
	Cantons     []CantonStations `json:"cantons" doc:"All 26, in the federal order."`
	Outside     PlaceStations    `json:"outside" doc:"The sites outside Switzerland."`
}

// MunicipalityStations is how many stations one municipality has.
type MunicipalityStations struct {
	Number int           `json:"number" minimum:"1" doc:"The federal number of the municipality, or of the territory."`
	Name   string        `json:"name"`
	Kind   TerritoryKind `json:"kind"`
	PlaceStations
}

// MunicipalityCounts is how many stations each municipality of a canton has.
type MunicipalityCounts struct {
	Attribution    string                 `json:"attribution" doc:"The credit OFCOM's terms require. That of the boundaries is with them."`
	Snapshot       Snapshot               `json:"snapshot" doc:"The snapshot whose sites are counted."`
	Boundaries     Boundaries             `json:"boundaries"`
	Canton         Canton                 `json:"canton"`
	Municipalities []MunicipalityStations `json:"municipalities" doc:"Those of the canton, and its territories that belong to none, by number."`
}

type countByCantonOutput struct {
	Body CantonCounts
}

type countByMunicipalityInput struct {
	Canton Canton `query:"canton" required:"true" example:"BE" doc:"The canton whose municipalities to count."`
}

type countByMunicipalityOutput struct {
	Body MunicipalityCounts
}

// territoryCounts reads the counts, or returns the error to answer.
func (h handlers) territoryCounts(ctx context.Context) (store.TerritoryCounts, error) {
	counts, err := h.data.TerritoryCounts(ctx)
	switch {
	case err != nil:
		return counts, h.internal(ctx, err)
	case counts.Snapshot == nil:
		return counts, noSnapshot()
	case counts.Edition == "":
		return counts, huma.Error503ServiceUnavailable("no boundaries are loaded yet")
	}
	return counts, nil
}

// byCanton adds up the counts of each canton's territories.
func byCanton(territories []store.Territory) map[string]store.OperatorTallies {
	cantons := map[string]store.OperatorTallies{}
	for _, territory := range territories {
		cantons[territory.Canton] = cantons[territory.Canton].Plus(territory.OperatorTallies)
	}
	return cantons
}

func placeStations(counts store.OperatorTallies) PlaceStations {
	result := PlaceStations{Stations: counts.All.Stations, Technologies: technologyCounts(counts.All)}
	for _, operator := range ofcom.Operators() {
		tally := counts.Operators[operator]
		result.Operators = append(result.Operators, OperatorStations{
			Value: Operator(operator), Stations: tally.Stations, Technologies: technologyCounts(tally),
		})
	}
	return result
}

func (h handlers) countByCanton(ctx context.Context, _ *struct{}) (*countByCantonOutput, error) {
	counts, err := h.territoryCounts(ctx)
	if err != nil {
		return nil, err
	}
	result := CantonCounts{
		Attribution: Attribution,
		Snapshot:    snapshotOf(*counts.Snapshot),
		Boundaries:  Boundaries{Edition: counts.Edition, Attribution: BoundaryAttribution},
		Outside:     placeStations(counts.Outside),
	}
	cantons := byCanton(counts.Territories)
	for _, canton := range boundaries.Cantons() {
		result.Cantons = append(result.Cantons, CantonStations{
			Canton: Canton(canton), PlaceStations: placeStations(cantons[canton]),
		})
	}
	return &countByCantonOutput{Body: result}, nil
}

func (h handlers) countByMunicipality(ctx context.Context, input *countByMunicipalityInput) (*countByMunicipalityOutput, error) {
	counts, err := h.territoryCounts(ctx)
	if err != nil {
		return nil, err
	}
	result := MunicipalityCounts{
		Attribution:    Attribution,
		Snapshot:       snapshotOf(*counts.Snapshot),
		Boundaries:     Boundaries{Edition: counts.Edition, Attribution: BoundaryAttribution},
		Canton:         input.Canton,
		Municipalities: []MunicipalityStations{},
	}
	for _, territory := range counts.Territories {
		if territory.Canton == string(input.Canton) {
			result.Municipalities = append(result.Municipalities, MunicipalityStations{
				Number: territory.Number, Name: territory.Name, Kind: TerritoryKind(territory.Kind),
				PlaceStations: placeStations(territory.OperatorTallies),
			})
		}
	}
	return &countByMunicipalityOutput{Body: result}, nil
}

func (h handlers) downloadByCanton(ctx context.Context, _ *struct{}) (*tableOutput, error) {
	counts, err := h.territoryCounts(ctx)
	if err != nil {
		return nil, err
	}
	rows := placeTable(counts, "canton")
	cantons := byCanton(counts.Territories)
	for _, canton := range boundaries.Cantons() {
		rows = append(rows, placeRows(counts, cantons[canton], canton)...)
	}
	rows = append(rows, placeRows(counts, counts.Outside, outside)...)
	return table("swisscoverage-canton-counts.csv", rows), nil
}

func (h handlers) downloadByMunicipality(ctx context.Context, _ *struct{}) (*tableOutput, error) {
	counts, err := h.territoryCounts(ctx)
	if err != nil {
		return nil, err
	}
	rows := placeTable(counts, "canton", "number", "kind", "name")
	for _, territory := range counts.Territories {
		rows = append(rows, placeRows(counts, territory.OperatorTallies, territory.Canton,
			strconv.Itoa(territory.Number), string(territory.Kind), notFormula(territory.Name))...)
	}
	rows = append(rows, placeRows(counts, counts.Outside, outside, "", "", "")...)
	return table("swisscoverage-municipality-counts.csv", rows), nil
}

// placeTable starts a table of counts with its header. The columns given name
// the place.
func placeTable(counts store.TerritoryCounts, place ...string) [][]string {
	header := append([]string{"published_at", "sha256", "boundaries"}, place...)
	header = append(append(header, "operator", "stations"), technologyColumns("stations_")...)
	size := 1 + (len(counts.Territories)+1)*(1+len(ofcom.Operators()))
	return append(make([][]string, 0, size), append(header, "attribution"))
}

// placeRows returns a place's lines: all its sites, then each operator's.
func placeRows(counts store.TerritoryCounts, tallies store.OperatorTallies, place ...string) [][]string {
	row := func(operator string, tally store.Tally) []string {
		line := append([]string{
			counts.Snapshot.PublishedAt.Format(time.RFC3339Nano), counts.Snapshot.SHA256, counts.Edition,
		}, place...)
		line = append(line, operator, strconv.Itoa(tally.Stations))
		for _, technology := range ofcom.Technologies() {
			line = append(line, strconv.Itoa(tally.Technologies[technology]))
		}
		return append(line, Attribution+"; "+BoundaryAttribution)
	}
	rows := [][]string{row(allOperators, tallies.All)}
	for _, operator := range ofcom.Operators() {
		rows = append(rows, row(string(operator), tallies.Operators[operator]))
	}
	return rows
}
