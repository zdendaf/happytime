package http

import (
	"context"
	"errors"
	"time"

	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/zdendaf/happytime/backend/internal/api"
	"github.com/zdendaf/happytime/backend/internal/game"
	"github.com/zdendaf/happytime/backend/internal/store"
	"github.com/zdendaf/happytime/backend/internal/timesync"
)

const (
	catchRateLimit  = 10
	catchRateWindow = time.Minute
)

func (s *Server) ListLuckyMinutes(context.Context, api.ListLuckyMinutesRequestObject) (api.ListLuckyMinutesResponseObject, error) {
	items := []api.LuckyMinute{}
	for _, m := range game.LuckyMinutes() {
		items = append(items, api.LuckyMinute{Minute: m.Minute, Pattern: api.LuckyMinutePattern(m.Pattern)})
	}
	return api.ListLuckyMinutes200JSONResponse{Items: items}, nil
}

func (s *Server) CreateCatch(ctx context.Context, req api.CreateCatchRequestObject) (api.CreateCatchResponseObject, error) {
	player, ok := playerFrom(ctx)
	if !ok {
		return api.CreateCatch401JSONResponse{Code: api.Unauthorized, Message: "missing or invalid token"}, nil
	}
	now := s.clock.Now() // rozhoduje pouze serverový čas (B-7)

	if !s.catchLimiter.allow(player.ID, now) {
		return api.CreateCatch429JSONResponse{Code: api.RateLimited, Message: "too many requests"}, nil
	}
	if req.Body == nil {
		return badCatch("missing body"), nil
	}
	lucky, ok := game.Lookup(req.Body.LuckyMinute)
	if !ok {
		return badCatch("unknown luckyMinute"), nil
	}
	var usage *int
	if u := req.Body.UsageMinutes; u != nil {
		if *u < 0 {
			return badCatch("usageMinutes must not be negative"), nil
		}
		c := game.ClampUsage(*u)
		usage = &c
	}

	localDate, inWindow := timesync.CatchWindow(now, timesync.Location(player.TzName, player.TzOffset), lucky.Minute)
	if !inWindow {
		return api.CreateCatch422JSONResponse{Code: api.OutsideWindow, Message: "outside of the lucky minute window"}, nil
	}

	score, err := game.Score(lucky.Pattern, usage)
	if err != nil {
		return nil, err
	}
	err = s.store.CreateCatch(ctx, store.NewCatch{
		PlayerID:     player.ID,
		LuckyMinute:  lucky.Minute,
		LocalDate:    localDate,
		ReceivedAtMs: now.UnixMilli(),
		UsageMinutes: usage,
		Score:        score,
	})
	if errors.Is(err, store.ErrAlreadyCaught) {
		return api.CreateCatch409JSONResponse{Code: api.AlreadyCaught, Message: "already caught today"}, nil
	}
	if err != nil {
		return nil, err
	}

	d, _ := time.Parse("2006-01-02", localDate)
	return api.CreateCatch201JSONResponse{
		Score:        score,
		LuckyMinute:  lucky.Minute,
		LocalDate:    openapi_types.Date{Time: d},
		ReceivedAtMs: now.UnixMilli(),
	}, nil
}

func badCatch(msg string) api.CreateCatchResponseObject {
	return api.CreateCatch400JSONResponse{ErrorJSONResponse: api.ErrorJSONResponse{Code: api.InvalidRequest, Message: msg}}
}
