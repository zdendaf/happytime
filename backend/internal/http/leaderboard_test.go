package http

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"
)

type lbEntry struct {
	Rank     int
	Nickname string
	ShareID  string
	Score    int
	Catches  int
}

func getLB(t *testing.T, base, token, query string) (int, []lbEntry, []byte) {
	t.Helper()
	resp, out := call(t, "GET", base+"/v1/leaderboard"+query, token, nil)
	var body struct {
		Period string
		Items  []lbEntry
	}
	_ = json.Unmarshal(out, &body)
	return resp.StatusCode, body.Items, out
}

func registerNamed(t *testing.T, base, id, nick string) string {
	t.Helper()
	resp, out := post(t, base+"/v1/players", map[string]any{
		"deviceHash": strings.Repeat(id, 32), "nickname": nick, "tzOffset": 0,
	})
	if resp.StatusCode != 201 {
		t.Fatalf("register: %d %s", resp.StatusCode, out)
	}
	var r struct{ Token string }
	_ = json.Unmarshal(out, &r)
	return r.Token
}

func catch(t *testing.T, base, tok, minute string, usage int) {
	t.Helper()
	resp, out := call(t, "POST", base+"/v1/catches", tok, map[string]any{"luckyMinute": minute, "usageMinutes": usage})
	if resp.StatusCode != 201 {
		t.Fatalf("catch %s: %d %s", minute, resp.StatusCode, out)
	}
}

func TestLeaderboardRankingAndPeriods(t *testing.T) {
	clock := &testClock{t: time.Date(2026, 12, 1, 11, 11, 0, 0, time.UTC)}
	ts := newTestServerWithClock(t, clock)
	alice := registerNamed(t, ts.URL, "aa", "alice")
	bob := registerNamed(t, ts.URL, "bb", "bob")
	registerNamed(t, ts.URL, "cc", "carol") // bez zachycení, v žebříčku není

	// den 1: alice 11:11 → 200 (usage 0), bob 11:11 → 50 (usage 40)
	catch(t, ts.URL, alice, "11:11", 0)
	catch(t, ts.URL, bob, "11:11", 40)

	// o 5 dní později: bob 11:11 → 200
	clock.t = clock.t.AddDate(0, 0, 5)
	catch(t, ts.URL, bob, "11:11", 0)

	// o dalších 10 dní později: alice 22:22 → 100 (usage 20) ; čas 22:22
	clock.t = time.Date(2026, 12, 16, 22, 22, 0, 0, time.UTC)
	catch(t, ts.URL, alice, "22:22", 20)

	// all: alice 300 (2), bob 250 (2)
	code, items, out := getLB(t, ts.URL, alice, "")
	if code != 200 || len(items) != 2 {
		t.Fatalf("all: %d %s", code, out)
	}
	if items[0].Nickname != "alice" || items[0].Score != 300 || items[0].Catches != 2 || items[0].Rank != 1 ||
		items[1].Nickname != "bob" || items[1].Score != 250 || items[1].Rank != 2 {
		t.Fatalf("all: %s", out)
	}
	if items[0].ShareID == "" || strings.Contains(string(out), "token") {
		t.Fatalf("body leaks or lacks fields: %s", out)
	}

	// week (posledních 7 dní od 16.12. 22:22): jen alice 22:22 (bob z 6.12. je starší než 7 d)
	code, items, out = getLB(t, ts.URL, bob, "?period=week")
	if code != 200 || len(items) != 1 || items[0].Nickname != "alice" || items[0].Score != 100 {
		t.Fatalf("week: %d %s", code, out)
	}
	// day: také jen alice
	_, items, out = getLB(t, ts.URL, bob, "?period=day")
	if len(items) != 1 || items[0].Nickname != "alice" {
		t.Fatalf("day: %s", out)
	}
	// posun o 2 dny: week už prázdný? alice je 2 dny stará → pořád ve week, mimo day
	clock.t = clock.t.AddDate(0, 0, 2)
	if _, items, out = getLB(t, ts.URL, bob, "?period=day"); len(items) != 0 {
		t.Fatalf("day after 2d: %s", out)
	}
	if _, items, out = getLB(t, ts.URL, bob, "?period=week"); len(items) != 1 {
		t.Fatalf("week after 2d: %s", out)
	}
}

func TestLeaderboardTieBreakAndPaging(t *testing.T) {
	clock := &testClock{t: time.Date(2026, 12, 19, 11, 11, 0, 0, time.UTC)}
	ts := newTestServerWithClock(t, clock)
	var toks []string
	for i, id := range []string{"aa", "bb", "cc"} {
		toks = append(toks, registerNamed(t, ts.URL, id, fmt.Sprintf("p%d", i)))
	}
	for _, tok := range toks {
		catch(t, ts.URL, tok, "11:11", 20) // všichni 100
	}
	_, items, out := getLB(t, ts.URL, toks[0], "")
	if len(items) != 3 || items[0].Nickname != "p0" || items[1].Nickname != "p1" || items[2].Nickname != "p2" {
		t.Fatalf("tie order (earlier registration first): %s", out)
	}
	_, items, out = getLB(t, ts.URL, toks[0], "?limit=1&offset=1")
	if len(items) != 1 || items[0].Nickname != "p1" || items[0].Rank != 2 {
		t.Fatalf("paging: %s", out)
	}
	_, items, _ = getLB(t, ts.URL, toks[0], "?offset=10")
	if items == nil || len(items) != 0 {
		// items musí být [] (ne null)
		code, _, raw := getLB(t, ts.URL, toks[0], "?offset=10")
		if code != 200 || !strings.Contains(string(raw), `"items":[]`) {
			t.Fatalf("empty page: %s", raw)
		}
	}
}

func TestLeaderboardValidation(t *testing.T) {
	ts := newTestServer(t)
	tok := registerNamed(t, ts.URL, "aa", "alice")
	for _, q := range []string{"?period=month", "?limit=0", "?limit=101", "?offset=-1", "?limit=abc"} {
		if code, _, out := getLB(t, ts.URL, tok, q); code != 400 || errCode(out) != "invalid_request" {
			t.Errorf("%s: %d %s", q, code, out)
		}
	}
}
