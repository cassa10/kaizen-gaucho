package habit

import (
	"errors"
	"strings"
	"testing"

	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/inbox"
)

func TestHabitValidation(t *testing.T) {
	for _, tt := range []struct {
		name      string
		frequency Frequency
		days      int
		want      []error
	}{
		{" Caminar ", Weekly, 1, nil},
		{"Caminar", Weekly, 7, nil},
		{"Caminar", Weekly, 8, []error{ErrGoalDays}},
		{"Leer", Monthly, 31, nil},
		{"Leer", Monthly, 32, []error{ErrGoalDays}},
		{strings.Repeat("á", 200), Monthly, 1, nil},
		{strings.Repeat("á", 201), Monthly, 1, []error{inbox.ErrInvalidTitle}},
		{"Leer\x00", Monthly, 1, []error{inbox.ErrInvalidTitle}},
		{"  ", "daily", 0, []error{inbox.ErrInvalidTitle, ErrFrequency, ErrGoalDays}},
	} {
		got, err := (Habit{Name: tt.name, Frequency: tt.frequency, GoalDays: tt.days}).Validate()
		if len(tt.want) == 0 {
			want := Habit{Name: strings.TrimSpace(tt.name), Frequency: tt.frequency, GoalDays: tt.days}
			if err != nil || got != want {
				t.Fatalf("Validate(%q, %s, %d) = %+v, %v; se esperaba %+v", tt.name, tt.frequency, tt.days, got, err, want)
			}
			continue
		}
		for _, want := range tt.want {
			if !errors.Is(err, want) {
				t.Errorf("Validate(%q, %s, %d) = %v; falta %v", tt.name, tt.frequency, tt.days, err, want)
			}
		}
	}
}

func TestHabitWeightValidation(t *testing.T) {
	intPtr := func(n int) *int { return &n }
	for _, tt := range []struct {
		name   string
		weight *int
		want   error
	}{
		{"sin peso", nil, nil},
		{"peso mínimo", intPtr(1), nil},
		{"peso máximo", intPtr(100), nil},
		{"cero", intPtr(0), ErrWeight},
		{"negativo", intPtr(-1), ErrWeight},
		{"sobre el máximo", intPtr(101), ErrWeight},
	} {
		_, err := (Habit{Name: "Caminar", Frequency: Weekly, GoalDays: 1, Weight: tt.weight}).Validate()
		if !errors.Is(err, tt.want) {
			t.Errorf("%s: Validate() = %v; se esperaba %v", tt.name, err, tt.want)
		}
	}
}
