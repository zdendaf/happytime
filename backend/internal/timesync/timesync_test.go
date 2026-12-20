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
			date, ok := CatchWindow(utc(tt.now), tt.tz, tt.minute)
			if ok != tt.wantOK || date != tt.wantDate {
				t.Fatalf("got (%q, %v), want (%q, %v)", date, ok, tt.wantDate, tt.wantOK)
			}
		})
	}
}
