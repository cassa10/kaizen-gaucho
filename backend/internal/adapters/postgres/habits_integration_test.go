//go:build integration

package postgres

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/habit"
	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/identidad"
)

func TestHabitCompletions(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	a, b := e.newUser(identidad.RoleMember), e.newUser(identidad.RoleMember)
	repo := NewHabitRepository(e.pool)
	walk, err := repo.Create(ctx, a.ID, habit.Habit{Name: "Caminar", Frequency: habit.Weekly, GoalDays: 1})
	if err != nil {
		t.Fatal(err)
	}
	read, err := repo.Create(ctx, a.ID, habit.Habit{Name: "Leer", Frequency: habit.Monthly, GoalDays: 10})
	if err != nil {
		t.Fatal(err)
	}
	set := func(id, date string, done bool) {
		t.Helper()
		if err := repo.SetCompletion(ctx, a.ID, id, date, done); err != nil {
			t.Fatal(err)
		}
	}
	check := func(date string, weekly, monthly habit.Tracking) {
		t.Helper()
		weekly.Habit, monthly.Habit = walk, read
		got, err := repo.List(ctx, a.ID, date)
		if err != nil || !slices.Equal(got, []habit.Tracking{weekly, monthly}) {
			t.Fatal(date, got, err)
		}
	}

	for _, id := range []string{walk.ID, read.ID} {
		set(id, "2028-04-23", true)
		set(id, "2028-04-24", true)
		set(id, "2028-04-30", true)
		set(id, "2028-04-30", true)
	}
	check("2028-04-29", habit.Tracking{CompletedDays: 1}, habit.Tracking{CompletedDays: 2})
	check("2028-04-30", habit.Tracking{CompletedToday: true, CompletedDays: 2}, habit.Tracking{CompletedToday: true, CompletedDays: 3})
	check("2028-05-01", habit.Tracking{}, habit.Tracking{})
	for _, done := range []bool{true, false} {
		for _, id := range []string{walk.ID, e.newID()} {
			if err := repo.SetCompletion(ctx, b.ID, id, "2028-04-30", done); !errors.Is(err, habit.ErrNotFound) {
				t.Fatal(err)
			}
		}
	}
	if got, err := repo.List(ctx, b.ID, "2028-04-30"); err != nil || len(got) != 0 {
		t.Fatal(got, err)
	}
	check("2028-04-30", habit.Tracking{CompletedToday: true, CompletedDays: 2}, habit.Tracking{CompletedToday: true, CompletedDays: 3})

	set(walk.ID, "2028-05-01", true)
	set(read.ID, "2028-05-01", true)
	for range 2 {
		set(walk.ID, "2028-05-01", false)
	}
	check("2028-05-01", habit.Tracking{}, habit.Tracking{CompletedToday: true, CompletedDays: 1})
	check("2028-04-30", habit.Tracking{CompletedToday: true, CompletedDays: 2}, habit.Tracking{CompletedToday: true, CompletedDays: 3})
}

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
		tracked, err := repo.List(ctx, user, "2028-04-30")
		var got []habit.Habit
		for _, h := range tracked {
			got = append(got, h.Habit)
		}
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
