package store

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
	"time"

	"github.com/pressly/goose/v3"

	"github.com/zdendaf/happytime/backend/migrations"
)

// seqDraw vrací postupně dané sekundy dne a zaznamenává, které minuty byly zakázané.
func seqDraw(secs ...int) (DrawFunc, *[]map[int]bool) {
	var seen []map[int]bool
	i := 0
	return func(taken map[int]bool) (int, error) {
		cp := map[int]bool{}
		for k, v := range taken {
			cp[k] = v
		}
		seen = append(seen, cp)
		v := secs[i%len(secs)]
		i++
		return v, nil
	}, &seen
}

const (
	t0742 = 7*3600 + 42*60 + 18
	t0805 = 8*3600 + 5*60 + 9
	t0933 = 9*3600 + 33*60 + 50
	t1014 = 10*3600 + 14*60 + 1
)

func TestEnsureSlotsIsLazyAndIdempotent(t *testing.T) {
	ctx := context.Background()
	s := openTest(t)
	pid := newPlayer(t, s, "a")
	if got, _ := s.Slots(ctx, pid); len(got) != 0 {
		t.Fatalf("před losováním %v", got)
	}
	draw, seen := seqDraw(t0742, t0805, t0933)
	slots, err := s.EnsureSlots(ctx, pid, 1000, draw)
	if err != nil || len(slots) != 3 {
		t.Fatalf("%v %v", slots, err)
	}
	for i, sl := range slots {
		if sl.Slot != i+1 || sl.SinceMs != 1000 {
			t.Errorf("slot %d: %+v", i, sl)
		}
	}
	// každé další losování ví o minutách už přidělených slotů (různé minuty)
	if len(*seen) != 3 || len((*seen)[0]) != 0 || len((*seen)[1]) != 1 || len((*seen)[2]) != 2 {
		t.Fatalf("zakázané minuty: %v", *seen)
	}
	again, err := s.EnsureSlots(ctx, pid, 2000, draw)
	if err != nil || len(again) != 3 || again[0] != slots[0] || len(*seen) != 3 {
		t.Fatalf("druhé volání mění sloty: %v %v", again, err)
	}
}

func TestRerollSlot(t *testing.T) {
	ctx := context.Background()
	s := openTest(t)
	pid := newPlayer(t, s, "a")
	draw, _ := seqDraw(t0742, t0805, t0933)
	if _, err := s.EnsureSlots(ctx, pid, 1000, draw); err != nil {
		t.Fatal(err)
	}
	// dnes zachycená minuta (pod jiným časem) se nesmí vylosovat
	if err := s.CreateCatch(ctx, NewCatch{PlayerID: pid, LuckyMinute: "10:14", LocalDate: "2026-12-19", ReceivedAtMs: 5, Score: 30,
		Slot: ptr(3), SecondsMult: 1, DayMult: 1}); err != nil {
		t.Fatal(err)
	}
	rdraw, seen := seqDraw(t1014)
	if _, err := s.RerollSlot(ctx, pid, 4, "2026-12-19", 5000, rdraw); err != ErrNotFound {
		t.Fatalf("slot 4: %v", err)
	}
	sl, err := s.RerollSlot(ctx, pid, 2, "2026-12-19", 5000, rdraw)
	if err != nil || sl.Slot != 2 || sl.SinceMs != 5000 || sl.SecondOfDay != t1014 {
		t.Fatalf("reroll: %+v %v", sl, err)
	}
	for _, m := range []int{7*60 + 42, 8*60 + 5, 9*60 + 33, 10*60 + 14} { // sloty včetně nynějšího + dnes zachycená
		if !(*seen)[0][m] {
			t.Errorf("minuta %d měla být vyloučena: %v", m, (*seen)[0])
		}
	}
	slots, _ := s.Slots(ctx, pid)
	if slots[0].SecondOfDay != t0742 || slots[0].SinceMs != 1000 || slots[2].SinceMs != 1000 || slots[1].SinceMs != 5000 {
		t.Fatalf("ostatní sloty se nesmí měnit: %+v", slots)
	}
	if _, err := s.RerollSlot(ctx, pid, 1, "2026-12-19", 6000, rdraw); err != ErrRerollLimit {
		t.Fatalf("druhé losování téhož dne: %v", err)
	}
	if _, err := s.RerollSlot(ctx, pid, 1, "2026-12-20", 7000, rdraw); err != nil {
		t.Fatalf("další den: %v", err)
	}
	claimed, rerolled, err := s.SlotsToday(ctx, pid, "2026-12-19")
	if err != nil || !claimed[3] || len(claimed) != 1 || rerolled {
		t.Fatalf("SlotsToday: %v %v %v", claimed, rerolled, err)
	}
	if _, rerolled, err = s.SlotsToday(ctx, pid, "2026-12-20"); err != nil || !rerolled {
		t.Fatalf("SlotsToday 20.: %v %v", rerolled, err)
	}
}

func ptr(n int) *int { return &n }

func TestPersonalSlotClaimedOncePerDay(t *testing.T) {
	ctx := context.Background()
	s := openTest(t)
	pid := newPlayer(t, s, "a")
	c := NewCatch{PlayerID: pid, LuckyMinute: "07:42", LocalDate: "2026-12-19", ReceivedAtMs: 1, Score: 30, Slot: ptr(1), SecondsMult: 1, DayMult: 1}
	if err := s.CreateCatch(ctx, c); err != nil {
		t.Fatal(err)
	}
	if err := s.CreateCatch(ctx, c); err != ErrAlreadyCaught {
		t.Fatalf("stejná minuta: %v", err)
	}
	// po novém vylosování (jiná minuta) zůstává slot dnes zachycený
	c.LuckyMinute = "08:05"
	if err := s.CreateCatch(ctx, c); err != ErrAlreadyCaught {
		t.Fatalf("stejný slot, jiná minuta: %v", err)
	}
	c.Slot = ptr(2)
	if err := s.CreateCatch(ctx, c); err != nil {
		t.Fatalf("jiný slot: %v", err)
	}
	c.LocalDate = "2026-12-20"
	c.Slot = ptr(1)
	if err := s.CreateCatch(ctx, c); err != nil {
		t.Fatalf("další den: %v", err)
	}
}

