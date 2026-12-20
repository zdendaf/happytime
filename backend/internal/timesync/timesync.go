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

// Candidate je lokální minuta hráče ("HH:MM") a lokální datum (YYYY-MM-DD), ke kterým
// může patřit zachycení přijaté v daném okamžiku.
type Candidate struct {
	Minute string
	Date   string
}

// Candidates vrací minuty, do jejichž okna okamžik now (serverový čas) spadá, v lokálním
// čase hráče v zóně loc. Okno minuty je [začátek, začátek+60 s+Tolerance), takže kandidáti
// jsou minuta okamžiku now a – během tolerance po skončení minuty – i minuta předchozí
// (po půlnoci tedy i s datem předchozího dne). Pořadí: nejnovější první.
func Candidates(now time.Time, loc *time.Location) []Candidate {
	cur := candidate(now, loc)
	prev := candidate(now.Add(-Tolerance), loc)
	if prev == cur {
		return []Candidate{cur}
	}
	return []Candidate{cur, prev}
}

func candidate(t time.Time, loc *time.Location) Candidate {
	l := t.In(loc)
	return Candidate{Minute: l.Format("15:04"), Date: l.Format("2006-01-02")}
}
