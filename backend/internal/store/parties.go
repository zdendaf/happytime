package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/zdendaf/happytime/backend/internal/game"
)

// Chyby party (SPEC-2.2.md §4); http je mapuje na stejnojmenné kódy API.
var (
	ErrPartyNotFound = errors.New("party not found")
	ErrPartyClosed   = errors.New("party closed")
	ErrNoCatch       = errors.New("no catch of the party minute")
	ErrOwnParty      = errors.New("already in a party of this minute")
	ErrPairLimit     = errors.New("pair already shared a party today")
	ErrPartyFull     = errors.New("party is full")
	ErrSameDevice    = errors.New("same device")
	ErrPartyLimit    = errors.New("daily party limit reached")
)

// Party je parta: společné chycení jedné minuty jednoho dne. Kód partie se neukládá, jen jeho hash.
type Party struct {
	ID          int64
	FounderID   int64
	LocalDate   string
	Minute      string // HH:MM
	CreatedMs   int64
	JoinUntilMs int64
}

// PartyMember je člen party; zakladatel je člen č. 1.
type PartyMember struct {
	PlayerID int64
	Nickname string
	Founder  bool
}

// PartyInfo je party se členy (zakladatel první, pak podle času připojení).
type PartyInfo struct {
	Party
	Members []PartyMember
}

// MultiplierTenths vrací skupinový násobek party v desetinách podle počtu členů.
func (p PartyInfo) MultiplierTenths() int { return game.GroupMultiplierTenths(len(p.Members)) }

// lockWrite převezme zámek pro zápis hned na začátku transakce: souběžná připojení do jedné party
// se pak řadí (busy_timeout) a nepadají na SQLITE_BUSY_SNAPSHOT při povýšení čtecí transakce.
func lockWrite(ctx context.Context, tx *sql.Tx) error {
	if _, err := tx.ExecContext(ctx, `UPDATE players SET id = id WHERE id = -1`); err != nil {
		return fmt.Errorf("lock for write: %w", err)
	}
	return nil
}

// partyCatch je zachycení hráče, které smí být v partě (šťastná nebo datová minuta, platné).
type partyCatch struct {
	ID    int64
	Score int
}

// findPartyCatch vrací platné zachycení minuty (kind lucky|date); ErrNoCatch, pokud takové není.
func findPartyCatch(ctx context.Context, tx *sql.Tx, playerID int64, date, minute string) (partyCatch, error) {
	var c partyCatch
	var kind string
	err := tx.QueryRowContext(ctx,
		`SELECT id, kind, score FROM catches
		 WHERE player_id = ? AND local_date = ? AND lucky_minute = ? AND voided_at IS NULL`,
		playerID, date, minute).Scan(&c.ID, &kind, &c.Score)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && kind != "lucky" && kind != "date") {
		return partyCatch{}, ErrNoCatch
	}
	if err != nil {
		return partyCatch{}, fmt.Errorf("select party catch: %w", err)
	}
	return c, nil
}

// inMinuteParty říká, zda už je hráč v nějaké partě dané minuty (jako zakladatel i člen).
func inMinuteParty(ctx context.Context, tx *sql.Tx, playerID int64, date, minute string) (bool, error) {
	var n int
	if err := tx.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM party_members m JOIN parties p ON p.id = m.party_id
		 WHERE m.player_id = ? AND p.local_date = ? AND p.minute = ?`, playerID, date, minute).Scan(&n); err != nil {
		return false, fmt.Errorf("check minute party: %w", err)
	}
	return n > 0, nil
}

// partiesToday vrací počet part hráče (založených i připojených) v lokálním dni date.
func partiesToday(ctx context.Context, tx *sql.Tx, playerID int64, date string) (int, error) {
	var n int
	if err := tx.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM party_members m JOIN parties p ON p.id = m.party_id
		 WHERE m.player_id = ? AND p.local_date = ?`, playerID, date).Scan(&n); err != nil {
		return 0, fmt.Errorf("count parties today: %w", err)
	}
	return n, nil
}

type partyQuerier interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

