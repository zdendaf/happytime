package store

import (
	"context"
	"database/sql"
	"fmt"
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

func TestSetSlot(t *testing.T) {
	const (
		today = "2026-12-19"
		now   = int64(5000)
	)
	tests := []struct {
		name        string
		slot        int
		sod         int
		secondGiven bool
		caught      string // minuta zachycená dnes ("" = žádná)
		rerolledOn  string // den posledního losování
		wantErr     error
	}{
		{name: "nový čas", slot: 2, sod: 12*3600 + 5*60 + 33, secondGiven: true},
		{name: "nový čas bez zadaných sekund", slot: 2, sod: 12*3600 + 5*60 + 33},
		{name: "neexistující slot", slot: 4, sod: 12 * 3600, wantErr: ErrNotFound},
		{name: "slot 0", slot: 0, sod: 12 * 3600, wantErr: ErrNotFound},
		{name: "stejný čas", slot: 1, sod: t0742, secondGiven: true, wantErr: ErrInvalidSlotTime},
		{name: "stejná minuta bez sekund", slot: 1, sod: 7*3600 + 42*60 + 5, wantErr: ErrInvalidSlotTime},
		{name: "stejná minuta, jiná zadaná sekunda", slot: 1, sod: 7*3600 + 42*60 + 5, secondGiven: true},
		{name: "minuta jiného slotu", slot: 1, sod: 8*3600 + 5*60 + 59, secondGiven: true, wantErr: ErrInvalidSlotTime},
		{name: "dnes zachycená minuta", slot: 1, sod: 13*3600 + 33*60 + 1, secondGiven: true, caught: "13:33", wantErr: ErrInvalidSlotTime},
		{name: "dnes zachycená jiná minuta nevadí", slot: 1, sod: 13*3600 + 34*60, secondGiven: true, caught: "13:33"},
		{name: "denní limit", slot: 1, sod: 13 * 3600, secondGiven: true, rerolledOn: today, wantErr: ErrRerollLimit},
		{name: "limit z včerejška neplatí", slot: 1, sod: 13 * 3600, secondGiven: true, rerolledOn: "2026-12-18"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := context.Background()
			s := openTest(t)
			pid := newPlayer(t, s, "a")
			draw, _ := seqDraw(t0742, t0805, t0933)
			if _, err := s.EnsureSlots(ctx, pid, 1000, draw); err != nil {
				t.Fatal(err)
			}
			if tt.caught != "" {
				if err := s.CreateCatch(ctx, NewCatch{PlayerID: pid, LuckyMinute: tt.caught, LocalDate: today, ReceivedAtMs: 5, Score: 30, DateMinute: true, SecondsMult: 1, DayMult: 1}); err != nil {
					t.Fatal(err)
				}
			}
			if tt.rerolledOn != "" {
				if _, err := s.db.Exec(`UPDATE players SET slots_rerolled_on = ? WHERE id = ?`, tt.rerolledOn, pid); err != nil {
					t.Fatal(err)
				}
			}
			before, _ := s.Slots(ctx, pid)
			sl, err := s.SetSlot(ctx, pid, tt.slot, tt.sod, tt.secondGiven, today, now)
			if err != tt.wantErr {
				t.Fatalf("err = %v, čekám %v", err, tt.wantErr)
			}
			after, _ := s.Slots(ctx, pid)
			if tt.wantErr != nil {
				if fmt.Sprint(after) != fmt.Sprint(before) {
					t.Fatalf("chyba nesmí měnit sloty: %+v", after)
				}
				return
			}
			if sl.Slot != tt.slot || sl.SecondOfDay != tt.sod || sl.SinceMs != now || !sl.Custom {
				t.Fatalf("vrácený slot: %+v", sl)
			}
			if got := after[tt.slot-1]; got != sl {
				t.Fatalf("uložený slot %+v != %+v", got, sl)
			}
			for i, o := range after { // ostatní sloty beze změny
				if i != tt.slot-1 && o != before[i] {
					t.Errorf("slot %d se změnil: %+v", o.Slot, o)
				}
			}
			if _, rerolled, _ := s.SlotsToday(ctx, pid, today); !rerolled {
				t.Error("změna musí spotřebovat denní limit")
			}
		})
	}
}

func TestSetSlotSharesLimitWithRerollAndRerollClearsCustom(t *testing.T) {
	ctx := context.Background()
	s := openTest(t)
	pid := newPlayer(t, s, "a")
	draw, _ := seqDraw(t0742, t0805, t0933)
	if _, err := s.EnsureSlots(ctx, pid, 1000, draw); err != nil {
		t.Fatal(err)
	}
	if slots, _ := s.Slots(ctx, pid); slots[0].Custom || slots[1].Custom || slots[2].Custom {
		t.Fatalf("losované sloty nejsou vlastní: %+v", slots)
	}
	if _, err := s.SetSlot(ctx, pid, 1, 12*3600+5*60+33, true, "2026-12-19", 2000); err != nil {
		t.Fatal(err)
	}
	rdraw, _ := seqDraw(t1014)
	if _, err := s.RerollSlot(ctx, pid, 2, "2026-12-19", 3000, rdraw); err != ErrRerollLimit {
		t.Fatalf("reroll po ručním nastavení: %v", err)
	}
	if _, err := s.SetSlot(ctx, pid, 3, 13*3600, true, "2026-12-19", 3000); err != ErrRerollLimit {
		t.Fatalf("druhé ruční nastavení: %v", err)
	}
	// další den: reroll vlastního slotu ho vrátí mezi náhodné a vynuluje stáří
	sl, err := s.RerollSlot(ctx, pid, 1, "2026-12-20", 4000, rdraw)
	if err != nil || sl.Custom || sl.SinceMs != 4000 {
		t.Fatalf("reroll: %+v %v", sl, err)
	}
	if slots, _ := s.Slots(ctx, pid); slots[0].Custom {
		t.Fatalf("reroll musí vynulovat custom: %+v", slots)
	}
	// a po rerollu už ten den ruční nastavení neprojde
	if _, err := s.SetSlot(ctx, pid, 2, 13*3600, true, "2026-12-20", 5000); err != ErrRerollLimit {
		t.Fatalf("ruční nastavení po rerollu: %v", err)
	}
}

