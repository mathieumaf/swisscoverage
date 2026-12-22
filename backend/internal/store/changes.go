package store

import (
	"context"
	"fmt"
	"math"
	"reflect"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/mathieumaf/swisscoverage/backend/internal/store/query"
)

// How the sites differ from one moment to another.

// MaxMove is how far, in metres on the LV95 grid, a site may have moved to be
// recognised at its new position: as far as a cell may be from its site
// (decision 43).
const MaxMove = 100

// ChangeKind says how a site differs between two moments.
type ChangeKind string

const (
	// Appeared: published at the later moment and not at the earlier one.
	Appeared ChangeKind = "appeared"
	// Disappeared: published at the earlier moment and not at the later one.
	Disappeared ChangeKind = "disappeared"
	// Moved: published at both under the same label, at two positions close
	// to each other, whether or not other values differ. Only Compare tells
	// it from a site that disappeared and another that appeared.
	Moved ChangeKind = "moved"
	// Changed: published at both, at the same position, with different values.
	Changed ChangeKind = "changed"
)

// ChangeKinds returns every ChangeKind.
func ChangeKinds() []ChangeKind {
	return []ChangeKind{Appeared, Disappeared, Moved, Changed}
}

// Value names one of the values a snapshot publishes about a site.
type Value string

const (
	ValueKind                   Value = "kind"
	ValuePowerClass             Value = "powerClass"
	ValueTechnologies           Value = "technologies"
	ValueAdaptive               Value = "adaptive"
	ValuePermit                 Value = "permit"
	ValueInstallationLimitValue Value = "installationLimitValue"
)

// Values returns every Value, in the order State holds them.
func Values() []Value {
	return []Value{
		ValueKind, ValuePowerClass, ValueTechnologies,
		ValueAdaptive, ValuePermit, ValueInstallationLimitValue,
	}
}

// Change is one site that is not the same at two moments.
type Change struct {
	// Station is the site: at the later moment, for one that moved.
	Station
	Kind ChangeKind
	// Before is nil for a site that appeared, After for one that
	// disappeared.
	Before, After *State
	// From is where a site that moved was. It is nil for the others.
	From *Move
}

// Move is where a site was before it moved.
type Move struct {
	// Station is the site as the earlier moment identifies it.
	Station
	// Distance is how far it moved, in metres on the LV95 grid.
	Distance float64
}

// Differences returns the values that are not the same before and after, in
// the order of Values. It is empty for a site published at one moment only.
func (c Change) Differences() []Value {
	differences := []Value{}
	if c.Before == nil || c.After == nil {
		return differences
	}
	for _, value := range []struct {
		name          Value
		before, after any
	}{
		{ValueKind, c.Before.Kind, c.After.Kind},
		{ValuePowerClass, c.Before.PowerClass, c.After.PowerClass},
		{ValueTechnologies, c.Before.Technologies, c.After.Technologies},
		{ValueAdaptive, c.Before.Adaptive, c.After.Adaptive},
		{ValuePermit, c.Before.Permit, c.After.Permit},
		{ValueInstallationLimitValue, c.Before.InstallationLimitValue, c.After.InstallationLimitValue},
	} {
		// It compares what a pointer leads to, not the pointer.
		if !reflect.DeepEqual(value.before, value.after) {
			differences = append(differences, value.name)
		}
	}
	return differences
}

// Changes returns the sites that differ between what was published at from
// and what was published at to, ordered by label and position. What was
// published at a moment is the latest snapshot loaded up to then. A site that
// changed and changed back in between is not listed. A site that moved is
// listed as it is stored: one that disappeared, and one that appeared.
func (s *Store) Changes(ctx context.Context, from, to time.Time) ([]Change, error) {
	return listChanges(ctx, query.New(s.pool), from, to)
}

// Comparison is how the sites differ between two snapshots.
type Comparison struct {
	// From and To are the snapshots compared. To is nil before the first
	// import. From is nil too when the first snapshot is later than the day
	// asked for: FirstDay then says when it was published. Changes is empty
	// in both cases.
	From, To *Snapshot
	// FirstDay is the day of the first snapshot, in Switzerland, as
	// time.DateOnly writes it. It is empty before the first import.
	FirstDay string
	// Changes is ordered by label and position.
	Changes []Change
}

// Compare returns how the sites differ between the snapshots that held at the
// end of two days in Switzerland, of which only the date is read. A nil to
// stands for the latest snapshot. Unlike Changes, it recognises a site that
// moved.
func (s *Store) Compare(ctx context.Context, from time.Time, to *time.Time) (Comparison, error) {
	result := Comparison{Changes: []Change{}}
	err := s.read(ctx, func(queries *query.Queries) error {
		first, err := queries.FirstSnapshotDay(ctx)
		if err != nil {
			return fmt.Errorf("reading the day of the first snapshot: %w", err)
		}
		if len(first) == 0 {
			return nil
		}
		result.FirstDay = first[0].Time.Format(time.DateOnly)
		if result.From, err = snapshotOfDay(ctx, queries, from); err != nil {
			return err
		}
		if to == nil {
			result.To, err = latestSnapshot(ctx, queries)
		} else {
			result.To, err = snapshotOfDay(ctx, queries, *to)
		}
		if err != nil || result.From == nil || result.To == nil {
			return err
		}
		changes, err := listChanges(ctx, queries, result.From.PublishedAt, result.To.PublishedAt)
		if err != nil {
			return err
		}
		result.Changes = recogniseMoves(changes)
		return nil
	})
	return result, err
}

