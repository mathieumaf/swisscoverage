package api

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/mathieumaf/swisscoverage/backend/internal/store"
)

// The cells as vector tiles, for the map (decision 49).

// TileContentType is the media type of a Mapbox Vector Tile.
const TileContentType = "application/vnd.mapbox-vector-tile"

// TileAttribution is the credit for what a tile shows, which its binary body
// cannot carry: the antenna database for the cells, and the public file for
// the stations they are linked to. It is sent in the header Attribution.
const TileAttribution = CellAttribution + "; stations: " + Attribution

const tilePath = "/v1/cells/tiles/{z}/{x}/{y}"

// How many tiles below store.CellTileCellsZoom are made at once. Each groups
// the cells of up to the whole country, for up to about 2 s of database
// time, so they wait for each other rather than take every connection of
// the pool, which the other answers and the readiness probe share.
const wideTileBuilds = 2

func registerTiles(humaAPI huma.API, h handlers) {
	huma.Register(humaAPI, huma.Operation{
		OperationID: "get-cell-tile",
		Method:      http.MethodGet,
		Path:        tilePath,
		Summary:     "The cells as a vector tile",
		Description: fmt.Sprintf("A tile of the cells of the operators' latest files, for a map, in "+
			"Mapbox Vector Tile format (version 2.1), extent 4096, in the Web Mercator grid "+
			"(EPSG:3857) that MapLibre and most maps use. Zooms go from %d to %d; a map draws the "+
			"tiles of zoom %d beyond it. A tile also holds the points within 64 units of its edges. "+
			"A tile without cells is empty, and properties a cell does not have are left out. "+
			"From zoom %d, the layer `cells` holds one point per cell, at its own position: "+
			"`operator`, the file's operator; `file` and `received`, the file's name and the day it "+
			"was received, which with `row`, the cell's row in it, identify the cell; `band`; "+
			"`technology`; `azimuth`, in degrees; `kind`; and `stationId`, its station among the "+
			"sites of the latest snapshot, as GET /v1/stations/{id} reads it, or `noStation`, why it "+
			"has none. Below zoom %d, the layer `positions` holds one point per operator, station "+
			"code and position of cells: `operator`; `file`; `received`; `cells`, how many; "+
			"`band700` to `band3600` and `technology2G` to `technology5G`, true for each band and "+
			"each technology one of them has, not necessarily the same one; and `noStation`, why "+
			"they have no station, when they have none. A tile cannot say which operators have no "+
			"file: GET /v1/cells/files does, and gives the file each operator's cells come from. "+
			"The header `Attribution` gives the credit for the data, and `Snapshot` the snapshot "+
			"whose sites the cells were linked to. Before the first snapshot, the answer is 503, "+
			"as for the other answers that link cells to stations. Below zoom %d, a few tiles "+
			"are made at once, and the others wait their turn, within the time a request may take: "+
			"when it is up, the answer is 503.",
			store.CellTileMinZoom, store.CellTileMaxZoom, store.CellTileMaxZoom,
			store.CellTileCellsZoom, store.CellTileCellsZoom, store.CellTileCellsZoom),
		Tags:   []string{"Cells"},
		Errors: []int{http.StatusUnprocessableEntity, http.StatusServiceUnavailable},
		Responses: map[string]*huma.Response{
			"200": {
				Description: "The tile, possibly empty.",
				// Bytes of that type, without a schema: OpenAPI 3.1's way to
				// describe a binary body.
				Content: map[string]*huma.MediaType{TileContentType: {}},
			},
		},
	}, h.getCellTile)

	// Described as the headers of caching are, rather than in its schema.
	ok := humaAPI.OpenAPI().Paths[tilePath].Get.Responses["200"]
	ok.Headers["Attribution"].Description = "The credit for the data the tile shows: OFCOM's antenna " +
		"database, obtained under the Freedom of Information Act, for the cells, and OFCOM's public " +
		"file for the stations."
	ok.Headers["Snapshot"].Description = "The publication time of the snapshot whose sites the " +
		"cells were linked to: the latest. A cell's `stationId` is one of its sites. The ETag " +
		"follows the tile's bytes only, so a new snapshot may leave it unchanged: a 304 gives the " +
		"current snapshot too."
	ok.Headers["Snapshot"].Schema.Format = "date-time"
}

type getCellTileInput struct {
	Z int `path:"z" minimum:"6" maximum:"14" example:"14" doc:"The zoom."`
	X int `path:"x" minimum:"0" maximum:"16383" example:"8530" doc:"The column, from 0 at 180° west, eastwards, below 2 to the power z."`
	Y int `path:"y" minimum:"0" maximum:"16383" example:"5767" doc:"The row, from 0 at about 85.05° north, southwards, below 2 to the power z."`
}

// Resolve checks what the tags on the fields cannot say: a column and a row
// within the zoom's grid.
func (input *getCellTileInput) Resolve(huma.Context) []error {
	if input.Z < store.CellTileMinZoom || input.Z > store.CellTileMaxZoom {
		// Refused by the tag on z, whose error says it. A shift by a
		// negative zoom would panic.
		return nil
	}
	var errs []error
	size := 1 << input.Z
	// A value beyond the largest grid is refused by its tag already.
	largest := 1 << store.CellTileMaxZoom
	if input.X >= size && input.X < largest {
		errs = append(errs, &huma.ErrorDetail{
			Message:  fmt.Sprintf("at zoom %d, x is below %d", input.Z, size),
			Location: "path.x", Value: input.X,
		})
	}
	if input.Y >= size && input.Y < largest {
		errs = append(errs, &huma.ErrorDetail{
			Message:  fmt.Sprintf("at zoom %d, y is below %d", input.Z, size),
			Location: "path.y", Value: input.Y,
		})
	}
	return errs
}

type getCellTileOutput struct {
	ContentType string `header:"Content-Type" hidden:"true"`
	Attribution string `header:"Attribution"`
	Snapshot    string `header:"Snapshot"`
	Body        []byte
}

func (h handlers) getCellTile(ctx context.Context, input *getCellTileInput) (*getCellTileOutput, error) {
	if input.Z < store.CellTileCellsZoom {
		select {
		case h.wideTiles <- struct{}{}:
			defer func() { <-h.wideTiles }()
		case <-ctx.Done():
			return nil, h.internal(ctx, fmt.Errorf("waiting to make a tile: %w", ctx.Err()))
		}
	}
	tile, err := h.data.CellTile(ctx, store.TileID{Z: input.Z, X: input.X, Y: input.Y})
	if err != nil {
		return nil, h.internal(ctx, err)
	}
	if tile.Snapshot == nil {
		return nil, noSnapshot()
	}
	return &getCellTileOutput{
		ContentType: TileContentType,
		Attribution: TileAttribution,
		Snapshot:    tile.Snapshot.PublishedAt.UTC().Format(time.RFC3339Nano),
		Body:        tile.Tile,
	}, nil
}
