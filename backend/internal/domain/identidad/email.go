package identidad

import (
	"strings"
	"unicode/utf8"
)

const maxEmailLen = 254

// NormalizeEmail quita espacios, pasa a minúsculas y valida forma básica: sin caracteres de control, una sola @ con partes no vacías (ADR-0004 §13).
func NormalizeEmail(raw string) (string, error) {
	if hasControl(raw) {
		return "", ErrInvalidEmail
	}
	email := strings.ToLower(strings.TrimSpace(raw))
	if email == "" || utf8.RuneCountInString(email) > maxEmailLen {
		return "", ErrInvalidEmail
	}
	local, host, found := strings.Cut(email, "@")
	if !found || local == "" || host == "" || strings.Contains(host, "@") {
		return "", ErrInvalidEmail
	}
	return email, nil
}

// hasControl indica si s tiene un carácter de control: U+0000 a U+001F o U+007F.
func hasControl(s string) bool {
	return strings.IndexFunc(s, func(r rune) bool { return r < 0x20 || r == 0x7f }) >= 0
}
