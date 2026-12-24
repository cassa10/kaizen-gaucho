package reading

import (
	"strings"
	"unicode/utf8"
)

// Note es una referencia externa con un comentario corto en texto plano.
type Note struct {
	ID      string
	Title   string
	URL     string
	Author  string
	Comment string
	Rating  *int
	Place   Place
}

const maxCommentRunes = 500

// Validate recorta los espacios de los extremos y aplica los límites de RN-70. No mira ID, Rating ni Place: el puntaje no se edita en una nota y el lugar se cambia aparte (RN-71).
func (n Note) Validate() (Note, error) {
	if err := validateRef(&n.Title, &n.URL, &n.Author); err != nil {
		return Note{}, err
	}
	comment, err := ValidateComment(n.Comment)
	if err != nil {
		return Note{}, err
	}
	n.Comment = comment
	return n, nil
}

// ValidateComment va aparte porque al convertir una lectura solo llega el comentario.
func ValidateComment(s string) (string, error) {
	s = strings.TrimSpace(s)
	if utf8.RuneCountInString(s) > maxCommentRunes || strings.ContainsRune(s, 0) {
		return "", ErrComment
	}
	return s, nil
}
