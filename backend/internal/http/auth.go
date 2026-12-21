package http

import (
	"context"
	"errors"
	nethttp "net/http"
	"strings"

	"github.com/zdendaf/happytime/backend/internal/api"
	"github.com/zdendaf/happytime/backend/internal/store"
)

type ctxKey struct{}

// Cesty vyžadující Bearer token (podle security v openapi.yaml).
var protectedPrefixes = []string{"/v1/catches", "/v1/leaderboard", "/v1/players/me", "/v1/parties"}

func isProtected(path string) bool {
	for _, p := range protectedPrefixes {
		if path == p || strings.HasPrefix(path, p+"/") {
			return true
		}
	}
	return false
}

func playerFrom(ctx context.Context) (store.Player, bool) {
	p, ok := ctx.Value(ctxKey{}).(store.Player)
	return p, ok
}

// authMiddleware ověří Bearer token u chráněných cest a uloží hráče do kontextu.
func (s *Server) authMiddleware(next nethttp.Handler) nethttp.Handler {
	return nethttp.HandlerFunc(func(w nethttp.ResponseWriter, r *nethttp.Request) {
		if !isProtected(r.URL.Path) {
			next.ServeHTTP(w, r)
			return
		}
		token, ok := bearerToken(r)
		if !ok {
			writeError(w, nethttp.StatusUnauthorized, api.Unauthorized, "missing or invalid token")
			return
		}
		p, err := s.store.PlayerByTokenHash(r.Context(), HashToken(token))
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, nethttp.StatusUnauthorized, api.Unauthorized, "missing or invalid token")
			return
		}
		if err != nil {
			s.log.Error("auth lookup failed", "err", err)
			writeError(w, nethttp.StatusInternalServerError, api.Unavailable, "internal error")
			return
		}
		// Zablokovaný hráč smí jen smazat vlastní účet (právo na výmaz).
		if p.Banned(s.clock.Now().UnixMilli()) && (r.Method != nethttp.MethodDelete || r.URL.Path != "/v1/players/me") {
			writeError(w, nethttp.StatusForbidden, api.AccountBanned, "account is banned")
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), ctxKey{}, p)))
	})
}

func bearerToken(r *nethttp.Request) (string, bool) {
	scheme, token, found := strings.Cut(r.Header.Get("Authorization"), " ")
	if !found || !strings.EqualFold(scheme, "Bearer") || token == "" {
		return "", false
	}
	return token, true
}
