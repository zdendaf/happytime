package game

import (
	"slices"
	"testing"
	"time"
)

func TestClassifySecond(t *testing.T) {
	tests := []struct {
		clock string
		want  SecondPattern
		ok    bool
	}{
		{"00:00:00", SecRepeating, true},
		{"11:11:11", SecRepeating, true},
		{"22:22:22", SecRepeating, true},
		{"07:07:07", SecTwin, true},
		{"13:13:13", SecTwin, true},
		{"11:22:33", SecPairs, true},
		{"00:11:22", SecPairs, true},
		{"11:11:00", SecPairs, true},
		{"15:00:00", SecRound, true},
		{"01:23:45", SecSequence, true},
		{"12:34:56", SecSequence, true},
		{"12:33:21", "", false}, // palindrom, ale 12:33 není šťastná minuta
		{"11:11:12", "", false},
		{"11:11:60", "", false},
		{"25:00:00", "", false},
		{"11:11", "", false},
	}
	for _, tt := range tests {
		got, ok := ClassifySecond(tt.clock)
		if got != tt.want || ok != tt.ok {
			t.Errorf("ClassifySecond(%q) = %q, %v; want %q, %v", tt.clock, got, ok, tt.want, tt.ok)
		}
	}
}

// Palindrom uvnitř šťastné minuty: 01:11:10 (minuta 01:11 je „tři stejné číslice“).
func TestClassifySecondPalindrome(t *testing.T) {
	if p, ok := ClassifySecond("01:11:10"); !ok || p != SecPalindrome {
		t.Fatalf("01:11:10 = %q, %v", p, ok)
	}
}

func TestLuckySecondsCount(t *testing.T) {
	const want = 184
	got := LuckySeconds()
	if len(got) != want {
		t.Fatalf("šťastných sekund denně: %d, spec očekává %d", len(got), want)
	}
	for _, c := range got {
		if _, ok := Classify(c[:5]); !ok {
			t.Fatalf("%s leží mimo šťastnou minutu", c)
		}
	}
}

func TestSecondsMultiplier(t *testing.T) {
	tests := []struct {
		name   string
		minute string
		sec    int
		want   int
	}{
		{"přesně repeating", "11:11", 11, 3},
		{"tolerance před", "11:11", 10, 3},
		{"tolerance po", "11:11", 12, 3},
		{"mimo toleranci", "11:11", 13, 1},
		{"překryv oken: 11:11:11 (×3) vs 11:11:00 až :55 (×2)", "11:11", 22, 2},
		{"pairs 11:22:33", "11:22", 33, 2},
		{"round v sekundě 0", "15:00", 0, 2},
		{"round v toleranci 1", "15:00", 1, 2},
		{"round mimo toleranci", "15:00", 2, 1},
		{"tolerance po konci minuty: 12:34:59 není šťastná", "12:34", 60, 1},
		{"minuta bez šťastné sekundy", "12:34", 30, 1},
		{"sequence 12:34:56", "12:34", 56, 2},
		{"po hranici minuty sekunda 60", "11:11", 60, 1},
		{"11:11:55 ×2 v toleranci", "11:11", 56, 2},
	}
	for _, tt := range tests {
		if got, _, _ := SecondsMultiplier(tt.minute, tt.sec); got != tt.want {
			t.Errorf("%s: SecondsMultiplier(%s, %d) = %d, want %d", tt.name, tt.minute, tt.sec, got, tt.want)
		}
	}
}

