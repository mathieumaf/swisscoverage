-- A role for each program that connects (docs/architecture.md). The
-- migrations run as the owner of the schema, which may change it. The import
-- connects as swisscoverage_ingest, which writes the data and nothing else,
-- and the API as swisscoverage_api, which only reads. The website and the
-- MCP server have none.
--
-- The roles are created here without a password, unable to log in: whoever
-- sets the database up lets them log in (locally, deploy/local-roles.sql).
-- Creating a role needs a right the owner of the schema may not have: where
-- that is so, whoever sets the database up creates both roles first, and
-- the two blocks below do nothing. Roles belong to the server, not to one
-- database: another database of the same server may have just created them.
DO $$
BEGIN
    IF NOT EXISTS (SELECT FROM pg_roles WHERE rolname = 'swisscoverage_api') THEN
        CREATE ROLE swisscoverage_api;
    END IF;
EXCEPTION WHEN duplicate_object OR unique_violation THEN
    NULL;
END
$$;

DO $$
BEGIN
    IF NOT EXISTS (SELECT FROM pg_roles WHERE rolname = 'swisscoverage_ingest') THEN
        CREATE ROLE swisscoverage_ingest;
    END IF;
EXCEPTION WHEN duplicate_object OR unique_violation THEN
    NULL;
END
$$;

-- The API reads the snapshots, the sites and their history, and the schema's
-- version, which it checks when it starts.
GRANT SELECT ON schema_migration, snapshot, station, station_state, current_station
    TO swisscoverage_api;

-- The import adds snapshots, sites and periods, and ends a period that is
-- over: the only column it may change is valid_to. It fills incoming_station
-- with the file it loads and empties it.
GRANT SELECT ON schema_migration, snapshot, station, station_state TO swisscoverage_ingest;
GRANT INSERT ON snapshot, station, station_state TO swisscoverage_ingest;
GRANT UPDATE (valid_to) ON station_state TO swisscoverage_ingest;
GRANT SELECT, INSERT, TRUNCATE ON incoming_station TO swisscoverage_ingest;

-- A migration that adds a table or a view grants on it what these roles need
-- of it.
