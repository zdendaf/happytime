package store

import (
	"context"
	"database/sql"
	"errors"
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
	rows, err := s.db.QueryContext(ctx, rankedCTE+`
		SELECT nickname, share_id, total, n FROM ranked
		ORDER BY total DESC, n DESC, id ASC
		LIMIT ?3 OFFSET ?4`, since, nowMs, limit, offset)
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

// rankedCTE je jediný zdroj výpočtu skóre a řazení žebříčku (parametry ?1 = od received_at,
// ?2 = nowMs pro posouzení banu), aby Leaderboard a WeekStats nemohly dát různé pořadí.
// Pořadí: skóre sestupně, více zachycení, dřívější registrace (id).
const rankedCTE = `WITH ranked AS (
	SELECT p.id AS id, p.nickname AS nickname, p.share_id AS share_id,
	       MAX(0, SUM(c.score) - COALESCE((
	           SELECT SUM(m.penalty) FROM misses m
	           WHERE m.player_id = p.id AND m.received_at >= ?1), 0)) AS total,
	       COUNT(*) AS n
	FROM catches c
	JOIN players p ON p.id = c.player_id
	WHERE c.received_at >= ?1 AND c.voided_at IS NULL
	  AND NOT (p.banned_at IS NOT NULL AND (p.banned_until IS NULL OR p.banned_until > ?2))
	GROUP BY p.id
)`

// WeekStats je výsledek hráče v okně a jeho pořadí ve stejném řazení jako Leaderboard.
type WeekStats struct {
	Score   int
	Catches int
	Rank    int // 0 = hráč nemá v okně zachycení, takže v žebříčku není
}

// PlayerWindowStats vrací body, zachycení a pořadí hráče za okno od sinceMs (received_at >= sinceMs).
// Pořadí se počítá nad všemi hráči, ne jen nad zobrazenou stránkou.
func (s *Store) PlayerWindowStats(ctx context.Context, playerID, sinceMs, nowMs int64) (WeekStats, error) {
	var w WeekStats
	err := s.db.QueryRowContext(ctx, rankedCTE+`
		SELECT r.total, r.n,
		       1 + (SELECT COUNT(*) FROM ranked o
		            WHERE o.total > r.total
		               OR (o.total = r.total AND (o.n > r.n OR (o.n = r.n AND o.id < r.id))))
		FROM ranked r WHERE r.id = ?3`, sinceMs, nowMs, playerID).Scan(&w.Score, &w.Catches, &w.Rank)
	if errors.Is(err, sql.ErrNoRows) {
		return WeekStats{}, nil
	}
	if err != nil {
		return WeekStats{}, fmt.Errorf("window stats: %w", err)
	}
	return w, nil
}
