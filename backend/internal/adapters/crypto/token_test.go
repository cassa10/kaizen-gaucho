package crypto

import (
	"encoding/base64"
	"testing"
)

// Vector de RFC 4231 (caso 2), HMAC-SHA-256 con clave "Jefe".
func TestTokenHMACKnownVector(t *testing.T) {
	t.Parallel()
	h := NewTokenHMAC([]byte("Jefe"))
	const want = "5bdcc146bf60754e6a042426089575c75a003f089d2739839dec58b964ec3843"
	if got := h.Hash("what do ya want for nothing?"); got != want {
		t.Fatalf("Hash = %s, want %s", got, want)
	}
}

func TestTokenHMACDependsOnKey(t *testing.T) {
	t.Parallel()
	a := NewTokenHMAC([]byte("clave-a-de-prueba-xxxxxxxxxxxxxx"))
	b := NewTokenHMAC([]byte("clave-b-de-prueba-xxxxxxxxxxxxxx"))
	if a.Hash("tok") == b.Hash("tok") {
		t.Fatal("el hash debe depender de la clave HMAC (ADR-0004 §5)")
	}
}

func TestRandomTokenIs256Bits(t *testing.T) {
	t.Parallel()
	gen := RandomToken{}
	a, err := gen.New()
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	b, _ := gen.New()
	raw, err := base64.RawURLEncoding.DecodeString(a)
	if err != nil || len(raw) != 32 {
		t.Fatalf("token %q: %d bytes, err %v; want 32 bytes base64url sin padding", a, len(raw), err)
	}
	if a == b {
		t.Fatal("dos tokens iguales")
	}
}
