package http

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	nethttp "net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/zdendaf/happytime/backend/internal/game"
	"github.com/zdendaf/happytime/backend/internal/notify"
	"github.com/zdendaf/happytime/backend/internal/store"
)

// Testy SPEC-2.1.md: datová minuta a ruční nastavení osobních čísel. Sloty losuje testDraw()
// (06:17:18, 06:18:18, 06:19:18), sekundu ručně zadaného času bez sekund testDrawSecond (42).

func putSlot(t *testing.T, base, tok string, slot int, tm string) (int, []byte) {
	t.Helper()
	resp, out := call(t, "PUT", fmt.Sprintf("%s/v1/players/me/slots/%d", base, slot), tok, map[string]any{"time": tm})
	return resp.StatusCode, out
}

func TestSetPlayerSlot(t *testing.T) {
	tests := []struct {
		name     string
		slot     int
		time     string
		wantCode int
		wantErr  string
		wantTime string
	}{
		{"čas bez sekund, sekundu doplní server", 1, "07:42", 200, "", "07:42:42"},
		{"čas se sekundami", 2, "07:42:18", 200, "", "07:42:18"},
		{"nejpozdější minuta dne", 3, "23:59", 200, "", "23:59:42"},
		{"nejbližší povolená minuta", 1, "06:01", 200, "", "06:01:42"},
		{"stejná minuta, jiná sekunda", 1, "06:17:19", 200, "", "06:17:19"},
		{"šťastná minuta", 1, "11:11", 400, "invalid_slot", ""},
		{"šťastná minuta 12:34", 1, "12:34:56", 400, "invalid_slot", ""},
		{"celá hodina je šťastná", 1, "06:00", 400, "invalid_slot", ""},
		{"před oknem", 1, "05:59", 400, "invalid_slot", ""},
		{"půlnoc", 1, "00:00", 400, "invalid_slot", ""},
		{"hodina 24", 1, "24:00", 400, "invalid_slot", ""},
		{"minuta 60", 1, "07:60", 400, "invalid_slot", ""},
		{"sekunda 60", 1, "07:42:60", 400, "invalid_slot", ""},
		{"bez nuly", 1, "7:42", 400, "invalid_slot", ""},
		{"text", 1, "ahoj", 400, "invalid_slot", ""},
		{"prázdný čas", 1, "", 400, "invalid_slot", ""},
		{"minuta jiného slotu", 1, "06:18", 400, "invalid_slot", ""},
		{"minuta jiného slotu se sekundami", 1, "06:19:00", 400, "invalid_slot", ""},
		{"stejný čas bez sekund", 1, "06:17", 400, "invalid_slot", ""},
		{"stejný čas se sekundami", 1, "06:17:18", 400, "invalid_slot", ""},
		{"slot 0", 0, "07:42", 404, "invalid_request", ""},
		{"slot 4", 4, "07:42", 404, "invalid_request", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ts := newTestServer(t)
			tok := register(t, ts, "ab", 0)
			before := getSlots(t, ts.URL, tok)
			code, out := putSlot(t, ts.URL, tok, tt.slot, tt.time)
			if code != tt.wantCode || (tt.wantErr != "" && errCode(out) != tt.wantErr) {
				t.Fatalf("%d %s; čekám %d %s", code, out, tt.wantCode, tt.wantErr)
			}
			after := getSlots(t, ts.URL, tok)
			if tt.wantCode != 200 {
				if fmt.Sprint(after) != fmt.Sprint(before) || !after.RerollAvailable {
					t.Fatalf("chyba nesmí měnit sloty ani spálit denní limit: %+v", after)
				}
				return
			}
			var sl slotBody
			_ = json.Unmarshal(out, &sl)
			if sl.Slot != tt.slot || sl.Time != tt.wantTime || !sl.Custom || sl.Multiplier != 1 || sl.SinceMs != t1111.UnixMilli() {
				t.Fatalf("odpověď: %s", out)
			}
			if after.RerollAvailable || after.Slots[tt.slot-1] != sl {
				t.Fatalf("GET po změně: %+v", after)
			}
			for i, o := range after.Slots {
				if i != tt.slot-1 && (o != before.Slots[i] || o.Custom) {
					t.Errorf("ostatní sloty se nesmí měnit: %+v", after.Slots)
				}
			}
		})
	}
}

