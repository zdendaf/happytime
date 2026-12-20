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

// CatchWindow ověří, že okamžik now (serverový čas) spadá do okna šťastné
// minuty minute ("HH:MM") v lokálním čase hráče s pevným offsetem
// tzOffsetMin (minuty vůči UTC). Okno je [začátek, začátek+60 s+Tolerance).
// Vrací lokální datum (YYYY-MM-DD), ke kterému zachycení patří; po půlnoci
// v toleranci tedy předchozí den.
func CatchWindow(now time.Time, tzOffsetMin int, minute string) (localDate string, ok bool) {
	t, err := time.Parse("15:04", minute)
	if err != nil {
		return "", false
	}
	local := now.UTC().Add(time.Duration(tzOffsetMin) * time.Minute)
	for _, dayShift := range []int{0, -1} {
		d := local.AddDate(0, 0, dayShift)
		start := time.Date(d.Year(), d.Month(), d.Day(), t.Hour(), t.Minute(), 0, 0, time.UTC)
		end := start.Add(time.Minute + Tolerance)
		// local je „nástěnný čas“ v UTC reprezentaci, proto porovnáváme s start v UTC.
		if !local.Before(start) && local.Before(end) {
			return start.Format("2006-01-02"), true
		}
	}
	return "", false
}
