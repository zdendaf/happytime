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
	RawScore     float64 // body před skupinovým násobkem party (SPEC-2.2.md §5); nové zachycení je vždy mimo partu

	// Vrstvy 2.0. Slot != nil značí osobní minutu (kind = 'personal').
	Slot         *int
	ExactSecond  int // sekunda v minutě 0–59, kterou určil server
	SecondsMult  float64
	DayMult      float64
	PersonalMult *float64

	// CustomSlot: osobní minuta slotu s časem zadaným hráčem; veřejně se její minuta neukazuje.
	CustomSlot bool

	// Datová minuta (SPEC-2.1.md §2), která není šťastná (kind = 'date').
	DateMinute bool
}

// CreateCatch uloží zachycení; při duplicitě vrací ErrAlreadyCaught. Slot, který hráč
// dnes už zachytil, nelze zachytit znovu ani po novém vylosování.
func (s *Store) CreateCatch(ctx context.Context, c NewCatch) error {
	kind := "lucky"
	switch {
	case c.Slot != nil:
		kind = "personal"
	case c.DateMinute:
		kind = "date"
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin catch tx: %w", err)
	}
	defer tx.Rollback() //nolint:errcheck // po commitu je rollback no-op

	if c.Slot != nil {
		var n int
		if err := tx.QueryRowContext(ctx,
			`SELECT COUNT(*) FROM catches WHERE player_id = ? AND local_date = ? AND kind = 'personal' AND slot = ?`,
			c.PlayerID, c.LocalDate, *c.Slot).Scan(&n); err != nil {
			return fmt.Errorf("check claimed slot: %w", err)
		}
		if n > 0 {
			return ErrAlreadyCaught
		}
	}
	var raw any // NULL, pokud volající raw_score nezná: pak se při přepočtu party bere score
	if c.RawScore > 0 {
		raw = c.RawScore
	}
	_, err = tx.ExecContext(ctx,
		`INSERT INTO catches (player_id, lucky_minute, local_date, received_at, usage_minutes, score,
		                      kind, slot, exact_second, seconds_mult, day_mult, personal_mult, custom_slot, raw_score)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		c.PlayerID, c.LuckyMinute, c.LocalDate, c.ReceivedAtMs, c.UsageMinutes, c.Score,
		kind, c.Slot, c.ExactSecond, c.SecondsMult, c.DayMult, c.PersonalMult, c.CustomSlot, raw)
	if err != nil {
		var se *sqlite.Error
		if errors.As(err, &se) && se.Code() == sqlite3.SQLITE_CONSTRAINT_UNIQUE &&
			strings.Contains(se.Error(), "catches.player_id") {
			return ErrAlreadyCaught
		}
		return fmt.Errorf("insert catch: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit catch: %w", err)
	}
	return nil
}