func TestSetPlayerSlotAuthAndBody(t *testing.T) {
	ts := newTestServer(t)
	tok := register(t, ts, "ab", 0)
	if code, _ := putSlot(t, ts.URL, "", 1, "07:42"); code != 401 {
		t.Errorf("bez tokenu: %d", code)
	}
	for _, body := range []any{nil, "ne objekt", map[string]any{"cas": "07:42"}, map[string]any{"time": 742}} {
		resp, out := call(t, "PUT", ts.URL+"/v1/players/me/slots/1", tok, body)
		if resp.StatusCode != 400 {
			t.Errorf("tělo %v: %d %s", body, resp.StatusCode, out)
		}
	}
	if s := getSlots(t, ts.URL, tok); !s.RerollAvailable {
		t.Error("neplatné požadavky nesmí spálit denní limit")
	}
}

func TestSetPlayerSlotSharesDailyLimitWithReroll(t *testing.T) {
	clock := &testClock{t: t1111}
	ts := newTestServerWithClock(t, clock)
	tok := register(t, ts, "ab", 0)

	if code, out := putSlot(t, ts.URL, tok, 1, "07:42:18"); code != 200 {
		t.Fatalf("první změna: %d %s", code, out)
	}
	code, out := putSlot(t, ts.URL, tok, 2, "08:05")
	if code != 429 || errCode(out) != "reroll_limit" {
		t.Fatalf("druhé nastavení téhož dne: %d %s", code, out)
	}
	resp, out := call(t, "POST", ts.URL+"/v1/players/me/slots/3/reroll", tok, nil)
	if resp.StatusCode != 429 || errCode(out) != "reroll_limit" {
		t.Fatalf("reroll po ručním nastavení: %d %s", resp.StatusCode, out)
	}

	// další den: reroll slotu s vlastním časem ho vrátí do stavu „náhodný“
	clock.t = t1111.AddDate(0, 0, 1)
	if s := getSlots(t, ts.URL, tok); !s.RerollAvailable || !s.Slots[0].Custom {
		t.Fatalf("další den: %+v", s)
	}
	resp, out = call(t, "POST", ts.URL+"/v1/players/me/slots/1/reroll", tok, nil)
	var sl slotBody
	_ = json.Unmarshal(out, &sl)
	if resp.StatusCode != 200 || sl.Custom {
		t.Fatalf("reroll: %d %s", resp.StatusCode, out)
	}
	// a naopak: po rerollu už ten den nastavit nejde
	if code, out := putSlot(t, ts.URL, tok, 2, "08:05"); code != 429 || errCode(out) != "reroll_limit" {
		t.Fatalf("nastavení po rerollu: %d %s", code, out)
	}
	// třetí den ruční nastavení opět projde
	clock.t = t1111.AddDate(0, 0, 2)
	if code, out := putSlot(t, ts.URL, tok, 2, "08:05"); code != 200 {
		t.Fatalf("třetí den: %d %s", code, out)
	}
}

func TestSetPlayerSlotRejectsMinuteCaughtToday(t *testing.T) {
	clock := &testClock{t: time.Date(2026, 12, 19, 19, 12, 30, 0, time.UTC)}
	ts := newTestServerWithClock(t, clock)
	tok := register(t, ts, "ab", 0)
	if code, c, out := catchAt(t, ts.URL, tok, nil); code != 201 || c.Pattern != "date" {
		t.Fatalf("datová minuta: %d %s", code, out)
	}
	if code, out := putSlot(t, ts.URL, tok, 1, "19:12"); code != 400 || errCode(out) != "invalid_slot" {
		t.Fatalf("dnes zachycená minuta: %d %s", code, out)
	}
	if code, out := putSlot(t, ts.URL, tok, 1, "12:19"); code != 200 {
		t.Fatalf("jiná datová minuta je povolená: %d %s", code, out)
	}
}

