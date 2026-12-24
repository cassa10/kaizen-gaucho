// Package resource define los recursos de referencia de cada persona (P.A.R.A.): temas como «Cocina», sin acciones ni fechas.
package resource

import (
	"errors"
	"strings"
	"unicode/utf8"
)

type Resource struct {
	ID          string
	Name        string
	Description string
	Archived    bool
}

const (
	maxNameRunes        = 60
	maxDescriptionRunes = 500
)

var (
	ErrNotFound    = errors.New("el recurso no existe")
	ErrName        = errors.New("nombre de recurso inválido")
	ErrDescription = errors.New("descripción de recurso inválida")
)

// Validate recorta los espacios de los extremos y aplica los límites de RN-68. No mira ID ni Archived.
func (r Resource) Validate() (Resource, error) {
	r.Name = strings.TrimSpace(r.Name)
	if n := utf8.RuneCountInString(r.Name); n < 1 || n > maxNameRunes || strings.ContainsRune(r.Name, 0) {
		return Resource{}, ErrName
	}
	r.Description = strings.TrimSpace(r.Description)
	if n := utf8.RuneCountInString(r.Description); n > maxDescriptionRunes || strings.ContainsRune(r.Description, 0) {
		return Resource{}, ErrDescription
	}
	return r, nil
}
