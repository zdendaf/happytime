// Package notify posílá oznámení o úspěšných zachyceních na Discord přes webhook.
package notify

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	queueSize   = 100
	postTimeout = 5 * time.Second
)

// Catch je úspěšné zachycení, o kterém se píše na Discord.
type Catch struct {
	Nickname     string
	Minute       string   // „11:11“; prázdná u osobního čísla s ručně zadaným časem
	PatternLabel string   // česky, např. „Samé stejné číslice“
	Personal     bool     // osobní číslo hráče (náhodný slot od serveru)
	Bonuses      []string // označení vrstev, např. „sekunda ×3“, „den ×2“
	Score        int
	PageURL      string // veřejná stránka hráče
	Pattern      string // klíč vzoru („repeating“, „personal“ …), podle něj se vybírá GIF
	GIFURL       string // doplní odesílač; prázdné = zpráva bez GIFu
}

// Discord odesílá zprávy na webhook na pozadí; zachycení kvůli němu nikdy nečeká.
type Discord struct {
	webhook string
	client  *http.Client
	log     *slog.Logger
	queue   chan Catch
	gifs    GIFFinder
}

// WithGIFs zapne GIFy ve zprávách; bez toho odcházejí jen texty.
func (d *Discord) WithGIFs(f GIFFinder) *Discord {
	d.gifs = f
	return d
}

// NewDiscord vytvoří odesílač. Adresa webhooku je tajemství: nikdy se nelogují.
func NewDiscord(webhookURL string, log *slog.Logger) *Discord {
	return &Discord{
		webhook: webhookURL,
		client:  &http.Client{Timeout: postTimeout},
		log:     log,
		queue:   make(chan Catch, queueSize),
	}
}

// ValidateWebhookURL ověří, že jde o HTTPS adresu webhooku Discordu.
func ValidateWebhookURL(raw string) error {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" {
		return errors.New("webhook URL must be https")
	}
	h := u.Hostname()
	if h != "discord.com" && h != "discordapp.com" && !strings.HasSuffix(h, ".discord.com") && !strings.HasSuffix(h, ".discordapp.com") {
		return errors.New("webhook URL host must be discord.com")
	}
	if !strings.HasPrefix(u.Path, "/api/webhooks/") {
		return errors.New("webhook URL path must start with /api/webhooks/")
	}
	return nil
}

// Notify zařadí zprávu k odeslání; nikdy neblokuje. Při plné frontě ji zahodí.
func (d *Discord) Notify(c Catch) {
	select {
	case d.queue <- c:
	default:
		d.log.Warn("discord queue full, dropping message")
	}
}

// Run odesílá zprávy z fronty, dokud se nezruší ctx. Selhání jen zaloguje, nezkouší znovu.
func (d *Discord) Run(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case c := <-d.queue:
			if d.gifs != nil {
				c.GIFURL = d.gifs.Find(ctx, c.Pattern)
			}
			if err := d.post(ctx, c); err != nil {
				d.log.Warn("discord notification failed", "err", err)
			}
		}
	}
}

func (d *Discord) post(ctx context.Context, c Catch) error {
	payload := map[string]any{
		"username": "Happytime",
		"content":  Message(c),
		// Přezdívka je od hráče: žádné @everyone ani zmínky rolí.
		"allowed_mentions": map[string]any{"parse": []string{}},
	}
	if c.GIFURL != "" {
		payload["embeds"] = []map[string]any{{
			"image":  map[string]string{"url": c.GIFURL},
			"footer": map[string]string{"text": GIPHYAttribution},
		}}
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, d.webhook, bytes.NewReader(body))
	if err != nil {
		return errors.New("bad webhook request")
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := d.client.Do(req)
	if err != nil {
		var ue *url.Error
		if errors.As(err, &ue) { // chyba klienta by jinak obsahovala celou adresu s tokenem
			return fmt.Errorf("post: %w", ue.Err)
		}
		return errors.New("post failed")
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return fmt.Errorf("discord returned %s", resp.Status)
	}
	return nil
}

var markdownEscaper = strings.NewReplacer(
	`\`, `\\`, "*", `\*`, "_", `\_`, "~", `\~`, "|", `\|`, ">", `\>`, "`", "\\`",
	"#", `\#`, "[", `\[`, "]", `\]`, "(", `\(`, ")", `\)`, "@", "@\u200b", "\n", " ",
)

// Message sestaví text zprávy. Bez rodu: „získává“ platí pro každého hráče.
func Message(c Catch) string {
	var b strings.Builder
	what, label := "Šťastná minuta", c.PatternLabel
	switch {
	case c.Personal:
		what, label = "Osobní číslo", ""
	case c.Pattern == "date":
		what, label = "Datová minuta", "" // vzor „Datum“ by jen opakoval nadpis
	}
	if len(c.Bonuses) > 0 {
		label = strings.Join(append([]string{label}, c.Bonuses...), ", ")
		label = strings.TrimPrefix(label, ", ")
	}
	if label != "" {
		label = " (" + label + ")"
	}
	minute := ""
	if c.Minute != "" { // u osobního čísla s ručně zadaným časem se minuta nezveřejňuje
		minute = " **" + c.Minute + "**"
	}
	fmt.Fprintf(&b, "🎉 %s%s%s: **%s** získává **%d b.**",
		what, minute, label, markdownEscaper.Replace(c.Nickname), c.Score)
	if c.PageURL != "" {
		b.WriteString("\n" + c.PageURL)
	}
	return b.String()
}
