package http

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

	"github.com/zdendaf/happytime/backend/internal/notify"
	"github.com/zdendaf/happytime/backend/internal/store"
)

// t1111 je 11:11:30: sekunda 30 není šťastná, takže vrstva sekund body nemění.
var t1111 = time.Date(2026, 12, 19, 11, 11, 30, 0, time.UTC)

// register vytvoří hráče a vrátí jeho token.
func register(t *testing.T, ts *httptest.Server, deviceByte string, tz int) string {
	t.Helper()
	resp, out := post(t, ts.URL+"/v1/players", map[string]any{
		"deviceHash": strings.Repeat(deviceByte, 32), "nickname": "tester", "tzOffset": tz,
	})
	if resp.StatusCode != 201 {
		t.Fatalf("register: %d %s", resp.StatusCode, out)
	}
	var r struct{ Token string }
	_ = json.Unmarshal(out, &r)
	return r.Token
}

func call(t *testing.T, method, url, token string, body any) (*nethttp.Response, []byte) {
	t.Helper()
	var rd io.Reader
	if body != nil {
		raw, _ := json.Marshal(body)
		rd = bytes.NewReader(raw)
	}
	req, _ := nethttp.NewRequest(method, url, rd)
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := nethttp.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	out, _ := io.ReadAll(resp.Body)
	return resp, out
}

func errCode(out []byte) string {
	var e struct{ Code string }
	_ = json.Unmarshal(out, &e)
	return e.Code
}

func TestAuthRequired(t *testing.T) {
	ts := newTestServer(t)
	register(t, ts, "ab", 0)
	for _, tc := range []struct{ method, path, token string }{
		{"POST", "/v1/catches", ""},
		{"POST", "/v1/catches", "bogus"},
		{"GET", "/v1/leaderboard", ""},
	} {
		resp, out := call(t, tc.method, ts.URL+tc.path, tc.token, nil)
		if resp.StatusCode != 401 || errCode(out) != "unauthorized" {
			t.Errorf("%s %s token=%q: %d %s", tc.method, tc.path, tc.token, resp.StatusCode, out)
		}
	}
	// jiné schéma než Bearer
	req, _ := nethttp.NewRequest("GET", ts.URL+"/v1/leaderboard", nil)
	req.Header.Set("Authorization", "Basic abc")
	resp, _ := nethttp.DefaultClient.Do(req)
	resp.Body.Close()
	if resp.StatusCode != 401 {
		t.Errorf("basic scheme: %d", resp.StatusCode)
	}
}

func postCatch(t *testing.T, ts *httptest.Server, tok string) (*nethttp.Response, []byte) {
	t.Helper()
	return call(t, "POST", ts.URL+"/v1/catches", tok, nil)
}

type missBody struct {
	Code           string
	Penalty        int
	RetryAfterSec  int
	FreeMissesLeft int
}

type catchBody struct {
	Score        int
	LuckyMinute  string
	Pattern      string
	LocalDate    string
	ReceivedAtMs int64
}

func TestLuckyMinutesEndpointIsGone(t *testing.T) {
	ts := newTestServer(t)
	tok := register(t, ts, "ab", 0)
	if resp, _ := call(t, "GET", ts.URL+"/v1/lucky-minutes", tok, nil); resp.StatusCode != 404 {
		t.Fatalf("status %d; seznam šťastných minut se klientům neprozrazuje", resp.StatusCode)
	}
}

func TestCreateCatch(t *testing.T) {
	ts := newTestServer(t)
	tok := register(t, ts, "ab", 0)
	resp, out := postCatch(t, ts, tok)
	if resp.StatusCode != 201 {
		t.Fatalf("%d %s", resp.StatusCode, out)
	}
	var got catchBody
	_ = json.Unmarshal(out, &got)
	if got.Score != 100 || got.LuckyMinute != "11:11" || got.Pattern != "repeating" ||
		got.LocalDate != "2026-12-19" || got.ReceivedAtMs != t1111.UnixMilli() {
		t.Fatalf("got %+v", got)
	}
}

