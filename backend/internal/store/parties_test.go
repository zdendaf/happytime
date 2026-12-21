package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"path/filepath"
	"testing"

	"github.com/pressly/goose/v3"

	"github.com/zdendaf/happytime/backend/internal/game"
	"github.com/zdendaf/happytime/backend/migrations"
)

const (
	pDate    = "2026-12-21"
	pMinute  = "11:11"
	pNow     = int64(1_000_000)
	pWindow  = int64(20_000)
	pDeadl   = pNow + 65_000
	pGroupOK = "ok"
)

// catchWith uloží šťastné zachycení s daným skóre a raw_score (0 = NULL jako u starých řádků).
func catchWith(t *testing.T, s *Store, pid int64, minute, date string, score int, raw float64) int64 {
	t.Helper()
	if err := s.CreateCatch(context.Background(), NewCatch{PlayerID: pid, LuckyMinute: minute, LocalDate: date, ReceivedAtMs: pNow,
		Score: score, RawScore: raw, SecondsMult: 1, DayMult: 1}); err != nil {
		t.Fatal(err)
	}
	return catchID(t, s, pid, minute, date)
}

func catchID(t *testing.T, s *Store, pid int64, minute, date string) int64 {
	t.Helper()
	var id int64
	if err := s.db.QueryRow(`SELECT id FROM catches WHERE player_id = ? AND lucky_minute = ? AND local_date = ?`, pid, minute, date).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

type catchRow struct {
	Score   int
	Mult    float64
	PartyID sql.NullInt64
	Raw     sql.NullFloat64
}

func catchState(t *testing.T, s *Store, pid int64, minute, date string) catchRow {
	t.Helper()
	var r catchRow
	if err := s.db.QueryRow(`SELECT score, group_mult, party_id, raw_score FROM catches WHERE player_id = ? AND lucky_minute = ? AND local_date = ?`,
		pid, minute, date).Scan(&r.Score, &r.Mult, &r.PartyID, &r.Raw); err != nil {
		t.Fatal(err)
	}
	return r
}

func newParty(founder int64, minute, hash string) NewParty {
	return NewParty{FounderID: founder, LocalDate: pDate, Minute: minute, TokenHash: hash, NowMs: pNow, JoinUntilMs: pNow + pWindow, DeadlineMs: pDeadl}
}

// founded založí partu hráče pid v minutě 11:11 (zachycení vytvoří) a vrátí ji.
func founded(t *testing.T, s *Store, pid int64, hash string, score int, raw float64) PartyInfo {
	t.Helper()
	catchWith(t, s, pid, pMinute, pDate, score, raw)
	info, created, err := s.CreateParty(context.Background(), newParty(pid, pMinute, hash))
	if err != nil || !created {
		t.Fatalf("založení party: %v %v", created, err)
	}
	return info
}

func TestCreateParty(t *testing.T) {
	ctx := context.Background()
	s := openTest(t)
	a := newPlayer(t, s, "a")

	tests := []struct {
		name  string
		setup func()
		np    NewParty
		want  error
	}{
		{"bez zachycení", func() {}, newParty(a, pMinute, "h1"), ErrNoCatch},
		{"jiná minuta než zachycená", func() { catchWith(t, s, a, "12:12", pDate, 100, 100) }, newParty(a, pMinute, "h1"), ErrNoCatch},
		{"osobní zachycení nestačí", func() {
			if err := s.CreateCatch(ctx, NewCatch{PlayerID: a, LuckyMinute: "07:42", LocalDate: pDate, ReceivedAtMs: pNow, Score: 30, Slot: ptr(1), SecondsMult: 1, DayMult: 1}); err != nil {
				t.Fatal(err)
			}
		}, newParty(a, "07:42", "h1"), ErrNoCatch},
		{"zneplatněné zachycení nestačí", func() {
			id := catchWith(t, s, a, "13:13", pDate, 100, 100)
			if err := s.VoidCatch(ctx, "x", id, "r", pNow); err != nil {
				t.Fatal(err)
			}
		}, newParty(a, "13:13", "h1"), ErrNoCatch},
		{"po konci minuty a tolerance", func() { catchWith(t, s, a, pMinute, pDate, 100, 100) }, func() NewParty {
			np := newParty(a, pMinute, "h1")
			np.NowMs = pDeadl + 1
			return np
		}(), ErrPartyClosed},
		{"přesně na hranici tolerance", func() {}, func() NewParty {
			np := newParty(a, pMinute, "h1")
			np.NowMs = pDeadl
			return np
		}(), nil},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			tc.setup()
			_, _, err := s.CreateParty(ctx, tc.np)
			if !errors.Is(err, tc.want) {
				t.Fatalf("err = %v, want %v", err, tc.want)
			}
		})
	}
}

