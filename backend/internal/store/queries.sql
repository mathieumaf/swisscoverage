-- Every query the store runs. `go generate ./...` turns this file into the
-- Go code of the query package; the store package is its only caller.

-- name: LockImport :exec
-- One import at a time. The lock is released when the transaction ends.
SELECT pg_advisory_xact_lock(7765190042);

-- name: ListSnapshots :many
SELECT published_at, sha256, sites, loaded_at
FROM snapshot
ORDER BY published_at;

-- name: CountCurrentStations :one
-- The sites that the latest snapshot loaded shows.
SELECT count(*) FROM station_state WHERE valid_to IS NULL;

-- name: InsertSnapshot :exec
INSERT INTO snapshot (published_at, sha256, sites)
VALUES (@published_at, @sha256, @sites);

-- name: ClearIncomingStations :exec
TRUNCATE incoming_station;

-- name: CopyIncomingStations :copyfrom
INSERT INTO incoming_station (
    name, operator, code, east, north,
    kind, power_class, technologies, adaptive, permit_type, permit_date,
    installation_limit_value
) VALUES (
    $1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12
);

-- name: InsertNewStations :execrows
-- A label at a position that was never seen is a new site.
INSERT INTO station (name, operator, code, east, north, first_seen)
SELECT i.name, i.operator, i.code, i.east, i.north, @published_at
FROM incoming_station i
WHERE NOT EXISTS (
    SELECT 1
    FROM station s
    WHERE s.name = i.name AND s.east = i.east AND s.north = i.north
);

-- name: CloseOutdatedStates :execrows
-- Ends the current state of every site that left the file, or whose
-- published values are no longer the ones recorded.
UPDATE station_state st
SET valid_to = @published_at
FROM station s
LEFT JOIN incoming_station i
    ON i.name = s.name AND i.east = s.east AND i.north = s.north
WHERE st.station_id = s.id
  AND st.valid_to IS NULL
  AND (
      i.name IS NULL
      OR (st.kind, st.power_class, st.technologies, st.adaptive,
          st.permit_type, st.permit_date, st.installation_limit_value)
         IS DISTINCT FROM
         (i.kind, i.power_class, i.technologies, i.adaptive,
          i.permit_type, i.permit_date, i.installation_limit_value)
  );

-- name: OpenNewStates :execrows
-- Starts a state for every site of the file that has no current one: new
-- sites, sites that came back, and sites whose state was just ended.
INSERT INTO station_state (
    station_id, valid_from, kind, power_class, technologies, adaptive,
    permit_type, permit_date, installation_limit_value
)
SELECT s.id, @published_at, i.kind, i.power_class, i.technologies, i.adaptive,
       i.permit_type, i.permit_date, i.installation_limit_value
FROM incoming_station i
JOIN station s
    ON s.name = i.name AND s.east = i.east AND s.north = i.north
WHERE NOT EXISTS (
    SELECT 1
    FROM station_state st
    WHERE st.station_id = s.id AND st.valid_to IS NULL
);

-- name: ListChanges :many
-- The sites that are not the same at two moments: published at one and not
-- at the other, or published at both with different values. A site that
-- changed and changed back in between is not listed. Each comes with what was
-- published of it at both; where it was not, those columns are null.
WITH before AS (
    SELECT st.*
    FROM station_state st
    WHERE st.valid_from <= @from_time
      AND (st.valid_to IS NULL OR st.valid_to > @from_time)
), after AS (
    SELECT st.*
    FROM station_state st
    WHERE st.valid_from <= @to_time
      AND (st.valid_to IS NULL OR st.valid_to > @to_time)
)
SELECT s.name, s.operator, s.code, s.east, s.north,
       ST_Y(s.position)::float8 AS latitude, ST_X(s.position)::float8 AS longitude,
       s.first_seen,
       b.kind AS before_kind, b.power_class AS before_power_class,
       b.technologies AS before_technologies, b.adaptive AS before_adaptive,
       b.permit_type AS before_permit_type, b.permit_date AS before_permit_date,
       b.installation_limit_value AS before_installation_limit_value,
       a.kind AS after_kind, a.power_class AS after_power_class,
       a.technologies AS after_technologies, a.adaptive AS after_adaptive,
       a.permit_type AS after_permit_type, a.permit_date AS after_permit_date,
       a.installation_limit_value AS after_installation_limit_value,
       (CASE
            WHEN b.id IS NULL THEN 'appeared'
            WHEN a.id IS NULL THEN 'disappeared'
            ELSE 'changed'
        END)::text AS change