func TestCreateCatchScoreByPattern(t *testing.T) {
	for i, tc := range []struct {
		at      string
		minute  string
		pattern string
		score   int
	}{
		{"11:11", "11:11", "repeating", 100},
		{"12:34", "12:34", "sequence", 80},
		{"12:21", "12:21", "palindrome", 60},
		{"11:22", "11:22", "pairs", 50},
		{"13:13", "13:13", "twin", 40},
		{"20:22", "20:22", "triple", 30},
		{"15:00", "15:00", "round", 20},
	} {
		at, _ := time.Parse("15:04", tc.at)
		ts := newTestServerWithClock(t, fixedClock(time.Date(2026, 12, 19, at.Hour(), at.Minute(), 30, 0, time.UTC)))
		tok := register(t, ts, string(rune('0'+i))+"1", 0)
		resp, out := postCatch(t, ts, tok)
		var got catchBody
		_ = json.Unmarshal(out, &got)
		if resp.StatusCode != 201 || got.Score != tc.score || got.Pattern != tc.pattern || got.LuckyMinute != tc.minute {
			t.Errorf("%s: %d %s, want %s %s %d", tc.at, resp.StatusCode, out, tc.minute, tc.pattern, tc.score)
		}
	}
}

func TestCreateCatchIgnoresClientMinute(t *testing.T) {
	// starší klient posílal luckyMinute; server o minutě rozhoduje sám a luckyMinute ignoruje
	ts := newTestServer(t)
	tok := register(t, ts, "ab", 0)
	resp, out := call(t, "POST", ts.URL+"/v1/catches", tok, map[string]any{"luckyMinute": "22:22"})
	var got catchBody
	_ = json.Unmarshal(out, &got)
	if resp.StatusCode != 201 || got.LuckyMinute != "11:11" || got.Score != 100 {
		t.Fatalf("%d %s", resp.StatusCode, out)
	}
}

func TestCreateCatchUsageBonus(t *testing.T) {
	ts := newTestServer(t) // 11:11 = repeating, základ 100
	for i, tc := range []struct {
		body       any
		want       int
		multiplier float64
	}{
		{nil, 100, 1},              // bez těla
		{map[string]any{}, 100, 1}, // prázdné tělo
		{map[string]any{"usageMinutes": nil}, 100, 1},  // null = nepovoleno
		{map[string]any{"usageMinutes": 0}, 200, 2},    // ×2,0
		{map[string]any{"usageMinutes": 5}, 200, 2},    //
		{map[string]any{"usageMinutes": 6}, 150, 1.5},  // ×1,5
		{map[string]any{"usageMinutes": 15}, 150, 1.5}, //
		{map[string]any{"usageMinutes": 16}, 100, 1},   // ×1,0
		{map[string]any{"usageMinutes": 30}, 100, 1},   //
		{map[string]any{"usageMinutes": 31}, 50, 0.5},  // ×0,5
		{map[string]any{"usageMinutes": 500}, 50, 0.5}, // omezeno na 60
	} {
		tok := register(t, ts, string(rune('a'+i%6))+string(rune('0'+i/6)), 0)
		resp, out := call(t, "POST", ts.URL+"/v1/catches", tok, tc.body)
		var got struct {
			Score           int
			BaseScore       int
			UsageMultiplier float64
		}
		_ = json.Unmarshal(out, &got)
		if resp.StatusCode != 201 || got.Score != tc.want || got.BaseScore != 100 || got.UsageMultiplier != tc.multiplier {
			t.Errorf("%v: %d %s, want score %d ×%v", tc.body, resp.StatusCode, out, tc.want, tc.multiplier)
		}
	}
}

func TestCreateCatchNegativeUsageIsInvalid(t *testing.T) {
	ts := newTestServer(t)
	tok := register(t, ts, "ab", 0)
	resp, out := call(t, "POST", ts.URL+"/v1/catches", tok, map[string]any{"usageMinutes": -1})
	if resp.StatusCode != 400 || errCode(out) != "invalid_request" {
		t.Fatalf("%d %s", resp.StatusCode, out)
	}
	// neplatná hodnota nespotřebuje zachycení ani nepočítá jako chyba
	if resp, out := postCatch(t, ts, tok); resp.StatusCode != 201 {
		t.Fatalf("after invalid: %d %s", resp.StatusCode, out)
	}
}

