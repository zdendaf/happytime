package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
)

// ErrRerollLimit značí, že hráč už dnes slot znovu losoval.
var ErrRerollLimit = errors.New("reroll limit reached today")

// Slot je osobní číslo hráče: náhodný lokální čas, který přiděluje server.
type Slot struct {
	Slot        int // 1–3
	SecondOfDay int // lokální čas hráče, 0–86399
	SinceMs     int64
}

// DrawFunc vylosuje sekundu dne slotu; taken jsou minuty dne (0–1439), které se nesmí použít.
type DrawFunc func(taken map[int]bool) (secondOfDay int, err error)

const slotCount = 3

// Slots vrací sloty hráče seřazené podle čísla (prázdné, pokud ještě nebyly vylosovány).
func (s *Store) Slots(ctx context.Context, playerID int64) ([]Slot, error) {
	return querySlots(ctx, s.db, playerID)
}

type queryer interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

func querySlots(ctx context.Context, q queryer, playerID int64) ([]Slot, error) {
	rows, err := q.QueryContext(ctx,
		`SELECT slot, second_of_day, since_ms FROM player_slots WHERE player_id = ? ORDER BY slot`, playerID)
	if err != nil {
		return nil, fmt.Errorf("select slots: %w", err)
	}
	defer rows.Close()
	var out []Slot
	for rows.Next() {
		var sl Slot
		if err := rows.Scan(&sl.Slot, &sl.SecondOfDay, &sl.SinceMs); err != nil {
			return nil, fmt.Errorf("scan slot: %w", err)
		}
		out = append(out, sl)
	}
	return out, rows.Err()
}

func slotMinutes(slots []Slot) map[int]bool {
	m := map[int]bool{}
	for _, sl := range slots {
		m[sl.SecondOfDay/60] = true
	}
	return m
}

// EnsureSlots vylosuje chybějící sloty hráče (líně při prvním použití; nové hráče při
// registraci). Sloty leží v různých minutách; stáří začíná okamžikem nowMs.
func (s *Store) EnsureSlots(ctx context.Context, playerID, nowMs int64, draw DrawFunc) ([]Slot, error) {
	slots, err := s.Slots(ctx, playerID)
	if err != nil {
		return nil, err
	}
	if len(slots) >= slotCount {
		return slots, nil
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin slots tx: %w", err)
	}
	defer tx.Rollback() //nolint:errcheck // po commitu je rollback no-op

	if slots, err = querySlots(ctx, tx, playerID); err != nil {
		return nil, err
	}
	taken := slotMinutes(slots)
	have := map[int]bool{}
	for _, sl := range slots {
		have[sl.Slot] = true
	}
	for n := 1; n <= slotCount; n++ {
		if have[n] {
			continue
		}
		sod, err := draw(taken)
		if err != nil {
			return nil, err
		}
		taken[sod/60] = true
		if _, err := tx.ExecContext(ctx,
			`INSERT OR IGNORE INTO player_slots (player_id, slot, second_of_day, since_ms) VALUES (?, ?, ?, ?)`,
			playerID, n, sod, nowMs); err != nil {
			return nil, fmt.Errorf("insert slot: %w", err)
		}
	}
	if slots, err = querySlots(ctx, tx, playerID); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit slots: %w", err)
	}
	return slots, nil
}

