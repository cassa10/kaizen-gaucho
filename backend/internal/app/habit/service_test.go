package habit

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/habit"
)

type memoryRepo struct {
	byUser map[string][]habit.Habit
}

func (r *memoryRepo) List(_ context.Context, userID string) ([]habit.Habit, error) {
	return r.byUser[userID], nil
}

func (r *memoryRepo) Create(_ context.Context, userID string, h habit.Habit) (habit.Habit, error) {
	h.ID = "habit-id"
	r.byUser[userID] = append(r.byUser[userID], h)
	return h, nil
}

func TestCreateAndList(t *testing.T) {
	ctx := context.Background()
	repo := &memoryRepo{byUser: make(map[string][]habit.Habit)}
	svc := NewService(repo)
	if _, err := svc.Create(ctx, "a", habit.Habit{Name: "Leer", Frequency: habit.Monthly}); !errors.Is(err, habit.ErrGoalDays) {
		t.Fatal(err)
	}
	if len(repo.byUser) != 0 {
		t.Fatal("un hábito inválido llegó al repositorio")
	}
	saved, err := svc.Create(ctx, "a", habit.Habit{Name: " Leer ", Frequency: habit.Monthly, GoalDays: 10})
	if want := (habit.Habit{ID: "habit-id", Name: "Leer", Frequency: habit.Monthly, GoalDays: 10}); err != nil || saved != want {
		t.Fatalf("alta = %+v, %v; se esperaba %+v", saved, err, want)
	}
	list, err := svc.List(ctx, "a")
	if err != nil || !slices.Equal(list, []habit.Habit{saved}) {
		t.Fatal(list, err)
	}
}