func TestCreateCatchDuplicate(t *testing.T) {
	ts := newTestServer(t)
	tok := register(t, ts, "ab", 0)
	if resp, out := postCatch(t, ts, tok); resp.StatusCode != 201 {
		t.Fatalf("first: %d %s", resp.StatusCode, out)
	}
	resp, out := postCatch(t, ts, tok)
	if resp.StatusCode != 409 || errCode(out) != "already_caught" {
		t.Fatalf("second: %d %s", resp.StatusCode, out)
	}
	// jiný hráč může stejnou minutu zachytit
	tok2 := register(t, ts, "cd", 0)
	if resp, out := postCatch(t, ts, tok2); resp.StatusCode != 201 {
		t.Fatalf("other player: %d %s", resp.StatusCode, out)
	}
}

func TestCreateCatchSameMinuteNextDay(t *testing.T) {
	clock := &testClock{t: t1111}
	ts := newTestServerWithClock(t, clock)
	tok := register(t, ts, "ab", 0)
	postCatch(t, ts, tok)
	clock.t = t1111.AddDate(0, 0, 1)
	if resp, out := postCatch(t, ts, tok); resp.StatusCode != 201 {
		t.Fatalf("next day: %d %s", resp.StatusCode, out)
	}
}

func TestCreateCatchNotLuckyMinute(t *testing.T) {
	// 13:37 nemá žádný vzor
	clock := &testClock{t: time.Date(2026, 12, 19, 13, 37, 30, 0, time.UTC)}
	ts := newTestServerWithClock(t, clock)
	tok := register(t, ts, "ab", 0)
	resp, out := postCatch(t, ts, tok)
	if resp.StatusCode != 422 || errCode(out) != "not_lucky_minute" {
		t.Fatalf("%d %s", resp.StatusCode, out)
	}
	var miss missBody
	_ = json.Unmarshal(out, &miss)
	if miss.Penalty != 0 || miss.RetryAfterSec != 0 || miss.FreeMissesLeft != 2 {
		t.Fatalf("first miss is free: %s", out)
	}
	// chyba nespotřebuje zachycení: o chvíli později v šťastné minutě klepnutí projde
	clock.t = time.Date(2026, 12, 19, 20, 22, 10, 0, time.UTC)
	if resp, out := postCatch(t, ts, tok); resp.StatusCode != 201 {
		t.Fatalf("lucky after miss: %d %s", resp.StatusCode, out)
	}
}

func TestCreateCatchTolerance(t *testing.T) {
	at1234 := time.Date(2026, 12, 19, 12, 34, 0, 0, time.UTC)
	clock := &testClock{t: at1234}
	ts := newTestServerWithClock(t, clock)
	tok := register(t, ts, "ab", 0)
	late := register(t, ts, "cd", 0)

	clock.t = at1234.Add(65 * time.Second) // 12:35:05, po toleranci
	if resp, out := postCatch(t, ts, late); resp.StatusCode != 422 {
		t.Fatalf("late: %d %s", resp.StatusCode, out)
	}
	clock.t = at1234.Add(64 * time.Second) // 12:35:04, v toleranci
	resp, out := postCatch(t, ts, tok)
	var got catchBody
	_ = json.Unmarshal(out, &got)
	if resp.StatusCode != 201 || got.LuckyMinute != "12:34" || got.Score != 80 {
		t.Fatalf("tolerance: %d %s", resp.StatusCode, out)
	}
}

func TestCreateCatchPrefersBetterMinuteInTolerance(t *testing.T) {
	// 11:12:03: aktuální minuta 11:12 je „triple" (30), předchozí 11:11 (100) ještě platí
	clock := &testClock{t: time.Date(2026, 12, 19, 11, 12, 3, 0, time.UTC)}
	ts := newTestServerWithClock(t, clock)
	tok := register(t, ts, "ab", 0)
	resp, out := postCatch(t, ts, tok)
	var got catchBody
	_ = json.Unmarshal(out, &got)
	if resp.StatusCode != 201 || got.LuckyMinute != "11:11" || got.Score != 100 {
		t.Fatalf("%d %s", resp.StatusCode, out)
	}
}