FROM station s
LEFT JOIN before b ON b.station_id = s.id
LEFT JOIN after a ON a.station_id = s.id
WHERE (b.id IS NULL AND a.id IS NOT NULL)
   OR (b.id IS NOT NULL AND a.id IS NULL)
   OR (b.id IS NOT NULL AND a.id IS NOT NULL
       AND (b.kind, b.power_class, b.technologies, b.adaptive,
            b.permit_type, b.permit_date, b.installation_limit_value)
           IS DISTINCT FROM
           (a.kind, a.power_class, a.technologies, a.adaptive,
            a.permit_type, a.permit_date, a.installation_limit_value))
ORDER BY s.name, s.east, s.north;

-- The queries below are the API's. They only read, and each request runs
-- them in one read-only transaction, so that it sees one snapshot.

-- name: LatestSnapshot :many
-- The snapshot whose stations are published now. No row before the first
-- import.
SELECT published_at, sha256, sites
FROM snapshot
ORDER BY published_at DESC
LIMIT 1;

-- name: ListSnapshotsPage :many
-- The snapshots, newest first, with how many there are in all.
SELECT published_at, sha256, sites, count(*) OVER () AS total
FROM snapshot
ORDER BY published_at DESC
LIMIT @row_limit OFFSET @row_offset;

-- name: SnapshotOfDay :many
-- The snapshot that held at the end of a day in Switzerland: the last one
-- published that day or before. No row when the first came later.
SELECT published_at, sha256, sites
FROM snapshot
WHERE (published_at AT TIME ZONE 'Europe/Zurich')::date <= @day::date
ORDER BY published_at DESC
LIMIT 1;

-- name: FirstSnapshotDay :many
-- The day, in Switzerland, of the first snapshot. No row before the first
-- import.
SELECT (published_at AT TIME ZONE 'Europe/Zurich')::date AS day
FROM snapshot
ORDER BY published_at
LIMIT 1;

-- name: ListCurrentStations :many
-- Every site the latest snapshot shows, with what it shows of it.
SELECT sqlc.embed(cs)
FROM current_station cs
ORDER BY cs.name, cs.east, cs.north;

-- name: SearchStationsInBox :many
-- The sites the latest snapshot shows inside a rectangle in WGS84, edges
-- included, that match every filter. An empty filter matches every site; a
-- site matches the technologies when it has one of them.
SELECT sqlc.embed(cs), count(*) OVER () AS total
FROM station s
JOIN current_station cs ON cs.id = s.id
-- The index finds the boxes that overlap, which it rounds outward; the
-- coordinates then decide exactly. A rectangle may be a line or a point.
WHERE s.position && ST_MakeEnvelope(@west::float8, @south::float8, @east::float8, @north::float8, 4326)
  AND ST_X(s.position) BETWEEN @west::float8 AND @east::float8
  AND ST_Y(s.position) BETWEEN @south::float8 AND @north::float8
  AND (cardinality(@operators::text[]) = 0 OR cs.operator = ANY (@operators::text[]))
  AND (cardinality(@kinds::text[]) = 0 OR cs.kind = ANY (@kinds::text[]))
  AND (cardinality(@power_classes::text[]) = 0 OR cs.power_class = ANY (@power_classes::text[]))
  AND (cardinality(@technologies::text[]) = 0 OR cs.technologies && @technologies::text[])
ORDER BY cs.name, cs.east, cs.north
LIMIT @row_limit OFFSET @row_offset;

-- name: SearchStationsAround :many
-- The sites the latest snapshot shows within a distance of a point in WGS84,
-- nearest first, that match every filter as in SearchStationsInBox.
-- Distances are in metres, on the ellipsoid.
SELECT sqlc.embed(cs),
       ST_Distance(s.position::geography, center.point)::float8 AS distance,
       count(*) OVER () AS total
