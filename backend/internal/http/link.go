package http

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"math/big"
	nethttp "net/http"
	"net/netip"
	"strings"
	"sync"
	"time"

	"github.com/zdendaf/happytime/backend/internal/api"
	"github.com/zdendaf/happytime/backend/internal/store"
)

const (
	linkCodeTTL      = 5 * time.Minute
	linkCodeRequests = 5 // žádostí o kód za minutu na hráče

	// Omezení špatných pokusů o zadání kódu: 6 číslic se dá hádat, proto je limit
	// globální (nezávislý na tom, odkud pokusy chodí) i na adresu.
	linkFailWindow    = 10 * time.Minute
	linkFailPerClient = 5
	linkFailGlobal    = 30
)

type clientIPKey struct{}

// clientIP vrací adresu klienta: za reverzní proxy poslední hodnotu X-Forwarded-For
// (přidává ji naše proxy, na rozdíl od zbytku, který může podvrhnout klient).
func clientIP(r *nethttp.Request) string {
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		parts := strings.Split(xff, ",")
		if a, err := netip.ParseAddr(strings.TrimSpace(parts[len(parts)-1])); err == nil {
			return a.String()
		}
	}
	if ap, err := netip.ParseAddrPort(r.RemoteAddr); err == nil {
		return ap.Addr().String()
	}
	return r.RemoteAddr
}

// withClientIP uloží adresu klienta do kontextu pro strict handlery.
func withClientIP(next nethttp.Handler) nethttp.Handler {
	return nethttp.HandlerFunc(func(w nethttp.ResponseWriter, r *nethttp.Request) {
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), clientIPKey{}, clientIP(r))))
	})
}

// failLimiter počítá neúspěšné pokusy v klouzavém okně podle klíče.
type failLimiter struct {
	mu     sync.Mutex
	window time.Duration
	fails  map[string][]time.Time
}

func newFailLimiter(window time.Duration) *failLimiter {
	return &failLimiter{window: window, fails: map[string][]time.Time{}}
}

func (l *failLimiter) prune(key string, now time.Time) []time.Time {
	cutoff := now.Add(-l.window)
	kept := l.fails[key][:0]
	for _, t := range l.fails[key] {
		if t.After(cutoff) {
			kept = append(kept, t)
		}
	}
	if len(kept) == 0 {
		delete(l.fails, key)
	} else {
		l.fails[key] = kept
	}
	return kept
}

// retryAfter vrací, za jak dlouho lze zkusit znovu, pokud je klíč nad limitem; jinak 0.
func (l *failLimiter) retryAfter(key string, limit int, now time.Time) time.Duration {
	l.mu.Lock()
	defer l.mu.Unlock()
	kept := l.prune(key, now)
	if len(kept) < limit {
		return 0
	}
	return kept[len(kept)-limit].Add(l.window).Sub(now)
}

func (l *failLimiter) record(key string, now time.Time) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.fails[key] = append(l.prune(key, now), now)
}

// newLinkCode vrací rovnoměrně náhodný šestimístný kód.
func newLinkCode() (string, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(1_000_000))
	if err != nil {
		return "", fmt.Errorf("random code: %w", err)
	}
	return fmt.Sprintf("%06d", n.Int64()), nil
}

func (s *Server) CreateLinkCode(ctx context.Context, _ api.CreateLinkCodeRequestObject) (api.CreateLinkCodeResponseObject, error) {
	player, ok := playerFrom(ctx)
	if !ok {
		return api.CreateLinkCode401JSONResponse{ErrorJSONResponse: api.ErrorJSONResponse{Code: api.Unauthorized, Message: "missing or invalid token"}}, nil
	}
	now := s.clock.Now()
	if !s.linkCodeLimiter.allow(player.ID, now) {
		return api.CreateLinkCode429JSONResponse{Code: string(api.RateLimited), Message: "too many link codes", RetryAfterSec: 60}, nil
	}
	for range 5 { // kolize s cizím aktivním kódem je vzácná; zkusíme jiný
		code, err := newLinkCode()
		if err != nil {
			return nil, err
		}
		err = s.store.SaveLinkCode(ctx, player.ID, HashToken(code), now.UnixMilli(), now.Add(linkCodeTTL).UnixMilli())
		if errors.Is(err, store.ErrLinkCodeTaken) {
			continue
		}
		if err != nil {
			return nil, err
		}
		return api.CreateLinkCode201JSONResponse{Code: code, ExpiresInSec: int(linkCodeTTL.Seconds())}, nil
	}
	return nil, errors.New("could not allocate a unique link code")
}

func (s *Server) LinkDevice(ctx context.Context, req api.LinkDeviceRequestObject) (api.LinkDeviceResponseObject, error) {
	bad := func(code api.ErrorCode, msg string) api.LinkDeviceResponseObject {
		return api.LinkDevice400JSONResponse{ErrorJSONResponse: api.ErrorJSONResponse{Code: code, Message: msg}}
	}
	if req.Body == nil {
		return bad(api.InvalidRequest, "missing body"), nil
	}
	b := req.Body
	switch {
	case !linkCodeRe.MatchString(b.Code):
		return bad(api.InvalidRequest, "code must be 6 digits"), nil
	case !deviceHashRe.MatchString(b.DeviceHash):
		return bad(api.InvalidRequest, "deviceHash must be 64 lowercase hex chars"), nil
	case b.TzOffset < tzMin || b.TzOffset > tzMax:
		return bad(api.InvalidRequest, "tzOffset out of range"), nil
	}
	tzName := ""
	if b.TimeZone != nil {
		tzName = *b.TimeZone
		if !validTimeZone(tzName) {
			return bad(api.InvalidRequest, "unknown timeZone"), nil
		}
	}

	if blocked, err := s.store.IsDeviceBlocked(ctx, b.DeviceHash); err != nil {
		return nil, err
	} else if blocked {
		return api.LinkDevice403JSONResponse{Code: api.Blocked, Message: "this device is blocked"}, nil
	}

	now := s.clock.Now()
	ip, _ := ctx.Value(clientIPKey{}).(string)
	for _, l := range []struct {
		key   string
		limit int
	}{{"ip:" + ip, linkFailPerClient}, {"global", linkFailGlobal}} {
		if wait := s.linkFails.retryAfter(l.key, l.limit, now); wait > 0 {
			return api.LinkDevice429JSONResponse{Code: string(api.RateLimited), Message: "too many invalid codes", RetryAfterSec: int(wait.Seconds()) + 1}, nil
		}
	}

	token, err := randomString(32)
	if err != nil {
		return nil, err
	}
	lp, err := s.store.LinkDevice(ctx, HashToken(b.Code), now.UnixMilli(), store.NewDevice{
		DeviceHash: b.DeviceHash, TokenHash: HashToken(token), TzOffset: b.TzOffset, TzName: tzName,
	})
	switch {
	case errors.Is(err, store.ErrInvalidLinkCode):
		s.linkFails.record("ip:"+ip, now)
		s.linkFails.record("global", now)
		return bad(api.InvalidCode, "invalid or expired code"), nil
	case errors.Is(err, store.ErrDeviceRegistered):
		// Rozlišitelná odpověď by jinak byla věštírna platných kódů: počítá se jako pokus.
		s.linkFails.record("ip:"+ip, now)
		s.linkFails.record("global", now)
		return api.LinkDevice409JSONResponse{Code: api.DeviceRegistered, Message: "device already registered"}, nil
	case err != nil:
		return nil, err
	}
	return api.LinkDevice201JSONResponse{PlayerId: lp.ID, Token: token, ShareId: lp.ShareID, Nickname: lp.Nickname}, nil
}
