package http

import (
	"encoding/json"
	"io"
	nethttp "net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func authedPost(t *testing.T, ts *httptest.Server, path, tok string, body any) (*nethttp.Response, []byte) {
	t.Helper()
	b, _ := json.Marshal(body)
	req, _ := nethttp.NewRequest("POST", ts.URL+path, strings.NewReader(string(b)))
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
	return resp, out
}

func linkCode(t *testing.T, ts *httptest.Server, tok string) string {
	t.Helper()
	resp, out := authedPost(t, ts, "/v1/players/me/link-code", tok, nil)
	if resp.StatusCode != 201 {
		t.Fatalf("link-code: %d %s", resp.StatusCode, out)
	}
	var r struct {
		Code         string
		ExpiresInSec int
	}
	_ = json.Unmarshal(out, &r)
	if len(r.Code) != 6 || r.ExpiresInSec != 300 {
		t.Fatalf("code = %+v", r)
	}
	return r.Code
}

func linkBody(code, hex string) map[string]any {
	return map[string]any{"code": code, "deviceHash": strings.Repeat(hex, 32), "tzOffset": 0, "timeZone": "UTC"}
}

func TestLinkDeviceTransfersAccount(t *testing.T) {
	clock := &testClock{t: t1111}
	ts := newTestServerWithClock(t, clock)
	oldTok, share := registerFull(t, ts.URL, "aa", "Alice")
	postCatch(t, ts, oldTok) // 11:11, 100 b.

	code := linkCode(t, ts, oldTok)
	resp, out := authedPost(t, ts, "/v1/players/link", "", linkBody(code, "bb"))
	if resp.StatusCode != 201 {
		t.Fatalf("link: %d %s", resp.StatusCode, out)
	}
	var lr struct {
		PlayerId int64
		Token    string
		ShareId  string
		Nickname string
	}
	_ = json.Unmarshal(out, &lr)
	if lr.ShareId != share || lr.Nickname != "Alice" || lr.Token == "" || lr.Token == oldTok {
		t.Fatalf("result = %+v", lr)
	}

	// starý token je mrtvý, nový funguje a vidí stejný účet
	if resp, _ := postCatch(t, ts, oldTok); resp.StatusCode != 401 {
		t.Fatalf("old token status %d", resp.StatusCode)
	}
	if resp, out := postCatch(t, ts, lr.Token); resp.StatusCode != 409 { // 11:11 už má
		t.Fatalf("new token: %d %s", resp.StatusCode, out)
	}
	if _, body := get(t, ts.URL+"/p/"+share); !strings.Contains(body, "100 b.") {
		t.Errorf("history/score must survive the transfer: %s", body)
	}

	// kód je jednorázový
	if resp, out := authedPost(t, ts, "/v1/players/link", "", linkBody(code, "cc")); resp.StatusCode != 400 || !strings.Contains(string(out), "invalid_code") {
		t.Fatalf("reuse: %d %s", resp.StatusCode, out)
	}
	// po přenosu může staré zařízení (uvolněný device hash) založit nový účet
	if resp, _ := post(t, ts.URL+"/v1/players", map[string]any{"deviceHash": strings.Repeat("aa", 32), "nickname": "Nova", "tzOffset": 0}); resp.StatusCode != 201 {
		t.Fatalf("old device register: %d", resp.StatusCode)
	}
}

func TestLinkCodeExpiresAndIsReplaced(t *testing.T) {
	clock := &testClock{t: t1111}
	ts := newTestServerWithClock(t, clock)
	tok, _ := registerFull(t, ts.URL, "aa", "Alice")

	first := linkCode(t, ts, tok)
	second := linkCode(t, ts, tok) // nový kód ruší předchozí
	if first != second {
		if resp, _ := authedPost(t, ts, "/v1/players/link", "", linkBody(first, "bb")); resp.StatusCode != 400 {
			t.Fatalf("replaced code still valid: %d", resp.StatusCode)
		}
	}
	clock.t = clock.t.Add(5*time.Minute + time.Second)
	if resp, out := authedPost(t, ts, "/v1/players/link", "", linkBody(second, "bb")); resp.StatusCode != 400 || !strings.Contains(string(out), "invalid_code") {
		t.Fatalf("expired: %d %s", resp.StatusCode, out)
	}
}

