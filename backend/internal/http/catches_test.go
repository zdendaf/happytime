package http

import (
	"bytes"
	"encoding/json"
	"io"
	nethttp "net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

var t1111 = time.Date(2026, 12, 19, 11, 11, 0, 0, time.UTC)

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
		{"GET", "/v1/lucky-minutes", ""},
		{"GET", "/v1/lucky-minutes", "bogus"},
		{"GET", "/v1/leaderboard", ""},
	} {
		resp, out := call(t, tc.method, ts.URL+tc.path, tc.token, map[string]any{"luckyMinute": "11:11"})
		if resp.StatusCode != 401 || errCode(out) != "unauthorized" {
			t.Errorf("%s %s token=%q: %d %s", tc.method, tc.path, tc.token, resp.StatusCode, out)
		}
	}
	// jiné schéma než Bearer
	req, _ := nethttp.NewRequest("GET", ts.URL+"/v1/lucky-minutes", nil)
	req.Header.Set("Authorization", "Basic abc")
	resp, _ := nethttp.DefaultClient.Do(req)
	resp.Body.Close()
	if resp.StatusCode != 401 {
		t.Errorf("basic scheme: %d", resp.StatusCode)
	}
}

func TestListLuckyMinutes(t *testing.T) {
	ts := newTestServer(t)
	tok := register(t, ts, "ab", 0)
	resp, out := call(t, "GET", ts.URL+"/v1/lucky-minutes", tok, nil)
	if resp.StatusCode != 200 {
		t.Fatalf("%d %s", resp.StatusCode, out)
	}
	var got struct {
		Items []struct{ Minute, Pattern string }
	}
	_ = json.Unmarshal(out, &got)
	if len(got.Items) == 0 || got.Items[0].Minute == "" || got.Items[0].Pattern == "" {
		t.Fatalf("body = %s", out)
	}
}

func TestCreateCatch(t *testing.T) {
	ts := newTestServer(t)
	tok := register(t, ts, "ab", 0)
	resp, out := call(t, "POST", ts.URL+"/v1/catches", tok, map[string]any{"luckyMinute": "11:11", "usageMinutes": 3})
	if resp.StatusCode != 201 {
		t.Fatalf("%d %s", resp.StatusCode, out)
	}
	var got struct {
		Score        int
		LuckyMinute  string
		LocalDate    string
		ReceivedAtMs int64
	}
	_ = json.Unmarshal(out, &got)
	if got.Score != 200 || got.LuckyMinute != "11:11" || got.LocalDate != "2026-12-19" || got.ReceivedAtMs != t1111.UnixMilli() {
		t.Fatalf("got %+v", got)
	}
}

func TestCreateCatchScoreVariants(t *testing.T) {
	ts := newTestServer(t)
	for i, tc := range []struct {
		body any
		want int
	}{
		{map[string]any{"luckyMinute": "11:11"}, 100},                      // bez usage
		{map[string]any{"luckyMinute": "11:11", "usageMinutes": nil}, 100}, // null usage
		{map[string]any{"luckyMinute": "11:11", "usageMinutes": 500}, 50},  // omezeno na 60 → ×0.5
		{map[string]any{"luckyMinute": "11:11", "usageMinutes": 20}, 100},  // ×1.0
		{map[string]any{"luckyMinute": "11:11", "usageMinutes": 10}, 150},  // ×1.5
	} {
		tok := register(t, ts, string(rune('a'+i))+"b", 0)
		resp, out := call(t, "POST", ts.URL+"/v1/catches", tok, tc.body)
		var got struct{ Score int }
		_ = json.Unmarshal(out, &got)
		if resp.StatusCode != 201 || got.Score != tc.want {
			t.Errorf("%v: %d %s, want score %d", tc.body, resp.StatusCode, out, tc.want)
		}
	}
}

func TestCreateCatchDuplicate(t *testing.T) {
	ts := newTestServer(t)
	tok := register(t, ts, "ab", 0)
	body := map[string]any{"luckyMinute": "11:11"}
	if resp, out := call(t, "POST", ts.URL+"/v1/catches", tok, body); resp.StatusCode != 201 {
		t.Fatalf("first: %d %s", resp.StatusCode, out)
	}
	resp, out := call(t, "POST", ts.URL+"/v1/catches", tok, body)
	if resp.StatusCode != 409 || errCode(out) != "already_caught" {
		t.Fatalf("second: %d %s", resp.StatusCode, out)
	}
	// jiný hráč může stejnou minutu zachytit
	tok2 := register(t, ts, "cd", 0)
	if resp, out := call(t, "POST", ts.URL+"/v1/catches", tok2, body); resp.StatusCode != 201 {
		t.Fatalf("other player: %d %s", resp.StatusCode, out)
	}
}

func TestCreateCatchSameMinuteNextDay(t *testing.T) {
	clock := &testClock{t: t1111}
	ts := newTestServerWithClock(t, clock)
	tok := register(t, ts, "ab", 0)
	body := map[string]any{"luckyMinute": "11:11"}
	call(t, "POST", ts.URL+"/v1/catches", tok, body)
	clock.t = t1111.AddDate(0, 0, 1)
	if resp, out := call(t, "POST", ts.URL+"/v1/catches", tok, body); resp.StatusCode != 201 {
		t.Fatalf("next day: %d %s", resp.StatusCode, out)
	}
}

