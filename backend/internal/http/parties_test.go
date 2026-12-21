package http

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/zdendaf/happytime/backend/internal/notify"
)

// Testy SPEC-2.2.md (parta). Hodiny řídí testClock; t1111 je 2026-12-19 11:11:30 UTC, okno připojení
// končí 11:11:50. Zachycení 11:11 má 100 b. (sekunda 30 není šťastná, 19. 12. není šťastný den).

type partyBody struct {
	PartyId     int64
	Token       *string
	Minute      string
	Open        bool
	JoinUntilMs int64
	Members     []struct {
		Nickname string
		Founder  bool
	}
	Multiplier float64
}

type joinBody struct {
	PartyId    int64
	Founder    string
	Members    []struct{ Nickname string }
	Multiplier float64
	Score      int
	MyBonus    int
}

type partyEnv struct {
	t     *testing.T
	url   string
	clock *testClock
	srv   *Server
}

func newPartyEnv(t *testing.T, now time.Time) partyEnv {
	t.Helper()
	clock := &testClock{t: now}
	ts, srv := newTestServerAndServer(t, clock)
	return partyEnv{t: t, url: ts.URL, clock: clock, srv: srv}
}

// player zaregistruje hráče (zařízení z id, přezdívka nick) a vrací token a shareId.
func (e partyEnv) player(id, nick string) (tok, share string) {
	e.t.Helper()
	return registerFull(e.t, e.url, id, nick)
}

func (e partyEnv) catch(tok string) catchBody {
	e.t.Helper()
	resp, out := call(e.t, "POST", e.url+"/v1/catches", tok, nil)
	if resp.StatusCode != 201 {
		e.t.Fatalf("catch: %d %s", resp.StatusCode, out)
	}
	var c catchBody
	_ = json.Unmarshal(out, &c)
	return c
}

func (e partyEnv) create(tok, minute string) (int, partyBody, []byte) {
	e.t.Helper()
	resp, out := call(e.t, "POST", e.url+"/v1/parties", tok, map[string]any{"minute": minute})
	var p partyBody
	_ = json.Unmarshal(out, &p)
	return resp.StatusCode, p, out
}

func (e partyEnv) join(tok, token string) (int, joinBody, []byte) {
	e.t.Helper()
	resp, out := call(e.t, "POST", e.url+"/v1/parties/join", tok, map[string]any{"token": token})
	var j joinBody
	_ = json.Unmarshal(out, &j)
	return resp.StatusCode, j, out
}

func (e partyEnv) state(tok string, id int64) (int, partyBody, []byte) {
	e.t.Helper()
	resp, out := call(e.t, "GET", fmt.Sprintf("%s/v1/parties/%d", e.url, id), tok, nil)
	var p partyBody
	_ = json.Unmarshal(out, &p)
	return resp.StatusCode, p, out
}

