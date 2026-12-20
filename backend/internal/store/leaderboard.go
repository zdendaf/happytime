package store

import (
	"context"
	"fmt"
)

// LeaderboardRow je jeden řádek žebříčku (součet za období).
type LeaderboardRow struct {
	Nickname string
	ShareID  string
	Score    int
	Catches  int
}

// Leaderboard vrací hráče seřazené podle součtu skóre sestupně. Od součtu bodů za zachycení
// se odečítají penalizace za chybná klepnutí ze stejného období (výsledek nejméně 0).
// Do žebříčku se dostane hráč s alespoň jedním zachycením v období.
// sinceMs == nil znamená celé období; jinak se berou záznamy s
// received_at >= *sinceMs. Zablokovaní hráči (v čase nowMs) a zneplatněná zachycení se
// nezobrazují ani nepočítají. Při shodě rozhoduje více zachycení, pak dřívější
// registrace (id), takže pořadí je deterministické.
func (s *Store) Leaderboard(ctx context.Context, sinceMs *int64, nowMs int64, limit, offset int) ([]LeaderboardRow, error) {
	var since int64 // 0 = bez omezení (received_at je vždy kladné)
	if sinceMs != nil {
		since = *sinceMs
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT p.nickname, p.share_id,
		       MAX(0, SUM(c.score) - COALESCE((
		           SELECT SUM(m.penalty) FROM misses m
		           WHERE m.player_id = p.id AND m.received_at >= ?1), 0)) AS total,
		       COUNT(*) AS n
		FROM catches c
		JOIN players p ON p.id = c.player_id
		WHERE c.received_at >= ?1 AND c.voided_at IS NULL 
		  AND NOT (p.banned_at IS NOT NULL AND (p.banned_until IS NULL OR p.banned_until > ?4))
		GROUP BY p.id
		ORDER BY total DESC, n DESC, p.id ASC
		LIMIT ?2 OFFSET ?3`, since, limit, offset, nowMs)
	if err != nil {
		return nil, fmt.Errorf("select leaderboard: %w", err)
	}
	defer rows.Close()

	out := []LeaderboardRow{}
	for rows.Next() {
		var r LeaderboardRow
		if err := rows.Scan(&r.Nickname, &r.ShareID, &r.Score, &r.Catches); err != nil {
			return nil, fmt.Errorf("scan leaderboard: %w", err)
		}
		out = append(out, r)
	}
	return out, rows.Err()
}
