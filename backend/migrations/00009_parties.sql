-- +goose Up
-- Šťastný čas 2.2 (SPEC-2.2.md): parta (společné chycení) a skupinový násobek.
CREATE TABLE parties (
    id            INTEGER PRIMARY KEY,
    founder_id    INTEGER NOT NULL REFERENCES players(id) ON DELETE CASCADE,
    local_date    TEXT    NOT NULL,
    minute        TEXT    NOT NULL,          -- HH:MM
    token_hash    TEXT    NOT NULL UNIQUE,   -- SHA-256 kódu partie; kód samotný se neukládá
    created_ms    INTEGER NOT NULL,
    join_until_ms INTEGER NOT NULL,
    UNIQUE (founder_id, local_date, minute)
);

CREATE TABLE party_members (
    party_id   INTEGER NOT NULL REFERENCES parties(id) ON DELETE CASCADE,
    player_id  INTEGER NOT NULL REFERENCES players(id) ON DELETE CASCADE,
    joined_ms  INTEGER NOT NULL,
    PRIMARY KEY (party_id, player_id)
);
CREATE INDEX party_members_player ON party_members (player_id);

ALTER TABLE catches ADD COLUMN party_id INTEGER;                       -- NULL = bez party
ALTER TABLE catches ADD COLUMN group_mult REAL NOT NULL DEFAULT 1;     -- skupinový násobek, 1 = bez party
ALTER TABLE catches ADD COLUMN raw_score REAL;                         -- body před skupinovým násobkem; NULL u starých řádků (pak raw = score)
CREATE INDEX catches_party ON catches (party_id) WHERE party_id IS NOT NULL;

-- +goose Down
DROP INDEX catches_party;
ALTER TABLE catches DROP COLUMN raw_score;
ALTER TABLE catches DROP COLUMN group_mult;
ALTER TABLE catches DROP COLUMN party_id;
DROP INDEX party_members_player;
DROP TABLE party_members;
DROP TABLE parties;
