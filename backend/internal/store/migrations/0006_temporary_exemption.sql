-- A third reason why a cell's site needs no site data sheet. Salt's workbook
-- of 11 December 2026 gives, in column Z, "Not required for temporary" for a
-- temporary station, which the parser reads as `temporary`.
--
-- The check only widens: every row it accepted, it still accepts, and the
-- previous program, which never writes the new value, runs on it unchanged.
ALTER TABLE cell DROP CONSTRAINT cell_data_sheet_exemption_check;
ALTER TABLE cell ADD CONSTRAINT cell_data_sheet_exemption_check
    CHECK (data_sheet_exemption IN ('low_power', 'tunnel', 'temporary'));
