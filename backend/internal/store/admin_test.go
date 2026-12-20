package store

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pressly/goose/v3"

	"github.com/zdendaf/happytime/backend/migrations"
)

func addCatch(t *testing.T, s *Store, pid int64, minute, date string, at int64, score int) int64 {
	t.Helper()
	if err := s.CreateCatch(context.Background(), NewCatch{PlayerID: pid, LuckyMinute: minute, LocalDate: date, ReceivedAtMs: at, Score: score, SecondsMult: 1, DayMult: 1}); err != nil {
		t.Fatal(err)
	}
	var id int64
	if err := s.db.QueryRow(`SELECT id FROM catches WHERE player_id = ? AND lucky_minute = ? AND local_date = ?`, pid, minute, date).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func auditCount(t *testing.T, s *Store) int {
	t.Helper()
	var n int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM admin_audit`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestBanAndUnbanWithExpiry(t *testing.T) {
	ctx := context.Background()
	s := openTest(t)
	pid := newPlayer(t, s, "a")
	const now = int64(1_000_000)

	if err := s.BanPlayer(ctx, "zdenek", pid, "podvod", now+60_000, false, now); err != nil {
		t.Fatal(err)
	}
	if err := s.BanPlayer(ctx, "zdenek", pid, "podvod", 0, false, now); !errors.Is(err, ErrConflict) {
		t.Fatalf("opakovaný ban: %v", err)
	}
	if n := auditCount(t, s); n != 1 {
		t.Fatalf("audit po 409 = %d, má zůstat 1", n)
	}
	p, err := s.PlayerByTokenHash(ctx, "at")
	if err != nil || !p.Banned(now) || !p.Banned(now+59_999) || p.Banned(now+60_000) {
		t.Fatalf("efektivní ban: %+v %v", p, err)
	}
	// po vypršení se ban vyhodnotí jako neplatný a lze ho nahradit novým
	if err := s.UnbanPlayer(ctx, "zdenek", pid, "omyl", now+120_000); !errors.Is(err, ErrConflict) {
		t.Fatalf("odban vypršelého: %v", err)
	}
	if err := s.BanPlayer(ctx, "zdenek", pid, "znovu", 0, false, now+120_000); err != nil {
		t.Fatalf("nový ban po vypršení: %v", err)
	}
	if err := s.UnbanPlayer(ctx, "zdenek", pid, "omyl", now+130_000); err != nil {
		t.Fatal(err)
	}
	if err := s.UnbanPlayer(ctx, "zdenek", pid, "omyl", now+130_000); !errors.Is(err, ErrConflict) {
		t.Fatalf("opakovaný odban: %v", err)
	}
	if err := s.BanPlayer(ctx, "zdenek", 999, "x", 0, false, now); !errors.Is(err, ErrNotFound) {
		t.Fatalf("neexistující: %v", err)
	}
	a, err := s.ListAudit(ctx, AuditFilter{Target: "player:1"})
	if err != nil || len(a) != 3 || a[0].Action != ActionPlayerUnban || a[2].Action != ActionPlayerBan || a[2].Actor != "zdenek" {
		t.Fatalf("audit: %+v %v", a, err)
	}
}

func TestBannedPlayerHiddenFromLeaderboardAndSummary(t *testing.T) {
	ctx := context.Background()
	s := openTest(t)
	a, b := newPlayer(t, s, "a"), newPlayer(t, s, "b")
	addCatch(t, s, a, "11:11", "2026-12-19", 5_000, 100)
	addCatch(t, s, b, "11:11", "2026-12-19", 5_000, 50)
	const now = int64(10_000)
	rows, _ := s.Leaderboard(ctx, nil, now, 10, 0)
	if len(rows) != 2 || rows[0].ShareID != "sharea" {
		t.Fatalf("před banem: %+v", rows)
	}
	if err := s.BanPlayer(ctx, "x", a, "test", now+1000, false, now); err != nil {
		t.Fatal(err)
	}
	rows, _ = s.Leaderboard(ctx, nil, now, 10, 0)
	if len(rows) != 1 || rows[0].ShareID != "shareb" {
		t.Fatalf("po banu: %+v", rows)
	}
	if _, err := s.PlayerSummaryByShareID(ctx, "sharea", now); !errors.Is(err, ErrNotFound) {
		t.Fatalf("souhrn zablokovaného: %v", err)
	}
	// po vypršení banu je hráč zase vidět
	rows, _ = s.Leaderboard(ctx, nil, now+1000, 10, 0)
	if len(rows) != 2 {
		t.Fatalf("po vypršení: %+v", rows)
	}
	if _, err := s.PlayerSummaryByShareID(ctx, "sharea", now+1000); err != nil {
		t.Fatalf("souhrn po vypršení: %v", err)
	}
	// data zůstala
	if h, _, err := s.PlayerHistory(ctx, a, 10); err != nil || len(h) != 1 {
		t.Fatalf("historie: %v %v", h, err)
	}
}

func TestVoidCatchExcludedFromTotalsAndKeepsKey(t *testing.T) {
	ctx := context.Background()
	s := openTest(t)
	a, b := newPlayer(t, s, "a"), newPlayer(t, s, "b")
	c1 := addCatch(t, s, a, "11:11", "2026-12-19", 5_000, 100)
	addCatch(t, s, a, "12:12", "2026-12-19", 6_000, 40)
	addCatch(t, s, b, "11:11", "2026-12-19", 5_000, 30)
	const now = int64(10_000)

	if err := s.VoidCatch(ctx, "x", c1, "podvod", now); err != nil {
		t.Fatal(err)
	}
	if err := s.VoidCatch(ctx, "x", c1, "podvod", now); !errors.Is(err, ErrConflict) {
		t.Fatalf("opakované zneplatnění: %v", err)
	}
	if err := s.VoidCatch(ctx, "x", 9999, "podvod", now); !errors.Is(err, ErrNotFound) {
		t.Fatalf("neexistující: %v", err)
	}
	rows, _ := s.Leaderboard(ctx, nil, now, 10, 0)
	if len(rows) != 2 || rows[0].ShareID != "sharea" || rows[0].Score != 40 || rows[0].Catches != 1 {
		t.Fatalf("žebříček: %+v", rows)
	}
	ps, err := s.PlayerSummaryByShareID(ctx, "sharea", now)
	if err != nil || ps.TotalScore != 40 || ps.Catches != 1 || ps.Last == nil || ps.Last.LuckyMinute != "12:12" {
		t.Fatalf("souhrn: %+v %v", ps, err)
	}
	h, _, _ := s.PlayerHistory(ctx, a, 10)
	voided := 0
	for _, it := range h {
		if it.Voided {
			voided++
		}
	}
	if len(h) != 2 || voided != 1 {
		t.Fatalf("historie označuje zneplatněné: %+v", h)
	}
	// klíč zůstává obsazený: tutéž minutu ten den hráč znovu nezachytí
	err = s.CreateCatch(ctx, NewCatch{PlayerID: a, LuckyMinute: "11:11", LocalDate: "2026-12-19", ReceivedAtMs: 7_000, Score: 100, SecondsMult: 1, DayMult: 1})
	if !errors.Is(err, ErrAlreadyCaught) {
		t.Fatalf("opakované zachycení zneplatněné minuty: %v", err)
	}

	// hromadně od data; bez platných zachycení 409
	n, err := s.VoidPlayerCatches(ctx, "x", a, "farma", "2026-12-20", now)
	if !errors.Is(err, ErrConflict) || n != 0 {
		t.Fatalf("nic od data: %d %v", n, err)
	}
	if n, err = s.VoidPlayerCatches(ctx, "x", a, "farma", "2026-12-19", now); err != nil || n != 1 {
		t.Fatalf("hromadně: %d %v", n, err)
	}
	if rows, _ = s.Leaderboard(ctx, nil, now, 10, 0); len(rows) != 1 || rows[0].ShareID != "shareb" {
		t.Fatalf("hráč bez platných zachycení v žebříčku: %+v", rows)
	}
	d, err := s.PlayerDetail(ctx, a, now)
	if err != nil || d.Totals.Catches != 0 || d.Totals.Voided != 2 || d.Totals.Score != 0 || len(d.RecentCatches) != 2 {
		t.Fatalf("detail: %+v %v", d.Totals, err)
	}
}

func TestDeviceBlock(t *testing.T) {
	ctx := context.Background()
	s := openTest(t)
	pid := newPlayer(t, s, "a")
	if ok, _ := s.IsDeviceBlocked(ctx, "a"); ok {
		t.Fatal("zařízení nemá být blokováno")
	}
	if err := s.BanPlayer(ctx, "x", pid, "farma", 0, true, 10); err != nil {
		t.Fatal(err)
	}
	if ok, err := s.IsDeviceBlocked(ctx, "a"); err != nil || !ok {
		t.Fatalf("po banu s --block-device: %v %v", ok, err)
	}
	if err := s.AddDeviceBlock(ctx, "x", "a", "znovu", 10); !errors.Is(err, ErrConflict) {
		t.Fatalf("duplicitní blokace zařízení: %v", err)
	}
	if err := s.AddDeviceBlock(ctx, "x", strings.Repeat("f", 64), "ručně", 10); err != nil {
		t.Fatal(err)
	}
	// ban + device.block jsou dva záznamy auditu
	if n := auditCount(t, s); n != 3 {
		t.Fatalf("audit = %d", n)
	}
}

func TestIPBlocksLifecycle(t *testing.T) {
	ctx := context.Background()
	s := openTest(t)
	const now = int64(1000)
	b, err := s.AddIPBlock(ctx, "x", "203.0.113.0/24", "farma", now+500, now)
	if err != nil || b.ID == 0 {
		t.Fatal(b, err)
	}
	if _, err := s.AddIPBlock(ctx, "x", "203.0.113.0/24", "farma", 0, now); !errors.Is(err, ErrConflict) {
		t.Fatalf("duplicita: %v", err)
	}
	if _, err := s.AddIPBlock(ctx, "x", "198.51.100.7/32", "spam", 0, now); err != nil {
		t.Fatal(err)
	}
	if l, _ := s.ListIPBlocks(ctx, now+499); len(l) != 2 {
		t.Fatalf("aktivní: %+v", l)
	}
	if l, _ := s.ListIPBlocks(ctx, now+500); len(l) != 1 || l[0].CIDR != "198.51.100.7/32" {
		t.Fatalf("po vypršení: %+v", l)
	}
	// po vypršení lze přidat znovu
	if _, err := s.AddIPBlock(ctx, "x", "203.0.113.0/24", "znovu", 0, now+600); err != nil {
		t.Fatal(err)
	}
	if n, err := s.PurgeExpiredIPBlocks(ctx, now+600); err != nil || n != 1 {
		t.Fatalf("purge: %d %v", n, err)
	}
	if err := s.RemoveIPBlock(ctx, "x", 999, "x", now); !errors.Is(err, ErrNotFound) {
		t.Fatalf("neexistující: %v", err)
	}
	if err := s.RemoveIPBlock(ctx, "x", b.ID, "x", now); !errors.Is(err, ErrNotFound) {
		t.Fatalf("smazaná/vypršelá: %v", err)
	}
	if l, _ := s.ListIPBlocks(ctx, now+600); len(l) != 2 {
		t.Fatalf("seznam: %+v", l)
	}
	if err := s.RemoveIPBlock(ctx, "x", l0ID(t, s, now+600), "omyl", now+600); err != nil {
		t.Fatal(err)
	}
}

func l0ID(t *testing.T, s *Store, now int64) int64 {
	t.Helper()
	l, err := s.ListIPBlocks(context.Background(), now)
	if err != nil || len(l) == 0 {
		t.Fatal(l, err)
	}
	return l[0].ID
}

func TestRenamePlayer(t *testing.T) {
	ctx := context.Background()
	s := openTest(t)
	pid := newPlayer(t, s, "a")
	got, err := s.RenamePlayer(ctx, "x", pid, "urážlivé", "Nové jméno", 5)
	if err != nil || got != "Nové jméno" {
		t.Fatal(got, err)
	}
	got, err = s.RenamePlayer(ctx, "x", pid, "urážlivé", "", 6)
	if err != nil || got != "Hráč-shar" {
		t.Fatalf("neutrální jméno: %q %v", got, err)
	}
	a, _ := s.ListAudit(ctx, AuditFilter{Target: "player:1"})
	if len(a) != 2 || !strings.Contains(a[1].Detail, `"from":"pa"`) || !strings.Contains(a[1].Detail, `"to":"Nové jméno"`) {
		t.Fatalf("audit: %+v", a)
	}
	if _, err := s.RenamePlayer(ctx, "x", 99, "x", "", 6); !errors.Is(err, ErrNotFound) {
		t.Fatalf("neexistující: %v", err)
	}
}

func TestAdminDeleteKeepsAuditAndBlocksDevice(t *testing.T) {
	ctx := context.Background()
	s := openTest(t)
	pid := newPlayer(t, s, "a")
	addCatch(t, s, pid, "11:11", "2026-12-19", 5, 10)
	if err := s.BanPlayer(ctx, "x", pid, "nejdřív ban", 0, false, 10); err != nil {
		t.Fatal(err)
	}
	if err := s.AdminDeletePlayer(ctx, "x", pid, "závažné porušení", true, 20); err != nil {
		t.Fatal(err)
	}
	if err := s.AdminDeletePlayer(ctx, "x", pid, "závažné porušení", true, 20); !errors.Is(err, ErrNotFound) {
		t.Fatalf("opakované smazání: %v", err)
	}
	var n int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM players`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("hráč zůstal: %d %v", n, err)
	}
	a, _ := s.ListAudit(ctx, AuditFilter{Target: "player:1"})
	if len(a) != 3 { // ban, delete, device.block
		t.Fatalf("audit po smazání: %+v", a)
	}
	if ok, _ := s.IsDeviceBlocked(ctx, "a"); !ok {
		t.Fatal("zařízení po smazání s --block-device má být blokováno")
	}
	// účet smazaný hráčem sám audit nezakládá a nepadá na existujícím auditu
	p2 := newPlayer(t, s, "b")
	if err := s.DeletePlayer(ctx, p2); err != nil {
		t.Fatal(err)
	}
}

