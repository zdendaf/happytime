package http

import (
	"bytes"
	"context"
	"embed"
	"fmt"
	"html/template"
	"io"
	"math"
	nethttp "net/http"
	"net/url"
	"strings"
	"time"

	"github.com/zdendaf/happytime/backend/internal/api"
	"github.com/zdendaf/happytime/backend/internal/game"
	"github.com/zdendaf/happytime/backend/internal/store"
	"github.com/zdendaf/happytime/backend/internal/timesync"
)

//go:embed favicon.svg
var faviconSVG []byte

func serveFavicon(w nethttp.ResponseWriter, _ *nethttp.Request) {
	w.Header().Set("Content-Type", "image/svg+xml")
	w.Header().Set("Cache-Control", "public, max-age=86400")
	_, _ = w.Write(faviconSVG)
}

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

// slotRow je osobní číslo na stránce hráče.
type slotRow struct {
	Time string // „07:42:18“; u ručně nastaveného slotu „vlastní čas“ (čas se nezveřejňuje)
	Mult string // „1,8“
}

type playerPage struct {
	pageMeta
	Slots       []slotRow
	Nickname    string
	TotalScore  int
	Catches     int
	WeekScore   int // body za posledních 7 dnů (SPEC-2.3.md)
	WeekCatches int
	WeekRank    int // 0 = bez zachycení v okně, v týdenním žebříčku není
	HasLast     bool
	LastMinute  string
	LastDate    string
	LastScore   int
	History     []historyRow
	MoreOlder   bool
	HistoryMax  int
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
	game.Personal:   "Osobní číslo",
	game.Date:       "Datum",
	game.Year:       "Minuta z roku",
}

// formatMult formátuje násobek česky: 2 → „2“, 1,8 → „1,8“.
func formatMult(f float64) string {
	return strings.Replace(strings.TrimSuffix(fmt.Sprintf("%.1f", f), ".0"), ".", ",", 1)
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
		if it.Voided {
			r.Points = "0" // zneplatněné zachycení se nepočítá do bodů
		}
		base := 0
		if it.CatchKind == "personal" {
			r.Title = it.LuckyMinute + " – " + patternLabels[game.Personal]
			if it.CustomSlot { // SPEC-2.1.md §3.2: ani název, ani čas zachycení neprozradí zadanou minutu
				r.Title = patternLabels[game.Personal] + " (vlastní čas)"
				r.When = time.UnixMilli(it.AtMs).In(loc).Format("2. 1. 2006")
			}
			base = game.PersonalBase
		} else if it.CatchKind == "date" {
			if game.IsYearMinute(it.LocalDate, it.LuckyMinute) { // SPEC-2.4.md: minuta z roku je druh datové (15 b.)
				r.Title = it.LuckyMinute + " – " + patternLabels[game.Year]
				base = game.YearBase
			} else {
				r.Title = it.LuckyMinute + " – " + patternLabels[game.Date]
				base = game.DateBase
			}
		} else if p, ok := game.Classify(it.LuckyMinute); ok {
			r.Title = it.LuckyMinute + " – " + patternLabels[p]
			base, _ = game.Score(p)
		}
		r.Detail = breakdown(it, base)
		if it.GroupMult > 1 && !it.Voided {
			r.Title += " · Parta ×" + formatMult(it.GroupMult) // bez jmen partnerů (SPEC-2.2.md §10.4)
		}
		if it.Voided {
			r.Detail = "zneplatněno"
		}
		rows = append(rows, r)
	}
	return rows
}

