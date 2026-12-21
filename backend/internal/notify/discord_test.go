package notify

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestMessage(t *testing.T) {
	got := Message(Catch{Nickname: "Al_ice *@everyone*", Minute: "11:11", PatternLabel: "Samé stejné číslice", Score: 100, PageURL: "https://x.test/p/abc"})
	want := "🎉 Šťastná minuta **11:11** (Samé stejné číslice): **Al\\_ice \\*@\u200beveryone\\*** získává **100 b.**\nhttps://x.test/p/abc"
	if got != want {
		t.Fatalf("got %q\nwant %q", got, want)
	}
}

func TestMessageLayers(t *testing.T) {
	got := Message(Catch{Nickname: "Eva", Minute: "11:11", PatternLabel: "Samé stejné číslice", Bonuses: []string{"sekunda ×3", "den ×2"}, Score: 600})
	if want := "🎉 Šťastná minuta **11:11** (Samé stejné číslice, sekunda ×3, den ×2): **Eva** získává **600 b.**"; got != want {
		t.Fatalf("got %q\nwant %q", got, want)
	}
	got = Message(Catch{Nickname: "Eva", Minute: "07:42", Personal: true, Bonuses: []string{"osobní ×1,8"}, Score: 54})
	if want := "🎉 Osobní číslo **07:42** (osobní ×1,8): **Eva** získává **54 b.**"; got != want {
		t.Fatalf("got %q\nwant %q", got, want)
	}
	got = Message(Catch{Nickname: "Eva", Minute: "07:42", Personal: true, Score: 30})
	if want := "🎉 Osobní číslo **07:42**: **Eva** získává **30 b.**"; got != want {
		t.Fatalf("got %q\nwant %q", got, want)
	}
}

func TestMessageCustomSlotHidesMinute(t *testing.T) {
	got := Message(Catch{Nickname: "Eva", Personal: true, Bonuses: []string{"osobní ×1,8"}, Score: 54})
	if want := "🎉 Osobní číslo (osobní ×1,8): **Eva** získává **54 b.**"; got != want {
		t.Fatalf("got %q\nwant %q", got, want)
	}
}

func TestMessageDatePattern(t *testing.T) {
	got := Message(Catch{Nickname: "Eva", Minute: "15:03", PatternLabel: "Datum", Bonuses: []string{"den ×2"}, Score: 60, Pattern: "date"})
	if want := "🎉 Datová minuta **15:03** (den ×2): **Eva** získává **60 b.**"; got != want {
		t.Fatalf("got %q\nwant %q", got, want)
	}
}

func TestValidateWebhookURL(t *testing.T) {
	ok := []string{
		"https://discord.com/api/webhooks/1/abc",
		"https://canary.discord.com/api/webhooks/1/abc",
		"https://discordapp.com/api/webhooks/1/abc",
	}
	bad := []string{
		"", "http://discord.com/api/webhooks/1/abc", "https://evil.example/api/webhooks/1/abc",
		"https://discord.com.evil.example/api/webhooks/1/abc", "https://discord.com/other", "not a url",
	}
	for _, u := range ok {
		if err := ValidateWebhookURL(u); err != nil {
			t.Errorf("%s: %v", u, err)
		}
	}
	for _, u := range bad {
		if err := ValidateWebhookURL(u); err == nil {
			t.Errorf("%q should be rejected", u)
		}
	}
}

func quiet() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

func TestPostsToWebhook(t *testing.T) {
	got := make(chan map[string]any, 1)
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var m map[string]any
		_ = json.NewDecoder(r.Body).Decode(&m)
		got <- m
		w.WriteHeader(204)
	}))
	defer ts.Close()

	d := NewDiscord(ts.URL, quiet())
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go d.Run(ctx)
	d.Notify(Catch{Nickname: "Alice", Minute: "11:11", PatternLabel: "Samé stejné číslice", Score: 100})

	select {
	case m := <-got:
		if !strings.Contains(m["content"].(string), "**Alice**") {
			t.Errorf("content: %v", m["content"])
		}
		am := m["allowed_mentions"].(map[string]any)
		if p, _ := am["parse"].([]any); len(p) != 0 {
			t.Errorf("allowed_mentions: %v", am)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("no request")
	}
}