func TestCreateCatchUsesPlayerTimezone(t *testing.T) {
	// 12:34 UTC je v UTC+1 už 13:34 (bez vzoru)
	clock := &testClock{t: time.Date(2026, 12, 19, 12, 34, 30, 0, time.UTC)}
	ts := newTestServerWithClock(t, clock)
	tokCET := register(t, ts, "ab", 60)
	tokUTC := register(t, ts, "cd", 0)
	if resp, out := postCatch(t, ts, tokCET); resp.StatusCode != 422 {
		t.Fatalf("CET: %d %s", resp.StatusCode, out)
	}
	if resp, out := postCatch(t, ts, tokUTC); resp.StatusCode != 201 {
		t.Fatalf("UTC: %d %s", resp.StatusCode, out)
	}
}

func TestCreateCatchRateLimit(t *testing.T) {
	clock := &testClock{t: t1111}
	ts := newTestServerWithClock(t, clock)
	tok := register(t, ts, "ab", 0)
	tok2 := register(t, ts, "cd", 0)
	// 1× zachyceno, dalších 9× duplicita (409 není chyba, takže cooldown nespustí)
	if resp, out := postCatch(t, ts, tok); resp.StatusCode != 201 {
		t.Fatalf("first: %d %s", resp.StatusCode, out)
	}
	for i := 1; i < 10; i++ {
		if resp, out := postCatch(t, ts, tok); resp.StatusCode != 409 {
			t.Fatalf("#%d: %d %s", i, resp.StatusCode, out)
		}
	}
	resp, out := postCatch(t, ts, tok)
	var limited struct {
		Code          string
		RetryAfterSec int
	}
	_ = json.Unmarshal(out, &limited)
	if resp.StatusCode != 429 || limited.Code != "rate_limited" || limited.RetryAfterSec != 60 {
		t.Fatalf("11th: %d %s", resp.StatusCode, out)
	}
	// limit je per token
	if resp, _ := postCatch(t, ts, tok2); resp.StatusCode != 201 {
		t.Fatalf("other token: %d", resp.StatusCode)
	}
	clock.t = clock.t.Add(5 * time.Second)
	if resp, _ := postCatch(t, ts, tok); resp.StatusCode != 429 {
		t.Fatalf("still within window: %d", resp.StatusCode)
	}
	clock.t = clock.t.Add(61 * time.Second)
	// 11:12:06 je už jiná šťastná minuta (triple), takže klepnutí projde
	if resp, out := postCatch(t, ts, tok); resp.StatusCode != 201 {
		t.Fatalf("after window: %d %s", resp.StatusCode, out)
	}
}

func TestMissesAreFreeThenPenalizedWithCooldown(t *testing.T) {
	clock := &testClock{t: time.Date(2026, 12, 19, 13, 37, 30, 0, time.UTC)}
	ts := newTestServerWithClock(t, clock)
	tok := register(t, ts, "ab", 0)

	miss := func() (int, missBody) {
		resp, out := postCatch(t, ts, tok)
		var m missBody
		_ = json.Unmarshal(out, &m)
		if resp.StatusCode == 422 && m.Code != "not_lucky_minute" {
			t.Fatalf("code %q", m.Code)
		}
		return resp.StatusCode, m
	}
	for i, wantLeft := range []int{2, 1, 0} {
		if st, m := miss(); st != 422 || m.Penalty != 0 || m.RetryAfterSec != 0 || m.FreeMissesLeft != wantLeft {
			t.Fatalf("free miss #%d: %d %+v", i+1, st, m)
		}
	}
	// 4. chyba: −5 b. a cooldown 1 min
	if st, m := miss(); st != 422 || m.Penalty != 5 || m.RetryAfterSec != 60 || m.FreeMissesLeft != 0 {
		t.Fatalf("4th miss: %d %+v", st, m)
	}
	// během cooldownu je každé klepnutí odmítnuto a nepočítá se jako další chyba
	clock.t = clock.t.Add(20 * time.Second)
	resp, out := postCatch(t, ts, tok)
	var cd struct {
		Code          string
		RetryAfterSec int
	}
	_ = json.Unmarshal(out, &cd)
	if resp.StatusCode != 429 || cd.Code != "cooldown" || cd.RetryAfterSec != 40 {
		t.Fatalf("during cooldown: %d %s", resp.StatusCode, out)
	}
	// po cooldownu další chyba: cooldown 2 min
	clock.t = clock.t.Add(41 * time.Second)
	if st, m := miss(); st != 422 || m.Penalty != 5 || m.RetryAfterSec != 120 {
		t.Fatalf("5th miss: %d %+v", st, m)
	}
}