func TestDayMultiplier(t *testing.T) {
	tests := []struct {
		date, minute string
		want         int
		reason       DayReason
	}{
		{"2026-01-01", "", 2, DaySameDigits}, // 1.1. je zároveň svátek; platí první důvod
		{"2026-02-02", "", 2, DaySameDigits},
		{"2026-12-12", "", 2, DaySameDigits},
		{"2026-12-12", "12:12", 3, DayDateTimeMatch},
		{"2026-12-12", "12:13", 2, DaySameDigits},
		{"2026-12-12", "11:11", 2, DaySameDigits},
		{"2026-01-10", "", 2, DayPalindrome},
		{"2026-02-20", "", 2, DayPalindrome},
		{"2026-03-30", "", 2, DayPalindrome},
		{"2026-10-01", "", 2, DayPalindrome},
		{"2026-12-21", "", 2, DayPalindrome},
		{"2026-11-11", "11:11", 3, DayDateTimeMatch},
		{"2026-05-01", "", 2, DayHoliday},
		{"2026-05-08", "", 2, DayHoliday},
		{"2026-07-05", "", 2, DayHoliday},
		{"2026-07-06", "", 2, DayHoliday},
		{"2026-09-28", "", 2, DayHoliday},
		{"2026-10-28", "", 2, DayHoliday},
		{"2026-11-17", "", 2, DayHoliday},
		{"2026-12-24", "", 2, DayHoliday},
		{"2026-12-25", "", 2, DayHoliday},
		{"2026-12-26", "", 2, DayHoliday},
		{"2026-06-15", "", 1, ""},
		{"2026-12-20", "", 1, ""},
		{"2024-02-29", "", 1, ""}, // přestupný den není šťastný
		{"2024-03-01", "", 1, ""},
		{"2026-12-31", "", 1, ""},
		{"2026-03-07", "07:03", 1, ""}, // 07:03 není šťastná minuta, shoda se neuplatní
		{"2026-03-07", "", 1, ""},
		{"2026-01-22", "22:01", 1, ""}, // 22:01 není šťastná minuta
		{"2026-11-22", "22:11", 3, DayDateTimeMatch},
		// SPEC-2.1: shoda i s tvarem MM:DD
		{"2026-12-21", "21:12", 3, DayDateTimeMatch}, // DD:MM
		{"2026-12-21", "12:21", 3, DayDateTimeMatch}, // MM:DD
		{"2026-11-22", "11:22", 3, DayDateTimeMatch}, // MM:DD, 11:22 je šťastná minuta
		{"2026-03-12", "12:03", 1, ""},               // 12:03 není šťastná minuta
		{"2026-12-24", "12:24", 2, DayHoliday},       // 12:24 šťastná není, platí násobek dne
		{"2026-12-24", "12:34", 2, DayHoliday},       // šťastná, ale s datem nesouvisí
		{"neplatné", "", 1, ""},
	}
	for _, tt := range tests {
		got, reason := DayMultiplier(tt.date, tt.minute)
		if got != tt.want || reason != tt.reason {
			t.Errorf("DayMultiplier(%q, %q) = %d, %q; want %d, %q", tt.date, tt.minute, got, reason, tt.want, tt.reason)
		}
	}
}

func TestLuckyDays(t *testing.T) {
	for _, year := range []int{2026, 2024, 2000, 2099} {
		days := LuckyDays(year)
		if !slices.IsSortedFunc(days, func(a, b LuckyDay) int {
			if a.Date < b.Date {
				return -1
			} else if a.Date > b.Date {
				return 1
			}
			return 0
		}) {
			t.Errorf("%d: dny nejsou seřazené", year)
		}
		// 12 × DD=MM, 5 palindromů navíc (11.11. je už mezi DD=MM), 10 svátků navíc (1.1. je mezi DD=MM)
		set := map[string]DayReason{}
		for _, d := range days {
			if d.Multiplier != 2 {
				t.Errorf("%d: %s násobek %d", year, d.Date, d.Multiplier)
			}
			set[d.Date] = d.Reason
		}
		if got := len(days); got != 12+5+10 {
			t.Errorf("%d: počet šťastných dní %d, čekáno 27", year, got)
		}
		if set[time.Date(year, 12, 24, 0, 0, 0, 0, time.UTC).Format("2006-01-02")] != DayHoliday {
			t.Errorf("%d: Štědrý den chybí", year)
		}
	}
	// hranice roku
	d := LuckyDays(2026)
	if d[0].Date != "2026-01-01" || d[len(d)-1].Date != "2026-12-26" {
		t.Errorf("hranice roku: %v ... %v", d[0], d[len(d)-1])
	}
}

