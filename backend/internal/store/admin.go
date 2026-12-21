package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// ErrConflict značí, že změna nedává smysl (už je zablokováno, není co zneplatnit apod.).
var ErrConflict = errors.New("conflict")

// Akce v auditu (admin_audit.action).
const (
	ActionPlayerBan    = "player.ban"
	ActionPlayerUnban  = "player.unban"
	ActionPlayerDelete = "player.delete"
	ActionPlayerRename = "player.rename"
	ActionCatchVoid    = "catch.void"
	ActionIPBlock      = "ip.block"
	ActionIPUnblock    = "ip.unblock"
	ActionDeviceBlock  = "device.block"
)

// inTx spustí fn v transakci; každá změna správce a její audit tak projdou, nebo selžou společně.
func (s *Store) inTx(ctx context.Context, fn func(tx *sql.Tx) error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin admin tx: %w", err)
	}
	defer tx.Rollback() //nolint:errcheck // po commitu je rollback no-op
	if err := fn(tx); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit admin tx: %w", err)
	}
	return nil
}

// Audit zapíše záznam o zásahu správce v dané transakci. Detail je JSON (nebo nil).
func audit(ctx context.Context, tx *sql.Tx, at int64, actor, action, target, reason string, detail map[string]any) error {
	var d any
	if detail != nil {
		raw, err := json.Marshal(detail)
		if err != nil {
			return fmt.Errorf("marshal audit detail: %w", err)
		}
		d = string(raw)
	}
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO admin_audit (at, actor, action, target, reason, detail) VALUES (?, ?, ?, ?, ?, ?)`,
		at, actor, action, target, reason, d); err != nil {
		return fmt.Errorf("insert audit: %w", err)
	}
	return nil
}

// AuditEntry je záznam o zásahu správce.
type AuditEntry struct {
	ID     int64
	At     int64 // unix ms
	Actor  string
	Action string
	Target string
	Reason string
	Detail string // JSON; prázdné = bez podrobností
}

// AuditFilter omezuje výpis auditu; prázdná pole znamenají bez omezení.
type AuditFilter struct {
	Target string
	Actor  string
	Limit  int
}

// ListAudit vrací záznamy auditu od nejnovějších.
func (s *Store) ListAudit(ctx context.Context, f AuditFilter) ([]AuditEntry, error) {
	if f.Limit <= 0 {
		f.Limit = 50
	}
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, at, actor, action, target, reason, COALESCE(detail, '') FROM admin_audit
		 WHERE (?1 = '' OR target = ?1) AND (?2 = '' OR actor = ?2)
		 ORDER BY id DESC LIMIT ?3`, f.Target, f.Actor, f.Limit)
	if err != nil {
		return nil, fmt.Errorf("select audit: %w", err)
	}
	defer rows.Close()
	out := []AuditEntry{}
	for rows.Next() {
		var a AuditEntry
		if err := rows.Scan(&a.ID, &a.At, &a.Actor, &a.Action, &a.Target, &a.Reason, &a.Detail); err != nil {
			return nil, fmt.Errorf("scan audit: %w", err)
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// PlayerTotals jsou součty hráče; zneplatněná zachycení se nepočítají do Catches ani Score.
type PlayerTotals struct {
	Catches int
	Voided  int
	Misses  int
	Score   int
}

// AdminPlayerBrief je řádek hledání hráčů.
type AdminPlayerBrief struct {
	ID          int64
	ShareID     string
	Nickname    string
	CreatedAt   int64
	BannedAt    int64 // 0 = nikdy nezablokován
	BannedUntil int64 // 0 = natrvalo
	Banned      bool  // efektivní ban v čase dotazu
	Totals      PlayerTotals
}

func effectiveBan(bannedAt, bannedUntil, nowMs int64) bool {
	return bannedAt != 0 && (bannedUntil == 0 || bannedUntil > nowMs)
}

const totalsSQL = `
	(SELECT COUNT(*) FROM catches c WHERE c.player_id = p.id AND c.voided_at IS NULL),
	(SELECT COUNT(*) FROM catches c WHERE c.player_id = p.id AND c.voided_at IS NOT NULL),
	(SELECT COUNT(*) FROM misses m WHERE m.player_id = p.id),
	MAX(0, COALESCE((SELECT SUM(c.score) FROM catches c WHERE c.player_id = p.id AND c.voided_at IS NULL), 0)
	     - COALESCE((SELECT SUM(m.penalty) FROM misses m WHERE m.player_id = p.id), 0))`

func escapeLike(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}

// SearchPlayers hledá hráče podle přezdívky (obsahuje), čísla nebo shareId; prázdné q vrací všechny.
func (s *Store) SearchPlayers(ctx context.Context, q string, onlyBanned bool, nowMs int64, limit, offset int) ([]AdminPlayerBrief, error) {
	id := int64(-1)
	if n, err := strconv.ParseInt(q, 10, 64); err == nil {
		id = n
	}
	rows, err := s.db.QueryContext(ctx,
		`SELECT p.id, p.share_id, p.nickname, p.created_at, COALESCE(p.banned_at, 0), COALESCE(p.banned_until, 0),`+totalsSQL+`
		 FROM players p
		 WHERE (?1 = '' OR p.nickname LIKE ?2 ESCAPE '\' OR p.share_id = ?1 OR p.id = ?3)
		   AND (?4 = 0 OR (p.banned_at IS NOT NULL AND (p.banned_until IS NULL OR p.banned_until > ?5)))
		 ORDER BY p.id LIMIT ?6 OFFSET ?7`,
		q, "%"+escapeLike(q)+"%", id, onlyBanned, nowMs, limit, offset)
	if err != nil {
		return nil, fmt.Errorf("search players: %w", err)
	}
	defer rows.Close()
	out := []AdminPlayerBrief{}
	for rows.Next() {
		var b AdminPlayerBrief
		if err := rows.Scan(&b.ID, &b.ShareID, &b.Nickname, &b.CreatedAt, &b.BannedAt, &b.BannedUntil,
			&b.Totals.Catches, &b.Totals.Voided, &b.Totals.Misses, &b.Totals.Score); err != nil {
			return nil, fmt.Errorf("scan player: %w", err)
		}
		b.Banned = effectiveBan(b.BannedAt, b.BannedUntil, nowMs)
		out = append(out, b)
	}
	return out, rows.Err()
}

// AdminCatch je zachycení v detailu hráče.
type AdminCatch struct {
	ID          int64
	LuckyMinute string
	LocalDate   string
	Kind        string
	Score       int
	ReceivedAt  int64
	VoidedAt    int64 // 0 = platné
	VoidReason  string
}

// AdminMiss je chybné klepnutí v detailu hráče.
type AdminMiss struct {
	ReceivedAt int64
	LocalDate  string
	Penalty    int
}

// PlayerDetail je úplný pohled správce na hráče.
type PlayerDetail struct {
	AdminPlayerBrief
	TzName     string
	TzOffset   int
	BanReason  string
	DeviceHash string // celý otisk; API vrací jen prefix

	RecentCatches []AdminCatch
	RecentMisses  []AdminMiss
	Slots         []Slot
	Audit         []AuditEntry // poslední zásahy proti hráči
}

const detailRecent = 20

// PlayerDetail vrací detail hráče pro správce nebo ErrNotFound.
func (s *Store) PlayerDetail(ctx context.Context, id int64, nowMs int64) (PlayerDetail, error) {
	var d PlayerDetail
	var tz, reason sql.NullString
	err := s.db.QueryRowContext(ctx,
		`SELECT p.id, p.share_id, p.nickname, p.created_at, COALESCE(p.banned_at, 0), COALESCE(p.banned_until, 0),
		        p.tz_name, p.tz_offset, p.ban_reason, p.device_hash,`+totalsSQL+`
		 FROM players p WHERE p.id = ?`, id).
		Scan(&d.ID, &d.ShareID, &d.Nickname, &d.CreatedAt, &d.BannedAt, &d.BannedUntil, &tz, &d.TzOffset, &reason, &d.DeviceHash,
			&d.Totals.Catches, &d.Totals.Voided, &d.Totals.Misses, &d.Totals.Score)
	if errors.Is(err, sql.ErrNoRows) {
		return PlayerDetail{}, ErrNotFound
	}
	if err != nil {
		return PlayerDetail{}, fmt.Errorf("select player detail: %w", err)
	}
	d.TzName, d.BanReason = tz.String, reason.String
	d.Banned = effectiveBan(d.BannedAt, d.BannedUntil, nowMs)

	crows, err := s.db.QueryContext(ctx,
		`SELECT id, lucky_minute, local_date, kind, score, received_at, COALESCE(voided_at, 0), COALESCE(void_reason, '')
		 FROM catches WHERE player_id = ? ORDER BY received_at DESC, id DESC LIMIT ?`, id, detailRecent)
	if err != nil {
		return PlayerDetail{}, fmt.Errorf("select recent catches: %w", err)
	}
	defer crows.Close()
	for crows.Next() {
		var c AdminCatch
		if err := crows.Scan(&c.ID, &c.LuckyMinute, &c.LocalDate, &c.Kind, &c.Score, &c.ReceivedAt, &c.VoidedAt, &c.VoidReason); err != nil {
			return PlayerDetail{}, fmt.Errorf("scan recent catch: %w", err)
		}
		d.RecentCatches = append(d.RecentCatches, c)
	}
	if err := crows.Err(); err != nil {
		return PlayerDetail{}, fmt.Errorf("recent catches rows: %w", err)
	}

	mrows, err := s.db.QueryContext(ctx,
		`SELECT received_at, local_date, penalty FROM misses WHERE player_id = ? ORDER BY received_at DESC, id DESC LIMIT ?`, id, detailRecent)
	if err != nil {
		return PlayerDetail{}, fmt.Errorf("select recent misses: %w", err)
	}
	defer mrows.Close()
	for mrows.Next() {
		var m AdminMiss
		if err := mrows.Scan(&m.ReceivedAt, &m.LocalDate, &m.Penalty); err != nil {
			return PlayerDetail{}, fmt.Errorf("scan recent miss: %w", err)
		}
		d.RecentMisses = append(d.RecentMisses, m)
	}
	if err := mrows.Err(); err != nil {
		return PlayerDetail{}, fmt.Errorf("recent misses rows: %w", err)
	}

	if d.Slots, err = s.Slots(ctx, id); err != nil {
		return PlayerDetail{}, err
	}
	if d.Audit, err = s.ListAudit(ctx, AuditFilter{Target: "player:" + strconv.FormatInt(id, 10), Limit: detailRecent}); err != nil {
		return PlayerDetail{}, err
	}
	return d, nil
}

func playerTarget(id int64) string { return "player:" + strconv.FormatInt(id, 10) }

func devicePrefix(hash string) string {
	if len(hash) > 8 {
		return hash[:8]
	}
	return hash
}

// addDeviceBlockTx zablokuje otisk zařízení a zapíše audit; už zablokovaný otisk je no-op.
func addDeviceBlockTx(ctx context.Context, tx *sql.Tx, nowMs int64, actor, hash, reason, target string) error {
	res, err := tx.ExecContext(ctx,
		`INSERT OR IGNORE INTO device_blocks (device_hash, reason, created_at, created_by) VALUES (?, ?, ?, ?)`,
		hash, reason, nowMs, actor)
	if err != nil {
		return fmt.Errorf("insert device block: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return nil
	}
	return audit(ctx, tx, nowMs, actor, ActionDeviceBlock, target, reason, map[string]any{"device": devicePrefix(hash)})
}

// AddDeviceBlock zablokuje registraci a propojení zařízení s daným otiskem. ErrConflict, je-li už blokováno.
func (s *Store) AddDeviceBlock(ctx context.Context, actor, deviceHash, reason string, nowMs int64) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		var n int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM device_blocks WHERE device_hash = ?`, deviceHash).Scan(&n); err != nil {
			return fmt.Errorf("check device block: %w", err)
		}
		if n > 0 {
			return ErrConflict
		}
		return addDeviceBlockTx(ctx, tx, nowMs, actor, deviceHash, reason, "device:"+devicePrefix(deviceHash))
	})
}

// IsDeviceBlocked říká, zda je otisk zařízení zablokován.
func (s *Store) IsDeviceBlocked(ctx context.Context, deviceHash string) (bool, error) {
	var n int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM device_blocks WHERE device_hash = ?`, deviceHash).Scan(&n); err != nil {
		return false, fmt.Errorf("select device block: %w", err)
	}
	return n > 0, nil
}

// BanPlayer zablokuje hráče (untilMs == 0 = natrvalo). ErrNotFound, ErrConflict (už je zablokován).
// Vypršelý ban lze nahradit novým.
func (s *Store) BanPlayer(ctx context.Context, actor string, id int64, reason string, untilMs int64, blockDevice bool, nowMs int64) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		var at, until sql.NullInt64
		var device string
		err := tx.QueryRowContext(ctx, `SELECT banned_at, banned_until, device_hash FROM players WHERE id = ?`, id).Scan(&at, &until, &device)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("select player: %w", err)
		}
		if effectiveBan(at.Int64, until.Int64, nowMs) {
			return ErrConflict
		}
		if _, err := tx.ExecContext(ctx,
			`UPDATE players SET banned_at = ?, banned_until = NULLIF(?, 0), ban_reason = ? WHERE id = ?`,
			nowMs, untilMs, reason, id); err != nil {
			return fmt.Errorf("ban player: %w", err)
		}
		detail := map[string]any{"blockDevice": blockDevice}
		if untilMs != 0 {
			detail["until"] = untilMs
		}
		if err := audit(ctx, tx, nowMs, actor, ActionPlayerBan, playerTarget(id), reason, detail); err != nil {
			return err
		}
		if blockDevice {
			return addDeviceBlockTx(ctx, tx, nowMs, actor, device, reason, playerTarget(id))
		}
		return nil
	})
}

