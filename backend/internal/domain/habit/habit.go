// Package habit define el objetivo en días por período de un hábito.
package habit

import (
	"errors"

	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/inbox"
)

type Frequency string

const (
	Weekly  Frequency = "weekly"
	Monthly Frequency = "monthly"
)

var (
	ErrFrequency = errors.New("frecuencia inválida")
	ErrGoalDays  = errors.New("objetivo inválido")
	ErrNotFound  = errors.New("hábito inexistente")
)

type Habit struct {
	ID        string
	Name      string
	Frequency Frequency
	GoalDays  int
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
	var frequencyErr, goalErr error
	if h.Frequency != Weekly && h.Frequency != Monthly {
		frequencyErr = ErrFrequency
	}
	if h.GoalDays < 1 || h.GoalDays > 31 || (h.Frequency == Weekly && h.GoalDays > 7) {
		goalErr = ErrGoalDays
	}
	if err := errors.Join(nameErr, frequencyErr, goalErr); err != nil {
		return Habit{}, err
	}
	h.Name = name
	return h, nil
}
