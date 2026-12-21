package http

import (
	"context"
	"crypto/rand"
	"errors"
	"math/big"
	"time"

	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/zdendaf/happytime/backend/internal/api"
	"github.com/zdendaf/happytime/backend/internal/game"
	"github.com/zdendaf/happytime/backend/internal/store"
	"github.com/zdendaf/happytime/backend/internal/timesync"
)

const (
	actionRateLimit  = 5 // nové vylosování a smazání účtu: požadavků za minutu na hráče
	actionRateWindow = time.Minute
)

// drawSlot losuje čas slotu pomocí crypto/rand (hráč ho neovlivní ani nezadává).
func drawSlot(taken map[int]bool) (int, error) {
	var randErr error
	intn := func(n int) int {
		v, err := rand.Int(rand.Reader, big.NewInt(int64(n)))
		if err != nil {
			randErr = err
			return 0
		}
		return int(v.Int64())
	}
	sod, ok := game.DrawSlot(intn, taken)
	switch {
	case randErr != nil:
		return 0, randErr
	case !ok:
		return 0, errors.New("no free minute for a slot")
	}
	return sod, nil
}

// drawSecond losuje sekundu 0–59 u ručně zadaného času bez sekund (crypto/rand).
func drawSecond() int {
	v, err := rand.Int(rand.Reader, big.NewInt(60))
	if err != nil {
		return 0 // crypto/rand nemá selhávat; sekunda 0 je platná
	}
	return int(v.Int64())
}

func (s *Server) apiSlot(sl store.Slot, nowMs int64, claimed bool) api.PlayerSlot {
	age := time.Duration(nowMs-sl.SinceMs) * time.Millisecond
	return api.PlayerSlot{
		Slot:         sl.Slot,
		Time:         game.SlotClock(sl.SecondOfDay),
		SinceMs:      sl.SinceMs,
		Multiplier:   float32(game.PersonalMultiplierTenths(age)) / 10,
		ClaimedToday: claimed,
		Custom:       sl.Custom,
	}
}

func (s *Server) GetPlayerSlots(ctx context.Context, _ api.GetPlayerSlotsRequestObject) (api.GetPlayerSlotsResponseObject, error) {
	player, ok := playerFrom(ctx)
	if !ok {
		return api.GetPlayerSlots401JSONResponse{ErrorJSONResponse: api.ErrorJSONResponse{Code: api.Unauthorized, Message: "missing or invalid token"}}, nil
	}
	now := s.clock.Now()
	today := timesync.Candidates(now, timesync.Location(player.TzName, player.TzOffset))[0].Date
	slots, err := s.store.EnsureSlots(ctx, player.ID, now.UnixMilli(), s.draw)
	if err != nil {
		return nil, err
	}
	claimed, rerolled, err := s.store.SlotsToday(ctx, player.ID, today)
	if err != nil {
		return nil, err
	}
	out := api.GetPlayerSlots200JSONResponse{Slots: make([]api.PlayerSlot, 0, len(slots)), RerollAvailable: !rerolled}
	for _, sl := range slots {
		out.Slots = append(out.Slots, s.apiSlot(sl, now.UnixMilli(), claimed[sl.Slot]))
	}
	return out, nil
}

func (s *Server) RerollSlot(ctx context.Context, req api.RerollSlotRequestObject) (api.RerollSlotResponseObject, error) {
	player, ok := playerFrom(ctx)
	if !ok {
		return api.RerollSlot401JSONResponse{ErrorJSONResponse: api.ErrorJSONResponse{Code: api.Unauthorized, Message: "missing or invalid token"}}, nil
	}
	now := s.clock.Now()
	if !s.actionLimiter.allow(player.ID, now) {
		return api.RerollSlot429JSONResponse{Code: api.RateLimited, Message: "too many requests"}, nil
	}
	if req.Slot < 1 || req.Slot > game.SlotCount {
		return api.RerollSlot404JSONResponse{Code: api.InvalidRequest, Message: "no such slot"}, nil
	}
	today := timesync.Candidates(now, timesync.Location(player.TzName, player.TzOffset))[0].Date
	if _, err := s.store.EnsureSlots(ctx, player.ID, now.UnixMilli(), s.draw); err != nil {
		return nil, err
	}
	sl, err := s.store.RerollSlot(ctx, player.ID, req.Slot, today, now.UnixMilli(), s.draw)
	switch {
	case errors.Is(err, store.ErrRerollLimit):
		return api.RerollSlot429JSONResponse{Code: api.RerollLimit, Message: "slots can be re-drawn once per day"}, nil
	case errors.Is(err, store.ErrNotFound):
		return api.RerollSlot404JSONResponse{Code: api.InvalidRequest, Message: "no such slot"}, nil
	case err != nil:
		return nil, err
	}
	claimed, _, err := s.store.SlotsToday(ctx, player.ID, today)
	if err != nil {
		return nil, err
	}
	return api.RerollSlot200JSONResponse(s.apiSlot(sl, now.UnixMilli(), claimed[sl.Slot])), nil
}

