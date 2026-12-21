package http

import (
	"bytes"
	"context"
	"encoding/json"
	"image/png"
	"io"
	"log/slog"
	nethttp "net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/zdendaf/happytime/backend/internal/store"
)

func get(t *testing.T, url string) (*nethttp.Response, string) {
	t.Helper()
	resp, err := nethttp.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp, string(b)
}

func registerFull(t *testing.T, base, id, nick string) (token, shareID string) {
	t.Helper()
	resp, out := post(t, base+"/v1/players", map[string]any{"deviceHash": strings.Repeat(id, 32), "nickname": nick, "tzOffset": 0})
	if resp.StatusCode != 201 {
		t.Fatalf("register: %d %s", resp.StatusCode, out)
	}
	var r struct{ Token, ShareID string }
	_ = json.Unmarshal(out, &r)
	return r.Token, r.ShareID
}

func TestPlayerPageOGTags(t *testing.T) {
	ts := newTestServerWithClock(t, &testClock{t: t1111})
	tok, share := registerFull(t, ts.URL, "aa", "Alice")
	catch(t, ts.URL, tok) // 11:11 = 100 b.

	resp, body := get(t, ts.URL+"/p/"+share)
	if resp.StatusCode != 200 {
		t.Fatalf("status %d: %s", resp.StatusCode, body)
	}
	for _, want := range []string{
		`<meta property="og:title" content="Alice – Happytime">`,
		`<meta property="og:url" content="https://example.test/p/` + share + `">`,
		`<meta property="og:image" content="https://example.test/og.png">`,
		`<meta property="og:description" content="Alice má 100 b. za posledních 7 dnů (celkem 100 b.)`,
		`og:type`,
		`11:11`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("missing %q in:\n%s", want, body)
		}
	}
	if ct := resp.Header.Get("Content-Type"); !strings.HasPrefix(ct, "text/html") {
		t.Errorf("content-type %q", ct)
	}
	if !strings.Contains(resp.Header.Get("Content-Security-Policy"), "default-src 'none'") ||
		resp.Header.Get("X-Content-Type-Options") != "nosniff" {
		t.Errorf("security headers: %v", resp.Header)
	}
	// stránka nesmí prozradit interní věci
	if strings.Contains(body, tok) || strings.Contains(body, strings.Repeat("aa", 32)) {
		t.Error("leaks private data")
	}
}

func TestPlayerPageWithoutCatches(t *testing.T) {
	ts := newTestServer(t)
	_, share := registerFull(t, ts.URL, "aa", "Alice")
	resp, body := get(t, ts.URL+"/p/"+share)
	if resp.StatusCode != 200 || !strings.Contains(body, "0 b.") || strings.Contains(body, "Poslední") {
		t.Fatalf("%d %s", resp.StatusCode, body)
	}
}

func TestPlayerPageEscapesNickname(t *testing.T) {
	ts := newTestServer(t)
	nick := `<script>"x"&'y'</script>`
	_, share := registerFull(t, ts.URL, "aa", nick)

	for _, url := range []string{ts.URL + "/p/" + share, ts.URL + "/"} {
		_, body := get(t, url)
		if strings.Contains(body, "<script>") {
			t.Errorf("%s: unescaped nickname:\n%s", url, body)
		}
		if url == ts.URL+"/p/"+share && !strings.Contains(body, "&lt;script&gt;") {
			t.Errorf("escaped nickname missing:\n%s", body)
		}
	}
	// ani v atributu meta nesmí jít uvozovkou vystoupit
	_, body := get(t, ts.URL+"/p/"+share)
	if strings.Contains(body, `content="<script`) || strings.Contains(body, `"x"&`) {
		t.Errorf("attribute breakout:\n%s", body)
	}
}

func TestPlayerPageNotFoundIsUniform(t *testing.T) {
	ts := newTestServer(t)
	registerFull(t, ts.URL, "aa", "Alice")
	var first string
	for i, path := range []string{"/p/doesnotexist1234", "/p/short", "/p/" + strings.Repeat("a", 200), "/p/%3Cscript%3E", "/p/aaaaaaaa"} {
		resp, body := get(t, ts.URL+path)
		if resp.StatusCode != 404 {
			t.Errorf("%s: %d", path, resp.StatusCode)
		}
		if i == 0 {
			first = body
		} else if body != first {
			t.Errorf("%s: body differs from first 404", path)
		}
	}
}

