package store

import (
	"context"
	"fmt"
	"maps"

	"github.com/mathieumaf/swisscoverage/backend/internal/ofcom"
	"github.com/mathieumaf/swisscoverage/backend/internal/store/query"
)

// Tally is a number of sites, in all and for each technology. A site counts
// once for each of its technologies. A technology no site has may be absent.
type Tally struct {
	Stations     int
	Technologies map[ofcom.Technology]int
}

// plus returns the tally with more sites, in all when technology is empty,
// or of that technology. It leaves the original as it is.
func (tally Tally) plus(technology ofcom.Technology, stations int) Tally {
	if technology == "" {
		tally.Stations += stations
		return tally
	}
	technologies := map[ofcom.Technology]int{}
	maps.Copy(technologies, tally.Technologies)
	technologies[technology] += stations
	tally.Technologies = technologies
	return tally
}

// SnapshotCounts says how many sites one snapshot shows.
type SnapshotCounts struct {
	Snapshot Snapshot
	// All is every operator's sites together.
	All Tally
	// Operators may have no entry for an operator without a site.
	Operators map[ofcom.Operator]Tally
}

// CountsHistory returns how many sites each snapshot shows, the oldest
// first. It is empty before the first import.
func (s *Store) CountsHistory(ctx context.Context) ([]SnapshotCounts, error) {
	var result []SnapshotCounts
	err := s.read(ctx, func(queries *query.Queries) error {
		snapshots, err := listSnapshots(ctx, queries)
		if err != nil {
			return err
		}
		changes, err := queries.ListStationCountChanges(ctx)
		if err != nil {
			return fmt.Errorf("counting the sites of each snapshot: %w", err)
		}
		// Both lists are in order of publication, and every change is that of
		// a snapshot listed: what is left of changes starts with the next one's.
		var all Tally
		operators := map[ofcom.Operator]Tally{}
		for _, snapshot := range snapshots {
			for len(changes) > 0 && changes[0].PublishedAt.Equal(snapshot.PublishedAt) {
				operator, technology := ofcom.Operator(changes[0].Operator), ofcom.Technology(changes[0].Technology)
				all = all.plus(technology, int(changes[0].Change))
				operators[operator] = operators[operator].plus(technology, int(changes[0].Change))
				changes = changes[1:]
			}
			result = append(result, SnapshotCounts{
				Snapshot: snapshot, All: all, Operators: maps.Clone(operators),
			})
		}
		return nil
	})
	return result, err
}
