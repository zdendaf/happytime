package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	_ "time/tzdata" // IANA zóny hráčů; distroless image nemá systémová data zón

	"github.com/zdendaf/happytime/backend/internal/backdrop"
	apphttp "github.com/zdendaf/happytime/backend/internal/http"
	"github.com/zdendaf/happytime/backend/internal/notify"
	"github.com/zdendaf/happytime/backend/internal/store"
	"github.com/zdendaf/happytime/backend/internal/timesync"
)

type config struct {
	DBPath     string
	ListenAddr string
	PublicURL  string

	// Pozadí webu: BACKGROUND_URL=off ho vypne.
	// Discord webhook pro oznámení o zachycení; prázdný = nic se neposílá.
	DiscordWebhookURL string
	// Klíč Giphy API pro GIFy v oznámeních; prázdný = jen záložní GIFy.
	GiphyAPIKey string

	BackgroundURL      string
	BackgroundInterval time.Duration
}

func loadConfig() config {
	return config{
		DBPath:     env("DB_PATH", "data/happytime.db"),
		ListenAddr: env("LISTEN_ADDR", ":8080"),
		PublicURL:  env("PUBLIC_URL", "http://localhost:8080"),

		DiscordWebhookURL: strings.TrimSpace(os.Getenv("DISCORD_WEBHOOK_URL")),
		GiphyAPIKey:       strings.TrimSpace(os.Getenv("GIPHY_API_KEY")),

		BackgroundURL:      env("BACKGROUND_URL", backdrop.DefaultURL),
		BackgroundInterval: envDuration("BACKGROUND_INTERVAL", time.Hour),
	}
}

func env(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func envDuration(key string, def time.Duration) time.Duration {
	if d, err := time.ParseDuration(os.Getenv(key)); err == nil && d >= time.Minute {
		return d
	}
	return def
}

func main() {
	if len(os.Args) > 1 && os.Args[1] == "healthcheck" {
		os.Exit(healthcheck())
	}
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if err := run(log); err != nil {
		log.Error("fatal", "err", err)
		os.Exit(1)
	}
}

func run(log *slog.Logger) error {
	cfg := loadConfig()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	st, err := store.Open(ctx, cfg.DBPath)
	if err != nil {
		return fmt.Errorf("open store: %w", err)
	}
	defer st.Close()

	api := apphttp.NewServer(st, timesync.System{}, log, cfg.PublicURL)
	if cfg.BackgroundURL != "off" {
		bg := backdrop.New(filepath.Join(filepath.Dir(cfg.DBPath), "background.jpg"), cfg.BackgroundURL, cfg.BackgroundInterval, log)
		go bg.Run(ctx)
		api.WithBackdrop(bg)
	}

	if cfg.DiscordWebhookURL != "" {
		if err := notify.ValidateWebhookURL(cfg.DiscordWebhookURL); err != nil {
			log.Error("DISCORD_WEBHOOK_URL invalid, notifications disabled", "err", err)
		} else {
			dc := notify.NewDiscord(cfg.DiscordWebhookURL, log).WithGIFs(notify.NewGiphy(cfg.GiphyAPIKey, log))
			go dc.Run(ctx)
			api.WithNotifier(dc)
			log.Info("discord notifications enabled", "giphy_search", cfg.GiphyAPIKey != "")
		}
	}

	srv := &http.Server{
		Addr:              cfg.ListenAddr,
		Handler:           api.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		log.Info("listening", "addr", cfg.ListenAddr, "public_url", cfg.PublicURL)
		errCh <- srv.ListenAndServe()
	}()

	select {
	case err := <-errCh:
		if !errors.Is(err, http.ErrServerClosed) {
			return err
		}
		return nil
	case <-ctx.Done():
		log.Info("shutting down")
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return srv.Shutdown(shutdownCtx)
}

// healthcheck volá /healthz na lokálním portu; distroless image nemá curl.
func healthcheck() int {
	_, port, err := net.SplitHostPort(loadConfig().ListenAddr)
	if err != nil {
		return 1
	}
	c := http.Client{Timeout: 3 * time.Second}
	resp, err := c.Get("http://127.0.0.1:" + port + "/healthz")
	if err != nil {
		return 1
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return 1
	}
	return 0
}