func TestCreatePartyIsIdempotentAndLinksFounderCatch(t *testing.T) {
	ctx := context.Background()
	s := openTest(t)
	a := newPlayer(t, s, "a")
	info := founded(t, s, a, "h1", 100, 100)
	if len(info.Members) != 1 || !info.Members[0].Founder || info.Members[0].PlayerID != a || info.MultiplierTenths() != 10 {
		t.Fatalf("zakladatel je člen č. 1: %+v", info)
	}
	if c := catchState(t, s, a, pMinute, pDate); !c.PartyID.Valid || c.PartyID.Int64 != info.ID || c.Mult != 1 || c.Score != 100 {
		t.Fatalf("zachycení zakladatele: %+v", c)
	}
	again, created, err := s.CreateParty(ctx, newParty(a, pMinute, "h2-jiny-hash"))
	if err != nil || created || again.ID != info.ID {
		t.Fatalf("opakované založení: %+v %v %v", again, created, err)
	}
	// nový kód se nevydal: původní hash stále platí, nový ne
	if _, err := s.JoinParty(ctx, newPlayer(t, s, "b"), "h2-jiny-hash", pNow); !errors.Is(err, ErrPartyNotFound) {
		t.Fatalf("nový hash nesmí platit: %v", err)
	}
	// idempotence platí i po konci minuty a při vyčerpaném denním limitu
	np := newParty(a, pMinute, "h3")
	np.NowMs = pDeadl + 10_000
	if again, created, err = s.CreateParty(ctx, np); err != nil || created || again.ID != info.ID {
		t.Fatalf("idempotence po okně: %+v %v %v", again, created, err)
	}
}

func TestPartyDailyLimitAppliesToFoundingAndJoining(t *testing.T) {
	ctx := context.Background()
	s := openTest(t)
	a, x := newPlayer(t, s, "a"), newPlayer(t, s, "x")
	minutes := []string{"11:11", "12:12", "13:13", "22:22"}
	for i, m := range minutes[:3] {
		catchWith(t, s, a, m, pDate, 100, 100)
		if _, _, err := s.CreateParty(ctx, newParty(a, m, fmt.Sprintf("a%d", i))); err != nil {
			t.Fatalf("parta %d: %v", i, err)
		}
	}
	catchWith(t, s, a, minutes[3], pDate, 100, 100)
	if _, _, err := s.CreateParty(ctx, newParty(a, minutes[3], "a3")); !errors.Is(err, ErrPartyLimit) {
		t.Fatalf("čtvrtá parta zakladatele: %v", err)
	}
	// jiný den limit nemá
	catchWith(t, s, a, "11:11", "2026-12-22", 100, 100)
	np := newParty(a, "11:11", "next-day")
	np.LocalDate = "2026-12-22"
	if _, _, err := s.CreateParty(ctx, np); err != nil {
		t.Fatalf("další den: %v", err)
	}

	// připojení k další partě se počítá do téhož limitu: x založí tři party sám, čtvrtá (cizí) ho odmítne
	for i, m := range minutes[:3] {
		catchWith(t, s, x, m, pDate, 100, 100)
		if _, _, err := s.CreateParty(ctx, newParty(x, m, fmt.Sprintf("x%d", i))); err != nil {
			t.Fatalf("x parta %d: %v", i, err)
		}
	}
	d := newPlayer(t, s, "d")
	catchWith(t, s, d, minutes[3], pDate, 100, 100)
	if _, _, err := s.CreateParty(ctx, newParty(d, minutes[3], "d0")); err != nil {
		t.Fatal(err)
	}
	catchWith(t, s, x, minutes[3], pDate, 100, 100)
	if _, err := s.JoinParty(ctx, x, "d0", pNow); !errors.Is(err, ErrPartyLimit) {
		t.Fatalf("připojení nad limit: %v", err)
	}
}

