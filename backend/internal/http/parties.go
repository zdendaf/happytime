package http

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/zdendaf/happytime/backend/internal/api"
	"github.com/zdendaf/happytime/backend/internal/game"
	"github.com/zdendaf/happytime/backend/internal/notify"
	"github.com/zdendaf/happytime/backend/internal/store"
	"github.com/zdendaf/happytime/backend/internal/timesync"
)

const (
	partyRateLimit  = 10 // založení a připojení k partě: požadavků za minutu na hráče
	partyRateWindow = time.Minute

	tokenPrefix = "ht1:"          // verze formátu kódu přenášeného NFC a QR (SPEC-2.2.md §7.1)
	tokenLen    = 11              // 8 náhodných bajtů v base64url bez paddingu
	closeGrace  = 2 * time.Second // rezerva po konci okna, než se pošle zpráva o partě
	closeWait   = 5 * time.Second // nejdéle trvá čtení party při odeslání zprávy
)

func apiMembers(info store.PartyInfo) []api.PartyMember {
	out := make([]api.PartyMember, 0, len(info.Members))
	for _, m := range info.Members {
		out = append(out, api.PartyMember{Nickname: m.Nickname, Founder: m.Founder})
	}
	return out
}

// apiParty sestaví stav party; token je jen v odpovědi na první založení.
func apiParty(info store.PartyInfo, nowMs int64, token string) api.Party {
	p := api.Party{
		PartyId:     info.ID,
		Minute:      info.Minute,
		Open:        nowMs <= info.JoinUntilMs,
		JoinUntilMs: info.JoinUntilMs,
		Members:     apiMembers(info),
		Multiplier:  float32(info.MultiplierTenths()) / 10,
	}
	if token != "" {
		p.Token = &token
	}
	return p
}

// CreateParty zakládá partu zakladateli dnešního zachycení šťastné nebo datové minuty.
func (s *Server) CreateParty(ctx context.Context, req api.CreatePartyRequestObject) (api.CreatePartyResponseObject, error) {
	player, ok := playerFrom(ctx)
	if !ok {
		return api.CreateParty401JSONResponse{Code: api.Unauthorized, Message: "missing or invalid token"}, nil
	}
	now := s.clock.Now()
	if !s.partyLimiter.allow(player.ID, now) {
		return api.CreateParty429JSONResponse{Code: api.RateLimited, Message: "too many requests"}, nil
	}
	if req.Body == nil {
		return api.CreateParty400JSONResponse{ErrorJSONResponse: api.ErrorJSONResponse{Code: api.InvalidRequest, Message: "minute is required"}}, nil
	}
	if _, ok := game.MinuteOfDay(req.Body.Minute); !ok {
		return api.CreateParty400JSONResponse{ErrorJSONResponse: api.ErrorJSONResponse{Code: api.InvalidRequest, Message: "minute must be HH:MM"}}, nil
	}

	// Partu lze založit jen v okně té minuty (do jejího konce + tolerance), v zóně hráče.
	loc := timesync.Location(player.TzName, player.TzOffset)
	nowLocal := now.In(loc)
	var (
		date     string
		deadline time.Time
		found    bool
	)
	for i, c := range timesync.Candidates(now, loc) {
		if c.Minute != req.Body.Minute {
			continue
		}
		start := time.Date(nowLocal.Year(), nowLocal.Month(), nowLocal.Day(), nowLocal.Hour(), nowLocal.Minute(), 0, 0, loc).Add(-time.Duration(i) * time.Minute)
		date, deadline, found = c.Date, start.Add(time.Minute+timesync.Tolerance), true
		break
	}
	if !found {
		return api.CreateParty409JSONResponse{Code: api.PartyClosed, Message: "the party window of this minute has ended"}, nil
	}
	joinUntil := now.Add(game.PartyJoinWindow)
	if joinUntil.After(deadline) {
		joinUntil = deadline // okno nikdy nepřesáhne konec minuty + tolerance
	}

	token, err := randomString(8)
	if err != nil {
		return nil, err
	}
	info, created, err := s.store.CreateParty(ctx, store.NewParty{
		FounderID: player.ID, LocalDate: date, Minute: req.Body.Minute, TokenHash: HashToken(token),
		NowMs: now.UnixMilli(), JoinUntilMs: joinUntil.UnixMilli(), DeadlineMs: deadline.UnixMilli(),
	})
	switch {
	case errors.Is(err, store.ErrNoCatch):
		return api.CreateParty409JSONResponse{Code: api.NoCatch, Message: "catch this lucky or date minute first"}, nil
	case errors.Is(err, store.ErrPartyClosed):
		return api.CreateParty409JSONResponse{Code: api.PartyClosed, Message: "the party window of this minute has ended"}, nil
	case errors.Is(err, store.ErrOwnParty):
		return api.CreateParty409JSONResponse{Code: api.OwnParty, Message: "already in a party of this minute"}, nil
	case errors.Is(err, store.ErrPartyLimit):
		return api.CreateParty409JSONResponse{Code: api.PartyLimit, Message: "at most 3 parties per day"}, nil
	case err != nil:
		return nil, err
	}
	if !created {
		return api.CreateParty200JSONResponse(apiParty(info, now.UnixMilli(), "")), nil
	}
	s.scheduleClose(info.ID, info.JoinUntilMs-now.UnixMilli())
	return api.CreateParty201JSONResponse(apiParty(info, now.UnixMilli(), token)), nil
}

