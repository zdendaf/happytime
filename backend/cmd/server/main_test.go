package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/zdendaf/happytime/backend/internal/admin/token"
	apphttp "github.com/zdendaf/happytime/backend/internal/http"
	"github.com/zdendaf/happytime/backend/internal/store"
	"github.com/zdendaf/happytime/backend/internal/timesync"
)

func freeAddr(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	return ln.Addr().String()
}

func setup(t *testing.T) (*store.Store, *apphttp.Server, *bytes.Buffer, *slog.Logger) {
	t.Helper()
	st, err := store.Open(context.Background(), filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	logs := &bytes.Buffer{}
	log := slog.New(slog.NewTextHandler(logs, nil))
	return st, apphttp.NewServer(st, timesync.System{}, log, "https://example.test"), logs, log
}

func TestAdminDisabledAndInvalidTokens(t *testing.T) {
	st, pub, logs, log := setup(t)
	ctx := context.Background()
	if srv := startAdmin(ctx, config{AdminAddr: ""}, st, pub, log); srv != nil {
		t.Fatal("prázdná ADMIN_ADDR = admin vypnuto")
	}
	if srv := startAdmin(ctx, config{AdminAddr: "", AdminTokens: "zdenek:write:" + strings.Repeat("a", 64)}, st, pub, log); srv != nil {
		t.Fatal("bez ADMIN_ADDR se admin nespouští ani s tokeny")
	}
	addr := freeAddr(t)
	for _, bad := range []string{"", "zdenek", "zdenek:root:" + strings.Repeat("a", 64), "zdenek:write:nehash"} {
		if srv := startAdmin(ctx, config{AdminAddr: addr, AdminTokens: bad}, st, pub, log); srv != nil {
			srv.Close()
			t.Fatalf("neplatné ADMIN_TOKENS %q: admin se nemá spustit", bad)
		}
	}
	if !strings.Contains(logs.String(), "ADMIN_TOKENS invalid") {
		t.Fatalf("chyba se má zalogovat: %s", logs)
	}
	if strings.Contains(logs.String(), strings.Repeat("a", 64)) {
		t.Fatal("log nesmí obsahovat hash")
	}
	// hlavní server běží dál
	ts := httptest.NewServer(pub.Handler())
	defer ts.Close()
	if resp, err := http.Get(ts.URL + "/healthz"); err != nil || resp.StatusCode != 200 {
		t.Fatalf("hlavní server: %v %v", resp, err)
	}
	// a na adrese admin API nikdo neposlouchá
	if c, err := net.DialTimeout("tcp", addr, 200*time.Millisecond); err == nil {
		c.Close()
		t.Fatal("admin port se nemá otevřít")
	}
}

func adminCall(t *testing.T, method, url, tok string, body any) (int, []byte) {
	t.Helper()
	var rd io.Reader
	if body != nil {
		raw, _ := json.Marshal(body)
		rd = bytes.NewReader(raw)
	}
	req, _ := http.NewRequest(method, url, rd)
	req.Header.Set("Content-Type", "application/json")
	if tok != "" {
		req.Header.Set("Authorization", "Bearer "+tok)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	out, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, out
}

// Ruční průchod z SPEC-admin.md §12 na dvou skutečných serverech nad jednou databází:
// ban -> 403 account_banned -> unban -> hraje; blokace IP -> 403 blocked -> zrušení.
func TestAdminAndPublicServersEndToEnd(t *testing.T) {
	st, pub, _, log := setup(t)
	secret, _ := token.New()
	addr := freeAddr(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	srv := startAdmin(ctx, config{AdminAddr: addr, AdminTokens: token.Entry("zdenek", token.Write, secret)}, st, pub, log)
	if srv == nil {
		t.Fatal("admin se měl spustit")
	}
	defer srv.Close()
	admin := "http://" + addr
	ts := httptest.NewServer(pub.Handler())
	defer ts.Close()

	// admin není na veřejném portu
	if status, _ := adminCall(t, "GET", ts.URL+"/admin/v1/players", secret, nil); status != 404 {
		t.Fatalf("admin cesta na veřejném portu: %d", status)
	}
	if status, _ := adminCall(t, "GET", admin+"/admin/v1/players", "", nil); status != 401 {
		t.Fatalf("admin bez tokenu: %d", status)
	}

	status, out := adminCall(t, "POST", ts.URL+"/v1/players", "", map[string]any{"deviceHash": strings.Repeat("ab", 32), "nickname": "Alice", "tzOffset": 0})
	var reg struct {
		PlayerID int64
		Token    string
	}
	_ = json.Unmarshal(out, &reg)
	if status != 201 {
		t.Fatalf("registrace: %d %s", status, out)
	}
	lb := func(xff string) (int, string) {
		req, _ := http.NewRequest("GET", ts.URL+"/v1/leaderboard", nil)
		req.Header.Set("Authorization", "Bearer "+reg.Token)
		if xff != "" {
			req.Header.Set("X-Forwarded-For", xff)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		var e struct{ Code string }
		_ = json.Unmarshal(b, &e)
		return resp.StatusCode, e.Code
	}
	if s, _ := lb(""); s != 200 {
		t.Fatalf("před banem: %d", s)
	}
	if s, _ := adminCall(t, "POST", admin+"/admin/v1/players/1/ban", secret, map[string]any{"reason": "test banu"}); s != 200 {
		t.Fatalf("ban: %d", s)
	}
	if s, c := lb(""); s != 403 || c != "account_banned" {
		t.Fatalf("za banu: %d %s", s, c)
	}
	if s, _ := adminCall(t, "DELETE", admin+"/admin/v1/players/1/ban", secret, map[string]any{"reason": "test odbanu"}); s != 200 {
		t.Fatalf("odban: %d", s)
	}
	if s, _ := lb(""); s != 200 {
		t.Fatalf("po odbanu: %d", s)
	}

	// blokace IP platí hned po změně přes admin API
	status, out = adminCall(t, "POST", admin+"/admin/v1/ip-blocks", secret, map[string]any{"cidr": "203.0.113.0/24", "reason": "test blokace"})
	var blk struct{ ID int64 }
	_ = json.Unmarshal(out, &blk)
	if status != 201 {
		t.Fatalf("blokace IP: %d %s", status, out)
	}
	if s, c := lb("203.0.113.9"); s != 403 || c != "blocked" {
		t.Fatalf("blokovaná IP: %d %s", s, c)
	}
	if s, _ := lb("198.51.100.1"); s != 200 {
		t.Fatalf("jiná IP: %d", s)
	}
	if s, _ := adminCall(t, "DELETE", admin+"/admin/v1/ip-blocks/"+string(rune('0'+blk.ID)), secret, map[string]any{"reason": "test odblokování"}); s != 204 {
		t.Fatalf("odblokování: %d", s)
	}
	if s, _ := lb("203.0.113.9"); s != 200 {
		t.Fatalf("po odblokování: %d", s)
	}
}