func TestPersonalMultiplierTenths(t *testing.T) {
	week := 7 * 24 * time.Hour
	tests := []struct {
		age  time.Duration
		want int
	}{
		{-time.Hour, 10},
		{0, 10},
		{week - time.Second, 10},
		{week, 11},
		{19 * week, 29},
		{20 * week, 30},
		{21 * week, 30},
		{1000 * week, 30},
	}
	for _, tt := range tests {
		if got := PersonalMultiplierTenths(tt.age); got != tt.want {
			t.Errorf("PersonalMultiplierTenths(%v) = %d, want %d", tt.age, got, tt.want)
		}
	}
}

func TestPersonalSecondsMultiplier(t *testing.T) {
	for sec, want := range map[int]int{29: 1, 30: 2, 31: 2, 32: 2, 33: 1, 60: 1} {
		if got := PersonalSecondsMultiplier(31, sec); got != want {
			t.Errorf("slot 31, sec %d = %d, want %d", sec, got, want)
		}
	}
	if PersonalSecondsMultiplier(59, 60) != 2 { // tolerance po konci minuty
		t.Error("slot :59 a sekunda 60 má dát ×2")
	}
}

func TestTotalRounding(t *testing.T) {
	tests := []struct {
		name                          string
		base, sec, day, personal, use int
		want                          int
	}{
		{"běžná: 100 × 1,5", 100, 1, 1, 10, 15, 150},
		{"běžná: všechny vrstvy 100×3×3×2", 100, 3, 3, 10, 20, 1800},
		{"osobní 0 týdnů", 30, 1, 1, 10, 10, 30},
		{"osobní 1,1 → 33", 30, 1, 1, 11, 10, 33},
		{"osobní 1,7 → 51", 30, 1, 1, 17, 10, 51},
		{"osobní max ×3 se sekundou", 30, 2, 1, 30, 10, 180},
		{"osobní maximum ×2 ×3 ×2", 30, 2, 3, 30, 20, 1080},
		{"půl bodu nahoru: 30 × 1,1 × 0,5 = 16,5 → 17", 30, 1, 1, 11, 5, 17},
		{"půl bodu: 30 × 1,3 × 1,5 = 58,5 → 59", 30, 1, 1, 13, 15, 59},
		{"pod půlkou dolů: 30 × 1,1 × 1,5 = 49,5 → 50", 30, 1, 1, 11, 15, 50},
		{"×0,5 usage u 20 b.", 20, 1, 1, 10, 5, 10},
	}
	for _, tt := range tests {
		if got := Total(tt.base, tt.sec, tt.day, tt.personal, tt.use); got != tt.want {
			t.Errorf("%s: Total = %d, want %d", tt.name, got, tt.want)
		}
	}
}

func TestDrawSlot(t *testing.T) {
	seq := 0
	intn := func(n int) int { seq = (seq*7919 + 13) % 1000003; return seq % n }
	taken := map[int]bool{}
	for i := 0; i < 5000; i++ {
		sod, ok := DrawSlot(intn, taken)
		if !ok {
			t.Fatal("losování selhalo")
		}
		if sod < 6*3600 || sod >= 24*3600 {
			t.Fatalf("mimo 6:00–23:59:59: %d", sod)
		}
		if _, lucky := Classify(SlotMinute(sod)); lucky {
			t.Fatalf("%s je šťastná minuta", SlotClock(sod))
		}
	}
	// vyloučená minuta se nikdy nevylosuje
	for m := 6 * 60; m < 24*60; m++ {
		taken[m] = true
	}
	taken[7*60+42] = false
	sod, ok := DrawSlot(intn, taken)
	if !ok || SlotMinute(sod) != "07:42" {
		t.Fatalf("zbývá jen 07:42, vylosováno %s ok=%v", SlotClock(sod), ok)
	}
	taken[7*60+42] = true
	if _, ok := DrawSlot(intn, taken); ok {
		t.Fatal("bez volné minuty musí selhat")
	}
}

func TestSlotFormatting(t *testing.T) {
	sod := 7*3600 + 42*60 + 18
	if SlotClock(sod) != "07:42:18" || SlotMinute(sod) != "07:42" {
		t.Fatalf("%s %s", SlotClock(sod), SlotMinute(sod))
	}
	if m, ok := MinuteOfDay("07:42"); !ok || m != 462 {
		t.Fatalf("MinuteOfDay = %d %v", m, ok)
	}
	if _, ok := MinuteOfDay("24:00"); ok {
		t.Fatal("24:00 není platná minuta")
	}
}

