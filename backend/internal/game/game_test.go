package game

import (
	"errors"
	"testing"
)

func ptr(i int) *int { return &i }

func TestScore(t *testing.T) {
	tests := []struct {
		name    string
		pattern Pattern
		usage   *int
		want    int
	}{
		{"repeating 0", Repeating, ptr(0), 200},
		{"repeating 5", Repeating, ptr(5), 200},
		{"repeating 6", Repeating, ptr(6), 150},
		{"repeating 15", Repeating, ptr(15), 150},
		{"repeating 16", Repeating, ptr(16), 100},
		{"repeating 30", Repeating, ptr(30), 100},
		{"repeating 31", Repeating, ptr(31), 50},
		{"repeating 60", Repeating, ptr(60), 50},
		{"repeating unknown", Repeating, nil, 100},
		{"sequence 0", Sequence, ptr(0), 140},
		{"sequence 10", Sequence, ptr(10), 105},
		{"sequence 20", Sequence, ptr(20), 70},
		{"sequence 40", Sequence, ptr(40), 35},
		{"sequence unknown", Sequence, nil, 70},
		{"other 0", Other, ptr(0), 80},
		{"other 10", Other, ptr(10), 60},
		{"other 20", Other, ptr(20), 40},
		{"other 40", Other, ptr(40), 20},
		{"other unknown", Other, nil, 40},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Score(tt.pattern, tt.usage)
			if err != nil || got != tt.want {
				t.Fatalf("Score = %d, %v; want %d", got, err, tt.want)
			}
		})
	}
}

func TestScoreErrors(t *testing.T) {
	if _, err := Score(Repeating, ptr(-1)); !errors.Is(err, ErrNegativeUsage) {
		t.Fatalf("negative usage: err = %v", err)
	}
	if _, err := Score("bogus", nil); !errors.Is(err, ErrUnknownPattern) {
		t.Fatalf("unknown pattern: err = %v", err)
	}
}

func TestClampUsage(t *testing.T) {
	if ClampUsage(500) != UsageWindowMinutes || ClampUsage(12) != 12 {
		t.Fatal("ClampUsage")
	}
}

func TestLuckyMinutesAreValid(t *testing.T) {
	seen := map[string]bool{}
	for _, m := range LuckyMinutes() {
		if seen[m.Minute] {
			t.Fatalf("duplicate %s", m.Minute)
		}
		seen[m.Minute] = true
		if _, err := Score(m.Pattern, nil); err != nil {
			t.Fatalf("%s: %v", m.Minute, err)
		}
		if got, ok := Lookup(m.Minute); !ok || got != m {
			t.Fatalf("Lookup(%s)", m.Minute)
		}
	}
	if _, ok := Lookup("13:37"); ok {
		t.Fatal("unexpected lookup hit")
	}
}
