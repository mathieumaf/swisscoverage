package api

import (
	"context"
	"fmt"
	"math"
	"net/http"
	"slices"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/mathieumaf/swisscoverage/backend/internal/ofcom"
	"github.com/mathieumaf/swisscoverage/backend/internal/store"
)

// How the sites differ between two days (decision 52).

func registerChanges(humaAPI huma.API, h handlers) {
	const days = "Each day is one in Switzerland and stands for the last snapshot published that day " +
		"or before, which the response names: OFCOM may publish none on a day, and `to` may be left " +
		"out for the latest. Only the two snapshots are compared: a site that changed and changed " +
		"back in between is not counted. "
	moves := fmt.Sprintf("OFCOM publishes no identifier, so a site is its label and its position. When a "+
		"label leaves one position and arrives at another at most %d m away, each the nearest to the "+
		"other, the site is given as moved: most often, its published position was corrected by a "+
		"metre or two. When two positions are equally near, nothing says which is the site's, and "+
		"they are given as one that disappeared and one that appeared.", store.MaxMove)

	huma.Register(humaAPI, huma.Operation{
		OperationID: "list-changes",
		Method:      http.MethodGet,
		Path:        "/v1/changes",
		Summary:     "What changed between two days",
		Description: "The sites that appeared, disappeared, moved or changed between two days, as one " +
			"GeoJSON FeatureCollection, by label and position. " + days + moves + " A site that is no " +
			"longer published is not always one that was taken down: the file does not say why. It is " +
			"not paginated: the dataset bounds it.",
		Tags:   []string{"Changes"},
		Errors: []int{http.StatusUnprocessableEntity, http.StatusServiceUnavailable},
	}, h.listChanges)

	huma.Register(humaAPI, huma.Operation{
		OperationID: "count-changes",
		Method:      http.MethodGet,
		Path:        "/v1/changes/counts",
		Summary:     "Counts of what changed between two days",
		Description: "How many sites appeared, disappeared, moved or changed between two days, in all " +
			"and for each operator. Every operator is listed, with zeros when none of its sites did. " +
			days + moves,
		Tags:   []string{"Changes"},
		Errors: []int{http.StatusUnprocessableEntity, http.StatusServiceUnavailable},
	}, h.countChanges)
}

// ChangeKind says how a site differs between two snapshots.
type ChangeKind store.ChangeKind

// PublishedValue names a value that a snapshot publishes about a site.
type PublishedValue store.Value

func (ChangeKind) Schema(huma.Registry) *huma.Schema {
	return enumSchema("`appeared`: published in the later snapshot only. `disappeared`: published in "+
		"the earlier one only. `moved`: published in both under the same label, at two positions "+
		"close to each other, whether or not another value differs. `changed`: published in both at "+
		"the same position, with different values.", store.ChangeKinds())
}

func (PublishedValue) Schema(huma.Registry) *huma.Schema {
	return enumSchema("A value published about a site, named as in its state.", store.Values())
}

// Days is the period to compare. Huma reads the parameters of an embedded
// struct only when its type is exported.
type Days struct {
	From string `query:"from" required:"true" format:"date" example:"2026-11-23" doc:"The first day, as YYYY-MM-DD, from that of the first snapshot on."`
	To   string `query:"to" format:"date" example:"2026-12-21" doc:"The last day, as YYYY-MM-DD, not before from. The latest snapshot when left out."`
}

// Resolve checks what the tags on the fields cannot say. Days in this format
// sort as text does.
func (days *Days) Resolve(huma.Context) []error {
	if days.To != "" && days.To < days.From {
		return []error{&huma.ErrorDetail{
			Message: "to may not be before from", Location: "query.to", Value: days.To,
		}}
	}
	return nil
}

