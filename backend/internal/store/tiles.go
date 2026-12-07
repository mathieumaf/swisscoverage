package store

import (
	"context"
	"fmt"

	"github.com/mathieumaf/swisscoverage/backend/internal/store/query"
)

// The cells as vector tiles, which the map draws (decision 49): from
// CellTileCellsZoom, one feature per cell; below it, one per operator,
// station code and position, which says which bands and technologies are
// there.

// The zooms of the cells' tiles. Below CellTileMinZoom a tile would hold most
// of the country, and the map shows its stations instead; beyond
// CellTileMaxZoom a client draws the tiles of CellTileMaxZoom larger, since
// they hold every cell already.
const (
	CellTileMinZoom   = 6
	CellTileCellsZoom = 12
	CellTileMaxZoom   = 14
)

// TileID names a tile of the Web Mercator grid: its zoom, then its column
// from the west and its row from the north, each from 0 to 2^Z - 1.
type TileID struct {
	Z, X, Y int
}

// Valid says whether the tile is one that CellTile serves.
func (id TileID) Valid() bool {
	if id.Z < CellTileMinZoom || id.Z > CellTileMaxZoom {
		return false
	}
	size := 1 << id.Z
	return id.X >= 0 && id.X < size && id.Y >= 0 && id.Y < size
}

// CellTile is a vector tile of the cells of the operators' latest files.
type CellTile struct {
	// Snapshot is the one whose sites the cells were linked to, the latest.
	// It is nil before the first import, and Tile empty then.
	Snapshot *Snapshot
	// Tile is in Mapbox Vector Tile format, uncompressed. It is empty when
	// no cell is in the tile.
	Tile []byte
}

// CellTile returns a tile of the cells of the operators' latest files, each
// linked to its site among those of the latest snapshot. The tile holds the
// layer "cells" from CellTileCellsZoom, and "positions" below it.
func (s *Store) CellTile(ctx context.Context, id TileID) (CellTile, error) {
	if !id.Valid() {
		return CellTile{}, fmt.Errorf("no tile %d/%d/%d: zooms go from %d to %d",
			id.Z, id.X, id.Y, CellTileMinZoom, CellTileMaxZoom)
	}
	var result CellTile
	err := s.read(ctx, func(queries *query.Queries) error {
		var err error
		if result.Snapshot, err = latestSnapshot(ctx, queries); err != nil {
			return err
		}
		if result.Snapshot == nil {
			return nil
		}
		z, x, y := int32(id.Z), int32(id.X), int32(id.Y)
		if id.Z >= CellTileCellsZoom {
			// The stations' identifiers are written as text.
			if err := queries.WriteShortestFloats(ctx); err != nil {
				return fmt.Errorf("setting how numbers are written: %w", err)
			}
			result.Tile, err = queries.CellTile(ctx, query.CellTileParams{Z: z, X: x, Y: y})
		} else {
			result.Tile, err = queries.CellPositionTile(ctx, query.CellPositionTileParams{Z: z, X: x, Y: y})
		}
		if err != nil {
			return fmt.Errorf("making the tile %d/%d/%d: %w", id.Z, id.X, id.Y, err)
		}
		return nil
	})
	return result, err
}
