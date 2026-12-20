package store

import (
	"context"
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
