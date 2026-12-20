package store

import (
	"context"
	"path/filepath"
	"testing"
	"time"
)

func openTest(t *testing.T) *Store {
	t.Helper()
	s, err := Open(context.Background(), filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func newPlayer(t *testing.T, s *Store, id string) int64 {
	t.Helper()
	pid, err := s.CreatePlayer(context.Background(), NewPlayer{
		DeviceHash: id, TokenHash: id + "t", Nickname: "p" + id, ShareID: "share" + id, CreatedAt: 1,
	})
	if err != nil {
		t.Fatal(err)
	}
	return pid
}

func TestRecordMissCountsPerDayAndAppliesRule(t *testing.T) {
	ctx := context.Background()
	s := openTest(t)
	pid := newPlayer(t, s, "a")
	rule := func(n int) (int, time.Duration) {
		if n <= 2 {
			return 0, 0
		}
		return 7, time.Duration(n) * time.Minute
	}
	const now = int64(1_000_000)
	for i, want := range []MissRecord{
		{1, 0, now}, {2, 0, now}, {3, 7, now + 3*60_000}, {4, 7, now + 4*60_000},
	} {
		got, err := s.RecordMiss(ctx, pid, "2026-12-19", now, rule)
		if err != nil || got != want {
			t.Fatalf("miss #%d = %+v, %v; want %+v", i+1, got, err, want)
		}
	}
	// jiný den má vlastní počítadlo i cooldown
	got, err := s.RecordMiss(ctx, pid, "2026-12-20", now, rule)
	if err != nil || got.Count != 1 || got.Penalty != 0 {
		t.Fatalf("next day: %+v, %v", got, err)
	}
	until, err := s.CooldownUntil(ctx, pid, "2026-12-19")
	if err != nil || until != now+4*60_000 {
		t.Fatalf("CooldownUntil = %d, %v", until, err)
	}
	other := newPlayer(t, s, "b")
	if until, _ := s.CooldownUntil(ctx, other, "2026-12-19"); until != 0 {
		t.Fatalf("other player cooldown = %d", until)
	}
}

func TestScoreNeverDropsBelowZeroAndPenaltiesRespectPeriod(t *testing.T) {
	ctx := context.Background()
	s := openTest(t)
	pid := newPlayer(t, s, "a")
	if err := s.CreateCatch(ctx, NewCatch{PlayerID: pid, LuckyMinute: "15:00", LocalDate: "2026-12-19", ReceivedAtMs: 5_000, Score: 20}); err != nil {
		t.Fatal(err)
	}
	// penalizace za 50 b. > 20 b. za zachycení
	for i := 0; i < 10; i++ {
		if _, err := s.RecordMiss(ctx, pid, "2026-12-19", 6_000, func(int) (int, time.Duration) { return 5, 0 }); err != nil {
			t.Fatal(err)
		}
	}
	rows, err := s.Leaderboard(ctx, nil, 1, 10, 0)
	if err != nil || len(rows) != 1 || rows[0].Score != 0 || rows[0].Catches != 1 {
		t.Fatalf("all: %+v, %v", rows, err)
	}
	// období začínající po penalizacích: zachycení tam není, hráč v žebříčku chybí
	since := int64(7_000)
	rows, err = s.Leaderboard(ctx, &since, 1, 10, 0)
	if err != nil || len(rows) != 0 {
		t.Fatalf("later period: %+v, %v", rows, err)
	}
	ps, err := s.PlayerSummaryByShareID(ctx, "sharea", 1)
	if err != nil || ps.TotalScore != 0 || ps.Catches != 1 {
		t.Fatalf("summary: %+v, %v", ps, err)
	}
}

func TestPlayerHistoryMergesCatchesAndMisses(t *testing.T) {
	ctx := context.Background()
	st := openTest(t)
	id := newPlayer(t, st, "a")
	other := newPlayer(t, st, "b")
	rule := func(n int) (int, time.Duration) { return n, 0 }
	if _, err := st.RecordMiss(ctx, id, "2026-12-20", 1000, rule); err != nil {
		t.Fatal(err)
	}
	if err := st.CreateCatch(ctx, NewCatch{PlayerID: id, LuckyMinute: "11:11", LocalDate: "2026-12-20", ReceivedAtMs: 2000, Score: 100}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.RecordMiss(ctx, id, "2026-12-20", 3000, rule); err != nil {
		t.Fatal(err)
	}
	_, _ = st.RecordMiss(ctx, other, "2026-12-20", 4000, rule)

	got, more, err := st.PlayerHistory(ctx, id, 10)
	if err != nil || more {
		t.Fatalf("err=%v more=%v", err, more)
	}
	if len(got) != 3 || got[0].Kind != HistoryMiss || got[0].Penalty != 2 ||
		got[1].Kind != HistoryCatch || got[1].LuckyMinute != "11:11" || got[1].Score != 100 ||
		got[2].Kind != HistoryMiss || got[2].Penalty != 1 {
		t.Fatalf("history = %+v", got)
	}

	got, more, _ = st.PlayerHistory(ctx, id, 2)
	if len(got) != 2 || !more {
		t.Fatalf("limit: %d more=%v", len(got), more)
	}
}
