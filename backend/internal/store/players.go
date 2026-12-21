package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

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
	TzName     string // IANA zóna; prázdné = neoznámeno
	CreatedAt  int64  // unix ms
}

// CreatePlayer vloží hráče a vrátí jeho ID.
// Při duplicitním device_hash vrací ErrDeviceRegistered.
func (s *Store) CreatePlayer(ctx context.Context, p NewPlayer) (int64, error) {
	// Zóna oznámená při registraci se počítá jako změna, ať limit 24 h platí od začátku.
	var tzChangedAt any
	if p.TzName != "" {
		tzChangedAt = p.CreatedAt
	}
	res, err := s.db.ExecContext(ctx,
		`INSERT INTO players (device_hash, token_hash, nickname, share_id, tz_offset, tz_name, tz_changed_at, created_at)
		 VALUES (?, ?, ?, ?, ?, NULLIF(?, ''), ?, ?)`,
		p.DeviceHash, p.TokenHash, p.Nickname, p.ShareID, p.TzOffset, p.TzName, tzChangedAt, p.CreatedAt)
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
	Nickname string
	ShareID  string
	TzOffset int
	TzName   string // prázdné = zóna neoznámena, platí TzOffset

	BanAt    int64 // 0 = nezablokován (unix ms)
	BanUntil int64 // 0 = natrvalo (je-li BanAt)
}

// Banned říká, zda je účet v čase nowMs zablokován; vypršení se vyhodnocuje při každém dotazu.
func (p Player) Banned(nowMs int64) bool {
	return p.BanAt != 0 && (p.BanUntil == 0 || p.BanUntil > nowMs)
}

// bannedSQL je podmínka efektivního banu hráče s aliasem p; %s je zástupce času (unix ms).
const bannedSQL = `(p.banned_at IS NOT NULL AND (p.banned_until IS NULL OR p.banned_until > %s))`

// PlayerByTokenHash najde hráče podle hashe tokenu.
func (s *Store) PlayerByTokenHash(ctx context.Context, tokenHash string) (Player, error) {
	var p Player
	err := s.db.QueryRowContext(ctx,
		`SELECT id, nickname, share_id, tz_offset, COALESCE(tz_name, ''), COALESCE(banned_at, 0), COALESCE(banned_until, 0)
		 FROM players WHERE token_hash = ?`, tokenHash).
		Scan(&p.ID, &p.Nickname, &p.ShareID, &p.TzOffset, &p.TzName, &p.BanAt, &p.BanUntil)
	if errors.Is(err, sql.ErrNoRows) {
		return Player{}, ErrNotFound
	}
	if err != nil {
		return Player{}, fmt.Errorf("select player: %w", err)
	}
	return p, nil
}

// ErrTimeZoneChangedRecently značí, že hráč změnil zónu před méně než minimálním intervalem.
var ErrTimeZoneChangedRecently = errors.New("time zone changed recently")

// SetTimeZone uloží zónu hráče. Stejná zóna jako uložená je no-op (nespotřebuje limit).
// Jiná zóna je povolena, jen pokud od poslední změny uplynulo minInterval, jinak
// vrací ErrTimeZoneChangedRecently. První oznámení zóny (tz_changed_at NULL) je vždy povoleno.
func (s *Store) SetTimeZone(ctx context.Context, playerID int64, name string, nowMs int64, minInterval time.Duration) error {
	res, err := s.db.ExecContext(ctx,
		`UPDATE players SET tz_name = ?, tz_changed_at = ?
		 WHERE id = ? AND tz_name IS NOT ? AND (tz_changed_at IS NULL OR tz_changed_at <= ?)`,
		name, nowMs, playerID, name, nowMs-minInterval.Milliseconds())
	if err != nil {
		return fmt.Errorf("update time zone: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 1 {
		return nil
	}
	var cur sql.NullString
	if err := s.db.QueryRowContext(ctx, `SELECT tz_name FROM players WHERE id = ?`, playerID).Scan(&cur); err != nil {
		return fmt.Errorf("select time zone: %w", err)
	}
	if cur.Valid && cur.String == name {
		return nil
	}
	return ErrTimeZoneChangedRecently
}

// LastCatch je poslední zachycení hráče.
type LastCatch struct {
	LuckyMinute string
	LocalDate   string
	Score       int
	CustomSlot  bool // osobní zachycení slotu s ručně zadaným časem: minuta se veřejně neukazuje
}

// PlayerSummary je veřejný souhrn hráče pro webovou stránku.
type PlayerSummary struct {
	ID         int64
	TzName     string // prázdné = zóna neoznámena
	TzOffset   int
	Nickname   string
	ShareID    string
	TotalScore int
	Catches    int
	Last       *LastCatch
}

// PlayerSummaryByShareID vrací veřejný souhrn hráče nebo ErrNotFound (i pro zablokovaného
// hráče v čase nowMs). Zneplatněná zachycení se nepočítají.
func (s *Store) PlayerSummaryByShareID(ctx context.Context, shareID string, nowMs int64) (PlayerSummary, error) {
	var ps PlayerSummary
	var playerID int64
	var tzName sql.NullString
	var banned bool
	err := s.db.QueryRowContext(ctx,
		`SELECT id, nickname, share_id, tz_name, tz_offset, `+fmt.Sprintf(bannedSQL, "?2")+`
		 FROM players p WHERE share_id = ?1`, shareID, nowMs).
		Scan(&playerID, &ps.Nickname, &ps.ShareID, &tzName, &ps.TzOffset, &banned)
	ps.ID, ps.TzName = playerID, tzName.String
	if errors.Is(err, sql.ErrNoRows) || banned {
		return PlayerSummary{}, ErrNotFound
	}
	if err != nil {
		return PlayerSummary{}, fmt.Errorf("select player: %w", err)
	}
	if err := s.db.QueryRowContext(ctx,
		`SELECT MAX(0, COALESCE(SUM(score), 0) - COALESCE((SELECT SUM(penalty) FROM misses WHERE player_id = ?1), 0)),
		        COUNT(*)
		 FROM catches WHERE player_id = ?1 AND voided_at IS NULL`, playerID).
		Scan(&ps.TotalScore, &ps.Catches); err != nil {
		return PlayerSummary{}, fmt.Errorf("sum catches: %w", err)
	}
	var lc LastCatch
	err = s.db.QueryRowContext(ctx,
		`SELECT lucky_minute, local_date, score, custom_slot FROM catches
		 WHERE player_id = ? AND voided_at IS NULL ORDER BY received_at DESC, id DESC LIMIT 1`, playerID).
		Scan(&lc.LuckyMinute, &lc.LocalDate, &lc.Score, &lc.CustomSlot)
	switch {
	case err == nil:
		ps.Last = &lc
	case !errors.Is(err, sql.ErrNoRows):
		return PlayerSummary{}, fmt.Errorf("last catch: %w", err)
	}
	return ps, nil
}