FROM station s
JOIN current_station cs ON cs.id = s.id
CROSS JOIN (
    SELECT ST_SetSRID(ST_MakePoint(@longitude::float8, @latitude::float8), 4326)::geography AS point
) center
WHERE ST_DWithin(s.position::geography, center.point, @radius::float8)
  AND (cardinality(@operators::text[]) = 0 OR cs.operator = ANY (@operators::text[]))
  AND (cardinality(@kinds::text[]) = 0 OR cs.kind = ANY (@kinds::text[]))
  AND (cardinality(@power_classes::text[]) = 0 OR cs.power_class = ANY (@power_classes::text[]))
  AND (cardinality(@technologies::text[]) = 0 OR cs.technologies && @technologies::text[])
ORDER BY distance, cs.name, cs.east, cs.north
LIMIT @row_limit OFFSET @row_offset;

-- name: GetStation :many
-- One site, found by its label and its position as published.
SELECT s.id, s.name, s.operator, s.code, s.east, s.north,
       ST_Y(s.position)::float8 AS latitude, ST_X(s.position)::float8 AS longitude,
       s.first_seen,
       EXISTS (
           SELECT 1 FROM station_state st WHERE st.station_id = s.id AND st.valid_to IS NULL
       ) AS published
FROM station s
WHERE s.name = @name AND s.east = @east AND s.north = @north;

-- name: ListStationStates :many
-- What was published of one site, period by period, the latest first, with
-- how many periods there are in all.
SELECT valid_from, valid_to, kind, power_class, technologies, adaptive,
       permit_type, permit_date, installation_limit_value,
       count(*) OVER () AS total
FROM station_state
WHERE station_id = @station_id
ORDER BY valid_from DESC
LIMIT @row_limit OFFSET @row_offset;

-- name: CountCurrentStationsBy :many
-- How many sites the latest snapshot shows for each operator, kind, power
-- class and technology. Values no site has are absent. A site counts once
-- for each of its technologies.
SELECT 'operator'::text AS dimension, s.operator AS value, count(*) AS stations
FROM station s
JOIN station_state st ON st.station_id = s.id AND st.valid_to IS NULL
GROUP BY s.operator
UNION ALL
SELECT 'kind'::text, st.kind, count(*)
FROM station_state st
WHERE st.valid_to IS NULL
GROUP BY st.kind
UNION ALL
SELECT 'power_class'::text, st.power_class, count(*)
FROM station_state st
WHERE st.valid_to IS NULL
GROUP BY st.power_class
UNION ALL
SELECT 'technology'::text, technology, count(*)
FROM station_state st, unnest(st.technologies) AS technology
WHERE st.valid_to IS NULL
GROUP BY technology;

-- name: ListStationCountChanges :many
-- By how much each snapshot changed the number of sites of each operator, in
-- all (an empty technology) and for each technology. Added up from the first
-- snapshot on, they give the counts of every one, without reading each
-- snapshot's sites. A count that a snapshot left as it was has no row.
SELECT change.published_at::timestamptz AS published_at, s.operator,
       technology::text AS technology, sum(change.sites)::bigint AS change
FROM (
    SELECT station_id, technologies, valid_from AS published_at, 1 AS sites
    FROM station_state
    UNION ALL
    SELECT station_id, technologies, valid_to, -1
    FROM station_state
    WHERE valid_to IS NOT NULL
) change
JOIN station s ON s.id = change.station_id
CROSS JOIN LATERAL unnest(change.technologies || ''::text) AS technology
GROUP BY change.published_at, s.operator, technology
HAVING sum(change.sites) <> 0
ORDER BY change.published_at;

-- The boundaries of the municipalities (decision 59).

-- name: LockBoundaries :exec
-- One load at a time. The lock is released when the transaction ends.
SELECT pg_advisory_xact_lock(7765190043);

-- name: GetBoundaryEdition :one
SELECT edition, source, sha256 FROM boundary_edition ORDER BY edition DESC LIMIT 1;

-- name: ClearTerritoryParts :exec
DELETE FROM territory_part;

-- name: ClearTerritories :exec
DELETE FROM territory;

-- name: ClearBoundaryEditions :exec
DELETE FROM boundary_edition;

-- name: InsertBoundaryEdition :exec
INSERT INTO boundary_edition (edition, source, sha256) VALUES (@edition, @source, @sha256);

