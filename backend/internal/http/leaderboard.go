package http

import (
	"context"
	"time"

	"github.com/zdendaf/happytime/backend/internal/api"
	"github.com/zdendaf/happytime/backend/internal/game"
)

const (
	defaultLimit = 50
	maxLimit     = 100
)

// GetLeaderboard vrací žebříček. Období day/week jsou klouzavá okna
// (posledních 24 h / game.LeaderboardWindow) podle serverového received_at.
func (s *Server) GetLeaderboard(ctx context.Context, req api.GetLeaderboardRequestObject) (api.GetLeaderboardResponseObject, error) {
	period := api.LeaderboardPeriod("all")
	if req.Params.Period != nil {
		period = *req.Params.Period
	}
	limit, offset := defaultLimit, 0
	if req.Params.Limit != nil {
		limit = *req.Params.Limit
	}
	if req.Params.Offset != nil {
		offset = *req.Params.Offset
	}

	var since *int64
	switch period {
	case "all":
	case "day":
		v := s.clock.Now().Add(-24 * time.Hour).UnixMilli()
		since = &v
	case "week":
		v := s.clock.Now().Add(-game.LeaderboardWindow).UnixMilli()
		since = &v
	default:
		return badLeaderboard("period must be one of all, week, day"), nil
	}
	if limit < 1 || limit > maxLimit {
		return badLeaderboard("limit must be between 1 and 100"), nil
	}
	if offset < 0 {
		return badLeaderboard("offset must not be negative"), nil
	}

	rows, err := s.store.Leaderboard(ctx, since, s.clock.Now().UnixMilli(), limit, offset)
	if err != nil {
		return nil, err
	}
	items := make([]api.LeaderboardEntry, 0, len(rows))
	for i, r := range rows {
		items = append(items, api.LeaderboardEntry{
			Rank: offset + i + 1, Nickname: r.Nickname, ShareId: r.ShareID,
			Score: r.Score, Catches: r.Catches,
		})
	}
	return api.GetLeaderboard200JSONResponse{Period: period, Items: items}, nil
}

func badLeaderboard(msg string) api.GetLeaderboardResponseObject {
	return api.GetLeaderboard400JSONResponse{ErrorJSONResponse: api.ErrorJSONResponse{Code: api.InvalidRequest, Message: msg}}
}
