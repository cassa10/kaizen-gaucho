// Package inbound define los casos de uso que expone la app a los adapters de entrada.
package inbound

import (
	"context"
	"time"

	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/identidad"
)

// Session es el resultado de login y refresh: el access token para el cuerpo y el refresh para la cookie.
type Session struct {
	AccessToken     string
	ExpiresIn       time.Duration
	RefreshToken    string
	FamilyExpiresAt time.Time
}

type Identity interface {
	Login(ctx context.Context, email, password, userAgent string) (Session, error)
	Refresh(ctx context.Context, rawRefreshToken, userAgent string) (Session, error)
	Logout(ctx context.Context, rawRefreshToken string) error
	Me(ctx context.Context, userID string) (identidad.User, error)
	// UpdateTimezone valida y guarda la zona del usuario (RN-34) y devuelve la cuenta. Una zona que no es IANA responde identidad.ErrInvalidTimezone.
	UpdateTimezone(ctx context.Context, userID, timezone string) (identidad.User, error)
}