func TestPartyFlow(t *testing.T) {
	e := newPartyEnv(t, t1111)
	ta, sa := e.player("a1", "Alice")
	tb, _ := e.player("b2", "Bob")
	tc, _ := e.player("c3", "Cecil")
	td, _ := e.player("d4", "Dana")
	for _, tok := range []string{ta, tb, tc, td} {
		if c := e.catch(tok); c.Score != 100 {
			t.Fatalf("zachycení: %+v", c)
		}
	}

	code, p, out := e.create(ta, "11:11")
	if code != 201 || p.Token == nil || len(*p.Token) != 11 || p.Minute != "11:11" || !p.Open || p.Multiplier != 1 ||
		len(p.Members) != 1 || !p.Members[0].Founder || p.Members[0].Nickname != "Alice" ||
		p.JoinUntilMs != t1111.Add(20*time.Second).UnixMilli() {
		t.Fatalf("založení: %d %s", code, out)
	}
	token := *p.Token

	// opakované založení: 200, stejná parta, bez nového kódu
	code, again, out := e.create(ta, "11:11")
	if code != 200 || again.PartyId != p.PartyId || again.Token != nil {
		t.Fatalf("opakované založení: %d %s", code, out)
	}

	e.clock.t = t1111.Add(5 * time.Second)
	code, j, out := e.join(tb, token)
	if code != 200 || j.Founder != "Alice" || j.Score != 150 || j.MyBonus != 50 || j.Multiplier != 1.5 || len(j.Members) != 2 || j.PartyId != p.PartyId {
		t.Fatalf("připojení b: %d %s", code, out)
	}
	e.clock.t = t1111.Add(20 * time.Second) // přesně na konci okna ještě platí; kód s předponou ht1: také
	code, j, out = e.join(tc, "ht1:"+token)
	if code != 200 || j.Score != 200 || j.MyBonus != 100 || j.Multiplier != 2 || len(j.Members) != 3 {
		t.Fatalf("připojení c: %d %s", code, out)
	}
	e.clock.t = t1111.Add(21 * time.Second)
	if code, _, out = e.join(td, token); code != 409 || errCode(out) != "party_closed" {
		t.Fatalf("po okně: %d %s", code, out)
	}

	// stav party vidí jen člen
	code, st, out := e.state(ta, p.PartyId)
	if code != 200 || len(st.Members) != 3 || st.Multiplier != 2 || st.Open || st.Members[0].Nickname != "Alice" || !st.Members[0].Founder {
		t.Fatalf("stav: %d %s", code, out)
	}
	if code, _, out = e.state(td, p.PartyId); code != 404 || errCode(out) != "party_not_found" {
		t.Fatalf("stav pro nečlena: %d %s", code, out)
	}
	if code, _, out = e.state(ta, 9999); code != 404 || errCode(out) != "party_not_found" {
		t.Fatalf("neexistující parta: %d %s", code, out)
	}
	if code, _, _ = e.state("", p.PartyId); code != 401 {
		t.Fatalf("bez tokenu: %d", code)
	}

	// body ve všech částech: žebříček i veřejná stránka
	resp, body := call(t, "GET", e.url+"/v1/leaderboard", ta, nil)
	if resp.StatusCode != 200 {
		t.Fatalf("leaderboard %d", resp.StatusCode)
	}
	var lb struct {
		Items []struct {
			Nickname string
			Score    int
		}
	}
	_ = json.Unmarshal(body, &lb)
	scores := map[string]int{}
	for _, it := range lb.Items {
		scores[it.Nickname] = it.Score
	}
	if scores["Alice"] != 200 || scores["Bob"] != 200 || scores["Cecil"] != 200 || scores["Dana"] != 100 {
		t.Fatalf("žebříček: %s", body)
	}
	_, page := get(t, e.url+"/p/"+sa)
	for _, want := range []string{"Parta ×2", "200 <small>b. za posledních 7 dnů</small>", "parta 2"} {
		if !strings.Contains(page, want) {
			t.Errorf("stránka hráče neobsahuje %q:\n%s", want, page)
		}
	}
	for _, name := range []string{"Bob", "Cecil"} {
		if strings.Contains(page, name) {
			t.Errorf("stránka hráče nesmí jmenovat partnery (%s)", name)
		}
	}
}

func TestPartyForDateMinute(t *testing.T) {
	// 15. 12. 2026 15:12:30: datová minuta DD:MM, není šťastná (30 b. × den 1)
	e := newPartyEnv(t, time.Date(2026, 12, 15, 15, 12, 30, 0, time.UTC))
	ta, _ := e.player("a1", "Alice")
	tb, _ := e.player("b2", "Bob")
	if c := e.catch(ta); c.Pattern != "date" || c.Score != 30 {
		t.Fatalf("datová minuta: %+v", c)
	}
	e.catch(tb)
	code, p, out := e.create(ta, "15:12")
	if code != 201 {
		t.Fatalf("datová minuta má partu: %d %s", code, out)
	}
	if code, j, out := e.join(tb, *p.Token); code != 200 || j.Score != 45 {
		t.Fatalf("připojení: %d %s", code, out)
	}
}

func TestCreatePartyErrors(t *testing.T) {
	tests := []struct {
		name     string
		clock    time.Time
		minute   string
		setup    func(e partyEnv, tok string)
		wantCode int
		wantErr  string
	}{
		{"bez zachycení", t1111, "11:11", nil, 409, "no_catch"},
		{"minuta není HH:MM", t1111, "11-11", nil, 400, "invalid_request"},
		{"prázdná minuta", t1111, "", nil, 400, "invalid_request"},
		{"zachycena je jiná minuta", t1111, "11:11", func(e partyEnv, tok string) {
			e.clock.t = time.Date(2026, 12, 19, 10, 10, 30, 0, time.UTC)
			e.catch(tok)
			e.clock.t = t1111
		}, 409, "no_catch"},
		{"minuta už skončila (mimo toleranci)", t1111, "11:11", func(e partyEnv, tok string) {
			e.catch(tok)
			e.clock.t = time.Date(2026, 12, 19, 11, 12, 6, 0, time.UTC)
		}, 409, "party_closed"},
		{"minuta ještě nezačala", t1111, "11:12", func(e partyEnv, tok string) { e.catch(tok) }, 409, "party_closed"},
		{"v toleranci po konci minuty", t1111, "11:11", func(e partyEnv, tok string) {
			e.clock.t = time.Date(2026, 12, 19, 11, 11, 58, 0, time.UTC)
			e.catch(tok)
			e.clock.t = time.Date(2026, 12, 19, 11, 12, 4, 0, time.UTC)
		}, 201, ""},
		{"osobní minuta nemá partu", time.Date(2026, 12, 19, 6, 17, 18, 0, time.UTC), "06:17", func(e partyEnv, tok string) {
			if c := e.catch(tok); c.Pattern != "personal" {
				e.t.Fatalf("očekávám osobní zachycení: %+v", c)
			}
		}, 409, "no_catch"},
		{"šťastná minuta", t1111, "11:11", func(e partyEnv, tok string) { e.catch(tok) }, 201, ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			e := newPartyEnv(t, tc.clock)
			tok, _ := e.player("a1", "Alice")
			if tc.setup != nil {
				tc.setup(e, tok)
			}
			code, _, out := e.create(tok, tc.minute)
			if code != tc.wantCode || errCode(out) != tc.wantErr {
				t.Fatalf("%d %s; čekám %d %q", code, out, tc.wantCode, tc.wantErr)
			}
		})
	}
}