-- name: InsertTerritory :batchexec
-- The outline is a multipolygon as TWKB, in LV95.
WITH added AS (
    INSERT INTO territory (number, canton, kind, name)
    VALUES (@number, @canton, @kind, @name)
    RETURNING number
)
INSERT INTO territory_part (number, outline)
SELECT added.number, ST_Subdivide(ST_SetSRID(ST_GeomFromTWKB(@outline::bytea), 2056), 128)
FROM added;

-- name: ListTerritories :many
SELECT number, canton, kind, name FROM territory ORDER BY number;

-- name: DisableJIT :exec
-- Until the transaction ends. Compiling the next query takes 0.3 s and saves
-- none: its time goes into looking up the index.
SELECT set_config('jit', 'off', true);

-- name: CountCurrentStationsByTerritory :many
-- How many sites of each operator the latest snapshot shows in each
-- territory, in all (an empty technology) and for each technology. A site
-- outside Switzerland counts under number 0, which no territory has. On the
-- line between two territories, a site is in the one of the lower number, so
-- that it counts once.
SELECT coalesce(place.number, 0)::integer AS number, s.operator,
       technology::text AS technology, count(*) AS stations
FROM station s
JOIN station_state st ON st.station_id = s.id AND st.valid_to IS NULL
LEFT JOIN LATERAL (
    SELECT p.number
    FROM territory_part p
    WHERE ST_Intersects(p.outline, ST_SetSRID(ST_MakePoint(s.east, s.north), 2056))
    ORDER BY p.number
    LIMIT 1
) place ON true
CROSS JOIN LATERAL unnest(st.technologies || ''::text) AS technology
GROUP BY 1, 2, 3;

-- The cells of OFCOM's antenna database, file by file (decision 46).

-- name: ListCellFiles :many
-- Every file loaded, by operator, then state and day received.
SELECT operator, state_date, received, name, sha256, original_sha256, rows, cells, loaded_at
FROM cell_file
ORDER BY operator, state_date, received;

-- name: FindCellFiles :many
-- The files loaded that a file repeats or conflicts with: those either of its
-- checksums names, and the one of its operator, state and day received.
SELECT operator, state_date, received, name, sha256, original_sha256
FROM cell_file
WHERE sha256 IN (@sha256::text, @original_sha256::text)
   OR original_sha256 IN (@sha256::text, @original_sha256::text)
   OR (operator = @operator AND state_date = @state_date AND received = @received)
ORDER BY operator, state_date, received;

-- name: InsertCellFile :one
INSERT INTO cell_file (operator, state_date, received, name, sha256, original_sha256, rows, cells)
VALUES (@operator, @state_date, @received, @name, @sha256, @original_sha256, @rows, @cells)
RETURNING id;

-- name: CopyCells :copyfrom
INSERT INTO cell (
    file_id, sheet_row, address, note, code, station_code, cell_code,
    unit, standard, technology, operator, frequency_khz, band, east, north,
    azimuth, horizontal_diagram, vertical_diagram, height, altitude, canton,
    commissioned, adaptive, power_lock, sub_arrays, pci, start_of_operation,
    installation_limit_value, data_sheet_date, data_sheet_exemption, kind
) VALUES (
    $1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16,
    $17, $18, $19, $20, $21, $22, $23, $24, $25, $26, $27, $28, $29, $30, $31
);

-- The queries below are the API's, read as the stations' are. The cells are
-- those of each operator's latest file, linked to the sites of the latest
-- snapshot by cell_site (decision 44).

-- name: LatestCellFiles :many
-- Each operator's latest file: the latest state, then day received. An
-- operator without a file has no row.
SELECT operator, state_date, received, name, sha256, original_sha256, rows, cells
FROM current_cell_file
ORDER BY operator;

-- name: ListCellFilesPage :many
-- The files loaded, by operator, then the latest state and day received
-- first, with how many there are in all.
SELECT operator, state_date, received, name, sha256, original_sha256, rows, cells,
       count(*) OVER () AS total
FROM cell_file
ORDER BY operator, state_date DESC, received DESC
LIMIT @row_limit OFFSET @row_offset;

