// Package inbox tiene las reglas del Inbox: captura, procesamiento (RN-01) y las entidades que el procesamiento toca. Sin imports de infraestructura.
package inbox

import (
	"strings"
	"time"
	"unicode/utf8"
)

type Status string

const (
	StatusPending   Status = "pending"
	StatusProcessed Status = "processed"
)

// maxTitleRunes es el largo máximo del título, en puntos de código.
const maxTitleRunes = 200

// Item es un ítem capturado en el Inbox. Los ids los genera o verifica la app.
type Item struct {
	ID          string
	UserID      string
	Title       string
	Status      Status
	Outcome     Outcome // vacío mientras el ítem está pendiente
	ProcessedAt *time.Time
	CreatedAt   time.Time
}

// NormalizeTitle cuenta el largo sobre el texto crudo, espacios incluidos (máximo 200 puntos de código, como dice el spec). Después quita los espacios de los extremos y rechaza el vacío y el NUL: PostgreSQL no lo admite en text.
func NormalizeTitle(raw string) (string, error) {
	if utf8.RuneCountInString(raw) > maxTitleRunes {
		return "", ErrInvalidTitle
	}
	title := strings.TrimSpace(raw)
	if title == "" || strings.ContainsRune(title, 0) {
		return "", ErrInvalidTitle
	}
	return title, nil
}

// Process pasa un ítem pendiente a procesado con la decisión dada (RN-01). Un ítem ya procesado no se vuelve a procesar.
func (i Item) Process(d Decision, at time.Time) (Item, error) {
	if i.Status != StatusPending {
		return Item{}, ErrAlreadyProcessed
	}
	i.Status = StatusProcessed
	i.Outcome = d.Outcome
	i.ProcessedAt = &at
	return i, nil
}
