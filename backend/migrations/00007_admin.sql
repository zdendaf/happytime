-- +goose Up
-- Správa hry (SPEC-admin.md): blokace účtů, zneplatnění zachycení, blokace IP a zařízení, audit.
ALTER TABLE players ADD COLUMN banned_at    INTEGER;   -- unix ms, NULL = nezablokován
ALTER TABLE players ADD COLUMN banned_until INTEGER;   -- unix ms, NULL = natrvalo (je-li banned_at)
ALTER TABLE players ADD COLUMN ban_reason   TEXT;      -- jen pro správce, nikdy veřejně

ALTER TABLE catches ADD COLUMN voided_at   INTEGER;
ALTER TABLE catches ADD COLUMN void_reason TEXT;

CREATE TABLE ip_blocks (
    id         INTEGER PRIMARY KEY,
    cidr       TEXT    NOT NULL,                  -- "203.0.113.7/32", "198.51.100.0/24", "2001:db8::/32"
    reason     TEXT    NOT NULL,
    created_at INTEGER NOT NULL,
    created_by TEXT    NOT NULL,
    expires_at INTEGER                            -- NULL = bez vypršení
);
CREATE INDEX ip_blocks_expires ON ip_blocks (expires_at);

CREATE TABLE device_blocks (
    device_hash TEXT    PRIMARY KEY,
    reason      TEXT    NOT NULL,
    created_at  INTEGER NOT NULL,
    created_by  TEXT    NOT NULL
);

-- Audit zásahů správce; po smazání účtu zůstává (target "player:<id>").
CREATE TABLE admin_audit (
    id         INTEGER PRIMARY KEY,
    at         INTEGER NOT NULL,
    actor      TEXT    NOT NULL,
    action     TEXT    NOT NULL,        -- player.ban, player.unban, player.delete, player.rename, catch.void,
                                        -- ip.block, ip.unblock, device.block
    target     TEXT    NOT NULL,        -- "player:42", "catch:1001", "ip:198.51.100.0/24"
    reason     TEXT    NOT NULL,
    detail     TEXT                     -- JSON s podrobnostmi (např. dřívější přezdívka)
);
CREATE INDEX admin_audit_at ON admin_audit (at);

-- +goose Down
DROP TABLE admin_audit;
DROP TABLE device_blocks;
DROP TABLE ip_blocks;
ALTER TABLE catches DROP COLUMN void_reason;
ALTER TABLE catches DROP COLUMN voided_at;
ALTER TABLE players DROP COLUMN ban_reason;
ALTER TABLE players DROP COLUMN banned_until;
ALTER TABLE players DROP COLUMN banned_at;