-- name: CountCurrentCells :many
-- How many cells of each technology each operator's latest file holds. A
-- technology without a cell has no row, and neither have the cells that state
-- none.
SELECT file_operator, technology::text AS technology, count(*) AS cells
FROM current_cell
WHERE technology IS NOT NULL
GROUP BY file_operator, technology;

-- name: ListCurrentCells :many
-- A batch of the cells of an operator's latest file: those after a row, by
-- row. The file is found first, so that the primary key gives the rows in
-- their order.
SELECT sqlc.embed(cc)
FROM current_cell cc
WHERE cc.file_id = (SELECT f.id FROM current_cell_file f WHERE f.operator = @operator::text)
  AND cc.sheet_row > @after::integer
ORDER BY cc.sheet_row
LIMIT @row_limit;

-- name: ListCurrentCellSites :many
-- The site, or why there is none, of each station code and position that the
-- cells of an operator's latest file have. Cells share them, ten to one, so
-- cell_site runs a tenth of the times it would for each cell.
SELECT place.station_code, place.east, place.north,
       -- As in SearchCellsInBox: when no_site is not empty, the four before
       -- it mean nothing.
       coalesce(site.station_name::text, '')::text AS station_name,
       coalesce(site.station_east::float8, 0)::float8 AS station_east,
       coalesce(site.station_north::float8, 0)::float8 AS station_north,
       coalesce(site.distance::float8, 0)::float8 AS distance,
       coalesce(site.no_site::text, '')::text AS no_site
FROM (
    SELECT DISTINCT cc.station_code, cc.east, cc.north
    FROM current_cell cc
    WHERE cc.file_operator = @operator::text
) place
CROSS JOIN LATERAL cell_site(@operator::text, place.station_code, place.east, place.north)
    AS site (station_id, station_name, station_east, station_north, distance, no_site);

-- name: ListStationCells :many
-- The cells whose site is the given one, by row in their file, with their
-- distance to it on the LV95 grid, in metres, and how many there are in all.
-- Only the cells of the site's operator and code can be its own: the index
-- on the code finds them, and cell_site keeps those whose nearest site it is.
SELECT sqlc.embed(cc), site.distance::float8 AS distance, count(*) OVER () AS total
FROM current_cell cc
CROSS JOIN LATERAL cell_site(cc.file_operator, cc.station_code, cc.east, cc.north)
    AS site (station_id, station_name, station_east, station_north, distance, no_site)
WHERE cc.file_operator = @operator::text
  AND cc.station_code = @code::text
  AND site.station_id = @station_id::bigint
ORDER BY cc.sheet_row
LIMIT @row_limit OFFSET @row_offset;

-- name: SearchCellsInBox :many
-- The cells whose own position is inside a rectangle in WGS84, edges
-- included, that match every filter, by operator, then row in their file. An
-- empty filter matches every cell; a cell without a band or a technology
-- matches only a filter left empty. Each comes with its site, or why it has
-- none: cell_site runs for the page's cells only.
SELECT sqlc.embed(cc),
       -- When no_site is not empty, the cell has no site, and the four before it
       -- mean nothing.
       coalesce(site.station_name::text, '')::text AS station_name,
       coalesce(site.station_east::float8, 0)::float8 AS station_east,
       coalesce(site.station_north::float8, 0)::float8 AS station_north,
       coalesce(site.distance::float8, 0)::float8 AS distance,
       coalesce(site.no_site::text, '')::text AS no_site,
       page.total
FROM (
    SELECT c.file_id, c.sheet_row, count(*) OVER () AS total
    FROM cell c
    JOIN current_cell_file f ON f.id = c.file_id
    -- As for the stations: the index finds the boxes that overlap, and the
    -- coordinates then decide exactly.
    WHERE c.position && ST_MakeEnvelope(@west::float8, @south::float8, @east::float8, @north::float8, 4326)
      AND ST_X(c.position) BETWEEN @west::float8 AND @east::float8
      AND ST_Y(c.position) BETWEEN @south::float8 AND @north::float8
      AND (cardinality(@operators::text[]) = 0 OR f.operator = ANY (@operators::text[]))
      AND (cardinality(@bands::text[]) = 0 OR c.band = ANY (@bands::text[]))
      AND (cardinality(@technologies::text[]) = 0 OR c.technology = ANY (@technologies::text[]))
      AND (cardinality(@kinds::text[]) = 0 OR c.kind = ANY (@kinds::text[]))
    ORDER BY f.operator, c.sheet_row
    LIMIT @row_limit OFFSET @row_offset
) page
JOIN current_cell cc ON cc.file_id = page.file_id AND cc.sheet_row = page.sheet_row
CROSS JOIN LATERAL cell_site(cc.file_operator, cc.station_code, cc.east, cc.north)
    AS site (station_id, station_name, station_east, station_north, distance, no_site)
