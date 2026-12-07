-- The cells of OFCOM's antenna database: each workbook loaded, whole, and
-- every cell the parser returns from it (decisions 40, 45 and 46). Cells have
-- no periods, and no stored link to a site: cell_site finds it when the API
-- reads (decisions 43 and 44).

-- One operator's workbook, as the archive's index of deliveries lists it.
CREATE TABLE cell_file (
    id         bigint  GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    operator   text    NOT NULL CHECK (operator IN ('swisscom', 'sunrise', 'salt')),
    -- The day of the state of the data, as OFCOM's file name gives it, and
    -- the day the file arrived.
    state_date date    NOT NULL,
    received   date    NOT NULL,
    -- The file's name in the archive.
    name       text    NOT NULL CHECK (name <> ''),
    -- The checksums of the archived file and of the file as OFCOM sent it
    -- (decision 41). Either one names the file: it is loaded once.
    sha256          text NOT NULL UNIQUE CHECK (sha256 ~ '^[0-9a-f]{64}$'),
    original_sha256 text NOT NULL UNIQUE CHECK (original_sha256 ~ '^[0-9a-f]{64}$'),
    -- The rows below the header that hold a value, and how many of them the
    -- parser returned as cells. The others were left out for their position
    -- and are counted, not stored.
    rows       integer NOT NULL CHECK (rows >= 0),
    cells      integer NOT NULL CHECK (cells >= 0 AND cells <= rows),
    loaded_at  timestamptz NOT NULL DEFAULT now(),
    CHECK (state_date <= received),
    -- Two files of one operator, state and day are a conflict a person
    -- settles (decision 45). This also orders an operator's files.
    UNIQUE (operator, state_date, received)
);

-- One cell the parser returned: a row of the sheet, with what the parser read
-- of it. A value left blank, or that the parser did not recognise, is NULL,
-- or '' for text. Rows may repeat each other (decision 40): the file and the
-- row name a cell.
CREATE TABLE cell (
    file_id      bigint  NOT NULL REFERENCES cell_file (id),
    -- The row of the sheet, the header being row 1.
    sheet_row    integer NOT NULL CHECK (sheet_row >= 2),
    address      text    NOT NULL,
    note         text    NOT NULL,
    -- Column C as written, and its two parts: the station code before the
    -- first space, and the cell after it.
    code         text    NOT NULL,
    station_code text    NOT NULL,
    cell_code    text    NOT NULL,
    -- Whole numbers, as long as the parser reads them.
    unit         bigint,
    standard     bigint,
    technology   text    CHECK (technology IN ('2G', '3G', '4G', '5G')),
    -- Column G. The file's operator is the one that counts; this one may be
    -- blank, or a name the parser did not know.
    operator     text    CHECK (operator IN ('swisscom', 'sunrise', 'salt', 'sbb', 'other')),
    frequency_khz bigint,
    band         text    CHECK (band IN ('700', '800', '900', '1400', '1800', '2100', '2600', '3600')),
    -- The position as delivered, in LV95 (EPSG:2056), in metres, and in
    -- WGS84 as PostGIS computes it, as for the stations.
    east         double precision NOT NULL,
    north        double precision NOT NULL,
    position     geometry(Point, 4326) NOT NULL GENERATED ALWAYS AS (
        ST_Transform(ST_SetSRID(ST_MakePoint(east, north), 2056), 4326)
    ) STORED,
    azimuth      double precision,
    horizontal_diagram text NOT NULL,
    vertical_diagram   text NOT NULL,
    height       double precision,
    altitude     double precision,
    canton       text    NOT NULL,
    commissioned date,
    adaptive     boolean,
    power_lock   boolean,
    sub_arrays   bigint,
    pci          bigint,
    start_of_operation date,
    installation_limit_value double precision,
    data_sheet_date date,
    data_sheet_exemption text CHECK (data_sheet_exemption IN ('low_power', 'tunnel')),
    kind         text    NOT NULL
        CHECK (kind IN ('outdoor', 'outdoor_low_power', 'indoor', 'tunnel', 'temporary', 'femtocell', 'unknown')),
    CHECK (data_sheet_date IS NULL OR data_sheet_exemption IS NULL),
    PRIMARY KEY (file_id, sheet_row)
);

-- A cell's site is found by its station code (cell_site), and the cells of a
-- site by the same code: both are index lookups.
CREATE INDEX cell_station_code ON cell (file_id, station_code);
CREATE INDEX station_operator_code ON station (operator, code);

-- The searches by area, as for the stations (0002): a rectangle in WGS84, and
-- a distance in metres on the ellipsoid.
CREATE INDEX cell_position ON cell USING gist (position);
CREATE INDEX cell_position_geography ON cell USING gist ((position::geography));

