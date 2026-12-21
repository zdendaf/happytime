package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"net/netip"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"
	"unicode/utf8"

	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/zdendaf/happytime/backend/internal/admin/token"
	"github.com/zdendaf/happytime/backend/internal/adminapi"
)

// common jsou přepínače společné všem příkazům kromě "token new".
type common struct {
	json      bool
	tokenFile string
}

func (o *common) bind(fs *flag.FlagSet) {
	fs.BoolVar(&o.json, "json", false, "strojový výstup")
	fs.StringVar(&o.tokenFile, "token-file", "", "soubor s tokenem")
}

// mut jsou přepínače změn: povinný důvod a --yes (bez něj jen suchý běh).
type mut struct {
	common
	reason string
	yes    bool
}

func (o *mut) bind(fs *flag.FlagSet) {
	o.common.bind(fs)
	fs.StringVar(&o.reason, "reason", "", "důvod zásahu (3–300 znaků)")
	fs.BoolVar(&o.yes, "yes", false, "provést změnu (jinak suchý běh)")
}

func (o *mut) checkReason() error {
	o.reason = strings.TrimSpace(o.reason)
	if n := utf8.RuneCountInString(o.reason); n < 3 || n > 300 {
		return usageErr("--reason je povinný a má mít 3–300 znaků")
	}
	return nil
}

var durRe = regexp.MustCompile(`^(\d{1,6})([mhd])$`)

// parseWhen převede 30m, 12h, 7d nebo YYYY-MM-DD (půlnoc UTC) na budoucí čas.
func parseWhen(s string, now time.Time) (time.Time, error) {
	if m := durRe.FindStringSubmatch(s); m != nil {
		n, _ := strconv.Atoi(m[1])
		unit := map[string]time.Duration{"m": time.Minute, "h": time.Hour, "d": 24 * time.Hour}[m[2]]
		if n == 0 {
			return time.Time{}, fmt.Errorf("doba musí být kladná")
		}
		return now.Add(time.Duration(n) * unit), nil
	}
	if t, err := time.Parse("2006-01-02", s); err == nil {
		if !t.After(now) {
			return time.Time{}, fmt.Errorf("datum %s už uplynulo", s)
		}
		return t, nil
	}
	return time.Time{}, fmt.Errorf("neplatná doba %q (použij 30m, 12h, 7d nebo YYYY-MM-DD)", s)
}

func parseID(s string) (int64, error) {
	id, err := strconv.ParseInt(s, 10, 64)
	if err != nil || id < 1 {
		return 0, usageErr("neplatné číslo %q", s)
	}
	return id, nil
}

// fmtInt formátuje číslo s mezerou jako oddělovačem tisíců (1 240).
func fmtInt(n int) string {
	s := strconv.Itoa(n)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + " " + s[i:]
	}
	return s
}

func fmtMs(ms int64) string { return time.UnixMilli(ms).UTC().Format("2006-01-02 15:04") + " UTC" }

func describePlayer(p adminapi.PlayerDetail) string {
	return fmt.Sprintf("hráče %d ‚%s‘ (%s b., %s zachycení)", p.Id, p.Nickname, fmtInt(p.Totals.Score), fmtInt(p.Totals.Catches))
}

// change je jedna změna: bez --yes se vypíše describe a nic se nevolá.
type change struct {
	action   string // např. player.ban
	target   string // např. player:42
	reason   string
	describe string                                      // text suchého běhu: „by zablokoval …“
	preview  any                                         // stav načtený před změnou (do JSON)
	apply    func() (result any, done string, err error) // provede změnu; done je text pro člověka
}

type changeOutput struct {
	DryRun  bool   `json:"dryRun"`
	Action  string `json:"action"`
	Target  string `json:"target"`
	Reason  string `json:"reason"`
	Preview any    `json:"preview,omitempty"`
	Result  any    `json:"result,omitempty"`
}

