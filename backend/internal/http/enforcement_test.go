package http

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	nethttp "net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/zdendaf/happytime/backend/internal/store"
	"github.com/zdendaf/happytime/backend/internal/timesync"
)

// envServer je testovací server s přístupem k úložišti (zásahy správce se dělají přes store).
type envServer struct {
	*httptest.Server
	srv *Server
	st  *store.Store
}

func newEnvServer(t *testing.T, clock timesync.Clock) *envServer {
	t.Helper()
	st, err := store.Open(context.Background(), filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	srv := NewServer(st, clock, slog.New(slog.NewTextHandler(io.Discard, nil)), "https://example.test")
	srv.draw = testDraw()
	srv.drawSecond = testDrawSecond
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)
	return &envServer{Server: ts, srv: srv, st: st}
}

type reg struct {
	ID      int64
	Token   string
	ShareID string
}

func (e *envServer) register(t *testing.T, dev, nick string) reg {
	t.Helper()
	resp, out := post(t, e.URL+"/v1/players", map[string]any{"deviceHash": strings.Repeat(dev, 32), "nickname": nick, "tzOffset": 0})
	if resp.StatusCode != 201 {
		t.Fatalf("register: %d %s", resp.StatusCode, out)
	}
	var r struct {
		PlayerID int64
		Token    string
		ShareID  string
	}
	_ = json.Unmarshal(out, &r)
	return reg{r.PlayerID, r.Token, r.ShareID}
}

// ban zablokuje hráče stejně jako admin API (store s auditem).
func (e *envServer) ban(t *testing.T, id, untilMs, nowMs int64) {
	t.Helper()
	if err := e.st.BanPlayer(context.Background(), "test", id, "test", untilMs, false, nowMs); err != nil {
		t.Fatal(err)
	}
}

func (e *envServer) refreshBlocks(t *testing.T) {
	t.Helper()
	if err := e.srv.RefreshBlocklist(context.Background()); err != nil {
		t.Fatal(err)
	}
}

func (e *envServer) blockIP(t *testing.T, cidr string, expiresMs, nowMs int64) {
	t.Helper()
	if _, err := e.st.AddIPBlock(context.Background(), "test", cidr, "test", expiresMs, nowMs); err != nil {
		t.Fatal(err)
	}
	e.refreshBlocks(t)
}

func fromIP(t *testing.T, method, url, token, xff string, body any) (*nethttp.Response, []byte) {
	t.Helper()
	var rd io.Reader
	if body != nil {
		raw, _ := json.Marshal(body)
		rd = strings.NewReader(string(raw))
	}
	req, _ := nethttp.NewRequest(method, url, rd)
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if xff != "" {
		req.Header.Set("X-Forwarded-For", xff)
	}
	resp, err := nethttp.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	out, _ := io.ReadAll(resp.Body)
	return resp, out
}

