package notify

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math/rand/v2"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	giphyBase    = "https://api.giphy.com"
	giphyTimeout = 3 * time.Second
	giphyLimit   = 25
	// GIPHYAttribution je text patičky, který podmínky Giphy vyžadují u zobrazených GIFů.
	GIPHYAttribution = "Powered by GIPHY"
)

// GIFFinder vybere GIF k zachycení se vzorem pattern (např. "repeating", "personal").
// Vrací prázdný řetězec, když žádný nemá; nikdy neblokuje déle než krátký limit.
type GIFFinder interface {
	Find(ctx context.Context, pattern string) string
}

// gifQueries jsou hledaná slova pro každý vzor. Do Giphy se posílá jen toto,
// žádný údaj o hráči.
var gifQueries = map[string][]string{
	"repeating":  {"make a wish", "lucky"},
	"sequence":   {"domino effect", "dominoes"},
	"palindrome": {"mirror", "reflection"},
	"pairs":      {"high five", "teamwork"},
	"twin":       {"twins", "identical twins"},
	"triple":     {"hat trick", "three"},
	"round":      {"clock", "on time"},
	"personal":   {"lucky charm", "good luck"},
	"date":       {"calendar", "time flies"},
	"year":       {"new year", "calendar"},
}

// fallbackGIFs jsou ručně vybrané GIFy (hostované na Giphy), které se použijí,
// když hledání selže nebo není klíč. Pro každý vzor aspoň jeden.
var fallbackGIFs = map[string][]string{
	"repeating":  {giphyMedia("YarqBLWU7KFEILLO2m"), giphyMedia("AnRoXBQJxgXQc")},
	"sequence":   {giphyMedia("HPA8CiJuvcVW0"), giphyMedia("pSF71761cbPNe")},
	"palindrome": {giphyMedia("Is0AJv4CEj9hm"), giphyMedia("yAFnmm9Vih29i")},
	"pairs":      {giphyMedia("WKdPOVCG5LPaM"), giphyMedia("QN6NnhbgfOpoI")},
	"twin":       {giphyMedia("kE8Y6ggtPCNXtov8WE"), giphyMedia("xZHzRWNu2IbpCyjloC")},
	"triple":     {giphyMedia("QtvaQgkDUxj0hRXvsa"), giphyMedia("W211dbkUwtEjEZ9oAb")},
	"round":      {giphyMedia("kbGuEmD7AYhqM"), giphyMedia("BN2IEmYKDuA9FHXIaU")},
	"personal":   {giphyMedia("3orieXPC47dgvZKEXm"), giphyMedia("4LTzxPxjaGLjWXfM0l")},
	"date":       {giphyMedia("kbGuEmD7AYhqM"), giphyMedia("BN2IEmYKDuA9FHXIaU")}, // zatím hodiny jako u "round"
	"year":       {giphyMedia("kbGuEmD7AYhqM"), giphyMedia("BN2IEmYKDuA9FHXIaU")}, // zatím hodiny jako u "round"
}

func giphyMedia(id string) string { return "https://media.giphy.com/media/" + id + "/giphy.gif" }

// Giphy hledá GIFy přes Giphy API; při jakémkoli selhání vrací záložní GIF.
type Giphy struct {
	apiKey string // tajemství: nikdy se nelogují
	base   string
	client *http.Client
	log    *slog.Logger
	pick   func(n int) int // výběr indexu, ve výchozím stavu náhodný
}

// NewGiphy vytvoří vyhledávač. Prázdný klíč = vždy se použije záložní GIF.
func NewGiphy(apiKey string, log *slog.Logger) *Giphy {
	return &Giphy{
		apiKey: strings.TrimSpace(apiKey),
		base:   giphyBase,
		client: &http.Client{Timeout: giphyTimeout},
		log:    log,
		pick:   rand.IntN,
	}
}

// Find vrací URL GIFu pro vzor: výsledek hledání, jinak záložní GIF, jinak "".
func (g *Giphy) Find(ctx context.Context, pattern string) string {
	if g.apiKey != "" {
		u, err := g.search(ctx, pattern)
		if err == nil {
			return u
		}
		g.log.Warn("giphy search failed, using fallback gif", "pattern", pattern, "err", err)
	}
	return g.fallback(pattern)
}

func (g *Giphy) fallback(pattern string) string {
	list := fallbackGIFs[pattern]
	if len(list) == 0 {
		return ""
	}
	return list[g.pick(len(list))]
}

func (g *Giphy) search(ctx context.Context, pattern string) (string, error) {
	queries := gifQueries[pattern]
	if len(queries) == 0 {
		return "", errors.New("no query for pattern")
	}
	q := url.Values{}
	q.Set("api_key", g.apiKey)
	q.Set("q", queries[g.pick(len(queries))])
	q.Set("limit", fmt.Sprint(giphyLimit))
	q.Set("rating", "g")
	q.Set("lang", "en")

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, g.base+"/v1/gifs/search?"+q.Encode(), nil)
	if err != nil {
		return "", errors.New("bad giphy request")
	}
	resp, err := g.client.Do(req)
	if err != nil {
		var ue *url.Error
		if errors.As(err, &ue) { // chyba klienta by jinak obsahovala celou adresu s klíčem
			return "", fmt.Errorf("giphy request: %w", ue.Err)
		}
		return "", errors.New("giphy request failed")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("giphy returned %s", resp.Status)
	}
	var body struct {
		Data []struct {
			Images struct {
				Downsized struct {
					URL string `json:"url"`
				} `json:"downsized"`
			} `json:"images"`
		} `json:"data"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&body); err != nil {
		return "", errors.New("giphy response is not valid json")
	}
	var urls []string
	for _, d := range body.Data {
		// Jen zmenšená verze (do ~2 MB); originály bývají příliš velké pro embed.
		if u := d.Images.Downsized.URL; validGIFURL(u) {
			urls = append(urls, u)
		}
	}
	if len(urls) == 0 {
		return "", errors.New("giphy found nothing")
	}
	return urls[g.pick(len(urls))], nil
}

// validGIFURL pouští jen https odkazy na doménu Giphy: odpověď je cizí data
// a do zprávy na Discord se nesmí dostat odkaz kamkoli jinam.
func validGIFURL(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" {
		return false
	}
	h := u.Hostname()
	return h == "giphy.com" || strings.HasSuffix(h, ".giphy.com")
}
