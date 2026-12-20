package http

import (
	"context"
	nethttp "net/http"
	"net/netip"
	"sync/atomic"
	"time"

	"github.com/zdendaf/happytime/backend/internal/api"
	"github.com/zdendaf/happytime/backend/internal/store"
)

const (
	blocklistRefresh = 60 * time.Second // záloha k obnovení po každé změně přes admin API
	purgeInterval    = 24 * time.Hour
)

// blockedPrefix je jedna blokace adresy v paměti.
type blockedPrefix struct {
	prefix    netip.Prefix
	expiresAt int64 // unix ms, 0 = bez vypršení
}

// blocklist drží aktivní blokace IP v paměti; čtení je bez zámku (atomic.Pointer).
type blocklist struct {
	list atomic.Pointer[[]blockedPrefix]
}

// Set nahradí seznam; neplatné záznamy v DB se přeskočí.
func (b *blocklist) Set(blocks []store.IPBlock) {
	out := make([]blockedPrefix, 0, len(blocks))
	for _, blk := range blocks {
		if p, err := netip.ParsePrefix(blk.CIDR); err == nil {
			out = append(out, blockedPrefix{prefix: p.Masked(), expiresAt: blk.ExpiresAt})
		}
	}
	b.list.Store(&out)
}

// Contains říká, zda adresa v čase nowMs spadá do některé nevypršelé blokace.
func (b *blocklist) Contains(ip string, nowMs int64) bool {
	list := b.list.Load()
	if list == nil {
		return false
	}
	addr, err := netip.ParseAddr(ip)
	if err != nil {
		return false
	}
	addr = addr.Unmap()
	for _, e := range *list {
		if (e.expiresAt == 0 || e.expiresAt > nowMs) && e.prefix.Contains(addr) {
			return true
		}
	}
	return false
}

// RefreshBlocklist načte aktivní blokace IP z databáze do paměti.
func (s *Server) RefreshBlocklist(ctx context.Context) error {
	blocks, err := s.store.ListIPBlocks(ctx, s.clock.Now().UnixMilli())
	if err != nil {
		return err
	}
	s.blocks.Set(blocks)
	return nil
}

// RunMaintenance obnovuje seznam blokací každých 60 s a denně maže vypršelé; skončí s ctx.
func (s *Server) RunMaintenance(ctx context.Context) {
	if err := s.RefreshBlocklist(ctx); err != nil {
		s.log.Error("blocklist refresh failed", "err", err)
	}
	refresh := time.NewTicker(blocklistRefresh)
	purge := time.NewTicker(purgeInterval)
	defer refresh.Stop()
	defer purge.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-refresh.C:
			if err := s.RefreshBlocklist(ctx); err != nil {
				s.log.Error("blocklist refresh failed", "err", err)
			}
		case <-purge.C:
			if n, err := s.store.PurgeExpiredIPBlocks(ctx, s.clock.Now().UnixMilli()); err != nil {
				s.log.Error("purge ip blocks failed", "err", err)
			} else if n > 0 {
				s.log.Info("expired ip blocks purged", "count", n)
			}
		}
	}
}

// blockIP vrací 403 `blocked` všem požadavkům ze zablokované adresy kromě /healthz a /privacy.
func (s *Server) blockIP(next nethttp.Handler) nethttp.Handler {
	return nethttp.HandlerFunc(func(w nethttp.ResponseWriter, r *nethttp.Request) {
		if r.Method == nethttp.MethodGet && (r.URL.Path == "/healthz" || r.URL.Path == "/privacy") {
			next.ServeHTTP(w, r)
			return
		}
		ip, _ := r.Context().Value(clientIPKey{}).(string)
		if s.blocks.Contains(ip, s.clock.Now().UnixMilli()) {
			writeError(w, nethttp.StatusForbidden, api.Blocked, "access from this address is blocked")
			return
		}
		next.ServeHTTP(w, r)
	})
}