func TestFailureDoesNotLeakWebhookURL(t *testing.T) {
	d := NewDiscord("http://127.0.0.1:1/api/webhooks/1/SECRETTOKEN", quiet())
	err := d.post(context.Background(), Catch{Nickname: "A", Minute: "11:11"})
	if err == nil || strings.Contains(err.Error(), "SECRETTOKEN") {
		t.Fatalf("err = %v", err)
	}
}

func TestHTTPErrorIsReported(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(429) }))
	defer ts.Close()
	if err := NewDiscord(ts.URL, quiet()).post(context.Background(), Catch{}); err == nil {
		t.Fatal("expected error on 429")
	}
}

func TestNotifyNeverBlocks(t *testing.T) {
	d := NewDiscord("http://127.0.0.1:1/x", quiet()) // worker neběží, fronta se zaplní
	done := make(chan struct{})
	go func() {
		for i := 0; i < queueSize*3; i++ {
			d.Notify(Catch{})
		}
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("Notify blocked")
	}
}

func TestPartyMessage(t *testing.T) {
	tests := []struct {
		name string
		p    Party
		want string
	}{
		{"dva členové ×1,5", Party{Nicknames: []string{"Zdenda F.", "Pepa"}, Minute: "11:11", Multiplier: 1.5}, "🤝 Parta **Zdenda F.** a **Pepa** chytili **11:11** společně (×1,5)"},
		{"tři členové ×2", Party{Nicknames: []string{"Zdenda F.", "Pepa", "Lenka"}, Minute: "11:11", Multiplier: 2}, "🤝 Parta **Zdenda F.**, **Pepa** a **Lenka** chytili **11:11** společně (×2)"},
		{"strop ×3", Party{Nicknames: []string{"A", "B", "C", "D", "E", "F"}, Minute: "21:12", Multiplier: 3}, "🤝 Parta **A**, **B**, **C**, **D**, **E** a **F** chytili **21:12** společně (×3)"},
		{"přezdívky se escapují a nepingují", Party{Nicknames: []string{"@everyone", "a_b*"}, Minute: "11:11", Multiplier: 1.5}, "🤝 Parta **@\u200beveryone** a **a\\_b\\*** chytili **11:11** společně (×1,5)"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := PartyMessage(tc.p); got != tc.want {
				t.Fatalf("got %q\nwant %q", got, tc.want)
			}
		})
	}
}

func TestPartyMessageIsPostedAsPlainTextWithoutMentions(t *testing.T) {
	got := make(chan map[string]any, 1)
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var m map[string]any
		_ = json.NewDecoder(r.Body).Decode(&m)
		got <- m
		w.WriteHeader(204)
	}))
	defer ts.Close()

	d := NewDiscord(ts.URL, quiet()).WithGIFs(fakeGIFs{})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go d.Run(ctx)
	d.NotifyParty(Party{Nicknames: []string{"Alice", "Bob"}, Minute: "11:11", Multiplier: 1.5})

	select {
	case m := <-got:
		if !strings.Contains(m["content"].(string), "Parta **Alice** a **Bob**") {
			t.Errorf("content: %v", m["content"])
		}
		if _, hasEmbeds := m["embeds"]; hasEmbeds {
			t.Errorf("zpráva o partě je bez GIFu: %v", m["embeds"])
		}
		am := m["allowed_mentions"].(map[string]any)
		if p, _ := am["parse"].([]any); len(p) != 0 {
			t.Errorf("allowed_mentions: %v", am)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("no request")
	}
}

// fakeGIFs by vrátil GIF vždy; zpráva o partě ho nesmí použít.
type fakeGIFs struct{}

func (fakeGIFs) Find(context.Context, string) string { return "https://media.example/x.gif" }

func TestNotifyPartyNeverBlocks(t *testing.T) {
	d := NewDiscord("http://127.0.0.1:1/x", quiet())
	done := make(chan struct{})
	go func() {
		for i := 0; i < queueSize*3; i++ {
			d.NotifyParty(Party{})
		}
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("NotifyParty blocked")
	}
}