func TestJoinPartyConditions(t *testing.T) {
	ctx := context.Background()
	type env struct {
		s       *Store
		a, b, c int64 // zakladatel, hráč, třetí hráč
	}
	tests := []struct {
		name  string
		setup func(e env) (token string, now int64, player int64)
		want  error
	}{
		{"neznámý kód", func(e env) (string, int64, int64) { return "nope", pNow, e.b }, ErrPartyNotFound},
		{"v okně, přesně na konci", func(e env) (string, int64, int64) {
			catchWith(t, e.s, e.b, pMinute, pDate, 100, 100)
			return "h1", pNow + pWindow, e.b
		}, nil},
		{"po okně", func(e env) (string, int64, int64) {
			catchWith(t, e.s, e.b, pMinute, pDate, 100, 100)
			return "h1", pNow + pWindow + 1, e.b
		}, ErrPartyClosed},
		{"bez zachycení", func(e env) (string, int64, int64) { return "h1", pNow, e.b }, ErrNoCatch},
		{"zachycení jiné minuty", func(e env) (string, int64, int64) {
			catchWith(t, e.s, e.b, "12:12", pDate, 100, 100)
			return "h1", pNow, e.b
		}, ErrNoCatch},
		{"zachycení téže minuty jiného dne", func(e env) (string, int64, int64) {
			catchWith(t, e.s, e.b, pMinute, "2026-12-20", 100, 100)
			return "h1", pNow, e.b
		}, ErrNoCatch},
		{"osobní zachycení téže minuty", func(e env) (string, int64, int64) {
			if err := e.s.CreateCatch(ctx, NewCatch{PlayerID: e.b, LuckyMinute: pMinute, LocalDate: pDate, ReceivedAtMs: pNow, Score: 30, Slot: ptr(1), SecondsMult: 1, DayMult: 1}); err != nil {
				t.Fatal(err)
			}
			return "h1", pNow, e.b
		}, ErrNoCatch},
		{"zneplatněné zachycení", func(e env) (string, int64, int64) {
			id := catchWith(t, e.s, e.b, pMinute, pDate, 100, 100)
			if err := e.s.VoidCatch(ctx, "x", id, "r", pNow); err != nil {
				t.Fatal(err)
			}
			return "h1", pNow, e.b
		}, ErrNoCatch},
		{"zakladatel do vlastní party", func(e env) (string, int64, int64) { return "h1", pNow, e.a }, ErrOwnParty},
		{"hráč je už v jiné partě téže minuty", func(e env) (string, int64, int64) {
			catchWith(t, e.s, e.b, pMinute, pDate, 100, 100)
			// b založí vlastní partu téže minuty (stejná minuta, jiná parta)
			if _, _, err := e.s.CreateParty(ctx, newParty(e.b, pMinute, "hb")); err != nil {
				t.Fatal(err)
			}
			return "h1", pNow, e.b
		}, ErrOwnParty},
		{"dvojice už dnes partu měla (b byl členem a-ovy party jiné minuty)", func(e env) (string, int64, int64) {
			catchWith(t, e.s, e.a, "12:12", pDate, 100, 100)
			catchWith(t, e.s, e.b, "12:12", pDate, 100, 100)
			if _, _, err := e.s.CreateParty(ctx, newParty(e.a, "12:12", "h2")); err != nil {
				t.Fatal(err)
			}
			if _, err := e.s.JoinParty(ctx, e.b, "h2", pNow); err != nil {
				t.Fatal(err)
			}
			catchWith(t, e.s, e.b, pMinute, pDate, 100, 100)
			return "h1", pNow, e.b
		}, ErrPairLimit},
		{"dvojice už dnes partu měla (obráceně: a byl členem b-ovy party)", func(e env) (string, int64, int64) {
			catchWith(t, e.s, e.a, "12:12", pDate, 100, 100)
			catchWith(t, e.s, e.b, "12:12", pDate, 100, 100)
			if _, _, err := e.s.CreateParty(ctx, newParty(e.b, "12:12", "h2")); err != nil {
				t.Fatal(err)
			}
			if _, err := e.s.JoinParty(ctx, e.a, "h2", pNow); err != nil {
				t.Fatal(err)
			}
			catchWith(t, e.s, e.b, pMinute, pDate, 100, 100)
			return "h1", pNow, e.b
		}, ErrPairLimit},
		{"dvojice z minulého dne se neřeší", func(e env) (string, int64, int64) {
			catchWith(t, e.s, e.a, "12:12", "2026-12-20", 100, 100)
			catchWith(t, e.s, e.b, "12:12", "2026-12-20", 100, 100)
			np := newParty(e.a, "12:12", "h2")
			np.LocalDate = "2026-12-20"
			if _, _, err := e.s.CreateParty(ctx, np); err != nil {
				t.Fatal(err)
			}
			if _, err := e.s.JoinParty(ctx, e.b, "h2", pNow); err != nil {
				t.Fatal(err)
			}
			catchWith(t, e.s, e.b, pMinute, pDate, 100, 100)
			return "h1", pNow, e.b
		}, nil},
		{"parta má už 10 členů", func(e env) (string, int64, int64) {
			for i := 0; i < game.PartyMaxMembers-1; i++ {
				m := newPlayer(t, e.s, fmt.Sprintf("m%d", i))
				catchWith(t, e.s, m, pMinute, pDate, 100, 100)
				if _, err := e.s.JoinParty(ctx, m, "h1", pNow); err != nil {
					t.Fatalf("člen %d: %v", i+2, err)
				}
			}
			catchWith(t, e.s, e.b, pMinute, pDate, 100, 100)
			return "h1", pNow, e.b
		}, ErrPartyFull},
		{"hráč už má dnes tři party", func(e env) (string, int64, int64) {
			for i, m := range []string{"12:12", "13:13", "22:22"} {
				catchWith(t, e.s, e.b, m, pDate, 100, 100)
				if _, _, err := e.s.CreateParty(ctx, newParty(e.b, m, fmt.Sprintf("hb%d", i))); err != nil {
					t.Fatal(err)
				}
			}
			catchWith(t, e.s, e.b, pMinute, pDate, 100, 100)
			return "h1", pNow, e.b
		}, ErrPartyLimit},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			e := env{s: openTest(t)}
			e.a, e.b, e.c = newPlayer(t, e.s, "a"), newPlayer(t, e.s, "b"), newPlayer(t, e.s, "c")
			founded(t, e.s, e.a, "h1", 100, 100)
			token, now, player := tc.setup(e)

			before := catchStateOrZero(e.s, e.b, pMinute, pDate)
			_, err := e.s.JoinParty(ctx, player, hashOf(token), now)
			if !errors.Is(err, tc.want) {
				t.Fatalf("err = %v, want %v", err, tc.want)
			}
			if tc.want != nil && player == e.b {
				// neúspěšné připojení nic nezmění (ani body hráče, ani členy party)
				if got := catchStateOrZero(e.s, e.b, pMinute, pDate); got != before && before != (catchRow{}) {
					t.Fatalf("chyba změnila zachycení: %+v -> %+v", before, got)
				}
				info, err := e.s.PartyByID(ctx, 1)
				if err != nil || len(info.Members) > game.PartyMaxMembers || (tc.want != ErrPartyFull && tc.want != ErrOwnParty && memberOf(info, e.b)) {
					t.Fatalf("po chybě je b v partě: %+v %v", info, err)
				}
			}
		})
	}
}

