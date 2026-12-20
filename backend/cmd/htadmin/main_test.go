package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/zdendaf/happytime/backend/internal/admin"
	"github.com/zdendaf/happytime/backend/internal/admin/token"
	"github.com/zdendaf/happytime/backend/internal/store"
	"github.com/zdendaf/happytime/backend/internal/timesync"
)

type fixedClock struct{ t time.Time }

func (c fixedClock) Now() time.Time { return c.t }

var _ timesync.Clock = fixedClock{}

type fixture struct {
	st     *store.Store
	url    string
	secret string
	now    time.Time
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	st, err := store.Open(context.Background(), filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	secret, _ := token.New()
	tokens, err := token.Parse(token.Entry("zdenek", token.Write, secret))
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 19, 11, 11, 30, 0, time.UTC)
	ts := httptest.NewServer(admin.NewServer(st, fixedClock{now}, slog.New(slog.NewTextHandler(io.Discard, nil)), tokens).Handler())
	t.Cleanup(ts.Close)
	return &fixture{st: st, url: ts.URL, secret: secret, now: now}
}

func (f *fixture) player(t *testing.T, dev, nick string) {
	t.Helper()
	id, err := f.st.CreatePlayer(context.Background(), store.NewPlayer{
		DeviceHash: strings.Repeat(dev, 32), TokenHash: "t" + dev, Nickname: nick, ShareID: "share-" + dev + "-xyz", CreatedAt: 1,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := f.st.CreateCatch(context.Background(), store.NewCatch{PlayerID: id, LuckyMinute: "11:11", LocalDate: "2026-12-19", ReceivedAtMs: f.now.UnixMilli(), Score: 1240, SecondsMult: 1, DayMult: 1}); err != nil {
		t.Fatal(err)
	}
}

// run spustí CLI; env doplní URL a token (pokud ho test nepřepíše).
func (f *fixture) run(t *testing.T, env map[string]string, args ...string) (code int, stdout, stderr string) {
	t.Helper()
	if env == nil {
		env = map[string]string{}
	}
	if _, ok := env["HT_ADMIN_URL"]; !ok {
		env["HT_ADMIN_URL"] = f.url
	}
	if _, ok := env["HT_ADMIN_TOKEN"]; !ok {
		env["HT_ADMIN_TOKEN"] = f.secret
	}
	var out, errb bytes.Buffer
	c := &cli{stdout: &out, stderr: &errb, getenv: func(k string) string { return env[k] }, now: func() time.Time { return f.now }, http: http.DefaultClient}
	code = c.run(context.Background(), args)
	// token se nesmí objevit v žádném výstupu
	for _, s := range []string{out.String(), errb.String()} {
		if f.secret != "" && strings.Contains(s, f.secret) && args[0] != "token" {
			t.Fatalf("výstup obsahuje token: %s", s)
		}
	}
	return code, out.String(), errb.String()
}

func (f *fixture) banned(t *testing.T, id int64) bool {
	t.Helper()
	d, err := f.st.PlayerDetail(context.Background(), id, f.now.UnixMilli())
	if err != nil {
		t.Fatal(err)
	}
	return d.Banned
}

func TestDryRunDoesNotCallAndYesDoes(t *testing.T) {
	f := newFixture(t)
	f.player(t, "aa", "Alice")

	code, out, errs := f.run(t, nil, "players", "ban", "1", "--reason", "7 účtů z 203.0.113.0/24")
	if code != 0 || !strings.Contains(out, "SUCHÝ BĚH") || !strings.Contains(out, "zablokoval hráče 1 ‚Alice‘ (1 240 b., 1 zachycení) natrvalo") || errs != "" {
		t.Fatalf("suchý běh: %d\n%s\n%s", code, out, errs)
	}
	if f.banned(t, 1) {
		t.Fatal("suchý běh změnil stav")
	}
	if a, _ := f.st.ListAudit(context.Background(), store.AuditFilter{}); len(a) != 0 {
		t.Fatalf("suchý běh zapsal audit: %+v", a)
	}

	code, out, _ = f.run(t, nil, "players", "ban", "1", "--reason", "podvod", "--until", "7d", "--yes")
	if code != 0 || !strings.Contains(out, "Zablokován hráče 1") || !strings.Contains(out, "do 2026-12-26 11:11 UTC") {
		t.Fatalf("ban: %d %s", code, out)
	}
	if !f.banned(t, 1) {
		t.Fatal("--yes nezměnil stav")
	}

	// opakovaný ban: server odmítne (409) -> kód 4
	if code, _, errs = f.run(t, nil, "players", "ban", "1", "--reason", "podvod", "--yes"); code != 4 || !strings.Contains(errs, "409") {
		t.Fatalf("opakovaný ban: %d %s", code, errs)
	}
	// pozice a přepínače se mohou střídat
	if code, out, _ = f.run(t, nil, "players", "unban", "--reason", "omyl", "--yes", "1"); code != 0 || f.banned(t, 1) {
		t.Fatalf("unban: %d %s", code, out)
	}
}

func TestJSONOutputIsSameShapeForDryRunAndReal(t *testing.T) {
	f := newFixture(t)
	f.player(t, "aa", "Alice")
	type res struct {
		DryRun  bool
		Action  string
		Target  string
		Reason  string
		Preview struct{ Nickname string }
		Result  struct{ Banned bool }
	}
	var dry, real res
	code, out, _ := f.run(t, nil, "players", "ban", "1", "--reason", "podvod", "--json")
	if code != 0 || json.Unmarshal([]byte(out), &dry) != nil || !dry.DryRun || dry.Action != "player.ban" || dry.Target != "player:1" || dry.Preview.Nickname != "Alice" || dry.Result.Banned {
		t.Fatalf("suchý běh json: %d %s", code, out)
	}
	code, out, _ = f.run(t, nil, "players", "ban", "1", "--reason", "podvod", "--json", "--yes")
	if code != 0 || json.Unmarshal([]byte(out), &real) != nil || real.DryRun || real.Action != "player.ban" || !real.Result.Banned {
		t.Fatalf("skutečný json: %d %s", code, out)
	}
}

func TestExitCodes(t *testing.T) {
	f := newFixture(t)
	f.player(t, "aa", "Alice")
	for _, tc := range []struct {
		name string
		env  map[string]string
		args []string
		want int
	}{
		{"nápověda", nil, []string{"help"}, 0},
		{"bez příkazu", nil, nil, 2},
		{"neznámý příkaz", nil, []string{"foo"}, 2},
		{"fáze 2", nil, []string{"stats"}, 2},
		{"chybí reason", nil, []string{"players", "ban", "1"}, 2},
		{"krátký reason", nil, []string{"players", "ban", "1", "--reason", "ab"}, 2},
		{"špatné id", nil, []string{"players", "show", "abc"}, 2},
		{"chybí id", nil, []string{"players", "show"}, 2},
		{"neznámý přepínač", nil, []string{"players", "show", "1", "--nesmysl"}, 2},
		{"špatná doba", nil, []string{"players", "ban", "1", "--reason", "podvod", "--until", "zítra"}, 2},
		{"datum v minulosti", nil, []string{"players", "ban", "1", "--reason", "podvod", "--until", "2020-01-01"}, 2},
		{"chybí token", map[string]string{"HT_ADMIN_TOKEN": ""}, []string{"players", "show", "1"}, 2},
		{"detail", nil, []string{"players", "show", "1"}, 0},
		{"nenalezen hráč", nil, []string{"players", "show", "99"}, 3},
		{"hledání bez výsledku", nil, []string{"players", "find", "nikdo"}, 3},
		{"hledání", nil, []string{"players", "find", "lic"}, 0},
		{"špatný token", map[string]string{"HT_ADMIN_TOKEN": "htadm_spatny"}, []string{"players", "show", "1"}, 4},
		{"server nedostupný", map[string]string{"HT_ADMIN_URL": "http://127.0.0.1:1"}, []string{"players", "show", "1"}, 5},
		{"server 400 (široký rozsah)", nil, []string{"ip", "block", "10.0.0.0/8", "--reason", "příliš široké", "--yes"}, 2},
		{"odblokování nezablokovaného", nil, []string{"players", "unban", "1", "--reason", "omyl", "--yes"}, 4},
		{"ip unblock neexistující", nil, []string{"ip", "unblock", "5", "--reason", "omyl"}, 3},
		{"audit", nil, []string{"audit", "--limit", "5"}, 0},
	} {
		if code, out, errs := f.run(t, tc.env, tc.args...); code != tc.want {
			t.Errorf("%s: kód %d, čekám %d\n%s\n%s", tc.name, code, tc.want, out, errs)
		}
	}
	// token ze souboru
	file := filepath.Join(t.TempDir(), "tok")
	if err := os.WriteFile(file, []byte(f.secret+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if code, _, errs := f.run(t, map[string]string{"HT_ADMIN_TOKEN": ""}, "players", "show", "1", "--token-file", file); code != 0 {
		t.Errorf("token-file: %d %s", code, errs)
	}
	if code, _, _ := f.run(t, nil, "players", "show", "1", "--token-file", file+".neexistuje"); code != 2 {
		t.Errorf("chybějící token-file: %d", code)
	}
}

func TestIPAndVoidAndRenameAndDelete(t *testing.T) {
	f := newFixture(t)
	f.player(t, "aa", "Alice")

	if code, out, _ := f.run(t, nil, "ip", "block", "203.0.113.0/24", "--reason", "farma účtů", "--expires", "30d"); code != 0 || !strings.Contains(out, "SUCHÝ BĚH") {
		t.Fatalf("ip suchý běh: %d %s", code, out)
	}
	if l, _ := f.st.ListIPBlocks(context.Background(), f.now.UnixMilli()); len(l) != 0 {
		t.Fatal("suchý běh vytvořil blokaci")
	}
	if code, out, _ := f.run(t, nil, "ip", "block", "203.0.113.0/24", "--reason", "farma účtů", "--expires", "30d", "--yes"); code != 0 || !strings.Contains(out, "Zablokováno 203.0.113.0/24") {
		t.Fatalf("ip block: %d %s", code, out)
	}
	if code, out, _ := f.run(t, nil, "ip", "check", "203.0.113.9"); code != 0 || !strings.Contains(out, "BLOKOVÁNA") {
		t.Fatalf("ip check: %d %s", code, out)
	}
	if code, out, _ := f.run(t, nil, "ip", "list"); code != 0 || !strings.Contains(out, "203.0.113.0/24") {
		t.Fatalf("ip list: %d %s", code, out)
	}
	if code, out, _ := f.run(t, nil, "ip", "unblock", "1", "--reason", "omyl", "--yes"); code != 0 || !strings.Contains(out, "zrušena") {
		t.Fatalf("ip unblock: %d %s", code, out)
	}
	if code, out, _ := f.run(t, nil, "ip", "check", "203.0.113.9"); code != 0 || !strings.Contains(out, "není blokována") {
		t.Fatalf("ip check po zrušení: %d %s", code, out)
	}

	if code, out, _ := f.run(t, nil, "players", "rename", "1", "--reason", "urážlivé", "--yes"); code != 0 || !strings.Contains(out, "‚Hráč-shar‘") {
		t.Fatalf("rename: %d %s", code, out)
	}
	if code, out, _ := f.run(t, nil, "players", "void-catches", "1", "--reason", "podvod", "--since", "2026-12-19", "--yes"); code != 0 || !strings.Contains(out, "Zneplatněno zachycení: 1") {
		t.Fatalf("void-catches: %d %s", code, out)
	}
	if code, _, _ := f.run(t, nil, "players", "void-catches", "1", "--reason", "podvod", "--since", "12/19", "--yes"); code != 2 {
		t.Fatalf("void-catches špatné datum: %d", code)
	}
	if code, out, _ := f.run(t, nil, "catches", "void", "1", "--reason", "podvod", "--yes"); code != 4 {
		t.Fatalf("void už zneplatněného: %d %s", code, out)
	}
	if code, out, _ := f.run(t, nil, "players", "show", "1"); code != 0 || !strings.Contains(out, "ZNEPLATNĚNO") || !strings.Contains(out, "Zásahy proti hráči") {
		t.Fatalf("show: %d %s", code, out)
	}
	if code, out, _ := f.run(t, nil, "players", "delete", "1", "--reason", "na žádost hráče", "--block-device"); code != 0 || !strings.Contains(out, "NEVRATNĚ") {
		t.Fatalf("delete suchý běh: %d %s", code, out)
	}
	if code, _, _ := f.run(t, nil, "players", "delete", "1", "--reason", "na žádost hráče", "--block-device", "--yes"); code != 0 {
		t.Fatalf("delete: %d", code)
	}
	if code, out, _ := f.run(t, nil, "audit", "--target", "player:1", "--json"); code != 0 || !strings.Contains(out, "player.delete") {
		t.Fatalf("audit po smazání: %d %s", code, out)
	}
	if ok, _ := f.st.IsDeviceBlocked(context.Background(), strings.Repeat("aa", 32)); !ok {
		t.Fatal("zařízení má být po smazání s --block-device zablokováno")
	}
}

func TestTokenNewIsLocalAndMatchesServerFormat(t *testing.T) {
	var out, errb bytes.Buffer
	c := &cli{stdout: &out, stderr: &errb, getenv: func(string) string { return "" }, now: time.Now, http: &http.Client{Transport: failTransport{t}}}
	if code := c.run(context.Background(), []string{"token", "new", "--name", "agent", "--role", "read", "--json"}); code != 0 {
		t.Fatalf("token new: %d %s", code, errb.String())
	}
	var r struct{ Token, Hash, EnvEntry string }
	if err := json.Unmarshal(out.Bytes(), &r); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(r.Token, "htadm_") || r.EnvEntry != "agent:read:"+r.Hash || r.Hash != token.Hash(r.Token) {
		t.Fatalf("výstup: %+v", r)
	}
	if toks, err := token.Parse(r.EnvEntry); err != nil || len(toks) != 1 {
		t.Fatalf("řádek pro .env neprojde parserem serveru: %v", err)
	}
	// čitelný výstup
	out.Reset()
	if code := c.run(context.Background(), []string{"token", "new", "--name", "zdenek", "--role", "write"}); code != 0 || !strings.Contains(out.String(), "ADMIN_TOKENS=zdenek:write:") {
		t.Fatalf("text: %d %s", code, out.String())
	}
	for _, args := range [][]string{{"token", "new", "--role", "read"}, {"token", "new", "--name", "A B", "--role", "read"}, {"token", "new", "--name", "x", "--role", "root"}, {"token"}} {
		if code := c.run(context.Background(), args); code != 2 {
			t.Errorf("%v: %d", args, code)
		}
	}
}

// failTransport selže při jakémkoli volání sítě: "token new" pracuje lokálně.
type failTransport struct{ t *testing.T }

func (f failTransport) RoundTrip(*http.Request) (*http.Response, error) {
	f.t.Error("token new nesmí volat server")
	return nil, io.ErrUnexpectedEOF
}

func TestParseWhen(t *testing.T) {
	now := time.Date(2026, 12, 19, 11, 0, 0, 0, time.UTC)
	for in, want := range map[string]time.Time{
		"30m": now.Add(30 * time.Minute), "12h": now.Add(12 * time.Hour), "7d": now.Add(7 * 24 * time.Hour),
		"2026-12-31": time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC),
	} {
		if got, err := parseWhen(in, now); err != nil || !got.Equal(want) {
			t.Errorf("%s: %v %v", in, got, err)
		}
	}
	for _, in := range []string{"", "0d", "7", "d", "7w", "2026-12-19", "2025-01-01", "2026-13-01", "-5m"} {
		if _, err := parseWhen(in, now); err == nil {
			t.Errorf("%q má být odmítnuto", in)
		}
	}
	if fmtInt(1240) != "1 240" || fmtInt(5) != "5" || fmtInt(1234567) != "1 234 567" || fmtInt(0) != "0" {
		t.Error("fmtInt")
	}
}