// UnbanPlayer odblokuje hráče. ErrNotFound, ErrConflict (není zablokován).
func (s *Store) UnbanPlayer(ctx context.Context, actor string, id int64, reason string, nowMs int64) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		var at, until sql.NullInt64
		err := tx.QueryRowContext(ctx, `SELECT banned_at, banned_until FROM players WHERE id = ?`, id).Scan(&at, &until)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("select player: %w", err)
		}
		if !effectiveBan(at.Int64, until.Int64, nowMs) {
			return ErrConflict
		}
		if _, err := tx.ExecContext(ctx,
			`UPDATE players SET banned_at = NULL, banned_until = NULL, ban_reason = NULL WHERE id = ?`, id); err != nil {
			return fmt.Errorf("unban player: %w", err)
		}
		return audit(ctx, tx, nowMs, actor, ActionPlayerUnban, playerTarget(id), reason, nil)
	})
}

// RenamePlayer změní přezdívku hráče; prázdná přezdívka = neutrální „Hráč-<4 znaky shareId>“.
// Vrací novou přezdívku.
func (s *Store) RenamePlayer(ctx context.Context, actor string, id int64, reason, nickname string, nowMs int64) (string, error) {
	var out string
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		var old, shareID string
		err := tx.QueryRowContext(ctx, `SELECT nickname, share_id FROM players WHERE id = ?`, id).Scan(&old, &shareID)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("select player: %w", err)
		}
		out = nickname
		if out == "" {
			out = "Hráč-" + shareID[:min(4, len(shareID))]
		}
		if _, err := tx.ExecContext(ctx, `UPDATE players SET nickname = ? WHERE id = ?`, out, id); err != nil {
			return fmt.Errorf("rename player: %w", err)
		}
		return audit(ctx, tx, nowMs, actor, ActionPlayerRename, playerTarget(id), reason, map[string]any{"from": old, "to": out})
	})
	return out, err
}

