package game

// Vrstvy Šťastného času 2.0 (SPEC-2.0.md): šťastné sekundy, šťastné dny a osobní čísla.
// Všechny násobky se násobí a zaokrouhluje se jednou na konci (Total).

import (
	"fmt"
	"strconv"
	"time"
)

// Personal je hodnota `pattern` u zachycení osobní minuty (slotu).
const Personal Pattern = "personal"

// PersonalBase je základ bodů za osobní minutu.
const PersonalBase = 30

// Date je hodnota `pattern` u zachycení datové minuty, která není šťastná (SPEC-2.1.md §2).
const Date Pattern = "date"

// DateBase je základ bodů za datovou minutu, která není šťastná.
const DateBase = 30

// Year je hodnota `pattern` u zachycení minuty z roku (SPEC-2.4.md), která není šťastná,
// osobní ani datová.
const Year Pattern = "year"

// YearBase je základ bodů za minutu z roku.
const YearBase = 15

// --- Sekundy ---

// SecondPattern je vzor šťastné sekundy HH:MM:SS (nad šesti číslicemi).
type SecondPattern string

const (
	SecRepeating  SecondPattern = "repeating"  // všech 6 číslic stejných: 11:11:11
	SecTwin       SecondPattern = "twin"       // HH = MM = SS: 07:07:07
	SecPalindrome SecondPattern = "palindrome" // d1d2d3 = d6d5d4
	SecPairs      SecondPattern = "pairs"      // aabbcc: 11:22:33
	SecRound      SecondPattern = "round"      // MM = SS = 00: 15:00:00
	SecSequence   SecondPattern = "sequence"   // souvislá řada o kroku +1: 01:23:45
)

// secondOrder určuje přednost při shodě víc pravidel; secondMultipliers jsou násobky
// (výchozí hodnoty, ladí se jen tady). Při shodě platí nejvyšší násobek.
var (
	secondOrder       = []SecondPattern{SecRepeating, SecTwin, SecPalindrome, SecPairs, SecRound, SecSequence}
	secondMultipliers = map[SecondPattern]int{
		SecRepeating:  3,
		SecTwin:       2,
		SecPalindrome: 2,
		SecPairs:      2,
		SecRound:      2,
		SecSequence:   2,
	}
)

// SecondTolerance je tolerance (v sekundách) kolem šťastné sekundy na každou stranu.
const SecondTolerance = 1

// ClassifySecond vrací vzor sekundy "HH:MM:SS"; ok je false, pokud sekunda není šťastná.
// Sekundová vrstva platí jen uvnitř šťastné minuty.
func ClassifySecond(clock string) (p SecondPattern, ok bool) {
	if len(clock) != 8 || clock[2] != ':' || clock[5] != ':' {
		return "", false
	}
	if _, err := time.Parse("15:04:05", clock); err != nil {
		return "", false
	}
	if _, lucky := Classify(clock[:5]); !lucky {
		return "", false
	}
	d := [6]int{
		int(clock[0] - '0'), int(clock[1] - '0'), int(clock[3] - '0'),
		int(clock[4] - '0'), int(clock[6] - '0'), int(clock[7] - '0'),
	}
	for _, p := range secondOrder {
		if matchesSecond(p, d) {
			return p, true
		}
	}
	return "", false
}

func matchesSecond(p SecondPattern, d [6]int) bool {
	switch p {
	case SecRepeating:
		for _, x := range d[1:] {
			if x != d[0] {
				return false
			}
		}
		return true
	case SecTwin:
		return d[0] == d[2] && d[1] == d[3] && d[2] == d[4] && d[3] == d[5]
	case SecPalindrome:
		return d[0] == d[5] && d[1] == d[4] && d[2] == d[3]
	case SecPairs:
		return d[0] == d[1] && d[2] == d[3] && d[4] == d[5]
	case SecRound:
		return d[2] == 0 && d[3] == 0 && d[4] == 0 && d[5] == 0
	case SecSequence:
		for i := 1; i < 6; i++ {
			if d[i]-d[i-1] != 1 {
				return false
			}
		}
		return true
	}
	return false
}

