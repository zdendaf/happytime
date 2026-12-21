-- +goose Up
-- Šťastný čas 2.1 (SPEC-2.1.md): ruční nastavení osobních čísel.
ALTER TABLE player_slots ADD COLUMN custom INTEGER NOT NULL DEFAULT 0;   -- 1 = čas zadal hráč

-- 1 = osobní zachycení slotu s ručně zadaným časem; jeho minuta se veřejně nezobrazuje (SPEC-2.1.md §3.2)
ALTER TABLE catches ADD COLUMN custom_slot INTEGER NOT NULL DEFAULT 0;

-- +goose Down
ALTER TABLE catches DROP COLUMN custom_slot;
ALTER TABLE player_slots DROP COLUMN custom;
