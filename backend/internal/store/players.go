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

// ErrDeviceRegistered značí, že hráč se stejným device_hash už existuje.
var ErrDeviceRegistered = errors.New("device already registered")

// NewPlayer jsou data pro vytvoření hráče. Token se ukládá jen jako hash.
type NewPlayer struct {
	DeviceHash string
	TokenHash  string
	Nickname   string
	ShareID    string
	TzOffset   int
	CreatedAt  int64 // unix ms
}

// CreatePlayer vloží hráče a vrátí jeho ID.
// Při duplicitním device_hash vrací ErrDeviceRegistered.
func (s *Store) CreatePlayer(ctx context.Context, p NewPlayer) (int64, error) {
	res, err := s.db.ExecContext(ctx,
		`INSERT INTO players (device_hash, token_hash, nickname, share_id, tz_offset, created_at)
		 VALUES (?, ?, ?, ?, ?, ?)`,
		p.DeviceHash, p.TokenHash, p.Nickname, p.ShareID, p.TzOffset, p.CreatedAt)
	if err != nil {
		var se *sqlite.Error
		if errors.As(err, &se) && se.Code() == sqlite3.SQLITE_CONSTRAINT_UNIQUE &&
			strings.Contains(se.Error(), "players.device_hash") {
			return 0, ErrDeviceRegistered
		}
		return 0, fmt.Errorf("insert player: %w", err)
	}
	return res.LastInsertId()
}

// ErrNotFound značí, že záznam neexistuje.
var ErrNotFound = errors.New("not found")

// Player je minimální pohled na hráče potřebný pro autentizaci a zachycení.
type Player struct {
	ID       int64
	TzOffset int
}

// PlayerByTokenHash najde hráče podle hashe tokenu.
func (s *Store) PlayerByTokenHash(ctx context.Context, tokenHash string) (Player, error) {
	var p Player
	err := s.db.QueryRowContext(ctx,
		`SELECT id, tz_offset FROM players WHERE token_hash = ?`, tokenHash).Scan(&p.ID, &p.TzOffset)
	if errors.Is(err, sql.ErrNoRows) {
		return Player{}, ErrNotFound
	}
	if err != nil {
		return Player{}, fmt.Errorf("select player: %w", err)
	}
	return p, nil
}
