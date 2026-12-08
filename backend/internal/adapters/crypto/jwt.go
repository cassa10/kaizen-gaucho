package crypto

import (
	"fmt"
	"time"

	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/identidad"
	"github.com/cassa10/kaizen-gaucho/backend/internal/ports/outbound"
	"github.com/golang-jwt/jwt/v5"
)

// accessTTL es la vida del access token (ADR-0004 §3).
const accessTTL = 15 * time.Minute

// TokenIssuer firma y verifica access JWT HS256 con la clave de KAIZEN_JWT_SIGNING_KEY.
type TokenIssuer struct {
	key []byte
}

func NewTokenIssuer(key []byte) TokenIssuer {
	return TokenIssuer{key: key}
}

type accessClaims struct {
	Role string `json:"role"`
	jwt.RegisteredClaims
}

func (t TokenIssuer) Issue(userID string, role identidad.Role, now time.Time) (string, time.Duration, error) {
	claims := accessClaims{
		Role: string(role),
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   userID,
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(accessTTL)),
		},
	}
	token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(t.key)
	if err != nil {
		return "", 0, fmt.Errorf("firmar access token: %w", err)
	}
	return token, accessTTL, nil
}

// Verify acepta solo HS256, exige exp y evalúa la vigencia contra now (el Clock inyectado), no contra la hora del proceso.
func (t TokenIssuer) Verify(token string, now time.Time) (outbound.AccessClaims, error) {
	var claims accessClaims
	_, err := jwt.ParseWithClaims(token, &claims,
		func(*jwt.Token) (any, error) { return t.key, nil },
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithExpirationRequired(),
		jwt.WithTimeFunc(func() time.Time { return now }),
	)
	if err != nil {
		return outbound.AccessClaims{}, fmt.Errorf("verificar access token: %w", err)
	}
	return outbound.AccessClaims{UserID: claims.Subject, Role: identidad.Role(claims.Role)}, nil
}