// RerollSlot vylosuje slotu nový čas a vynuluje jeho stáří. Povoleno jednou za lokální den
// (today) pro celého hráče, jinak ErrRerollLimit; neexistující slot dává ErrNotFound.
// Nový čas není v minutě žádného slotu hráče ani v minutě, kterou hráč dnes zachytil.
func (s *Store) RerollSlot(ctx context.Context, playerID int64, slot int, today string, nowMs int64, draw DrawFunc) (Slot, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Slot{}, fmt.Errorf("begin reroll tx: %w", err)
	}
	defer tx.Rollback() //nolint:errcheck // po commitu je rollback no-op

	var last sql.NullString
	if err := tx.QueryRowContext(ctx, `SELECT slots_rerolled_on FROM players WHERE id = ?`, playerID).Scan(&last); err != nil {
		return Slot{}, fmt.Errorf("select reroll day: %w", err)
	}
	slots, err := querySlots(ctx, tx, playerID)
	if err != nil {
		return Slot{}, err
	}
	found := false
	for _, sl := range slots {
		found = found || sl.Slot == slot
	}
	if !found {
		return Slot{}, ErrNotFound
	}
	if last.Valid && last.String == today {
		return Slot{}, ErrRerollLimit
	}

	taken := slotMinutes(slots)
	rows, err := tx.QueryContext(ctx, `SELECT DISTINCT lucky_minute FROM catches WHERE player_id = ? AND local_date = ?`, playerID, today)
	if err != nil {
		return Slot{}, fmt.Errorf("select caught minutes: %w", err)
	}
	for rows.Next() {
		var m string
		if err := rows.Scan(&m); err != nil {
			rows.Close()
			return Slot{}, fmt.Errorf("scan caught minute: %w", err)
		}
		if h, err1 := strconv.Atoi(m[:2]); err1 == nil && len(m) == 5 {
			if mm, err2 := strconv.Atoi(m[3:]); err2 == nil {
				taken[h*60+mm] = true
			}
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return Slot{}, fmt.Errorf("caught minutes rows: %w", err)
	}

	sod, err := draw(taken)
	if err != nil {
		return Slot{}, err
	}
	if _, err := tx.ExecContext(ctx,
		`UPDATE player_slots SET second_of_day = ?, since_ms = ? WHERE player_id = ? AND slot = ?`,
		sod, nowMs, playerID, slot); err != nil {
		return Slot{}, fmt.Errorf("update slot: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `UPDATE players SET slots_rerolled_on = ? WHERE id = ?`, today, playerID); err != nil {
		return Slot{}, fmt.Errorf("mark reroll: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return Slot{}, fmt.Errorf("commit reroll: %w", err)
	}
	return Slot{Slot: slot, SecondOfDay: sod, SinceMs: nowMs}, nil
}

// SlotsToday vrací, které sloty hráč dnes (lokální den today) zachytil, a zda dnes už
// slot znovu losoval.
func (s *Store) SlotsToday(ctx context.Context, playerID int64, today string) (claimed map[int]bool, rerolled bool, err error) {
	claimed = map[int]bool{}
	rows, err := s.db.QueryContext(ctx,
		`SELECT DISTINCT slot FROM catches WHERE player_id = ? AND local_date = ? AND kind = 'personal' AND slot IS NOT NULL`,
		playerID, today)
	if err != nil {
		return nil, false, fmt.Errorf("select claimed slots: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var n int
		if err := rows.Scan(&n); err != nil {
			return nil, false, fmt.Errorf("scan claimed slot: %w", err)
		}
		claimed[n] = true
	}
	if err := rows.Err(); err != nil {
		return nil, false, fmt.Errorf("claimed slots rows: %w", err)
	}
	var last sql.NullString
	if err := s.db.QueryRowContext(ctx, `SELECT slots_rerolled_on FROM players WHERE id = ?`, playerID).Scan(&last); err != nil {
		return nil, false, fmt.Errorf("select reroll day: %w", err)
	}
	return claimed, last.Valid && last.String == today, nil
}

// DeletePlayer v jedné transakci smaže hráče a všechna jeho data.
func (s *Store) DeletePlayer(ctx context.Context, playerID int64) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin delete tx: %w", err)
	}
	defer tx.Rollback() //nolint:errcheck // po commitu je rollback no-op
	if err := deletePlayerTx(ctx, tx, playerID); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit delete: %w", err)
	}
	return nil
}

// deletePlayerTx maže data hráče v dané transakci. Audit správce (admin_audit) se nemaže.
func deletePlayerTx(ctx context.Context, tx *sql.Tx, playerID int64) error {
	for _, table := range []string{"catches", "misses", "player_slots", "link_codes"} {
		if _, err := tx.ExecContext(ctx, `DELETE FROM `+table+` WHERE player_id = ?`, playerID); err != nil {
			return fmt.Errorf("delete from %s: %w", table, err)
		}
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM players WHERE id = ?`, playerID); err != nil {
		return fmt.Errorf("delete player: %w", err)
	}
	return nil
}
