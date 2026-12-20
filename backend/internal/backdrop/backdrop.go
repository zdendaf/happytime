// Package backdrop drží pozadí webového žebříčku: čas od času stáhne novou
// fotku z volného zdroje, uloží ji na disk a servíruje ze své domény. Prohlížeč
// tak nikdy nekontaktuje cizí server a stránka může mít přísné CSP bez skriptů.
package backdrop

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	// MaxBytes je horní mez velikosti stahované fotky.
	MaxBytes = 6 << 20
	// DefaultURL vrací při každém dotazu jinou volnou fotku (Picsum, fotky z Unsplash).
	DefaultURL = "https://picsum.photos/1600/1000.jpg"

	cacheMaxAge = 5 * time.Minute
	retryAfter  = 5 * time.Minute
)

// Backdrop spravuje jednu uloženou fotku na pozadí.
type Backdrop struct {
	path     string
	srcURL   string
	interval time.Duration
	client   *http.Client
	log      *slog.Logger
}

// New vytvoří správce pozadí; fotka se ukládá do path, stahuje se ze srcURL
// nejvýše jednou za interval.
func New(path, srcURL string, interval time.Duration, log *slog.Logger) *Backdrop {
	return &Backdrop{
		path: path, srcURL: srcURL, interval: interval, log: log,
		client: &http.Client{Timeout: 20 * time.Second},
	}
}

// Run drží fotku čerstvou, dokud se nezruší ctx. Selhání jen zaloguje a zkusí
// to později; dosavadní fotka zůstává.
func (b *Backdrop) Run(ctx context.Context) {
	for {
		wait := b.untilStale()
		if wait <= 0 {
			if err := b.Refresh(ctx); err != nil {
				b.log.Warn("background refresh failed", "err", err)
				wait = retryAfter
			} else {
				wait = b.interval
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
	}
}

func (b *Backdrop) untilStale() time.Duration {
	fi, err := os.Stat(b.path)
	if err != nil {
		return 0
	}
	return b.interval - time.Since(fi.ModTime())
}

// Refresh stáhne novou fotku a atomicky ji nahradí.
func (b *Backdrop) Refresh(ctx context.Context) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, b.srcURL, nil)
	if err != nil {
		return err
	}
	resp, err := b.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("source returned %s", resp.Status)
	}
	if ct := resp.Header.Get("Content-Type"); !strings.HasPrefix(ct, "image/jpeg") {
		return fmt.Errorf("unexpected content type %q", ct)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, MaxBytes+1))
	if err != nil {
		return err
	}
	if len(data) > MaxBytes {
		return errors.New("image too large")
	}
	if len(data) < 3 || data[0] != 0xFF || data[1] != 0xD8 {
		return errors.New("not a JPEG")
	}
	tmp := b.path + ".tmp"
	if err := os.MkdirAll(filepath.Dir(b.path), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, b.path)
}

// ServeHTTP vrací aktuální fotku, nebo 404, dokud žádná není.
func (b *Backdrop) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f, err := os.Open(b.path)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "image/jpeg")
	w.Header().Set("Cache-Control", fmt.Sprintf("public, max-age=%d", int(cacheMaxAge.Seconds())))
	http.ServeContent(w, r, "", fi.ModTime(), f)
}