func (c *cli) runChange(o *mut, ch change) error {
	out := changeOutput{DryRun: !o.yes, Action: ch.action, Target: ch.target, Reason: ch.reason, Preview: ch.preview}
	if !o.yes {
		if o.json {
			return c.printJSON(out)
		}
		_, _ = fmt.Fprintf(c.stdout, "SUCHÝ BĚH (nic se nezměnilo, pro provedení přidej --yes)\nBy %s\nDůvod: %s\n", ch.describe, ch.reason)
		return nil
	}
	res, done, err := ch.apply()
	if err != nil {
		return err
	}
	out.Result = res
	if o.json {
		return c.printJSON(out)
	}
	_, _ = fmt.Fprintln(c.stdout, done)
	return nil
}

func (c *cli) printJSON(v any) error {
	enc := json.NewEncoder(c.stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}

func (c *cli) player(ctx context.Context, k *conn, id int64) (adminapi.PlayerDetail, error) {
	var d adminapi.PlayerDetail
	err := k.do(ctx, "GET", fmt.Sprintf("/admin/v1/players/%d", id), nil, &d)
	return d, err
}

func (c *cli) players(ctx context.Context, args []string) error {
	if len(args) == 0 {
		return usageErr("chybí podpříkaz (find, show, ban, unban, rename, delete, void-catches)")
	}
	sub, rest := args[0], args[1:]
	fs := flag.NewFlagSet("players "+sub, flag.ContinueOnError)
	switch sub {
	case "find":
		var o common
		var banned bool
		var limit int
		o.bind(fs)
		fs.BoolVar(&banned, "banned", false, "jen zablokovaní")
		fs.IntVar(&limit, "limit", 50, "nejvýše výsledků")
		pos, err := parseFlags(fs, rest, 1)
		if err != nil {
			return err
		}
		return c.find(ctx, o, pos[0], banned, limit)
	case "show":
		var o common
		o.bind(fs)
		pos, err := parseFlags(fs, rest, 1)
		if err != nil {
			return err
		}
		id, err := parseID(pos[0])
		if err != nil {
			return err
		}
		return c.show(ctx, o, id)
	case "ban":
		var o mut
		var until string
		var block bool
		o.bind(fs)
		fs.StringVar(&until, "until", "", "konec banu (7d, 12h, 2026-12-31); bez něj natrvalo")
		fs.BoolVar(&block, "block-device", false, "zablokovat i zařízení")
		return c.withPlayer(ctx, fs, rest, &o, func(k *conn, id int64, p adminapi.PlayerDetail) (change, error) {
			req := adminapi.BanRequest{Reason: o.reason, BlockDevice: &block}
			when := "natrvalo"
			if until != "" {
				t, err := parseWhen(until, c.now())
				if err != nil {
					return change{}, usageErr("--until: %v", err)
				}
				req.Until, when = &t, "do "+t.UTC().Format("2006-01-02 15:04")+" UTC"
			}
			desc := "zablokoval " + describePlayer(p) + " " + when
			if block {
				desc += " a zablokoval jeho zařízení"
			}
			if p.Banned {
				desc += " (pozor: už je zablokován, server vrátí 409)"
			}
			return change{action: "player.ban", target: playerTarget(id), reason: o.reason, describe: desc, preview: p,
				apply: func() (any, string, error) {
					var d adminapi.PlayerDetail
					if err := k.do(ctx, "POST", fmt.Sprintf("/admin/v1/players/%d/ban", id), req, &d); err != nil {
						return nil, "", err
					}
					return d, "Zablokován " + describePlayer(d) + " " + when + ".", nil
				}}, nil
		})
	case "unban":
		var o mut
		o.bind(fs)
		return c.withPlayer(ctx, fs, rest, &o, func(k *conn, id int64, p adminapi.PlayerDetail) (change, error) {
			desc := "odblokoval " + describePlayer(p)
			if !p.Banned {
				desc += " (pozor: není zablokován, server vrátí 409)"
			}
			return change{action: "player.unban", target: playerTarget(id), reason: o.reason, describe: desc, preview: p,
				apply: func() (any, string, error) {
					var d adminapi.PlayerDetail
					if err := k.do(ctx, "DELETE", fmt.Sprintf("/admin/v1/players/%d/ban", id), adminapi.ReasonRequest{Reason: o.reason}, &d); err != nil {
						return nil, "", err
					}
					return d, "Odblokován " + describePlayer(d) + ".", nil
				}}, nil
		})
	case "rename":
		var o mut
		var nick string
		o.bind(fs)
		fs.StringVar(&nick, "nickname", "", "nová přezdívka; bez ní neutrální Hráč-xxxx")
		return c.withPlayer(ctx, fs, rest, &o, func(k *conn, id int64, p adminapi.PlayerDetail) (change, error) {
			req := adminapi.RenameRequest{Reason: o.reason}
			to := "Hráč-" + p.ShareId[:min(4, len(p.ShareId))]
			if nick = strings.TrimSpace(nick); nick != "" {
				req.Nickname, to = &nick, nick
			}
			return change{action: "player.rename", target: playerTarget(id), reason: o.reason,
				describe: fmt.Sprintf("přejmenoval %s na ‚%s‘", describePlayer(p), to), preview: p,
				apply: func() (any, string, error) {
					var d adminapi.PlayerDetail
					if err := k.do(ctx, "POST", fmt.Sprintf("/admin/v1/players/%d/rename", id), req, &d); err != nil {
						return nil, "", err
					}
					return d, fmt.Sprintf("Hráč %d se nově jmenuje ‚%s‘.", d.Id, d.Nickname), nil
				}}, nil
		})
	case "delete":
		var o mut
		var block bool
		o.bind(fs)
		fs.BoolVar(&block, "block-device", false, "zablokovat i zařízení")
		return c.withPlayer(ctx, fs, rest, &o, func(k *conn, id int64, p adminapi.PlayerDetail) (change, error) {
			desc := "NEVRATNĚ smazal účet " + describePlayer(p) + " se všemi daty"
			if block {
				desc += " a zablokoval jeho zařízení"
			}
			return change{action: "player.delete", target: playerTarget(id), reason: o.reason, describe: desc, preview: p,
				apply: func() (any, string, error) {
					req := adminapi.DeleteRequest{Reason: o.reason, BlockDevice: &block}
					if err := k.do(ctx, "DELETE", fmt.Sprintf("/admin/v1/players/%d", id), req, nil); err != nil {
						return nil, "", err
					}
					return map[string]any{"deleted": id}, fmt.Sprintf("Účet %d byl smazán.", id), nil
				}}, nil
		})
	case "void-catches":
		var o mut
		var since string
		o.bind(fs)
		fs.StringVar(&since, "since", "", "jen od data YYYY-MM-DD (lokální den hráče)")
		return c.withPlayer(ctx, fs, rest, &o, func(k *conn, id int64, p adminapi.PlayerDetail) (change, error) {
			req := adminapi.VoidPlayerCatchesRequest{Reason: o.reason}
			scope := "všechna platná zachycení"
			if since != "" {
				t, err := time.Parse("2006-01-02", since)
				if err != nil {
					return change{}, usageErr("--since: očekávám YYYY-MM-DD")
				}
				req.Since, scope = &openapi_types.Date{Time: t}, "platná zachycení od "+since
			}
			return change{action: "catch.void", target: playerTarget(id), reason: o.reason,
				describe: fmt.Sprintf("zneplatnil %s hráče %d ‚%s‘ (platných celkem %s)", scope, p.Id, p.Nickname, fmtInt(p.Totals.Catches)), preview: p,
				apply: func() (any, string, error) {
					var r adminapi.VoidResult
					if err := k.do(ctx, "POST", fmt.Sprintf("/admin/v1/players/%d/void-catches", id), req, &r); err != nil {
						return nil, "", err
					}
					return r, fmt.Sprintf("Zneplatněno zachycení: %d.", r.Voided), nil
				}}, nil
		})
	}
	return usageErr("neznámý podpříkaz players %q", sub)
}

func playerTarget(id int64) string { return "player:" + strconv.FormatInt(id, 10) }

// withPlayer rozebere „<id> --reason …“, načte hráče (stav pro suchý běh) a provede změnu.
func (c *cli) withPlayer(ctx context.Context, fs *flag.FlagSet, args []string, o *mut, build func(k *conn, id int64, p adminapi.PlayerDetail) (change, error)) error {
	pos, err := parseFlags(fs, args, 1)
	if err != nil {
		return err
	}
	id, err := parseID(pos[0])
	if err != nil {
		return err
	}
	if err := o.checkReason(); err != nil {
		return err
	}
	k, err := c.connect(o.tokenFile)
	if err != nil {
		return err
	}
	p, err := c.player(ctx, k, id)
	if err != nil {
		return err
	}
	ch, err := build(k, id, p)
	if err != nil {
		return err
	}
	return c.runChange(o, ch)
}

func (c *cli) find(ctx context.Context, o common, q string, banned bool, limit int) error {
	k, err := c.connect(o.tokenFile)
	if err != nil {
		return err
	}
	v := url.Values{"q": {q}, "limit": {strconv.Itoa(limit)}}
	if banned {
		v.Set("banned", "true")
	}
	var list adminapi.PlayerList
	if err := k.do(ctx, "GET", "/admin/v1/players?"+v.Encode(), nil, &list); err != nil {
		return err
	}
	if o.json {
		if err := c.printJSON(list); err != nil {
			return err
		}
	} else if len(list.Items) > 0 {
		tw := tabwriter.NewWriter(c.stdout, 0, 4, 2, ' ', 0)
		_, _ = fmt.Fprintln(tw, "ID\tPŘEZDÍVKA\tSHAREID\tBODY\tZACHYCENÍ\tSTAV")
		for _, p := range list.Items {
			state := "-"
			if p.Banned {
				state = "ZABLOKOVÁN"
			}
			_, _ = fmt.Fprintf(tw, "%d\t%s\t%s\t%d\t%d\t%s\n", p.Id, p.Nickname, p.ShareId, p.Totals.Score, p.Totals.Catches, state)
		}
		_ = tw.Flush()
	}
	if len(list.Items) == 0 {
		return &exitErr{exitNotFound, "nikdo nenalezen"}
	}
	return nil
}

func (c *cli) show(ctx context.Context, o common, id int64) error {
	k, err := c.connect(o.tokenFile)
	if err != nil {
		return err
	}
	p, err := c.player(ctx, k, id)
	if err != nil {
		return err
	}
	if o.json {
		return c.printJSON(p)
	}
	w := c.stdout
	_, _ = fmt.Fprintf(w, "Hráč %d ‚%s‘ (shareId %s, zařízení %s…)\n", p.Id, p.Nickname, p.ShareId, p.DeviceHashPrefix)
	_, _ = fmt.Fprintf(w, "Vytvořen: %s, zóna: %s\n", fmtMs(p.CreatedAt), orDash(p.TimeZone))
	switch {
	case p.Banned && p.BannedUntil != nil:
		_, _ = fmt.Fprintf(w, "ZABLOKOVÁN do %s, důvod: %s\n", fmtMs(*p.BannedUntil), deref(p.BanReason))
	case p.Banned:
		_, _ = fmt.Fprintf(w, "ZABLOKOVÁN natrvalo, důvod: %s\n", deref(p.BanReason))
	default:
		_, _ = fmt.Fprintln(w, "Nezablokován")
	}
	_, _ = fmt.Fprintf(w, "Body %s, zachycení %d (zneplatněných %d), chyb %d\n", fmtInt(p.Totals.Score), p.Totals.Catches, p.Totals.Voided, p.Totals.Misses)
	if len(p.Slots) > 0 {
		parts := make([]string, 0, len(p.Slots))
		for _, s := range p.Slots {
			parts = append(parts, s.Time)
		}
		_, _ = fmt.Fprintf(w, "Osobní čísla: %s\n", strings.Join(parts, ", "))
	}
	_, _ = fmt.Fprintln(w, "\nPoslední zachycení:")
	for _, ct := range p.RecentCatches {
		mark := ""
		if ct.VoidedAt != nil {
			mark = "  [ZNEPLATNĚNO: " + deref(ct.VoidReason) + "]"
		}
		_, _ = fmt.Fprintf(w, "  #%d  %s %s  %s  %d b.%s\n", ct.Id, ct.LocalDate.Format("2006-01-02"), ct.LuckyMinute, ct.Kind, ct.Score, mark)
	}
	_, _ = fmt.Fprintln(w, "\nPoslední chyby:")
	for _, m := range p.RecentMisses {
		_, _ = fmt.Fprintf(w, "  %s  −%d b.\n", fmtMs(m.ReceivedAt), m.Penalty)
	}
	if len(p.AuditTrail) > 0 {
		_, _ = fmt.Fprintln(w, "\nZásahy proti hráči:")
		for _, a := range p.AuditTrail {
			_, _ = fmt.Fprintf(w, "  %s  %s  %s: %s\n", fmtMs(a.At), a.Actor, a.Action, a.Reason)
		}
	}
	return nil
}

func orDash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func (c *cli) catches(ctx context.Context, args []string) error {
	if len(args) == 0 || args[0] != "void" {
		return usageErr("použití: htadmin catches void <catch-id> --reason TEXT [--yes]")
	}
	var o mut
	fs := flag.NewFlagSet("catches void", flag.ContinueOnError)
	o.bind(fs)
	pos, err := parseFlags(fs, args[1:], 1)
	if err != nil {
		return err
	}
	id, err := parseID(pos[0])
	if err != nil {
		return err
	}
	if err := o.checkReason(); err != nil {
		return err
	}
	k, err := c.connect(o.tokenFile)
	if err != nil {
		return err
	}
	return c.runChange(&o, change{action: "catch.void", target: "catch:" + pos[0], reason: o.reason,
		describe: fmt.Sprintf("zneplatnil zachycení %d (nepočítá se do bodů ani žebříčku, minuta zůstane ten den obsazená)", id),
		apply: func() (any, string, error) {
			var r adminapi.VoidResult
			if err := k.do(ctx, "POST", fmt.Sprintf("/admin/v1/catches/%d/void", id), adminapi.ReasonRequest{Reason: o.reason}, &r); err != nil {
				return nil, "", err
			}
			return r, fmt.Sprintf("Zachycení %d zneplatněno.", id), nil
		}})
}

func (c *cli) ip(ctx context.Context, args []string) error {
	if len(args) == 0 {
		return usageErr("chybí podpříkaz (block, unblock, list, check)")
	}
	sub, rest := args[0], args[1:]
	fs := flag.NewFlagSet("ip "+sub, flag.ContinueOnError)
	switch sub {
	case "list":
		var o common
		o.bind(fs)
		if _, err := parseFlags(fs, rest, 0); err != nil {
			return err
		}
		k, err := c.connect(o.tokenFile)
		if err != nil {
			return err
		}
		var list adminapi.IPBlockList
		if err := k.do(ctx, "GET", "/admin/v1/ip-blocks", nil, &list); err != nil {
			return err
		}
		if o.json {
			return c.printJSON(list)
		}
		if len(list.Items) == 0 {
			_, _ = fmt.Fprintln(c.stdout, "Žádné aktivní blokace.")
			return nil
		}
		tw := tabwriter.NewWriter(c.stdout, 0, 4, 2, ' ', 0)
		_, _ = fmt.Fprintln(tw, "ID\tROZSAH\tVYPRŠÍ\tVYTVOŘIL\tDŮVOD")
		for _, b := range list.Items {
			exp := "nikdy"
			if b.ExpiresAt != nil {
				exp = fmtMs(*b.ExpiresAt)
			}
			_, _ = fmt.Fprintf(tw, "%d\t%s\t%s\t%s\t%s\n", b.Id, b.Cidr, exp, b.CreatedBy, b.Reason)
		}
		return tw.Flush()
	case "check":
		var o common
		o.bind(fs)
		pos, err := parseFlags(fs, rest, 1)
		if err != nil {
			return err
		}
		k, err := c.connect(o.tokenFile)
		if err != nil {
			return err
		}
		var r adminapi.IPCheck
		if err := k.do(ctx, "GET", "/admin/v1/ip-blocks/check?ip="+url.QueryEscape(pos[0]), nil, &r); err != nil {
			return err
		}
		if o.json {
			return c.printJSON(r)
		}
		if r.Blocked && r.Block != nil {
			_, _ = fmt.Fprintf(c.stdout, "%s je BLOKOVÁNA záznamem %d (%s), důvod: %s\n", r.Ip, r.Block.Id, r.Block.Cidr, r.Block.Reason)
		} else {
			_, _ = fmt.Fprintf(c.stdout, "%s není blokována.\n", r.Ip)
		}
		return nil
	case "block":
		var o mut
		var expires string
		o.bind(fs)
		fs.StringVar(&expires, "expires", "", "vyprší za (30m, 12h, 7d) nebo k datu; bez něj nikdy")
		pos, err := parseFlags(fs, rest, 1)
		if err != nil {
			return err
		}
		if err := o.checkReason(); err != nil {
			return err
		}
		req := adminapi.IPBlockRequest{Cidr: pos[0], Reason: o.reason}
		when := "bez vypršení"
		if expires != "" {
			t, err := parseWhen(expires, c.now())
			if err != nil {
				return usageErr("--expires: %v", err)
			}
			sec := max(int(t.Sub(c.now()).Seconds()), 1)
			req.ExpiresInSec, when = &sec, "do "+t.UTC().Format("2006-01-02 15:04")+" UTC"
		}
		k, err := c.connect(o.tokenFile)
		if err != nil {
			return err
		}
		desc := fmt.Sprintf("zablokoval adresu/rozsah %s (%s)", pos[0], when)
		var preview any
		if a := addrOf(pos[0]); a != "" { // jen informativní; rozhoduje server
			var r adminapi.IPCheck
			if err := k.do(ctx, "GET", "/admin/v1/ip-blocks/check?ip="+url.QueryEscape(a), nil, &r); err != nil {
				return err
			}
			preview = r
			if r.Blocked && r.Block != nil {
				desc += fmt.Sprintf(" (pozor: adresa už je blokována záznamem %d, %s)", r.Block.Id, r.Block.Cidr)
			}
		}
		return c.runChange(&o, change{action: "ip.block", target: "ip:" + pos[0], reason: o.reason, describe: desc, preview: preview,
			apply: func() (any, string, error) {
				var b adminapi.IPBlock
				if err := k.do(ctx, "POST", "/admin/v1/ip-blocks", req, &b); err != nil {
					return nil, "", err
				}
				return b, fmt.Sprintf("Zablokováno %s (záznam %d, %s).", b.Cidr, b.Id, when), nil
			}})
	case "unblock":
		var o mut
		o.bind(fs)
		pos, err := parseFlags(fs, rest, 1)
		if err != nil {
			return err
		}
		id, err := parseID(pos[0])
		if err != nil {
			return err
		}
		if err := o.checkReason(); err != nil {
			return err
		}
		k, err := c.connect(o.tokenFile)
		if err != nil {
			return err
		}
		var list adminapi.IPBlockList
		if err := k.do(ctx, "GET", "/admin/v1/ip-blocks", nil, &list); err != nil {
			return err
		}
		var found *adminapi.IPBlock
		for i := range list.Items {
			if list.Items[i].Id == id {
				found = &list.Items[i]
			}
		}
		if found == nil {
			return &exitErr{exitNotFound, fmt.Sprintf("blokace %d nenalezena (nebo už vypršela)", id)}
		}
		return c.runChange(&o, change{action: "ip.unblock", target: "ip:" + found.Cidr, reason: o.reason, preview: found,
			describe: fmt.Sprintf("zrušil blokaci %d (%s, důvod původní blokace: %s)", id, found.Cidr, found.Reason),
			apply: func() (any, string, error) {
				if err := k.do(ctx, "DELETE", fmt.Sprintf("/admin/v1/ip-blocks/%d", id), adminapi.ReasonRequest{Reason: o.reason}, nil); err != nil {
					return nil, "", err
				}
				return map[string]any{"removed": id}, fmt.Sprintf("Blokace %d (%s) zrušena.", id, found.Cidr), nil
			}})
	}
	return usageErr("neznámý podpříkaz ip %q", sub)
}

// addrOf vrací adresu z „adresa“ nebo „adresa/bity“; prázdné, nejde-li o platnou adresu.
func addrOf(s string) string {
	host, _, _ := strings.Cut(strings.TrimSpace(s), "/")
	a, err := netip.ParseAddr(host)
	if err != nil {
		return ""
	}
	return a.String()
}

func (c *cli) audit(ctx context.Context, args []string) error {
	var o common
	var target, actor string
	var limit int
	fs := flag.NewFlagSet("audit", flag.ContinueOnError)
	o.bind(fs)
	fs.StringVar(&target, "target", "", "např. player:42")
	fs.StringVar(&actor, "actor", "", "jméno tokenu")
	fs.IntVar(&limit, "limit", 50, "nejvýše záznamů")
	if _, err := parseFlags(fs, args, 0); err != nil {
		return err
	}
	k, err := c.connect(o.tokenFile)
	if err != nil {
		return err
	}
	v := url.Values{"limit": {strconv.Itoa(limit)}}
	if target != "" {
		v.Set("target", target)
	}
	if actor != "" {
		v.Set("actor", actor)
	}
	var list adminapi.AuditList
	if err := k.do(ctx, "GET", "/admin/v1/audit?"+v.Encode(), nil, &list); err != nil {
		return err
	}
	if o.json {
		return c.printJSON(list)
	}
	if len(list.Items) == 0 {
		_, _ = fmt.Fprintln(c.stdout, "Žádné záznamy.")
		return nil
	}
	for _, a := range list.Items {
		_, _ = fmt.Fprintf(c.stdout, "%s  %s  %s  %s  %s\n", fmtMs(a.At), a.Actor, a.Action, a.Target, a.Reason)
	}
	return nil
}

// token vytvoří nový token lokálně (bez serveru).
func (c *cli) token(args []string) error {
	if len(args) == 0 || args[0] != "new" {
		return usageErr("použití: htadmin token new --name NAME --role read|write")
	}
	var name, role string
	var asJSON bool
	fs := flag.NewFlagSet("token new", flag.ContinueOnError)
	fs.StringVar(&name, "name", "", "jméno tokenu (malá písmena, číslice, - a _)")
	fs.StringVar(&role, "role", "", "read nebo write")
	fs.BoolVar(&asJSON, "json", false, "strojový výstup")
	if _, err := parseFlags(fs, args[1:], 0); err != nil {
		return err
	}
	if !token.ValidName(name) {
		return usageErr("--name je povinné: 1–32 znaků a-z, 0-9, - nebo _")
	}
	if role != string(token.Read) && role != string(token.Write) {
		return usageErr("--role musí být read nebo write")
	}
	secret, err := token.New()
	if err != nil {
		return err
	}
	entry := token.Entry(name, token.Role(role), secret)
	if asJSON {
		return c.printJSON(map[string]string{"token": secret, "hash": token.Hash(secret), "envEntry": entry})
	}
	_, _ = fmt.Fprintf(c.stdout, "Token (zobrazí se jen teď; ulož ho do správce hesel, nikam do repa):\n%s\n\n", secret)
	_, _ = fmt.Fprintf(c.stdout, "Do .env serveru (přidej k existujícím záznamům, oddělené čárkou):\nADMIN_TOKENS=%s\n", entry)
	return nil
}