func TestCooldownCostsTheLuckyMinute(t *testing.T) {
	// tři chyby zdarma a čtvrtá v 14:59:30 → cooldown do 15:00:30; 15:00 je šťastná (round, 20 b.)
	clock := &testClock{t: time.Date(2026, 12, 19, 14, 59, 10, 0, time.UTC)}
	ts := newTestServerWithClock(t, clock)
	tok := register(t, ts, "ab", 0)
	for _, sec := range []int{10, 15, 20, 30} {
		clock.t = time.Date(2026, 12, 19, 14, 59, sec, 0, time.UTC)
		if resp, out := postCatch(t, ts, tok); resp.StatusCode != 422 {
			t.Fatalf("miss at :%d: %d %s", sec, resp.StatusCode, out)
		}
	}
	clock.t = time.Date(2026, 12, 19, 15, 0, 10, 0, time.UTC)
	if resp, out := postCatch(t, ts, tok); resp.StatusCode != 429 || errCode(out) != "cooldown" {
		t.Fatalf("locked out of 15:00: %d %s", resp.StatusCode, out)
	}
	// cooldown skončil v 15:00:30, šťastná minuta ještě trvá
	clock.t = time.Date(2026, 12, 19, 15, 0, 31, 0, time.UTC)
	resp, out := postCatch(t, ts, tok)
	var got catchBody
	_ = json.Unmarshal(out, &got)
	if resp.StatusCode != 201 || got.LuckyMinute != "15:00" || got.Score != 20 {
		t.Fatalf("after cooldown: %d %s", resp.StatusCode, out)
	}
}

func TestMissesResetNextLocalDay(t *testing.T) {
	clock := &testClock{t: time.Date(2026, 12, 19, 13, 37, 0, 0, time.UTC)}
	ts := newTestServerWithClock(t, clock)
	tok := register(t, ts, "ab", 0)
	for i := 0; i < 4; i++ { // 4. chyba spustí cooldown na 1 min
		postCatch(t, ts, tok)
	}
	// druhý den platí nové počítadlo i bez cooldownu: šťastná minuta projde
	clock.t = time.Date(2026, 12, 20, 11, 11, 0, 0, time.UTC)
	if resp, out := postCatch(t, ts, tok); resp.StatusCode != 201 {
		t.Fatalf("next day: %d %s", resp.StatusCode, out)
	}
	clock.t = time.Date(2026, 12, 20, 13, 37, 0, 0, time.UTC)
	resp, out := postCatch(t, ts, tok)
	var m missBody
	_ = json.Unmarshal(out, &m)
	if resp.StatusCode != 422 || m.Penalty != 0 || m.FreeMissesLeft != 2 {
		t.Fatalf("first miss of the new day is free: %d %s", resp.StatusCode, out)
	}
}

