-- +goose Up
-- Šťastný čas 2.0 (SPEC-2.0.md): osobní čísla (sloty), vrstvy násobků v zachyceních.
CREATE TABLE player_slots (
    player_id     INTEGER NOT NULL REFERENCES players(id) ON DELETE CASCADE,
    slot          INTEGER NOT NULL CHECK (slot BETWEEN 1 AND 3),
    second_of_day INTEGER NOT NULL CHECK (second_of_day BETWEEN 0 AND 86399),  -- lokální čas hráče
    since_ms      INTEGER NOT NULL,        -- přidělení nebo poslední nové vylosování (unix ms)
    PRIMARY KEY (player_id, slot)
);

-- local_date posledního losování (limit 1 nové vylosování za lokální den); NULL = nikdy
ALTER TABLE players ADD COLUMN slots_rerolled_on TEXT;

ALTER TABLE catches ADD COLUMN kind TEXT NOT NULL DEFAULT 'lucky';   -- 'lucky' | 'personal'
ALTER TABLE catches ADD COLUMN slot INTEGER;                          -- jen u 'personal'
ALTER TABLE catches ADD COLUMN exact_second INTEGER;                  -- sekunda v minutě 0–59, NULL u starých řádků
ALTER TABLE catches ADD COLUMN seconds_mult REAL NOT NULL DEFAULT 1;
ALTER TABLE catches ADD COLUMN day_mult REAL NOT NULL DEFAULT 1;
ALTER TABLE catches ADD COLUMN personal_mult REAL;

-- +goose Down
ALTER TABLE catches DROP COLUMN personal_mult;
ALTER TABLE catches DROP COLUMN day_mult;
ALTER TABLE catches DROP COLUMN seconds_mult;
ALTER TABLE catches DROP COLUMN exact_second;
ALTER TABLE catches DROP COLUMN slot;
ALTER TABLE catches DROP COLUMN kind;
ALTER TABLE players DROP COLUMN slots_rerolled_on;
DROP TABLE player_slots;
