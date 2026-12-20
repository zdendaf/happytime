-- +goose Up
-- Chybná klepnutí (mimo šťastnou minutu): penalizace a cooldown.
CREATE TABLE misses (
    id            INTEGER PRIMARY KEY,
    player_id     INTEGER NOT NULL REFERENCES players(id),
    local_date    TEXT    NOT NULL,        -- YYYY-MM-DD v čase hráče; počítadlo se nuluje každý den
    received_at   INTEGER NOT NULL,        -- serverový UTC čas (ms)
    penalty       INTEGER NOT NULL,        -- odečtené body (0 u chyb zdarma)
    locked_until  INTEGER NOT NULL         -- konec cooldownu (unix ms); rovno received_at, pokud cooldown není
);

CREATE INDEX misses_player_day ON misses (player_id, local_date);
CREATE INDEX misses_received_at ON misses (received_at);

-- +goose Down
DROP TABLE misses;
