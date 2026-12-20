// Package vision define la visión anual de una cuenta.
package vision

import (
	"errors"
	"time"
)

var (
	ErrInvalidText = errors.New("texto de visión inválido")
	ErrWrongYear   = errors.New("solo se puede editar el año actual")
)

// Annual conserva el año local incluso cuando todavía no hay texto.
type Annual struct {
	Year       int
	Text       string
	UpdatedAt  time.Time
	RenewalDue bool
}