// compare reads what changed over the period, or returns the error to answer.
func (h handlers) compare(ctx context.Context, days Days) (store.Comparison, error) {
	// The format in the contract has refused what is not a day.
	from, err := time.Parse(time.DateOnly, days.From)
	if err != nil {
		return store.Comparison{}, h.internal(ctx, err)
	}
	var to *time.Time
	if days.To != "" {
		day, err := time.Parse(time.DateOnly, days.To)
		if err != nil {
			return store.Comparison{}, h.internal(ctx, err)
		}
		to = &day
	}
	comparison, err := h.data.Compare(ctx, from, to)
	switch {
	case err != nil:
		return store.Comparison{}, h.internal(ctx, err)
	case comparison.FirstDay == "":
		return store.Comparison{}, noSnapshot()
	case comparison.From == nil || comparison.To == nil:
		return store.Comparison{}, huma.Error422UnprocessableEntity("validation failed", &huma.ErrorDetail{
			Message:  "the first snapshot was published on " + comparison.FirstDay,
			Location: "query.from", Value: days.From,
		})
	}
	return comparison, nil
}

// 1. The changes, as GeoJSON.

// ChangeCollection is what changed between two snapshots, as a GeoJSON
// FeatureCollection (RFC 7946) with three foreign members.
type ChangeCollection struct {
	Type        string          `json:"type" enum:"FeatureCollection"`
	Attribution string          `json:"attribution" doc:"The credit OFCOM's terms require."`
	From        Snapshot        `json:"from" doc:"The earlier snapshot."`
	To          Snapshot        `json:"to" doc:"The later snapshot. It is the earlier one when nothing was published in between."`
	Features    []ChangeFeature `json:"features"`
}

// ContentType makes the response a GeoJSON document.
func (ChangeCollection) ContentType(string) string { return "application/geo+json" }

// ChangeFeature is one site that is not the same in the two snapshots.
type ChangeFeature struct {
	Type       string           `json:"type" enum:"Feature"`
	ID         string           `json:"id" doc:"The station's identifier, as in the station's own response: in the later snapshot, for one that moved."`
	Geometry   PointGeometry    `json:"geometry"`
	Properties ChangeProperties `json:"properties"`
}

// ChangeProperties is how a site changed.
type ChangeProperties struct {
	Name        string           `json:"name" doc:"The station label exactly as published."`
	Operator    Operator         `json:"operator"`
	Change      ChangeKind       `json:"change"`
	Differences []PublishedValue `json:"differences" doc:"The values that differ between before and after. Empty for a site published in one snapshot only, and for one that only moved."`
	Before      *State           `json:"before,omitempty" doc:"What the earlier snapshot publishes. Absent for a site that appeared."`
	After       *State           `json:"after,omitempty" doc:"What the later snapshot publishes. Absent for a site that disappeared."`
	MovedFrom   *MovedFrom       `json:"movedFrom,omitempty" doc:"Where a site that moved was. Absent for the others."`
}

// MovedFrom is where a site was before it moved.
type MovedFrom struct {
	ID          string    `json:"id" doc:"The station's identifier in the earlier snapshot. Its own response holds its history until then."`
	Coordinates []float64 `json:"coordinates" minItems:"2" maxItems:"2" doc:"Longitude and latitude in WGS84, in degrees, to 7 decimals."`
	Distance    float64   `json:"distance" minimum:"0" doc:"How far the site moved, in metres on the LV95 grid."`
}

type listChangesInput struct {
	Days
}

type listChangesOutput struct {
	Body ChangeCollection
}

func (h handlers) listChanges(ctx context.Context, input *listChangesInput) (*listChangesOutput, error) {
	comparison, err := h.compare(ctx, input.Days)
	if err != nil {
		return nil, err
	}
	collection := ChangeCollection{
		Type:        "FeatureCollection",
		Attribution: Attribution,
		From:        snapshotOf(*comparison.From),
		To:          snapshotOf(*comparison.To),
		Features:    make([]ChangeFeature, 0, len(comparison.Changes)),
	}
	for _, change := range comparison.Changes {
		collection.Features = append(collection.Features, changeOf(change))
	}
	return &listChangesOutput{Body: collection}, nil
}

