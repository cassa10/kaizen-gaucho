// Package reading define las lecturas de cada persona (artículos o videos guardados para cuando haya tiempo) y sus notas.
package reading

import (
	"errors"
	"net/url"
	"strconv"
	"strings"
	"unicode/utf8"
)

type Status string

const (
	StatusUnread  Status = "unread"
	StatusReading Status = "reading"
	StatusRead    Status = "read"
)

type Reading struct {
	ID     string
	Title  string
	URL    string
	Author string
	Status Status
	Rating *int
}

const (
	maxTitleRunes  = 200
	maxURLRunes    = 2048
	maxAuthorRunes = 100
)

var (
	ErrNotFound = errors.New("la lectura no existe")
	ErrTitle    = errors.New("título de lectura inválido")
	ErrURL      = errors.New("enlace de lectura inválido")
	ErrAuthor   = errors.New("autor de lectura inválido")
	ErrStatus   = errors.New("estado de lectura inválido")
	ErrRating   = errors.New("puntaje de lectura inválido")

	ErrNoteNotFound = errors.New("la nota no existe")
	ErrComment      = errors.New("comentario de nota inválido")
	ErrPlaceType    = errors.New("tipo de lugar de nota inválido")
	ErrPlaceID      = errors.New("destino de nota inválido")
	ErrNoteMoves    = errors.New("cambio de lugar de notas inválido")
)

// Validate recorta los espacios de los extremos y aplica los límites de RN-69. No mira ID.
func (r Reading) Validate() (Reading, error) {
	if err := validateRef(&r.Title, &r.URL, &r.Author); err != nil {
		return Reading{}, err
	}
	if r.Status != StatusUnread && r.Status != StatusReading && r.Status != StatusRead {
		return Reading{}, ErrStatus
	}
	if r.Rating != nil && (*r.Rating < 1 || *r.Rating > 5) {
		return Reading{}, ErrRating
	}
	return r, nil
}

// validateRef recorta y valida los datos de la referencia, comunes a lecturas y notas.
func validateRef(title, link, author *string) error {
	*title = strings.TrimSpace(*title)
	if n := utf8.RuneCountInString(*title); n < 1 || n > maxTitleRunes || strings.ContainsRune(*title, 0) {
		return ErrTitle
	}
	*link = strings.TrimSpace(*link)
	if *link != "" && !validURL(*link) {
		return ErrURL
	}
	*author = strings.TrimSpace(*author)
	if utf8.RuneCountInString(*author) > maxAuthorRunes || strings.ContainsRune(*author, 0) {
		return ErrAuthor
	}
	return nil
}

// Hostname y no Host: "http://:80" tiene Host pero no apunta a ningún sitio. url.Parse no controla el rango del puerto.
func validURL(s string) bool {
	if utf8.RuneCountInString(s) > maxURLRunes || strings.ContainsRune(s, 0) {
		return false
	}
	u, err := url.Parse(s)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" {
		return false
	}
	if u.Port() == "" {
		return true
	}
	_, err = strconv.ParseUint(u.Port(), 10, 16)
	return err == nil
}
