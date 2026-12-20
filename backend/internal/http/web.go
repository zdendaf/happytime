package http

import (
	"bytes"
	"context"
	"embed"
	"fmt"
	"html/template"
	"io"
	nethttp "net/http"
	"net/url"
	"strings"
	"time"

	"github.com/zdendaf/happytime/backend/internal/api"
	"github.com/zdendaf/happytime/backend/internal/game"
	"github.com/zdendaf/happytime/backend/internal/store"
	"github.com/zdendaf/happytime/backend/internal/timesync"
)

//go:embed templates/*.html
var templateFS embed.FS

var pages = template.Must(template.ParseFS(templateFS, "templates/*.html"))

const webLeaderboardSize = 50

type pageMeta struct {
	Title, Description, URL, ImageURL string
	HasBackground                     bool
}

type leaderboardPage struct {
	pageMeta
	Items []leaderboardRow
}

type leaderboardRow struct {
	Rank     int
	Nickname string
	ShareID  string
	Score    int
	Catches  int
}

// historyRow je jeden řádek historie na stránce hráče.
type historyRow struct {
	When    string // „20. 12. 2026 11:11“ v čase hráče
	Title   string // „11:11 – Samé stejné číslice“ / „Chyba“
	Detail  string // rozpad bodů, resp. poznámka u chyby zdarma
	Points  string // „+100“ / „−5“ / „0“
	Penalty bool
}

type playerPage struct {
	pageMeta
	Nickname   string
	TotalScore int
	Catches    int
	HasLast    bool
	LastMinute string
	LastDate   string
	LastScore  int
	History    []historyRow
	MoreOlder  bool
	HistoryMax int
}

const historyLimit = 1000

var patternLabels = map[game.Pattern]string{
	game.Repeating:  "Samé stejné číslice",
	game.Sequence:   "Postupka",
	game.Palindrome: "Zrcadlo",
	game.Pairs:      "Dva páry",
	game.Twin:       "Hodiny = minuty",
	game.Triple:     "Tři stejné číslice",
	game.Round:      "Celá hodina",
}

func historyRows(items []store.HistoryItem, loc *time.Location) []historyRow {
	rows := make([]historyRow, 0, len(items))
	for _, it := range items {
		when := time.UnixMilli(it.AtMs).In(loc).Format("2. 1. 2006 15:04")
		if it.Kind == store.HistoryMiss {
			r := historyRow{When: when, Title: "Chyba – netrefená minuta", Points: "0"}
			if it.Penalty > 0 {
				r.Points, r.Penalty = fmt.Sprintf("−%d", it.Penalty), true
			} else {
				r.Detail = "chyba zdarma"
			}
			rows = append(rows, r)
			continue
		}
		r := historyRow{When: when, Title: it.LuckyMinute, Points: fmt.Sprintf("+%d", it.Score)}
		if p, ok := game.Classify(it.LuckyMinute); ok {
			r.Title = it.LuckyMinute + " – " + patternLabels[p]
			if base, err := game.Score(p); err == nil && base != it.Score && base > 0 {
				r.Detail = fmt.Sprintf("základ %d × %s", base, strings.Replace(fmt.Sprintf("%.1f", float64(it.Score)/float64(base)), ".", ",", 1))
			}
		}
		rows = append(rows, r)
	}
	return rows
}

func (s *Server) meta(title, desc, path string) pageMeta {
	base := strings.TrimRight(s.publicURL, "/")
	return pageMeta{Title: title, Description: desc, URL: base + path, ImageURL: base + "/og.png", HasBackground: s.backdrop != nil}
}

func render(name string, data any) ([]byte, error) {
	var buf bytes.Buffer
	if err := pages.ExecuteTemplate(&buf, name, data); err != nil {
		return nil, fmt.Errorf("render %s: %w", name, err)
	}
	return buf.Bytes(), nil
}

func htmlBody(b []byte) (io.Reader, int64) { return bytes.NewReader(b), int64(len(b)) }