func TestDateMinutes(t *testing.T) {
	tests := []struct {
		date string
		want []string
	}{
		{"2026-12-21", []string{"21:12", "12:21"}},
		{"2026-03-15", []string{"15:03", "03:15"}},
		{"2026-01-01", []string{"01:01"}}, // DD = MM: jedna datová minuta
		{"2026-12-12", []string{"12:12"}},
		{"2026-11-11", []string{"11:11"}},
		{"2026-12-23", []string{"23:12", "12:23"}}, // DD = 23 ještě platí
		{"2026-12-24", []string{"12:24"}},          // DD > 23: jen MM:DD
		{"2026-01-31", []string{"01:31"}},
		{"2026-10-31", []string{"10:31"}},
		{"2024-02-29", []string{"02:29"}}, // přestupný den
		{"2026-02-28", []string{"02:28"}},
		{"2026-09-30", []string{"09:30"}},
		{"2026-01-09", []string{"09:01", "01:09"}},
		{"neplatné", nil},
		{"2026-02-30", nil},
		{"2025-02-29", nil}, // nepřestupný rok
		{"", nil},
	}
	for _, tt := range tests {
		if got := DateMinutes(tt.date); !slices.Equal(got, tt.want) {
			t.Errorf("DateMinutes(%q) = %v; want %v", tt.date, got, tt.want)
		}
	}
}

// Pro každý den roku (obyčejný i přestupný) jsou datové minuty 1 nebo 2, platné a bez duplicit.
func TestDateMinutesEveryDayOfYear(t *testing.T) {
	for _, year := range []int{2026, 2024} {
		for d := time.Date(year, 1, 1, 0, 0, 0, 0, time.UTC); d.Year() == year; d = d.AddDate(0, 0, 1) {
			date := d.Format("2006-01-02")
			got := DateMinutes(date)
			want := 2
			if d.Day() > 23 || d.Day() == int(d.Month()) {
				want = 1
			}
			if len(got) != want {
				t.Fatalf("%s: %v, čekám %d minut", date, got, want)
			}
			for _, m := range got {
				if _, ok := MinuteOfDay(m); !ok {
					t.Fatalf("%s: neplatná minuta %q", date, m)
				}
				if !IsDateMinute(date, m) {
					t.Fatalf("%s: IsDateMinute(%q) = false", date, m)
				}
			}
		}
	}
	if IsDateMinute("2026-12-21", "21:13") || IsDateMinute("neplatné", "21:12") {
		t.Error("IsDateMinute vrací true pro cizí minutu nebo neplatné datum")
	}
}

func TestDateMinuteScore(t *testing.T) {
	tests := []struct {
		name, date string
		usage      int
		want       int
	}{
		{"obyčejný den", "2026-03-15", 10, 30},
		{"obyčejný den, telefon ×2", "2026-03-15", 20, 60},
		{"obyčejný den, telefon ×1,5", "2026-03-15", 15, 45},
		{"šťastný den ×2", "2026-02-20", 10, 60}, // palindrom DDMM
		{"svátek ×2", "2026-12-24", 10, 60},
		{"DD = MM ×2 bez shody data a času", "2026-12-12", 10, 60},
	}
	for _, tt := range tests {
		day, _ := DateDayMultiplier(tt.date)
		if got := Total(DateBase, 1, day, 10, tt.usage); got != tt.want {
			t.Errorf("%s: %d, čekám %d", tt.name, got, tt.want)
		}
	}
	// datová minuta, která je šťastná, se počítá jako šťastná se shodou data a času ×3
	day, reason := DayMultiplier("2026-12-21", "21:12")
	if p, _ := Classify("21:12"); p != Palindrome || day != 3 || reason != DayDateTimeMatch {
		t.Errorf("21:12 dne 21.12.: %v ×%d %s", p, day, reason)
	}
}

