// Package area define los ámbitos permanentes de cada persona.
package area

import (
	"errors"
	"strings"
	"time"

	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/kanban"
)

type Area struct {
	ID       string
	Name     string
	Color    string
	Emoji    string
	Priority bool
}

type Score struct {
	ID       string
	Value    int
	ScoredAt time.Time
}

type Summary struct {
	Area
	Recent []Score
}

var (
	ErrScoreNotFound = errors.New("la puntuación no existe")
	ErrScore         = errors.New("puntaje fuera de rango")
	ErrNotFound      = errors.New("el área no existe")
	ErrEmoji         = errors.New("emoji inválido")
)

// Emojis son los accesos rápidos del editor.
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
	if a.Emoji != "" {
		emoji, ok := canonicalEmoji[emojiKey(strings.TrimSpace(a.Emoji))]
		if !ok {
			return Area{}, ErrEmoji
		}
		a.Emoji = emoji
	}
	a.Name = name
	return a, nil
}