// LuckySeconds vrací všechny šťastné sekundy dne ("HH:MM:SS") ve vzestupném pořadí.
func LuckySeconds() []string {
	var out []string
	for h := 0; h < 24; h++ {
		for m := 0; m < 60; m++ {
			for s := 0; s < 60; s++ {
				c := fmt.Sprintf("%02d:%02d:%02d", h, m, s)
				if _, ok := ClassifySecond(c); ok {
					out = append(out, c)
				}
			}
		}
	}
	return out
}

// SecondsMultiplier vrací násobek za sekundu pro minutu "HH:MM" a určenou sekundu sec
// (sekundy od začátku minuty; 0–59, v toleranci po konci minuty i 60–64). Bonus získá
// okamžik v toleranci ±SecondTolerance od šťastné sekundy S téže minuty; překrývají-li se
// okna dvou sekund, platí vyšší násobek. Bez šťastné sekundy 1.
func SecondsMultiplier(minute string, sec int) (mult int, p SecondPattern, ok bool) {
	mult = 1
	for s := max(sec-SecondTolerance, 0); s <= min(sec+SecondTolerance, 59); s++ {
		sp, lucky := ClassifySecond(fmt.Sprintf("%s:%02d", minute, s))
		if lucky && secondMultipliers[sp] > mult {
			mult, p, ok = secondMultipliers[sp], sp, true
		}
	}
	return mult, p, ok
}

// --- Šťastné dny ---

// DayReason je důvod násobku dne (shodné s enum v API).
type DayReason string

const (
	DaySameDigits    DayReason = "same_digits"     // DD = MM
	DayPalindrome    DayReason = "palindrome"      // DDMM je palindrom
	DayHoliday       DayReason = "holiday"         // státní svátek, Štědrý den
	DayDateTimeMatch DayReason = "date_time_match" // HH:MM šťastné minuty = DD:MM nebo MM:DD data
)

// Násobky dne.
const (
	DayMultiplierBasic     = 2
	DayMultiplierTimeMatch = 3
)

// holidays jsou státní svátky a Štědrý den jako {měsíc, den}; změny platí od dalšího nasazení.
var holidays = map[[2]int]bool{
	{1, 1}: true, {5, 1}: true, {5, 8}: true, {7, 5}: true, {7, 6}: true, {9, 28}: true,
	{10, 28}: true, {11, 17}: true, {12, 24}: true, {12, 25}: true, {12, 26}: true,
}

// DayMultiplier vrací násobek dne pro lokální datum "YYYY-MM-DD" a zachycenou minutu
// "HH:MM" (prázdná = bez minuty). Platí nejvyšší jeden násobek. Shoda data a času
// (×3) nahrazuje ×2 a týká se jen šťastné minuty. Neplatné datum dává ×1.
func DayMultiplier(date, minute string) (mult int, reason DayReason) {
	d, err := time.Parse("2006-01-02", date)
	if err != nil {
		return 1, ""
	}
	return dayMultiplier(d, minute)
}

func dayMultiplier(d time.Time, minute string) (int, DayReason) {
	day, month := d.Day(), int(d.Month())
	if minute != "" {
		_, lucky := Classify(minute)
		if lucky && (minute == fmt.Sprintf("%02d:%02d", day, month) || minute == fmt.Sprintf("%02d:%02d", month, day)) {
			return DayMultiplierTimeMatch, DayDateTimeMatch
		}
	}
	switch ddmm := fmt.Sprintf("%02d%02d", day, month); {
	case day == month:
		return DayMultiplierBasic, DaySameDigits
	case ddmm[0] == ddmm[3] && ddmm[1] == ddmm[2]:
		return DayMultiplierBasic, DayPalindrome
	case holidays[[2]int{month, day}]:
		return DayMultiplierBasic, DayHoliday
	}
	return 1, ""
}

// LuckyDay je šťastný den roku (bez shody data a času, ta závisí na minutě).
type LuckyDay struct {
	Date       string
	Multiplier int
	Reason     DayReason
}

