package http

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	nethttp "net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/zdendaf/happytime/backend/internal/game"
	"github.com/zdendaf/happytime/backend/internal/store"
	"github.com/zdendaf/happytime/backend/internal/timesync"
)

type fixedClock time.Time

func (c fixedClock) Now() time.Time { return time.Time(c) }

// testClock je nastavitelné hodiny.
type testClock struct{ t time.Time }

func (c *testClock) Now() time.Time { return c.t }

func newTestServer(t *testing.T) *httptest.Server {
	t.Helper()
	return newTestServerWithClock(t, fixedClock(t1111))
}

func newTestServerWithClock(t *testing.T, clock timesync.Clock) *httptest.Server {
	t.Helper()
	ts, _ := newTestServerAndServer(t, clock)
	return ts
}

// newTestServerAndServer vrací i Server, aby test sáhl na úložiště, oznamovač a časovače.
func newTestServerAndServer(t *testing.T, clock timesync.Clock) (*httptest.Server, *Server) {
	t.Helper()
	st, err := store.Open(context.Background(), filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	srv := NewServer(st, clock, log, "https://example.test")
	srv.draw = testDraw()
	srv.drawSecond = testDrawSecond
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)
	return ts, srv
}

func TestHealthz(t *testing.T) {
	ts := newTestServer(t)
	resp, err := nethttp.Get(ts.URL + "/healthz")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != nethttp.StatusOK {
		t.Fatalf("status = %d", resp.StatusCode)
	}
	var body struct{ Status string }
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil || body.Status != "ok" {
		t.Fatalf("body = %+v, err=%v", body, err)
	}
}

func TestTime(t *testing.T) {
	ts := newTestServer(t)
	resp, err := nethttp.Get(ts.URL + "/v1/time")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != nethttp.StatusOK {
		t.Fatalf("status = %d", resp.StatusCode)
	}
	var body struct{ ServerTimeMs int64 }
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	want := t1111.UnixMilli()
	if body.ServerTimeMs != want {
		t.Fatalf("serverTimeMs = %d, want %d", body.ServerTimeMs, want)
	}
}

// testDrawSecond je deterministická sekunda u ručně zadaného času bez sekund.
func testDrawSecond() int { return 42 }

// testDraw losuje sloty deterministicky: dopoledne od 06:17, vždy jinou minutu, která není
// šťastná ani obsazená. Náhodný slot by se jednou za čas trefil do minuty, kterou test klepe.
func testDraw() store.DrawFunc {
	next := 6*60 + 17
	return func(taken map[int]bool) (int, error) {
		for ; next < 24*60; next++ {
			h, m := next/60, next%60
			if _, lucky := game.Classify(fmt.Sprintf("%02d:%02d", h, m)); lucky || taken[next] {
				continue
			}
			next++
			return (next-1)*60 + 18, nil
		}
		return 0, errors.New("no free minute")
	}
}
