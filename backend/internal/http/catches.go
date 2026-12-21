package http

import (
	"context"
	"errors"
	"fmt"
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

	// Osobní čísla se losují líně při prvním zachycení (nové hráče už při registraci).
	slots, err := s.store.EnsureSlots(ctx, player.ID, now.UnixMilli(), s.draw)
	if err != nil {
		return nil, err
	}

	// Server sám určí minutu i sekundu; do tolerance po skončení minuty přichází v úvahu
	// i předchozí minuta (její sekunda je pak 60–64). Z kandidátů vyhrává ten s nejvyšším
	// počtem bodů (šťastná minuta nebo osobní minuta slotu).
	nowLocal := now.In(loc)
	var (
		best  *catchOption
		found bool
	)
	for i, c := range candidates {
		opt, ok, err := evaluateCandidate(c, nowLocal.Second()+60*i, slots, now, usage)
		if err != nil {
			return nil, err
		}
		if ok && (!found || opt.total > best.total) {
			best, found = &opt, true
		}
	}
	if !found {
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

	err = s.store.CreateCatch(ctx, store.NewCatch{
		PlayerID:     player.ID,
		LuckyMinute:  best.minute,
		LocalDate:    best.date,
		ReceivedAtMs: now.UnixMilli(),
		UsageMinutes: usage,
		Score:        best.total,
		RawScore:     best.raw,
		Slot:         best.slot,
		ExactSecond:  nowLocal.Second(),
		SecondsMult:  float64(best.secMult),
		DayMult:      float64(best.dayMult),
		PersonalMult: best.personalMult(),
		DateMinute:   best.pattern == game.Date || best.pattern == game.Year, // minuta z roku je druh datové (kind = date)
		CustomSlot:   best.customSlot,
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
			Minute:       publicMinute(*best),
			PatternLabel: patternLabels[best.pattern],
			Personal:     best.slot != nil,
			Bonuses:      best.bonuses(),
			Score:        best.total,
			PageURL:      strings.TrimRight(s.publicURL, "/") + "/p/" + url.PathEscape(player.ShareID),
			Pattern:      string(best.pattern),
		})
	}

	d, _ := time.Parse("2006-01-02", best.date)
	res := api.CreateCatch201JSONResponse{
		Score:             best.total,
		BaseScore:         best.base,
		UsageMultiplier:   float32(best.usageTenths) / 10,
		LuckyMinute:       best.minute,
		Pattern:           api.CatchResultPattern(best.pattern),
		LocalDate:         openapi_types.Date{Time: d},
		ReceivedAtMs:      now.UnixMilli(),
		SecondsMultiplier: float32(best.secMult),
		ExactSecond:       nowLocal.Format("15:04:05"),
		DayMultiplier:     float32(best.dayMult),
		GroupMultiplier:   1, // nové zachycení je vždy mimo partu; k partě se připojuje až po něm
		Slot:              best.slot,
	}
	if best.dayReason != "" {
		r := string(best.dayReason)
		res.DayReason = &r
	}
	if pm := best.personalMult(); pm != nil {
		f := float32(*pm)
		res.PersonalMultiplier = &f
	}
	return res, nil
}

// catchOption je vyhodnocené zachycení jedné kandidátní minuty.
type catchOption struct {
	minute, date string
	pattern      game.Pattern
	base         int
	secMult      int
	secPattern   game.SecondPattern
	dayMult      int
	dayReason    game.DayReason
	slot         *int // osobní minuta; nil u šťastné
	customSlot   bool // slot s ručně zadaným časem (čas se veřejně neukazuje)
	personalTens int  // osobní násobek v desetinách (10 u šťastné minuty)
	usageTenths  int
	total        int
	raw          float64 // body před skupinovým násobkem (SPEC-2.2.md §5)
}

// personalMult vrací osobní násobek k uložení; nil u šťastné minuty.
func (o catchOption) personalMult() *float64 {
	if o.slot == nil {
		return nil
	}
	f := float64(o.personalTens) / 10
	return &f
}

