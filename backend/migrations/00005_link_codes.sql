-- +goose Up
-- Jednorázové propojovací kódy pro přenos účtu na jiné zařízení (platí minuty).
-- Jeden aktivní kód na hráče; uložen je jen hash, spotřebovaný kód se maže.
CREATE TABLE link_codes (
    player_id  INTEGER PRIMARY KEY REFERENCES players(id),
    code_hash  TEXT    NOT NULL UNIQUE,
    expires_at INTEGER NOT NULL            -- unix ms
);

-- +goose Down
DROP TABLE link_codes;