func changeOf(change store.Change) ChangeFeature {
	properties := ChangeProperties{
		Name:        change.Name,
		Operator:    Operator(change.Operator),
		Change:      ChangeKind(change.Kind),
		Differences: []PublishedValue{},
	}
	for _, value := range change.Differences() {
		properties.Differences = append(properties.Differences, PublishedValue(value))
	}
	if change.Before != nil {
		before := stateOf(*change.Before)
		properties.Before = &before
	}
	if change.After != nil {
		after := stateOf(*change.After)
		properties.After = &after
	}
	if change.From != nil {
		properties.MovedFrom = &MovedFrom{
			ID:          ID(change.From.Site),
			Coordinates: coordinatesOf(change.From.Position),
			Distance:    math.Round(change.From.Distance*10) / 10,
		}
	}
	return ChangeFeature{
		Type:       "Feature",
		ID:         ID(change.Site),
		Geometry:   PointGeometry{Type: "Point", Coordinates: coordinatesOf(change.Position)},
		Properties: properties,
	}
}

// coordinatesOf writes a position as GeoJSON does: longitude, then latitude.
func coordinatesOf(position store.WGS84) []float64 {
	return []float64{roundDegrees(position.Longitude), roundDegrees(position.Latitude)}
}

// 2. Counts.

// ChangeCounts is how many sites changed, each counted once.
type ChangeCounts struct {
	Appeared        int `json:"appeared" minimum:"0"`
	Disappeared     int `json:"disappeared" minimum:"0"`
	Moved           int `json:"moved" minimum:"0" doc:"Whether or not another value differs."`
	MovedAndChanged int `json:"movedAndChanged" minimum:"0" doc:"How many of those that moved have another value that differs."`
	Changed         int `json:"changed" minimum:"0" doc:"At the same position."`
}

func (counts *ChangeCounts) add(change store.Change) {
	switch change.Kind {
	case store.Appeared:
		counts.Appeared++
	case store.Disappeared:
		counts.Disappeared++
	case store.Moved:
		counts.Moved++
		if len(change.Differences()) > 0 {
			counts.MovedAndChanged++
		}
	case store.Changed:
		counts.Changed++
	}
}

// OperatorChanges is how many sites of one operator changed.
type OperatorChanges struct {
	Value Operator `json:"value"`
	ChangeCounts
}

// ChangeSummary is how many sites changed between two snapshots.
type ChangeSummary struct {
	Attribution string            `json:"attribution" doc:"The credit OFCOM's terms require."`
	From        Snapshot          `json:"from" doc:"The earlier snapshot."`
	To          Snapshot          `json:"to" doc:"The later snapshot. It is the earlier one when nothing was published in between."`
	Stations    ChangeCounts      `json:"stations" doc:"Every operator's together."`
	Operators   []OperatorChanges `json:"operators"`
}

type countChangesInput struct {
	Days
}

type countChangesOutput struct {
	Body ChangeSummary
}

func (h handlers) countChanges(ctx context.Context, input *countChangesInput) (*countChangesOutput, error) {
	comparison, err := h.compare(ctx, input.Days)
	if err != nil {
		return nil, err
	}
	result := ChangeSummary{
		Attribution: Attribution,
		From:        snapshotOf(*comparison.From),
		To:          snapshotOf(*comparison.To),
	}
	operators := ofcom.Operators()
	for _, value := range operators {
		result.Operators = append(result.Operators, OperatorChanges{Value: Operator(value)})
	}
	for _, change := range comparison.Changes {
		result.Stations.add(change)
		if index := slices.Index(operators, change.Operator); index >= 0 {
			result.Operators[index].add(change)
		}
	}
	return &countChangesOutput{Body: result}, nil
}
