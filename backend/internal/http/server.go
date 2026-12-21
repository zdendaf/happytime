// Package http implementuje handlery vygenerovaného API rozhraní.
package http

import (
	"context"
	"encoding/json"
	"log/slog"
	nethttp "net/http"
	"time"

	"github.com/zdendaf/happytime/backend/internal/api"
	"github.com/zdendaf/happytime/backend/internal/notify"
	"github.com/zdendaf/happytime/backend/internal/store"
	"github.com/zdendaf/happytime/backend/internal/timesync"
)

// Server implementuje api.StrictServerInterface.
type Server struct {
	store *store.Store
	clock timesync.Clock
	log   *slog.Logger

	publicURL       string
	draw            store.DrawFunc // losování slotů; v testech deterministické
	drawSecond      func() int     // sekunda 0–59 u ručně zadaného času bez sekund; v testech deterministická
	catchLimiter    *rateLimiter
	linkCodeLimiter *rateLimiter                    // žádosti o propojovací kód (per hráč)
	actionLimiter   *rateLimiter                    // nové vylosování a ruční nastavení slotu, smazání účtu (per hráč)
	linkFails       *failLimiter                    // neplatné kódy (per IP a globálně)
	backdrop        nethttp.Handler                 // pozadí webu (/bg.jpg); nil = web bez fotky
	notifier        CatchNotifier                   // oznámení o zachycení (Discord); nil = nic se neposílá
	partyNotifier   PartyNotifier                   // doplňující zpráva po zavření okna party; nil = nic se neposílá
	partyLimiter    *rateLimiter                    // založení a připojení k partě (per hráč)
	afterFunc       func(d time.Duration, f func()) // časovač zavření okna party; v testech řízený ručně
	blocks          blocklist                       // blokace IP (SPEC-admin.md §4.2)
}

// CatchNotifier přijímá oznámení o úspěšném zachycení; nesmí blokovat.
type CatchNotifier interface {
	Notify(notify.Catch)
}

// PartyNotifier přijímá oznámení o partě po zavření okna připojení; nesmí blokovat.
type PartyNotifier interface {
	NotifyParty(notify.Party)
}

// WithNotifier zapne oznamování úspěšných zachycení; umí-li notifier i zprávy o partách
// (PartyNotifier), posílají se také.
func (s *Server) WithNotifier(n CatchNotifier) *Server {
	s.notifier = n
	if pn, ok := n.(PartyNotifier); ok {
		s.partyNotifier = pn
	}
	return s
}

var _ api.StrictServerInterface = (*Server)(nil)

func NewServer(st *store.Store, clock timesync.Clock, log *slog.Logger, publicURL string) *Server {
	return &Server{store: st, clock: clock, log: log, publicURL: publicURL, draw: drawSlot, drawSecond: drawSecond, catchLimiter: newRateLimiter(catchRateLimit, catchRateWindow),
		linkCodeLimiter: newRateLimiter(linkCodeRequests, time.Minute), actionLimiter: newRateLimiter(actionRateLimit, actionRateWindow), linkFails: newFailLimiter(linkFailWindow),
		partyLimiter: newRateLimiter(partyRateLimit, partyRateWindow), afterFunc: func(d time.Duration, f func()) { time.AfterFunc(d, f) }}
}

// WithBackdrop zapne měnící se fotku na pozadí webových stránek.
func (s *Server) WithBackdrop(h nethttp.Handler) *Server {
	s.backdrop = h
	return s
}

// Handler vrací kořenový http.Handler s napojeným API.
func (s *Server) Handler() nethttp.Handler {
	strict := api.NewStrictHandlerWithOptions(s, nil, api.StrictHTTPServerOptions{
		RequestErrorHandlerFunc: func(w nethttp.ResponseWriter, r *nethttp.Request, err error) {
			writeError(w, nethttp.StatusBadRequest, api.InvalidRequest, err.Error())
		},
		ResponseErrorHandlerFunc: func(w nethttp.ResponseWriter, r *nethttp.Request, err error) {
			s.log.Error("handler failed", "path", r.URL.Path, "err", err)
			writeError(w, nethttp.StatusInternalServerError, api.Unavailable, "internal error")
		},
	})
	h := api.HandlerWithOptions(strict, api.ChiServerOptions{
		Middlewares: []api.MiddlewareFunc{s.authMiddleware},
		ErrorHandlerFunc: func(w nethttp.ResponseWriter, r *nethttp.Request, err error) {
			writeError(w, nethttp.StatusBadRequest, api.InvalidRequest, err.Error())
		},
	})
	mux := nethttp.NewServeMux()
	mux.HandleFunc("GET /favicon.svg", serveFavicon)
	if s.backdrop != nil {
		mux.Handle("GET /bg.jpg", s.backdrop)
	}
	mux.Handle("/", h)
	h = mux
	return securityHeaders(withClientIP(s.blockIP(h)))
}

func writeError(w nethttp.ResponseWriter, status int, code api.ErrorCode, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(api.Error{Code: code, Message: msg})
}

func (s *Server) GetHealth(ctx context.Context, _ api.GetHealthRequestObject) (api.GetHealthResponseObject, error) {
	if err := s.store.Ping(ctx); err != nil {
		s.log.Error("healthcheck failed", "err", err)
		return api.GetHealth503JSONResponse{ErrorJSONResponse: api.ErrorJSONResponse{
			Code: api.Unavailable, Message: "database unavailable",
		}}, nil
	}
	return api.GetHealth200JSONResponse{Status: api.Ok}, nil
}

func (s *Server) GetTime(_ context.Context, _ api.GetTimeRequestObject) (api.GetTimeResponseObject, error) {
	return api.GetTime200JSONResponse{ServerTimeMs: s.clock.Now().UnixMilli()}, nil
}

// Zatím neimplementováno (krok 5) – vrací 501.
