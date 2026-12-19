// Package settings tiene las reglas de las preferencias del usuario (user_settings, RN-39, RN-40 y RN-58). Sin imports de infraestructura.
package settings

import (
	"net/url"
	"strings"
	"time"
	"unicode/utf8"
)

// maxNotebookLMURLRunes es el largo máximo del enlace en caracteres (la base lo chequea igual).
const maxNotebookLMURLRunes = 2048

// DefaultMaxSecondaries es el tope de acciones secundarias del plan del día sin preferencia guardada (migración 00023).
const DefaultMaxSecondaries = 5

const DefaultReviewHistoryWeeks = 6

// maxSecondariesLimit es el tope más alto que se puede elegir; el más bajo es 0.
const maxSecondariesLimit = 25

// Settings son las preferencias del usuario. Lo que no está configurado va en nil; los límites siempre tienen valor.
type Settings struct {
	DefaultSegmentID   *string
	WeeklyReview       *WeeklyReview
	MonthlyReview      *MonthlyReview
	NotebookLMURL      *string
	MaxSecondaries     int
	ReviewHistoryWeeks int
}

// ValidateMaxSecondaries exige un tope de 0 a 25 acciones secundarias.
func ValidateMaxSecondaries(n int) error {
	if n < 0 || n > maxSecondariesLimit {
		return ErrInvalidMaxSecondaries
	}
	return nil
}

// WeeklyReview es el día y la hora de la Revisión semanal (RN-39). Time es HH:MM de 24 horas, en la zona de users.timezone.
type WeeklyReview struct {
	Weekday time.Weekday
	Time    string
}

// Validate exige un día de domingo (0) a sábado (6) y una hora HH:MM de 24 horas.
func (w WeeklyReview) Validate() error {
	if w.Weekday < time.Sunday || w.Weekday > time.Saturday {
		return ErrInvalidWeekday
	}
	if !validReviewTime(w.Time) {
		return ErrInvalidReviewTime
	}
	return nil
}

// validReviewTime dice si s es una hora HH:MM de 24 horas. time.Parse acepta "9:05": el largo fija los dos dígitos de la hora.
func validReviewTime(s string) bool {
	if len(s) != 5 {
		return false
	}
	_, err := time.Parse("15:04", s)
	return err == nil
}

// MonthlyKind es cómo la Revisión mensual elige su día (RN-58).
type MonthlyKind string

const (
	MonthlyKindDay         MonthlyKind = "day"          // un día fijo del 1 al 28
	MonthlyKindLastWeekday MonthlyKind = "last_weekday" // la última vez que cae un día de la semana en el mes
	MonthlyKindLastDay     MonthlyKind = "last_day"     // el último día del mes
)

// MonthlyReview es la regla y la hora de la Revisión mensual (RN-58). Day solo va con MonthlyKindDay y Weekday solo con MonthlyKindLastWeekday: los punteros distinguen un campo ausente de un 0 (domingo). Time es HH:MM de 24 horas, en la zona de users.timezone.
type MonthlyReview struct {
	Kind    MonthlyKind
	Day     *int
	Weekday *time.Weekday
	Time    string
}

// Validate exige un tipo conocido con exactamente sus campos: day de 1 a 28, weekday de domingo (0) a sábado (6) y una hora HH:MM de 24 horas.
func (m MonthlyReview) Validate() error {
	switch m.Kind {
	case MonthlyKindDay:
		if m.Weekday != nil {
			return ErrInvalidMonthlyReview
		}
		if m.Day == nil || *m.Day < 1 || *m.Day > 28 {
			return ErrInvalidMonthlyDay
		}
	case MonthlyKindLastWeekday:
		if m.Day != nil {
			return ErrInvalidMonthlyReview
		}
		if m.Weekday == nil || *m.Weekday < time.Sunday || *m.Weekday > time.Saturday {
			return ErrInvalidMonthlyWeekday
		}
	case MonthlyKindLastDay:
		if m.Day != nil || m.Weekday != nil {
			return ErrInvalidMonthlyReview
		}
	default:
		return ErrInvalidMonthlyKind
	}
	if !validReviewTime(m.Time) {
		return ErrInvalidMonthlyTime
	}
	return nil
}

// NormalizeNotebookLMURL recorta los espacios de los extremos; un texto vacío es sin enlace (nil). Si no, tiene que ser una URL https absoluta, con host y de hasta 2048 caracteres (RN-40).
func NormalizeNotebookLMURL(raw string) (*string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return nil, nil
	}
	if utf8.RuneCountInString(s) > maxNotebookLMURLRunes {
		return nil, ErrInvalidNotebookLMURL
	}
	u, err := url.Parse(s)
	if err != nil || u.Scheme != "https" || u.Host == "" {
		return nil, ErrInvalidNotebookLMURL
	}
	return &s, nil
}
