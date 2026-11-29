-- For local work and tests only: lets the import and the API log in to the
-- database of compose.yaml, which this machine alone reaches, with the
-- passwords below. The migrations create both roles, unable to log in
-- (backend/internal/store/migrations/0004_roles.sql). A deployment gives
-- them passwords of its own, and never these.
ALTER ROLE swisscoverage_api LOGIN PASSWORD 'swisscoverage_api';
ALTER ROLE swisscoverage_ingest LOGIN PASSWORD 'swisscoverage_ingest';
