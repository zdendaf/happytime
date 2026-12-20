package timesync

import (
	"slices"
	"testing"
	"time"
)

func utc(t *testing.T, s string) time.Time {
	t.Helper()
	v, err := time.Parse("2006-01-02 15:04:05.000", s)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func TestCandidates(t *testing.T) {
	tests := []struct {
		name string
		now  string
		tz   int
		want []Candidate
	}{
		{"start of minute: previous one is still in tolerance", "2026-12-19 11:11:00.000", 0,
			[]Candidate{{"11:11", "2026-12-19"}, {"11:10", "2026-12-19"}}},
		{"after tolerance only the current minute", "2026-12-19 11:11:05.000", 0, []Candidate{{"11:11", "2026-12-19"}}},
		{"end of minute", "2026-12-19 11:11:59.999", 0, []Candidate{{"11:11", "2026-12-19"}}},
		{"first 5 s of next minute include the previous one", "2026-12-19 11:12:04.999", 0,
			[]Candidate{{"11:12", "2026-12-19"}, {"11:11", "2026-12-19"}}},
		{"positive tz", "2026-12-19 10:11:30.000", 60, []Candidate{{"11:11", "2026-12-19"}}},
		{"negative tz", "2026-12-19 16:11:30.000", -300, []Candidate{{"11:11", "2026-12-19"}}},
		{"half-hour tz", "2026-12-19 05:41:10.000", 330, []Candidate{{"11:11", "2026-12-19"}}},
		{"local date ahead of utc", "2026-12-19 23:00:30.000", 60, []Candidate{{"00:00", "2026-12-20"}}},
		{"local date behind utc", "2026-12-20 01:00:30.000", -120, []Candidate{{"23:00", "2026-12-19"}}},
		{"midnight tolerance belongs to previous day", "2026-12-20 00:00:03.000", 0,
			[]Candidate{{"00:00", "2026-12-20"}, {"23:59", "2026-12-19"}}},
		{"month boundary", "2027-01-01 00:00:02.000", 0,
			[]Candidate{{"00:00", "2027-01-01"}, {"23:59", "2026-12-31"}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := Candidates(utc(t, tt.now), Location("", tt.tz))
			if !slices.Equal(got, tt.want) {
				t.Fatalf("got %v, want %v", got, tt.want)
			}
		})
	}
}

func TestCandidatesIANAZoneFollowsDST(t *testing.T) {
	prague := Location("Europe/Prague", 0)
	if prague.String() != "Europe/Prague" {
		t.Fatalf("zone not loaded: %v", prague)
	}
	tests := []struct {
		name string
		now  string
		want Candidate
	}{
		// zima (UTC+1): 10:11 UTC = 11:11 místně
		{"winter", "2027-03-27 10:11:30.000", Candidate{"11:11", "2027-03-27"}},
		// po přechodu 28. 3. 2027 (UTC+2): 09:11 UTC = 11:11 místně
		{"summer", "2027-03-28 09:11:30.000", Candidate{"11:11", "2027-03-28"}},
		// zpět na zimní čas 31. 10. 2027 (UTC+1)
		{"back to winter", "2027-10-31 10:11:30.000", Candidate{"11:11", "2027-10-31"}},
		// půlnoc před letním časem: 00:00 místně 28. 3. = 27. 3. 23:00 UTC
		{"midnight before DST", "2027-03-27 23:00:30.000", Candidate{"00:00", "2027-03-28"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := Candidates(utc(t, tt.now), prague)
			if len(got) == 0 || got[0] != tt.want {
				t.Fatalf("got %v, want first %v", got, tt.want)
			}
		})
	}
}

func TestCandidatesSkippedHourAtDST(t *testing.T) {
	prague := Location("Europe/Prague", 0)
	// 28. 3. 2027 ve 02:00 se skáče na 03:00: místní 02:xx neexistuje.
	for _, now := range []string{"2027-03-28 00:59:59.000", "2027-03-28 01:00:00.000"} {
		got := Candidates(utc(t, now), prague)
		for _, c := range got {
			if c.Minute[:2] == "02" {
				t.Fatalf("%s: nonexistent local hour in %v", now, got)
			}
		}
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