func (s *Server) GetLeaderboardPage(ctx context.Context, _ api.GetLeaderboardPageRequestObject) (api.GetLeaderboardPageResponseObject, error) {
	rows, err := s.store.Leaderboard(ctx, nil, webLeaderboardSize, 0)
	if err != nil {
		return nil, err
	}
	data := leaderboardPage{pageMeta: s.meta(
		"Happytime – žebříček",
		"Chyť šťastnou minutu, odlož telefon a získej body. Podívej se, kdo vede.",
		"/")}
	for i, r := range rows {
		data.Items = append(data.Items, leaderboardRow{i + 1, r.Nickname, r.ShareID, r.Score, r.Catches})
	}
	b, err := render("leaderboard.html", data)
	if err != nil {
		return nil, err
	}
	body, n := htmlBody(b)
	return api.GetLeaderboardPage200TexthtmlResponse{Body: body, ContentLength: n}, nil
}

func (s *Server) GetPlayerPage(ctx context.Context, req api.GetPlayerPageRequestObject) (api.GetPlayerPageResponseObject, error) {
	// Jakýkoli důvod nenalezení (neexistuje, špatný tvar) vrací stejné 404 (W-3).
	notFound := func() (api.GetPlayerPageResponseObject, error) {
		b, err := render("notfound.html", s.meta("Happytime", "Chyť šťastnou minutu.", "/"))
		if err != nil {
			return nil, err
		}
		body, n := htmlBody(b)
		return api.GetPlayerPage404TexthtmlResponse{Body: body, ContentLength: n}, nil
	}

	ps, err := s.store.PlayerSummaryByShareID(ctx, req.ShareId)
	if err == store.ErrNotFound {
		return notFound()
	}
	if err != nil {
		return nil, err
	}
	data := playerPage{
		pageMeta: s.meta(
			ps.Nickname+" – Happytime",
			fmt.Sprintf("%s má %d b. za %d zachycených šťastných minut. Dokážeš ho porazit?", ps.Nickname, ps.TotalScore, ps.Catches),
			"/p/"+url.PathEscape(ps.ShareID)),
		Nickname:   ps.Nickname,
		TotalScore: ps.TotalScore,
		Catches:    ps.Catches,
	}
	if ps.Last != nil {
		data.HasLast, data.LastMinute, data.LastDate, data.LastScore = true, ps.Last.LuckyMinute, ps.Last.LocalDate, ps.Last.Score
	}
	items, more, err := s.store.PlayerHistory(ctx, ps.ID, historyLimit)
	if err != nil {
		return nil, err
	}
	data.History, data.MoreOlder, data.HistoryMax = historyRows(items, timesync.Location(ps.TzName, ps.TzOffset)), more, historyLimit
	b, err := render("player.html", data)
	if err != nil {
		return nil, err
	}
	body, n := htmlBody(b)
	return api.GetPlayerPage200TexthtmlResponse{Body: body, ContentLength: n}, nil
}

var ogPNG = renderOGImage()

func (s *Server) GetOgImage(context.Context, api.GetOgImageRequestObject) (api.GetOgImageResponseObject, error) {
	return api.GetOgImage200ImagepngResponse{Body: bytes.NewReader(ogPNG), ContentLength: int64(len(ogPNG))}, nil
}

// securityHeaders přidává hlavičky pro všechny odpovědi; pro HTML stránky
// navíc přísné CSP (žádné skripty, jen inline styl a vlastní obrázky).
func securityHeaders(next nethttp.Handler) nethttp.Handler {
	return nethttp.HandlerFunc(func(w nethttp.ResponseWriter, r *nethttp.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		if r.URL.Path == "/" || strings.HasPrefix(r.URL.Path, "/p/") {
			h.Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; img-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'")
			h.Set("Referrer-Policy", "no-referrer")
		}
		next.ServeHTTP(w, r)
	})
}
