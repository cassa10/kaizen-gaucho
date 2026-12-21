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

func TestHabitLifecyclePreservesRecordsAndOwnership(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	const date = "2028-04-30"
	a, b := e.newUser(identidad.RoleMember), e.newUser(identidad.RoleMember)
	repo := NewHabitRepository(e.pool)
	create := func(user, name string) habit.Habit {
		t.Helper()
		h, err := repo.Create(ctx, user, habit.Habit{Name: name, Frequency: habit.Weekly, GoalDays: 2})
		if err != nil {
			t.Fatal(err)
		}
		return h
	}
	empty := create(a.ID, "Leer")
	tracked := create(a.ID, "Caminar")
	other := create(b.ID, "Caminar")
	for _, record := range []struct{ user, id string }{{a.ID, tracked.ID}, {b.ID, other.ID}} {
		if err := repo.SetCompletion(ctx, record.user, record.id, date, true); err != nil {
			t.Fatal(err)
		}
	}
	tracked.GoalDays = 4
	if err := repo.Update(ctx, a.ID, date, tracked); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{empty.ID, tracked.ID} {
		if err := repo.Archive(ctx, b.ID, id, date); !errors.Is(err, habit.ErrNotFound) {
			t.Fatal(err)
		}
		if err := repo.Delete(ctx, a.ID, id); !errors.Is(err, habit.ErrNotFound) {
			t.Fatal("no se puede eliminar uno activo", err)
		}
		if err := repo.Archive(ctx, a.ID, id, date); err != nil {
			t.Fatal(err)
		}
		if err := repo.Delete(ctx, b.ID, id); !errors.Is(err, habit.ErrNotFound) {
			t.Fatal(err)
		}
	}
	const later = "2029-01-01"
	if err := repo.Archive(ctx, a.ID, tracked.ID, later); err != nil {
		t.Fatal(err)
	}
	if err := repo.SetCompletion(ctx, a.ID, tracked.ID, later, true); !errors.Is(err, habit.ErrNotFound) {
		t.Fatal(err)
	}
	if err := repo.Update(ctx, a.ID, later, tracked); !errors.Is(err, habit.ErrNotFound) {
		t.Fatal(err)
	}
	if list, err := repo.List(ctx, a.ID, later, false); err != nil || len(list) != 0 {
		t.Fatal(list, err)
	}
	if list, err := repo.List(ctx, b.ID, later, true); err != nil || len(list) != 0 {
		t.Fatal(list, err)
	}
	if list, err := repo.List(ctx, a.ID, later, true); err != nil || len(list) != 2 ||
		list[0].ID != empty.ID || list[1].ID != tracked.ID || list[1].CompletedDays != 1 ||
		list[1].CompletedToday || list[1].GoalDays != 2 || list[1].NextGoal != nil {
		t.Fatal(list, err)
	}
	if progress, err := repo.Progress(ctx, a.ID, tracked.ID, later); err != nil || !progress.HasRecords ||
		progress.Weekly[5].StartsOn != "2028-04-24" || progress.Weekly[5].InProgress {
		t.Fatal(progress, err)
	}

	if err := repo.Unarchive(ctx, b.ID, tracked.ID); !errors.Is(err, habit.ErrNotFound) {
		t.Fatal(err)
	}
	for range 2 {
		if err := repo.Unarchive(ctx, a.ID, tracked.ID); err != nil {
			t.Fatal(err)
		}
	}
	if list, err := repo.List(ctx, a.ID, date, true); err != nil || len(list) != 1 || list[0].ID != empty.ID {
		t.Fatal(list, err)
	}
	if list, err := repo.List(ctx, a.ID, date, false); err != nil || len(list) != 1 ||
		list[0].ID != tracked.ID || !list[0].CompletedToday || list[0].GoalDays != 2 ||
		list[0].NextGoal == nil || list[0].NextGoal.GoalDays != 4 {
		t.Fatal(list, err)
	}
	if list, err := repo.List(ctx, a.ID, later, false); err != nil || len(list) != 1 || list[0].GoalDays != 4 {
		t.Fatal(list, err)
	}
	if err := repo.Delete(ctx, a.ID, tracked.ID); !errors.Is(err, habit.ErrNotFound) {
		t.Fatal(err)
	}
	if err := repo.Archive(ctx, a.ID, tracked.ID, date); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{empty.ID, tracked.ID} {
		if err := repo.Delete(ctx, a.ID, id); err != nil {
			t.Fatal(err)
		}
		if err := repo.Delete(ctx, a.ID, id); !errors.Is(err, habit.ErrNotFound) {
			t.Fatal(err)
		}
		if _, err := repo.Progress(ctx, a.ID, id, date); !errors.Is(err, habit.ErrNotFound) {
			t.Fatal(err)
		}
	}
	if list, err := repo.List(ctx, a.ID, date, true); err != nil || len(list) != 0 {
		t.Fatal(list, err)
	}
	if list, err := repo.List(ctx, b.ID, date, false); err != nil || len(list) != 1 ||
		list[0].Habit != other || !list[0].CompletedToday {
		t.Fatal(list, err)
	}
	if err := repo.Archive(ctx, a.ID, tracked.ID, later); !errors.Is(err, habit.ErrNotFound) {
		t.Fatal(err)
	}
	if err := repo.Unarchive(ctx, a.ID, tracked.ID); !errors.Is(err, habit.ErrNotFound) {
		t.Fatal(err)
	}
	var deleted, stillArchived bool
	var completions, changes int
	err := e.pool.QueryRow(ctx, `SELECT deleted_at IS NOT NULL, archived_on = $2::date,
		(SELECT count(*) FROM habit_completions WHERE habit_id = $1),
		(SELECT count(*) FROM habit_goal_changes WHERE habit_id = $1)
		FROM habits WHERE id = $1`, tracked.ID, date).Scan(&deleted, &stillArchived, &completions, &changes)
	if err != nil || !deleted || !stillArchived || completions != 1 || changes != 1 {
		t.Fatal(deleted, stillArchived, completions, changes, err)
	}
}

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
		got, err := repo.List(ctx, a.ID, date, false)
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
	if got, err := repo.List(ctx, b.ID, "2028-04-30", false); err != nil || len(got) != 0 {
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

func TestHabitProgress(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	a, b := e.newUser(identidad.RoleMember), e.newUser(identidad.RoleMember)
	repo := NewHabitRepository(e.pool)
	walk, err := repo.Create(ctx, a.ID, habit.Habit{Name: "Caminar", Frequency: habit.Weekly, GoalDays: 2})
	if err != nil {
		t.Fatal(err)
	}
	read, err := repo.Create(ctx, b.ID, habit.Habit{Name: "Leer", Frequency: habit.Monthly, GoalDays: 10})
	if err != nil {
		t.Fatal(err)
	}
	get := func(user, id, date string) habit.Progress {
		t.Helper()
		got, err := repo.Progress(ctx, user, id, date)
		if err != nil || len(got.Weekly) != 6 || len(got.Monthly) != 6 {
			t.Fatal(date, got, err)
		}
		return got
	}
	check := func(period habit.Period, start string, days, goal int, ongoing bool) {
		t.Helper()
		if period.StartsOn != start || period.CompletedDays != days || period.InProgress != ongoing {
			t.Fatal(period, start, days, ongoing)
		}
		if goal == 0 {
			if period.GoalDays != nil {
				t.Fatal(period)
			}
		} else if period.GoalDays == nil || *period.GoalDays != goal {
			t.Fatal(period, goal)
		}
	}
	mark := func(user, id string, dates ...string) {
		t.Helper()
		for _, date := range dates {
			if err := repo.SetCompletion(ctx, user, id, date, true); err != nil {
				t.Fatal(err)
			}
		}
	}

	empty := get(a.ID, walk.ID, "2028-04-30")
	if empty.HasRecords {
		t.Fatal(empty)
	}
	check(empty.Weekly[0], "2028-03-20", 0, 2, false)
	check(empty.Monthly[0], "2027-11-01", 0, 0, false)
	check(empty.Weekly[5], "2028-04-24", 0, 2, true)
	check(empty.Monthly[5], "2028-04-01", 0, 0, true)

	mark(a.ID, walk.ID, "2027-01-01", "2028-04-23", "2028-04-24", "2028-04-29", "2028-04-30", "2028-05-01", "2028-05-02")
	before := get(a.ID, walk.ID, "2028-04-30")
	if !before.HasRecords {
		t.Fatal(before)
	}
	check(before.Weekly[4], "2028-04-17", 1, 2, false)
	check(before.Weekly[5], "2028-04-24", 3, 2, true)
	check(before.Monthly[5], "2028-04-01", 4, 0, true)
	after := get(a.ID, walk.ID, "2028-05-01")
	check(after.Weekly[4], "2028-04-24", 3, 2, false)
	check(after.Weekly[5], "2028-05-01", 1, 2, true)
	check(after.Monthly[4], "2028-04-01", 4, 0, false)
	check(after.Monthly[5], "2028-05-01", 1, 0, true)

	if got := get(a.ID, walk.ID, "2027-12-01"); !got.HasRecords || got.Monthly[5].CompletedDays != 0 {
		t.Fatal(got)
	}
	mark(b.ID, read.ID, "2028-02-29", "2028-03-01", "2028-03-02")
	leap := get(b.ID, read.ID, "2028-03-01")
	check(leap.Weekly[5], "2028-02-28", 2, 0, true)
	check(leap.Monthly[4], "2028-02-01", 1, 10, false)
	check(leap.Monthly[5], "2028-03-01", 1, 10, true)

	for _, id := range []string{walk.ID, e.newID()} {
		if _, err := repo.Progress(ctx, b.ID, id, "2028-04-30"); !errors.Is(err, habit.ErrNotFound) {
			t.Fatal(err)
		}
	}
}

func TestHabitGoalChanges(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	a, b := e.newUser(identidad.RoleMember), e.newUser(identidad.RoleMember)
	repo := NewHabitRepository(e.pool)
	walk, err := repo.Create(ctx, a.ID, habit.Habit{Name: "Caminar", Frequency: habit.Weekly, GoalDays: 3})
	if err != nil {
		t.Fatal(err)
	}
	for _, day := range []string{"2028-04-20", "2028-04-24", "2028-04-30", "2028-05-01", "2028-05-08"} {
		if err := repo.SetCompletion(ctx, a.ID, walk.ID, day, true); err != nil {
			t.Fatal(err)
		}
	}
	edit := func(date string, frequency habit.Frequency, goal int) {
		t.Helper()
		h := habit.Habit{ID: walk.ID, Name: "Pasear", Frequency: frequency, GoalDays: goal}
		if err := repo.Update(ctx, a.ID, date, h); err != nil {
			t.Fatal(date, err)
		}
	}
	list := func(date string, frequency habit.Frequency, goal, completed int, next habit.GoalChange) {
		t.Helper()
		got, err := repo.List(ctx, a.ID, date, false)
		if err != nil || len(got) != 1 {
			t.Fatal(got, err)
		}
		h := got[0]
		if h.ID != walk.ID || h.Name != "Pasear" || h.Frequency != frequency || h.GoalDays != goal || h.CompletedDays != completed {
			t.Fatalf("lista %s: %+v", date, h)
		}
		switch {
		case next.StartsOn == "" && h.NextGoal == nil:
		case h.NextGoal != nil && *h.NextGoal == next:
		default:
			t.Fatalf("próximo objetivo al %s: %+v, se esperaba %+v", date, h.NextGoal, next)
		}
	}
	chart := func(date string) habit.Progress {
		t.Helper()
		got, err := repo.Progress(ctx, a.ID, walk.ID, date)
		if err != nil || len(got.Weekly) != 6 || len(got.Monthly) != 6 || !got.HasRecords {
			t.Fatal(got, err)
		}
		return got
	}
	period := func(p habit.Period, start string, goal, days int) {
		t.Helper()
		if p.StartsOn != start || p.CompletedDays != days || (goal == 0 && p.GoalDays != nil) ||
			(goal > 0 && (p.GoalDays == nil || *p.GoalDays != goal)) {
			t.Fatalf("período %+v, se esperaba %s con %d días y objetivo %d", p, start, days, goal)
		}
	}

	if err := repo.Update(ctx, b.ID, "2028-04-21", walk); !errors.Is(err, habit.ErrNotFound) {
		t.Fatal(err)
	}
	edit("2028-04-20", habit.Weekly, 4)
	edit("2028-04-21", habit.Weekly, 5)
	edit("2028-04-21", habit.Weekly, 5) // reintento
	list("2028-04-23", habit.Weekly, 3, 1, habit.GoalChange{StartsOn: "2028-04-24", Frequency: habit.Weekly, GoalDays: 5})
	period(chart("2028-04-23").Weekly[5], "2028-04-17", 3, 1)

	list("2028-04-24", habit.Weekly, 5, 1, habit.GoalChange{})
	edit("2028-04-24", habit.Weekly, 6) // aun el lunes se aplica desde el próximo lunes
	list("2028-04-24", habit.Weekly, 5, 1, habit.GoalChange{StartsOn: "2028-05-01", Frequency: habit.Weekly, GoalDays: 6})
	edit("2028-04-24", habit.Monthly, 10)
	list("2028-04-30", habit.Weekly, 5, 2, habit.GoalChange{StartsOn: "2028-05-01", Frequency: habit.Monthly, GoalDays: 10})
	period(chart("2028-04-30").Monthly[5], "2028-04-01", 0, 3)

	list("2028-05-01", habit.Monthly, 10, 1, habit.GoalChange{})
	may := chart("2028-05-01")
	period(may.Weekly[3], "2028-04-17", 3, 1)
	period(may.Weekly[4], "2028-04-24", 5, 2)
	period(may.Weekly[5], "2028-05-01", 0, 1)
	period(may.Monthly[5], "2028-05-01", 10, 1)

	edit("2028-05-01", habit.Monthly, 12)
	list("2028-05-01", habit.Monthly, 10, 1, habit.GoalChange{StartsOn: "2028-06-01", Frequency: habit.Monthly, GoalDays: 12})
	edit("2028-05-02", habit.Monthly, 10)
	list("2028-05-02", habit.Monthly, 10, 1, habit.GoalChange{})
	edit("2028-05-02", habit.Weekly, 4)
	list("2028-05-07", habit.Monthly, 10, 1, habit.GoalChange{StartsOn: "2028-05-08", Frequency: habit.Weekly, GoalDays: 4})
	list("2028-05-08", habit.Weekly, 4, 1, habit.GoalChange{})
	after := chart("2028-05-08")
	period(after.Weekly[4], "2028-05-01", 0, 1)
	period(after.Weekly[5], "2028-05-08", 4, 1)
	period(after.Monthly[5], "2028-05-01", 10, 2) // el mes en curso conserva la meta de su inicio
	period(chart("2028-06-01").Monthly[5], "2028-06-01", 0, 0)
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
		tracked, err := repo.List(ctx, user, "2028-04-30", false)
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