func TestChangeAndAuditAreOneTransaction(t *testing.T) {
	ctx := context.Background()
	s := openTest(t)
	pid := newPlayer(t, s, "a")
	if _, err := s.db.Exec(`DROP TABLE admin_audit`); err != nil { // audit selže => změna se musí vrátit
		t.Fatal(err)
	}
	if err := s.BanPlayer(ctx, "x", pid, "test", 0, false, 10); err == nil {
		t.Fatal("ban bez auditu má selhat")
	}
	p, err := s.PlayerByTokenHash(ctx, "at")
	if err != nil || p.Banned(10) {
		t.Fatalf("ban se neměl zapsat: %+v %v", p, err)
	}
	if _, err := s.RenamePlayer(ctx, "x", pid, "test", "Jiné", 10); err == nil {
		t.Fatal("přejmenování bez auditu má selhat")
	}
	if p, _ := s.PlayerByTokenHash(ctx, "at"); p.Nickname != "pa" {
		t.Fatalf("přezdívka se neměla změnit: %q", p.Nickname)
	}
}

func TestSearchPlayers(t *testing.T) {
	ctx := context.Background()
	s := openTest(t)
	a, b := newPlayer(t, s, "a"), newPlayer(t, s, "b")
	addCatch(t, s, a, "11:11", "2026-12-19", 5, 70)
	if err := s.BanPlayer(ctx, "x", b, "t", 0, false, 10); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		q      string
		banned bool
		want   []int64
	}{
		{"", false, []int64{a, b}}, {"pa", false, []int64{a}}, {"P", false, []int64{a, b}}, {"sharea", false, []int64{a}},
		{"2", false, []int64{b}}, {"", true, []int64{b}}, {"zzz", false, nil}, {"%", false, nil},
	} {
		got, err := s.SearchPlayers(ctx, tc.q, tc.banned, 20, 50, 0)
		if err != nil || len(got) != len(tc.want) {
			t.Fatalf("q=%q banned=%v: %+v %v", tc.q, tc.banned, got, err)
		}
		for i, id := range tc.want {
			if got[i].ID != id {
				t.Fatalf("q=%q: %+v", tc.q, got)
			}
		}
	}
	got, _ := s.SearchPlayers(ctx, "pa", false, 20, 50, 0)
	if got[0].Totals.Score != 70 || got[0].Totals.Catches != 1 {
		t.Fatalf("součty: %+v", got[0].Totals)
	}
}

