// Package identidad tiene los casos de uso de cuentas y sesiones (ADR-0004). Depende solo de domain y ports.
package identidad

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/identidad"
	"github.com/cassa10/kaizen-gaucho/backend/internal/ports/inbound"
	"github.com/cassa10/kaizen-gaucho/backend/internal/ports/outbound"
)

// decoyPassword solo iguala el tiempo de respuesta con un usuario existente (ADR-0004 §13). Nunca es una contraseña real.
const decoyPassword = "señuelo-sin-uso"

// Service implementa inbound.Identity.
type Service struct {
	users     outbound.UserRepository
	tokens    outbound.RefreshTokenRepository
	hasher    outbound.PasswordHasher
	issuer    outbound.AccessTokenIssuer
	tokenHash outbound.TokenHasher
	gen       outbound.TokenGenerator
	ids       outbound.IDGenerator
	clock     outbound.Clock
	decoy     string
}

var _ inbound.Identity = (*Service)(nil)

func NewService(
	users outbound.UserRepository,
	tokens outbound.RefreshTokenRepository,
	hasher outbound.PasswordHasher,
	issuer outbound.AccessTokenIssuer,
	tokenHash outbound.TokenHasher,
	gen outbound.TokenGenerator,
	ids outbound.IDGenerator,
	clock outbound.Clock,
) (*Service, error) {
	decoy, err := hasher.Hash(decoyPassword)
	if err != nil {
		return nil, fmt.Errorf("hash señuelo: %w", err)
	}
	return &Service{
		users: users, tokens: tokens, hasher: hasher, issuer: issuer,
		tokenHash: tokenHash, gen: gen, ids: ids, clock: clock, decoy: decoy,
	}, nil
}

func (s *Service) Login(ctx context.Context, rawEmail, password, userAgent string) (inbound.Session, error) {
	email, err := identidad.NormalizeEmail(rawEmail)
	if err != nil {
		return inbound.Session{}, err
	}
	now := s.clock.Now()

	user, err := s.users.FindByEmail(ctx, email)
	if errors.Is(err, identidad.ErrNotFound) {
		if _, err := s.hasher.Verify(password, s.decoy); err != nil {
			return inbound.Session{}, fmt.Errorf("verificar señuelo: %w", err)
		}
		return inbound.Session{}, identidad.ErrInvalidCredentials
	}
	if err != nil {
		return inbound.Session{}, fmt.Errorf("buscar usuario: %w", err)
	}

	ok, err := s.hasher.Verify(password, user.PasswordHash)
	if err != nil {
		return inbound.Session{}, fmt.Errorf("verificar contraseña: %w", err)
	}
	// Cuenta disabled responde igual que contraseña incorrecta (ADR-0004 §13).
	if !ok || user.Status != identidad.StatusActive {
		return inbound.Session{}, identidad.ErrInvalidCredentials
	}

	if err := s.users.UpdateLastLogin(ctx, user.ID, now); err != nil {
		return inbound.Session{}, fmt.Errorf("registrar último login: %w", err)
	}
	familyID, err := s.ids.New()
	if err != nil {
		return inbound.Session{}, fmt.Errorf("generar familia: %w", err)
	}
	raw, row, err := s.newRefresh(user.ID, familyID, now.Add(identidad.FamilyLifetime), userAgent)
	if err != nil {
		return inbound.Session{}, err
	}
	if err := s.tokens.Insert(ctx, row); err != nil {
		return inbound.Session{}, fmt.Errorf("insertar refresh: %w", err)
	}
	return s.session(user, raw, row.ExpiresAt, now)
}

