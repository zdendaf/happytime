package timesync

import (
	"testing"
	"time"
)

func TestCatchWindow(t *testing.T) {
	utc := func(s string) time.Time {
		v, err := time.Parse("2006-01-02 15:04:05.000", s)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	tests := []struct {
		name     string
		now      string
		tz       int
		minute   string
		wantDate string
		wantOK   bool
	}{
		{"start of window", "2026-12-19 11:11:00.000", 0, "11:11", "2026-12-19", true},
		{"end of minute", "2026-12-19 11:11:59.999", 0, "11:11", "2026-12-19", true},
		{"within tolerance", "2026-12-19 11:12:04.999", 0, "11:11", "2026-12-19", true},
		{"after tolerance", "2026-12-19 11:12:05.000", 0, "11:11", "", false},
		{"one ms early", "2026-12-19 11:10:59.999", 0, "11:11", "", false},
		{"wrong minute", "2026-12-19 11:13:00.000", 0, "11:11", "", false},
		{"positive tz", "2026-12-19 10:11:30.000", 60, "11:11", "2026-12-19", true},
		{"positive tz, utc minute wrong", "2026-12-19 11:11:30.000", 60, "11:11", "", false},
		{"negative tz", "2026-12-19 16:11:30.000", -300, "11:11", "2026-12-19", true},
		{"half-hour tz", "2026-12-19 05:41:10.000", 330, "11:11", "2026-12-19", true},
		{"local date ahead of utc", "2026-12-19 23:00:30.000", 60, "00:00", "2026-12-20", true},
		{"local date behind utc", "2026-12-20 01:00:30.000", -120, "23:00", "2026-12-19", true},
		{"midnight tolerance belongs to previous day", "2026-12-20 00:00:03.000", 0, "23:59", "2026-12-19", true},
		{"midnight tolerance expired", "2026-12-20 00:00:05.000", 0, "23:59", "", false},
		{"midnight start", "2026-12-20 00:00:00.000", 0, "00:00", "2026-12-20", true},
		{"month boundary", "2027-01-01 00:00:02.000", 0, "23:59", "2026-12-31", true},
		{"invalid minute", "2026-12-19 11:11:00.000", 0, "25:00", "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			date, ok := CatchWindow(utc(tt.now), Location("", tt.tz), tt.minute)
			if ok != tt.wantOK || date != tt.wantDate {
				t.Fatalf("got (%q, %v), want (%q, %v)", date, ok, tt.wantDate, tt.wantOK)
			}
		})
	}
}

func TestCatchWindowIANAZoneFollowsDST(t *testing.T) {
	prague := Location("Europe/Prague", 0)
	if prague.String() != "Europe/Prague" {
		t.Fatalf("zone not loaded: %v", prague)
	}
	utc := func(s string) time.Time {
		v, err := time.Parse("2006-01-02 15:04:05", s)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	tests := []struct {
		name   string
		now    string
		minute string
		wantOK bool
		date   string
	}{
		// zima (UTC+1): 11:11 místně = 10:11 UTC
		{"winter 10:11 UTC is 11:11", "2027-03-27 10:11:30", "11:11", true, "2027-03-27"},
		{"winter 09:11 UTC is not", "2027-03-27 09:11:30", "11:11", false, ""},
		// po přechodu 28. 3. 2027 (UTC+2): 11:11 místně = 09:11 UTC
		{"summer 09:11 UTC is 11:11", "2027-03-28 09:11:30", "11:11", true, "2027-03-28"},
		{"summer 10:11 UTC is not", "2027-03-28 10:11:30", "11:11", false, ""},
		// zpět na zimní čas 31. 10. 2027 (UTC+1)
		{"back to winter 10:11 UTC", "2027-10-31 10:11:30", "11:11", true, "2027-10-31"},
		{"back to winter 09:11 UTC", "2027-10-31 09:11:30", "11:11", false, ""},
		// půlnoc před letním časem: 00:00 místně 28. 3. = 27. 3. 23:00 UTC
		{"midnight before DST", "2027-03-27 23:00:30", "00:00", true, "2027-03-28"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			date, ok := CatchWindow(utc(tt.now), prague, tt.minute)
			if ok != tt.wantOK || date != tt.date {
				t.Fatalf("got (%q, %v), want (%q, %v)", date, ok, tt.date, tt.wantOK)
			}
		})
	}
}

func TestLocationFallbacks(t *testing.T) {
	if _, off := time.Now().In(Location("", 120)).Zone(); off != 7200 {
		t.Fatalf("fixed offset = %d", off)
	}
	// neznámá zóna spadne na pevný offset místo chyby
	if _, off := time.Now().In(Location("Nowhere/Land", -300)).Zone(); off != -18000 {
		t.Fatalf("fallback offset = %d", off)
	}
}
