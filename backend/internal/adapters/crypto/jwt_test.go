package crypto

import (
	"strings"
	"testing"
	"time"

	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/identidad"
	"github.com/golang-jwt/jwt/v5"
)

var (
	testNow = time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)
	signKey = []byte(strings.Repeat("s", 32))
)

func TestIssueAndVerify(t *testing.T) {
	t.Parallel()
	iss := NewTokenIssuer(signKey)
	token, ttl, err := iss.Issue("user-1", identidad.RoleAdmin, testNow)
	if err != nil {
		t.Fatalf("Issue: %v", err)
	}
	if ttl != 15*time.Minute {
		t.Fatalf("ttl = %s, want 15m (ADR-0004 §3)", ttl)
	}
	claims, err := iss.Verify(token, testNow.Add(time.Minute))
	if err != nil {
		t.Fatalf("Verify: %v", err)
	}
	if claims.UserID != "user-1" || claims.Role != identidad.RoleAdmin {
		t.Fatalf("claims = %+v", claims)
	}
}

func TestVerifyRejects(t *testing.T) {
	t.Parallel()
	iss := NewTokenIssuer(signKey)
	valid, _, _ := iss.Issue("user-1", identidad.RoleMember, testNow)

	noExp := mustSign(t, jwt.SigningMethodHS256, signKey, jwt.MapClaims{"sub": "user-1"})
	hs512 := mustSign(t, jwt.SigningMethodHS512, signKey, jwt.MapClaims{"sub": "user-1", "exp": testNow.Add(time.Hour).Unix()})
	none := mustSign(t, jwt.SigningMethodNone, jwt.UnsafeAllowNoneSignatureType, jwt.MapClaims{"sub": "user-1", "exp": testNow.Add(time.Hour).Unix()})
	otherKey := mustSign(t, jwt.SigningMethodHS256, []byte(strings.Repeat("o", 32)), jwt.MapClaims{"sub": "user-1", "exp": testNow.Add(time.Hour).Unix()})

	tests := []struct {
		name  string
		token string
		now   time.Time
	}{
		{name: "vencido", token: valid, now: testNow.Add(15*time.Minute + time.Second)},
		{name: "sin exp", token: noExp, now: testNow},
		{name: "HS512 no permitido", token: hs512, now: testNow},
		{name: "alg none", token: none, now: testNow},
		{name: "firma de otra clave", token: otherKey, now: testNow},
		{name: "token basura", token: "no.es.un.jwt", now: testNow},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if _, err := iss.Verify(tt.token, tt.now); err == nil {
				t.Fatal("Verify debía rechazar el token")
			}
		})
	}
}

func mustSign(t *testing.T, method jwt.SigningMethod, key any, claims jwt.Claims) string {
	t.Helper()
	s, err := jwt.NewWithClaims(method, claims).SignedString(key)
	if err != nil {
		t.Fatalf("sign: %v", err)
	}
	return s
}
