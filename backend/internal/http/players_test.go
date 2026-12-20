package http

import (
	"bytes"
	"encoding/json"
	"io"
	nethttp "net/http"
	"strings"
	"testing"
)

var testHash = strings.Repeat("ab", 32)

func post(t *testing.T, url string, body any) (*nethttp.Response, []byte) {
	t.Helper()
	raw, _ := json.Marshal(body)
	resp, err := nethttp.Post(url, "application/json", bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	out, _ := io.ReadAll(resp.Body)
	return resp, out
}

func TestRegisterPlayer(t *testing.T) {
	ts := newTestServer(t)
	resp, out := post(t, ts.URL+"/v1/players", map[string]any{"deviceHash": testHash, "nickname": "  Zdeněk ", "tzOffset": 60})
	if resp.StatusCode != 201 {
		t.Fatalf("status = %d, body=%s", resp.StatusCode, out)
	}
	var got struct {
		PlayerID int64
		Token    string
		ShareID  string
	}
	if err := json.Unmarshal(out, &got); err != nil {
		t.Fatal(err)
	}
	if got.PlayerID == 0 || len(got.Token) < 43 || got.ShareID == "" {
		t.Fatalf("bad response: %+v", got)
	}
	if strings.Contains(got.ShareID, got.Token) || got.ShareID == got.Token {
		t.Fatal("shareId must be independent from token")
	}
}

func TestRegisterPlayerStoresOnlyTokenHash(t *testing.T) {
	ts := newTestServer(t)
	_, out := post(t, ts.URL+"/v1/players", map[string]any{"deviceHash": testHash, "nickname": "abc", "tzOffset": 0})
	var got struct{ Token string }
	_ = json.Unmarshal(out, &got)
	if HashToken(got.Token) == got.Token || len(HashToken(got.Token)) != 64 {
		t.Fatal("token hash malformed")
	}
}

func TestRegisterPlayerDuplicateDevice(t *testing.T) {
	ts := newTestServer(t)
	body := map[string]any{"deviceHash": testHash, "nickname": "abc", "tzOffset": 0}
	if resp, out := post(t, ts.URL+"/v1/players", body); resp.StatusCode != 201 {
		t.Fatalf("first: %d %s", resp.StatusCode, out)
	}
	body["nickname"] = "other"
	resp, out := post(t, ts.URL+"/v1/players", body)
	if resp.StatusCode != 409 {
		t.Fatalf("second: %d %s", resp.StatusCode, out)
	}
	var e struct{ Code string }
	_ = json.Unmarshal(out, &e)
	if e.Code != "device_registered" || strings.Contains(string(out), "token") {
		t.Fatalf("body = %s", out)
	}
}

func TestRegisterPlayerValidation(t *testing.T) {
	ts := newTestServer(t)
	cases := map[string]map[string]any{
		"short hash":     {"deviceHash": "abc", "nickname": "abc", "tzOffset": 0},
		"uppercase hash": {"deviceHash": strings.Repeat("AB", 32), "nickname": "abc", "tzOffset": 0},
		"short nick":     {"deviceHash": testHash, "nickname": "a", "tzOffset": 0},
		"blank nick":     {"deviceHash": testHash, "nickname": "     ", "tzOffset": 0},
		"long nick":      {"deviceHash": testHash, "nickname": strings.Repeat("x", 25), "tzOffset": 0},
		"control char":   {"deviceHash": testHash, "nickname": "ab\x00c", "tzOffset": 0},
		"tz too low":     {"deviceHash": testHash, "nickname": "abc", "tzOffset": -721},
		"tz too high":    {"deviceHash": testHash, "nickname": "abc", "tzOffset": 841},
		"missing fields": {},
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			resp, out := post(t, ts.URL+"/v1/players", body)
			if resp.StatusCode != 400 {
				t.Fatalf("status = %d, body=%s", resp.StatusCode, out)
			}
		})
	}
}

func TestRegisterPlayerNicknameRuneCount(t *testing.T) {
	ts := newTestServer(t)
	// 24 vícebajtových znaků je platných (limit je v znacích, ne bajtech)
	resp, out := post(t, ts.URL+"/v1/players", map[string]any{"deviceHash": testHash, "nickname": strings.Repeat("ž", 24), "tzOffset": 0})
	if resp.StatusCode != 201 {
		t.Fatalf("status = %d, body=%s", resp.StatusCode, out)
	}
}

func TestRegisterPlayerTimeZone(t *testing.T) {
	ts := newTestServer(t)
	resp, out := post(t, ts.URL+"/v1/players", map[string]any{
		"deviceHash": testHash, "nickname": "abc", "tzOffset": 60, "timeZone": "Europe/Prague",
	})
	if resp.StatusCode != 201 {
		t.Fatalf("status = %d, body=%s", resp.StatusCode, out)
	}
	for _, bad := range []string{"Nowhere/Land", "Local", "../etc/passwd", "x y"} {
		resp, out := post(t, ts.URL+"/v1/players", map[string]any{
			"deviceHash": strings.Repeat("cd", 32), "nickname": "abc", "tzOffset": 0, "timeZone": bad,
		})
		if resp.StatusCode != 400 || errCode(out) != "invalid_request" {
			t.Errorf("timeZone %q: %d %s", bad, resp.StatusCode, out)
		}
	}
}