// AdminDeletePlayer smaže hráče jako DeletePlayer (audit zůstává). ErrNotFound pro neexistujícího.
func (s *Store) AdminDeletePlayer(ctx context.Context, actor string, id int64, reason string, blockDevice bool, nowMs int64) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		var device string
		err := tx.QueryRowContext(ctx, `SELECT device_hash FROM players WHERE id = ?`, id).Scan(&device)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("select player: %w", err)
		}
		if err := deletePlayerTx(ctx, tx, id); err != nil {
			return err
		}
		if err := audit(ctx, tx, nowMs, actor, ActionPlayerDelete, playerTarget(id), reason, map[string]any{"blockDevice": blockDevice}); err != nil {
			return err
		}
		if blockDevice {
			return addDeviceBlockTx(ctx, tx, nowMs, actor, device, reason, playerTarget(id))
		}
		return nil
	})
}

// VoidCatch zneplatní jedno zachycení. ErrNotFound, ErrConflict (už zneplatněno).
// Klíč (hráč, den, minuta) zůstává obsazený. Bylo-li zachycení v partě, hráč se z party odebere
// a ostatním členům se přepočítá skupinový násobek (SPEC-2.2.md §8).
func (s *Store) VoidCatch(ctx context.Context, actor string, catchID int64, reason string, nowMs int64) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		if err := lockWrite(ctx, tx); err != nil {
			return err
		}
		var playerID int64
		var voided, partyID sql.NullInt64
		err := tx.QueryRowContext(ctx, `SELECT player_id, voided_at, party_id FROM catches WHERE id = ?`, catchID).Scan(&playerID, &voided, &partyID)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("select catch: %w", err)
		}
		if voided.Valid {
			return ErrConflict
		}
		if _, err := tx.ExecContext(ctx, `UPDATE catches SET voided_at = ?, void_reason = ? WHERE id = ?`, nowMs, reason, catchID); err != nil {
			return fmt.Errorf("void catch: %w", err)
		}
		detail := map[string]any{"playerId": playerID}
		if partyID.Valid {
			if _, err := tx.ExecContext(ctx, `UPDATE catches SET party_id = NULL WHERE id = ?`, catchID); err != nil {
				return fmt.Errorf("detach voided catch: %w", err)
			}
			if err := leavePartyTx(ctx, tx, playerID, partyID.Int64); err != nil {
				return err
			}
			detail["leftParty"] = partyID.Int64
		}
		return audit(ctx, tx, nowMs, actor, ActionCatchVoid, "catch:"+strconv.FormatInt(catchID, 10), reason, detail)
	})
}

