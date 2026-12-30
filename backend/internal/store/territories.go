package store

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/mathieumaf/swisscoverage/backend/internal/boundaries"
	"github.com/mathieumaf/swisscoverage/backend/internal/ofcom"
	"github.com/mathieumaf/swisscoverage/backend/internal/store/query"
)

// Which municipality and canton each site is in (decision 59).

// LoadBoundaries replaces the boundaries of the municipalities by those of
// edition, in one transaction, and says whether it did. It leaves them alone
// when they are of the same edition, or of a later one: the program was then
// rolled back.
func (s *Store) LoadBoundaries(ctx context.Context, edition boundaries.Edition) (bool, error) {
	loaded := false
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		queries := query.New(tx)
		if err := queries.LockBoundaries(ctx); err != nil {
			return err
		}
		current, err := queries.GetBoundaryEdition(ctx)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if current.Edition >= edition.Name {
			return nil
		}
		for _, clear := range []func(context.Context) error{
			queries.ClearTerritoryParts, queries.ClearTerritories, queries.ClearBoundaryEditions,
		} {
			if err := clear(ctx); err != nil {
				return err
			}
		}
		err = queries.InsertBoundaryEdition(ctx, query.InsertBoundaryEditionParams{
			Edition: edition.Name, Source: edition.Source, Sha256: edition.SHA256,
		})
		if err != nil {
			return err
		}
		rows := make([]query.InsertTerritoryParams, 0, len(edition.Territories))
		for _, territory := range edition.Territories {
			rows = append(rows, query.InsertTerritoryParams{
				Number: int32(territory.Number), Canton: territory.Canton, Kind: string(territory.Kind),
				Name: territory.Name, Outline: territory.Outline,
			})
		}
		var failed error
		queries.InsertTerritory(ctx, rows).Exec(func(index int, err error) {
			if err != nil && failed == nil {
				failed = fmt.Errorf("territory %d: %w", rows[index].Number, err)
			}
		})
		loaded = failed == nil
		return failed
	})
	if err != nil {
		return false, fmt.Errorf("loading the boundaries %s: %w", edition.Name, err)
	}
	return loaded, nil
}

// OperatorTallies is a number of sites, in all and for each operator.
type OperatorTallies struct {
	All Tally
	// Operators may have no entry for an operator without a site.
	Operators map[ofcom.Operator]Tally
}

func (tallies OperatorTallies) plus(others OperatorTallies) OperatorTallies {
	result := OperatorTallies{All: tallies.All.sum(others.All), Operators: maps.Clone(tallies.Operators)}
	if result.Operators == nil {
		result.Operators = map[ofcom.Operator]Tally{}
	}
	for operator, tally := range others.Operators {
		result.Operators[operator] = result.Operators[operator].sum(tally)
	}
	return result
}

func (tally Tally) sum(other Tally) Tally {
	tally = tally.plus("", other.Stations)
	for technology, stations := range other.Technologies {
		tally = tally.plus(technology, stations)
	}
	return tally
}

// Territory is a municipality, or a territory that belongs to none, and its
// sites.
type Territory struct {
	Number int
	Canton string
	Kind   boundaries.Kind
	Name   string
	OperatorTallies
}

// TerritoryCounts says how many sites the latest snapshot shows in each
// territory. Every site is counted once: in a territory, or outside.
type TerritoryCounts struct {
	// Snapshot is nil before the first import, and Edition empty before the
	// boundaries are loaded. There are no counts without both.
	Snapshot *Snapshot
	// Edition is the one of the boundaries, such as "2027-01".
	Edition string
	// Territories lists all of them, in order of number.
	Territories []Territory
	// Cantons adds up each canton's territories. It may have no entry for a
	// canton without a site.
	Cantons map[string]OperatorTallies
	// Outside is the sites outside Switzerland.
	Outside OperatorTallies
}

// countingTimeout bounds the computation of the counts, which outlives the
// request that started it.
const countingTimeout = 15 * time.Second

// TerritoryCounts returns how many sites are in each territory. Looking up
// where each site is takes about a second of the database's time, so the
// counts are kept until another snapshot or edition is loaded, and only one
// request computes them while the others wait. It does so to the end even when
// its client leaves: otherwise clients that give up too early, each in turn,
// would leave nothing to keep. The caller must not change them.
func (s *Store) TerritoryCounts(ctx context.Context) (TerritoryCounts, error) {
	select {
	case s.counting <- struct{}{}:
		defer func() { <-s.counting }()
	case <-ctx.Done():
		return TerritoryCounts{}, ctx.Err()
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), countingTimeout)
	defer cancel()
	var result TerritoryCounts
	err := s.read(ctx, func(queries *query.Queries) error {
		var err error
		if result.Snapshot, err = latestSnapshot(ctx, queries); err != nil {
			return err
		}
		edition, err := queries.GetBoundaryEdition(ctx)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("reading the edition of the boundaries: %w", err)
		}
		result.Edition = edition.Edition
		if result.Snapshot == nil || result.Edition == "" {
			return nil
		}
		if kept := s.territories; kept.Snapshot != nil && kept.Edition == result.Edition &&
			kept.Snapshot.PublishedAt.Equal(result.Snapshot.PublishedAt) {
			result = kept
			return nil
		}
		return countByTerritory(ctx, queries, &result)
	})
	if err != nil {
		return TerritoryCounts{}, err
	}
	s.territories = result
	return result, nil
}

func countByTerritory(ctx context.Context, queries *query.Queries, result *TerritoryCounts) error {
	if err := queries.DisableJIT(ctx); err != nil {
		return fmt.Errorf("preparing to count the sites of each territory: %w", err)
	}
	rows, err := queries.CountCurrentStationsByTerritory(ctx)
	if err != nil {
		return fmt.Errorf("counting the sites of each territory: %w", err)
	}
	counts := map[int32]OperatorTallies{}
	for _, row := range rows {
		one := Tally{}.plus(ofcom.Technology(row.Technology), int(row.Stations))
		counts[row.Number] = counts[row.Number].plus(OperatorTallies{
			All: one, Operators: map[ofcom.Operator]Tally{ofcom.Operator(row.Operator): one},
		})
	}
	territories, err := queries.ListTerritories(ctx)
	if err != nil {
		return fmt.Errorf("listing the territories: %w", err)
	}
	result.Cantons = map[string]OperatorTallies{}
	for _, row := range territories {
		if tallies, ok := counts[row.Number]; ok {
			result.Cantons[row.Canton] = result.Cantons[row.Canton].plus(tallies)
		}
		result.Territories = append(result.Territories, Territory{
			Number: int(row.Number), Canton: row.Canton, Kind: boundaries.Kind(row.Kind), Name: row.Name,
			OperatorTallies: counts[row.Number],
		})
	}
	result.Outside = counts[0]
	return nil
}
