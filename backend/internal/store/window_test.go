package store

import (
	"context"
	"testing"
	"time"
)

const (
	dayMs    = int64(24 * time.Hour / time.Millisecond)
	windowMs = 7 * dayMs
)

func addMiss(t *testing.T, s *Store, pid, at int64, penalty int) {
	t.Helper()
	if _, err := s.db.Exec(`INSERT INTO misses (player_id, local_date, received_at, penalty, locked_until) VALUES (?, '2026-12-19', ?, ?, ?)`,
		pid, at, penalty, at); err != nil {
		t.Fatal(err)
	}
}

// TestWindowLeaderboardAndRank hlídá SPEC-2.3.md §2: hranice okna (od = včetně), penalizace jen z okna,
// pořadí při shodě (více zachycení, pak dřívější registrace) a že PlayerWindowStats.Rank sedí s Leaderboard().
func TestWindowLeaderboardAndRank(t *testing.T) {
	ctx := context.Background()
	s := openTest(t)
	const now = 20 * 24 * 3600 * 1000 // 20. den od epochy v ms
	since := now - windowMs
	ids := map[string]int64{}
	for _, k := range []string{"a", "b", "c", "d", "e", "f", "g"} {
		ids[k] = newPlayer(t, s, k)
	}
	// a: zachycení přesně na hranici okna se počítá
	addCatch(t, s, ids["a"], "11:11", "2026-12-12", since, 50)
	// b: jen o milisekundu před oknem, žádné body
	addCatch(t, s, ids["b"], "11:11", "2026-12-12", since-1, 999)
	// c: dvě zachycení po 30 (60 b.); d a e: jedno po 60 (shoda bodů)
	addCatch(t, s, ids["c"], "11:11", "2026-12-18", since+1000, 30)
	addCatch(t, s, ids["c"], "12:12", "2026-12-18", since+2000, 30)
	addCatch(t, s, ids["d"], "11:11", "2026-12-18", since+3000, 60)
	addCatch(t, s, ids["e"], "11:11", "2026-12-18", since+4000, 60)
	// f: 100 b., penalizace 30 v okně a 500 před oknem (ta se nepočítá) → 70
	addCatch(t, s, ids["f"], "11:11", "2026-12-18", since+5000, 100)
	addMiss(t, s, ids["f"], since+6000, 30)
	addMiss(t, s, ids["f"], since-5000, 500)
	// g: jen staré zachycení a penalizace v okně: není v žebříčku, pořadí nemá
	addCatch(t, s, ids["g"], "11:11", "2026-12-01", since-3*dayMs, 80)
	addMiss(t, s, ids["g"], since+7000, 10)

	rows, err := s.Leaderboard(ctx, &since, now, 50, 0)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, r := range rows {
		got = append(got, r.ShareID)
	}
	// f 70, pak c (60, 2 zachycení), d a e (60, 1 zachycení; d se registroval dřív), a 50
	want := []string{"sharef", "sharec", "shared", "sharee", "sharea"}
	if len(got) != len(want) {
		t.Fatalf("žebříček: %v, čekáno %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("žebříček: %v, čekáno %v", got, want)
		}
	}
	if rows[0].Score != 70 || rows[1].Score != 60 || rows[1].Catches != 2 {
		t.Fatalf("skóre: %+v", rows)
	}

	// pořadí z PlayerWindowStats sedí s pozicí v Leaderboard() pro každého hráče
	for i, r := range rows {
		var pid int64
		for k, id := range ids {
			if "share"+k == r.ShareID {
				pid = id
			}
		}
		w, err := s.PlayerWindowStats(ctx, pid, since, now)
		if err != nil {
			t.Fatal(err)
		}
		if w.Rank != i+1 || w.Score != r.Score || w.Catches != r.Catches {
			t.Errorf("%s: %+v, čekáno pořadí %d, skóre %d, zachycení %d", r.ShareID, w, i+1, r.Score, r.Catches)
		}
	}
	// pořadí platí i mimo zobrazenou stránku: omezený výpis (limit 2) nemění pořadí pátého hráče
	if w, _ := s.PlayerWindowStats(ctx, ids["a"], since, now); w.Rank != 5 {
		t.Errorf("pořadí hráče a při omezeném výpisu: %+v", w)
	}
	if page, _ := s.Leaderboard(ctx, &since, now, 2, 0); len(page) != 2 {
		t.Errorf("limit: %+v", page)
	}
	// hráč jen se starými zachyceními (b, g) pořadí nemá
	for _, k := range []string{"b", "g"} {
		w, err := s.PlayerWindowStats(ctx, ids[k], since, now)
		if err != nil || w != (WeekStats{}) {
			t.Errorf("hráč %s: %+v %v, čekáno prázdné", k, w, err)
		}
	}
}