func TestLinkRejectsDeviceWithAccount(t *testing.T) {
	ts := newTestServer(t)
	tok, _ := registerFull(t, ts.URL, "aa", "Alice")
	registerFull(t, ts.URL, "bb", "Bob") // nové zařízení už má účet
	code := linkCode(t, ts, tok)

	resp, out := authedPost(t, ts, "/v1/players/link", "", linkBody(code, "bb"))
	if resp.StatusCode != 409 || !strings.Contains(string(out), "device_registered") {
		t.Fatalf("%d %s", resp.StatusCode, out)
	}
	// kód zůstal platný a dá se použít na čistém zařízení
	if resp, out := authedPost(t, ts, "/v1/players/link", "", linkBody(code, "cc")); resp.StatusCode != 201 {
		t.Fatalf("code should survive: %d %s", resp.StatusCode, out)
	}
}

func TestLinkValidationAndAuth(t *testing.T) {
	ts := newTestServer(t)
	if resp, _ := authedPost(t, ts, "/v1/players/me/link-code", "", nil); resp.StatusCode != 401 {
		t.Fatalf("link-code needs auth: %d", resp.StatusCode)
	}
	for name, b := range map[string]map[string]any{
		"short code": linkBody("12345", "bb"),
		"letters":    linkBody("12345a", "bb"),
		"bad hash":   {"code": "123456", "deviceHash": "zz", "tzOffset": 0},
		"bad tz":     {"code": "123456", "deviceHash": strings.Repeat("bb", 32), "tzOffset": 0, "timeZone": "Nope/Nope"},
	} {
		if resp, out := authedPost(t, ts, "/v1/players/link", "", b); resp.StatusCode != 400 || !strings.Contains(string(out), "invalid_request") {
			t.Errorf("%s: %d %s", name, resp.StatusCode, out)
		}
	}
}

func TestLinkBruteForceIsLimited(t *testing.T) {
	ts := newTestServer(t)
	tok, _ := registerFull(t, ts.URL, "aa", "Alice")
	good := linkCode(t, ts, tok)
	wrong := "000000"
	if good == wrong {
		wrong = "000001"
	}
	for i := 0; i < linkFailPerClient; i++ {
		if resp, _ := authedPost(t, ts, "/v1/players/link", "", linkBody(wrong, "bb")); resp.StatusCode != 400 {
			t.Fatalf("attempt %d: %d", i, resp.StatusCode)
		}
	}
	// další pokus (i se správným kódem) je zablokován, dokud okno neprojde
	resp, out := authedPost(t, ts, "/v1/players/link", "", linkBody(good, "bb"))
	if resp.StatusCode != 429 || !strings.Contains(string(out), "retryAfterSec") {
		t.Fatalf("expected 429, got %d %s", resp.StatusCode, out)
	}
}

func TestLinkCodeRequestsAreRateLimited(t *testing.T) {
	ts := newTestServer(t)
	tok, _ := registerFull(t, ts.URL, "aa", "Alice")
	for i := 0; i < linkCodeRequests; i++ {
		linkCode(t, ts, tok)
	}
	if resp, _ := authedPost(t, ts, "/v1/players/me/link-code", tok, nil); resp.StatusCode != 429 {
		t.Fatalf("status %d", resp.StatusCode)
	}
}

func TestClientIPUsesTrustedProxyHop(t *testing.T) {
	r := httptest.NewRequest("GET", "/", nil)
	r.RemoteAddr = "10.0.0.1:5555"
	if got := clientIP(r); got != "10.0.0.1" {
		t.Errorf("remote: %q", got)
	}
	r.Header.Set("X-Forwarded-For", "6.6.6.6, 203.0.113.7")
	if got := clientIP(r); got != "203.0.113.7" {
		t.Errorf("xff: %q (the attacker-controlled first hop must be ignored)", got)
	}
	r.Header.Set("X-Forwarded-For", "garbage")
	if got := clientIP(r); got != "10.0.0.1" {
		t.Errorf("bad xff: %q", got)
	}
}
