package admin

import (
	"bytes"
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

	"github.com/zdendaf/happytime/backend/internal/admin/token"
	"github.com/zdendaf/happytime/backend/internal/store"
)

type clock struct{ t time.Time }

func (c *clock) Now() time.Time { return c.t }

type env struct {
	ts       *httptest.Server
	st       *store.Store
	clk      *clock
	logs     *bytes.Buffer
	write    string // tajný token role write
	read     string // tajný token role read
	ipChange int    // počet volání OnIPBlocksChanged
}

func newEnv(t *testing.T) *env {
	t.Helper()
	st, err := store.Open(context.Background(), filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	e := &env{st: st, clk: &clock{t: time.Date(2026, 12, 19, 11, 11, 30, 0, time.UTC)}, logs: &bytes.Buffer{}}
	var err2 error
	if e.write, err2 = token.New(); err2 != nil {
		t.Fatal(err2)
	}
	if e.read, err2 = token.New(); err2 != nil {
		t.Fatal(err2)
	}
	tokens, err := token.Parse(token.Entry("zdenek", token.Write, e.write) + "," + token.Entry("agent", token.Read, e.read))
	if err != nil {
		t.Fatal(err)
	}
	srv := NewServer(st, e.clk, slog.New(slog.NewTextHandler(e.logs, nil)), tokens).OnIPBlocksChanged(func() { e.ipChange++ })
	e.ts = httptest.NewServer(srv.Handler())
	t.Cleanup(e.ts.Close)
	return e
}

func (e *env) player(t *testing.T, dev, nick string) int64 {
	t.Helper()
	id, err := e.st.CreatePlayer(context.Background(), store.NewPlayer{
		DeviceHash: strings.Repeat(dev, 32), TokenHash: "tok" + dev, Nickname: nick, ShareID: "share-" + dev + "-xyz", CreatedAt: 1,
	})
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func (e *env) do(t *testing.T, method, path, tok string, body any) (int, []byte) {
	t.Helper()
	var rd io.Reader
	if body != nil {
		raw, _ := json.Marshal(body)
		rd = bytes.NewReader(raw)
	}
	req, _ := nethttp.NewRequest(method, e.ts.URL+path, rd)
	req.Header.Set("Content-Type", "application/json")
	if tok != "" {
		req.Header.Set("Authorization", "Bearer "+tok)
	}
	resp, err := nethttp.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	out, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, out
}

func code(out []byte) string {
	var e struct{ Code string }
	_ = json.Unmarshal(out, &e)
	return e.Code
}

func (e *env) auditLen(t *testing.T) int {
	t.Helper()
	a, err := e.st.ListAudit(context.Background(), store.AuditFilter{Limit: 500})
	if err != nil {
		t.Fatal(err)
	}
	return len(a)
}

func TestAuthentication(t *testing.T) {
	e := newEnv(t)
	for _, tc := range []struct {
		name, tok string
		want      int
		code      string
	}{
		{"bez tokenu", "", 401, "unauthorized"},
		{"špatný token", "htadm_nesmysl", 401, "unauthorized"},
		{"read token", e.read, 200, ""},
		{"write token", e.write, 200, ""},
	} {
		status, out := e.do(t, "GET", "/admin/v1/players", tc.tok, nil)
		if status != tc.want || code(out) != tc.code {
			t.Errorf("%s: %d %s", tc.name, status, out)
		}
	}
	// jiné schéma než Bearer
	req, _ := nethttp.NewRequest("GET", e.ts.URL+"/admin/v1/players", nil)
	req.Header.Set("Authorization", "Basic "+e.write)
	resp, _ := nethttp.DefaultClient.Do(req)
	resp.Body.Close()
	if resp.StatusCode != 401 {
		t.Errorf("Basic: %d", resp.StatusCode)
	}
	// ani neexistující cesta bez tokenu nic neprozradí
	if status, _ := e.do(t, "GET", "/v1/time", "", nil); status != 401 {
		t.Errorf("veřejná cesta na admin portu bez tokenu: %d", status)
	}
}

func TestReadTokenCannotWrite(t *testing.T) {
	e := newEnv(t)
	id := e.player(t, "aa", "Alice")
	reason := map[string]any{"reason": "dobrý důvod"}
	for _, tc := range []struct {
		method, path string
		body         any
	}{
		{"POST", "/admin/v1/players/1/ban", reason}, {"DELETE", "/admin/v1/players/1/ban", reason},
		{"POST", "/admin/v1/players/1/rename", reason}, {"DELETE", "/admin/v1/players/1", reason},
		{"POST", "/admin/v1/players/1/void-catches", reason}, {"POST", "/admin/v1/catches/1/void", reason},
		{"POST", "/admin/v1/ip-blocks", map[string]any{"cidr": "203.0.113.7", "reason": "dobrý důvod"}},
		{"DELETE", "/admin/v1/ip-blocks/1", reason},
	} {
		status, out := e.do(t, tc.method, tc.path, e.read, tc.body)
		if status != 403 || code(out) != "forbidden" {
			t.Errorf("%s %s: %d %s", tc.method, tc.path, status, out)
		}
	}
	if e.auditLen(t) != 0 {
		t.Fatal("zamítnuté zásahy nesmí zapsat audit")
	}
	// čtení read token smí
	for _, p := range []string{"/admin/v1/players", "/admin/v1/players/1", "/admin/v1/ip-blocks", "/admin/v1/ip-blocks/check?ip=1.2.3.4", "/admin/v1/audit"} {
		if status, out := e.do(t, "GET", p, e.read, nil); status != 200 {
			t.Errorf("GET %s: %d %s", p, status, out)
		}
	}
	_ = id
}

func TestAuthFailuresAreRateLimitedAndLoggedWithoutToken(t *testing.T) {
	e := newEnv(t)
	for i := 0; i < authFailLimit; i++ {
		if status, _ := e.do(t, "GET", "/admin/v1/players", "htadm_spatny"+strings.Repeat("x", i), nil); status != 401 {
			t.Fatalf("pokus %d: %d", i, status)
		}
	}
	status, out := e.do(t, "GET", "/admin/v1/players", e.write, nil)
	if status != 429 || code(out) != "rate_limited" {
		t.Fatalf("nad limitem: %d %s", status, out)
	}
	e.clk.t = e.clk.t.Add(2 * time.Minute)
	if status, _ := e.do(t, "GET", "/admin/v1/players", e.write, nil); status != 200 {
		t.Fatalf("po uplynutí okna: %d", status)
	}
	logs := e.logs.String()
	if !strings.Contains(logs, "admin auth failed") {
		t.Fatalf("selhání se má logovat: %s", logs)
	}
	for _, secret := range []string{e.write, e.read, token.Hash(e.write), token.Hash(e.read), "htadm_spatny"} {
		if strings.Contains(logs, secret) {
			t.Fatalf("log obsahuje token nebo hash: %q", secret)
		}
	}
}

func TestValidation(t *testing.T) {
	e := newEnv(t)
	e.player(t, "aa", "Alice")
	for _, tc := range []struct {
		name, method, path string
		body               any
	}{
		{"chybí reason", "POST", "/admin/v1/players/1/ban", map[string]any{}},
		{"krátký reason", "POST", "/admin/v1/players/1/ban", map[string]any{"reason": "ab"}},
		{"dlouhý reason", "POST", "/admin/v1/players/1/ban", map[string]any{"reason": strings.Repeat("x", 301)}},
		{"chybí tělo", "POST", "/admin/v1/players/1/ban", nil},
		{"ban do minulosti", "POST", "/admin/v1/players/1/ban", map[string]any{"reason": "dobrý důvod", "until": "2020-01-01T00:00:00Z"}},
		{"odban bez důvodu", "DELETE", "/admin/v1/players/1/ban", map[string]any{}},
		{"smazání bez důvodu", "DELETE", "/admin/v1/players/1", map[string]any{"reason": " "}},
		{"neplatná přezdívka", "POST", "/admin/v1/players/1/rename", map[string]any{"reason": "dobrý důvod", "nickname": "a"}},
		{"neplatné id", "GET", "/admin/v1/players/abc", nil},
		{"neplatné JSON tělo", "POST", "/admin/v1/players/1/ban", "ne-objekt"},
		{"limit", "GET", "/admin/v1/players?limit=1000", nil},
		{"cidr nesmysl", "POST", "/admin/v1/ip-blocks", map[string]any{"cidr": "nesmysl", "reason": "dobrý důvod"}},
		{"cidr /8", "POST", "/admin/v1/ip-blocks", map[string]any{"cidr": "10.0.0.0/8", "reason": "dobrý důvod"}},
		{"cidr /0", "POST", "/admin/v1/ip-blocks", map[string]any{"cidr": "0.0.0.0/0", "reason": "dobrý důvod"}},
		{"cidr IPv6 /32", "POST", "/admin/v1/ip-blocks", map[string]any{"cidr": "2001:db8::/32", "reason": "dobrý důvod"}},
		{"cidr mapovaný IPv6 /64", "POST", "/admin/v1/ip-blocks", map[string]any{"cidr": "::ffff:0:0/64", "reason": "dobrý důvod"}},
		{"expiresInSec", "POST", "/admin/v1/ip-blocks", map[string]any{"cidr": "203.0.113.7", "reason": "dobrý důvod", "expiresInSec": 0}},
		{"check bez ip", "GET", "/admin/v1/ip-blocks/check?ip=nesmysl", nil},
		{"audit limit", "GET", "/admin/v1/audit?limit=0", nil},
	} {
		status, out := e.do(t, tc.method, tc.path, e.write, tc.body)
		if status != 400 || code(out) != "invalid_request" {
			t.Errorf("%s: %d %s", tc.name, status, out)
		}
	}
	if e.auditLen(t) != 0 {
		t.Fatal("neplatné požadavky nesmí zapsat audit")
	}
	// hranice: IPv4 /9 a IPv6 /33 jsou ještě povoleny
	for _, c := range []string{"10.0.0.0/9", "2001:db8::/33", "203.0.113.7"} {
		if status, out := e.do(t, "POST", "/admin/v1/ip-blocks", e.write, map[string]any{"cidr": c, "reason": "dobrý důvod"}); status != 201 {
			t.Errorf("%s: %d %s", c, status, out)
		}
	}
}

func TestNotFoundAndIdempotence(t *testing.T) {
	e := newEnv(t)
	id := e.player(t, "aa", "Alice")
	r := map[string]any{"reason": "dobrý důvod"}
	for _, tc := range []struct{ method, path string }{
		{"GET", "/admin/v1/players/99"}, {"POST", "/admin/v1/players/99/ban"}, {"DELETE", "/admin/v1/players/99/ban"},
		{"POST", "/admin/v1/players/99/rename"}, {"DELETE", "/admin/v1/players/99"}, {"POST", "/admin/v1/players/99/void-catches"},
		{"POST", "/admin/v1/catches/99/void"}, {"DELETE", "/admin/v1/ip-blocks/99"},
	} {
		if status, out := e.do(t, tc.method, tc.path, e.write, r); status != 404 || code(out) != "not_found" {
			t.Errorf("%s %s: %d %s", tc.method, tc.path, status, out)
		}
	}
	if status, _ := e.do(t, "DELETE", "/admin/v1/players/1/ban", e.write, r); status != 409 {
		t.Errorf("odban nezablokovaného: %d", status)
	}
	if status, _ := e.do(t, "POST", "/admin/v1/players/1/void-catches", e.write, r); status != 409 {
		t.Errorf("zneplatnění bez zachycení: %d", status)
	}
	if status, out := e.do(t, "POST", "/admin/v1/players/1/ban", e.write, r); status != 200 {
		t.Fatalf("ban: %d %s", status, out)
	}
	n := e.auditLen(t)
	if status, out := e.do(t, "POST", "/admin/v1/players/1/ban", e.write, r); status != 409 || code(out) != "conflict" {
		t.Errorf("opakovaný ban: %d %s", status, out)
	}
	if e.auditLen(t) != n {
		t.Error("409 nesmí zapsat audit")
	}
	_ = id
}

func TestPlayerLifecycleWithAudit(t *testing.T) {
	e := newEnv(t)
	id := e.player(t, "aa", "Alice")
	now := e.clk.t.UnixMilli()
	for i, m := range []string{"11:11", "12:12"} {
		if err := e.st.CreateCatch(context.Background(), store.NewCatch{PlayerID: id, LuckyMinute: m, LocalDate: "2026-12-19", ReceivedAtMs: now + int64(i), Score: 100, SecondsMult: 1, DayMult: 1}); err != nil {
			t.Fatal(err)
		}
	}
	type detail struct {
		ID               int64
		Nickname         string
		Banned           bool
		BanReason        *string
		DeviceHashPrefix string
		Totals           struct{ Catches, Voided, Score int }
		RecentCatches    []struct {
			ID       int64
			VoidedAt *int64
		}
		AuditTrail []struct{ Actor, Action string }
	}
	get := func() detail {
		t.Helper()
		status, out := e.do(t, "GET", "/admin/v1/players/1", e.read, nil)
		if status != 200 {
			t.Fatalf("detail: %d %s", status, out)
		}
		if strings.Contains(string(out), strings.Repeat("aa", 32)) {
			t.Fatal("detail nesmí obsahovat celý otisk zařízení")
		}
		var d detail
		_ = json.Unmarshal(out, &d)
		return d
	}
	if d := get(); d.Totals.Catches != 2 || d.Totals.Score != 200 || d.Banned || d.DeviceHashPrefix != "aaaaaaaa" || len(d.RecentCatches) != 2 {
		t.Fatalf("detail: %+v", d)
	}

	// ban s vypršením
	until := e.clk.t.Add(time.Hour).Format(time.RFC3339)
	status, out := e.do(t, "POST", "/admin/v1/players/1/ban", e.write, map[string]any{"reason": "farma účtů", "until": until, "blockDevice": true})
	if status != 200 {
		t.Fatalf("ban: %d %s", status, out)
	}
	if d := get(); !d.Banned || d.BanReason == nil || *d.BanReason != "farma účtů" || len(d.AuditTrail) != 2 {
		t.Fatalf("po banu: %+v", d)
	}
	if ok, _ := e.st.IsDeviceBlocked(context.Background(), strings.Repeat("aa", 32)); !ok {
		t.Error("blockDevice nezablokoval zařízení")
	}
	// hledání
	status, out = e.do(t, "GET", "/admin/v1/players?q=lic&banned=true", e.read, nil)
	var list struct{ Items []struct{ ID int64 } }
	_ = json.Unmarshal(out, &list)
	if status != 200 || len(list.Items) != 1 || list.Items[0].ID != id {
		t.Fatalf("hledání: %d %s", status, out)
	}
	// odban
	if status, out = e.do(t, "DELETE", "/admin/v1/players/1/ban", e.write, map[string]any{"reason": "omyl"}); status != 200 {
		t.Fatalf("odban: %d %s", status, out)
	}
	if d := get(); d.Banned || d.BanReason != nil {
		t.Fatalf("po odbanu: %+v", d)
	}
	// přejmenování: neutrální jméno i vlastní
	if status, out = e.do(t, "POST", "/admin/v1/players/1/rename", e.write, map[string]any{"reason": "urážlivé"}); status != 200 || get().Nickname != "Hráč-shar" {
		t.Fatalf("neutrální jméno: %d %s", status, out)
	}
	if status, out = e.do(t, "POST", "/admin/v1/players/1/rename", e.write, map[string]any{"reason": "urážlivé", "nickname": "Slušné jméno"}); status != 200 || get().Nickname != "Slušné jméno" {
		t.Fatalf("vlastní jméno: %d %s", status, out)
	}
	// zneplatnění jednoho a pak zbytku
	d := get()
	if status, out = e.do(t, "POST", "/admin/v1/catches/"+itoa(d.RecentCatches[0].ID)+"/void", e.write, map[string]any{"reason": "podvod"}); status != 200 {
		t.Fatalf("void: %d %s", status, out)
	}
	if status, _ = e.do(t, "POST", "/admin/v1/catches/"+itoa(d.RecentCatches[0].ID)+"/void", e.write, map[string]any{"reason": "podvod"}); status != 409 {
		t.Fatalf("opakované void: %d", status)
	}
	status, out = e.do(t, "POST", "/admin/v1/players/1/void-catches", e.write, map[string]any{"reason": "farma", "since": "2026-12-19"})
	var vr struct{ Voided int }
	_ = json.Unmarshal(out, &vr)
	if status != 200 || vr.Voided != 1 {
		t.Fatalf("void-catches: %d %s", status, out)
	}
	if d := get(); d.Totals.Catches != 0 || d.Totals.Voided != 2 || d.Totals.Score != 0 {
		t.Fatalf("po zneplatnění: %+v", d)
	}

	// audit: každá změna jednou, správný actor
	status, out = e.do(t, "GET", "/admin/v1/audit?target=player:1&actor=zdenek&limit=100", e.read, nil)
	var au struct {
		Items []struct{ Action, Actor, Reason string }
	}
	_ = json.Unmarshal(out, &au)
	var actions []string
	for _, it := range au.Items {
		actions = append(actions, it.Action)
		if it.Actor != "zdenek" || it.Reason == "" {
			t.Errorf("záznam: %+v", it)
		}
	}
	want := "catch.void,player.rename,player.rename,player.unban,device.block,player.ban"
	if got := strings.Join(actions, ","); status != 200 || got != want {
		t.Fatalf("audit: %s (%d), chci %s", got, status, want)
	}
	if status, out = e.do(t, "GET", "/admin/v1/audit?actor=agent", e.read, nil); status != 200 || strings.Contains(string(out), `"action"`) {
		t.Fatalf("audit jiného actora: %d %s", status, out)
	}

	// smazání účtu: audit zůstane
	if status, out = e.do(t, "DELETE", "/admin/v1/players/1", e.write, map[string]any{"reason": "žádost hráče"}); status != 204 {
		t.Fatalf("delete: %d %s", status, out)
	}
	if status, _ = e.do(t, "GET", "/admin/v1/players/1", e.read, nil); status != 404 {
		t.Fatalf("po smazání: %d", status)
	}
	if _, out = e.do(t, "GET", "/admin/v1/audit?target=player:1&limit=100", e.read, nil); !strings.Contains(string(out), "player.delete") {
		t.Fatalf("audit po smazání: %s", out)
	}
}

func itoa(n int64) string { b, _ := json.Marshal(n); return string(b) }

func TestIPBlocks(t *testing.T) {
	e := newEnv(t)
	status, out := e.do(t, "POST", "/admin/v1/ip-blocks", e.write, map[string]any{"cidr": "203.0.113.77/24", "reason": "7 účtů za 10 minut", "expiresInSec": 3600})
	var b struct {
		ID        int64
		Cidr      string
		ExpiresAt int64
		CreatedBy string
	}
	_ = json.Unmarshal(out, &b)
	if status != 201 || b.Cidr != "203.0.113.0/24" || b.CreatedBy != "zdenek" || b.ExpiresAt != e.clk.t.Add(time.Hour).UnixMilli() {
		t.Fatalf("přidání: %d %s", status, out)
	}
	if e.ipChange != 1 {
		t.Errorf("obnova seznamu po přidání: %d", e.ipChange)
	}
	if status, _ = e.do(t, "POST", "/admin/v1/ip-blocks", e.write, map[string]any{"cidr": "203.0.113.0/24", "reason": "dobrý důvod"}); status != 409 {
		t.Errorf("duplicita: %d", status)
	}
	if e.ipChange != 1 {
		t.Errorf("409 nemá obnovovat seznam: %d", e.ipChange)
	}
	// check vybere nejpřesnější záznam
	e.do(t, "POST", "/admin/v1/ip-blocks", e.write, map[string]any{"cidr": "203.0.113.9", "reason": "dobrý důvod"})
	_, out = e.do(t, "GET", "/admin/v1/ip-blocks/check?ip=203.0.113.9", e.read, nil)
	var chk struct {
		Blocked bool
		Block   struct{ Cidr string }
	}
	_ = json.Unmarshal(out, &chk)
	if !chk.Blocked || chk.Block.Cidr != "203.0.113.9/32" {
		t.Fatalf("check: %s", out)
	}
	_, out = e.do(t, "GET", "/admin/v1/ip-blocks/check?ip=198.51.100.1", e.read, nil)
	if strings.Contains(string(out), `"blocked":true`) {
		t.Fatalf("cizí adresa: %s", out)
	}
	_, out = e.do(t, "GET", "/admin/v1/ip-blocks", e.read, nil)
	var l struct{ Items []struct{ ID int64 } }
	_ = json.Unmarshal(out, &l)
	if len(l.Items) != 2 {
		t.Fatalf("seznam: %s", out)
	}
	// vypršení: pryč ze seznamu i z check
	e.clk.t = e.clk.t.Add(2 * time.Hour)
	_, out = e.do(t, "GET", "/admin/v1/ip-blocks/check?ip=203.0.113.50", e.read, nil)
	if strings.Contains(string(out), `"blocked":true`) {
		t.Fatalf("vypršená blokace platí: %s", out)
	}
	if status, _ = e.do(t, "DELETE", "/admin/v1/ip-blocks/"+itoa(b.ID), e.write, map[string]any{"reason": "dobrý důvod"}); status != 404 {
		t.Errorf("zrušení vypršené: %d", status)
	}
	if status, out = e.do(t, "DELETE", "/admin/v1/ip-blocks/"+itoa(l.Items[1].ID), e.write, map[string]any{"reason": "omyl"}); status != 204 {
		t.Fatalf("zrušení: %d %s", status, out)
	}
	if e.ipChange != 3 {
		t.Errorf("obnova seznamu po změnách: %d", e.ipChange)
	}
}

func TestParseBlockCIDR(t *testing.T) {
	for in, want := range map[string]string{
		"203.0.113.7": "203.0.113.7/32", "203.0.113.7/24": "203.0.113.0/24", "2001:db8:1::5": "2001:db8:1::5/128",
		"::ffff:1.2.3.4": "1.2.3.4/32", "10.0.0.0/9": "10.0.0.0/9", "2001:db8::/33": "2001:db8::/33",
	} {
		if p, err := ParseBlockCIDR(in); err != nil || p.String() != want {
			t.Errorf("%s: %v %v", in, p, err)
		}
	}
	for _, in := range []string{"", "x", "1.2.3.4/33", "10.0.0.0/8", "0.0.0.0/0", "::/0", "2001:db8::/32", "::ffff:0:0/80"} {
		if _, err := ParseBlockCIDR(in); err == nil {
			t.Errorf("%q má být odmítnuto", in)
		}
	}
}

// Zneplatnění zachycení člena party přes admin API ho z party odebere a ostatním přepočítá násobek
// (SPEC-2.2.md §8); platí pro void jednoho zachycení i pro void-catches.
func TestVoidCatchesLeaveTheParty(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	now := e.clk.t.UnixMilli()
	a, b, c := e.player(t, "aa", "Alice"), e.player(t, "bb", "Bob"), e.player(t, "cc", "Cecil")
	for _, p := range []int64{a, b, c} {
		if err := e.st.CreateCatch(ctx, store.NewCatch{PlayerID: p, LuckyMinute: "11:11", LocalDate: "2026-12-19", ReceivedAtMs: now, Score: 100, RawScore: 100, SecondsMult: 1, DayMult: 1}); err != nil {
			t.Fatal(err)
		}
	}
	info, _, err := e.st.CreateParty(ctx, store.NewParty{FounderID: a, LocalDate: "2026-12-19", Minute: "11:11", TokenHash: "h", NowMs: now, JoinUntilMs: now + 20_000, DeadlineMs: now + 65_000})
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range []int64{b, c} {
		if _, err := e.st.JoinParty(ctx, p, "h", now+1); err != nil {
			t.Fatal(err)
		}
	}
	scoreOf := func(pid int64) int {
		t.Helper()
		status, out := e.do(t, "GET", "/admin/v1/players/"+itoa(pid), e.read, nil)
		var d struct{ Totals struct{ Score int } }
		_ = json.Unmarshal(out, &d)
		if status != 200 {
			t.Fatalf("detail: %d %s", status, out)
		}
		return d.Totals.Score
	}
	if scoreOf(a) != 200 {
		t.Fatalf("ve třech: %d", scoreOf(a))
	}
	_, out := e.do(t, "GET", "/admin/v1/players/"+itoa(b), e.read, nil)
	var bd struct{ RecentCatches []struct{ ID int64 } }
	_ = json.Unmarshal(out, &bd)
	if len(bd.RecentCatches) != 1 {
		t.Fatalf("detail b: %s", out)
	}
	if status, out := e.do(t, "POST", "/admin/v1/catches/"+itoa(bd.RecentCatches[0].ID)+"/void", e.write, map[string]any{"reason": "podvod"}); status != 200 {
		t.Fatalf("void: %d %s", status, out)
	}
	if scoreOf(a) != 150 || scoreOf(c) != 150 || scoreOf(b) != 0 {
		t.Fatalf("po void b: a=%d b=%d c=%d", scoreOf(a), scoreOf(b), scoreOf(c))
	}
	if status, out := e.do(t, "POST", "/admin/v1/players/"+itoa(c)+"/void-catches", e.write, map[string]any{"reason": "farma"}); status != 200 {
		t.Fatalf("void-catches: %d %s", status, out)
	}
	if scoreOf(a) != 100 {
		t.Fatalf("po void c zůstal zakladatel sám: %d", scoreOf(a))
	}
	got, err := e.st.PartyByID(ctx, info.ID)
	if err != nil || len(got.Members) != 1 || got.MultiplierTenths() != 10 {
		t.Fatalf("parta: %+v %v", got, err)
	}
}
