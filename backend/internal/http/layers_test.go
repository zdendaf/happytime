package http

import (
	"encoding/json"
	"github.com/zdendaf/happytime/backend/internal/game"
	"strings"
	"testing"
	"time"
)

type slotBody struct {
	Slot         int
	Time         string
	SinceMs      int64
	Multiplier   float64
	ClaimedToday bool
	Custom       bool
}

type slotsBody struct {
	Slots           []slotBody
	RerollAvailable bool
}

type layeredCatch struct {
	Score              int
	BaseScore          int
	Pattern            string
	LuckyMinute        string
	SecondsMultiplier  float64
	ExactSecond        string
	DayMultiplier      float64
	DayReason          *string
	PersonalMultiplier *float64
	Slot               *int
}

func getSlots(t *testing.T, base, tok string) slotsBody {
	t.Helper()
	resp, out := call(t, "GET", base+"/v1/players/me/slots", tok, nil)
	if resp.StatusCode != 200 {
		t.Fatalf("slots: %d %s", resp.StatusCode, out)
	}
	var s slotsBody
	if err := json.Unmarshal(out, &s); err != nil {
		t.Fatal(err)
	}
	return s
}

func clockOf(t *testing.T, day time.Time, hms string) time.Time {
	t.Helper()
	c, err := time.Parse("15:04:05", hms)
	if err != nil {
		t.Fatal(err)
	}
	return time.Date(day.Year(), day.Month(), day.Day(), c.Hour(), c.Minute(), c.Second(), 0, time.UTC)
}

func catchAt(t *testing.T, ts string, tok string, usage *int) (int, layeredCatch, []byte) {
	t.Helper()
	var body any
	if usage != nil {
		body = map[string]any{"usageMinutes": *usage}
	}
	resp, out := call(t, "POST", ts+"/v1/catches", tok, body)
	var c layeredCatch
	_ = json.Unmarshal(out, &c)
	return resp.StatusCode, c, out
}

func TestRegistrationDrawsThreeValidSlots(t *testing.T) {
	ts := newTestServer(t)
	tok := register(t, ts, "ab", 0)
	s := getSlots(t, ts.URL, tok)
	if len(s.Slots) != 3 || !s.RerollAvailable {
		t.Fatalf("%+v", s)
	}
	minutes := map[string]bool{}
	for i, sl := range s.Slots {
		if sl.Slot != i+1 || sl.SinceMs != t1111.UnixMilli() || sl.Multiplier != 1 || sl.ClaimedToday {
			t.Errorf("slot %d: %+v", i, sl)
		}
		if sl.Time < "06:00:00" || sl.Time > "23:59:59" {
			t.Errorf("slot mimo 6:00–23:59:59: %s", sl.Time)
		}
		if _, ok := luckyMinute(sl.Time[:5]); ok {
			t.Errorf("slot %s leží v šťastné minutě", sl.Time)
		}
		minutes[sl.Time[:5]] = true
	}
	if len(minutes) != 3 {
		t.Errorf("sloty musí být v různých minutách: %+v", s.Slots)
	}
	if resp, _ := call(t, "GET", ts.URL+"/v1/players/me/slots", "", nil); resp.StatusCode != 401 {
		t.Errorf("bez tokenu %d", resp.StatusCode)
	}
}

func TestPersonalCatch(t *testing.T) {
	clock := &testClock{t: t1111}
	ts := newTestServerWithClock(t, clock)
	tok := register(t, ts, "ab", 0)
	slot := getSlots(t, ts.URL, tok).Slots[0]

	// mimo přesnou sekundu: 30 × 1,0 = 30 b., není to chyba
	sec := int(slot.Time[6]-'0')*10 + int(slot.Time[7]-'0')
	clock.t = clockOf(t, t1111, slot.Time[:6]+twoDigits((sec+10)%60))
	code, c, out := catchAt(t, ts.URL, tok, nil)
	if code != 201 || c.Pattern != "personal" || c.Score != 30 || c.BaseScore != 30 || c.Slot == nil || *c.Slot != 1 ||
		c.SecondsMultiplier != 1 || c.PersonalMultiplier == nil || *c.PersonalMultiplier != 1 || c.LuckyMinute != slot.Time[:5] {
		t.Fatalf("%d %s", code, out)
	}
	if code, _, out := catchAt(t, ts.URL, tok, nil); code != 409 {
		t.Fatalf("druhé zachycení slotu: %d %s", code, out)
	}
	if s := getSlots(t, ts.URL, tok); !s.Slots[0].ClaimedToday || s.Slots[1].ClaimedToday {
		t.Fatalf("claimedToday: %+v", s.Slots)
	}

	// další den, přesná sekunda slotu: ×2
	next := t1111.AddDate(0, 0, 1) // 20.12.
	clock.t = clockOf(t, next, slot.Time)
	code, c, out = catchAt(t, ts.URL, tok, nil)
	if code != 201 || c.Score != 60 || c.SecondsMultiplier != 2 || c.ExactSecond != slot.Time {
		t.Fatalf("přesná sekunda: %d %s", code, out)
	}
}

