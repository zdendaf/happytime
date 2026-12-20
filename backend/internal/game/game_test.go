package game

import (
	"errors"
	"testing"
	"time"
)

func TestClassify(t *testing.T) {
	tests := []struct {
		minute string
		want   Pattern
	}{
		{"00:00", Repeating},
		{"11:11", Repeating},
		{"22:22", Repeating},
		{"01:23", Sequence},
		{"12:34", Sequence},
		{"23:45", Sequence},
		{"02:46", Sequence},
		{"13:57", Sequence},
		{"12:21", Palindrome},
		{"21:12", Palindrome},
		{"13:31", Palindrome},
		{"01:10", Palindrome},
		{"11:22", Pairs},
		{"22:55", Pairs},
		{"11:00", Pairs}, // aabb má přednost před celou hodinou
		{"00:11", Pairs},
		{"13:13", Twin},
		{"07:07", Twin},
		{"20:20", Twin},
		{"20:22", Triple},
		{"11:10", Triple},
		{"15:00", Round},
		{"12:00", Round},
		{"23:00", Round},
	}
	for _, tt := range tests {
		got, ok := Classify(tt.minute)
		if !ok || got != tt.want {
			t.Errorf("Classify(%s) = %q, %v; want %q", tt.minute, got, ok, tt.want)
		}
	}
}

func TestClassifyRejects(t *testing.T) {
	for _, m := range []string{
		"13:37", "11:23", "14:56", "09:41", // platný čas bez vzoru
		"", "1:11", "24:00", "11:60", "ab:cd", "11-11", "11:111", "-1:11",
	} {
		if p, ok := Classify(m); ok {
			t.Errorf("Classify(%q) = %q; want not lucky", m, p)
		}
	}
}

func TestLuckyMinutesCountsByPattern(t *testing.T) {
	counts := map[Pattern]int{}
	seen := map[string]bool{}
	prev := ""
	for _, m := range LuckyMinutes() {
		if seen[m.Minute] {
			t.Fatalf("duplicate %s", m.Minute)
		}
		seen[m.Minute] = true
		if m.Minute <= prev {
			t.Fatalf("not ascending: %s after %s", m.Minute, prev)
		}
		prev = m.Minute
		counts[m.Pattern]++
		if _, err := Score(m.Pattern); err != nil {
			t.Fatalf("%s: %v", m.Minute, err)
		}
	}
	want := map[Pattern]int{
		Repeating: 3, Sequence: 5, Palindrome: 13, Pairs: 15, Twin: 21, Triple: 76, Round: 10,
	}
	for p, n := range want {
		if counts[p] != n {
			t.Errorf("%s: %d minut, čekáno %d", p, counts[p], n)
		}
	}
	if len(seen) != 143 {
		t.Errorf("celkem %d minut, čekáno 143", len(seen))
	}
}

func TestScoreRaritiesAreOrdered(t *testing.T) {
	prev := 1 << 30
	for _, p := range patternOrder {
		s, err := Score(p)
		if err != nil {
			t.Fatal(err)
		}
		if s >= prev {
			t.Errorf("%s: %d b. není menší než u předchozího vzoru (%d)", p, s, prev)
		}
		prev = s
	}
	if s, _ := Score(Repeating); s != 100 {
		t.Errorf("repeating = %d", s)
	}
	if s, _ := Score(Round); s != 20 {
		t.Errorf("round = %d", s)
	}
}

func TestScoreUnknownPattern(t *testing.T) {
	if _, err := Score("bogus"); !errors.Is(err, ErrUnknownPattern) {
		t.Fatalf("err = %v", err)
	}
}

func TestMissCost(t *testing.T) {
	tests := []struct {
		n        int
		penalty  int
		cooldown time.Duration
	}{
		{1, 0, 0},
		{2, 0, 0},
		{3, 0, 0},
		{4, 5, time.Minute},
		{5, 5, 2 * time.Minute},
		{6, 5, 4 * time.Minute},
		{7, 5, 8 * time.Minute},
		{8, 5, 16 * time.Minute},
		{9, 5, 32 * time.Minute},
		{10, 5, time.Hour},
		{11, 5, time.Hour},
		{1000, 5, time.Hour},
	}
	for _, tt := range tests {
		p, c := MissCost(tt.n)
		if p != tt.penalty || c != tt.cooldown {
			t.Errorf("MissCost(%d) = %d, %v; want %d, %v", tt.n, p, c, tt.penalty, tt.cooldown)
		}
	}
}

func TestFreeMissesLeft(t *testing.T) {
	for n, want := range map[int]int{0: 3, 1: 2, 3: 0, 4: 0} {
		if got := FreeMissesLeft(n); got != want {
			t.Errorf("FreeMissesLeft(%d) = %d, want %d", n, got, want)
		}
	}
}
