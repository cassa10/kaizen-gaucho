package identidad

import "unicode/utf8"

// Política de ADR-0004 §2: 12 a 128 puntos de código, sin reglas de composición. Solo se valida al crear la cuenta.
const (
	minPasswordLen = 12
	maxPasswordLen = 128
)

func ValidatePassword(password string) error {
	n := utf8.RuneCountInString(password)
	if n < minPasswordLen || n > maxPasswordLen {
		return ErrPasswordPolicy
	}
	return nil
}
