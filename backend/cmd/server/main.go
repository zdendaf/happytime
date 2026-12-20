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

	"github.com/zdendaf/happytime/backend/internal/admin"
	"github.com/zdendaf/happytime/backend/internal/admin/token"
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

	// Admin API (SPEC-admin.md): prázdná ADMIN_ADDR = vypnuto. ADMIN_TOKENS jsou záznamy
	// jmeno:role:sha256hex oddělené čárkou.
	AdminAddr   string
	AdminTokens string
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

		AdminAddr:   strings.TrimSpace(os.Getenv("ADMIN_ADDR")),
		AdminTokens: strings.TrimSpace(os.Getenv("ADMIN_TOKENS")),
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

	// Blokace IP se načtou před startem; dál je obnovuje údržba (60 s) a admin API po každé změně.
	if err := api.RefreshBlocklist(ctx); err != nil {
		return fmt.Errorf("load ip blocks: %w", err)
	}
	go api.RunMaintenance(ctx)
	adminSrv := startAdmin(ctx, cfg, st, api, log)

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
	if adminSrv != nil {
		if err := adminSrv.Shutdown(shutdownCtx); err != nil {
			log.Error("admin shutdown failed", "err", err)
		}
	}
	return srv.Shutdown(shutdownCtx)
}

// startAdmin spustí admin API na vlastním portu. Vypnuté (prázdná ADMIN_ADDR), s neplatným
// ADMIN_TOKENS nebo při chybě naslouchání vrací nil a jen zaloguje; hlavní server běží dál.
func startAdmin(ctx context.Context, cfg config, st *store.Store, pub *apphttp.Server, log *slog.Logger) *http.Server {
	if cfg.AdminAddr == "" {
		return nil
	}
	tokens, err := token.Parse(cfg.AdminTokens)
	if err != nil {
		log.Error("ADMIN_TOKENS invalid, admin API not started", "err", err)
		return nil
	}
	adm := admin.NewServer(st, timesync.System{}, log, tokens).OnIPBlocksChanged(func() {
		if err := pub.RefreshBlocklist(ctx); err != nil {
			log.Error("blocklist refresh failed", "err", err)
		}
	})
	ln, err := net.Listen("tcp", cfg.AdminAddr)
	if err != nil {
		log.Error("admin listen failed, admin API not started", "addr", cfg.AdminAddr, "err", err)
		return nil
	}
	srv := &http.Server{Handler: adm.Handler(), ReadHeaderTimeout: 5 * time.Second}
	go func() {
		log.Info("admin API listening", "addr", cfg.AdminAddr, "tokens", len(tokens))
		if err := srv.Serve(ln); !errors.Is(err, http.ErrServerClosed) {
			log.Error("admin server stopped", "err", err)
		}
	}()
	return srv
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
