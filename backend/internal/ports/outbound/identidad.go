// Package outbound define los puertos que la app necesita de la infraestructura. Interfaces chicas, definidas por quien las consume.
package outbound

import (
	"context"
	"time"

	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/identidad"
)

type UserRepository interface {
	// FindByEmail es la excepción previa a auth: el email llega sin user_id. Devuelve identidad.ErrNotFound si no existe.
	FindByEmail(ctx context.Context, email string) (identidad.User, error)
	FindByID(ctx context.Context, id string) (identidad.User, error)
	// ExistsAdmin indica si ya hay un usuario con role admin (RN-20).
	ExistsAdmin(ctx context.Context) (bool, error)
	// Create devuelve identidad.ErrEmailTaken si el email ya existe.
	Create(ctx context.Context, user identidad.User) error
	UpdateLastLogin(ctx context.Context, userID string) error
	// UpdateTimezone guarda la zona IANA del usuario y devuelve la cuenta. Devuelve identidad.ErrNotFound si no existe.
	UpdateTimezone(ctx context.Context, userID, timezone string) (identidad.User, error)
}

type RefreshTokenRepository interface {
	Insert(ctx context.Context, token identidad.RefreshToken) error
	// FindByHash es la otra excepción previa a auth: el hash del cookie no trae user_id.
	FindByHash(ctx context.Context, tokenHash string) (identidad.RefreshToken, error)
	// FindActive devuelve el único token sin revocar de la familia, o identidad.ErrNotFound.
	FindActive(ctx context.Context, userID, familyID string) (identidad.RefreshToken, error)
	// Rotate inserta next y revoca oldID en una sola transacción. Si oldID ya estaba revocado devuelve identidad.ErrAlreadyRotated y no deja nada escrito. El sello de la revocación lo pone la base.
	Rotate(ctx context.Context, userID, oldID string, next identidad.RefreshToken) error
	// RevokeFamily revoca los tokens vigentes de la familia. Es idempotente. El sello de la revocación lo pone la base.
	RevokeFamily(ctx context.Context, userID, familyID string) error
}

type PasswordHasher interface {
	Hash(password string) (string, error)
	Verify(password, encoded string) (bool, error)
}

// AccessClaims son los claims del access token que la app necesita.
type AccessClaims struct {
	UserID string
	Role   identidad.Role
}

type AccessTokenIssuer interface {
	// Issue devuelve el JWT y su vida en segundos (ttl).
	Issue(userID string, role identidad.Role, now time.Time) (token string, ttl time.Duration, err error)
	Verify(token string, now time.Time) (AccessClaims, error)
}

// TokenHasher calcula el HMAC que se guarda en refresh_tokens.token_hash.
type TokenHasher interface {
	Hash(token string) string
}

// TokenGenerator genera refresh tokens opacos con entropía de 256 bits.
type TokenGenerator interface {
	New() (string, error)
}

type Clock interface {
	Now() time.Time
}

type IDGenerator interface {
	New() (string, error)
}