// LuckyDays vrací šťastné dny roku year ve vzestupném pořadí.
func LuckyDays(year int) []LuckyDay {
	var out []LuckyDay
	for d := time.Date(year, 1, 1, 0, 0, 0, 0, time.UTC); d.Year() == year; d = d.AddDate(0, 0, 1) {
		if m, r := dayMultiplier(d, ""); m > 1 {
			out = append(out, LuckyDay{Date: d.Format("2006-01-02"), Multiplier: m, Reason: r})
		}
	}
	return out
}

// --- Datové minuty (SPEC-2.1.md §2) ---

// DateMinutes vrací datové minuty lokálního data "YYYY-MM-DD": "DD:MM" (jen pro DD ≤ 23)
// a "MM:DD" (vždy), bez duplicit, v tomto pořadí. Neplatné datum dává nil.
func DateMinutes(date string) []string {
	d, err := time.Parse("2006-01-02", date)
	if err != nil {
		return nil
	}
	day, month := d.Day(), int(d.Month())
	var out []string
	if day <= 23 {
		out = append(out, fmt.Sprintf("%02d:%02d", day, month))
	}
	if md := fmt.Sprintf("%02d:%02d", month, day); len(out) == 0 || out[0] != md {
		out = append(out, md)
	}
	return out
}

// IsDateMinute říká, zda je minuta "HH:MM" datovou minutou lokálního data "YYYY-MM-DD".
func IsDateMinute(date, minute string) bool {
	for _, m := range DateMinutes(date) {
		if m == minute {
			return true
		}
	}
	return false
}

// --- Minuta z roku (SPEC-2.4.md) ---

// YearMinute vrací minutu z roku: "HH:MM" z první a poslední dvojice číslic roku (2026 → "20:26").
// Rok bez platného času (HH > 23 nebo MM > 59, např. 2060) minutu z roku nemá.
func YearMinute(year int) (string, bool) {
	h, m := year/100, year%100
	if year < 0 || h > 23 || m > 59 {
		return "", false
	}
	return fmt.Sprintf("%02d:%02d", h, m), true
}

// YearMinuteOf vrací minutu z roku pro lokální datum "YYYY-MM-DD". Neplatné datum dává false.
func YearMinuteOf(date string) (string, bool) {
	d, err := time.Parse("2006-01-02", date)
	if err != nil {
		return "", false
	}
	return YearMinute(d.Year())
}

// IsYearMinute říká, zda je minuta "HH:MM" minutou z roku data "YYYY-MM-DD" a zároveň není ani
// šťastná, ani datová minuta toho dne (přednost podle SPEC-2.4.md §2.4: šťastná > osobní > datová > rok;
// osobní minutu zná jen server podle slotů hráče, řeší se při klasifikaci zachycení).
func IsYearMinute(date, minute string) bool {
	ym, ok := YearMinuteOf(date)
	if !ok || ym != minute {
		return false
	}
	if _, lucky := Classify(minute); lucky {
		return false
	}
	return !IsDateMinute(date, minute)
}

// DateDayMultiplier vrací násobek dne pro datovou minutu, která není šťastná. Shoda data
// a času (×3) se na ni nevztahuje, ta platí jen pro šťastné minuty.
func DateDayMultiplier(date string) (mult int, reason DayReason) {
	return DayMultiplier(date, "")
}

// --- Osobní čísla (sloty) ---

const (
	SlotCount         = 3
	slotFromMinute    = 6 * 60 // sloty leží od 6:00:00 do 23:59:59
	slotWeek          = 7 * 24 * time.Hour
	personalMaxTenths = 30 // strop ×3,0
)

// PersonalMultiplierTenths vrací osobní násobek slotu v desetinách:
// min(3,0; 1,0 + 0,1 × týdnů), kde týdnů = floor(stáří / 7 dní).
func PersonalMultiplierTenths(age time.Duration) int {
	if age < 0 {
		age = 0
	}
	return int(min(int64(10)+int64(age/slotWeek), personalMaxTenths))
}

