package game

import (
	"testing"
	"time"
)

func TestGroupMultiplierTenths(t *testing.T) {
	tests := []struct{ n, want int }{
		{-1, 10}, {0, 10}, {1, 10}, {2, 15}, {3, 20}, {4, 25}, {5, 30},
		{6, 30}, {7, 30}, {8, 30}, {9, 30}, {10, 30}, {11, 30}, {12, 30},
	}
	for _, tc := range tests {
		if got := GroupMultiplierTenths(tc.n); got != tc.want {
			t.Errorf("GroupMultiplierTenths(%d) = %d, want %d", tc.n, got, tc.want)
		}
	}
}

func TestPartyConstants(t *testing.T) {
	if PartyJoinWindow != 20*time.Second || PartyMaxMembers != 10 || PartyMaxPerDay != 3 {
		t.Fatalf("výchozí hodnoty podle SPEC-2.2.md §13: %v %d %d", PartyJoinWindow, PartyMaxMembers, PartyMaxPerDay)
	}
	if GroupMultiplierTenths(PartyMaxMembers) != 30 {
		t.Fatal("strop násobku je ×3,0")
	}
}

func TestRawScoreAndApplyGroup(t *testing.T) {
	tests := []struct {
		name                                         string
		base, sec, day, personalTens, usageTens, grp int
		wantRaw                                      float64
		wantScore                                    int
	}{
		{"11:11 sám (příklad ze spec)", 100, 1, 1, 10, 10, 10, 100, 100},
		{"11:11 ve dvou", 100, 1, 1, 10, 10, 15, 100, 150},
		{"11:11 ve třech", 100, 1, 1, 10, 10, 20, 100, 200},
		{"11:11 v pěti", 100, 1, 1, 10, 10, 30, 100, 300},
		{"v deseti stále ×3", 100, 1, 1, 10, 10, 30, 100, 300},
		{"s násobky sekundy a dne", 100, 3, 2, 10, 10, 20, 600, 1200},
		{"osobní 1,3 a telefon 0,5: raw 19,5", 30, 1, 1, 13, 5, 10, 19.5, 20},
		{"datová minuta, den ×2, telefon 1,5, ve dvou", 30, 1, 2, 10, 15, 15, 90, 135},
		// raw 25,5 × 1,5 = 38,25 → 38; zaokrouhlený raw 26 × 1,5 = 39 by byl špatně.
		{"jediné zaokrouhlení", 30, 1, 1, 17, 5, 15, 25.5, 38},
		{"půlka se zaokrouhlí nahoru (×1,5)", 10, 1, 1, 10, 5, 15, 5, 8},
		{"půlka se zaokrouhlí nahoru (×2,5)", 30, 1, 1, 10, 5, 25, 15, 38},
		{"strop při raw 51", 30, 1, 1, 17, 10, 25, 51, 128},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			raw := RawScore(tc.base, tc.sec, tc.day, tc.personalTens, tc.usageTens)
			if raw != tc.wantRaw {
				t.Errorf("RawScore = %v, want %v", raw, tc.wantRaw)
			}
			if got := ApplyGroup(raw, tc.grp); got != tc.wantScore {
				t.Errorf("ApplyGroup(%v, %d) = %d, want %d", raw, tc.grp, got, tc.wantScore)
			}
		})
	}
}

// Bez party (×1,0) dává ApplyGroup stejný výsledek jako dosavadní Total.
func TestApplyGroupWithoutPartyMatchesTotal(t *testing.T) {
	for _, base := range []int{20, 30, 40, 100} {
		for _, sec := range []int{1, 2, 3} {
			for _, day := range []int{1, 2, 3} {
				for _, pers := range []int{10, 13, 17, 30} {
					for _, usage := range []int{5, 10, 15, 20} {
						want := Total(base, sec, day, pers, usage)
						got := ApplyGroup(RawScore(base, sec, day, pers, usage), 10)
						if got != want {
							t.Fatalf("base=%d sec=%d day=%d pers=%d usage=%d: ApplyGroup=%d, Total=%d", base, sec, day, pers, usage, got, want)
						}
					}
				}
			}
		}
	}
}
