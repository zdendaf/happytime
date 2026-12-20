// Package timesync poskytuje serverový čas. Čas klienta se nikdy nepoužívá.
package timesync

import "time"

// Clock je zdroj serverového času; v testech jde nahradit.
type Clock interface {
	Now() time.Time
}

// System je Clock nad systémovými hodinami.
type System struct{}

func (System) Now() time.Time { return time.Now() }

// Tolerance je povolené zpoždění (latence) po skončení minuty.
const Tolerance = 5 * time.Second

// Location vrací zónu hráče: IANA zónu tzName (včetně letního času), a pokud ji
// hráč ještě neoznámil nebo ji server nezná, pevný offset tzOffsetMin (minuty vůči UTC).
func Location(tzName string, tzOffsetMin int) *time.Location {
	if tzName != "" {
		if loc, err := time.LoadLocation(tzName); err == nil {
			return loc
		}
	}
	return time.FixedZone("", tzOffsetMin*60)
}

// CatchWindow ověří, že okamžik now (serverový čas) spadá do okna šťastné
// minuty minute ("HH:MM") v lokálním čase hráče v zóně loc. Okno je
// [začátek, začátek+60 s+Tolerance). Vrací lokální datum (YYYY-MM-DD), ke
// kterému zachycení patří; po půlnoci v toleranci tedy předchozí den.
func CatchWindow(now time.Time, loc *time.Location, minute string) (localDate string, ok bool) {
	t, err := time.Parse("15:04", minute)
	if err != nil {
		return "", false
	}
	local := now.In(loc)
	for _, dayShift := range []int{0, -1} {
		d := local.AddDate(0, 0, dayShift)
		// time.Date normalizuje neexistující lokální čas (přeskočená hodina při změně času).
		start := time.Date(d.Year(), d.Month(), d.Day(), t.Hour(), t.Minute(), 0, 0, loc)
		end := start.Add(time.Minute + Tolerance)
		if !now.Before(start) && now.Before(end) {
			return start.Format("2006-01-02"), true
		}
	}
	return "", false
}
