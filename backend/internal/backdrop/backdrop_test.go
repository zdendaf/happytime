package backdrop

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

var jpeg = []byte{0xFF, 0xD8, 0xFF, 0xE0, 0, 1, 2, 3}

func newBackdrop(t *testing.T, h http.HandlerFunc) *Backdrop {
	t.Helper()
	ts := httptest.NewServer(h)
	t.Cleanup(ts.Close)
	return New(filepath.Join(t.TempDir(), "bg.jpg"), ts.URL, time.Hour, slog.New(slog.NewTextHandler(io.Discard, nil)))
}

func serve(b *Backdrop) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	b.ServeHTTP(rec, httptest.NewRequest("GET", "/bg.jpg", nil))
	return rec
}

func TestRefreshAndServe(t *testing.T) {
	b := newBackdrop(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "image/jpeg")
		_, _ = w.Write(jpeg)
	})
	if serve(b).Code != 404 {
		t.Fatal("expected 404 before first refresh")
	}
	if err := b.Refresh(context.Background()); err != nil {
		t.Fatal(err)
	}
	rec := serve(b)
	if rec.Code != 200 || rec.Header().Get("Content-Type") != "image/jpeg" || rec.Body.Len() != len(jpeg) {
		t.Fatalf("got %d %q %d bytes", rec.Code, rec.Header().Get("Content-Type"), rec.Body.Len())
	}
	if rec.Header().Get("Cache-Control") == "" {
		t.Fatal("missing Cache-Control")
	}
}

func TestRefreshRejectsBadSources(t *testing.T) {
	cases := map[string]http.HandlerFunc{
		"status": func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(500) },
		"type": func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write(jpeg)
		},
		"magic": func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "image/jpeg")
			_, _ = w.Write([]byte("<html>"))
		},
		"big": func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "image/jpeg")
			_, _ = w.Write(jpeg)
			_, _ = w.Write(make([]byte, MaxBytes))
		},
	}
	for name, h := range cases {
		t.Run(name, func(t *testing.T) {
			b := newBackdrop(t, h)
			if err := b.Refresh(context.Background()); err == nil {
				t.Fatal("expected error")
			}
			if serve(b).Code != 404 {
				t.Fatal("bad image must not be stored")
			}
		})
	}
}

func TestFailedRefreshKeepsOldImage(t *testing.T) {
	fail := false
	b := newBackdrop(t, func(w http.ResponseWriter, _ *http.Request) {
		if fail {
			w.WriteHeader(503)
			return
		}
		w.Header().Set("Content-Type", "image/jpeg")
		_, _ = w.Write(jpeg)
	})
	if err := b.Refresh(context.Background()); err != nil {
		t.Fatal(err)
	}
	fail = true
	if err := b.Refresh(context.Background()); err == nil {
		t.Fatal("expected error")
	}
	if serve(b).Code != 200 {
		t.Fatal("old image should stay")
	}
}

func TestUntilStale(t *testing.T) {
	b := newBackdrop(t, func(http.ResponseWriter, *http.Request) {})
	if b.untilStale() > 0 {
		t.Fatal("missing file is stale")
	}
	if err := os.WriteFile(b.path, jpeg, 0o644); err != nil {
		t.Fatal(err)
	}
	if d := b.untilStale(); d <= 0 || d > time.Hour {
		t.Fatalf("fresh file: %v", d)
	}
	old := time.Now().Add(-2 * time.Hour)
	_ = os.Chtimes(b.path, old, old)
	if b.untilStale() > 0 {
		t.Fatal("old file is stale")
	}
}