func TestDateMinuteCatch(t *testing.T) {
	zero := 0
	tests := []struct {
		name      string
		at        time.Time
		usage     *int
		wantCode  int
		pattern   string
		minute    string
		score     int
		dayMult   float64
		dayReason string
	}{
		{"obyčejný den DD:MM", time.Date(2026, 12, 19, 19, 12, 30, 0, time.UTC), nil, 201, "date", "19:12", 30, 1, ""},
		{"obyčejný den MM:DD", time.Date(2026, 12, 19, 12, 19, 30, 0, time.UTC), nil, 201, "date", "12:19", 30, 1, ""},
		{"telefon ×2", time.Date(2026, 12, 19, 19, 12, 30, 0, time.UTC), &zero, 201, "date", "19:12", 60, 1, ""},
		{"svátek 28.9., jen MM:DD", time.Date(2026, 9, 28, 9, 28, 30, 0, time.UTC), nil, 201, "date", "09:28", 60, 2, "holiday"},
		{"svátek, jen MM:DD", time.Date(2026, 12, 24, 12, 24, 30, 0, time.UTC), nil, 201, "date", "12:24", 60, 2, "holiday"},
		{"15.3. 15:03", time.Date(2026, 3, 15, 15, 3, 30, 0, time.UTC), nil, 201, "date", "15:03", 30, 1, ""},
		{"15.3. 03:15", time.Date(2026, 3, 15, 3, 15, 30, 0, time.UTC), nil, 201, "date", "03:15", 30, 1, ""},
		{"šťastná datová minuta je šťastná, shoda ×3", time.Date(2026, 12, 21, 21, 12, 30, 0, time.UTC), nil, 201, "palindrome", "21:12", 180, 3, "date_time_match"},
		{"šťastná datová minuta MM:DD, shoda ×3", time.Date(2026, 12, 21, 12, 21, 30, 0, time.UTC), nil, 201, "palindrome", "12:21", 180, 3, "date_time_match"},
		{"tolerance 5 s po konci minuty", time.Date(2026, 12, 19, 19, 13, 3, 0, time.UTC), nil, 201, "date", "19:12", 30, 1, ""},
		{"po toleranci je to chyba", time.Date(2026, 12, 19, 19, 13, 6, 0, time.UTC), nil, 422, "", "", 0, 0, ""},
		{"DD > 23 nemá DD:MM", time.Date(2026, 12, 24, 24-1, 12, 30, 0, time.UTC), nil, 422, "", "", 0, 0, ""}, // 23:12 není datová minuta 24.12.
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ts := newTestServerWithClock(t, fixedClock(tt.at))
			tok := register(t, ts, "ab", 0)
			code, c, out := catchAt(t, ts.URL, tok, tt.usage)
			if code != tt.wantCode {
				t.Fatalf("%d %s", code, out)
			}
			if code != 201 {
				return
			}
			reason := ""
			if c.DayReason != nil {
				reason = *c.DayReason
			}
			if c.Pattern != tt.pattern || c.LuckyMinute != tt.minute || c.Score != tt.score || c.DayMultiplier != tt.dayMult || reason != tt.dayReason {
				t.Fatalf("%s", out)
			}
			if tt.pattern == "date" && (c.BaseScore != 30 || c.SecondsMultiplier != 1 || c.Slot != nil || c.PersonalMultiplier != nil) {
				t.Fatalf("rozpis datové minuty: %s", out)
			}
		})
	}
}

func TestDateMinuteOncePerMinuteAndDay(t *testing.T) {
	clock := &testClock{t: time.Date(2026, 12, 19, 19, 12, 30, 0, time.UTC)}
	ts := newTestServerWithClock(t, clock)
	tok := register(t, ts, "ab", 0)
	if code, _, out := catchAt(t, ts.URL, tok, nil); code != 201 {
		t.Fatalf("%d %s", code, out)
	}
	if code, _, out := catchAt(t, ts.URL, tok, nil); code != 409 {
		t.Fatalf("druhé zachycení téže minuty: %d %s", code, out)
	}
	clock.t = time.Date(2026, 12, 19, 12, 19, 30, 0, time.UTC) // druhá datová minuta téhož dne je další zachycení
	if code, _, out := catchAt(t, ts.URL, tok, nil); code != 201 {
		t.Fatalf("druhá datová minuta: %d %s", code, out)
	}
	clock.t = time.Date(2026, 12, 20, 20, 12, 30, 0, time.UTC) // další den znovu
	if code, c, out := catchAt(t, ts.URL, tok, nil); code != 201 || c.Pattern != "date" {
		t.Fatalf("další den: %d %s", code, out)
	}
}

