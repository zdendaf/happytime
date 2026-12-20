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

// LastCatch je poslední zachycení hráče.
type LastCatch struct {
	LuckyMinute string
	LocalDate   string
	Score       int
}

// PlayerSummary je veřejný souhrn hráče pro webovou stránku.
type PlayerSummary struct {
	Nickname   string
	ShareID    string
	TotalScore int
	Catches    int
	Last       *LastCatch
}

// PlayerSummaryByShareID vrací veřejný souhrn hráče nebo ErrNotFound.
func (s *Store) PlayerSummaryByShareID(ctx context.Context, shareID string) (PlayerSummary, error) {
	var ps PlayerSummary
	var playerID int64
	err := s.db.QueryRowContext(ctx,
		`SELECT id, nickname, share_id FROM players WHERE share_id = ?`, shareID).
		Scan(&playerID, &ps.Nickname, &ps.ShareID)
	if errors.Is(err, sql.ErrNoRows) {
		return PlayerSummary{}, ErrNotFound
	}
	if err != nil {
		return PlayerSummary{}, fmt.Errorf("select player: %w", err)
	}
	if err := s.db.QueryRowContext(ctx,
		`SELECT COALESCE(SUM(score), 0), COUNT(*) FROM catches WHERE player_id = ?`, playerID).
		Scan(&ps.TotalScore, &ps.Catches); err != nil {
		return PlayerSummary{}, fmt.Errorf("sum catches: %w", err)
	}
	var lc LastCatch
	err = s.db.QueryRowContext(ctx,
		`SELECT lucky_minute, local_date, score FROM catches
		 WHERE player_id = ? ORDER BY received_at DESC, id DESC LIMIT 1`, playerID).
		Scan(&lc.LuckyMinute, &lc.LocalDate, &lc.Score)
	switch {
	case err == nil:
		ps.Last = &lc
	case !errors.Is(err, sql.ErrNoRows):
		return PlayerSummary{}, fmt.Errorf("last catch: %w", err)
	}
	return ps, nil
}