func TestPenaltiesLowerLeaderboardScore(t *testing.T) {
	clock := &testClock{t: t1111}
	ts := newTestServerWithClock(t, clock)
	tok := register(t, ts, "ab", 0)
	if resp, out := postCatch(t, ts, tok); resp.StatusCode != 201 { // 100 b.
		t.Fatalf("catch: %d %s", resp.StatusCode, out)
	}
	// pět chyb v 13:37 (každá po skončení cooldownu): zdarma 3, pak 2× −5
	clock.t = time.Date(2026, 12, 19, 13, 37, 0, 0, time.UTC)
	for i := 0; i < 5; i++ {
		if resp, out := postCatch(t, ts, tok); resp.StatusCode != 422 {
			t.Fatalf("miss #%d: %d %s", i+1, resp.StatusCode, out)
		}
		clock.t = clock.t.Add(3 * time.Minute) // přeskočí cooldown; 13:40, 13:43, … nemají vzor
	}
	_, items, out := getLB(t, ts.URL, tok, "")
	if len(items) != 1 || items[0].Score != 90 || items[0].Catches != 1 {
		t.Fatalf("leaderboard: %s", out)
	}
}

func TestRateLimiter(t *testing.T) {
	l := newRateLimiter(2, time.Minute)
	now := t1111
	for i := 0; i < 2; i++ {
		if !l.allow(1, now) {
			t.Fatalf("request %d within limit of 2 was denied", i+1)
		}
	}
	if l.allow(1, now) {
		t.Fatal("third request must exceed limit of 2")
	}
	if !l.allow(2, now) {
		t.Fatal("separate key")
	}
	if !l.allow(1, now.Add(time.Minute+time.Second)) {
		t.Fatal("window expired")
	}
}

func tzPut(t *testing.T, ts *httptest.Server, token, zone string) (*nethttp.Response, []byte) {
	t.Helper()
	return call(t, "PUT", ts.URL+"/v1/players/me/timezone", token, map[string]any{"timeZone": zone})
}

func TestSetTimeZoneAuthAndValidation(t *testing.T) {
	ts := newTestServer(t)
	tok := register(t, ts, "ab", 0)
	if resp, out := tzPut(t, ts, "", "Europe/Prague"); resp.StatusCode != 401 || errCode(out) != "unauthorized" {
		t.Fatalf("no token: %d %s", resp.StatusCode, out)
	}
	for _, bad := range []string{"Nowhere/Land", "Local", "", "../x"} {
		if resp, out := tzPut(t, ts, tok, bad); resp.StatusCode != 400 || errCode(out) != "invalid_request" {
			t.Errorf("zone %q: %d %s", bad, resp.StatusCode, out)
		}
	}
	if resp, out := tzPut(t, ts, tok, "Europe/Prague"); resp.StatusCode != 204 {
		t.Fatalf("valid zone: %d %s", resp.StatusCode, out)
	}
}

func TestSetTimeZoneLimitedToOncePerDay(t *testing.T) {
	clock := &testClock{t: t1111}
	ts := newTestServerWithClock(t, clock)
	tok := register(t, ts, "ab", 0)

	if resp, out := tzPut(t, ts, tok, "Europe/Prague"); resp.StatusCode != 204 {
		t.Fatalf("first: %d %s", resp.StatusCode, out)
	}
	// stejná zóna je no-op a limit nespotřebuje
	if resp, out := tzPut(t, ts, tok, "Europe/Prague"); resp.StatusCode != 204 {
		t.Fatalf("same zone: %d %s", resp.StatusCode, out)
	}
	// jiná zóna hned po změně: 429
	clock.t = t1111.Add(time.Hour)
	if resp, out := tzPut(t, ts, tok, "America/New_York"); resp.StatusCode != 429 || errCode(out) != "rate_limited" {
		t.Fatalf("too soon: %d %s", resp.StatusCode, out)
	}
	// po 24 h projde
	clock.t = t1111.Add(24*time.Hour + time.Second)
	if resp, out := tzPut(t, ts, tok, "America/New_York"); resp.StatusCode != 204 {
		t.Fatalf("after 24h: %d %s", resp.StatusCode, out)
	}
}