func twoDigits(n int) string { return string([]byte{byte('0' + n/10), byte('0' + n%10)}) }

func TestPersonalMultiplierGrowsWithAge(t *testing.T) {
	clock := &testClock{t: t1111}
	ts := newTestServerWithClock(t, clock)
	tok := register(t, ts, "ab", 0)
	slot := getSlots(t, ts.URL, tok).Slots[1]
	sec := int(slot.Time[6]-'0')*10 + int(slot.Time[7]-'0')
	// 23 dní po přidělení = 3 celé týdny → ×1,3 (11. 1. 2027 není šťastný den)
	clock.t = clockOf(t, t1111.AddDate(0, 0, 23), slot.Time[:6]+twoDigits((sec+10)%60))
	code, c, out := catchAt(t, ts.URL, tok, nil)
	if code != 201 || c.Score != 39 || c.PersonalMultiplier == nil || *c.PersonalMultiplier != 1.3 || c.DayMultiplier != 1 {
		t.Fatalf("%d %s", code, out)
	}
	if got := getSlots(t, ts.URL, tok).Slots[1].Multiplier; got != 1.3 {
		t.Fatalf("multiplier ve výpisu %v", got)
	}
}

func TestLuckySecondAndDayLayers(t *testing.T) {
	for _, tc := range []struct {
		name   string
		at     time.Time
		usage  *int
		score  int
		sec    float64
		day    float64
		reason string
		second string
	}{
		{"samé 11:11:11 ×3", time.Date(2026, 12, 19, 11, 11, 11, 0, time.UTC), nil, 300, 3, 1, "", "11:11:11"},
		{"tolerance ±1 s", time.Date(2026, 12, 19, 11, 11, 10, 0, time.UTC), nil, 300, 3, 1, "", "11:11:10"},
		{"mimo toleranci", time.Date(2026, 12, 19, 11, 11, 13, 0, time.UTC), nil, 100, 1, 1, "", "11:11:13"},
		{"Štědrý den ×2", time.Date(2026, 12, 24, 11, 11, 30, 0, time.UTC), nil, 200, 1, 2, "holiday", "11:11:30"},
		{"shoda data a času ×3", time.Date(2026, 12, 12, 12, 12, 30, 0, time.UTC), nil, 120, 1, 3, "date_time_match", "12:12:30"},
		{"všechny vrstvy: 40 × 2 × 3 × 2", time.Date(2026, 12, 12, 12, 12, 12, 0, time.UTC), intp(0), 480, 2, 3, "date_time_match", "12:12:12"},
		{"stejné číslice DD=MM", time.Date(2026, 2, 2, 13, 13, 30, 0, time.UTC), nil, 80, 1, 2, "same_digits", "13:13:30"},
	} {
		ts := newTestServerWithClock(t, fixedClock(tc.at))
		tok := register(t, ts, "ab", 0)
		code, c, out := catchAt(t, ts.URL, tok, tc.usage)
		reason := ""
		if c.DayReason != nil {
			reason = *c.DayReason
		}
		if code != 201 || c.Score != tc.score || c.SecondsMultiplier != tc.sec || c.DayMultiplier != tc.day || reason != tc.reason || c.ExactSecond != tc.second {
			t.Errorf("%s: %d %s", tc.name, code, out)
		}
		if c.PersonalMultiplier != nil || c.Slot != nil {
			t.Errorf("%s: šťastná minuta nesmí mít osobní pole: %s", tc.name, out)
		}
	}
}

func intp(n int) *int { return &n }

// Starý klient (0.5.0) čte jen původní pole; musí zůstat se stejnými názvy a typy.
func TestCatchResultStaysBackwardCompatible(t *testing.T) {
	ts := newTestServer(t)
	tok := register(t, ts, "ab", 0)
	_, out := postCatch(t, ts, tok)
	var raw map[string]any
	if err := json.Unmarshal(out, &raw); err != nil {
		t.Fatal(err)
	}
	for field, kind := range map[string]string{
		"score": "float64", "baseScore": "float64", "usageMultiplier": "float64", "luckyMinute": "string",
		"pattern": "string", "localDate": "string", "receivedAtMs": "float64",
	} {
		v, ok := raw[field]
		if !ok {
			t.Fatalf("chybí původní pole %s: %s", field, out)
		}
		switch kind {
		case "float64":
			_, ok = v.(float64)
		case "string":
			_, ok = v.(string)
		}
		if !ok {
			t.Errorf("pole %s změnilo typ: %v", field, v)
		}
	}
}

