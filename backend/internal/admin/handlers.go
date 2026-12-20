package admin

import (
	"context"
	"encoding/json"
	"fmt"
	"net/netip"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/zdendaf/happytime/backend/internal/adminapi"
	"github.com/zdendaf/happytime/backend/internal/game"
	"github.com/zdendaf/happytime/backend/internal/store"
)

const (
	reasonMin   = 3
	reasonMax   = 300
	nicknameMin = 2
	nicknameMax = 24

	defaultPlayersLimit = 50
	maxPlayersLimit     = 200
	defaultAuditLimit   = 50
	maxAuditLimit       = 500
	maxExpiresInSec     = 10 * 365 * 24 * 3600
)

// Příliš široké rozsahy blokace IP (chrání před zablokováním poloviny internetu).
const (
	minIPv4Bits = 9  // /8 a širší se odmítá
	minIPv6Bits = 33 // /32 a širší se odmítá
)

func checkReason(r string) (string, error) {
	r = strings.TrimSpace(r)
	if n := utf8.RuneCountInString(r); n < reasonMin || n > reasonMax {
		return "", badRequest(fmt.Sprintf("reason must be %d-%d characters", reasonMin, reasonMax))
	}
	return r, nil
}

func validNickname(n string) bool {
	if c := utf8.RuneCountInString(n); c < nicknameMin || c > nicknameMax {
		return false
	}
	for _, r := range n {
		if !unicode.IsPrint(r) {
			return false
		}
	}
	return true
}

// ParseBlockCIDR normalizuje adresu nebo rozsah (holá adresa = /32 resp. /128) a odmítne
// příliš široké rozsahy.
func ParseBlockCIDR(s string) (netip.Prefix, error) {
	s = strings.TrimSpace(s)
	var p netip.Prefix
	if strings.Contains(s, "/") {
		var err error
		if p, err = netip.ParsePrefix(s); err != nil {
			return netip.Prefix{}, fmt.Errorf("invalid cidr")
		}
	} else {
		a, err := netip.ParseAddr(s)
		if err != nil {
			return netip.Prefix{}, fmt.Errorf("invalid cidr")
		}
		p = netip.PrefixFrom(a, a.BitLen())
	}
	if a := p.Addr(); a.Is4In6() { // ::ffff:a.b.c.d/n je ve skutečnosti IPv4
		if p.Bits() < 96 {
			return netip.Prefix{}, fmt.Errorf("range too wide")
		}
		p = netip.PrefixFrom(a.Unmap(), p.Bits()-96)
	}
	if p.Addr().Is4() && p.Bits() < minIPv4Bits || p.Addr().Is6() && p.Bits() < minIPv6Bits {
		return netip.Prefix{}, fmt.Errorf("range too wide (IPv4 must be narrower than /8, IPv6 narrower than /32)")
	}
	return p.Masked(), nil
}

func parseDate(s string) openapi_types.Date {
	t, _ := time.Parse("2006-01-02", s)
	return openapi_types.Date{Time: t}
}

func ptrIf(v int64) *int64 {
	if v == 0 {
		return nil
	}
	return &v
}

func auditEntry(a store.AuditEntry) adminapi.AuditEntry {
	e := adminapi.AuditEntry{Id: a.ID, At: a.At, Actor: a.Actor, Action: a.Action, Target: a.Target, Reason: a.Reason}
	if a.Detail != "" {
		var m map[string]any
		if json.Unmarshal([]byte(a.Detail), &m) == nil {
			e.Detail = &m
		}
	}
	return e
}

func brief(b store.AdminPlayerBrief) adminapi.PlayerBrief {
	return adminapi.PlayerBrief{
		Id: b.ID, ShareId: b.ShareID, Nickname: b.Nickname, CreatedAt: b.CreatedAt, Banned: b.Banned,
		BannedAt: ptrIf(b.BannedAt), BannedUntil: ptrIf(b.BannedUntil),
		Totals: adminapi.PlayerTotals{Catches: b.Totals.Catches, Voided: b.Totals.Voided, Misses: b.Totals.Misses, Score: b.Totals.Score},
	}
}