func TestCreateCatchOutsideWindow(t *testing.T) {
	clock := &testClock{t: t1111}
	ts := newTestServerWithClock(t, clock)
	tok := register(t, ts, "ab", 0)
	body := map[string]any{"luckyMinute": "11:11"}

	clock.t = t1111.Add(-time.Millisecond)
	if resp, out := call(t, "POST", ts.URL+"/v1/catches", tok, body); resp.StatusCode != 422 || errCode(out) != "outside_window" {
		t.Fatalf("early: %d %s", resp.StatusCode, out)
	}
	clock.t = t1111.Add(65 * time.Second)
	if resp, out := call(t, "POST", ts.URL+"/v1/catches", tok, body); resp.StatusCode != 422 {
		t.Fatalf("late: %d %s", resp.StatusCode, out)
	}
	clock.t = t1111.Add(64 * time.Second) // v toleranci
	if resp, out := call(t, "POST", ts.URL+"/v1/catches", tok, body); resp.StatusCode != 201 {
		t.Fatalf("tolerance: %d %s", resp.StatusCode, out)
	}
	// neúspěšný pokus nespotřebuje zachycení
}

func TestCreateCatchUsesPlayerTimezone(t *testing.T) {
	// 10:11 UTC = 11:11 v UTC+1
	clock := &testClock{t: time.Date(2026, 12, 19, 10, 11, 30, 0, time.UTC)}
	ts := newTestServerWithClock(t, clock)
	tokCET := register(t, ts, "ab", 60)
	tokUTC := register(t, ts, "cd", 0)
	body := map[string]any{"luckyMinute": "11:11"}
	if resp, out := call(t, "POST", ts.URL+"/v1/catches", tokCET, body); resp.StatusCode != 201 {
		t.Fatalf("CET: %d %s", resp.StatusCode, out)
	}
	if resp, out := call(t, "POST", ts.URL+"/v1/catches", tokUTC, body); resp.StatusCode != 422 {
		t.Fatalf("UTC: %d %s", resp.StatusCode, out)
	}
}

func TestCreateCatchInvalid(t *testing.T) {
	ts := newTestServer(t)
	tok := register(t, ts, "ab", 0)
	for name, body := range map[string]any{
		"unknown minute": map[string]any{"luckyMinute": "13:37"},
		"missing minute": map[string]any{},
		"negative usage": map[string]any{"luckyMinute": "11:11", "usageMinutes": -1},
	} {
		resp, out := call(t, "POST", ts.URL+"/v1/catches", tok, body)
		if resp.StatusCode != 400 || errCode(out) != "invalid_request" {
			t.Errorf("%s: %d %s", name, resp.StatusCode, out)
		}
	}
	resp, out := call(t, "POST", ts.URL+"/v1/catches", tok, nil)
	if resp.StatusCode != 400 {
		t.Errorf("empty body: %d %s", resp.StatusCode, out)
	}
}

func TestCreateCatchRateLimit(t *testing.T) {
	clock := &testClock{t: t1111}
	ts := newTestServerWithClock(t, clock)
	tok := register(t, ts, "ab", 0)
	tok2 := register(t, ts, "cd", 0)
	bad := map[string]any{"luckyMinute": "13:37"}
	for i := 0; i < 10; i++ {
		if resp, out := call(t, "POST", ts.URL+"/v1/catches", tok, bad); resp.StatusCode != 400 {
			t.Fatalf("#%d: %d %s", i, resp.StatusCode, out)
		}
	}
	resp, out := call(t, "POST", ts.URL+"/v1/catches", tok, bad)
	if resp.StatusCode != 429 || errCode(out) != "rate_limited" {
		t.Fatalf("11th: %d %s", resp.StatusCode, out)
	}
	// limit je per token
	if resp, _ := call(t, "POST", ts.URL+"/v1/catches", tok2, bad); resp.StatusCode != 400 {
		t.Fatalf("other token: %d", resp.StatusCode)
	}
	clock.t = clock.t.Add(61 * time.Second)
	if resp, _ := call(t, "POST", ts.URL+"/v1/catches", tok, bad); resp.StatusCode != 400 {
		t.Fatalf("after window: %d", resp.StatusCode)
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
	// 28. 3. 2027 09:11:30 UTC = 11:11 v Praze (letní čas, UTC+2).
	clock := &testClock{t: time.Date(2027, 3, 28, 9, 11, 30, 0, time.UTC)}
	ts := newTestServerWithClock(t, clock)
	// registrace se zimním offsetem +60: bez zóny by klepnutí neprošlo
	tok := register(t, ts, "ab", 60)
	body := map[string]any{"luckyMinute": "11:11"}
	if resp, out := call(t, "POST", ts.URL+"/v1/catches", tok, body); resp.StatusCode != 422 || errCode(out) != "outside_window" {
		t.Fatalf("stale offset must not match: %d %s", resp.StatusCode, out)
	}
	if resp, out := tzPut(t, ts, tok, "Europe/Prague"); resp.StatusCode != 204 {
		t.Fatalf("set zone: %d %s", resp.StatusCode, out)
	}
	resp, out := call(t, "POST", ts.URL+"/v1/catches", tok, body)
	if resp.StatusCode != 201 {
		t.Fatalf("after zone set: %d %s", resp.StatusCode, out)
	}
	if !strings.Contains(string(out), `"localDate":"2027-03-28"`) {
		t.Fatalf("localDate: %s", out)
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