// Přednost při shodě minut: šťastná > osobní > datová (SPEC-2.1.md §2.2).
func TestDateMinutePrecedence(t *testing.T) {
	t.Run("osobní minuta přebíjí datovou", func(t *testing.T) {
		clock := &testClock{t: time.Date(2026, 12, 19, 8, 0, 30, 0, time.UTC)}
		ts := newTestServerWithClock(t, clock)
		tok := register(t, ts, "ab", 0)
		if code, out := putSlot(t, ts.URL, tok, 1, "19:12:50"); code != 200 {
			t.Fatalf("%d %s", code, out)
		}
		clock.t = time.Date(2026, 12, 20, 20, 12, 30, 0, time.UTC) // 20.12. má datové minuty 20:12 a 12:20
		if code, c, out := catchAt(t, ts.URL, tok, nil); code != 201 || c.Pattern != "date" {
			t.Fatalf("jiný den je to datová minuta: %d %s", code, out)
		}
		clock.t = time.Date(2026, 12, 19, 19, 12, 30, 0, time.UTC) // 19.12. 19:12 je minuta slotu 1 i datová
		code, c, out := catchAt(t, ts.URL, tok, nil)
		if code != 201 || c.Pattern != "personal" || c.Slot == nil || *c.Slot != 1 || c.Score != 30 {
			t.Fatalf("osobní: %d %s", code, out)
		}
		if code, _, out := catchAt(t, ts.URL, tok, nil); code != 409 {
			t.Fatalf("datové zachycení se ten den neuděluje: %d %s", code, out)
		}
	})
	t.Run("šťastná minuta přebíjí datovou", func(t *testing.T) {
		ts := newTestServerWithClock(t, fixedClock(time.Date(2026, 12, 21, 21, 12, 30, 0, time.UTC)))
		tok := register(t, ts, "ab", 0)
		if code, c, out := catchAt(t, ts.URL, tok, nil); code != 201 || c.Pattern != "palindrome" {
			t.Fatalf("%d %s", code, out)
		}
	})
}

type dateMinutesBody struct {
	Date    string
	Minutes []struct{ Time, Pattern string }
}

