package http

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	nethttp "net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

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
	return newTestServerWithClock(t, fixedClock(time.Date(2026, 12, 19, 11, 11, 0, 0, time.UTC)))
}

func newTestServerWithClock(t *testing.T, clock timesync.Clock) *httptest.Server {
	t.Helper()
	st, err := store.Open(context.Background(), filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	ts := httptest.NewServer(NewServer(st, clock, log, "https://example.test").Handler())
	t.Cleanup(ts.Close)
	return ts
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
	want := time.Date(2026, 12, 19, 11, 11, 0, 0, time.UTC).UnixMilli()
	if body.ServerTimeMs != want {
		t.Fatalf("serverTimeMs = %d, want %d", body.ServerTimeMs, want)
	}
}
