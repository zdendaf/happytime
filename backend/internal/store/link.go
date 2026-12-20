package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"
)

// Chyby propojení zařízení.
var (
	ErrInvalidLinkCode = errors.New("invalid or expired link code")
	ErrLinkCodeTaken   = errors.New("link code collision")
)

// SaveLinkCode uloží hráči nový kód (dřívější nepoužitý přestane platit) a smaže prošlé.
// Při kolizi hashe s kódem jiného hráče vrací ErrLinkCodeTaken (volající zkusí jiný kód).
func (s *Store) SaveLinkCode(ctx context.Context, playerID int64, codeHash string, nowMs, expiresAtMs int64) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin link code tx: %w", err)
	}
	defer tx.Rollback() //nolint:errcheck // po commitu je rollback no-op

	if _, err := tx.ExecContext(ctx, `DELETE FROM link_codes WHERE expires_at <= ?`, nowMs); err != nil {
		return fmt.Errorf("purge link codes: %w", err)
	}
	_, err = tx.ExecContext(ctx,
		`INSERT INTO link_codes (player_id, code_hash, expires_at) VALUES (?, ?, ?)
		 ON CONFLICT(player_id) DO UPDATE SET code_hash = excluded.code_hash, expires_at = excluded.expires_at`,
		playerID, codeHash, expiresAtMs)
	if err != nil {
		var se *sqlite.Error
		if errors.As(err, &se) && se.Code() == sqlite3.SQLITE_CONSTRAINT_UNIQUE && strings.Contains(se.Error(), "link_codes.code_hash") {
			return ErrLinkCodeTaken
		}
		return fmt.Errorf("save link code: %w", err)
	}
	return tx.Commit()
}

// LinkedPlayer je hráč, jehož účet se přenesl na nové zařízení.
type LinkedPlayer struct {
	ID       int64
	Nickname string
	ShareID  string
}

// NewDevice jsou údaje zařízení, na které se účet přenáší.
type NewDevice struct {
	DeviceHash string
	TokenHash  string
	TzOffset   int
	TzName     string // prázdné = zóna neoznámena
}

// LinkDevice vymění platný kód za přenos účtu: v jedné transakci kód spotřebuje, hráči
// přepíše zařízení a token (starý token tím přestane platit). ErrInvalidLinkCode pro
// špatný, prošlý i použitý kód; ErrDeviceRegistered, když nové zařízení už má účet
// (kód se pak nespotřebuje).
func (s *Store) LinkDevice(ctx context.Context, codeHash string, nowMs int64, d NewDevice) (LinkedPlayer, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return LinkedPlayer{}, fmt.Errorf("begin link tx: %w", err)
	}
	defer tx.Rollback() //nolint:errcheck // po commitu je rollback no-op

	var lp LinkedPlayer
	err = tx.QueryRowContext(ctx,
		`SELECT p.id, p.nickname, p.share_id
		 FROM link_codes c JOIN players p ON p.id = c.player_id
		 WHERE c.code_hash = ? AND c.expires_at > ?`, codeHash, nowMs).
		Scan(&lp.ID, &lp.Nickname, &lp.ShareID)
	if errors.Is(err, sql.ErrNoRows) {
		return LinkedPlayer{}, ErrInvalidLinkCode
	}
	if err != nil {
		return LinkedPlayer{}, fmt.Errorf("select link code: %w", err)
	}

	// Zařízení, které už má jiný účet, se propojit nemůže (a kód zůstává platný).
	var other int64
	err = tx.QueryRowContext(ctx, `SELECT id FROM players WHERE device_hash = ? AND id <> ?`, d.DeviceHash, lp.ID).Scan(&other)
	switch {
	case err == nil:
		return LinkedPlayer{}, ErrDeviceRegistered
	case !errors.Is(err, sql.ErrNoRows):
		return LinkedPlayer{}, fmt.Errorf("check device: %w", err)
	}

	if _, err := tx.ExecContext(ctx,
		`UPDATE players SET device_hash = ?, token_hash = ?, tz_offset = ?, tz_name = NULLIF(?, ''),
		        tz_changed_at = CASE WHEN ? = '' THEN NULL ELSE ? END
		 WHERE id = ?`,
		d.DeviceHash, d.TokenHash, d.TzOffset, d.TzName, d.TzName, nowMs, lp.ID); err != nil {
		return LinkedPlayer{}, fmt.Errorf("move player: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM link_codes WHERE player_id = ?`, lp.ID); err != nil {
		return LinkedPlayer{}, fmt.Errorf("consume link code: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return LinkedPlayer{}, fmt.Errorf("commit link: %w", err)
	}
	return lp, nil
}
