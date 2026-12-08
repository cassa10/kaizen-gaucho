// Package identidad tiene las reglas de cuentas y sesiones (ADR-0004). Sin imports de infraestructura.
package identidad

import (
	"strings"
	"time"
	"unicode/utf8"
)

type Role string

const (
	RoleAdmin  Role = "admin"
	RoleMember Role = "member"
)

type Status string

const (
	StatusActive   Status = "active"
	StatusDisabled Status = "disabled"
)

// User es la cuenta. El ID lo genera la app (UUIDv7) y llega como texto.
type User struct {
	ID           string
	Email        string
	PasswordHash string
	DisplayName  string
	Role         Role
	Status       Status
	Timezone     string
	LastLoginAt  *time.Time
}

// maxDisplayNameRunes es el largo máximo del nombre visible, en puntos de código (el dominio valida el largo).
const maxDisplayNameRunes = 100

// NormalizeDisplayName quita los espacios de los extremos, rechaza el nombre vacío y el de más de 100 puntos de código.
func NormalizeDisplayName(raw string) (string, error) {
	name := strings.TrimSpace(raw)
	if name == "" {
		return "", ErrInvalidDisplayName
	}
	if utf8.RuneCountInString(name) > maxDisplayNameRunes {
		return "", ErrDisplayNameTooLong
	}
	return name, nil
}