// hashOf: testy volají store přímo s „hashem“; token h1 je hash založené party.
func hashOf(token string) string { return token }

func catchStateOrZero(s *Store, pid int64, minute, date string) catchRow {
	var r catchRow
	if err := s.db.QueryRow(`SELECT score, group_mult, party_id, raw_score FROM catches WHERE player_id = ? AND lucky_minute = ? AND local_date = ?`,
		pid, minute, date).Scan(&r.Score, &r.Mult, &r.PartyID, &r.Raw); err != nil {
		return catchRow{}
	}
	return r
}

func memberOf(info PartyInfo, pid int64) bool {
	for _, m := range info.Members {
		if m.PlayerID == pid {
			return true
		}
	}
	return false
}

// Připojení přepočte body všech členů a dává násobek podle počtu členů; zaokrouhluje se jednou
// z raw_score, u starého řádku bez raw_score z score.
func TestJoinPartyRecalculatesEveryMember(t *testing.T) {
	ctx := context.Background()
	s := openTest(t)
	a, b, c := newPlayer(t, s, "a"), newPlayer(t, s, "b"), newPlayer(t, s, "c")
	info := founded(t, s, a, "h1", 26, 25.5)   // raw 25,5: 26 b. samotný
	catchWith(t, s, b, pMinute, pDate, 100, 0) // starý řádek bez raw_score
	catchWith(t, s, c, pMinute, pDate, 100, 100)

	res, err := s.JoinParty(ctx, b, "h1", pNow+1)
	if err != nil || !res.Joined || res.Score != 150 || res.Bonus != 50 || res.MultiplierTenths() != 15 || len(res.Members) != 2 {
		t.Fatalf("b: %+v %v", res, err)
	}
	if got := catchState(t, s, a, pMinute, pDate); got.Score != 38 || got.Mult != 1.5 { // round(25,5 × 1,5) = 38 (ne 26 × 1,5 = 39)
		t.Fatalf("zakladatel ve dvou: %+v", got)
	}
	res, err = s.JoinParty(ctx, c, "h1", pNow+2)
	if err != nil || res.Score != 200 || res.Bonus != 100 || res.MultiplierTenths() != 20 {
		t.Fatalf("c: %+v %v", res, err)
	}
	want := map[int64]int{a: 51, b: 200, c: 200} // round(25,5 × 2) = 51; staré score 100 × 2
	for pid, score := range want {
		if got := catchState(t, s, pid, pMinute, pDate); got.Score != score || got.Mult != 2 || got.PartyID.Int64 != info.ID {
			t.Errorf("hráč %d ve třech: %+v, čekám skóre %d", pid, got, score)
		}
	}
	if raw := catchState(t, s, a, pMinute, pDate).Raw; !raw.Valid || raw.Float64 != 25.5 {
		t.Errorf("raw_score se nesmí měnit: %+v", raw)
	}
	if raw := catchState(t, s, b, pMinute, pDate).Raw; !raw.Valid || raw.Float64 != 100 {
		t.Errorf("starému řádku se raw_score při prvním přepočtu doplní ze score: %+v", raw)
	}
	// opakované připojení po ztracené odpovědi: žádná změna
	res, err = s.JoinParty(ctx, b, "h1", pNow+3)
	if err != nil || res.Joined || res.Score != 200 || res.Bonus != 0 {
		t.Fatalf("opakované připojení: %+v %v", res, err)
	}
	// 4., 5. a 6. člen: násobek se zastaví na ×3
	for i, wantTenths := range []int{25, 30, 30} {
		m := newPlayer(t, s, fmt.Sprintf("m%d", i))
		catchWith(t, s, m, pMinute, pDate, 100, 100)
		res, err := s.JoinParty(ctx, m, "h1", pNow+4)
		if err != nil || res.MultiplierTenths() != wantTenths || res.Score != wantTenths*10 {
			t.Fatalf("člen %d: %+v %v", i+4, res, err)
		}
	}
	if got := catchState(t, s, a, pMinute, pDate); got.Score != 77 || got.Mult != 3 { // round(25,5 × 3) = 76,5 → 77
		t.Fatalf("zakladatel v šesti: %+v", got)
	}
}

