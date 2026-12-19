// Package http implementuje handlery vygenerovaného API rozhraní.
package http

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	nethttp "net/http"

	"github.com/zdendaf/happytime/backend/internal/api"
	"github.com/zdendaf/happytime/backend/internal/store"
	"github.com/zdendaf/happytime/backend/internal/timesync"
)

var errNotImplemented = errors.New("not implemented")

// Server implementuje api.StrictServerInterface.
type Server struct {
	store *store.Store
	clock timesync.Clock
	log   *slog.Logger
}

var _ api.StrictServerInterface = (*Server)(nil)

func NewServer(st *store.Store, clock timesync.Clock, log *slog.Logger) *Server {
	return &Server{store: st, clock: clock, log: log}
}

// Handler vrací kořenový http.Handler s napojeným API.
func (s *Server) Handler() nethttp.Handler {
	strict := api.NewStrictHandlerWithOptions(s, nil, api.StrictHTTPServerOptions{
		RequestErrorHandlerFunc: func(w nethttp.ResponseWriter, r *nethttp.Request, err error) {
			writeError(w, nethttp.StatusBadRequest, api.InvalidRequest, err.Error())
		},
		ResponseErrorHandlerFunc: func(w nethttp.ResponseWriter, r *nethttp.Request, err error) {
			if errors.Is(err, errNotImplemented) {
				writeError(w, nethttp.StatusNotImplemented, api.Unavailable, "not implemented")
				return
			}
			s.log.Error("handler failed", "path", r.URL.Path, "err", err)
			writeError(w, nethttp.StatusInternalServerError, api.Unavailable, "internal error")
		},
	})
	return api.HandlerWithOptions(strict, api.ChiServerOptions{
		ErrorHandlerFunc: func(w nethttp.ResponseWriter, r *nethttp.Request, err error) {
			writeError(w, nethttp.StatusBadRequest, api.InvalidRequest, err.Error())
		},
	})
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

// Zatím neimplementováno (kroky 3 a 5) – vrací 501.

func (s *Server) RegisterPlayer(context.Context, api.RegisterPlayerRequestObject) (api.RegisterPlayerResponseObject, error) {
	return nil, errNotImplemented
}

func (s *Server) CreateCatch(context.Context, api.CreateCatchRequestObject) (api.CreateCatchResponseObject, error) {
	return nil, errNotImplemented
}

func (s *Server) ListLuckyMinutes(context.Context, api.ListLuckyMinutesRequestObject) (api.ListLuckyMinutesResponseObject, error) {
	return nil, errNotImplemented
}

func (s *Server) GetLeaderboard(context.Context, api.GetLeaderboardRequestObject) (api.GetLeaderboardResponseObject, error) {
	return nil, errNotImplemented
}

func (s *Server) GetLeaderboardPage(context.Context, api.GetLeaderboardPageRequestObject) (api.GetLeaderboardPageResponseObject, error) {
	return nil, errNotImplemented
}

func (s *Server) GetPlayerPage(context.Context, api.GetPlayerPageRequestObject) (api.GetPlayerPageResponseObject, error) {
	return nil, errNotImplemented
}
