-- +goose Up
CREATE TABLE players (
    id          INTEGER PRIMARY KEY,
    device_hash TEXT    NOT NULL UNIQUE,
    token_hash  TEXT    NOT NULL,
    nickname    TEXT    NOT NULL,
    share_id    TEXT    NOT NULL UNIQUE,   -- náhodný, ne interní ID (anti-enumerace)
    tz_offset   INTEGER NOT NULL,          -- minuty vůči UTC
    created_at  INTEGER NOT NULL
);

CREATE TABLE catches (
    id            INTEGER PRIMARY KEY,
    player_id     INTEGER NOT NULL REFERENCES players(id),
    lucky_minute  TEXT    NOT NULL,        -- např. "11:11"
    local_date    TEXT    NOT NULL,        -- YYYY-MM-DD v čase hráče
    received_at   INTEGER NOT NULL,        -- serverový UTC čas přijetí (ms)
    usage_minutes INTEGER,                 -- agregát, NULL = hráč nepovolil usage
    score         INTEGER NOT NULL,
    UNIQUE (player_id, local_date, lucky_minute)
);

CREATE INDEX catches_received_at ON catches (received_at);

-- +goose Down
DROP TABLE catches;
DROP TABLE players;
