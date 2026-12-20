-- +goose Up
-- IANA zóna hráče; NULL = starý hráč, dokud klient zónu neoznámí (platí pevný tz_offset).
ALTER TABLE players ADD COLUMN tz_name TEXT;
-- Čas poslední změny zóny (unix ms) pro limit jedné změny za 24 h.
ALTER TABLE players ADD COLUMN tz_changed_at INTEGER;

-- +goose Down
ALTER TABLE players DROP COLUMN tz_changed_at;
ALTER TABLE players DROP COLUMN tz_name;