// JoinParty připojí hráče k partě podle kódu přečteného z NFC nebo QR.
func (s *Server) JoinParty(ctx context.Context, req api.JoinPartyRequestObject) (api.JoinPartyResponseObject, error) {
	player, ok := playerFrom(ctx)
	if !ok {
		return api.JoinParty401JSONResponse{Code: api.Unauthorized, Message: "missing or invalid token"}, nil
	}
	now := s.clock.Now()
	if !s.partyLimiter.allow(player.ID, now) {
		return api.JoinParty429JSONResponse{Code: api.RateLimited, Message: "too many requests"}, nil
	}
	if req.Body == nil || req.Body.Token == "" {
		return api.JoinParty400JSONResponse{ErrorJSONResponse: api.ErrorJSONResponse{Code: api.InvalidRequest, Message: "token is required"}}, nil
	}
	token := strings.TrimPrefix(req.Body.Token, tokenPrefix) // klient smí poslat i kód s předponou ht1:
	if len(token) != tokenLen {
		return api.JoinParty404JSONResponse{Code: api.PartyNotFound, Message: "no such party"}, nil
	}
	res, err := s.store.JoinParty(ctx, player.ID, HashToken(token), now.UnixMilli())
	switch {
	case errors.Is(err, store.ErrPartyNotFound):
		return api.JoinParty404JSONResponse{Code: api.PartyNotFound, Message: "no such party"}, nil
	case errors.Is(err, store.ErrPartyClosed):
		return api.JoinParty409JSONResponse{Code: api.PartyClosed, Message: "the join window has ended"}, nil
	case errors.Is(err, store.ErrNoCatch):
		return api.JoinParty409JSONResponse{Code: api.NoCatch, Message: "catch the same minute first"}, nil
	case errors.Is(err, store.ErrOwnParty):
		return api.JoinParty409JSONResponse{Code: api.OwnParty, Message: "own party or already in a party of this minute"}, nil
	case errors.Is(err, store.ErrPairLimit):
		return api.JoinParty409JSONResponse{Code: api.PairLimit, Message: "you already shared a party with this player today"}, nil
	case errors.Is(err, store.ErrPartyFull):
		return api.JoinParty409JSONResponse{Code: api.PartyFull, Message: "the party is full"}, nil
	case errors.Is(err, store.ErrSameDevice):
		return api.JoinParty409JSONResponse{Code: api.SameDevice, Message: "same device as the founder"}, nil
	case errors.Is(err, store.ErrPartyLimit):
		return api.JoinParty409JSONResponse{Code: api.PartyLimit, Message: "at most 3 parties per day"}, nil
	case err != nil:
		return nil, err
	}
	founder := ""
	for _, m := range res.Members {
		if m.Founder {
			founder = m.Nickname
		}
	}
	return api.JoinParty200JSONResponse{
		PartyId:    res.ID,
		Founder:    founder,
		Members:    apiMembers(res.PartyInfo),
		Multiplier: float32(res.MultiplierTenths()) / 10,
		Score:      res.Score,
		MyBonus:    res.Bonus,
	}, nil
}

// GetParty vrací stav party jejímu členovi.
func (s *Server) GetParty(ctx context.Context, req api.GetPartyRequestObject) (api.GetPartyResponseObject, error) {
	player, ok := playerFrom(ctx)
	if !ok {
		return api.GetParty401JSONResponse{Code: api.Unauthorized, Message: "missing or invalid token"}, nil
	}
	info, err := s.store.PartyForMember(ctx, req.Id, player.ID)
	if errors.Is(err, store.ErrPartyNotFound) {
		return api.GetParty404JSONResponse{Code: api.PartyNotFound, Message: "no such party"}, nil
	}
	if err != nil {
		return nil, err
	}
	return api.GetParty200JSONResponse(apiParty(info, s.clock.Now().UnixMilli(), "")), nil
}

// scheduleClose naplánuje doplňující zprávu o partě po zavření okna připojení. Časovač je jen
// v paměti: po restartu serveru se zpráva neodešle (SPEC-2.2.md §10.4).
func (s *Server) scheduleClose(partyID int64, untilCloseMs int64) {
	if s.partyNotifier == nil {
		return
	}
	d := time.Duration(max(untilCloseMs, 0))*time.Millisecond + closeGrace
	s.afterFunc(d, func() { s.announceParty(partyID) })
}

// announceParty pošle zprávu o partě, pokud v ní po zavření okna zbyli alespoň dva členové.
func (s *Server) announceParty(partyID int64) {
	ctx, cancel := context.WithTimeout(context.Background(), closeWait)
	defer cancel()
	info, err := s.store.PartyByID(ctx, partyID)
	if err != nil {
		if !errors.Is(err, store.ErrPartyNotFound) { // smazaná parta (např. zneplatněním) se mlčky přeskočí
			s.log.Warn("party announcement skipped", "partyId", partyID, "err", err)
		}
		return
	}
	if len(info.Members) < 2 {
		return
	}
	names := make([]string, 0, len(info.Members))
	for _, m := range info.Members {
		names = append(names, m.Nickname)
	}
	s.partyNotifier.NotifyParty(notify.Party{
		Nicknames:  names,
		Minute:     info.Minute,
		Multiplier: float64(info.MultiplierTenths()) / 10,
	})
}
