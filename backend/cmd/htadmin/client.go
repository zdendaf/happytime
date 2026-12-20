package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"

	"github.com/zdendaf/happytime/backend/internal/adminapi"
)

// conn je spojení s admin API. Token se nikdy nevypisuje (viz redact).
type conn struct {
	base  string
	token string
	c     *cli
}

// connect načte adresu a token z prostředí (nebo ze souboru tokenu).
func (c *cli) connect(tokenFile string) (*conn, error) {
	token := ""
	if tokenFile != "" {
		raw, err := os.ReadFile(tokenFile)
		if err != nil {
			return nil, usageErr("token-file nelze přečíst")
		}
		token = strings.TrimSpace(string(raw))
	} else {
		token = strings.TrimSpace(c.getenv("HT_ADMIN_TOKEN"))
	}
	if token == "" {
		return nil, usageErr("chybí token: nastav HT_ADMIN_TOKEN nebo použij --token-file")
	}
	base := trimURL(c.getenv("HT_ADMIN_URL"))
	if base == "" {
		base = defaultURL
	}
	return &conn{base: base, token: token, c: c}, nil
}

// redact odstraní token ze zprávy (pro případ, že by ho server nebo knihovna zopakovaly).
func (k *conn) redact(s string) string { return strings.ReplaceAll(s, k.token, "***") }

// do zavolá API; in je tělo (nebo nil), out přijímá odpověď (nebo nil). Chyby mají výstupní kód:
// 404 = 3, 400 = 2, 401/403/409/429 = 4, ostatní stavy 1, nedostupný server 5.
func (k *conn) do(ctx context.Context, method, path string, in, out any) error {
	var body io.Reader
	if in != nil {
		raw, err := json.Marshal(in)
		if err != nil {
			return err
		}
		body = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, k.base+path, body)
	if err != nil {
		return usageErr("neplatná adresa HT_ADMIN_URL")
	}
	req.Header.Set("Authorization", "Bearer "+k.token)
	if in != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := k.c.http.Do(req)
	if err != nil {
		var msg string
		if errors.Is(err, context.Canceled) {
			msg = "přerušeno"
		} else {
			msg = "server nedostupný (" + k.base + ")"
		}
		return &exitErr{exitUnreachable, msg}
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		if out != nil && len(raw) > 0 {
			if err := json.Unmarshal(raw, out); err != nil {
				return fmt.Errorf("neplatná odpověď serveru")
			}
		}
		return nil
	}
	var e adminapi.Error
	_ = json.Unmarshal(raw, &e)
	msg := fmt.Sprintf("server odpověděl %d", resp.StatusCode)
	if e.Code != "" {
		msg = fmt.Sprintf("server odmítl požadavek: %s (%s, HTTP %d)", k.redact(e.Message), e.Code, resp.StatusCode)
	}
	code := exitError
	switch resp.StatusCode {
	case http.StatusNotFound:
		code = exitNotFound
	case http.StatusBadRequest:
		code = exitUsage
	case http.StatusUnauthorized, http.StatusForbidden, http.StatusConflict, http.StatusTooManyRequests:
		code = exitRefused
	}
	return &exitErr{code, msg}
}