func detail(d store.PlayerDetail) adminapi.PlayerDetail {
	out := adminapi.PlayerDetail{
		Id: d.ID, ShareId: d.ShareID, Nickname: d.Nickname, CreatedAt: d.CreatedAt, Banned: d.Banned,
		BannedAt: ptrIf(d.BannedAt), BannedUntil: ptrIf(d.BannedUntil),
		Totals: adminapi.PlayerTotals{Catches: d.Totals.Catches, Voided: d.Totals.Voided, Misses: d.Totals.Misses, Score: d.Totals.Score},

		TimeZone:         d.TzName,
		DeviceHashPrefix: d.DeviceHash[:min(8, len(d.DeviceHash))],
		RecentCatches:    []adminapi.CatchInfo{},
		RecentMisses:     []adminapi.MissInfo{},
		Slots:            []adminapi.SlotInfo{},
		AuditTrail:       []adminapi.AuditEntry{},
	}
	if d.BanReason != "" {
		out.BanReason = &d.BanReason
	}
	for _, c := range d.RecentCatches {
		ci := adminapi.CatchInfo{Id: c.ID, LuckyMinute: c.LuckyMinute, Kind: adminapi.CatchInfoKind(c.Kind), Score: c.Score,
			ReceivedAt: c.ReceivedAt, VoidedAt: ptrIf(c.VoidedAt)}
		ci.LocalDate = parseDate(c.LocalDate)
		if c.VoidReason != "" {
			ci.VoidReason = &c.VoidReason
		}
		out.RecentCatches = append(out.RecentCatches, ci)
	}
	for _, m := range d.RecentMisses {
		out.RecentMisses = append(out.RecentMisses, adminapi.MissInfo{ReceivedAt: m.ReceivedAt, LocalDate: parseDate(m.LocalDate), Penalty: m.Penalty})
	}
	for _, sl := range d.Slots {
		out.Slots = append(out.Slots, adminapi.SlotInfo{Slot: sl.Slot, Time: game.SlotClock(sl.SecondOfDay), SinceMs: sl.SinceMs})
	}
	for _, a := range d.Audit {
		out.AuditTrail = append(out.AuditTrail, auditEntry(a))
	}
	return out
}

func ipBlock(b store.IPBlock) adminapi.IPBlock {
	return adminapi.IPBlock{Id: b.ID, Cidr: b.CIDR, Reason: b.Reason, CreatedAt: b.CreatedAt, CreatedBy: b.CreatedBy, ExpiresAt: ptrIf(b.ExpiresAt)}
}

func (s *Server) nowMs() int64 { return s.clock.Now().UnixMilli() }

func (s *Server) SearchPlayers(ctx context.Context, req adminapi.SearchPlayersRequestObject) (adminapi.SearchPlayersResponseObject, error) {
	limit, offset := defaultPlayersLimit, 0
	if req.Params.Limit != nil {
		limit = *req.Params.Limit
	}
	if req.Params.Offset != nil {
		offset = *req.Params.Offset
	}
	if limit < 1 || limit > maxPlayersLimit || offset < 0 {
		return nil, badRequest("limit must be 1-200 and offset not negative")
	}
	q := ""
	if req.Params.Q != nil {
		q = strings.TrimSpace(*req.Params.Q)
	}
	onlyBanned := req.Params.Banned != nil && *req.Params.Banned
	rows, err := s.store.SearchPlayers(ctx, q, onlyBanned, s.nowMs(), limit, offset)
	if err != nil {
		return nil, err
	}
	out := adminapi.SearchPlayers200JSONResponse{Items: make([]adminapi.PlayerBrief, 0, len(rows))}
	for _, r := range rows {
		out.Items = append(out.Items, brief(r))
	}
	return out, nil
}

func (s *Server) GetPlayer(ctx context.Context, req adminapi.GetPlayerRequestObject) (adminapi.GetPlayerResponseObject, error) {
	d, err := s.store.PlayerDetail(ctx, req.Id, s.nowMs())
	if err != nil {
		return nil, err
	}
	return adminapi.GetPlayer200JSONResponse(detail(d)), nil
}

