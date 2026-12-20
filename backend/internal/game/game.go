// Package game obsahuje herní pravidla: seznam šťastných minut a skóre.
// Žádná závislost na HTTP ani DB.
package game

import (
	"errors"
	"fmt"
)

// Pattern je typ vzoru číslic šťastné minuty (shodné s enum v API).
type Pattern string

const (
	Repeating Pattern = "repeating" // opakující se číslice
	Sequence  Pattern = "sequence"  // postupka
	Other     Pattern = "other"
)

// UsageWindowMinutes je délka okna měření usage před šťastnou minutou.
const UsageWindowMinutes = 60

// LuckyMinute je minuta v lokálním čase hráče (HH:MM) a její vzor.
type LuckyMinute struct {
	Minute  string
	Pattern Pattern
}

// luckyMinutes je jediný zdroj pravdy; klient seznam čte přes API.
var luckyMinutes = []LuckyMinute{
	{"00:00", Repeating},
	{"11:11", Repeating},
	{"22:22", Repeating},
	{"12:34", Sequence},
	{"23:45", Sequence},
	{"13:31", Other},
	{"21:12", Other},
}

// LuckyMinutes vrací kopii seznamu šťastných minut.
func LuckyMinutes() []LuckyMinute {
	return append([]LuckyMinute(nil), luckyMinutes...)
}

// Lookup najde šťastnou minutu podle HH:MM.
func Lookup(minute string) (LuckyMinute, bool) {
	for _, m := range luckyMinutes {
		if m.Minute == minute {
			return m, true
		}
	}
	return LuckyMinute{}, false
}

var (
	ErrNegativeUsage  = errors.New("usage must not be negative")
	ErrUnknownPattern = errors.New("unknown pattern")
)

// ClampUsage omezí nedůvěryhodnou klientskou hodnotu na délku okna měření.
func ClampUsage(usage int) int {
	return min(usage, UsageWindowMinutes)
}

// Score = base(pattern) × usageMultiplier(usage), celočíselně.
// usage == nil znamená, že hráč usage nepovolil (násobitel 1.0).
func Score(pattern Pattern, usage *int) (int, error) {
	var base int
	switch pattern {
	case Repeating:
		base = 100
	case Sequence:
		base = 70
	case Other:
		base = 40
	default:
		return 0, fmt.Errorf("%w: %q", ErrUnknownPattern, pattern)
	}
	if usage == nil {
		return base, nil
	}
	if *usage < 0 {
		return 0, ErrNegativeUsage
	}
	// násobitel v desetinách: 2.0, 1.5, 1.0, 0.5; všechny základy jsou
	// násobky 10, takže výsledek je vždy celé číslo.
	var tenths int
	switch u := *usage; {
	case u <= 5:
		tenths = 20
	case u <= 15:
		tenths = 15
	case u <= 30:
		tenths = 10
	default:
		tenths = 5
	}
	return base * tenths / 10, nil
}