// PersonalSecondsMultiplier vrací ×2, pokud určená sekunda sec (od začátku minuty slotu)
// leží v toleranci ±SecondTolerance od přesné sekundy slotu slotSec, jinak ×1.
func PersonalSecondsMultiplier(slotSec, sec int) int {
	if sec >= slotSec-SecondTolerance && sec <= slotSec+SecondTolerance {
		return 2
	}
	return 1
}

// SlotMinute vrací minutu slotu "HH:MM" z jeho sekundy dne.
func SlotMinute(secondOfDay int) string {
	return fmt.Sprintf("%02d:%02d", secondOfDay/3600, secondOfDay%3600/60)
}

// SlotClock vrací čas slotu "HH:MM:SS" z jeho sekundy dne.
func SlotClock(secondOfDay int) string {
	return fmt.Sprintf("%02d:%02d:%02d", secondOfDay/3600, secondOfDay%3600/60, secondOfDay%60)
}

// MinuteOfDay vrací minutu dne (0–1439) z "HH:MM" nebo false.
func MinuteOfDay(minute string) (int, bool) {
	if len(minute) != 5 || minute[2] != ':' {
		return 0, false
	}
	h, err1 := strconv.Atoi(minute[:2])
	m, err2 := strconv.Atoi(minute[3:])
	if err1 != nil || err2 != nil || h > 23 || m > 59 {
		return 0, false
	}
	return h*60 + m, true
}

// SlotMinuteAllowed říká, zda smí minuta dne (0–1439) být minutou slotu: leží v 6:00–23:59
// a není šťastná.
func SlotMinuteAllowed(minuteOfDay int) bool {
	if minuteOfDay < slotFromMinute || minuteOfDay >= 24*60 {
		return false
	}
	_, lucky := Classify(fmt.Sprintf("%02d:%02d", minuteOfDay/60, minuteOfDay%60))
	return !lucky
}

// ParseSlotTime rozebere ručně zadaný čas slotu "HH:MM" nebo "HH:MM:SS" (přesně dvě číslice
// v každé části). Bez sekund je hasSeconds false a secondOfDay je začátek minuty.
func ParseSlotTime(s string) (secondOfDay int, hasSeconds, ok bool) {
	layout := ""
	switch len(s) {
	case 5:
		layout = "15:04"
	case 8:
		layout = "15:04:05"
		hasSeconds = true
	default:
		return 0, false, false
	}
	for i := 0; i < len(s); i++ {
		if (i%3 == 2) != (s[i] == ':') || (s[i] != ':' && (s[i] < '0' || s[i] > '9')) {
			return 0, false, false
		}
	}
	t, err := time.Parse(layout, s)
	if err != nil {
		return 0, false, false
	}
	return t.Hour()*3600 + t.Minute()*60 + t.Second(), hasSeconds, true
}

// DrawSlot rovnoměrně vylosuje sekundu dne slotu (6:00:00–23:59:59) v minutě, která není
// šťastná a není v taken (klíč = minuta dne). intn(n) vrací náhodné číslo z [0, n).
// ok je false, pokud už nezbývá žádná minuta.
func DrawSlot(intn func(n int) int, taken map[int]bool) (secondOfDay int, ok bool) {
	var minutes []int
	for m := slotFromMinute; m < 24*60; m++ {
		if taken[m] {
			continue
		}
		if _, lucky := Classify(fmt.Sprintf("%02d:%02d", m/60, m%60)); !lucky {
			minutes = append(minutes, m)
		}
	}
	if len(minutes) == 0 {
		return 0, false
	}
	return minutes[intn(len(minutes))]*60 + intn(60), true
}

// --- Body celkem ---

// Total vrací výsledné body = round(base × sec × day × personal × usage). Osobní
// a usage násobek jsou v desetinách (běžná minuta má personalTenths = 10), takže
// se počítá celočíselně a zaokrouhluje jednou na konci (0,5 nahoru).
func Total(base, secMult, dayMult, personalTenths, usageTenths int) int {
	return (base*secMult*dayMult*personalTenths*usageTenths + 50) / 100
}
