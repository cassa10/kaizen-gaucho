// Package goal define los objetivos de cada persona, atados a un área propia (RN-56).
package goal

import (
	"errors"

	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/inbox"
)

// Horizon es el plazo del objetivo.
type Horizon string

const (
	Quarter    Horizon = "quarter"
	MediumTerm Horizon = "medium_term"
	LongTerm   Horizon = "long_term"
)

// Goal es un objetivo. Quarter y Year solo van en los trimestrales.
type Goal struct {
	ID      string
	Title   string
	AreaID  string
	Horizon Horizon
	Quarter *int
	Year    *int
}

var (
	ErrNotFound = errors.New("el objetivo no existe")
	ErrArea     = errors.New("el área del objetivo no existe")
	ErrHorizon  = errors.New("horizonte inválido")
	ErrQuarter  = errors.New("trimestre inválido")
	ErrYear     = errors.New("año inválido")
)

// Validate aplica las reglas de RN-56 y devuelve el objetivo con el título recortado. Junta los errores de todos los campos: el cliente los corrige de una vez. El AreaID vacío es un id que el borde no pudo canonizar; que el área sea propia lo resuelve el repositorio.
func (g Goal) Validate() (Goal, error) {
	title, titleErr := inbox.NormalizeTitle(g.Title)
	var areaErr, horizonErr, quarterErr, yearErr error
	if g.AreaID == "" {
		areaErr = ErrArea
	}
	switch g.Horizon {
	case Quarter:
		if g.Quarter == nil || *g.Quarter < 1 || *g.Quarter > 4 {
			quarterErr = ErrQuarter
		}
		if g.Year == nil || *g.Year < 2000 || *g.Year > 2100 {
			yearErr = ErrYear
		}
	case MediumTerm, LongTerm:
		if g.Quarter != nil {
			quarterErr = ErrQuarter
		}
		if g.Year != nil {
			yearErr = ErrYear
		}
	default:
		horizonErr = ErrHorizon
	}
	if err := errors.Join(titleErr, areaErr, horizonErr, quarterErr, yearErr); err != nil {
		return Goal{}, err
	}
	g.Title = title
	return g, nil
}
