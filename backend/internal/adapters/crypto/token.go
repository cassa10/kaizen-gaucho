package crypto

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
)

// TokenHMAC calcula HMAC-SHA-256 con KAIZEN_TOKEN_HMAC_KEY: lo que se guarda como token_hash (ADR-0004 §5).
type TokenHMAC struct {
	key []byte
}

func NewTokenHMAC(key []byte) TokenHMAC {
	return TokenHMAC{key: key}
}

func (h TokenHMAC) Hash(token string) string {
	mac := hmac.New(sha256.New, h.key)
	_, _ = mac.Write([]byte(token)) // hash.Hash nunca devuelve error al escribir
	return hex.EncodeToString(mac.Sum(nil))
}

// RandomToken genera 256 bits de crypto/rand en base64url sin padding (ADR-0004 §5).
type RandomToken struct{}

func (RandomToken) New() (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("token aleatorio: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}