func TestCreatePartyWindowNeverExceedsMinuteEnd(t *testing.T) {
	now := time.Date(2026, 12, 19, 11, 11, 58, 0, time.UTC)
	e := newPartyEnv(t, now)
	tok, _ := e.player("a1", "Alice")
	e.catch(tok)
	e.clock.t = time.Date(2026, 12, 19, 11, 12, 2, 0, time.UTC) // tolerance: konec 11:12:05
	code, p, out := e.create(tok, "11:11")
	if code != 201 || p.JoinUntilMs != time.Date(2026, 12, 19, 11, 12, 5, 0, time.UTC).UnixMilli() {
		t.Fatalf("okno omezené koncem minuty + tolerance: %d %s", code, out)
	}
}

func TestPartyFoundingAndJoinRequireAuthAndBody(t *testing.T) {
	e := newPartyEnv(t, t1111)
	tok, _ := e.player("a1", "Alice")
	for _, tc := range []struct{ method, path string }{{"POST", "/v1/parties"}, {"POST", "/v1/parties/join"}, {"GET", "/v1/parties/1"}} {
		if resp, out := call(t, tc.method, e.url+tc.path, "", map[string]any{"minute": "11:11", "token": "x"}); resp.StatusCode != 401 {
			t.Errorf("%s %s bez tokenu: %d %s", tc.method, tc.path, resp.StatusCode, out)
		}
	}
	for _, body := range []any{nil, map[string]any{}, map[string]any{"token": ""}, "text"} {
		if resp, out := call(t, "POST", e.url+"/v1/parties/join", tok, body); resp.StatusCode != 400 {
			t.Errorf("join, tělo %v: %d %s", body, resp.StatusCode, out)
		}
		if resp, out := call(t, "POST", e.url+"/v1/parties", tok, body); resp.StatusCode != 400 {
			t.Errorf("create, tělo %v: %d %s", body, resp.StatusCode, out)
		}
	}
	// špatný tvar nebo neznámý kód: 404 party_not_found
	for _, token := range []string{"x", "ht1:", "ht1:abc", strings.Repeat("a", 11), strings.Repeat("a", 40)} {
		if code, _, out := e.join(tok, token); code != 404 || errCode(out) != "party_not_found" {
			t.Errorf("kód %q: %d %s", token, code, out)
		}
	}
}