func TestBannedPlayerMatrix(t *testing.T) {
	clock := &testClock{t: t1111}
	e := newEnvServer(t, clock)
	alice := e.register(t, "aa", "Alice")
	bob := e.register(t, "bb", "Bob")
	catch(t, e.URL, alice.Token) // 11:11 před banem

	e.ban(t, alice.ID, 0, clock.t.UnixMilli())

	for _, tc := range []struct{ method, path string }{
		{"POST", "/v1/catches"}, {"GET", "/v1/players/me/slots"}, {"POST", "/v1/players/me/link-code"},
		{"POST", "/v1/players/me/slots/1/reroll"}, {"PUT", "/v1/players/me/timezone"}, {"GET", "/v1/leaderboard"},
	} {
		resp, out := call(t, tc.method, e.URL+tc.path, alice.Token, map[string]any{"timeZone": "Europe/Prague"})
		if resp.StatusCode != 403 || errCode(out) != "account_banned" {
			t.Errorf("%s %s: %d %s", tc.method, tc.path, resp.StatusCode, out)
		}
	}
	// druhý hráč není dotčen
	if resp, out := call(t, "GET", e.URL+"/v1/leaderboard", bob.Token, nil); resp.StatusCode != 200 {
		t.Fatalf("Bob: %d %s", resp.StatusCode, out)
	}
	// skrytí na webu a v žebříčku
	if resp, _ := get(t, e.URL+"/p/"+alice.ShareID); resp.StatusCode != 404 {
		t.Errorf("stránka zablokovaného: %d", resp.StatusCode)
	}
	_, board := get(t, e.URL+"/")
	if strings.Contains(board, "Alice") {
		t.Errorf("zablokovaný je v žebříčku webu")
	}
	_, lb, _ := getLB(t, e.URL, bob.Token, "")
	for _, it := range lb {
		if it.ShareID == alice.ShareID {
			t.Errorf("zablokovaný je v žebříčku API")
		}
	}
	// smazání vlastního účtu zablokovaný hráč smí
	if resp, out := call(t, "DELETE", e.URL+"/v1/players/me", alice.Token, nil); resp.StatusCode != 204 {
		t.Fatalf("DELETE me: %d %s", resp.StatusCode, out)
	}
	if resp, _ := call(t, "GET", e.URL+"/v1/leaderboard", alice.Token, nil); resp.StatusCode != 401 {
		t.Errorf("po smazání: %d", resp.StatusCode)
	}
}

func TestBanExpiresAndUnbanRestoresPlay(t *testing.T) {
	clock := &testClock{t: t1111}
	e := newEnvServer(t, clock)
	alice := e.register(t, "aa", "Alice")
	e.ban(t, alice.ID, clock.t.Add(time.Hour).UnixMilli(), clock.t.UnixMilli())
	if resp, out := postCatch(t, e.Server, alice.Token); resp.StatusCode != 403 {
		t.Fatalf("za banu: %d %s", resp.StatusCode, out)
	}
	clock.t = clock.t.Add(time.Hour) // ban vypršel (11:11:30 + 1 h = 12:11:30 není šťastná minuta, stačí GET)
	if resp, out := call(t, "GET", e.URL+"/v1/leaderboard", alice.Token, nil); resp.StatusCode != 200 {
		t.Fatalf("po vypršení: %d %s", resp.StatusCode, out)
	}
	// odban před vypršením
	clock.t = t1111
	bob := e.register(t, "bb", "Bob")
	e.ban(t, bob.ID, 0, clock.t.UnixMilli())
	if resp, _ := postCatch(t, e.Server, bob.Token); resp.StatusCode != 403 {
		t.Fatalf("Bob za banu: %d", resp.StatusCode)
	}
	if err := e.st.UnbanPlayer(context.Background(), "test", bob.ID, "omyl", clock.t.UnixMilli()); err != nil {
		t.Fatal(err)
	}
	if resp, out := postCatch(t, e.Server, bob.Token); resp.StatusCode != 201 {
		t.Fatalf("Bob po odbanu: %d %s", resp.StatusCode, out)
	}
}

func TestVoidedCatchLeavesLeaderboard(t *testing.T) {
	clock := &testClock{t: t1111}
	e := newEnvServer(t, clock)
	alice := e.register(t, "aa", "Alice")
	bob := e.register(t, "bb", "Bob")
	catch(t, e.URL, alice.Token)
	clock.t = clock.t.Add(24 * time.Hour)
	catch(t, e.URL, bob.Token) // jiný den, aby minuta nebyla blokovaná
	d, err := e.st.PlayerDetail(context.Background(), alice.ID, clock.t.UnixMilli())
	if err != nil || len(d.RecentCatches) != 1 {
		t.Fatal(d.RecentCatches, err)
	}
	if err := e.st.VoidCatch(context.Background(), "test", d.RecentCatches[0].ID, "podvod", clock.t.UnixMilli()); err != nil {
		t.Fatal(err)
	}
	_, lb, _ := getLB(t, e.URL, bob.Token, "")
	if len(lb) != 1 || lb[0].ShareID != bob.ShareID {
		t.Fatalf("žebříček: %+v", lb)
	}
	resp, page := get(t, e.URL+"/p/"+alice.ShareID)
	if resp.StatusCode != 200 || !strings.Contains(page, "zneplatněno") || !strings.Contains(page, "0 <small>b. za posledních 7 dnů</small>") || !strings.Contains(page, "Zachycení: 0 za 7 dnů, 0 celkem") {
		t.Fatalf("stránka hráče se zneplatněným zachycením: %d\n%s", resp.StatusCode, page)
	}
}