// Refresh rota el token: la fila vieja queda revocada y la nueva entra en la misma familia y con el mismo vencimiento (ADR-0004 §6 a §9).
func (s *Service) Refresh(ctx context.Context, rawToken, userAgent string) (inbound.Session, error) {
	now := s.clock.Now()
	cur, err := s.tokens.FindByHash(ctx, s.tokenHash.Hash(rawToken))
	if errors.Is(err, identidad.ErrNotFound) {
		return inbound.Session{}, identidad.ErrInvalidRefresh
	}
	if err != nil {
		return inbound.Session{}, fmt.Errorf("buscar refresh: %w", err)
	}
	// Reuso: un token ya revocado revoca la familia entera (ADR-0004 §7).
	if cur.Revoked() {
		return inbound.Session{}, s.revokeAndReject(ctx, cur, now)
	}
	if cur.Expired(now) {
		return inbound.Session{}, identidad.ErrInvalidRefresh
	}

	user, err := s.users.FindByID(ctx, cur.UserID)
	if errors.Is(err, identidad.ErrNotFound) {
		return inbound.Session{}, identidad.ErrInvalidRefresh
	}
	if err != nil {
		return inbound.Session{}, fmt.Errorf("buscar usuario: %w", err)
	}
	if user.Status != identidad.StatusActive {
		return inbound.Session{}, s.revokeAndReject(ctx, cur, now)
	}

	raw, next, err := s.newRefresh(cur.UserID, cur.FamilyID, cur.ExpiresAt, userAgent)
	if err != nil {
		return inbound.Session{}, err
	}
	err = s.tokens.Rotate(ctx, cur.UserID, cur.ID, next, now)
	// Dos pedidos rotaron el mismo token a la vez: el que perdió cuenta como reuso (ADR-0004 §6).
	if errors.Is(err, identidad.ErrAlreadyRotated) {
		return inbound.Session{}, s.revokeAndReject(ctx, cur, now)
	}
	if err != nil {
		return inbound.Session{}, fmt.Errorf("rotar refresh: %w", err)
	}
	return s.session(user, raw, cur.ExpiresAt, now)
}

// Logout es idempotente: sin token o con token desconocido no hace nada y no es error.
func (s *Service) Logout(ctx context.Context, rawToken string) error {
	cur, err := s.tokens.FindByHash(ctx, s.tokenHash.Hash(rawToken))
	if errors.Is(err, identidad.ErrNotFound) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("buscar refresh: %w", err)
	}
	if err := s.tokens.RevokeFamily(ctx, cur.UserID, cur.FamilyID, s.clock.Now()); err != nil {
		return fmt.Errorf("revocar familia: %w", err)
	}
	return nil
}

func (s *Service) Me(ctx context.Context, userID string) (identidad.User, error) {
	return s.users.FindByID(ctx, userID)
}

// UpdateTimezone guarda la zona del usuario. Una zona que no es IANA no llega a la base: responde identidad.ErrInvalidTimezone.
func (s *Service) UpdateTimezone(ctx context.Context, userID, rawTimezone string) (identidad.User, error) {
	tz, err := identidad.NormalizeTimezone(rawTimezone)
	if err != nil {
		return identidad.User{}, err
	}
	return s.users.UpdateTimezone(ctx, userID, tz)
}

// newRefresh arma el refresh nuevo: el token en claro va a la cookie y solo su HMAC llega a la base.
func (s *Service) newRefresh(userID, familyID string, expiresAt time.Time, userAgent string) (string, identidad.RefreshToken, error) {
	raw, err := s.gen.New()
	if err != nil {
		return "", identidad.RefreshToken{}, fmt.Errorf("generar refresh: %w", err)
	}
	id, err := s.ids.New()
	if err != nil {
		return "", identidad.RefreshToken{}, fmt.Errorf("generar id de refresh: %w", err)
	}
	return raw, identidad.RefreshToken{
		ID:        id,
		UserID:    userID,
		FamilyID:  familyID,
		TokenHash: s.tokenHash.Hash(raw),
		ExpiresAt: expiresAt,
		UserAgent: identidad.TruncateUserAgent(userAgent),
	}, nil
}

func (s *Service) session(user identidad.User, rawRefresh string, familyExpiresAt, now time.Time) (inbound.Session, error) {
	token, ttl, err := s.issuer.Issue(user.ID, user.Role, now)
	if err != nil {
		return inbound.Session{}, fmt.Errorf("emitir access token: %w", err)
	}
	return inbound.Session{
		AccessToken:     token,
		ExpiresIn:       ttl,
		RefreshToken:    rawRefresh,
		FamilyExpiresAt: familyExpiresAt,
	}, nil
}

func (s *Service) revokeAndReject(ctx context.Context, cur identidad.RefreshToken, now time.Time) error {
	if err := s.tokens.RevokeFamily(ctx, cur.UserID, cur.FamilyID, now); err != nil {
		return fmt.Errorf("revocar familia: %w", err)
	}
	return identidad.ErrInvalidRefresh
}
