// Package token řeší tokeny správce (SPEC-admin.md §3.2): formát, generování, hash a ověření.
// Je oddělený od serveru, aby ho CLI mohlo použít bez databáze.
package token

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"regexp"
	"strings"
)

// Prefix mají všechny tokeny správce.
const Prefix = "htadm_"

// Role určuje, co token smí.
type Role string

const (
	Read  Role = "read"  // jen GET
	Write Role = "write" // vše z read + změny
)

// Allows říká, zda role smí operaci vyžadující roli need.
func (r Role) Allows(need Role) bool {
	return r == Write || (r == Read && need == Read)
}

// Token je záznam z ADMIN_TOKENS: jméno, role a SHA-256 tajného řetězce.
type Token struct {
	Name string
	Role Role
	Hash [sha256.Size]byte
}

var (
	nameRe = regexp.MustCompile(`^[a-z0-9_-]{1,32}$`)
	hashRe = regexp.MustCompile(`^[0-9a-f]{64}$`)
)

// ValidName povolí krátká jména z malých písmen, číslic, „-“ a „_“.
func ValidName(name string) bool { return nameRe.MatchString(name) }

// Parse čte ADMIN_TOKENS ve tvaru jmeno:role:sha256hex oddělené čárkou. Chyba nikdy neobsahuje hash.
func Parse(spec string) ([]Token, error) {
	if strings.TrimSpace(spec) == "" {
		return nil, errors.New("ADMIN_TOKENS is empty")
	}
	var out []Token
	seen := map[string]bool{}
	for i, part := range strings.Split(spec, ",") {
		fields := strings.Split(strings.TrimSpace(part), ":")
		if len(fields) != 3 {
			return nil, fmt.Errorf("ADMIN_TOKENS entry %d: expected name:role:sha256hex", i+1)
		}
		name, role, hash := fields[0], Role(fields[1]), fields[2]
		switch {
		case !ValidName(name):
			return nil, fmt.Errorf("ADMIN_TOKENS entry %d: invalid name", i+1)
		case role != Read && role != Write:
			return nil, fmt.Errorf("ADMIN_TOKENS entry %d: role must be read or write", i+1)
		case !hashRe.MatchString(hash):
			return nil, fmt.Errorf("ADMIN_TOKENS entry %d: hash must be 64 lowercase hex chars", i+1)
		case seen[name]:
			return nil, fmt.Errorf("ADMIN_TOKENS entry %d: duplicate name", i+1)
		}
		seen[name] = true
		t := Token{Name: name, Role: role}
		raw, _ := hex.DecodeString(hash)
		copy(t.Hash[:], raw)
		out = append(out, t)
	}
	return out, nil
}

// New vytvoří nový tajný token: „htadm_“ + 32 náhodných bajtů v base64url.
func New() (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("random: %w", err)
	}
	return Prefix + base64.RawURLEncoding.EncodeToString(buf), nil
}

// Hash vrací hex SHA-256 tajného řetězce.
func Hash(secret string) string {
	sum := sha256.Sum256([]byte(secret))
	return hex.EncodeToString(sum[:])
}

// Entry vrací záznam pro ADMIN_TOKENS (jmeno:role:hash).
func Entry(name string, role Role, secret string) string {
	return name + ":" + string(role) + ":" + Hash(secret)
}

// Match najde token podle tajného řetězce; porovnává v konstantním čase a projde všechny záznamy.
func Match(tokens []Token, secret string) (Token, bool) {
	sum := sha256.Sum256([]byte(secret))
	var found Token
	ok := 0
	for _, t := range tokens {
		if subtle.ConstantTimeCompare(sum[:], t.Hash[:]) == 1 {
			found = t
			ok = 1
		}
	}
	return found, ok == 1
}