func TestGetDateMinutes(t *testing.T) {
	tests := []struct {
		date string
		want []string // "čas:vzor"
	}{
		// od SPEC-2.4.md přibývá minuta z roku (2026 → 20:26, 2024 → 20:24)
		{"2026-12-21", []string{"21:12:palindrome", "12:21:palindrome", "20:26:year"}},
		{"2026-12-19", []string{"19:12:date", "12:19:date", "20:26:year"}},
		{"2026-12-24", []string{"12:24:date", "20:26:year"}},
		{"2026-03-15", []string{"15:03:date", "03:15:date", "20:26:year"}},
		{"2026-11-11", []string{"11:11:repeating", "20:26:year"}},
		{"2026-12-12", []string{"12:12:twin", "20:26:year"}},
		{"2024-02-29", []string{"02:29:date", "20:24:year"}},
		{"2026-12-23", []string{"23:12:date", "12:23:date", "20:26:year"}},
		{"2012-12-20", []string{"20:12:date", "12:20:date"}},               // minuta z roku 20:12 je zároveň datová: jednou, vyšší vzor
		{"2020-06-15", []string{"15:06:date", "06:15:date", "20:20:twin"}}, // minuta z roku 20:20 je šťastná: vzor šťastné minuty
		{"2060-06-15", []string{"15:06:date", "06:15:date"}},               // rok 2060 minutu z roku nemá
	}
	ts := newTestServer(t)
	for _, tt := range tests {
		resp, body := get(t, ts.URL+"/v1/date-minutes?date="+tt.date)
		var got dateMinutesBody
		if err := json.Unmarshal([]byte(body), &got); err != nil || resp.StatusCode != 200 {
			t.Fatalf("%s: %d %s", tt.date, resp.StatusCode, body)
		}
		var have []string
		for _, m := range got.Minutes {
			have = append(have, m.Time+":"+m.Pattern)
		}
		if got.Date != tt.date || strings.Join(have, ",") != strings.Join(tt.want, ",") {
			t.Errorf("%s: %s", tt.date, body)
		}
		if cc := resp.Header.Get("Cache-Control"); cc != "public, max-age=86400" {
			t.Errorf("%s: Cache-Control %q", tt.date, cc)
		}
		for _, m := range got.Minutes { // vzor odpovídá Classify, jinak je to „date“
			if p, ok := game.Classify(m.Time); (ok && m.Pattern != string(p)) || (!ok && m.Pattern != "date" && m.Pattern != "year") {
				t.Errorf("%s %s: vzor %s", tt.date, m.Time, m.Pattern)
			}
		}
	}
	for _, bad := range []string{"", "?date=", "?date=neplatne", "?date=2026-13-01", "?date=2026-02-30", "?date=2025-02-29", "?date=2026-12-21T10:00:00Z", "?foo=2026-12-21", "?date=1900-01-01", "?date=0001-01-01"} {
		if resp, body := get(t, ts.URL+"/v1/date-minutes"+bad); resp.StatusCode != 400 {
			t.Errorf("%q: %d %s", bad, resp.StatusCode, body)
		}
	}
}

func TestPublicPageHidesCustomSlotTime(t *testing.T) {
	clock := &testClock{t: t1111}
	env := newEnvServer(t, clock)
	rec := recordingNotifier{got: make(chan notify.Catch, 4)}
	env.srv.notifier = rec
	r := env.register(t, "aa", "Alice")

	if code, out := putSlot(t, env.URL, r.Token, 1, "07:42:18"); code != 200 {
		t.Fatalf("%d %s", code, out)
	}
	_, page := get(t, env.URL+"/p/"+r.ShareID)
	if strings.Contains(page, "07:42") || !strings.Contains(page, "vlastní čas") {
		t.Errorf("čas ručního slotu se nesmí zveřejnit:\n%s", page)
	}
	for _, want := range []string{"06:18:18", "06:19:18"} { // náhodné sloty se zobrazují jako dosud
		if !strings.Contains(page, want) {
			t.Errorf("chybí náhodný slot %s", want)
		}
	}

	// zachycení ručního slotu: ani historie, ani „poslední“, ani Discord neukáže minutu
	clock.t = time.Date(2026, 12, 20, 7, 42, 18, 0, time.UTC)
	code, c, out := catchAt(t, env.URL, r.Token, nil)
	if code != 201 || c.Pattern != "personal" || c.LuckyMinute != "07:42" {
		t.Fatalf("vlastník vidí svou minutu: %d %s", code, out)
	}
	_, page = get(t, env.URL+"/p/"+r.ShareID)
	if strings.Contains(page, "07:42") || !strings.Contains(page, "Osobní číslo (vlastní čas)") {
		t.Errorf("historie prozradila čas:\n%s", page)
	}
	if n := <-rec.got; n.Minute != "" || !n.Personal || strings.Contains(notify.Message(n), "07:42") {
		t.Errorf("oznámení prozradilo čas: %+v", n)
	}
}

func TestDateMinuteAnnouncementAndHistory(t *testing.T) {
	clock := &testClock{t: time.Date(2026, 12, 24, 12, 24, 30, 0, time.UTC)}
	env := newEnvServer(t, clock)
	rec := recordingNotifier{got: make(chan notify.Catch, 4)}
	env.srv.notifier = rec
	r := env.register(t, "aa", "Alice")
	if code, c, out := catchAt(t, env.URL, r.Token, nil); code != 201 || c.Pattern != "date" {
		t.Fatalf("%d %s", code, out)
	}
	n := <-rec.got
	if n.Pattern != "date" || n.PatternLabel != "Datum" || n.Minute != "12:24" || n.Score != 60 {
		t.Errorf("oznámení: %+v", n)
	}
	_, page := get(t, env.URL+"/p/"+r.ShareID)
	for _, want := range []string{"12:24 – Datum", "základ 30 × den 2", "&#43;60"} {
		if !strings.Contains(page, want) {
			t.Errorf("chybí %q:\n%s", want, page)
		}
	}
}

