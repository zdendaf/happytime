package http

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/zdendaf/happytime/backend/internal/api"
	"github.com/zdendaf/happytime/backend/internal/store"
)

var (
	deviceHashRe = regexp.MustCompile(`^[0-9a-f]{64}$`)
	linkCodeRe   = regexp.MustCompile(`^[0-9]{6}$`)
)

const (
	nicknameMin = 2
	nicknameMax = 24
	tzMin       = -720
	tzMax       = 840

	tzChangeMinInterval = 24 * time.Hour
)

func (s *Server) RegisterPlayer(ctx context.Context, req api.RegisterPlayerRequestObject) (api.RegisterPlayerResponseObject, error) {
	if req.Body == nil {
		return invalid("missing body"), nil
	}
	b := req.Body
	nickname := strings.TrimSpace(b.Nickname)
	switch {
	case !deviceHashRe.MatchString(b.DeviceHash):
		return invalid("deviceHash must be 64 lowercase hex chars"), nil
	case !validNickname(nickname):
		return invalid(fmt.Sprintf("nickname must be %d-%d printable characters", nicknameMin, nicknameMax)), nil
	case b.TzOffset < tzMin || b.TzOffset > tzMax:
		return invalid("tzOffset out of range"), nil
	}
	tzName := ""
	if b.TimeZone != nil {
		tzName = *b.TimeZone
		if !validTimeZone(tzName) {
			return invalid("unknown timeZone"), nil
		}
	}

	if blocked, err := s.store.IsDeviceBlocked(ctx, b.DeviceHash); err != nil {
		return nil, err
	} else if blocked {
		return api.RegisterPlayer403JSONResponse{Code: api.Blocked, Message: "this device is blocked"}, nil
	}

	token, err := randomString(32) // 256 bitů
	if err != nil {
		return nil, err
	}
	shareID, err := randomString(12)
	if err != nil {
		return nil, err
	}

	id, err := s.store.CreatePlayer(ctx, store.NewPlayer{
		DeviceHash: b.DeviceHash,
		TokenHash:  HashToken(token),
		Nickname:   nickname,
		ShareID:    shareID,
		TzOffset:   b.TzOffset,
		TzName:     tzName,
		CreatedAt:  s.clock.Now().UnixMilli(),
	})
	if errors.Is(err, store.ErrDeviceRegistered) {
		return api.RegisterPlayer409JSONResponse{Code: api.DeviceRegistered, Message: "device already registered"}, nil
	}
	if err != nil {
		return nil, err
	}
	// Osobní čísla nového hráče; selhání nevadí, vylosují se líně při prvním použití.
	if _, err := s.store.EnsureSlots(ctx, id, s.clock.Now().UnixMilli(), s.draw); err != nil {
		s.log.Warn("slot draw at registration failed", "err", err)
	}
	return api.RegisterPlayer201JSONResponse{PlayerId: id, Token: token, ShareId: shareID}, nil
}

// SetPlayerTimeZone uloží IANA zónu hráče; jiná zóna je povolena nejvýše jednou za 24 h.
func (s *Server) SetPlayerTimeZone(ctx context.Context, req api.SetPlayerTimeZoneRequestObject) (api.SetPlayerTimeZoneResponseObject, error) {
	player, ok := playerFrom(ctx)
	if !ok {
		return api.SetPlayerTimeZone401JSONResponse{Code: api.Unauthorized, Message: "missing or invalid token"}, nil
	}
	if req.Body == nil || !validTimeZone(req.Body.TimeZone) {
		return api.SetPlayerTimeZone400JSONResponse{ErrorJSONResponse: api.ErrorJSONResponse{
			Code: api.InvalidRequest, Message: "unknown timeZone",
		}}, nil
	}
	err := s.store.SetTimeZone(ctx, player.ID, req.Body.TimeZone, s.clock.Now().UnixMilli(), tzChangeMinInterval)
	if errors.Is(err, store.ErrTimeZoneChangedRecently) {
		return api.SetPlayerTimeZone429JSONResponse{Code: api.RateLimited, Message: "time zone can be changed once per 24 hours"}, nil
	}
	if err != nil {
		return nil, err
	}
	return api.SetPlayerTimeZone204Response{}, nil
}

// validTimeZone povolí jen skutečné IANA názvy (ne "Local", ne prázdné).
func validTimeZone(name string) bool {
	if name == "" || name == "Local" || len(name) > 64 {
		return false
	}
	_, err := time.LoadLocation(name)
	return err == nil
}

func invalid(msg string) api.RegisterPlayerResponseObject {
	return api.RegisterPlayer400JSONResponse{ErrorJSONResponse: api.ErrorJSONResponse{Code: api.InvalidRequest, Message: msg}}
}

func validNickname(n string) bool {
	if c := utf8.RuneCountInString(n); c < nicknameMin || c > nicknameMax {
		return false
	}
	for _, r := range n {
		if !unicode.IsPrint(r) { // řídicí a neviditelné znaky
			return false
		}
	}
	return true
}

// randomString vrací n náhodných bajtů v base64url (bez paddingu).
func randomString(n int) (string, error) {
	buf := make([]byte, n)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("random: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}

// HashToken vrací hex SHA-256 tokenu; v DB je uložen jen tento hash.
func HashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}