ORDER BY cc.file_operator, cc.sheet_row;

-- name: SearchCellsAround :many
-- The cells whose own position is within a distance of a point in WGS84,
-- nearest first, then by operator and row in their file, that match every
-- filter as in SearchCellsInBox. Distances are in metres, on the ellipsoid.
SELECT sqlc.embed(cc),
       -- When no_site is not empty, the cell has no site, and the four before it
       -- mean nothing.
       coalesce(site.station_name::text, '')::text AS station_name,
       coalesce(site.station_east::float8, 0)::float8 AS station_east,
       coalesce(site.station_north::float8, 0)::float8 AS station_north,
       coalesce(site.distance::float8, 0)::float8 AS distance,
       coalesce(site.no_site::text, '')::text AS no_site,
       page.from_center, page.total
FROM (
    SELECT c.file_id, c.sheet_row,
           ST_Distance(c.position::geography, center.point)::float8 AS from_center,
           count(*) OVER () AS total
    FROM cell c
    JOIN current_cell_file f ON f.id = c.file_id
    CROSS JOIN (
        SELECT ST_SetSRID(ST_MakePoint(@longitude::float8, @latitude::float8), 4326)::geography AS point
    ) center
    WHERE ST_DWithin(c.position::geography, center.point, @radius::float8)
      AND (cardinality(@operators::text[]) = 0 OR f.operator = ANY (@operators::text[]))
      AND (cardinality(@bands::text[]) = 0 OR c.band = ANY (@bands::text[]))
      AND (cardinality(@technologies::text[]) = 0 OR c.technology = ANY (@technologies::text[]))
      AND (cardinality(@kinds::text[]) = 0 OR c.kind = ANY (@kinds::text[]))
    ORDER BY from_center, f.operator, c.sheet_row
    LIMIT @row_limit OFFSET @row_offset
) page
JOIN current_cell cc ON cc.file_id = page.file_id AND cc.sheet_row = page.sheet_row
CROSS JOIN LATERAL cell_site(cc.file_operator, cc.station_code, cc.east, cc.north)
    AS site (station_id, station_name, station_east, station_north, distance, no_site)
ORDER BY page.from_center, cc.file_operator, cc.sheet_row;

-- The cells' vector tiles (decision 49), in Mapbox Vector Tile format, as
-- the map draws them. A tile is z/x/y in the Web Mercator grid
-- (EPSG:3857), as ST_TileEnvelope reads it. Each holds the points within 64
-- units of its edges too (of 4096), so that what a client draws around a
-- point near an edge is not cut off. ST_AsMVT reads its features in a set
-- order, so that one tile is always the same bytes, and its ETag the same.
-- A file is named by its name and the day it was received: a correction of
-- the same state has the same name.

-- name: WriteShortestFloats :exec
-- A number written as text, for the rest of the transaction, is the
-- shortest that reads back as the same number, as Go's strconv writes it
-- with -1 digits: the identifier of a station that a tile builds is the
-- API's. Without exponent, too, for numbers between 1e-4 and 1e15, which a
-- position in LV95 always is.
SELECT set_config('extra_float_digits', '1', true);

-- name: CellTile :one
-- From zoom 12: one feature per cell of the operators' latest files whose own
-- position is in the tile, by operator then row in their file, with its
-- site among those of the latest snapshot, or why it has none. A value the
-- file leaves blank is left out of the feature.
WITH bounds AS (
    SELECT ST_TileEnvelope(@z::int, @x::int, @y::int) AS tile,
           ST_Transform(ST_TileEnvelope(@z::int, @x::int, @y::int, margin => 64.0 / 4096), 4326) AS area
)
SELECT coalesce(
           ST_AsMVT(feature, 'cells', 4096, 'geom' ORDER BY feature.operator, feature.row),
           ''::bytea
       )::bytea AS tile