func TestBlockedIPMatrix(t *testing.T) {
	clock := &testClock{t: t1111}
	e := newEnvServer(t, clock)
	alice := e.register(t, "aa", "Alice")
	now := clock.t.UnixMilli()
	e.blockIP(t, "203.0.113.0/24", now+60_000, now)
	e.blockIP(t, "2001:db8::/48", 0, now)

	blocked := func(xff string) {
		t.Helper()
		for _, tc := range []struct{ method, path, tok string }{
			{"POST", "/v1/players", ""}, {"GET", "/v1/time", ""}, {"GET", "/", ""}, {"POST", "/v1/catches", alice.Token},
			{"POST", "/v1/players/link", ""}, {"GET", "/v1/lucky-days", ""},
		} {
			resp, out := fromIP(t, tc.method, e.URL+tc.path, tc.tok, xff, map[string]any{
				"deviceHash": strings.Repeat("cc", 32), "nickname": "Nový", "tzOffset": 0, "code": "123456",
			})
			if resp.StatusCode != 403 || (tc.path != "/" && errCode(out) != "blocked") {
				t.Errorf("xff=%q %s %s: %d %s", xff, tc.method, tc.path, resp.StatusCode, out)
			}
		}
		// /healthz a /privacy projdou vždy
		for _, p := range []string{"/healthz", "/privacy"} {
			if resp, _ := fromIP(t, "GET", e.URL+p, "", xff, nil); resp.StatusCode != 200 {
				t.Errorf("xff=%q %s: %d", xff, p, resp.StatusCode)
			}
		}
	}
	blocked("203.0.113.77")
	blocked("10.0.0.1, 203.0.113.77") // rozhoduje poslední hodnota (naše proxy)
	blocked("2001:db8:0:1::5")

	// jiné adresy a podvržená první hodnota X-Forwarded-For projdou
	for _, xff := range []string{"", "203.0.114.1", "203.0.113.77, 10.0.0.1", "2001:db9::1"} {
		if resp, out := fromIP(t, "GET", e.URL+"/v1/time", "", xff, nil); resp.StatusCode != 200 {
			t.Errorf("xff=%q: %d %s", xff, resp.StatusCode, out)
		}
	}

	// vypršená blokace přestane platit bez obnovy seznamu
	clock.t = clock.t.Add(61 * time.Second)
	if resp, out := fromIP(t, "GET", e.URL+"/v1/time", "", "203.0.113.77", nil); resp.StatusCode != 200 {
		t.Errorf("po vypršení: %d %s", resp.StatusCode, out)
	}
	if resp, _ := fromIP(t, "GET", e.URL+"/v1/time", "", "2001:db8:0:1::5", nil); resp.StatusCode != 403 {
		t.Errorf("trvalá blokace: %d", resp.StatusCode)
	}
}

func TestBlockedDeviceCannotRegisterOrLink(t *testing.T) {
	e := newEnvServer(t, &testClock{t: t1111})
	alice := e.register(t, "aa", "Alice")
	dev := strings.Repeat("dd", 32)
	if err := e.st.AddDeviceBlock(context.Background(), "test", dev, "farma", t1111.UnixMilli()); err != nil {
		t.Fatal(err)
	}
	resp, out := post(t, e.URL+"/v1/players", map[string]any{"deviceHash": dev, "nickname": "Nový", "tzOffset": 0})
	if resp.StatusCode != 403 || errCode(out) != "blocked" {
		t.Fatalf("registrace: %d %s", resp.StatusCode, out)
	}
	_, lc := call(t, "POST", e.URL+"/v1/players/me/link-code", alice.Token, nil)
	var code struct{ Code string }
	_ = json.Unmarshal(lc, &code)
	resp, out = post(t, e.URL+"/v1/players/link", map[string]any{"code": code.Code, "deviceHash": dev, "tzOffset": 0})
	if resp.StatusCode != 403 || errCode(out) != "blocked" {
		t.Fatalf("propojení: %d %s", resp.StatusCode, out)
	}
	// kód se zablokovaným zařízením nespotřeboval: jiné zařízení se propojí
	resp, out = post(t, e.URL+"/v1/players/link", map[string]any{"code": code.Code, "deviceHash": strings.Repeat("ee", 32), "tzOffset": 0})
	if resp.StatusCode != 201 {
		t.Fatalf("propojení jiného zařízení: %d %s", resp.StatusCode, out)
	}
}