// breakdown vrací rozpis bodů „základ 100 × sekunda 2 × den 2 × telefon 1,5“; prázdný,
// pokud žádná vrstva nezměnila základ. Násobek za telefon se dopočítá z uložených bodů.
func breakdown(it store.HistoryItem, base int) string {
	if base <= 0 {
		return ""
	}
	sec, day, pers, group := max(it.SecondsMult, 1), max(it.DayMult, 1), 1.0, max(it.GroupMult, 1)
	if it.PersonalMult > 0 {
		pers = it.PersonalMult
	}
	parts := []string{fmt.Sprintf("základ %d", base)}
	if pers != 1 {
		parts = append(parts, "osobní "+formatMult(pers))
	}
	if sec != 1 {
		parts = append(parts, "sekunda "+formatMult(sec))
	}
	if day != 1 {
		parts = append(parts, "den "+formatMult(day))
	}
	if usage := math.Round(float64(it.Score)/(float64(base)*sec*day*pers*group)*2) / 2; usage > 0 && usage != 1 {
		parts = append(parts, "telefon "+formatMult(usage))
	}
	if group != 1 {
		parts = append(parts, "parta "+formatMult(group))
	}
	if len(parts) == 1 {
		return ""
	}
	return strings.Join(parts, " × ")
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
	now := s.clock.Now()
	since := now.Add(-game.LeaderboardWindow).UnixMilli()
	rows, err := s.store.Leaderboard(ctx, &since, now.UnixMilli(), webLeaderboardSize, 0)
	if err != nil {
		return nil, err
	}
	data := leaderboardPage{pageMeta: s.meta(
		"Happytime – žebříček",
		"Chyť šťastnou minutu, odlož telefon a získej body. Podívej se, kdo vede tento týden.",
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

	now := s.clock.Now()
	ps, err := s.store.PlayerSummaryByShareID(ctx, req.ShareId, now.UnixMilli())
	if err == store.ErrNotFound {
		return notFound()
	}
	if err != nil {
		return nil, err
	}
	week, err := s.store.PlayerWindowStats(ctx, ps.ID, now.Add(-game.LeaderboardWindow).UnixMilli(), now.UnixMilli())
	if err != nil {
		return nil, err
	}
	data := playerPage{
		pageMeta: s.meta(
			ps.Nickname+" – Happytime",
			fmt.Sprintf("%s má %d b. za posledních 7 dnů (celkem %d b.). Dokážeš ho porazit?", ps.Nickname, week.Score, ps.TotalScore),
			"/p/"+url.PathEscape(ps.ShareID)),
		Nickname:    ps.Nickname,
		TotalScore:  ps.TotalScore,
		Catches:     ps.Catches,
		WeekScore:   week.Score,
		WeekCatches: week.Catches,
		WeekRank:    week.Rank,
	}
	if ps.Last != nil {
		data.HasLast, data.LastMinute, data.LastDate, data.LastScore = true, ps.Last.LuckyMinute, ps.Last.LocalDate, ps.Last.Score
		if ps.Last.CustomSlot {
			data.LastMinute = "vlastní čas"
		}
	}
	slots, err := s.store.Slots(ctx, ps.ID)
	if err != nil {
		return nil, err
	}
	nowMs := s.clock.Now().UnixMilli()
	for _, sl := range slots {
		age := time.Duration(nowMs-sl.SinceMs) * time.Millisecond
		clock := game.SlotClock(sl.SecondOfDay)
		if sl.Custom {
			clock = "vlastní čas" // SPEC-2.1.md §3.2: ručně zadaný čas může mít osobní význam
		}
		data.Slots = append(data.Slots, slotRow{
			Time: clock,
			Mult: formatMult(float64(game.PersonalMultiplierTenths(age)) / 10),
		})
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

func (s *Server) GetPrivacyPage(_ context.Context, _ api.GetPrivacyPageRequestObject) (api.GetPrivacyPageResponseObject, error) {
	b, err := render("privacy.html", s.meta("Happytime – zásady ochrany osobních údajů",
		"Jaké údaje hra Happytime zpracovává, proč a jak je smazat.", "/privacy"))
	if err != nil {
		return nil, err
	}
	body, n := htmlBody(b)
	return api.GetPrivacyPage200TexthtmlResponse{Body: body, ContentLength: n}, nil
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
		if r.URL.Path == "/" || r.URL.Path == "/privacy" || strings.HasPrefix(r.URL.Path, "/p/") {
			h.Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; img-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'")
			h.Set("Referrer-Policy", "no-referrer")
		}
		next.ServeHTTP(w, r)
	})
}