func (s *Server) BanPlayer(ctx context.Context, req adminapi.BanPlayerRequestObject) (adminapi.BanPlayerResponseObject, error) {
	if req.Body == nil {
		return nil, badRequest("missing body")
	}
	reason, err := checkReason(req.Body.Reason)
	if err != nil {
		return nil, err
	}
	now := s.nowMs()
	var until int64
	if req.Body.Until != nil {
		if until = req.Body.Until.UnixMilli(); until <= now {
			return nil, badRequest("until must be in the future")
		}
	}
	block := req.Body.BlockDevice != nil && *req.Body.BlockDevice
	if err := s.store.BanPlayer(ctx, actorFrom(ctx), req.Id, reason, until, block, now); err != nil {
		return nil, err
	}
	d, err := s.store.PlayerDetail(ctx, req.Id, now)
	if err != nil {
		return nil, err
	}
	return adminapi.BanPlayer200JSONResponse(detail(d)), nil
}

func (s *Server) UnbanPlayer(ctx context.Context, req adminapi.UnbanPlayerRequestObject) (adminapi.UnbanPlayerResponseObject, error) {
	if req.Body == nil {
		return nil, badRequest("missing body")
	}
	reason, err := checkReason(req.Body.Reason)
	if err != nil {
		return nil, err
	}
	now := s.nowMs()
	if err := s.store.UnbanPlayer(ctx, actorFrom(ctx), req.Id, reason, now); err != nil {
		return nil, err
	}
	d, err := s.store.PlayerDetail(ctx, req.Id, now)
	if err != nil {
		return nil, err
	}
	return adminapi.UnbanPlayer200JSONResponse(detail(d)), nil
}

func (s *Server) RenamePlayer(ctx context.Context, req adminapi.RenamePlayerRequestObject) (adminapi.RenamePlayerResponseObject, error) {
	if req.Body == nil {
		return nil, badRequest("missing body")
	}
	reason, err := checkReason(req.Body.Reason)
	if err != nil {
		return nil, err
	}
	nick := ""
	if req.Body.Nickname != nil {
		if nick = strings.TrimSpace(*req.Body.Nickname); nick != "" && !validNickname(nick) {
			return nil, badRequest(fmt.Sprintf("nickname must be %d-%d printable characters", nicknameMin, nicknameMax))
		}
	}
	now := s.nowMs()
	if _, err := s.store.RenamePlayer(ctx, actorFrom(ctx), req.Id, reason, nick, now); err != nil {
		return nil, err
	}
	d, err := s.store.PlayerDetail(ctx, req.Id, now)
	if err != nil {
		return nil, err
	}
	return adminapi.RenamePlayer200JSONResponse(detail(d)), nil
}

func (s *Server) DeletePlayer(ctx context.Context, req adminapi.DeletePlayerRequestObject) (adminapi.DeletePlayerResponseObject, error) {
	if req.Body == nil {
		return nil, badRequest("missing body")
	}
	reason, err := checkReason(req.Body.Reason)
	if err != nil {
		return nil, err
	}
	block := req.Body.BlockDevice != nil && *req.Body.BlockDevice
	if err := s.store.AdminDeletePlayer(ctx, actorFrom(ctx), req.Id, reason, block, s.nowMs()); err != nil {
		return nil, err
	}
	return adminapi.DeletePlayer204Response{}, nil
}

func (s *Server) VoidCatch(ctx context.Context, req adminapi.VoidCatchRequestObject) (adminapi.VoidCatchResponseObject, error) {
	if req.Body == nil {
		return nil, badRequest("missing body")
	}
	reason, err := checkReason(req.Body.Reason)
	if err != nil {
		return nil, err
	}
	if err := s.store.VoidCatch(ctx, actorFrom(ctx), req.Id, reason, s.nowMs()); err != nil {
		return nil, err
	}
	return adminapi.VoidCatch200JSONResponse{Voided: 1}, nil
}

func (s *Server) VoidPlayerCatches(ctx context.Context, req adminapi.VoidPlayerCatchesRequestObject) (adminapi.VoidPlayerCatchesResponseObject, error) {
	if req.Body == nil {
		return nil, badRequest("missing body")
	}
	reason, err := checkReason(req.Body.Reason)
	if err != nil {
		return nil, err
	}
	since := ""
	if req.Body.Since != nil {
		since = req.Body.Since.Format("2006-01-02")
	}
	n, err := s.store.VoidPlayerCatches(ctx, actorFrom(ctx), req.Id, reason, since, s.nowMs())
	if err != nil {
		return nil, err
	}
	return adminapi.VoidPlayerCatches200JSONResponse{Voided: n}, nil
}