FROM (
    SELECT ST_AsMVTGeom(ST_Transform(c.position, 3857), bounds.tile, 4096, 64, true) AS geom,
           f.operator, f.name AS file, to_char(f.received, 'YYYY-MM-DD') AS received,
           c.sheet_row AS row, c.band, c.technology, c.azimuth, c.kind,
           site.station_east::text || '_' || site.station_north::text || '_' || site.station_name
               AS "stationId",
           site.no_site AS "noStation"
    FROM bounds
    -- The tile's rectangle in WGS84 is a rectangle in degrees too: the
    -- index on the position finds the cells in it.
    JOIN cell c ON c.position && bounds.area
    JOIN current_cell_file f ON f.id = c.file_id
    CROSS JOIN LATERAL cell_site(f.operator, c.station_code, c.east, c.north)
        AS site (station_id, station_name, station_east, station_north, distance, no_site)
) feature
WHERE feature.geom IS NOT NULL;

-- name: CellPositionTile :one
-- Below zoom 12: one feature per operator, station code and position of the
-- cells of the operators' latest files in the tile. It says how many cells
-- are there, in which bands and technologies, and why they have no site,
-- when they have none: the cells of one code at one position share their
-- site. A band and a technology may be those of two different cells.
WITH bounds AS (
    SELECT ST_TileEnvelope(@z::int, @x::int, @y::int) AS tile,
           ST_Transform(ST_TileEnvelope(@z::int, @x::int, @y::int, margin => 64.0 / 4096), 4326) AS area
), grouped AS (
    SELECT f.operator, f.name AS file, f.received, c.station_code, c.east, c.north,
           count(*)::int AS cells,
           bool_or(c.band = '700') AS band700, bool_or(c.band = '800') AS band800,
           bool_or(c.band = '900') AS band900, bool_or(c.band = '1400') AS band1400,
           bool_or(c.band = '1800') AS band1800, bool_or(c.band = '2100') AS band2100,
           bool_or(c.band = '2600') AS band2600, bool_or(c.band = '3600') AS band3600,
           bool_or(c.technology = '2G') AS technology2g, bool_or(c.technology = '3G') AS technology3g,
           bool_or(c.technology = '4G') AS technology4g, bool_or(c.technology = '5G') AS technology5g
    FROM bounds
    JOIN cell c ON c.position && bounds.area
    JOIN current_cell_file f ON f.id = c.file_id
    GROUP BY f.operator, f.name, f.received, c.station_code, c.east, c.north
)
-- By every value of the feature, its point first: features that could come
-- in either order are the same bytes.
SELECT coalesce(ST_AsMVT(feature, 'positions', 4096, 'geom' ORDER BY feature), ''::bytea)::bytea AS tile
FROM (
    SELECT ST_AsMVTGeom(
               ST_Transform(ST_SetSRID(ST_MakePoint(g.east, g.north), 2056), 3857),
               bounds.tile, 4096, 64, true
           ) AS geom,
           g.operator, g.file, to_char(g.received, 'YYYY-MM-DD') AS received, g.cells,
           -- Only the bands and technologies that are there: a property
           -- left out is one the cells do not have.
           nullif(g.band700, false) AS "band700", nullif(g.band800, false) AS "band800",
           nullif(g.band900, false) AS "band900", nullif(g.band1400, false) AS "band1400",
           nullif(g.band1800, false) AS "band1800", nullif(g.band2100, false) AS "band2100",
           nullif(g.band2600, false) AS "band2600", nullif(g.band3600, false) AS "band3600",
           nullif(g.technology2g, false) AS "technology2G", nullif(g.technology3g, false) AS "technology3G",
           nullif(g.technology4g, false) AS "technology4G", nullif(g.technology5g, false) AS "technology5G",
           site.no_site AS "noStation"
    FROM bounds
    CROSS JOIN grouped g
    CROSS JOIN LATERAL cell_site(g.operator, g.station_code, g.east, g.north)
        AS site (station_id, station_name, station_east, station_north, distance, no_site)
) feature
WHERE feature.geom IS NOT NULL;