func TestJoinPartyErrors(t *testing.T) {
	type env struct {
		partyEnv
		ta, tb string
		token  string
	}
	tests := []struct {
		name     string
		setup    func(e *env)
		join     func(e *env) (tok string)
		wantCode int
		wantErr  string
	}{
		{"hráč nechytil minutu", func(e *env) {}, func(e *env) string { return e.tb }, 409, "no_catch"},
		{"zakladatel do vlastní party", func(e *env) {}, func(e *env) string { return e.ta }, 409, "own_party"},
		{"po okně", func(e *env) {
			e.catch(e.tb)
			e.clock.t = t1111.Add(21 * time.Second)
		}, func(e *env) string { return e.tb }, 409, "party_closed"},
		{"v okně", func(e *env) {
			e.catch(e.tb)
			e.clock.t = t1111.Add(19 * time.Second)
		}, func(e *env) string { return e.tb }, 200, ""},
		{"dvojice už dnes partu měla", func(e *env) {
			// 11:11 už spolu byli; druhá parta téhož zakladatele téhož dne
			e.catch(e.tb)
			if code, _, out := e.join(e.tb, e.token); code != 200 {
				e.t.Fatalf("první připojení: %d %s", code, out)
			}
			e.clock.t = time.Date(2026, 12, 19, 12, 12, 30, 0, time.UTC)
			e.catch(e.ta)
			e.catch(e.tb)
			_, p, out := e.create(e.ta, "12:12")
			if p.Token == nil {
				e.t.Fatalf("druhá parta: %s", out)
			}
			e.token = *p.Token
		}, func(e *env) string { return e.tb }, 409, "pair_limit"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			e := &env{partyEnv: newPartyEnv(t, t1111)}
			e.ta, _ = e.player("a1", "Alice")
			e.tb, _ = e.player("b2", "Bob")
			e.catch(e.ta)
			_, p, out := e.create(e.ta, "11:11")
			if p.Token == nil {
				t.Fatalf("založení: %s", out)
			}
			e.token = *p.Token
			tc.setup(e)
			code, _, out := e.join(tc.join(e), e.token)
			if code != tc.wantCode || errCode(out) != tc.wantErr {
				t.Fatalf("%d %s; čekám %d %q", code, out, tc.wantCode, tc.wantErr)
			}
		})
	}
}

func TestPartyFull(t *testing.T) {
	e := newPartyEnv(t, t1111)
	ta, _ := e.player("a1", "Alice")
	e.catch(ta)
	_, p, _ := e.create(ta, "11:11")
	for i := 0; i < 10; i++ {
		tok, _ := e.player(fmt.Sprintf("%02x", 0x10+i), fmt.Sprintf("Hrac%d", i))
		e.catch(tok)
		code, j, out := e.join(tok, *p.Token)
		switch {
		case i < 9 && code != 200:
			t.Fatalf("člen %d: %d %s", i+2, code, out)
		case i < 9 && j.Multiplier != min(3, 1+0.5*float64(i+1)):
			t.Fatalf("člen %d: násobek %v", i+2, j.Multiplier)
		case i == 9 && (code != 409 || errCode(out) != "party_full"):
			t.Fatalf("11. člen: %d %s", code, out)
		}
	}
	if _, st, _ := e.state(ta, p.PartyId); len(st.Members) != 10 || st.Multiplier != 3 {
		t.Fatalf("stav plné party: %+v", st)
	}
}

func TestPartyDailyLimit(t *testing.T) {
	e := newPartyEnv(t, t1111)
	tx, _ := e.player("a1", "Xena")
	for _, m := range []string{"11:11", "12:12", "13:13", "22:22"} {
		var h, mm int
		if _, err := fmt.Sscanf(m, "%d:%d", &h, &mm); err != nil {
			t.Fatal(err)
		}
		e.clock.t = time.Date(2026, 12, 19, h, mm, 30, 0, time.UTC)
		e.catch(tx)
		code, _, out := e.create(tx, m)
		switch {
		case m != "22:22" && code != 201:
			t.Fatalf("parta %s: %d %s", m, code, out)
		case m == "22:22" && (code != 409 || errCode(out) != "party_limit"):
			t.Fatalf("čtvrtá parta: %d %s", code, out)
		}
	}
}

func TestPartyRateLimit(t *testing.T) {
	e := newPartyEnv(t, t1111)
	tok, _ := e.player("a1", "Alice")
	for i := 1; i <= 10; i++ {
		if code, _, out := e.join(tok, "ht1:aaaaaaaaaaa"); code != 404 {
			t.Fatalf("požadavek %d: %d %s", i, code, out)
		}
	}
	if code, _, out := e.join(tok, "ht1:aaaaaaaaaaa"); code != 429 || errCode(out) != "rate_limited" {
		t.Fatalf("11. požadavek: %d %s", code, out)
	}
	if code, _, out := e.create(tok, "11:11"); code != 429 || errCode(out) != "rate_limited" {
		t.Fatalf("limit je společný pro založení: %d %s", code, out)
	}
	e.clock.t = t1111.Add(61 * time.Second)
	if code, _, out := e.join(tok, "ht1:aaaaaaaaaaa"); code != 404 {
		t.Fatalf("po minutě: %d %s", code, out)
	}
}

