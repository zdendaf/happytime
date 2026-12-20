package store

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"
)

// ErrAlreadyCaught značí duplicitní zachycení (hráč, den, minuta).
var ErrAlreadyCaught = errors.New("already caught")

// NewCatch jsou data zachycení.
type NewCatch struct {
	PlayerID     int64
	LuckyMinute  string
	LocalDate    string
	ReceivedAtMs int64
	UsageMinutes *int // volitelný agregát; nil = hráč usage nepovolil
	Score        int
}

// CreateCatch uloží zachycení; při duplicitě vrací ErrAlreadyCaught.
func (s *Store) CreateCatch(ctx context.Context, c NewCatch) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO catches (player_id, lucky_minute, local_date, received_at, usage_minutes, score)
		 VALUES (?, ?, ?, ?, ?, ?)`,
		c.PlayerID, c.LuckyMinute, c.LocalDate, c.ReceivedAtMs, c.UsageMinutes, c.Score)
	if err != nil {
		var se *sqlite.Error
		if errors.As(err, &se) && se.Code() == sqlite3.SQLITE_CONSTRAINT_UNIQUE &&
			strings.Contains(se.Error(), "catches.player_id") {
			return ErrAlreadyCaught
		}
		return fmt.Errorf("insert catch: %w", err)
	}
	return nil
}