func (s *Server) ListIPBlocks(ctx context.Context, _ adminapi.ListIPBlocksRequestObject) (adminapi.ListIPBlocksResponseObject, error) {
	blocks, err := s.store.ListIPBlocks(ctx, s.nowMs())
	if err != nil {
		return nil, err
	}
	out := adminapi.ListIPBlocks200JSONResponse{Items: make([]adminapi.IPBlock, 0, len(blocks))}
	for _, b := range blocks {
		out.Items = append(out.Items, ipBlock(b))
	}
	return out, nil
}

func (s *Server) AddIPBlock(ctx context.Context, req adminapi.AddIPBlockRequestObject) (adminapi.AddIPBlockResponseObject, error) {
	if req.Body == nil {
		return nil, badRequest("missing body")
	}
	reason, err := checkReason(req.Body.Reason)
	if err != nil {
		return nil, err
	}
	prefix, err := ParseBlockCIDR(req.Body.Cidr)
	if err != nil {
		return nil, badRequest(err.Error())
	}
	now := s.nowMs()
	var expires int64
	if req.Body.ExpiresInSec != nil {
		sec := *req.Body.ExpiresInSec
		if sec < 1 || sec > maxExpiresInSec {
			return nil, badRequest("expiresInSec out of range")
		}
		expires = now + int64(sec)*1000
	}
	b, err := s.store.AddIPBlock(ctx, actorFrom(ctx), prefix.String(), reason, expires, now)
	if err != nil {
		return nil, err
	}
	s.ipChanged()
	return adminapi.AddIPBlock201JSONResponse(ipBlock(b)), nil
}

func (s *Server) RemoveIPBlock(ctx context.Context, req adminapi.RemoveIPBlockRequestObject) (adminapi.RemoveIPBlockResponseObject, error) {
	if req.Body == nil {
		return nil, badRequest("missing body")
	}
	reason, err := checkReason(req.Body.Reason)
	if err != nil {
		return nil, err
	}
	if err := s.store.RemoveIPBlock(ctx, actorFrom(ctx), req.Id, reason, s.nowMs()); err != nil {
		return nil, err
	}
	s.ipChanged()
	return adminapi.RemoveIPBlock204Response{}, nil
}

// CheckIP hledá mezi aktivními blokacemi tu nejpřesnější (nejdelší prefix), která adresu pokrývá.
func (s *Server) CheckIP(ctx context.Context, req adminapi.CheckIPRequestObject) (adminapi.CheckIPResponseObject, error) {
	addr, err := netip.ParseAddr(strings.TrimSpace(req.Params.Ip))
	if err != nil {
		return nil, badRequest("invalid ip")
	}
	addr = addr.Unmap()
	blocks, err := s.store.ListIPBlocks(ctx, s.nowMs())
	if err != nil {
		return nil, err
	}
	out := adminapi.CheckIP200JSONResponse{Ip: addr.String()}
	bestBits := -1
	for _, b := range blocks {
		p, err := netip.ParsePrefix(b.CIDR)
		if err != nil || !p.Contains(addr) || p.Bits() <= bestBits {
			continue
		}
		bestBits = p.Bits()
		ib := ipBlock(b)
		out.Blocked, out.Block = true, &ib
	}
	return out, nil
}

func (s *Server) ListAudit(ctx context.Context, req adminapi.ListAuditRequestObject) (adminapi.ListAuditResponseObject, error) {
	f := store.AuditFilter{Limit: defaultAuditLimit}
	if req.Params.Limit != nil {
		if f.Limit = *req.Params.Limit; f.Limit < 1 || f.Limit > maxAuditLimit {
			return nil, badRequest("limit must be 1-500")
		}
	}
	if req.Params.Target != nil {
		f.Target = *req.Params.Target
	}
	if req.Params.Actor != nil {
		f.Actor = *req.Params.Actor
	}
	rows, err := s.store.ListAudit(ctx, f)
	if err != nil {
		return nil, err
	}
	out := adminapi.ListAudit200JSONResponse{Items: make([]adminapi.AuditEntry, 0, len(rows))}
	for _, a := range rows {
		out.Items = append(out.Items, auditEntry(a))
	}
	return out, nil
}
