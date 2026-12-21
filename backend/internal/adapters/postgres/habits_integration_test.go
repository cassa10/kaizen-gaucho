//go:build integration

package postgres

import (
	"context"
	"slices"
	"testing"

	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/habit"
	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/identidad"
)

func TestHabitRepositoryIsolation(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	a, b := e.newUser(identidad.RoleMember), e.newUser(identidad.RoleMember)
	repo := NewHabitRepository(e.pool)
	save := func(user string, h habit.Habit) habit.Habit {
		t.Helper()
		saved, err := repo.Create(ctx, user, h)
		if err != nil || saved.ID == "" {
			t.Fatal(saved, err)
		}
		h.ID = saved.ID
		if saved != h {
			t.Fatalf("alta = %+v; se esperaba %+v", saved, h)
		}
		return saved
	}
	check := func(user string, want ...habit.Habit) {
		t.Helper()
		got, err := repo.List(ctx, user)
		if err != nil || !slices.Equal(got, want) {
			t.Fatalf("lista = %+v, %v; se esperaba %+v", got, err, want)
		}
	}
	walk := save(a.ID, habit.Habit{Name: "Caminar", Frequency: habit.Weekly, GoalDays: 3})
	check(b.ID)
	read := save(b.ID, habit.Habit{Name: "Leer", Frequency: habit.Monthly, GoalDays: 10})
	stretch := save(a.ID, habit.Habit{Name: "Estirar", Frequency: habit.Weekly, GoalDays: 7})
	check(a.ID, walk, stretch)
	check(b.ID, read)
}