// publicMinute vrací minutu pro veřejné oznámení; u slotu s ručně zadaným časem prázdnou.
func publicMinute(o catchOption) string {
	if o.customSlot {
		return ""
	}
	return o.minute
}

// bonuses vrací označení vrstev pro oznámení (jen násobky nad ×1).
func (o catchOption) bonuses() []string {
	var out []string
	if o.slot != nil && o.personalTens > 10 {
		out = append(out, "osobní ×"+formatMult(float64(o.personalTens)/10))
	}
	if o.secMult > 1 {
		out = append(out, fmt.Sprintf("sekunda ×%d", o.secMult))
	}
	if o.dayMult > 1 {
		out = append(out, fmt.Sprintf("den ×%d", o.dayMult))
	}
	return out
}

// evaluateCandidate vyhodnotí minutu kandidáta. Přednost: šťastná minuta > osobní minuta slotu
// > datová minuta (SPEC-2.1.md §2.2); jinak nic.
// sec je určená sekunda od začátku minuty kandidáta (0–64).
func evaluateCandidate(c timesync.Candidate, sec int, slots []store.Slot, now time.Time, usage *int) (catchOption, bool, error) {
	usageTenths, err := game.UsageMultiplierTenths(usage)
	if err != nil {
		return catchOption{}, false, err
	}
	dayMult, dayReason := game.DayMultiplier(c.Date, c.Minute)
	o := catchOption{minute: c.Minute, date: c.Date, dayMult: dayMult, dayReason: dayReason, usageTenths: usageTenths, personalTens: 10}

	if p, ok := game.Classify(c.Minute); ok {
		base, err := game.Score(p)
		if err != nil {
			return catchOption{}, false, err
		}
		o.pattern, o.base = p, base
		o.secMult, o.secPattern, _ = game.SecondsMultiplier(c.Minute, sec)
		o.total = game.Total(base, o.secMult, dayMult, 10, usageTenths)
		o.raw = game.RawScore(base, o.secMult, dayMult, 10, usageTenths)
		return o, true, nil
	}
	for _, sl := range slots {
		if game.SlotMinute(sl.SecondOfDay) != c.Minute {
			continue
		}
		n := sl.Slot
		o.pattern, o.base, o.slot, o.customSlot = game.Personal, game.PersonalBase, &n, sl.Custom
		o.personalTens = game.PersonalMultiplierTenths(time.Duration(now.UnixMilli()-sl.SinceMs) * time.Millisecond)
		o.secMult = game.PersonalSecondsMultiplier(sl.SecondOfDay%60, sec)
		o.total = game.Total(o.base, o.secMult, dayMult, o.personalTens, usageTenths)
		o.raw = game.RawScore(o.base, o.secMult, dayMult, o.personalTens, usageTenths)
		return o, true, nil
	}
	if game.IsDateMinute(c.Date, c.Minute) {
		dayMult, dayReason = game.DateDayMultiplier(c.Date)
		o.pattern, o.base, o.dayMult, o.dayReason, o.secMult = game.Date, game.DateBase, dayMult, dayReason, 1
		o.total = game.Total(o.base, 1, dayMult, 10, usageTenths)
		o.raw = game.RawScore(o.base, 1, dayMult, 10, usageTenths)
		return o, true, nil
	}
	if game.IsYearMinute(c.Date, c.Minute) {
		dayMult, dayReason = game.DateDayMultiplier(c.Date)
		o.pattern, o.base, o.dayMult, o.dayReason, o.secMult = game.Year, game.YearBase, dayMult, dayReason, 1
		o.total = game.Total(o.base, 1, dayMult, 10, usageTenths)
		o.raw = game.RawScore(o.base, 1, dayMult, 10, usageTenths)
		return o, true, nil
	}
	return catchOption{}, false, nil
}

// secondsUntil vrací počet celých sekund (zaokrouhleno nahoru) od now do okamžiku untilMs.
func secondsUntil(untilMs int64, now time.Time) int {
	d := untilMs - now.UnixMilli()
	if d <= 0 {
		return 0
	}
	return int((d + 999) / 1000)
}
