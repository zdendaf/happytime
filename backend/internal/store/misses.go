package store

import (
	"context"
	"database/sql"
	"fmt"
	"time"
)

// MissRule určuje trest za n-tou chybu dne (n od 1): odečtené body a délku cooldownu.
type MissRule func(n int) (penalty int, cooldown time.Duration)

// MissRecord je výsledek zaznamenané chyby.
type MissRecord struct {
	Count       int   // kolikátá chyba dne to byla
	Penalty     int   // odečtené body
	LockedUntil int64 // konec cooldownu (unix ms); <= nowMs, pokud žádný není
}

// CooldownUntil vrací konec aktuálního cooldownu hráče pro lokální den localDate
// (unix ms); hodnota <= nowMs znamená, že cooldown neběží. Cooldown z předchozího dne
// nepřechází.
func (s *Store) CooldownUntil(ctx context.Context, playerID int64, localDate string) (int64, error) {
	var until int64
	err := s.db.QueryRowContext(ctx,
		`SELECT COALESCE(MAX(locked_until), 0) FROM misses WHERE player_id = ? AND local_date = ?`,
		playerID, localDate).Scan(&until)
	if err != nil {
		return 0, fmt.Errorf("select cooldown: %w", err)
	}
	return until, nil
}

// RecordMiss uloží chybné klepnutí; počet chyb dne, trest a cooldown určí rule.
func (s *Store) RecordMiss(ctx context.Context, playerID int64, localDate string, nowMs int64, rule MissRule) (MissRecord, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{})
	if err != nil {
		return MissRecord{}, fmt.Errorf("begin miss tx: %w", err)
	}
	defer tx.Rollback() //nolint:errcheck // po commitu je rollback no-op

	var n int
	if err := tx.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM misses WHERE player_id = ? AND local_date = ?`,
		playerID, localDate).Scan(&n); err != nil {
		return MissRecord{}, fmt.Errorf("count misses: %w", err)
	}
	n++
	penalty, cooldown := rule(n)
	until := nowMs + cooldown.Milliseconds()
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO misses (player_id, local_date, received_at, penalty, locked_until) VALUES (?, ?, ?, ?, ?)`,
		playerID, localDate, nowMs, penalty, until); err != nil {
		return MissRecord{}, fmt.Errorf("insert miss: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return MissRecord{}, fmt.Errorf("commit miss: %w", err)
	}
	return MissRecord{Count: n, Penalty: penalty, LockedUntil: until}, nil
}
