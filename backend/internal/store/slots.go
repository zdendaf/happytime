package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
)

// ErrRerollLimit značí, že hráč už dnes slot změnil (nové vylosování nebo ruční nastavení).
var ErrRerollLimit = errors.New("reroll limit reached today")

// ErrInvalidSlotTime značí ručně zadaný čas slotu, který nelze použít (kryje se s jiným
// slotem nebo s minutou zachycenou dnes, nebo je shodný s dosavadním časem slotu).
var ErrInvalidSlotTime = errors.New("invalid slot time")

// Slot je osobní číslo hráče: náhodný lokální čas, který přiděluje server.
type Slot struct {
	Slot        int // 1–3
	SecondOfDay int // lokální čas hráče, 0–86399
	SinceMs     int64
	Custom      bool // čas slotu zadal hráč (jinak ho vylosoval server)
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
		`SELECT slot, second_of_day, since_ms, custom FROM player_slots WHERE player_id = ? ORDER BY slot`, playerID)
	if err != nil {
		return nil, fmt.Errorf("select slots: %w", err)
	}
	defer rows.Close()
	var out []Slot
	for rows.Next() {
		var sl Slot
		if err := rows.Scan(&sl.Slot, &sl.SecondOfDay, &sl.SinceMs, &sl.Custom); err != nil {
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

// RerollSlot vylosuje slotu nový čas, vynuluje jeho stáří a vrátí ho do stavu „náhodný“. Povoleno jednou za lokální den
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
	caught, err := caughtMinutesToday(ctx, tx, playerID, today)
	if err != nil {
		return Slot{}, err
	}
	for m := range caught {
		taken[m] = true
	}

	sod, err := draw(taken)
	if err != nil {
		return Slot{}, err
	}
	if _, err := tx.ExecContext(ctx,
		`UPDATE player_slots SET second_of_day = ?, since_ms = ?, custom = 0 WHERE player_id = ? AND slot = ?`,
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

// caughtMinutesToday vrací minuty dne (0–1439), které hráč dnes (lokální den today) zachytil.
func caughtMinutesToday(ctx context.Context, tx *sql.Tx, playerID int64, today string) (map[int]bool, error) {
	rows, err := tx.QueryContext(ctx, `SELECT DISTINCT lucky_minute FROM catches WHERE player_id = ? AND local_date = ?`, playerID, today)
	if err != nil {
		return nil, fmt.Errorf("select caught minutes: %w", err)
	}
	defer rows.Close()
	out := map[int]bool{}
	for rows.Next() {
		var m string
		if err := rows.Scan(&m); err != nil {
			return nil, fmt.Errorf("scan caught minute: %w", err)
		}
		if h, err1 := strconv.Atoi(m[:2]); err1 == nil && len(m) == 5 {
			if mm, err2 := strconv.Atoi(m[3:]); err2 == nil {
				out[h*60+mm] = true
			}
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("caught minutes rows: %w", err)
	}
	return out, nil
}

// SetSlot nastaví slotu čas zadaný hráčem (SPEC-2.1.md §3.1) a vynuluje jeho stáří.
// secondOfDay je sekunda dne; secondGiven říká, zda hráč zadal i sekundy (jinak je sekunda
// už vylosovaná serverem a posuzuje se jen minuta). Platí sdílený denní limit s RerollSlot
// (ErrRerollLimit); neexistující slot dává ErrNotFound. Čas, který se kryje s minutou jiného
// slotu nebo s minutou dnes zachycenou, nebo je shodný s dosavadním časem slotu, dává
// ErrInvalidSlotTime. Pravidla na čas samotný (6:00–23:59, ne šťastná minuta) hlídá volající.
func (s *Store) SetSlot(ctx context.Context, playerID int64, slot, secondOfDay int, secondGiven bool, today string, nowMs int64) (Slot, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Slot{}, fmt.Errorf("begin set slot tx: %w", err)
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
	var current *Slot
	for i := range slots {
		if slots[i].Slot == slot {
			current = &slots[i]
		}
	}
	if current == nil {
		return Slot{}, ErrNotFound
	}
	if last.Valid && last.String == today {
		return Slot{}, ErrRerollLimit
	}
	if secondOfDay == current.SecondOfDay || (!secondGiven && secondOfDay/60 == current.SecondOfDay/60) {
		return Slot{}, ErrInvalidSlotTime // stejný čas: stáří by šlo vynulovat bez změny
	}
	for _, sl := range slots {
		if sl.Slot != slot && sl.SecondOfDay/60 == secondOfDay/60 {
			return Slot{}, ErrInvalidSlotTime
		}
	}
	caught, err := caughtMinutesToday(ctx, tx, playerID, today)
	if err != nil {
		return Slot{}, err
	}
	if caught[secondOfDay/60] {
		return Slot{}, ErrInvalidSlotTime
	}
	if _, err := tx.ExecContext(ctx,
		`UPDATE player_slots SET second_of_day = ?, since_ms = ?, custom = 1 WHERE player_id = ? AND slot = ?`,
		secondOfDay, nowMs, playerID, slot); err != nil {
		return Slot{}, fmt.Errorf("update slot: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `UPDATE players SET slots_rerolled_on = ? WHERE id = ?`, today, playerID); err != nil {
		return Slot{}, fmt.Errorf("mark slot change: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return Slot{}, fmt.Errorf("commit set slot: %w", err)
	}
	return Slot{Slot: slot, SecondOfDay: secondOfDay, SinceMs: nowMs, Custom: true}, nil
}

// SlotsToday vrací, které sloty hráč dnes (lokální den today) zachytil, a zda dnes už
// slot změnil (znovu vylosoval nebo ručně nastavil).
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
