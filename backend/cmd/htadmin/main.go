// Command htadmin je CLI k admin API hry Šťastný čas (SPEC-admin.md §9).
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
)

// Výstupní kódy (SPEC-admin.md §9.3).
const (
	exitOK          = 0
	exitError       = 1
	exitUsage       = 2
	exitNotFound    = 3
	exitRefused     = 4
	exitUnreachable = 5
)

const defaultURL = "http://127.0.0.1:8081"

const usageText = `htadmin – správa hry Šťastný čas

Použití:
  htadmin players find <q> [--banned] [--limit N]
  htadmin players show <id>
  htadmin players ban <id> --reason TEXT [--until 7d|2026-12-31] [--block-device] [--yes]
  htadmin players unban <id> --reason TEXT [--yes]
  htadmin players rename <id> --reason TEXT [--nickname TEXT] [--yes]
  htadmin players delete <id> --reason TEXT [--block-device] [--yes]
  htadmin players void-catches <id> --reason TEXT [--since YYYY-MM-DD] [--yes]
  htadmin catches void <catch-id> --reason TEXT [--yes]
  htadmin ip block <cidr> --reason TEXT [--expires 30d] [--yes]
  htadmin ip unblock <id> --reason TEXT [--yes]
  htadmin ip list
  htadmin ip check <ip>
  htadmin audit [--target player:42] [--actor NAME] [--limit N]
  htadmin token new --name NAME --role read|write

Každá změna je bez --yes jen suchý běh (vypíše, co by udělala). Všechny příkazy kromě
"token new" berou --json (strojový výstup) a --token-file SOUBOR.

Prostředí: HT_ADMIN_URL (výchozí ` + defaultURL + `), HT_ADMIN_TOKEN (nebo --token-file).
Doba (--until, --expires): 30m, 12h, 7d nebo datum YYYY-MM-DD (půlnoc UTC).
Výstupní kódy: 0 v pořádku, 1 chyba, 2 chybné argumenty, 3 nenalezeno, 4 odmítnuto serverem
(401/403/409/429), 5 server nedostupný.
`

// cli drží vstupy a výstupy kvůli testům.
type cli struct {
	stdout, stderr io.Writer
	getenv         func(string) string
	now            func() time.Time
	http           *http.Client
}

// exitErr nese výstupní kód a zprávu pro uživatele.
type exitErr struct {
	code int
	msg  string
}

func (e *exitErr) Error() string { return e.msg }

func usageErr(format string, a ...any) error {
	return &exitErr{exitUsage, fmt.Sprintf(format, a...)}
}

func main() {
	c := &cli{stdout: os.Stdout, stderr: os.Stderr, getenv: os.Getenv, now: time.Now, http: &http.Client{Timeout: 30 * time.Second}}
	os.Exit(c.run(context.Background(), os.Args[1:]))
}

func (c *cli) run(ctx context.Context, args []string) int {
	err := c.dispatch(ctx, args)
	if err == nil {
		return exitOK
	}
	if errors.Is(err, flag.ErrHelp) {
		_, _ = fmt.Fprint(c.stdout, usageText)
		return exitOK
	}
	var ee *exitErr
	if errors.As(err, &ee) {
		_, _ = fmt.Fprintln(c.stderr, "htadmin:", ee.msg)
		if ee.code == exitUsage {
			_, _ = fmt.Fprintln(c.stderr, "Nápověda: htadmin help")
		}
		return ee.code
	}
	_, _ = fmt.Fprintln(c.stderr, "htadmin:", err)
	return exitError
}

func (c *cli) dispatch(ctx context.Context, args []string) error {
	if len(args) == 0 {
		return usageErr("chybí příkaz")
	}
	rest := args[1:]
	switch args[0] {
	case "help", "-h", "--help":
		return flag.ErrHelp
	case "players":
		return c.players(ctx, rest)
	case "catches":
		return c.catches(ctx, rest)
	case "ip":
		return c.ip(ctx, rest)
	case "audit":
		return c.audit(ctx, rest)
	case "token":
		return c.token(rest)
	case "stats", "suspicious":
		return usageErr("příkaz %q zatím není k dispozici (fáze 2)", args[0])
	}
	return usageErr("neznámý příkaz %q", args[0])
}

// parseFlags rozebere argumenty, u nichž se pozice (id, dotaz…) mohou střídat s přepínači
// (htadmin players ban 42 --reason x). Vrací pozice; jejich počet musí být přesně want.
func parseFlags(fs *flag.FlagSet, args []string, want int) ([]string, error) {
	fs.SetOutput(io.Discard)
	var pos []string
	for {
		if err := fs.Parse(args); err != nil {
			if errors.Is(err, flag.ErrHelp) {
				return nil, err
			}
			return nil, usageErr("%v", err)
		}
		if fs.NArg() == 0 {
			break
		}
		pos = append(pos, fs.Arg(0))
		args = fs.Args()[1:]
	}
	if len(pos) != want {
		return nil, usageErr("očekávám %d pozičních argumentů, dostal jsem %d", want, len(pos))
	}
	return pos, nil
}

func trimURL(s string) string { return strings.TrimRight(s, "/") }
