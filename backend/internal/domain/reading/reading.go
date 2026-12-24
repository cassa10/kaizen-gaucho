// Package reading define las lecturas de cada persona: artículos o videos guardados para cuando haya tiempo.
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
)

// Validate recorta los espacios de los extremos y aplica los límites de RN-69. No mira ID.
func (r Reading) Validate() (Reading, error) {
	r.Title = strings.TrimSpace(r.Title)
	if n := utf8.RuneCountInString(r.Title); n < 1 || n > maxTitleRunes || strings.ContainsRune(r.Title, 0) {
		return Reading{}, ErrTitle
	}
	r.URL = strings.TrimSpace(r.URL)
	if r.URL != "" && !validURL(r.URL) {
		return Reading{}, ErrURL
	}
	r.Author = strings.TrimSpace(r.Author)
	if utf8.RuneCountInString(r.Author) > maxAuthorRunes || strings.ContainsRune(r.Author, 0) {
		return Reading{}, ErrAuthor
	}
	if r.Status != StatusUnread && r.Status != StatusReading && r.Status != StatusRead {
		return Reading{}, ErrStatus
	}
	if r.Rating != nil && (*r.Rating < 1 || *r.Rating > 5) {
		return Reading{}, ErrRating
	}
	return r, nil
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
