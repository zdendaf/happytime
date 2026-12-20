package http

import (
	"context"
	"errors"
	"net/url"
	"strings"
	"time"

	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/zdendaf/happytime/backend/internal/api"
	"github.com/zdendaf/happytime/backend/internal/game"
	"github.com/zdendaf/happytime/backend/internal/notify"
	"github.com/zdendaf/happytime/backend/internal/store"
	"github.com/zdendaf/happytime/backend/internal/timesync"
)

const (
	catchRateLimit  = 10
	catchRateWindow = time.Minute
)

func (s *Server) CreateCatch(ctx context.Context, req api.CreateCatchRequestObject) (api.CreateCatchResponseObject, error) {
	player, ok := playerFrom(ctx)
	if !ok {
		return api.CreateCatch401JSONResponse{Code: api.Unauthorized, Message: "missing or invalid token"}, nil
	}
	now := s.clock.Now() // rozhoduje pouze serverový čas (B-7)

	if !s.catchLimiter.allow(player.ID, now) {
		return api.CreateCatch429JSONResponse{
			Code: string(api.RateLimited), Message: "too many requests", RetryAfterSec: int(catchRateWindow.Seconds()),
		}, nil
	}
	// Volitelný bonus za nepoužívání telefonu: hodnotu hlásí klient (nedůvěryhodná), server ji omezí na okno.
	var usage *int
	if req.Body != nil && req.Body.UsageMinutes != nil {
		if *req.Body.UsageMinutes < 0 {
			return api.CreateCatch400JSONResponse{ErrorJSONResponse: api.ErrorJSONResponse{
				Code: api.InvalidRequest, Message: "usageMinutes must not be negative",
			}}, nil
		}
		c := game.ClampUsage(*req.Body.UsageMinutes)
		usage = &c
	}

	loc := timesync.Location(player.TzName, player.TzOffset)
	candidates := timesync.Candidates(now, loc)
	today := candidates[0].Date // aktuální lokální den hráče; pro něj platí počítadlo chyb i cooldown

	until, err := s.store.CooldownUntil(ctx, player.ID, today)
	if err != nil {
		return nil, err
	}
	if until > now.UnixMilli() {
		return api.CreateCatch429JSONResponse{
			Code: string(api.Cooldown), Message: "cooldown after missed taps", RetryAfterSec: secondsUntil(until, now),
		}, nil
	}

	// Server sám určí, jaká je u hráče minuta; do tolerance po skončení minuty
	// přichází v úvahu i předchozí. Z kandidátů vyhrává ten s nejvyšším skóre.
	var (
		best      timesync.Candidate
		bestScore = -1
		bestPat   game.Pattern
	)
	for _, c := range candidates {
		p, ok := game.Classify(c.Minute)
		if !ok {
			continue
		}
		sc, err := game.Score(p)
		if err != nil {
			return nil, err
		}
		if sc > bestScore {
			best, bestScore, bestPat = c, sc, p
		}
	}
	if bestScore < 0 {
		miss, err := s.store.RecordMiss(ctx, player.ID, today, now.UnixMilli(), game.MissCost)
		if err != nil {
			return nil, err
		}
		return api.CreateCatch422JSONResponse{
			Code:           string(api.NotLuckyMinute),
			Message:        "not a lucky minute",
			Penalty:        miss.Penalty,
			RetryAfterSec:  max(secondsUntil(miss.LockedUntil, now), 0),
			FreeMissesLeft: game.FreeMissesLeft(miss.Count),
		}, nil
	}

	score, tenths, err := game.ScoreWithUsage(bestPat, usage)
	if err != nil {
		return nil, err
	}
	err = s.store.CreateCatch(ctx, store.NewCatch{
		PlayerID:     player.ID,
		LuckyMinute:  best.Minute,
		LocalDate:    best.Date,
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

	if s.notifier != nil {
		s.notifier.Notify(notify.Catch{
			Nickname:     player.Nickname,
			Minute:       best.Minute,
			PatternLabel: patternLabels[bestPat],
			Score:        score,
			PageURL:      strings.TrimRight(s.publicURL, "/") + "/p/" + url.PathEscape(player.ShareID),
		})
	}

	d, _ := time.Parse("2006-01-02", best.Date)
	return api.CreateCatch201JSONResponse{
		Score:           score,
		BaseScore:       bestScore,
		UsageMultiplier: float32(tenths) / 10,
		LuckyMinute:     best.Minute,
		Pattern:         api.CatchResultPattern(bestPat),
		LocalDate:       openapi_types.Date{Time: d},
		ReceivedAtMs:    now.UnixMilli(),
	}, nil
}

// secondsUntil vrací počet celých sekund (zaokrouhleno nahoru) od now do okamžiku untilMs.
func secondsUntil(untilMs int64, now time.Time) int {
	d := untilMs - now.UnixMilli()
	if d <= 0 {
		return 0
	}
	return int((d + 999) / 1000)
}