// Veřejný handler neobsahuje žádnou admin cestu.
func TestPublicHandlerHasNoAdminRoutes(t *testing.T) {
	e := newEnvServer(t, &testClock{t: t1111})
	alice := e.register(t, "aa", "Alice")
	for _, tc := range []struct{ method, path string }{
		{"GET", "/admin/v1/players"}, {"GET", "/admin/v1/players/1"}, {"POST", "/admin/v1/players/1/ban"},
		{"GET", "/admin/v1/audit"}, {"GET", "/admin/v1/ip-blocks"}, {"GET", "/admin"}, {"GET", "/admin/"},
	} {
		for _, tok := range []string{"", alice.Token} {
			if resp, out := call(t, tc.method, e.URL+tc.path, tok, nil); resp.StatusCode != 404 {
				t.Errorf("%s %s: %d %s", tc.method, tc.path, resp.StatusCode, out)
			}
		}
	}
}

// Nové chybové kódy jsou aditivní: tvar těla zůstává {code, message}, starý klient (0.5.0/0.6.0)
// je zobrazí jako obecnou chybu a ostatní kódy a stavy se nezměnily.
func TestNewErrorCodesKeepBackwardCompatibleShape(t *testing.T) {
	clock := &testClock{t: t1111}
	e := newEnvServer(t, clock)
	alice := e.register(t, "aa", "Alice")
	e.ban(t, alice.ID, 0, clock.t.UnixMilli())
	resp, out := call(t, "POST", e.URL+"/v1/catches", alice.Token, nil)
	var body map[string]any
	if err := json.Unmarshal(out, &body); err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != 403 || resp.Header.Get("Content-Type") != "application/json" || len(body) != 2 ||
		body["code"] != "account_banned" || body["message"] == "" {
		t.Fatalf("tvar 403: %d %s", resp.StatusCode, out)
	}
	// dosavadní chování bez zásahů správce: neplatný token je pořád 401, registrace 201
	if resp, _ := call(t, "POST", e.URL+"/v1/catches", "bogus", nil); resp.StatusCode != 401 {
		t.Errorf("neplatný token: %d", resp.StatusCode)
	}
	if resp, _ := post(t, e.URL+"/v1/players", map[string]any{"deviceHash": strings.Repeat("aa", 32), "nickname": "x2", "tzOffset": 0}); resp.StatusCode != 409 {
		t.Errorf("duplicitní zařízení: %d", resp.StatusCode)
	}
}

func TestBlocklistContains(t *testing.T) {
	var b blocklist
	if b.Contains("1.2.3.4", 1) {
		t.Fatal("prázdný seznam nic neblokuje")
	}
	b.Set([]store.IPBlock{{CIDR: "1.2.3.0/24"}, {CIDR: "::ffff:9.9.9.9/128"}, {CIDR: "nesmysl"}, {CIDR: "5.5.5.5/32", ExpiresAt: 100}})
	for ip, want := range map[string]bool{
		"1.2.3.4": true, "1.2.4.4": false, "::ffff:1.2.3.9": true, "5.5.5.5": true, "bez-adresy": false, "": false,
	} {
		if got := b.Contains(ip, 99); got != want {
			t.Errorf("Contains(%q) = %v", ip, got)
		}
	}
	if b.Contains("5.5.5.5", 100) {
		t.Error("vypršelá blokace nesmí platit")
	}
}
