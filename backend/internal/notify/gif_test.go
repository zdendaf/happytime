package notify

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func giphyServer(t *testing.T, status int, body string, gotQuery *string) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if gotQuery != nil {
			*gotQuery = r.URL.RawQuery
		}
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
}

func testGiphy(base string) *Giphy {
	g := NewGiphy("secret-key", quiet())
	g.base = base
	g.pick = func(int) int { return 0 }
	return g
}

const okBody = `{"data":[
 {"images":{"downsized":{"url":"https://evil.example.com/a.gif"},"original":{"url":"http://media.giphy.com/b.gif"}}},
 {"images":{"downsized":{"url":"https://media1.giphy.com/media/x/giphy.gif"}}},
 {"images":{"downsized":{"url":""},"original":{"url":"https://media2.giphy.com/media/y/giphy.gif"}}}]}`

func TestGiphyPicksValidResult(t *testing.T) {
	var q string
	ts := giphyServer(t, 200, okBody, &q)
	defer ts.Close()
	got := testGiphy(ts.URL).Find(context.Background(), "repeating")
	if got != "https://media1.giphy.com/media/x/giphy.gif" {
		t.Errorf("got %q (cizí a nezabezpečené adresy se musí přeskočit)", got)
	}
	for _, want := range []string{"api_key=secret-key", "rating=g", "q=make+a+wish"} {
		if !strings.Contains(q, want) {
			t.Errorf("query %q neobsahuje %q", q, want)
		}
	}
}

func TestGiphyFallsBack(t *testing.T) {
	cases := map[string]struct {
		status int
		body   string
	}{
		"http error":   {500, ``},
		"rate limit":   {429, `{}`},
		"bad json":     {200, `not json`},
		"empty":        {200, `{"data":[]}`},
		"only foreign": {200, `{"data":[{"images":{"downsized":{"url":"https://evil.example.com/a.gif"}}}]}`},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			ts := giphyServer(t, c.status, c.body, nil)
			defer ts.Close()
			got := testGiphy(ts.URL).Find(context.Background(), "twin")
			if got != fallbackGIFs["twin"][0] {
				t.Errorf("got %q, want fallback", got)
			}
		})
	}
}

func TestGiphyTimeoutFallsBack(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { time.Sleep(300 * time.Millisecond) }))
	defer ts.Close()
	g := testGiphy(ts.URL)
	g.client.Timeout = 50 * time.Millisecond
	if got := g.Find(context.Background(), "round"); got != fallbackGIFs["round"][0] {
		t.Errorf("got %q", got)
	}
}

func TestGiphyWithoutKeyUsesFallbackOnly(t *testing.T) {
	called := false
	ts := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { called = true }))
	defer ts.Close()
	g := NewGiphy("  ", quiet())
	g.base = ts.URL
	g.pick = func(int) int { return 0 }
	if got := g.Find(context.Background(), "personal"); got != fallbackGIFs["personal"][0] || called {
		t.Errorf("got %q, called=%v", got, called)
	}
}

func TestGiphyUnknownPatternHasNoGIF(t *testing.T) {
	g := NewGiphy("", quiet())
	if got := g.Find(context.Background(), "nope"); got != "" {
		t.Errorf("got %q", got)
	}
}

func TestEveryPatternHasQueriesAndValidFallbacks(t *testing.T) {
	for _, p := range []string{"repeating", "sequence", "palindrome", "pairs", "twin", "triple", "round", "personal", "date", "year"} {
		if len(gifQueries[p]) == 0 {
			t.Errorf("%s: žádná hledaná slova", p)
		}
		if len(fallbackGIFs[p]) == 0 {
			t.Errorf("%s: žádný záložní GIF", p)
		}
		for _, u := range fallbackGIFs[p] {
			if !validGIFURL(u) {
				t.Errorf("%s: nevalidní záložní URL %q", p, u)
			}
		}
	}
}

func TestSearchErrorDoesNotLeakAPIKey(t *testing.T) {
	g := testGiphy("http://127.0.0.1:1") // nikdo neposlouchá
	_, err := g.search(context.Background(), "pairs")
	if err == nil || strings.Contains(err.Error(), "secret-key") {
		t.Errorf("err = %v", err)
	}
}

type fakeFinder struct{ url string }

func (f fakeFinder) Find(context.Context, string) string { return f.url }

func TestPostsEmbedWithGIF(t *testing.T) {
	got := make(chan map[string]any, 1)
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var m map[string]any
		_ = json.NewDecoder(r.Body).Decode(&m)
		got <- m
		w.WriteHeader(204)
	}))
	defer ts.Close()

	d := NewDiscord(ts.URL, quiet()).WithGIFs(fakeFinder{"https://media.giphy.com/media/x/giphy.gif"})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go d.Run(ctx)
	d.Notify(Catch{Nickname: "Alice", Minute: "11:11", Pattern: "repeating", Score: 100})

	select {
	case m := <-got:
		embeds, _ := m["embeds"].([]any)
		if len(embeds) != 1 {
			t.Fatalf("embeds: %v", m["embeds"])
		}
		e := embeds[0].(map[string]any)
		if e["image"].(map[string]any)["url"] != "https://media.giphy.com/media/x/giphy.gif" {
			t.Errorf("image: %v", e["image"])
		}
		if e["footer"].(map[string]any)["text"] != GIPHYAttribution {
			t.Errorf("footer: %v", e["footer"])
		}
	case <-time.After(3 * time.Second):
		t.Fatal("no request")
	}
}

func TestPostsWithoutGIFHasNoEmbed(t *testing.T) {
	got := make(chan map[string]any, 1)
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var m map[string]any
		_ = json.NewDecoder(r.Body).Decode(&m)
		got <- m
		w.WriteHeader(204)
	}))
	defer ts.Close()

	d := NewDiscord(ts.URL, quiet()).WithGIFs(fakeFinder{""})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go d.Run(ctx)
	d.Notify(Catch{Nickname: "Alice", Minute: "11:11", Pattern: "nope", Score: 1})

	select {
	case m := <-got:
		if _, has := m["embeds"]; has {
			t.Errorf("embeds: %v", m["embeds"])
		}
	case <-time.After(3 * time.Second):
		t.Fatal("no request")
	}
}