func TestLeaderboardPage(t *testing.T) {
	ts := newTestServerWithClock(t, &testClock{t: t1111})
	_, body := get(t, ts.URL+"/")
	if !strings.Contains(body, "zatím nikdo nechytil") {
		t.Fatalf("empty state:\n%s", body)
	}
	tok1, s1 := registerFull(t, ts.URL, "aa", "Alice")
	tok2, _ := registerFull(t, ts.URL, "bb", "Bob")
	catch(t, ts.URL, tok1)
	catch(t, ts.URL, tok2) // shodné skóre, rozhoduje dřívější registrace

	resp, body := get(t, ts.URL+"/")
	if resp.StatusCode != 200 {
		t.Fatalf("status %d", resp.StatusCode)
	}
	ia, ib := strings.Index(body, "Alice"), strings.Index(body, "Bob")
	if ia < 0 || ib < 0 || ia > ib {
		t.Fatalf("order wrong:\n%s", body)
	}
	if !strings.Contains(body, `href="/p/`+s1+`"`) || !strings.Contains(body, `og:title`) {
		t.Fatalf("link/og missing:\n%s", body)
	}
	if strings.Contains(body, "<script") {
		t.Error("page must not contain scripts")
	}
}

func TestOGImage(t *testing.T) {
	ts := newTestServer(t)
	resp, err := nethttp.Get(ts.URL + "/og.png")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != 200 || resp.Header.Get("Content-Type") != "image/png" {
		t.Fatalf("%d %s", resp.StatusCode, resp.Header.Get("Content-Type"))
	}
	img, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	if b := img.Bounds(); b.Dx() != 1200 || b.Dy() != 630 {
		t.Fatalf("size %v", b)
	}
}

func TestBackdropOptIn(t *testing.T) {
	// bez pozadí: žádný odkaz na /bg.jpg a cesta neexistuje
	plain := newTestServer(t)
	if resp, body := get(t, plain.URL+"/"); resp.StatusCode != 200 || strings.Contains(body, "/bg.jpg") {
		t.Fatalf("plain page: %d", resp.StatusCode)
	}
	if resp, _ := get(t, plain.URL+"/bg.jpg"); resp.StatusCode != 404 {
		t.Fatalf("/bg.jpg without backdrop: %d", resp.StatusCode)
	}

	// s pozadím: stránka odkazuje na vlastní /bg.jpg, CSP zůstává přísné
	st, err := store.Open(context.Background(), filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	srv := NewServer(st, fixedClock(t1111), log, "https://example.test").WithBackdrop(
		nethttp.HandlerFunc(func(w nethttp.ResponseWriter, _ *nethttp.Request) { _, _ = w.Write([]byte("jpg")) }))
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)

	resp, body := get(t, ts.URL+"/")
	if resp.StatusCode != 200 || !strings.Contains(body, "url(/bg.jpg)") {
		t.Fatalf("page: %d %s", resp.StatusCode, body)
	}
	if csp := resp.Header.Get("Content-Security-Policy"); !strings.Contains(csp, "img-src 'self'") || strings.Contains(csp, "http") {
		t.Errorf("csp: %q", csp)
	}
	if resp, body := get(t, ts.URL+"/bg.jpg"); resp.StatusCode != 200 || body != "jpg" {
		t.Fatalf("/bg.jpg: %d %q", resp.StatusCode, body)
	}
	if resp, _ := get(t, ts.URL+"/healthz"); resp.StatusCode != 200 {
		t.Fatalf("api behind mux: %d", resp.StatusCode)
	}
}

