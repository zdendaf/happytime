// Package game obsahuje herní pravidla: které minuty dne jsou šťastné a kolik bodů
// za ně hráč dostane. Žádná závislost na HTTP ani DB.
//
// Šťastné minuty se neukládají jako seznam, ale odvozují se z číslic času HH:MM
// pravidly níže. Minuta, která splňuje víc pravidel, dostane vzor s nejvyšším skóre.
package game

import (
	"errors"
	"fmt"
	"time"
)

// Pattern je typ vzoru číslic šťastné minuty (shodné s enum v API).
type Pattern string

const (
	Repeating  Pattern = "repeating"  // všechny číslice stejné: 11:11
	Sequence   Pattern = "sequence"   // postupka s krokem ±1 nebo ±2: 12:34, 13:57
	Palindrome Pattern = "palindrome" // abba: 12:21
	Pairs      Pattern = "pairs"      // aabb: 11:22
	Twin       Pattern = "twin"       // hodiny = minuty: 13:13
	Triple     Pattern = "triple"     // tři stejné číslice: 20:22
	Round      Pattern = "round"      // celá hodina: 15:00
)

// patternScores jsou body za vzor; čím vzácnější vzor, tím víc. Pořadí v patternOrder
// určuje přednost při shodě víc pravidel.
var (
	patternOrder  = []Pattern{Repeating, Sequence, Palindrome, Pairs, Twin, Triple, Round}
	patternScores = map[Pattern]int{
		Repeating:  100,
		Sequence:   80,
		Palindrome: 60,
		Pairs:      50,
		Twin:       40,
		Triple:     30,
		Round:      20,
	}
)

// UsageWindowMinutes je délka okna, za které hráč hlásí používání telefonu.
const UsageWindowMinutes = 60

var (
	// ErrUnknownPattern značí vzor, který hra nezná.
	ErrUnknownPattern = errors.New("unknown pattern")
	// ErrNegativeUsage značí zápornou hodnotu používání.
	ErrNegativeUsage = errors.New("usage must not be negative")
)

// LuckyMinute je minuta v lokálním čase hráče (HH:MM) a její vzor.
type LuckyMinute struct {
	Minute  string
	Pattern Pattern
}

// Classify vrací vzor minuty "HH:MM"; ok je false, pokud minuta není šťastná
// (nebo není platný čas ve tvaru HH:MM).
func Classify(minute string) (p Pattern, ok bool) {
	if len(minute) != 5 || minute[2] != ':' {
		return "", false
	}
	if _, err := time.Parse("15:04", minute); err != nil {
		return "", false
	}
	d := [4]int{int(minute[0] - '0'), int(minute[1] - '0'), int(minute[3] - '0'), int(minute[4] - '0')}

	for _, p := range patternOrder {
		if matches(p, d) {
			return p, true
		}
	}
	return "", false
}

func matches(p Pattern, d [4]int) bool {
	switch p {
	case Repeating:
		return d[0] == d[1] && d[1] == d[2] && d[2] == d[3]
	case Sequence:
		step := d[1] - d[0]
		if step != 1 && step != -1 && step != 2 && step != -2 {
			return false
		}
		return d[2]-d[1] == step && d[3]-d[2] == step
	case Palindrome:
		return d[0] == d[3] && d[1] == d[2]
	case Pairs:
		return d[0] == d[1] && d[2] == d[3]
	case Twin:
		return d[0] == d[2] && d[1] == d[3]
	case Triple:
		for _, x := range d {
			n := 0
			for _, y := range d {
				if x == y {
					n++
				}
			}
			if n >= 3 {
				return true
			}
		}
		return false
	case Round:
		return d[2] == 0 && d[3] == 0
	}
	return false
}

// LuckyMinutes vrací všechny šťastné minuty dne ve vzestupném pořadí.
func LuckyMinutes() []LuckyMinute {
	var out []LuckyMinute
	for h := 0; h < 24; h++ {
		for m := 0; m < 60; m++ {
			minute := fmt.Sprintf("%02d:%02d", h, m)
			if p, ok := Classify(minute); ok {
				out = append(out, LuckyMinute{Minute: minute, Pattern: p})
			}
		}
	}
	return out
}

// Trest za chybné klepnutí (mimo šťastnou minutu). Počítá se za lokální den hráče.
const (
	FreeMisses   = 3           // chyb denně zdarma
	MissPenalty  = 5           // body odečtené za každou další chybu
	BaseCooldown = time.Minute // cooldown po první chybě nad limit zdarma
	MaxCooldown  = time.Hour   // strop zdvojnásobování
)

// MissCost vrací trest za n-tou chybu dne (n od 1): prvních FreeMisses je zdarma,
// každá další stojí MissPenalty bodů a spustí cooldown 1, 2, 4 … minut (nejvýše MaxCooldown).
func MissCost(n int) (penalty int, cooldown time.Duration) {
	if n <= FreeMisses {
		return 0, 0
	}
	cooldown = MaxCooldown
	if k := n - FreeMisses - 1; k < 30 {
		cooldown = min(BaseCooldown<<k, MaxCooldown)
	}
	return MissPenalty, cooldown
}

// FreeMissesLeft vrací, kolik chyb zdarma zbývá po n chybách dne.
func FreeMissesLeft(n int) int {
	return max(FreeMisses-n, 0)
}

// ClampUsage omezí nedůvěryhodnou klientskou hodnotu na délku okna měření.
func ClampUsage(usage int) int {
	return min(usage, UsageWindowMinutes)
}

// UsageMultiplierTenths vrací násobitel za nepoužívání telefonu v desetinách:
// 0–5 min → 20 (×2,0), 6–15 → 15, 16–30 → 10, víc → 5. nil (hráč usage nepovolil) → 10 (×1,0).
func UsageMultiplierTenths(usage *int) (int, error) {
	if usage == nil {
		return 10, nil
	}
	switch u := *usage; {
	case u < 0:
		return 0, ErrNegativeUsage
	case u <= 5:
		return 20, nil
	case u <= 15:
		return 15, nil
	case u <= 30:
		return 10, nil
	default:
		return 5, nil
	}
}

// ScoreWithUsage vrací body za vzor včetně volitelného bonusu za nepoužívání telefonu.
// Základy jsou násobky 10, takže výsledek je vždy celé číslo.
func ScoreWithUsage(p Pattern, usage *int) (score, tenths int, err error) {
	base, err := Score(p)
	if err != nil {
		return 0, 0, err
	}
	tenths, err = UsageMultiplierTenths(usage)
	if err != nil {
		return 0, 0, err
	}
	return base * tenths / 10, tenths, nil
}

// Score vrací základní body za vzor (bez bonusu za usage).
func Score(p Pattern) (int, error) {
	s, ok := patternScores[p]
	if !ok {
		return 0, fmt.Errorf("%w: %q", ErrUnknownPattern, p)
	}
	return s, nil
}
