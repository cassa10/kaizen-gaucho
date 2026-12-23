// Package habit define el objetivo en días por período de un hábito.
package habit

import (
	"errors"

	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/area"
	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/inbox"
	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/settings"
)

type Frequency string

const (
	Weekly  Frequency = "weekly"
	Monthly Frequency = "monthly"
)

var (
	ErrFrequency = errors.New("frecuencia inválida")
	ErrGoalDays  = errors.New("objetivo inválido")
	ErrWeight    = errors.New("peso inválido")
	ErrEmoji     = errors.New("emoji inválido")
	ErrNotFound  = errors.New("hábito inexistente")

	ErrReminderTime = errors.New("hora de aviso inválida")
)

type Habit struct {
	ID        string
	Name      string
	Frequency Frequency
	GoalDays  int
	// Weight es nil si el hábito no tiene peso (RN-64).
	Weight *int
	// Emoji es nil si el hábito no tiene emoji (RN-65).
	Emoji *string
	// ReminderTime es la hora local de aviso HH:MM, o nil si no tiene (RN-66).
	ReminderTime *string
}

type Tracking struct {
	Habit
	CompletedToday bool
	CompletedDays  int
	NextGoal       *GoalChange
	Suggestion     *Suggestion
}

type GoalChange struct {
	StartsOn  string
	Frequency Frequency
	GoalDays  int
}

type Period struct {
	StartsOn      string
	CompletedDays int
	GoalDays      *int
	InProgress    bool
}

type Progress struct {
	HasRecords bool
	Streak     Streak
	Weekly     []Period
	Monthly    []Period
}

func (h Habit) Validate() (Habit, error) {
	name, nameErr := inbox.NormalizeTitle(h.Name)
	var frequencyErr, goalErr, weightErr, emojiErr error
	if h.Frequency != Weekly && h.Frequency != Monthly {
		frequencyErr = ErrFrequency
	}
	if h.GoalDays < 1 || h.GoalDays > 31 || (h.Frequency == Weekly && h.GoalDays > 7) {
		goalErr = ErrGoalDays
	}
	if h.Weight != nil && (*h.Weight < 1 || *h.Weight > 100) {
		weightErr = ErrWeight
	}
	if h.Emoji != nil && *h.Emoji == "" {
		h.Emoji = nil
	}
	if h.Emoji != nil {
		// Se guarda la forma completa del catálogo de ámbitos (RN-65).
		emoji, ok := area.CanonicalEmoji(*h.Emoji)
		if ok {
			h.Emoji = &emoji
		} else {
			emojiErr = ErrEmoji
		}
	}
	var reminderErr error
	if h.ReminderTime != nil && *h.ReminderTime == "" {
		h.ReminderTime = nil
	}
	if h.ReminderTime != nil && !settings.ValidTime(*h.ReminderTime) {
		reminderErr = ErrReminderTime
	}
	if err := errors.Join(nameErr, frequencyErr, goalErr, weightErr, emojiErr, reminderErr); err != nil {
		return Habit{}, err
	}
	h.Name = name
	return h, nil
}
