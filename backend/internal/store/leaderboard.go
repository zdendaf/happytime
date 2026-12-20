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

// Leaderboard vrací hráče seřazené podle součtu skóre sestupně.
// sinceMs == nil znamená celé období; jinak se berou zachycení s
// received_at >= *sinceMs. Při shodě rozhoduje více zachycení, pak dřívější
// registrace (id), takže pořadí je deterministické.
func (s *Store) Leaderboard(ctx context.Context, sinceMs *int64, limit, offset int) ([]LeaderboardRow, error) {
	var since int64 // 0 = bez omezení (received_at je vždy kladné)
	if sinceMs != nil {
		since = *sinceMs
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT p.nickname, p.share_id, SUM(c.score) AS total, COUNT(*) AS n
		FROM catches c
		JOIN players p ON p.id = c.player_id
		WHERE c.received_at >= ?
		GROUP BY p.id
		ORDER BY total DESC, n DESC, p.id ASC
		LIMIT ? OFFSET ?`, since, limit, offset)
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