func TestParseSlotTime(t *testing.T) {
	tests := []struct {
		in      string
		sod     int
		seconds bool
		ok      bool
	}{
		{"07:42", 7*3600 + 42*60, false, true},
		{"07:42:18", 7*3600 + 42*60 + 18, true, true},
		{"23:59:59", 86399, true, true},
		{"00:00", 0, false, true},
		{"7:42", 0, false, false},
		{"07:42:1", 0, false, false},
		{"24:00", 0, false, false},
		{"12:60", 0, false, false},
		{"12:30:60", 0, false, false},
		{"12.30", 0, false, false},
		{"12:3a", 0, false, false},
		{" 12:30", 0, false, false},
		{"+2:30", 0, false, false},
		{"", 0, false, false},
		{"12:30:00:00", 0, false, false},
	}
	for _, tt := range tests {
		sod, sec, ok := ParseSlotTime(tt.in)
		if ok != tt.ok || (ok && (sod != tt.sod || sec != tt.seconds)) {
			t.Errorf("ParseSlotTime(%q) = %d, %v, %v; want %d, %v, %v", tt.in, sod, sec, ok, tt.sod, tt.seconds, tt.ok)
		}
	}
}

func TestSlotMinuteAllowed(t *testing.T) {
	tests := []struct {
		minute string
		want   bool
	}{
		{"06:00", false}, {"05:59", false}, {"00:00", false}, {"07:42", true}, {"23:59", true},
		{"11:11", false}, {"12:34", false}, {"15:00", false}, {"21:12", false}, {"06:01", true},
	}
	for _, tt := range tests {
		m, _ := MinuteOfDay(tt.minute)
		if got := SlotMinuteAllowed(m); got != tt.want {
			t.Errorf("SlotMinuteAllowed(%s) = %v; want %v", tt.minute, got, tt.want)
		}
	}
	if SlotMinuteAllowed(-1) || SlotMinuteAllowed(24*60) {
		t.Error("minuty mimo den musí být zakázané")
	}
}

func TestYearMinute(t *testing.T) {
	tests := []struct {
		year int
		want string
		ok   bool
	}{
		{2000, "20:00", true}, {2026, "20:26", true}, {2031, "20:31", true}, {2059, "20:59", true},
		{2060, "", false}, {2099, "", false}, {2100, "21:00", true}, {2159, "21:59", true},
		{2160, "", false}, {2359, "23:59", true}, {2400, "", false}, {999, "09:99", false}, {-1, "", false},
	}
	for _, tt := range tests {
		got, ok := YearMinute(tt.year)
		if ok != tt.ok || (ok && got != tt.want) {
			t.Errorf("YearMinute(%d) = %q, %v; čekám %q, %v", tt.year, got, ok, tt.want, tt.ok)
		}
	}
	if m, ok := YearMinuteOf("2026-12-21"); !ok || m != "20:26" {
		t.Errorf("YearMinuteOf = %q, %v", m, ok)
	}
	if _, ok := YearMinuteOf("neplatne"); ok {
		t.Error("neplatné datum nemá minutu z roku")
	}
}

func TestIsYearMinute(t *testing.T) {
	tests := []struct {
		name, date, minute string
		want               bool
	}{
		{"2026 každý den", "2026-12-19", "20:26", true},
		{"2026 i na šťastný den", "2026-12-21", "20:26", true},
		{"jiná minuta", "2026-12-19", "20:27", false},
		{"rok 2060 nemá minutu z roku", "2060-12-19", "20:26", false},
		{"šťastná minuta z roku (2020 → 20:20) je šťastná, ne roční", "2020-06-15", "20:20", false},
		{"minuta z roku shodná s datem (20.12.2012) je datová", "2012-12-20", "20:12", false},
		{"neplatné datum", "x", "20:26", false},
	}
	for _, tt := range tests {
		if got := IsYearMinute(tt.date, tt.minute); got != tt.want {
			t.Errorf("%s: IsYearMinute(%s, %s) = %v", tt.name, tt.date, tt.minute, got)
		}
	}
	// skóre: 15 b. × násobek dne × telefon
	day, _ := DateDayMultiplier("2026-12-24")
	if got := Total(YearBase, 1, day, 10, 10); got != 30 {
		t.Errorf("svátek: %d", got)
	}
	if got := Total(YearBase, 1, 1, 10, 15); got != 23 { // 15 × 1,5 = 22,5 → 23
		t.Errorf("telefon ×1,5: %d", got)
	}
}