func TestRerollSlot(t *testing.T) {
	clock := &testClock{t: t1111}
	ts := newTestServerWithClock(t, clock)
	tok := register(t, ts, "ab", 0)
	before := getSlots(t, ts.URL, tok)

	clock.t = clock.t.Add(time.Hour)
	resp, out := call(t, "POST", ts.URL+"/v1/players/me/slots/2/reroll", tok, nil)
	var sl slotBody
	_ = json.Unmarshal(out, &sl)
	if resp.StatusCode != 200 || sl.Slot != 2 || sl.SinceMs != clock.t.UnixMilli() || sl.Time[:5] == before.Slots[1].Time[:5] {
		t.Fatalf("reroll: %d %s", resp.StatusCode, out)
	}
	for _, o := range []slotBody{before.Slots[0], before.Slots[2]} {
		if sl.Time[:5] == o.Time[:5] {
			t.Errorf("nový slot v minutě jiného slotu: %s", sl.Time)
		}
	}
	after := getSlots(t, ts.URL, tok)
	if after.RerollAvailable || after.Slots[0] != before.Slots[0] || after.Slots[2] != before.Slots[2] {
		t.Fatalf("ostatní sloty se nesmí měnit: %+v vs %+v", after, before)
	}

	resp, out = call(t, "POST", ts.URL+"/v1/players/me/slots/1/reroll", tok, nil)
	if resp.StatusCode != 429 || errCode(out) != "reroll_limit" {
		t.Fatalf("druhé losování téhož dne: %d %s", resp.StatusCode, out)
	}
	for _, n := range []string{"0", "4"} {
		if resp, _ := call(t, "POST", ts.URL+"/v1/players/me/slots/"+n+"/reroll", tok, nil); resp.StatusCode != 404 {
			t.Errorf("slot %s: %d", n, resp.StatusCode)
		}
	}
	clock.t = t1111.AddDate(0, 0, 1)
	if resp, out := call(t, "POST", ts.URL+"/v1/players/me/slots/1/reroll", tok, nil); resp.StatusCode != 200 {
		t.Fatalf("další den: %d %s", resp.StatusCode, out)
	}
	if resp, _ := call(t, "POST", ts.URL+"/v1/players/me/slots/1/reroll", "", nil); resp.StatusCode != 401 {
		t.Errorf("bez tokenu: %d", resp.StatusCode)
	}
}

func TestActionRateLimit(t *testing.T) {
	ts := newTestServer(t)
	tok := register(t, ts, "ab", 0)
	for i := 0; i < actionRateLimit; i++ {
		if resp, _ := call(t, "POST", ts.URL+"/v1/players/me/slots/9/reroll", tok, nil); resp.StatusCode != 404 {
			t.Fatalf("#%d: %d", i, resp.StatusCode)
		}
	}
	resp, out := call(t, "POST", ts.URL+"/v1/players/me/slots/9/reroll", tok, nil)
	if resp.StatusCode != 429 || errCode(out) != "rate_limited" {
		t.Fatalf("%d %s", resp.StatusCode, out)
	}
}

func TestDeletePlayer(t *testing.T) {
	ts := newTestServerWithClock(t, &testClock{t: t1111})
	tok, share := registerFull(t, ts.URL, "aa", "Alice")
	other, otherShare := registerFull(t, ts.URL, "bb", "Bob")
	catch(t, ts.URL, tok)
	catch(t, ts.URL, other)

	if resp, _ := call(t, "DELETE", ts.URL+"/v1/players/me", "", nil); resp.StatusCode != 401 {
		t.Fatalf("bez tokenu: %d", resp.StatusCode)
	}
	if resp, out := call(t, "DELETE", ts.URL+"/v1/players/me", tok, nil); resp.StatusCode != 204 {
		t.Fatalf("delete: %d %s", resp.StatusCode, out)
	}
	if resp, _ := get(t, ts.URL+"/p/"+share); resp.StatusCode != 404 {
		t.Errorf("stránka smazaného hráče: %d", resp.StatusCode)
	}
	if resp, _ := call(t, "GET", ts.URL+"/v1/players/me/slots", tok, nil); resp.StatusCode != 401 {
		t.Errorf("token smazaného hráče: %d", resp.StatusCode)
	}
	if _, body := get(t, ts.URL+"/"); strings.Contains(body, "Alice") || !strings.Contains(body, "Bob") {
		t.Errorf("žebříček po smazání: %s", body)
	}
	if resp, _ := get(t, ts.URL+"/p/"+otherShare); resp.StatusCode != 200 {
		t.Errorf("druhý hráč: %d", resp.StatusCode)
	}
	// stejné zařízení se může zaregistrovat znovu
	if resp, out := post(t, ts.URL+"/v1/players", map[string]any{"deviceHash": strings.Repeat("aa", 32), "nickname": "Alice", "tzOffset": 0}); resp.StatusCode != 201 {
		t.Errorf("nová registrace: %d %s", resp.StatusCode, out)
	}
}

