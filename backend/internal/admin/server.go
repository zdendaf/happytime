// Package admin implementuje admin API (SPEC-admin.md): vlastní handler pro samostatný port,
// ověření tokenů správce a mapování chyb. S veřejným Handler() nemá nic společného.
package admin

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net"
	nethttp "net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/zdendaf/happytime/backend/internal/admin/token"
	"github.com/zdendaf/happytime/backend/internal/adminapi"
	"github.com/zdendaf/happytime/backend/internal/store"
	"github.com/zdendaf/happytime/backend/internal/timesync"
)

const (
	authFailLimit  = 10 // neúspěšných ověření za okno na zdrojovou adresu
	authFailWindow = time.Minute
)

type actorKey struct{}

// Server implementuje adminapi.StrictServerInterface.
type Server struct {
	store  *store.Store
	clock  timesync.Clock
	log    *slog.Logger
	tokens []token.Token

	fails      *failLimiter
	onIPChange func() // volá se po každé změně blokací IP (obnova seznamu v paměti veřejného serveru)
}

var _ adminapi.StrictServerInterface = (*Server)(nil)

// NewServer vytvoří admin server s ověřenými tokeny (viz token.Parse).
func NewServer(st *store.Store, clock timesync.Clock, log *slog.Logger, tokens []token.Token) *Server {
	return &Server{store: st, clock: clock, log: log, tokens: tokens, fails: &failLimiter{window: authFailWindow, hits: map[string][]time.Time{}}}
}

// OnIPBlocksChanged nastaví funkci volanou po každé změně blokací IP.
func (s *Server) OnIPBlocksChanged(f func()) *Server {
	s.onIPChange = f
	return s
}

func (s *Server) ipChanged() {
	if s.onIPChange != nil {
		s.onIPChange()
	}
}

// Handler vrací kořenový handler admin API; každý požadavek musí projít ověřením tokenu.
func (s *Server) Handler() nethttp.Handler {
	strict := adminapi.NewStrictHandlerWithOptions(s, nil, adminapi.StrictHTTPServerOptions{
		RequestErrorHandlerFunc: func(w nethttp.ResponseWriter, _ *nethttp.Request, err error) {
			writeError(w, nethttp.StatusBadRequest, adminapi.InvalidRequest, err.Error())
		},
		ResponseErrorHandlerFunc: func(w nethttp.ResponseWriter, r *nethttp.Request, err error) {
			s.writeFailure(w, r, err)
		},
	})
	h := adminapi.HandlerWithOptions(strict, adminapi.ChiServerOptions{
		ErrorHandlerFunc: func(w nethttp.ResponseWriter, _ *nethttp.Request, err error) {
			writeError(w, nethttp.StatusBadRequest, adminapi.InvalidRequest, err.Error())
		},
	})
	return s.auth(h)
}

// auth ověří Bearer token a roli (GET = read, ostatní = write). Selhání ověření se loguje bez tokenu
// a omezuje na authFailLimit za minutu na zdrojovou adresu.
func (s *Server) auth(next nethttp.Handler) nethttp.Handler {
	return nethttp.HandlerFunc(func(w nethttp.ResponseWriter, r *nethttp.Request) {
		now := s.clock.Now()
		src, _, err := net.SplitHostPort(r.RemoteAddr)
		if err != nil {
			src = r.RemoteAddr
		}
		if wait := s.fails.retryAfter(src, authFailLimit, now); wait > 0 {
			w.Header().Set("Retry-After", strconv.Itoa(int(wait.Seconds())+1))
			writeError(w, nethttp.StatusTooManyRequests, adminapi.RateLimited, "too many failed authentication attempts")
			return
		}
		secret, ok := bearer(r)
		var tok token.Token
		if ok {
			tok, ok = token.Match(s.tokens, secret)
		}
		if !ok {
			s.fails.record(src, now)
			s.log.Warn("admin auth failed", "src", src, "method", r.Method, "path", r.URL.Path)
			writeError(w, nethttp.StatusUnauthorized, adminapi.Unauthorized, "missing or invalid token")
			return
		}
		need := token.Write
		if r.Method == nethttp.MethodGet || r.Method == nethttp.MethodHead {
			need = token.Read
		}
		if !tok.Role.Allows(need) {
			writeError(w, nethttp.StatusForbidden, adminapi.Forbidden, "token role does not allow this operation")
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), actorKey{}, tok.Name)))
	})
}

func bearer(r *nethttp.Request) (string, bool) {
	h := r.Header.Get("Authorization")
	if len(h) < 8 || !strings.EqualFold(h[:7], "Bearer ") {
		return "", false
	}
	return h[7:], h[7:] != ""
}

func actorFrom(ctx context.Context) string {
	a, _ := ctx.Value(actorKey{}).(string)
	return a
}

// apiError nese stav a kód odpovědi z handleru.
type apiError struct {
	status int
	code   adminapi.ErrorCode
	msg    string
}

func (e *apiError) Error() string { return e.msg }

func badRequest(msg string) error {
	return &apiError{nethttp.StatusBadRequest, adminapi.InvalidRequest, msg}
}

func writeError(w nethttp.ResponseWriter, status int, code adminapi.ErrorCode, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(adminapi.Error{Code: code, Message: msg})
}

// writeFailure mapuje chyby handlerů a store na odpověď {code, message}.
func (s *Server) writeFailure(w nethttp.ResponseWriter, r *nethttp.Request, err error) {
	var ae *apiError
	switch {
	case errors.As(err, &ae):
		writeError(w, ae.status, ae.code, ae.msg)
	case errors.Is(err, store.ErrNotFound):
		writeError(w, nethttp.StatusNotFound, adminapi.NotFound, "not found")
	case errors.Is(err, store.ErrConflict):
		writeError(w, nethttp.StatusConflict, adminapi.Conflict, "conflict: nothing to change or already in that state")
	default:
		s.log.Error("admin handler failed", "path", r.URL.Path, "err", err)
		writeError(w, nethttp.StatusInternalServerError, adminapi.Unavailable, "internal error")
	}
}

// failLimiter počítá neúspěšná ověření v klouzavém okně podle zdrojové adresy.
type failLimiter struct {
	mu     sync.Mutex
	window time.Duration
	hits   map[string][]time.Time
}

func (l *failLimiter) prune(key string, now time.Time) []time.Time {
	cutoff := now.Add(-l.window)
	kept := l.hits[key][:0]
	for _, t := range l.hits[key] {
		if t.After(cutoff) {
			kept = append(kept, t)
		}
	}
	if len(kept) == 0 {
		delete(l.hits, key)
	} else {
		l.hits[key] = kept
	}
	return kept
}

// retryAfter vrací, za jak dlouho lze zkusit znovu, je-li klíč nad limitem; jinak 0.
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
	l.hits[key] = append(l.prune(key, now), now)
}
