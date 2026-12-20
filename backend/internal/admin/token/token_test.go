package token

import (
	"strings"
	"testing"
)

func TestParse(t *testing.T) {
	secret, err := New()
	if err != nil || !strings.HasPrefix(secret, Prefix) || len(secret) != len(Prefix)+43 {
		t.Fatalf("token: %q %v", secret, err)
	}
	other, _ := New()
	if secret == other {
		t.Fatal("tokeny musí být různé")
	}
	tokens, err := Parse(Entry("zdenek", Write, secret) + " , " + Entry("agent", Read, other))
	if err != nil || len(tokens) != 2 || tokens[0].Name != "zdenek" || tokens[1].Role != Read {
		t.Fatalf("parse: %+v %v", tokens, err)
	}
	if tok, ok := Match(tokens, other); !ok || tok.Name != "agent" {
		t.Fatalf("match: %+v %v", tok, ok)
	}
	for _, bad := range []string{"htadm_x", Prefix + "x", ""} {
		if _, ok := Match(tokens, bad); ok {
			t.Errorf("%q nemá projít", bad)
		}
	}
	// hash tajného řetězce není tajný řetězec
	if _, ok := Match(tokens, Hash(secret)); ok {
		t.Error("hash nesmí fungovat jako token")
	}
}

func TestParseRejectsInvalid(t *testing.T) {
	h := strings.Repeat("a", 64)
	for _, bad := range []string{
		"", "  ", "zdenek", "zdenek:write", "zdenek:admin:" + h, "Zdenek:write:" + h, "zdenek:write:" + h[:63],
		"zdenek:write:" + strings.ToUpper(h), "a:read:" + h + ",a:write:" + h, "zdenek:write:" + h + ",",
	} {
		if _, err := Parse(bad); err == nil {
			t.Errorf("%q má být odmítnuto", bad)
		} else if strings.Contains(err.Error(), h) {
			t.Errorf("chyba obsahuje hash: %v", err)
		}
	}
	if !Write.Allows(Read) || !Write.Allows(Write) || !Read.Allows(Read) || Read.Allows(Write) {
		t.Error("matice rolí")
	}
}