func partyInfo(ctx context.Context, q partyQuerier, partyID int64) (PartyInfo, error) {
	var info PartyInfo
	err := q.QueryRowContext(ctx,
		`SELECT id, founder_id, local_date, minute, created_ms, join_until_ms FROM parties WHERE id = ?`, partyID).
		Scan(&info.ID, &info.FounderID, &info.LocalDate, &info.Minute, &info.CreatedMs, &info.JoinUntilMs)
	if errors.Is(err, sql.ErrNoRows) {
		return PartyInfo{}, ErrPartyNotFound
	}
	if err != nil {
		return PartyInfo{}, fmt.Errorf("select party: %w", err)
	}
	rows, err := q.QueryContext(ctx,
		`SELECT m.player_id, p.nickname, m.player_id = ?2 FROM party_members m JOIN players p ON p.id = m.player_id
		 WHERE m.party_id = ?1 ORDER BY (m.player_id = ?2) DESC, m.joined_ms, m.player_id`, partyID, info.FounderID)
	if err != nil {
		return PartyInfo{}, fmt.Errorf("select party members: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var m PartyMember
		if err := rows.Scan(&m.PlayerID, &m.Nickname, &m.Founder); err != nil {
			return PartyInfo{}, fmt.Errorf("scan party member: %w", err)
		}
		info.Members = append(info.Members, m)
	}
	return info, rows.Err()
}

// PartyByID vrací partu se členy; ErrPartyNotFound, pokud neexistuje.
func (s *Store) PartyByID(ctx context.Context, partyID int64) (PartyInfo, error) {
	return partyInfo(ctx, s.db, partyID)
}

// PartyForMember vrací partu jen jejímu členu; ostatním (i neexistující) ErrPartyNotFound.
func (s *Store) PartyForMember(ctx context.Context, partyID, playerID int64) (PartyInfo, error) {
	info, err := partyInfo(ctx, s.db, partyID)
	if err != nil {
		return PartyInfo{}, err
	}
	for _, m := range info.Members {
		if m.PlayerID == playerID {
			return info, nil
		}
	}
	return PartyInfo{}, ErrPartyNotFound
}

// NewParty jsou údaje o zakládané partě.
type NewParty struct {
	FounderID   int64
	LocalDate   string // lokální datum zachycené minuty zakladatele
	Minute      string // HH:MM
	TokenHash   string // SHA-256 kódu partie
	NowMs       int64
	JoinUntilMs int64 // konec okna připojení (nejvýš DeadlineMs)
	DeadlineMs  int64 // konec minuty + tolerance; později se parta založit nedá
}

// CreateParty založí partu zakladateli s platným zachycením šťastné nebo datové minuty a v jedné
// transakci zapíše zakladatele jako člena č. 1. Opakované založení téže minuty vrací existující partu
// (created = false) a kód nevydá. ErrNoCatch, ErrPartyClosed (po konci minuty + tolerance),
// ErrOwnParty (v této minutě už je v jiné partě), ErrPartyLimit (3 party za den).
func (s *Store) CreateParty(ctx context.Context, np NewParty) (info PartyInfo, created bool, err error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return PartyInfo{}, false, fmt.Errorf("begin create party tx: %w", err)
	}
	defer tx.Rollback() //nolint:errcheck // po commitu je rollback no-op
	if err := lockWrite(ctx, tx); err != nil {
		return PartyInfo{}, false, err
	}

	c, err := findPartyCatch(ctx, tx, np.FounderID, np.LocalDate, np.Minute)
	if err != nil {
		return PartyInfo{}, false, err
	}
	var existing int64
	err = tx.QueryRowContext(ctx,
		`SELECT id FROM parties WHERE founder_id = ? AND local_date = ? AND minute = ?`,
		np.FounderID, np.LocalDate, np.Minute).Scan(&existing)
	switch {
	case err == nil:
		info, err := partyInfo(ctx, tx, existing)
		return info, false, err
	case !errors.Is(err, sql.ErrNoRows):
		return PartyInfo{}, false, fmt.Errorf("select existing party: %w", err)
	}
	if np.NowMs > np.DeadlineMs {
		return PartyInfo{}, false, ErrPartyClosed
	}
	if in, err := inMinuteParty(ctx, tx, np.FounderID, np.LocalDate, np.Minute); err != nil {
		return PartyInfo{}, false, err
	} else if in {
		return PartyInfo{}, false, ErrOwnParty
	}
	if n, err := partiesToday(ctx, tx, np.FounderID, np.LocalDate); err != nil {
		return PartyInfo{}, false, err
	} else if n >= game.PartyMaxPerDay {
		return PartyInfo{}, false, ErrPartyLimit
	}

	res, err := tx.ExecContext(ctx,
		`INSERT INTO parties (founder_id, local_date, minute, token_hash, created_ms, join_until_ms) VALUES (?, ?, ?, ?, ?, ?)`,
		np.FounderID, np.LocalDate, np.Minute, np.TokenHash, np.NowMs, np.JoinUntilMs)
	if err != nil {
		return PartyInfo{}, false, fmt.Errorf("insert party: %w", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return PartyInfo{}, false, fmt.Errorf("party id: %w", err)
	}
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO party_members (party_id, player_id, joined_ms) VALUES (?, ?, ?)`, id, np.FounderID, np.NowMs); err != nil {
		return PartyInfo{}, false, fmt.Errorf("insert founder: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `UPDATE catches SET party_id = ? WHERE id = ?`, id, c.ID); err != nil {
		return PartyInfo{}, false, fmt.Errorf("link founder catch: %w", err)
	}
	if info, err = partyInfo(ctx, tx, id); err != nil {
		return PartyInfo{}, false, err
	}
	if err := tx.Commit(); err != nil {
		return PartyInfo{}, false, fmt.Errorf("commit create party: %w", err)
	}
	return info, true, nil
}

// JoinResult je výsledek připojení k partě.
type JoinResult struct {
	PartyInfo
	Score  int  // nové skóre zachycení připojeného hráče
	Bonus  int  // o kolik se skóre připojením zvýšilo
	Joined bool // false: hráč už byl členem a nic se nezměnilo
}

// JoinParty připojí hráče k partě podle hashe kódu a v téže transakci přepočítá body všech členů.
// Pořadí kontrol odpovídá SPEC-2.2.md §4.3: ErrPartyNotFound, ErrPartyClosed, ErrNoCatch, ErrOwnParty,
// ErrPairLimit, ErrPartyFull, ErrSameDevice, ErrPartyLimit. Hráč, který už je členem, dostane
// aktuální stav bez změny (opakovaný požadavek po ztracené odpovědi); zakladatel ErrOwnParty.
func (s *Store) JoinParty(ctx context.Context, playerID int64, tokenHash string, nowMs int64) (JoinResult, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return JoinResult{}, fmt.Errorf("begin join party tx: %w", err)
	}
	defer tx.Rollback() //nolint:errcheck // po commitu je rollback no-op
	if err := lockWrite(ctx, tx); err != nil {
		return JoinResult{}, err
	}

	var partyID int64
	err = tx.QueryRowContext(ctx, `SELECT id FROM parties WHERE token_hash = ?`, tokenHash).Scan(&partyID)
	if errors.Is(err, sql.ErrNoRows) {
		return JoinResult{}, ErrPartyNotFound
	}
	if err != nil {
		return JoinResult{}, fmt.Errorf("select party by token: %w", err)
	}
	info, err := partyInfo(ctx, tx, partyID)
	if err != nil {
		return JoinResult{}, err
	}
	if info.FounderID == playerID {
		return JoinResult{}, ErrOwnParty
	}
	for _, m := range info.Members {
		if m.PlayerID != playerID {
			continue
		}
		c, err := findPartyCatch(ctx, tx, playerID, info.LocalDate, info.Minute)
		if err != nil {
			return JoinResult{}, err
		}
		return JoinResult{PartyInfo: info, Score: c.Score}, nil // už je členem; žádná změna
	}
	if nowMs > info.JoinUntilMs {
		return JoinResult{}, ErrPartyClosed
	}
	c, err := findPartyCatch(ctx, tx, playerID, info.LocalDate, info.Minute)
	if err != nil {
		return JoinResult{}, err
	}
	if in, err := inMinuteParty(ctx, tx, playerID, info.LocalDate, info.Minute); err != nil {
		return JoinResult{}, err
	} else if in {
		return JoinResult{}, ErrOwnParty
	}
	var pairs int
	if err := tx.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM parties p2
		 WHERE p2.local_date = ?1 AND p2.id <> ?2 AND (
		   (p2.founder_id = ?3 AND EXISTS (SELECT 1 FROM party_members m WHERE m.party_id = p2.id AND m.player_id = ?4))
		   OR (p2.founder_id = ?4 AND EXISTS (SELECT 1 FROM party_members m WHERE m.party_id = p2.id AND m.player_id = ?3)))`,
		info.LocalDate, partyID, info.FounderID, playerID).Scan(&pairs); err != nil {
		return JoinResult{}, fmt.Errorf("check pair limit: %w", err)
	}
	if pairs > 0 {
		return JoinResult{}, ErrPairLimit
	}
	if len(info.Members) >= game.PartyMaxMembers {
		return JoinResult{}, ErrPartyFull
	}
	var sameDevice bool
	if err := tx.QueryRowContext(ctx,
		`SELECT f.device_hash = j.device_hash FROM players f, players j WHERE f.id = ? AND j.id = ?`,
		info.FounderID, playerID).Scan(&sameDevice); err != nil {
		return JoinResult{}, fmt.Errorf("check devices: %w", err)
	}
	if sameDevice {
		return JoinResult{}, ErrSameDevice
	}
	if n, err := partiesToday(ctx, tx, playerID, info.LocalDate); err != nil {
		return JoinResult{}, err
	} else if n >= game.PartyMaxPerDay {
		return JoinResult{}, ErrPartyLimit
	}

	if _, err := tx.ExecContext(ctx,
		`INSERT INTO party_members (party_id, player_id, joined_ms) VALUES (?, ?, ?)`, partyID, playerID, nowMs); err != nil {
		return JoinResult{}, fmt.Errorf("insert party member: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `UPDATE catches SET party_id = ? WHERE id = ?`, partyID, c.ID); err != nil {
		return JoinResult{}, fmt.Errorf("link catch to party: %w", err)
	}
	if err := recalcParty(ctx, tx, partyID); err != nil {
		return JoinResult{}, err
	}
	var score int
	if err := tx.QueryRowContext(ctx, `SELECT score FROM catches WHERE id = ?`, c.ID).Scan(&score); err != nil {
		return JoinResult{}, fmt.Errorf("select new score: %w", err)
	}
	if info, err = partyInfo(ctx, tx, partyID); err != nil {
		return JoinResult{}, err
	}
	if err := tx.Commit(); err != nil {
		return JoinResult{}, fmt.Errorf("commit join party: %w", err)
	}
	return JoinResult{PartyInfo: info, Score: score, Bonus: score - c.Score, Joined: true}, nil
}

// recalcParty přepočítá skupinový násobek a body všech platných zachycení party podle počtu jejích
// členů: score = round(coalesce(raw_score, score) × group_mult). Běží v transakci volajícího.
func recalcParty(ctx context.Context, tx *sql.Tx, partyID int64) error {
	var members int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM party_members WHERE party_id = ?`, partyID).Scan(&members); err != nil {
		return fmt.Errorf("count party members: %w", err)
	}
	tenths := game.GroupMultiplierTenths(members)

	type row struct {
		id    int64
		score int
		mult  float64
		raw   sql.NullFloat64
	}
	rows, err := tx.QueryContext(ctx,
		`SELECT id, score, group_mult, raw_score FROM catches WHERE party_id = ? AND voided_at IS NULL`, partyID)
	if err != nil {
		return fmt.Errorf("select party catches: %w", err)
	}
	var cs []row
	for rows.Next() {
		var r row
		if err := rows.Scan(&r.id, &r.score, &r.mult, &r.raw); err != nil {
			rows.Close()
			return fmt.Errorf("scan party catch: %w", err)
		}
		cs = append(cs, r)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return fmt.Errorf("party catches rows: %w", err)
	}
	rows.Close()

	for _, r := range cs {
		// Starý řádek bez raw_score: raw = score (před první party je group_mult 1). Odvozená hodnota se
		// hned uloží, jinak by další přepočet násobil už vynásobené score.
		raw := float64(r.score) / max(r.mult, 1)
		if r.raw.Valid {
			raw = r.raw.Float64
		}
		if _, err := tx.ExecContext(ctx, `UPDATE catches SET group_mult = ?, score = ?, raw_score = ? WHERE id = ?`,
			float64(tenths)/10, game.ApplyGroup(raw, tenths), raw, r.id); err != nil {
			return fmt.Errorf("recalc catch: %w", err)
		}
	}
	return nil
}

// leavePartyTx odebere hráče z party (jeho zachycení bylo zneplatněno) a přepočítá násobek
// ostatním členům. Parta bez členů se smaže. Běží v transakci volajícího.
func leavePartyTx(ctx context.Context, tx *sql.Tx, playerID, partyID int64) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM party_members WHERE party_id = ? AND player_id = ?`, partyID, playerID); err != nil {
		return fmt.Errorf("leave party: %w", err)
	}
	var left int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM party_members WHERE party_id = ?`, partyID).Scan(&left); err != nil {
		return fmt.Errorf("count left members: %w", err)
	}
	if left == 0 {
		if _, err := tx.ExecContext(ctx, `DELETE FROM parties WHERE id = ?`, partyID); err != nil {
			return fmt.Errorf("delete empty party: %w", err)
		}
		return nil
	}
	return recalcParty(ctx, tx, partyID)
}
