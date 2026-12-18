// Package area define los ámbitos permanentes de cada persona.
package area

import (
	"errors"
	"slices"

	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/kanban"
)

type Area struct {
	ID    string
	Name  string
	Color string
	Emoji string
}

var (
	ErrNotFound = errors.New("el área no existe")
	ErrEmoji    = errors.New("emoji fuera de la paleta")
)

// Emojis contiene secuencias completas, incluidas las de varios puntos de código.
var Emojis = []string{
	"💼", "🌱", "🧉", "🏡", "❤️", "💰", "👨‍👩‍👧‍👦", "🏃", "🧘", "🌎", "📚", "🎓", "🎨", "🎵", "🎯", "💻", "🐾", "🌻", "⚽", "🚲", "✈️", "🤝", "🛠️", "⭐",
}

func (a Area) Validate() (Area, error) {
	name, err := kanban.ValidateContextName(a.Name)
	if err != nil {
		return Area{}, err
	}
	if _, err = kanban.ValidateContextColor(a.Color); err != nil {
		return Area{}, err
	}
	if a.Emoji != "" && !slices.Contains(Emojis, a.Emoji) {
		return Area{}, ErrEmoji
	}
	a.Name = name
	return a, nil
}
