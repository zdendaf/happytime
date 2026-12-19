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
