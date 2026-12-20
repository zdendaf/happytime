package store

import (
	"context"
	"fmt"
)

// Druhy záznamů historie hráče.
const (
	HistoryCatch = "catch"
	HistoryMiss  = "miss"
)

// HistoryItem je jedna položka historie: zachycení šťastné minuty, nebo chybné klepnutí.
type HistoryItem struct {
	Kind        string // HistoryCatch | HistoryMiss
	AtMs        int64  // serverový čas události (unix ms)
	LocalDate   string
	LuckyMinute string // jen u zachycení
	Score       int    // získané body (zachycení)
	Penalty     int    // odečtené body (chyba; 0 = chyba zdarma)
}

// PlayerHistory vrací nejnovějších limit událostí hráče (zachycení i chyby) od
// nejnovější. Druhá hodnota říká, zda existují ještě starší.
func (s *Store) PlayerHistory(ctx context.Context, playerID int64, limit int) ([]HistoryItem, bool, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT kind, received_at, local_date, lucky_minute, score, penalty FROM (
		   SELECT 'catch' AS kind, received_at, local_date, lucky_minute, score, 0 AS penalty, id
		     FROM catches WHERE player_id = ?1
		   UNION ALL
		   SELECT 'miss', received_at, local_date, '', 0, penalty, id
		     FROM misses WHERE player_id = ?1
		 ) ORDER BY received_at DESC, kind, id DESC LIMIT ?2`, playerID, limit+1)
	if err != nil {
		return nil, false, fmt.Errorf("select history: %w", err)
	}
	defer rows.Close()
	var out []HistoryItem
	for rows.Next() {
		var h HistoryItem
		if err := rows.Scan(&h.Kind, &h.AtMs, &h.LocalDate, &h.LuckyMinute, &h.Score, &h.Penalty); err != nil {
			return nil, false, fmt.Errorf("scan history: %w", err)
		}
		out = append(out, h)
	}
	if err := rows.Err(); err != nil {
		return nil, false, fmt.Errorf("history rows: %w", err)
	}
	more := len(out) > limit
	if more {
		out = out[:limit]
	}
	return out, more, nil
}