-- Each operator's latest file: the latest state, then the latest day
-- received (decision 45). An operator without a file has none.
--
-- A role given SELECT table by table needs it on this view and the next.
CREATE VIEW current_cell_file AS
SELECT f.id, f.operator, f.state_date, f.received, f.name, f.sha256, f.original_sha256,
       f.rows, f.cells, f.loaded_at
FROM cell_file f
WHERE NOT EXISTS (
    SELECT 1
    FROM cell_file newer
    WHERE newer.operator = f.operator
      AND (newer.state_date, newer.received) > (f.state_date, f.received)
);

-- The cells of each operator's latest file, with that file's operator, name
-- and days, and their position in WGS84, in degrees.
--
-- As current_station, it leaves the position as a geometry out: a query that
-- searches by position reads cell and current_cell_file for it.
CREATE VIEW current_cell AS
SELECT f.operator AS file_operator, f.name AS file_name, f.state_date, f.received,
       c.file_id, c.sheet_row, c.address, c.note, c.code, c.station_code, c.cell_code,
       c.unit, c.standard, c.technology, c.operator, c.frequency_khz, c.band,
       c.east, c.north,
       ST_Y(c.position)::float8 AS latitude, ST_X(c.position)::float8 AS longitude,
       c.azimuth, c.horizontal_diagram, c.vertical_diagram, c.height, c.altitude,
       c.canton, c.commissioned, c.adaptive, c.power_lock, c.sub_arrays, c.pci,
       c.start_of_operation, c.installation_limit_value, c.data_sheet_date,
       c.data_sheet_exemption, c.kind
FROM current_cell_file f
JOIN cell c ON c.file_id = f.id;

-- The site of a cell, as decision 43 finds it, among the sites the latest
-- snapshot shows: one of the cell's file's operator whose code is the cell's
-- station code, the nearest on the LV95 grid. One row, always: the site, its
-- position and its distance in metres; or none, and why, checked in this
-- order: 'empty_code', 'unknown_code' (no site has the code), 'too_far' (the
-- nearest is more than 100 m away), 'tie' (two are equally near).
--
-- Distances are compared squared, in decimal arithmetic, which is exact: the
-- order, the bound and a tie read one value, whatever the last bits of a
-- position with decimals. A position becomes a decimal of 15 significant
-- digits, about 10 nanometres in LV95: OFCOM gives whole metres.
CREATE FUNCTION cell_site(cell_operator text, cell_station_code text, cell_east float8, cell_north float8)
RETURNS TABLE (
    station_id    bigint,
    station_name  text,
    station_east  float8,
    station_north float8,
    distance      float8,
    no_site       text
)
LANGUAGE sql STABLE PARALLEL SAFE
AS $$
    SELECT CASE WHEN found.reason IS NULL THEN found.id END,
           CASE WHEN found.reason IS NULL THEN found.name END,
           CASE WHEN found.reason IS NULL THEN found.east END,
           CASE WHEN found.reason IS NULL THEN found.north END,
           CASE WHEN found.reason IS NULL THEN sqrt(found.squared)::float8 END,
           found.reason
    FROM (
        SELECT nearest.id, nearest.name, nearest.east, nearest.north, nearest.squared,
               CASE
                   WHEN cell_station_code = '' THEN 'empty_code'
                   WHEN nearest.id IS NULL THEN 'unknown_code'
                   WHEN nearest.squared > 100 * 100 THEN 'too_far'
                   WHEN nearest.sharing > 1 THEN 'tie'
               END AS reason
        FROM (VALUES (1)) AS one
        LEFT JOIN LATERAL (
            -- The two nearest are enough to see a tie.
            SELECT two.*, count(*) OVER (PARTITION BY two.squared) AS sharing
            FROM (
                SELECT measured.*, east_gap * east_gap + north_gap * north_gap AS squared
                FROM (
                    SELECT s.id, s.name, s.east, s.north,
                           s.east::numeric - cell_east::numeric AS east_gap,
                           s.north::numeric - cell_north::numeric AS north_gap
                    FROM station s
                    JOIN station_state st ON st.station_id = s.id AND st.valid_to IS NULL
                    WHERE s.operator = cell_operator
                      AND s.code = cell_station_code
                      AND cell_station_code <> ''
                ) measured
                ORDER BY squared, measured.id
                LIMIT 2
            ) two
            ORDER BY two.squared, two.id
            LIMIT 1
        ) nearest ON true
    ) found
$$;

-- The statistics of the new index on station, for a database that already
-- holds sites.
ANALYZE station;

-- The API reads the files and their cells, and finds their sites through
-- cell_site, which reads as the role that calls it.
GRANT SELECT ON cell_file, cell, current_cell_file, current_cell TO swisscoverage_api;

-- The import adds files and their cells, and changes nothing once added. It
-- reads the files, to refuse one loaded already.
GRANT SELECT, INSERT ON cell_file TO swisscoverage_ingest;
GRANT INSERT ON cell TO swisscoverage_ingest;
