package kanban

import (
	"strings"
	"unicode/utf8"
)

// maxContextNameRunes es el largo máximo del nombre de un contexto, en puntos de código.
const maxContextNameRunes = 60

// ValidateContextName quita los espacios de los extremos y exige entre 1 y 60 puntos de código. Rechaza el NUL: PostgreSQL no lo admite en text.
func ValidateContextName(raw string) (string, error) {
	name := strings.TrimSpace(raw)
	if n := utf8.RuneCountInString(name); n < 1 || n > maxContextNameRunes || strings.ContainsRune(name, 0) {
		return "", ErrInvalidContextName
	}
	return name, nil
}

// maxSegmentNameRunes es el largo máximo del nombre de un segmento: el mismo que un contexto propio (migración 00015).
const maxSegmentNameRunes = 60

// ValidateSegmentName aplica a un segmento la regla de los contextos propios: quita los espacios de los extremos y exige entre 1 y 60 puntos de código, sin NUL.
func ValidateSegmentName(raw string) (string, error) {
	name := strings.TrimSpace(raw)
	if n := utf8.RuneCountInString(name); n < 1 || n > maxSegmentNameRunes || strings.ContainsRune(name, 0) {
		return "", ErrInvalidSegmentName
	}
	return name, nil
}

// CustomContextCode es el código opaco y único por usuario de un contexto propio.
func CustomContextCode(id string) string {
	return "custom_" + id
}