// VoidPlayerCatches zneplatní všechna dosud platná zachycení hráče (od lokálního data since
// ve tvaru YYYY-MM-DD, prázdné = všechna) a vrací jejich počet. ErrNotFound, ErrConflict (žádné není).
// Z part, ve kterých zneplatněná zachycení byla, se hráč odebere a ostatním členům se přepočítá násobek.
func (s *Store) VoidPlayerCatches(ctx context.Context, actor string, playerID int64, reason, since string, nowMs int64) (int, error) {
	var n int64
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		if err := lockWrite(ctx, tx); err != nil {
			return err
		}
		var one int
		err := tx.QueryRowContext(ctx, `SELECT 1 FROM players WHERE id = ?`, playerID).Scan(&one)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("select player: %w", err)
		}
		parties, err := playerPartyCatches(ctx, tx, playerID, since)
		if err != nil {
			return err
		}
		res, err := tx.ExecContext(ctx,
			`UPDATE catches SET voided_at = ?1, void_reason = ?2
			 WHERE player_id = ?3 AND voided_at IS NULL AND (?4 = '' OR local_date >= ?4)`, nowMs, reason, playerID, since)
		if err != nil {
			return fmt.Errorf("void catches: %w", err)
		}
		if n, _ = res.RowsAffected(); n == 0 {
			return ErrConflict
		}
		for _, pc := range parties {
			if _, err := tx.ExecContext(ctx, `UPDATE catches SET party_id = NULL WHERE id = ?`, pc.catchID); err != nil {
				return fmt.Errorf("detach voided catch: %w", err)
			}
			if err := leavePartyTx(ctx, tx, playerID, pc.partyID); err != nil {
				return err
			}
		}
		detail := map[string]any{"count": n}
		if since != "" {
			detail["since"] = since
		}
		if len(parties) > 0 {
			detail["leftParties"] = len(parties)
		}
		return audit(ctx, tx, nowMs, actor, ActionCatchVoid, playerTarget(playerID), reason, detail)
	})
	return int(n), err
}