func (s *Server) SetPlayerSlot(ctx context.Context, req api.SetPlayerSlotRequestObject) (api.SetPlayerSlotResponseObject, error) {
	player, ok := playerFrom(ctx)
	if !ok {
		return api.SetPlayerSlot401JSONResponse{Code: api.Unauthorized, Message: "missing or invalid token"}, nil
	}
	now := s.clock.Now()
	if !s.actionLimiter.allow(player.ID, now) {
		return api.SetPlayerSlot429JSONResponse{Code: api.RateLimited, Message: "too many requests"}, nil
	}
	if req.Slot < 1 || req.Slot > game.SlotCount {
		return api.SetPlayerSlot404JSONResponse{Code: api.InvalidRequest, Message: "no such slot"}, nil
	}
	if req.Body == nil {
		return api.SetPlayerSlot400JSONResponse{ErrorJSONResponse: api.ErrorJSONResponse{Code: api.InvalidRequest, Message: "time is required"}}, nil
	}
	invalid := func(msg string) (api.SetPlayerSlotResponseObject, error) {
		return api.SetPlayerSlot400JSONResponse{ErrorJSONResponse: api.ErrorJSONResponse{Code: api.InvalidSlot, Message: msg}}, nil
	}
	sod, hasSeconds, ok := game.ParseSlotTime(req.Body.Time)
	if !ok {
		return invalid("time must be HH:MM or HH:MM:SS")
	}
	if !game.SlotMinuteAllowed(sod / 60) {
		return invalid("time must be between 06:00 and 23:59 and not a lucky minute")
	}
	if !hasSeconds {
		sod += s.drawSecond()
	}
	today := timesync.Candidates(now, timesync.Location(player.TzName, player.TzOffset))[0].Date
	if _, err := s.store.EnsureSlots(ctx, player.ID, now.UnixMilli(), s.draw); err != nil {
		return nil, err
	}
	sl, err := s.store.SetSlot(ctx, player.ID, req.Slot, sod, hasSeconds, today, now.UnixMilli())
	switch {
	case errors.Is(err, store.ErrRerollLimit):
		return api.SetPlayerSlot429JSONResponse{Code: api.RerollLimit, Message: "slots can be changed once per day"}, nil
	case errors.Is(err, store.ErrNotFound):
		return api.SetPlayerSlot404JSONResponse{Code: api.InvalidRequest, Message: "no such slot"}, nil
	case errors.Is(err, store.ErrInvalidSlotTime):
		return invalid("time is the same as now, used by another slot, or already caught today")
	case err != nil:
		return nil, err
	}
	claimed, _, err := s.store.SlotsToday(ctx, player.ID, today)
	if err != nil {
		return nil, err
	}
	return api.SetPlayerSlot200JSONResponse(s.apiSlot(sl, now.UnixMilli(), claimed[sl.Slot])), nil
}

func (s *Server) GetDateMinutes(_ context.Context, req api.GetDateMinutesRequestObject) (api.GetDateMinutesResponseObject, error) {
	if y := req.Params.Date.Year(); y < 1970 || y > 2200 { // stejné meze jako u /v1/lucky-days
		return api.GetDateMinutes400JSONResponse{ErrorJSONResponse: api.ErrorJSONResponse{Code: api.InvalidRequest, Message: "date must be a valid date between 1970 and 2200"}}, nil
	}
	date := req.Params.Date.Format("2006-01-02")
	minutes := game.DateMinutes(date)
	out := api.DateMinutes{Date: req.Params.Date, Minutes: make([]api.DateMinute, 0, len(minutes))}
	for _, m := range minutes {
		pattern := string(game.Date)
		if p, lucky := game.Classify(m); lucky {
			pattern = string(p)
		}
		out.Minutes = append(out.Minutes, api.DateMinute{Time: m, Pattern: pattern})
	}
	// minuta z roku (SPEC-2.4.md): jednou, s vyšším vzorem, je-li zároveň datová nebo šťastná
	if ym, ok := game.YearMinuteOf(date); ok && !game.IsDateMinute(date, ym) {
		pattern := string(game.Year)
		if p, lucky := game.Classify(ym); lucky {
			pattern = string(p)
		}
		out.Minutes = append(out.Minutes, api.DateMinute{Time: ym, Pattern: pattern})
	}
	cc := "public, max-age=86400"
	return api.GetDateMinutes200JSONResponse{Body: out, Headers: api.GetDateMinutes200ResponseHeaders{CacheControl: &cc}}, nil
}

func (s *Server) GetLuckyDays(_ context.Context, req api.GetLuckyDaysRequestObject) (api.GetLuckyDaysResponseObject, error) {
	year := s.clock.Now().Year()
	if req.Params.Year != nil {
		year = *req.Params.Year
	}
	days := game.LuckyDays(year)
	body := make([]api.LuckyDay, 0, len(days))
	for _, d := range days {
		t, _ := time.Parse("2006-01-02", d.Date)
		body = append(body, api.LuckyDay{Date: openapi_types.Date{Time: t}, Multiplier: float32(d.Multiplier), Reason: api.LuckyDayReason(d.Reason)})
	}
	cc := "public, max-age=86400"
	return api.GetLuckyDays200JSONResponse{Body: body, Headers: api.GetLuckyDays200ResponseHeaders{CacheControl: &cc}}, nil
}

func (s *Server) DeletePlayer(ctx context.Context, _ api.DeletePlayerRequestObject) (api.DeletePlayerResponseObject, error) {
	player, ok := playerFrom(ctx)
	if !ok {
		return api.DeletePlayer401JSONResponse{ErrorJSONResponse: api.ErrorJSONResponse{Code: api.Unauthorized, Message: "missing or invalid token"}}, nil
	}
	if !s.actionLimiter.allow(player.ID, s.clock.Now()) {
		return api.DeletePlayer429JSONResponse{Code: api.RateLimited, Message: "too many requests"}, nil
	}
	if err := s.store.DeletePlayer(ctx, player.ID); err != nil {
		return nil, err
	}
	return api.DeletePlayer204Response{}, nil
}