func TestCustomSlotCatchIsFlaggedInHistoryAndSummary(t *testing.T) {
	ctx := context.Background()
	s := openTest(t)
	pid := newPlayer(t, s, "a")
	base := NewCatch{PlayerID: pid, LocalDate: "2026-12-19", Score: 30, SecondsMult: 1, DayMult: 1}
	for i, c := range []NewCatch{
		{LuckyMinute: "07:42", Slot: ptr(1), CustomSlot: true, ReceivedAtMs: 100},
		{LuckyMinute: "08:05", Slot: ptr(2), ReceivedAtMs: 200},
		{LuckyMinute: "19:12", DateMinute: true, ReceivedAtMs: 300},
	} {
		c.PlayerID, c.LocalDate, c.Score, c.SecondsMult, c.DayMult = base.PlayerID, base.LocalDate, base.Score, base.SecondsMult, base.DayMult
		if err := s.CreateCatch(ctx, c); err != nil {
			t.Fatalf("#%d: %v", i, err)
		}
	}
	items, _, err := s.PlayerHistory(ctx, pid, 10)
	if err != nil || len(items) != 3 {
		t.Fatalf("%+v %v", items, err)
	}
	// od nejnovější: datová, osobní náhodná, osobní vlastní
	want := []struct {
		kind   string
		custom bool
	}{{"date", false}, {"personal", false}, {"personal", true}}
	for i, w := range want {
		if items[i].CatchKind != w.kind || items[i].CustomSlot != w.custom {
			t.Errorf("#%d: %+v", i, items[i])
		}
	}
	if err := s.CreateCatch(ctx, NewCatch{PlayerID: pid, LuckyMinute: "09:09", LocalDate: "2026-12-20", ReceivedAtMs: 400, Score: 30, Slot: ptr(3), CustomSlot: true, SecondsMult: 1, DayMult: 1}); err != nil {
		t.Fatal(err)
	}
	ps, err := s.PlayerSummaryByShareID(ctx, "sharea", 1000)
	if err != nil || ps.Last == nil || !ps.Last.CustomSlot || ps.Catches != 4 {
		t.Fatalf("souhrn: %+v %v", ps, err)
	}
}

// Smoke test migrace 00008: databáze vytvořená verzí 2.0 (schéma 00007) s hráčem, sloty a zachyceními
// se po spuštění nové verze otevře, staré sloty jsou „náhodné“ a nové funkce fungují.
func TestMigration00008KeepsOldRows(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "v7.db")
	db, err := sql.Open("sqlite", "file:"+path+"?_pragma=foreign_keys(1)")
	if err != nil {
		t.Fatal(err)
	}
	goose.SetBaseFS(migrations.FS)
	if err := goose.SetDialect("sqlite3"); err != nil {
		t.Fatal(err)
	}
	if err := goose.UpTo(db, ".", 7); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`INSERT INTO players (id, device_hash, token_hash, nickname, share_id, tz_offset, created_at) VALUES (1, 'd', 't', 'Stará', 'share1234', 60, 1)`,
		`INSERT INTO player_slots (player_id, slot, second_of_day, since_ms) VALUES (1, 1, 27738, 1000), (1, 2, 29109, 1000), (1, 3, 34430, 1000)`,
		`INSERT INTO catches (player_id, lucky_minute, local_date, received_at, usage_minutes, score, kind, slot, seconds_mult, day_mult, personal_mult) VALUES (1, '07:42', '2026-12-18', 1000, NULL, 30, 'personal', 1, 1, 1, 1.0)`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	db.Close()

	s, err := Open(ctx, path) // spustí 00008
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	slots, err := s.Slots(ctx, 1)
	if err != nil || len(slots) != 3 || slots[0].Custom || slots[1].Custom || slots[2].Custom || slots[0].SecondOfDay != 27738 {
		t.Fatalf("staré sloty: %+v %v", slots, err)
	}
	items, _, err := s.PlayerHistory(ctx, 1, 10)
	if err != nil || len(items) != 1 || items[0].CustomSlot || items[0].CatchKind != "personal" {
		t.Fatalf("stará historie: %+v %v", items, err)
	}
	if _, err := s.SetSlot(ctx, 1, 1, 12*3600+5*60+33, true, "2026-12-21", 9999); err != nil {
		t.Fatalf("ruční nastavení na migrované databázi: %v", err)
	}
	if err := s.CreateCatch(ctx, NewCatch{PlayerID: 1, LuckyMinute: "21:12", LocalDate: "2026-12-21", ReceivedAtMs: 10000, Score: 180, SecondsMult: 1, DayMult: 3}); err != nil {
		t.Fatal(err)
	}
	if err := s.CreateCatch(ctx, NewCatch{PlayerID: 1, LuckyMinute: "12:21", LocalDate: "2026-12-21", ReceivedAtMs: 10001, Score: 30, DateMinute: true, SecondsMult: 1, DayMult: 1}); err != nil {
		t.Fatal(err)
	}
	// a návrat o verzi zpět (goose down) neshodí databázi
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	db, err = sql.Open("sqlite", "file:"+path+"?_pragma=foreign_keys(1)")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := goose.DownTo(db, ".", 7); err != nil {
		t.Fatalf("down 00008: %v", err)
	}
}