type partyCatchRef struct{ catchID, partyID int64 }

// playerPartyCatches vrací dosud platná zachycení hráče v partách (od data since, prázdné = všechna).
func playerPartyCatches(ctx context.Context, tx *sql.Tx, playerID int64, since string) ([]partyCatchRef, error) {
	rows, err := tx.QueryContext(ctx,
		`SELECT id, party_id FROM catches
		 WHERE player_id = ?1 AND voided_at IS NULL AND party_id IS NOT NULL AND (?2 = '' OR local_date >= ?2)`, playerID, since)
	if err != nil {
		return nil, fmt.Errorf("select party catches: %w", err)
	}
	defer rows.Close()
	var out []partyCatchRef
	for rows.Next() {
		var r partyCatchRef
		if err := rows.Scan(&r.catchID, &r.partyID); err != nil {
			return nil, fmt.Errorf("scan party catch: %w", err)
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// IPBlock je blokace adresy nebo rozsahu.
type IPBlock struct {
	ID        int64
	CIDR      string
	Reason    string
	CreatedAt int64
	CreatedBy string
	ExpiresAt int64 // 0 = bez vypršení
}

// AddIPBlock přidá blokaci (cidr je už normalizovaný). ErrConflict, pokud stejný rozsah už aktivně platí.
func (s *Store) AddIPBlock(ctx context.Context, actor, cidr, reason string, expiresAtMs, nowMs int64) (IPBlock, error) {
	b := IPBlock{CIDR: cidr, Reason: reason, CreatedAt: nowMs, CreatedBy: actor, ExpiresAt: expiresAtMs}
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		var n int
		if err := tx.QueryRowContext(ctx,
			`SELECT COUNT(*) FROM ip_blocks WHERE cidr = ? AND (expires_at IS NULL OR expires_at > ?)`, cidr, nowMs).Scan(&n); err != nil {
			return fmt.Errorf("check ip block: %w", err)
		}
		if n > 0 {
			return ErrConflict
		}
		res, err := tx.ExecContext(ctx,
			`INSERT INTO ip_blocks (cidr, reason, created_at, created_by, expires_at) VALUES (?, ?, ?, ?, NULLIF(?, 0))`,
			cidr, reason, nowMs, actor, expiresAtMs)
		if err != nil {
			return fmt.Errorf("insert ip block: %w", err)
		}
		if b.ID, err = res.LastInsertId(); err != nil {
			return fmt.Errorf("ip block id: %w", err)
		}
		detail := map[string]any{"id": b.ID}
		if expiresAtMs != 0 {
			detail["expiresAt"] = expiresAtMs
		}
		return audit(ctx, tx, nowMs, actor, ActionIPBlock, "ip:"+cidr, reason, detail)
	})
	return b, err
}

// ListIPBlocks vrací aktivní (nevypršelé) blokace od nejstarší.
func (s *Store) ListIPBlocks(ctx context.Context, nowMs int64) ([]IPBlock, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, cidr, reason, created_at, created_by, COALESCE(expires_at, 0) FROM ip_blocks
		 WHERE expires_at IS NULL OR expires_at > ? ORDER BY id`, nowMs)
	if err != nil {
		return nil, fmt.Errorf("select ip blocks: %w", err)
	}
	defer rows.Close()
	out := []IPBlock{}
	for rows.Next() {
		var b IPBlock
		if err := rows.Scan(&b.ID, &b.CIDR, &b.Reason, &b.CreatedAt, &b.CreatedBy, &b.ExpiresAt); err != nil {
			return nil, fmt.Errorf("scan ip block: %w", err)
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

// RemoveIPBlock zruší aktivní blokaci. ErrNotFound, pokud neexistuje nebo už vypršela.
func (s *Store) RemoveIPBlock(ctx context.Context, actor string, id int64, reason string, nowMs int64) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		var cidr string
		err := tx.QueryRowContext(ctx,
			`SELECT cidr FROM ip_blocks WHERE id = ? AND (expires_at IS NULL OR expires_at > ?)`, id, nowMs).Scan(&cidr)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("select ip block: %w", err)
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM ip_blocks WHERE id = ?`, id); err != nil {
			return fmt.Errorf("delete ip block: %w", err)
		}
		return audit(ctx, tx, nowMs, actor, ActionIPUnblock, "ip:"+cidr, reason, map[string]any{"id": id})
	})
}

// PurgeExpiredIPBlocks maže vypršelé blokace (denní úloha); vrací jejich počet.
func (s *Store) PurgeExpiredIPBlocks(ctx context.Context, nowMs int64) (int64, error) {
	res, err := s.db.ExecContext(ctx, `DELETE FROM ip_blocks WHERE expires_at IS NOT NULL AND expires_at <= ?`, nowMs)
	if err != nil {
		return 0, fmt.Errorf("purge ip blocks: %w", err)
	}
	return res.RowsAffected()
}