// Smoke test: nové zachycení datové minuty se ukládá s kind = 'date' a hráč s ním vstupuje do žebříčku.
func TestDateMinuteCountsInLeaderboard(t *testing.T) {
	st, err := store.Open(context.Background(), filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	clock := &testClock{t: time.Date(2026, 12, 19, 19, 12, 30, 0, time.UTC)}
	srv := NewServer(st, clock, slog.New(slog.NewTextHandler(io.Discard, nil)), "https://example.test")
	srv.draw, srv.drawSecond = testDraw(), testDrawSecond
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)
	tok := register(t, ts, "ab", 0)
	if code, _, out := catchAt(t, ts.URL, tok, nil); code != 201 {
		t.Fatalf("%d %s", code, out)
	}
	resp, out := call(t, "GET", ts.URL+"/v1/leaderboard", tok, nil)
	if resp.StatusCode != nethttp.StatusOK || !strings.Contains(string(out), `"score":30`) {
		t.Fatalf("žebříček: %d %s", resp.StatusCode, out)
	}
}

func TestPrivacyPageMentionsCustomSlotsAndDateMinutes(t *testing.T) {
	ts := newTestServer(t)
	_, body := get(t, ts.URL+"/privacy")
	for _, want := range []string{"zvolit sám", "Nezadávej čas s osobním významem", "vlastní čas", "Datové minuty"} {
		if !strings.Contains(body, want) {
			t.Errorf("zásady neobsahují %q", want)
		}
	}
}

func TestPrivacyPageMentionsPartyCameraAndNFC(t *testing.T) {
	ts := newTestServer(t)
	_, body := get(t, ts.URL+"/privacy")
	for _, want := range []string{"kdo byl s kým v partě", "Kamera a NFC", "oprávnění se vyžádá až při prvním skenování", "nikam se neposílá ani neukládá", "přezdívky ostatních členů", "jedna zpráva s přezdívkami"} {
		if !strings.Contains(body, want) {
			t.Errorf("zásady neobsahují %q", want)
		}
	}
}

// TestYearMinuteCatch hlídá SPEC-2.4.md: minuta z roku (2026 → 20:26) je zachycení za 15 b. × den × telefon.
func TestYearMinuteCatch(t *testing.T) {
	zero := 0
	tests := []struct {
		name     string
		at       time.Time
		usage    *int
		wantCode int
		pattern  string
		score    int
		dayMult  float64
	}{
		{"obyčejný den", time.Date(2026, 12, 19, 20, 26, 30, 0, time.UTC), nil, 201, "year", 15, 1},
		{"telefon ×2", time.Date(2026, 12, 19, 20, 26, 30, 0, time.UTC), &zero, 201, "year", 30, 1},
		{"šťastný den ×2", time.Date(2026, 12, 21, 20, 26, 30, 0, time.UTC), nil, 201, "year", 30, 2},
		{"svátek ×2", time.Date(2026, 12, 24, 20, 26, 30, 0, time.UTC), nil, 201, "year", 30, 2},
		{"tolerance 5 s po konci minuty", time.Date(2026, 12, 19, 20, 27, 3, 0, time.UTC), nil, 201, "year", 15, 1},
		{"po toleranci je to chyba", time.Date(2026, 12, 19, 20, 27, 6, 0, time.UTC), nil, 422, "", 0, 0},
		{"rok 2060 minutu z roku nemá (20:60 neexistuje, 20:26 je chyba)", time.Date(2060, 12, 19, 20, 26, 30, 0, time.UTC), nil, 422, "", 0, 0},
		{"rok 2031 → 20:31", time.Date(2031, 12, 19, 20, 31, 30, 0, time.UTC), nil, 201, "year", 15, 1},
		{"v roce 2031 není 20:26 minutou z roku", time.Date(2031, 12, 19, 20, 26, 30, 0, time.UTC), nil, 422, "", 0, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ts := newTestServerWithClock(t, fixedClock(tt.at))
			tok := register(t, ts, "ab", 0)
			code, c, out := catchAt(t, ts.URL, tok, tt.usage)
			if code != tt.wantCode {
				t.Fatalf("%d %s", code, out)
			}
			if code != 201 {
				return
			}
			if c.Pattern != tt.pattern || c.Score != tt.score || c.DayMultiplier != tt.dayMult ||
				c.BaseScore != 15 || c.SecondsMultiplier != 1 || c.Slot != nil || c.PersonalMultiplier != nil {
				t.Fatalf("%s", out)
			}
		})
	}
}

