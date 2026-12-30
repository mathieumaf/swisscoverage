-- Where each municipality is, and in which canton, so that the API can say
-- how many sites each one has (decision 59). The boundaries come with the
-- program: the command that applies the migrations loads them, as the owner
-- of the schema, before the API starts. The tables hold one edition, the
-- latest loaded, and a new one replaces it.

CREATE TABLE boundary_edition (
    -- The year and month the boundaries are those of, such as 2027-01.
    edition   text        PRIMARY KEY CHECK (edition ~ '^\d{4}-\d{2}$'),
    -- The file published by swisstopo.
    source    text        NOT NULL,
    sha256    text        NOT NULL CHECK (sha256 ~ '^[0-9a-f]{64}$'),
    loaded_at timestamptz NOT NULL DEFAULT now()
);

-- A municipality, or a territory that belongs to none: a lake or a forest of
-- a canton, or what several municipalities own together. Together they cover
-- Switzerland.
CREATE TABLE territory (
    -- The federal number.
    number integer PRIMARY KEY,
    canton text    NOT NULL CHECK (canton ~ '^[A-Z]{2}$'),
    kind   text    NOT NULL CHECK (kind IN ('municipality', 'cantonal', 'common')),
    name   text    NOT NULL CHECK (name <> '')
);

-- The outline of a territory, cut into small pieces: finding the piece a
-- site is in reads far less than finding the whole outline.
CREATE TABLE territory_part (
    number  integer                 NOT NULL REFERENCES territory (number),
    outline geometry(Polygon, 2056) NOT NULL
);

-- Kept uncompressed: each site reads one, and undoing the compression takes
-- longer than reading it.
ALTER TABLE territory_part ALTER outline SET STORAGE EXTERNAL;

CREATE INDEX territory_part_outline ON territory_part USING gist (outline);
CREATE INDEX territory_part_number ON territory_part (number);

-- The API reads them. The import has nothing to do with them.
GRANT SELECT ON boundary_edition, territory, territory_part TO swisscoverage_api;