func TestLuckyDaysEndpoint(t *testing.T) {
	ts := newTestServer(t)
	resp, body := get(t, ts.URL+"/v1/lucky-days?year=2026")
	if resp.StatusCode != 200 || resp.Header.Get("Cache-Control") != "public, max-age=86400" {
		t.Fatalf("%d %v", resp.StatusCode, resp.Header)
	}
	var days []struct {
		Date       string
		Multiplier float64
		Reason     string
	}
	if err := json.Unmarshal([]byte(body), &days); err != nil {
		t.Fatal(err)
	}
	if len(days) != 27 || days[0].Date != "2026-01-01" || days[0].Multiplier != 2 || days[0].Reason != "same_digits" {
		t.Fatalf("%d dní, první %+v", len(days), days[0])
	}
	// výchozí rok = rok serverových hodin (2026)
	_, def := get(t, ts.URL+"/v1/lucky-days")
	if def != body {
		t.Error("výchozí rok má být aktuální")
	}
	if resp, _ := get(t, ts.URL+"/v1/lucky-days?year=abc"); resp.StatusCode != 400 {
		t.Errorf("year=abc: %d", resp.StatusCode)
	}
}

func TestPlayerPageShowsSlotsAndBreakdown(t *testing.T) {
	clock := &testClock{t: time.Date(2026, 12, 24, 11, 11, 11, 0, time.UTC)}
	ts := newTestServerWithClock(t, clock)
	tok, share := registerFull(t, ts.URL, "aa", "Alice")
	slot := getSlots(t, ts.URL, tok).Slots[0]
	catch(t, ts.URL, tok) // 11:11:11 na Štědrý den: 100 × 3 × 2 = 600

	_, body := get(t, ts.URL+"/p/"+share)
	for _, want := range []string{"Osobní čísla", slot.Time, "×1", "základ 100 × sekunda 3 × den 2", "&#43;600"} {
		if !strings.Contains(body, want) {
			t.Errorf("chybí %q v:\n%s", want, body)
		}
	}
	// osobní zachycení v historii
	sec := int(slot.Time[6]-'0')*10 + int(slot.Time[7]-'0')
	clock.t = clockOf(t, clock.t.AddDate(0, 0, 3), slot.Time[:6]+twoDigits((sec+10)%60)) // 27. 12., obyčejný den
	catch(t, ts.URL, tok)
	_, body = get(t, ts.URL+"/p/"+share)
	if !strings.Contains(body, slot.Time[:5]+" – Osobní číslo") || !strings.Contains(body, "&#43;30") {
		t.Errorf("osobní zachycení v historii:\n%s", body)
	}
}

func TestPrivacyPage(t *testing.T) {
	ts := newTestServer(t)
	resp, body := get(t, ts.URL+"/privacy")
	if resp.StatusCode != 200 || !strings.Contains(resp.Header.Get("Content-Type"), "text/html") {
		t.Fatalf("%d %v", resp.StatusCode, resp.Header)
	}
	for _, want := range []string{"Zásady ochrany osobních údajů", "Discord", "Smazat účet", "Doba uložení"} {
		if !strings.Contains(body, want) {
			t.Errorf("chybí %q", want)
		}
	}
	if csp := resp.Header.Get("Content-Security-Policy"); !strings.Contains(csp, "default-src 'none'") {
		t.Errorf("CSP: %q", csp)
	}
	if _, lb := get(t, ts.URL+"/"); !strings.Contains(lb, `href="/privacy"`) {
		t.Error("žebříček neodkazuje na zásady")
	}
}

func TestPersonalTapIsNotAMiss(t *testing.T) {
	clock := &testClock{t: t1111}
	ts := newTestServerWithClock(t, clock)
	tok := register(t, ts, "ab", 0)
	slot := getSlots(t, ts.URL, tok).Slots[2]
	clock.t = clockOf(t, t1111, slot.Time)
	for i := 0; i < 5; i++ { // pětkrát v osobní minutě: 1× zachycení, pak 409, nikdy 422 ani cooldown
		code, _, out := catchAt(t, ts.URL, tok, nil)
		if (i == 0 && code != 201) || (i > 0 && code != 409) {
			t.Fatalf("#%d: %d %s", i, code, out)
		}
	}
}

func luckyMinute(m string) (string, bool) {
	p, ok := game.Classify(m)
	return string(p), ok
}