func TestPlayerPageHistory(t *testing.T) {
	clock := &testClock{t: t1111}
	ts := newTestServerWithClock(t, clock)
	tok, share := registerFull(t, ts.URL, "aa", "Alice")

	// prázdná historie
	if _, body := get(t, ts.URL+"/p/"+share); !strings.Contains(body, "Zatím žádné zachycení ani chyba") {
		t.Fatalf("empty history: %s", body)
	}

	if resp, out := postCatch(t, ts, tok); resp.StatusCode != 201 { // 11:11 = 100 b.
		t.Fatalf("catch: %d %s", resp.StatusCode, out)
	}
	for i := 0; i < 4; i++ { // 3 chyby zdarma, 4. za −5 b.
		clock.t = time.Date(2026, 12, 19, 12, 3+i*5, 30, 0, time.UTC)
		postCatch(t, ts, tok)
	}

	_, body := get(t, ts.URL+"/p/"+share)
	for _, want := range []string{
		"Historie",
		"11:11 – Samé stejné číslice", "&#43;100", "19. 12. 2026 11:11",
		"Chyba – netrefená minuta", "chyba zdarma", "−5",
		"95 b.", // 100 − 5
	} {
		if !strings.Contains(body, want) {
			t.Errorf("missing %q in:\n%s", want, body)
		}
	}
	if strings.Index(body, "−5") > strings.Index(body, "&#43;100") {
		t.Error("history must be newest first")
	}
}

func TestLeaderboardHasInstallLink(t *testing.T) {
	ts := newTestServer(t)
	_, body := get(t, ts.URL+"/")
	if !strings.Contains(body, `href="https://github.com/zdendaf/happytime/releases/latest"`) ||
		!strings.Contains(body, "Nainstaluj si aplikaci pro Android a chytej s námi!") {
		t.Fatalf("install link missing:\n%s", body)
	}
}

// TestWeeklyLeaderboardAndPlayerPage hlídá SPEC-2.3.md: žebříček na webu počítá jen posledních 7 dnů,
// zatímco stránka hráče ukazuje týden i celek a týdenní pořadí.
func TestWeeklyLeaderboardAndPlayerPage(t *testing.T) {
	clock := &testClock{t: t1111}
	ts := newTestServerWithClock(t, clock)
	tokA, shareA := registerFull(t, ts.URL, "aa", "Alice")
	tokB, shareB := registerFull(t, ts.URL, "bb", "Bob")
	catch(t, ts.URL, tokA) // Alice: zachycení dnes (11:11)

	// o 8 dní později (stále 11:11) chytá jen Bob; Aliciino zachycení už je mimo okno
	clock.t = t1111.AddDate(0, 0, 8)
	catch(t, ts.URL, tokB)

	_, board := get(t, ts.URL+"/")
	if !strings.Contains(board, "Bob") || strings.Contains(board, "Alice") || !strings.Contains(board, "Posledních 7 dnů") {
		t.Fatalf("týdenní žebříček:\n%s", board)
	}

	_, bob := get(t, ts.URL+"/p/"+shareB)
	if !strings.Contains(bob, "1. místo tento týden") || !strings.Contains(bob, "Zachycení: 1 za 7 dnů, 1 celkem") {
		t.Errorf("stránka Boba:\n%s", bob)
	}
	_, alice := get(t, ts.URL+"/p/"+shareA)
	for _, want := range []string{"0 <small>b. za posledních 7 dnů</small>", "Tento týden zatím bez zachycení.", "Zachycení: 0 za 7 dnů, 1 celkem"} {
		if !strings.Contains(alice, want) {
			t.Errorf("stránka Alice neobsahuje %q:\n%s", want, alice)
		}
	}
	if strings.Contains(alice, "místo tento týden") {
		t.Errorf("Alice nemá mít týdenní pořadí:\n%s", alice)
	}
	if !strings.Contains(alice, "Celkem: ") || strings.Contains(alice, "Celkem: 0 b.") {
		t.Errorf("Alice má mít nenulový celek:\n%s", alice)
	}
}

func TestFavicon(t *testing.T) {
	ts := newTestServer(t)
	resp, err := nethttp.Get(ts.URL + "/favicon.svg")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 || resp.Header.Get("Content-Type") != "image/svg+xml" {
		t.Fatalf("favicon: %d %q", resp.StatusCode, resp.Header.Get("Content-Type"))
	}
}