func TestYearMinuteOncePrecedenceAndHistory(t *testing.T) {
	t.Run("jednou za minutu a den", func(t *testing.T) {
		ts := newTestServerWithClock(t, fixedClock(time.Date(2026, 12, 19, 20, 26, 30, 0, time.UTC)))
		tok := register(t, ts, "ab", 0)
		if code, _, out := catchAt(t, ts.URL, tok, nil); code != 201 {
			t.Fatalf("%d %s", code, out)
		}
		if code, _, out := catchAt(t, ts.URL, tok, nil); code != 409 {
			t.Fatalf("druhé zachycení: %d %s", code, out)
		}
	})
	t.Run("osobní minuta přebíjí minutu z roku", func(t *testing.T) {
		clock := &testClock{t: time.Date(2026, 12, 19, 8, 0, 30, 0, time.UTC)}
		ts := newTestServerWithClock(t, clock)
		tok := register(t, ts, "ab", 0)
		if code, out := putSlot(t, ts.URL, tok, 1, "20:26:50"); code != 200 {
			t.Fatalf("%d %s", code, out)
		}
		clock.t = time.Date(2026, 12, 19, 20, 26, 30, 0, time.UTC)
		code, c, out := catchAt(t, ts.URL, tok, nil)
		if code != 201 || c.Pattern != "personal" || c.Score != 30 {
			t.Fatalf("osobní: %d %s", code, out)
		}
	})
	t.Run("šťastná minuta z roku je šťastná (rok 2020 → 20:20)", func(t *testing.T) {
		ts := newTestServerWithClock(t, fixedClock(time.Date(2020, 6, 15, 20, 20, 30, 0, time.UTC)))
		tok := register(t, ts, "ab", 0)
		if code, c, out := catchAt(t, ts.URL, tok, nil); code != 201 || c.Pattern != "twin" || c.BaseScore != 40 {
			t.Fatalf("%d %s", code, out)
		}
	})
	t.Run("historie a oznámení", func(t *testing.T) {
		clock := &testClock{t: time.Date(2026, 12, 24, 20, 26, 30, 0, time.UTC)}
		env := newEnvServer(t, clock)
		rec := recordingNotifier{got: make(chan notify.Catch, 4)}
		env.srv.notifier = rec
		r := env.register(t, "aa", "Alice")
		if code, c, out := catchAt(t, env.URL, r.Token, nil); code != 201 || c.Pattern != "year" || c.Score != 30 {
			t.Fatalf("%d %s", code, out)
		}
		n := <-rec.got
		if n.Pattern != "year" || n.PatternLabel != "Minuta z roku" || n.Minute != "20:26" || n.Score != 30 {
			t.Errorf("oznámení: %+v", n)
		}
		if msg := notify.Message(n); !strings.Contains(msg, "Minuta z roku") {
			t.Errorf("zpráva: %s", msg)
		}
		_, page := get(t, env.URL+"/p/"+r.ShareID)
		for _, want := range []string{"20:26 – Minuta z roku", "základ 15 × den 2", "&#43;30"} {
			if !strings.Contains(page, want) {
				t.Errorf("chybí %q:\n%s", want, page)
			}
		}
	})
}