// snapshotOfDay returns the snapshot that held at the end of a day in
// Switzerland, or nil when the first one came later.
func snapshotOfDay(ctx context.Context, queries *query.Queries, day time.Time) (*Snapshot, error) {
	rows, err := queries.SnapshotOfDay(ctx, pgtype.Date{Time: day, Valid: true})
	if err != nil {
		return nil, fmt.Errorf("reading the snapshot of a day: %w", err)
	}
	if len(rows) == 0 {
		return nil, nil
	}
	return &Snapshot{PublishedAt: rows[0].PublishedAt.UTC(), SHA256: rows[0].Sha256, Sites: int(rows[0].Sites)}, nil
}

// recogniseMoves replaces a site that disappeared and one that appeared by a
// single one that moved, where they are the same site by every sign the file
// gives: the same label, at most MaxMove apart, and each the nearest of the
// other's candidates. Where two candidates are equally near, nothing says
// which one it is, and both stay as they are. The order is kept, a site that
// moved standing where it appeared.
func recogniseMoves(changes []Change) []Change {
	// The places in changes of the sites of each label that left and arrived.
	type candidates struct{ gone, new []int }
	labels := map[string]*candidates{}
	for index, change := range changes {
		if change.Kind != Appeared && change.Kind != Disappeared {
			continue
		}
		label := labels[change.Name]
		if label == nil {
			label = &candidates{}
			labels[change.Name] = label
		}
		if change.Kind == Appeared {
			label.new = append(label.new, index)
		} else {
			label.gone = append(label.gone, index)
		}
	}

	// The place of the site that disappeared, by that of the one that appeared.
	moves := map[int]int{}
	moved := map[int]bool{}
	for _, label := range labels {
		for _, gone := range label.gone {
			arrived, ok := nearest(changes, gone, label.new)
			if !ok {
				continue
			}
			if back, ok := nearest(changes, arrived, label.gone); ok && back == gone {
				moves[arrived] = gone
				moved[gone] = true
			}
		}
	}

	result := make([]Change, 0, len(changes)-len(moves))
	for index, change := range changes {
		if moved[index] {
			continue
		}
		if gone, ok := moves[index]; ok {
			change.Kind = Moved
			change.Before = changes[gone].Before
			from := changes[gone].Station
			change.From = &Move{
				Station:  from,
				Distance: math.Hypot(change.LV95.East-from.LV95.East, change.LV95.North-from.LV95.North),
			}
		}
		result = append(result, change)
	}
	return result
}

// nearest returns which of the candidates is the nearest to a site, all given
// by their places in changes. It returns false when none is within MaxMove,
// and when two are equally near. It compares the squares of the distances:
// positions are published in whole metres, whose squares are exact, where a
// root could round two equal distances apart.
func nearest(changes []Change, site int, candidates []int) (int, bool) {
	found, unique := 0, false
	least := math.Inf(1)
	for _, candidate := range candidates {
		east := changes[site].LV95.East - changes[candidate].LV95.East
		north := changes[site].LV95.North - changes[candidate].LV95.North
		switch away := east*east + north*north; {
		case away > MaxMove*MaxMove || away > least:
		case away == least:
			unique = false
		default:
			found, least, unique = candidate, away, true
		}
	}
	return found, unique
}

func listChanges(ctx context.Context, queries *query.Queries, from, to time.Time) ([]Change, error) {
	rows, err := queries.ListChanges(ctx, query.ListChangesParams{FromTime: from, ToTime: to})
	if err != nil {
		return nil, fmt.Errorf("comparing the two moments: %w", err)
	}
	changes := make([]Change, 0, len(rows))
	for _, row := range rows {
		change := Change{
			Station: station(row.Name, row.Operator, row.Code, row.East, row.North,
				row.Latitude, row.Longitude, row.FirstSeen),
			Kind: ChangeKind(row.Change),
		}
		if change.Kind != Appeared {
			before := state(row.BeforeKind.String, row.BeforePowerClass.String, row.BeforeTechnologies,
				row.BeforeAdaptive, row.BeforePermitType, row.BeforePermitDate, row.BeforeInstallationLimitValue)
			change.Before = &before
		}
		if change.Kind != Disappeared {
			after := state(row.AfterKind.String, row.AfterPowerClass.String, row.AfterTechnologies,
				row.AfterAdaptive, row.AfterPermitType, row.AfterPermitDate, row.AfterInstallationLimitValue)
			change.After = &after
		}
		changes = append(changes, change)
	}
	return changes, nil
}