func TestBannedPlayerCannotFoundOrJoin(t *testing.T) {
	e := newPartyEnv(t, t1111)
	ta, _ := e.player("a1", "Alice")
	tb, _ := e.player("b2", "Bob")
	e.catch(ta)
	e.catch(tb)
	_, p, _ := e.create(ta, "11:11")
	if err := e.srv.store.BanPlayer(context.Background(), "x", 2, "podvod", 0, false, t1111.UnixMilli()); err != nil {
		t.Fatal(err)
	}
	if code, _, out := e.join(tb, *p.Token); code != 403 || errCode(out) != "account_banned" {
		t.Fatalf("join: %d %s", code, out)
	}
	if code, _, out := e.create(tb, "11:11"); code != 403 || errCode(out) != "account_banned" {
		t.Fatalf("create: %d %s", code, out)
	}
	if code, _, out := e.state(tb, p.PartyId); code != 403 {
		t.Fatalf("get: %d %s", code, out)
	}
}

func TestCatchResultHasNoPartyYet(t *testing.T) {
	e := newPartyEnv(t, t1111)
	tok, _ := e.player("a1", "Alice")
	resp, out := call(t, "POST", e.url+"/v1/catches", tok, nil)
	var r struct {
		GroupMultiplier float64
		PartyId         *int64
		Score           int
	}
	_ = json.Unmarshal(out, &r)
	if resp.StatusCode != 201 || r.GroupMultiplier != 1 || r.PartyId != nil || r.Score != 100 {
		t.Fatalf("%d %s", resp.StatusCode, out)
	}
	if !strings.Contains(string(out), `"groupMultiplier":1`) {
		t.Fatalf("pole groupMultiplier chybí: %s", out)
	}
}

// partyRecorder zaznamenává zprávy o partách; Notify (zachycení) ignoruje.
type partyRecorder struct{ got []notify.Party }

func (r *partyRecorder) Notify(notify.Catch)        {}
func (r *partyRecorder) NotifyParty(p notify.Party) { r.got = append(r.got, p) }

func TestPartyAnnouncementAfterWindowCloses(t *testing.T) {
	e := newPartyEnv(t, t1111)
	rec := &partyRecorder{}
	e.srv.WithNotifier(rec)
	type timer struct {
		d time.Duration
		f func()
	}
	var timers []timer
	e.srv.afterFunc = func(d time.Duration, f func()) { timers = append(timers, timer{d, f}) }

	ta, _ := e.player("a1", "Alice")
	tb, _ := e.player("b2", "Bob")
	tc, _ := e.player("c3", "Cecil")
	for _, tok := range []string{ta, tb, tc} {
		e.catch(tok)
	}
	_, p, _ := e.create(ta, "11:11")
	e.create(ta, "11:11") // opakované založení časovač nepřidá
	if len(timers) != 1 || timers[0].d != 22*time.Second {
		t.Fatalf("časovače: %+v (okno 20 s + rezerva 2 s)", timers)
	}
	e.join(tb, *p.Token)
	e.join(tc, *p.Token)
	if len(rec.got) != 0 {
		t.Fatal("zpráva smí přijít až po zavření okna")
	}
	timers[0].f()
	if len(rec.got) != 1 {
		t.Fatalf("zprávy: %+v", rec.got)
	}
	got := rec.got[0]
	if strings.Join(got.Nicknames, ",") != "Alice,Bob,Cecil" || got.Minute != "11:11" || got.Multiplier != 2 {
		t.Fatalf("zpráva: %+v", got)
	}
}

func TestPartyAnnouncementSkippedWhenAlone(t *testing.T) {
	e := newPartyEnv(t, t1111)
	rec := &partyRecorder{}
	e.srv.WithNotifier(rec)
	var fire []func()
	e.srv.afterFunc = func(_ time.Duration, f func()) { fire = append(fire, f) }
	ta, _ := e.player("a1", "Alice")
	tb, _ := e.player("b2", "Bob")
	e.catch(ta)
	e.catch(tb)
	_, p, _ := e.create(ta, "11:11")
	e.join(tb, *p.Token)
	// správce zneplatní Bobovo zachycení před zavřením okna: v partě zbyl jediný člen
	if _, err := e.srv.store.VoidPlayerCatches(context.Background(), "x", 2, "podvod", "", t1111.UnixMilli()); err != nil {
		t.Fatal(err)
	}
	fire[0]()
	if len(rec.got) != 0 {
		t.Fatalf("parta s jedním členem se neoznamuje: %+v", rec.got)
	}
}

func TestPartyAnnouncementNotScheduledWithoutNotifier(t *testing.T) {
	e := newPartyEnv(t, t1111)
	scheduled := false
	e.srv.afterFunc = func(time.Duration, func()) { scheduled = true }
	ta, _ := e.player("a1", "Alice")
	e.catch(ta)
	if code, _, out := e.create(ta, "11:11"); code != 201 {
		t.Fatalf("%d %s", code, out)
	}
	if scheduled {
		t.Fatal("bez oznamovače se časovač neplánuje")
	}
}