// Přepočet běží v jedné transakci: selže-li zápis skóre kteréhokoli člena, nezůstane po připojení nic.
func TestJoinPartyIsAtomic(t *testing.T) {
	ctx := context.Background()
	s := openTest(t)
	a, b, c := newPlayer(t, s, "a"), newPlayer(t, s, "b"), newPlayer(t, s, "c")
	founded(t, s, a, "h1", 100, 100)
	catchWith(t, s, b, pMinute, pDate, 100, 100)
	catchWith(t, s, c, pMinute, pDate, 100, 100)
	if _, err := s.JoinParty(ctx, b, "h1", pNow); err != nil {
		t.Fatal(err)
	}
	// při třetím členu (skóre 200) zápis selže na zakladateli nebo b; připojení c se musí vrátit celé
	if _, err := s.db.Exec(`CREATE TRIGGER fail_at_200 BEFORE UPDATE OF score ON catches WHEN NEW.score = 200 BEGIN SELECT RAISE(ABORT, 'boom'); END`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.JoinParty(ctx, c, "h1", pNow); err == nil {
		t.Fatal("čekám chybu z triggeru")
	}
	for _, pid := range []int64{a, b} {
		if got := catchState(t, s, pid, pMinute, pDate); got.Score != 150 || got.Mult != 1.5 {
			t.Errorf("po selhání se body %d nesmí změnit: %+v", pid, got)
		}
	}
	if got := catchState(t, s, c, pMinute, pDate); got.PartyID.Valid || got.Score != 100 || got.Mult != 1 {
		t.Errorf("c nesmí být v partě: %+v", got)
	}
	info, _ := s.PartyByID(ctx, 1)
	if len(info.Members) != 2 {
		t.Errorf("členové po selhání: %+v", info.Members)
	}
}

func TestPartyForMemberAndMembersOrder(t *testing.T) {
	ctx := context.Background()
	s := openTest(t)
	a, b, x := newPlayer(t, s, "a"), newPlayer(t, s, "b"), newPlayer(t, s, "x")
	info := founded(t, s, a, "h1", 100, 100)
	catchWith(t, s, b, pMinute, pDate, 100, 100)
	if _, err := s.JoinParty(ctx, b, "h1", pNow+5); err != nil {
		t.Fatal(err)
	}
	got, err := s.PartyForMember(ctx, info.ID, b)
	if err != nil || len(got.Members) != 2 || !got.Members[0].Founder || got.Members[0].Nickname != "pa" || got.Members[1].Nickname != "pb" {
		t.Fatalf("členové: %+v %v", got, err)
	}
	if _, err := s.PartyForMember(ctx, info.ID, x); !errors.Is(err, ErrPartyNotFound) {
		t.Fatalf("cizí hráč: %v", err)
	}
	if _, err := s.PartyForMember(ctx, 999, a); !errors.Is(err, ErrPartyNotFound) {
		t.Fatalf("neexistující parta: %v", err)
	}
}

// Zneplatnění zachycení člena ho odebere z party a ostatním přepočítá násobek (SPEC-2.2.md §8).
func TestVoidCatchLeavesPartyAndRecalculatesOthers(t *testing.T) {
	ctx := context.Background()
	s := openTest(t)
	a, b, c := newPlayer(t, s, "a"), newPlayer(t, s, "b"), newPlayer(t, s, "c")
	info := founded(t, s, a, "h1", 100, 100)
	for _, p := range []int64{b, c} {
		catchWith(t, s, p, pMinute, pDate, 100, 100)
		if _, err := s.JoinParty(ctx, p, "h1", pNow); err != nil {
			t.Fatal(err)
		}
	}
	if got := catchState(t, s, a, pMinute, pDate); got.Score != 200 {
		t.Fatalf("ve třech: %+v", got)
	}

	if err := s.VoidCatch(ctx, "x", catchID(t, s, b, pMinute, pDate), "podvod", pNow); err != nil {
		t.Fatal(err)
	}
	for _, p := range []int64{a, c} {
		if got := catchState(t, s, p, pMinute, pDate); got.Score != 150 || got.Mult != 1.5 || !got.PartyID.Valid {
			t.Errorf("hráč %d po odebrání b: %+v", p, got)
		}
	}
	if got := catchState(t, s, b, pMinute, pDate); got.PartyID.Valid {
		t.Errorf("zneplatněné zachycení nemá být v partě: %+v", got)
	}
	got, err := s.PartyByID(ctx, info.ID)
	if err != nil || len(got.Members) != 2 || memberOf(got, b) || got.MultiplierTenths() != 15 {
		t.Fatalf("parta po zneplatnění: %+v %v", got, err)
	}
	// zneplatněný hráč se do party znovu nepřipojí (nemá platné zachycení)
	if _, err := s.JoinParty(ctx, b, "h1", pNow); !errors.Is(err, ErrNoCatch) {
		t.Fatalf("znovu připojit: %v", err)
	}
	var detail string
	if err := s.db.QueryRow(`SELECT detail FROM admin_audit ORDER BY id DESC LIMIT 1`).Scan(&detail); err != nil || detail == "" {
		t.Fatalf("audit: %q %v", detail, err)
	}

	// zneplatnění zakladatele: zbylý člen přijde o násobek, zakladatel není v partě
	if err := s.VoidCatch(ctx, "x", catchID(t, s, a, pMinute, pDate), "podvod", pNow); err != nil {
		t.Fatal(err)
	}
	if got := catchState(t, s, c, pMinute, pDate); got.Score != 100 || got.Mult != 1 {
		t.Fatalf("c po zneplatnění zakladatele: %+v", got)
	}
	// poslední člen pryč: parta zmizí
	if err := s.VoidCatch(ctx, "x", catchID(t, s, c, pMinute, pDate), "podvod", pNow); err != nil {
		t.Fatal(err)
	}
	if _, err := s.PartyByID(ctx, info.ID); !errors.Is(err, ErrPartyNotFound) {
		t.Fatalf("prázdná parta má zmizet: %v", err)
	}
}

func TestVoidPlayerCatchesLeavesPartiesAndRecalculates(t *testing.T) {
	ctx := context.Background()
	s := openTest(t)
	a, b, c := newPlayer(t, s, "a"), newPlayer(t, s, "b"), newPlayer(t, s, "c")
	founded(t, s, a, "h1", 100, 100)
	catchWith(t, s, b, pMinute, pDate, 100, 100)
	catchWith(t, s, c, pMinute, pDate, 100, 100)
	for _, p := range []int64{b, c} {
		if _, err := s.JoinParty(ctx, p, "h1", pNow); err != nil {
			t.Fatal(err)
		}
	}
	// druhá parta a b-ovo zachycení z jiného dne mimo partu
	catchWith(t, s, b, "12:12", pDate, 100, 100)
	if _, _, err := s.CreateParty(ctx, newParty(b, "12:12", "hb2")); err != nil {
		t.Fatal(err)
	}
	n, err := s.VoidPlayerCatches(ctx, "x", b, "farma", "", pNow)
	if err != nil || n != 2 {
		t.Fatalf("void: %d %v", n, err)
	}
	for _, p := range []int64{a, c} {
		if got := catchState(t, s, p, pMinute, pDate); got.Score != 150 || got.Mult != 1.5 {
			t.Errorf("hráč %d: %+v", p, got)
		}
	}
	if _, err := s.PartyByID(ctx, 2); !errors.Is(err, ErrPartyNotFound) {
		t.Fatalf("b-ova jednočlenná parta má zmizet: %v", err)
	}
	// zneplatnění od pozdějšího data se party netýká
	if _, err := s.VoidPlayerCatches(ctx, "x", c, "farma", "2026-12-22", pNow); !errors.Is(err, ErrConflict) {
		t.Fatalf("nic k zneplatnění: %v", err)
	}
	if got := catchState(t, s, a, pMinute, pDate); got.Score != 150 {
		t.Fatalf("nezměněno: %+v", got)
	}
}

// Smazání účtu odebere členství; body zbylých členů se zpětně nepřepočítávají (SPEC-2.2.md §8).
func TestDeletePlayerCascadesMembershipWithoutRecalculation(t *testing.T) {
	ctx := context.Background()
	s := openTest(t)
	a, b, c := newPlayer(t, s, "a"), newPlayer(t, s, "b"), newPlayer(t, s, "c")
	info := founded(t, s, a, "h1", 100, 100)
	for _, p := range []int64{b, c} {
		catchWith(t, s, p, pMinute, pDate, 100, 100)
		if _, err := s.JoinParty(ctx, p, "h1", pNow); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.DeletePlayer(ctx, b); err != nil {
		t.Fatal(err)
	}
	got, err := s.PartyByID(ctx, info.ID)
	if err != nil || len(got.Members) != 2 || memberOf(got, b) {
		t.Fatalf("po smazání člena: %+v %v", got, err)
	}
	if st := catchState(t, s, a, pMinute, pDate); st.Score != 200 || st.Mult != 2 {
		t.Fatalf("body zbylých se nepřepočítávají: %+v", st)
	}
	var n int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM party_members WHERE player_id = ?`, b).Scan(&n); err != nil || n != 0 {
		t.Fatalf("členství smazaného: %d %v", n, err)
	}
	// smazání zakladatele smaže partu (kaskáda), skóre ostatních zůstane
	if err := s.DeletePlayer(ctx, a); err != nil {
		t.Fatal(err)
	}
	if _, err := s.PartyByID(ctx, info.ID); !errors.Is(err, ErrPartyNotFound) {
		t.Fatalf("parta zakladatele: %v", err)
	}
	if st := catchState(t, s, c, pMinute, pDate); st.Score != 200 {
		t.Fatalf("c: %+v", st)
	}
}

// Smoke test migrace 00009: databáze ve schématu 8 se starými řádky se otevře, staré zachycení
// má group_mult 1 a raw_score NULL, party fungují a goose down vrátí schéma 8.
func TestMigration00009KeepsOldRows(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "v8.db")
	db, err := sql.Open("sqlite", "file:"+path+"?_pragma=foreign_keys(1)")
	if err != nil {
		t.Fatal(err)
	}
	goose.SetBaseFS(migrations.FS)
	if err := goose.SetDialect("sqlite3"); err != nil {
		t.Fatal(err)
	}
	if err := goose.UpTo(db, ".", 8); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`INSERT INTO players (id, device_hash, token_hash, nickname, share_id, tz_offset, created_at) VALUES (1, 'd1', 't1', 'Stará', 'share1234', 60, 1)`,
		`INSERT INTO players (id, device_hash, token_hash, nickname, share_id, tz_offset, created_at) VALUES (2, 'd2', 't2', 'Druhá', 'share5678', 60, 1)`,
		`INSERT INTO catches (player_id, lucky_minute, local_date, received_at, usage_minutes, score) VALUES (1, '11:11', '2026-12-20', 1000, 3, 200)`,
		`INSERT INTO catches (player_id, lucky_minute, local_date, received_at, usage_minutes, score) VALUES (2, '11:11', '2026-12-21', 1000, 3, 100)`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	db.Close()

	s, err := Open(ctx, path) // spustí 00009
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	old := catchState(t, s, 1, "11:11", "2026-12-20")
	if old.Mult != 1 || old.PartyID.Valid || old.Raw.Valid || old.Score != 200 {
		t.Fatalf("starý řádek: %+v", old)
	}
	items, _, err := s.PlayerHistory(ctx, 1, 10)
	if err != nil || len(items) != 1 || items[0].GroupMult != 1 {
		t.Fatalf("stará historie: %+v %v", items, err)
	}
	// party na migrované databázi; staré zachycení (raw NULL) se přepočítá ze score
	if _, _, err := s.CreateParty(ctx, newParty(2, pMinute, "h1")); err != nil {
		t.Fatal(err)
	}
	catchWith(t, s, 1, pMinute, pDate, 100, 0)
	res, err := s.JoinParty(ctx, 1, "h1", pNow)
	if err != nil || res.Score != 150 {
		t.Fatalf("připojení na migrované databázi: %+v %v", res, err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	db, err = sql.Open("sqlite", "file:"+path+"?_pragma=foreign_keys(1)")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := goose.DownTo(db, ".", 8); err != nil {
		t.Fatalf("down 00009: %v", err)
	}
	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE name IN ('parties', 'party_members')`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("tabulky party po down: %d %v", n, err)
	}
	if err := db.QueryRow(`SELECT COUNT(*) FROM catches`).Scan(&n); err != nil || n != 3 {
		t.Fatalf("zachycení po down: %d %v", n, err)
	}
}