func TestCatchUsesIANAZoneAcrossDST(t *testing.T) {
	// 28. 3. 2027 10:34:30 UTC = 12:34 v Praze (letní čas, UTC+2).
	clock := &testClock{t: time.Date(2027, 3, 28, 10, 34, 30, 0, time.UTC)}
	ts := newTestServerWithClock(t, clock)
	// registrace se zimním offsetem +60: místně by bylo 11:34 (bez vzoru)
	tok := register(t, ts, "ab", 60)
	if resp, out := postCatch(t, ts, tok); resp.StatusCode != 422 || errCode(out) != "not_lucky_minute" {
		t.Fatalf("stale offset must not match: %d %s", resp.StatusCode, out)
	}
	if resp, out := tzPut(t, ts, tok, "Europe/Prague"); resp.StatusCode != 204 {
		t.Fatalf("set zone: %d %s", resp.StatusCode, out)
	}
	resp, out := postCatch(t, ts, tok)
	if resp.StatusCode != 201 {
		t.Fatalf("after zone set: %d %s", resp.StatusCode, out)
	}
	if !strings.Contains(string(out), `"localDate":"2027-03-28"`) || !strings.Contains(string(out), `"luckyMinute":"12:34"`) {
		t.Fatalf("body: %s", out)
	}
}

func TestZoneAtRegistrationCountsTowardLimit(t *testing.T) {
	ts := newTestServer(t)
	resp, out := post(t, ts.URL+"/v1/players", map[string]any{
		"deviceHash": strings.Repeat("ab", 32), "nickname": "tester", "tzOffset": 60, "timeZone": "Europe/Prague",
	})
	if resp.StatusCode != 201 {
		t.Fatalf("register: %d %s", resp.StatusCode, out)
	}
	var r struct{ Token string }
	_ = json.Unmarshal(out, &r)
	if resp, out := tzPut(t, ts, r.Token, "Europe/Prague"); resp.StatusCode != 204 {
		t.Fatalf("same zone: %d %s", resp.StatusCode, out)
	}
	if resp, out := tzPut(t, ts, r.Token, "Asia/Tokyo"); resp.StatusCode != 429 {
		t.Fatalf("other zone right after registration: %d %s", resp.StatusCode, out)
	}
}

type recordingNotifier struct{ got chan notify.Catch }

func (r recordingNotifier) Notify(c notify.Catch) { r.got <- c }

func TestSuccessfulCatchIsAnnounced(t *testing.T) {
	st, err := store.Open(context.Background(), filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	rec := recordingNotifier{got: make(chan notify.Catch, 4)}
	clock := &testClock{t: t1111}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	ts := httptest.NewServer(NewServer(st, clock, log, "https://example.test").WithNotifier(rec).Handler())
	t.Cleanup(ts.Close)

	tok, share := registerFull(t, ts.URL, "aa", "Alice")

	// chyba ani duplicita se neoznamují
	clock.t = time.Date(2026, 12, 19, 10, 3, 30, 0, time.UTC)
	postCatch(t, ts, tok)
	if len(rec.got) != 0 {
		t.Fatal("miss must not be announced")
	}

	clock.t = t1111
	if resp, out := postCatch(t, ts, tok); resp.StatusCode != 201 {
		t.Fatalf("%d %s", resp.StatusCode, out)
	}
	select {
	case c := <-rec.got:
		if c.Nickname != "Alice" || c.Minute != "11:11" || c.Score != 100 ||
			c.PatternLabel != "Samé stejné číslice" || c.PageURL != "https://example.test/p/"+share {
			t.Fatalf("event = %+v", c)
		}
	default:
		t.Fatal("no announcement")
	}
	clock.t = t1111.Add(20 * time.Second)
	if resp, _ := postCatch(t, ts, tok); resp.StatusCode != 409 {
		t.Fatalf("duplicate status %d", resp.StatusCode)
	}
	if len(rec.got) != 0 {
		t.Fatal("duplicate must not be announced")
	}
}

func TestCatchWithoutNotifierStillWorks(t *testing.T) {
	ts := newTestServer(t)
	tok, _ := registerFull(t, ts.URL, "aa", "Alice")
	if resp, out := postCatch(t, ts, tok); resp.StatusCode != 201 {
		t.Fatalf("%d %s", resp.StatusCode, out)
	}
}