func TestDeletePlayerRemovesEverything(t *testing.T) {
	ctx := context.Background()
	s := openTest(t)
	a, b := newPlayer(t, s, "a"), newPlayer(t, s, "b")
	for _, pid := range []int64{a, b} {
		draw, _ := seqDraw(t0742, t0805, t0933)
		if _, err := s.EnsureSlots(ctx, pid, 1, draw); err != nil {
			t.Fatal(err)
		}
		if err := s.CreateCatch(ctx, NewCatch{PlayerID: pid, LuckyMinute: "11:11", LocalDate: "2026-12-19", ReceivedAtMs: 1, Score: 100, SecondsMult: 1, DayMult: 1}); err != nil {
			t.Fatal(err)
		}
		if _, err := s.RecordMiss(ctx, pid, "2026-12-19", 1, func(int) (int, time.Duration) { return 0, 0 }); err != nil {
			t.Fatal(err)
		}
		if err := s.SaveLinkCode(ctx, pid, "hash"+string(rune('a'+pid)), 1, 1<<40); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.DeletePlayer(ctx, a); err != nil {
		t.Fatal(err)
	}
	for _, table := range []string{"players", "catches", "misses", "player_slots", "link_codes"} {
		col := "player_id"
		if table == "players" {
			col = "id"
		}
		var n int
		if err := s.db.QueryRow(`SELECT COUNT(*) FROM `+table+` WHERE `+col+` = ?`, a).Scan(&n); err != nil || n != 0 {
			t.Errorf("%s: zůstalo %d řádků hráče (%v)", table, n, err)
		}
		if err := s.db.QueryRow(`SELECT COUNT(*) FROM `+table+` WHERE `+col+` = ?`, b).Scan(&n); err != nil || n == 0 {
			t.Errorf("%s: druhému hráči zmizela data (%d, %v)", table, n, err)
		}
	}
	if _, err := s.PlayerSummaryByShareID(ctx, "sharea", 1); err != ErrNotFound {
		t.Fatalf("stránka smazaného hráče: %v", err)
	}
	if err := s.DeletePlayer(ctx, a); err != nil {
		t.Fatalf("opakované smazání má být no-op: %v", err)
	}
}

// Smoke test migrace 00006: databáze vytvořená předchozí verzí (schéma 00005) se starými
// řádky se po spuštění nové verze otevře a staré řádky zůstanou platné.
func TestMigration00006KeepsOldRows(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "old.db")
	db, err := sql.Open("sqlite", "file:"+path+"?_pragma=foreign_keys(1)")
	if err != nil {
		t.Fatal(err)
	}
	goose.SetBaseFS(migrations.FS)
	if err := goose.SetDialect("sqlite3"); err != nil {
		t.Fatal(err)
	}
	if err := goose.UpTo(db, ".", 5); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`INSERT INTO players (id, device_hash, token_hash, nickname, share_id, tz_offset, created_at) VALUES (1, 'd', 't', 'Stará', 'share1234', 60, 1)`,
		`INSERT INTO catches (player_id, lucky_minute, local_date, received_at, usage_minutes, score) VALUES (1, '11:11', '2026-12-01', 1000, 3, 200)`,
		`INSERT INTO misses (player_id, local_date, received_at, penalty, locked_until) VALUES (1, '2026-12-01', 2000, 5, 2000)`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	db.Close()

	s, err := Open(ctx, path) // spustí 00006
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	items, _, err := s.PlayerHistory(ctx, 1, 10)
	if err != nil || len(items) != 2 {
		t.Fatalf("historie: %+v %v", items, err)
	}
	c := items[1]
	if c.Kind != HistoryCatch || c.Score != 200 || c.CatchKind != "lucky" || c.SecondsMult != 1 || c.DayMult != 1 || c.PersonalMult != 0 || c.Slot != 0 {
		t.Fatalf("starý řádek: %+v", c)
	}
	var exact sql.NullInt64
	if err := s.db.QueryRow(`SELECT exact_second FROM catches WHERE player_id = 1`).Scan(&exact); err != nil || exact.Valid {
		t.Fatalf("exact_second starého řádku má být NULL: %v %v", exact, err)
	}
	ps, err := s.PlayerSummaryByShareID(ctx, "share1234", 1)
	if err != nil || ps.TotalScore != 195 || ps.Catches != 1 {
		t.Fatalf("souhrn: %+v %v", ps, err)
	}
	// starý hráč dostane sloty líně a může dál zachycovat
	draw, _ := seqDraw(t0742, t0805, t0933)
	if sl, err := s.EnsureSlots(ctx, 1, 9999, draw); err != nil || len(sl) != 3 {
		t.Fatalf("sloty starého hráče: %v %v", sl, err)
	}
	if err := s.CreateCatch(ctx, NewCatch{PlayerID: 1, LuckyMinute: "12:34", LocalDate: "2026-12-01", ReceivedAtMs: 3000, Score: 80, SecondsMult: 1, DayMult: 1}); err != nil {
		t.Fatal(err)
	}
}