// Migrace 00007: databáze ve verzi 6 se starými daty se otevře a staré řádky zůstanou platné.
func TestMigration00007KeepsOldRows(t *testing.T) {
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
	if err := goose.UpTo(db, ".", 6); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`INSERT INTO players (id, device_hash, token_hash, nickname, share_id, tz_offset, created_at) VALUES (1, 'd', 't', 'Stará', 'share1234', 60, 1)`,
		`INSERT INTO catches (player_id, lucky_minute, local_date, received_at, usage_minutes, score) VALUES (1, '11:11', '2026-12-01', 1000, 3, 200)`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	db.Close()

	s, err := Open(ctx, path) // spustí 00007
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	p, err := s.PlayerByTokenHash(ctx, "t")
	if err != nil || p.Banned(1<<40) {
		t.Fatalf("starý hráč nemá být zablokován: %+v %v", p, err)
	}
	rows, err := s.Leaderboard(ctx, nil, 2000, 10, 0)
	if err != nil || len(rows) != 1 || rows[0].Score != 200 {
		t.Fatalf("žebříček: %+v %v", rows, err)
	}
	ps, err := s.PlayerSummaryByShareID(ctx, "share1234", 2000)
	if err != nil || ps.TotalScore != 200 || ps.Catches != 1 {
		t.Fatalf("souhrn: %+v %v", ps, err)
	}
	for _, table := range []string{"ip_blocks", "device_blocks", "admin_audit"} {
		var n int
		if err := s.db.QueryRow(`SELECT COUNT(*) FROM ` + table).Scan(&n); err != nil || n != 0 {
			t.Fatalf("%s: %d %v", table, n, err)
		}
	}
	var n int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE name = 'player_ips'`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("player_ips patří do fáze 2: %d %v", n, err)
	}
}
