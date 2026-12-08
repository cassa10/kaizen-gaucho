package identidad

import (
	"context"
	"fmt"

	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/identidad"
	"github.com/cassa10/kaizen-gaucho/backend/internal/ports/outbound"
)

// Admin es el caso de uso de `kaizen admin create` (RN-20, ADR-0004 §16). Solo lo usa el CLI.
type Admin struct {
	users  outbound.UserRepository
	hasher outbound.PasswordHasher
	ids    outbound.IDGenerator
}

func NewAdmin(users outbound.UserRepository, hasher outbound.PasswordHasher, ids outbound.IDGenerator) *Admin {
	return &Admin{users: users, hasher: hasher, ids: ids}
}

// CreateAdmin da de alta el único admin. Falla si ya existe uno. Devuelve el id de la cuenta creada.
func (a *Admin) CreateAdmin(ctx context.Context, rawEmail, rawDisplayName, password string) (string, error) {
	email, err := identidad.NormalizeEmail(rawEmail)
	if err != nil {
		return "", err
	}
	name, err := identidad.NormalizeDisplayName(rawDisplayName)
	if err != nil {
		return "", err
	}
	if err := identidad.ValidatePassword(password); err != nil {
		return "", err
	}
	exists, err := a.users.ExistsAdmin(ctx)
	if err != nil {
		return "", fmt.Errorf("consultar admin: %w", err)
	}
	if exists {
		return "", identidad.ErrAdminExists
	}
	hash, err := a.hasher.Hash(password)
	if err != nil {
		return "", fmt.Errorf("hashear contraseña: %w", err)
	}
	id, err := a.ids.New()
	if err != nil {
		return "", fmt.Errorf("generar id: %w", err)
	}
	err = a.users.Create(ctx, identidad.User{
		ID:           id,
		Email:        email,
		PasswordHash: hash,
		DisplayName:  name,
		Role:         identidad.RoleAdmin,
		Status:       identidad.StatusActive,
	})
	if err != nil {
		return "", fmt.Errorf("crear admin: %w", err)
	}
	return id, nil
}
