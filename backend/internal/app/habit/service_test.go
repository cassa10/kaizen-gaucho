package habit

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/habit"
)

type memoryRepo struct {
	byUser   map[string][]habit.Habit
	zones    map[string]string
	lastDate string
	writes   []completion
}

type completion struct {
	user, id, date string
	done           bool
}

type testClock struct{ now time.Time }

func (c *testClock) Now() time.Time { return c.now }

func (r *memoryRepo) UserTimezone(_ context.Context, userID string) (string, error) {
	zone, ok := r.zones[userID]
	if !ok {
		return "", habit.ErrNotFound
	}
	return zone, nil
}

func (r *memoryRepo) List(_ context.Context, userID, date string) ([]habit.Tracking, error) {
	r.lastDate = date
	var items []habit.Tracking
	for _, h := range r.byUser[userID] {
		items = append(items, habit.Tracking{Habit: h})
	}
	return items, nil
}

func (r *memoryRepo) Progress(_ context.Context, user, id, date string) (habit.Progress, error) {
	r.lastDate = date
	for _, h := range r.byUser[user] {
		if h.ID == id {
			return habit.Progress{HasRecords: true}, nil
		}
	}
	return habit.Progress{}, habit.ErrNotFound
}

func (r *memoryRepo) SetCompletion(_ context.Context, userID, id, date string, done bool) error {
	r.writes = append(r.writes, completion{userID, id, date, done})
	return nil
}

func (r *memoryRepo) Create(_ context.Context, userID string, h habit.Habit) (habit.Habit, error) {
	h.ID = "habit-id"
	r.byUser[userID] = append(r.byUser[userID], h)
	return h, nil
}

func TestProgressUsesAccountDay(t *testing.T) {
	ctx := context.Background()
	repo := &memoryRepo{
		byUser: map[string][]habit.Habit{"a": {{ID: "habit"}}},
		zones:  map[string]string{"a": "America/Argentina/Buenos_Aires", "b": "UTC"},
	}
	clock := &testClock{now: time.Date(2028, 5, 1, 2, 59, 0, 0, time.UTC)}
	svc := NewService(repo, clock)

	for _, day := range []string{"2028-04-30", "2028-05-01"} {
		progress, err := svc.Progress(ctx, "a", "habit")
		if err != nil || !progress.HasRecords || repo.lastDate != day {
			t.Fatal(progress, err, repo.lastDate)
		}
		clock.now = clock.now.Add(time.Minute)
	}
	if _, err := svc.Progress(ctx, "b", "habit"); !errors.Is(err, habit.ErrNotFound) {
		t.Fatal(err)
	}
	repo.lastDate = ""
	if _, err := svc.Progress(ctx, "sin-zona", "habit"); err == nil || repo.lastDate != "" {
		t.Fatal(err, repo.lastDate)
	}
}

func TestCreateAndList(t *testing.T) {
	ctx := context.Background()
	repo := &memoryRepo{byUser: make(map[string][]habit.Habit), zones: map[string]string{"a": "UTC"}}
	svc := NewService(repo, &testClock{now: time.Date(2028, 5, 1, 2, 59, 0, 0, time.UTC)})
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
	if err != nil || list.Date != "2028-05-01" || !slices.Equal(list.Habits, []habit.Tracking{{Habit: saved}}) {
		t.Fatal(list, err)
	}
}

func TestTodayFollowsAccountAcrossMidnight(t *testing.T) {
	ctx := context.Background()
	clock := &testClock{now: time.Date(2028, 5, 1, 2, 59, 0, 0, time.UTC)}
	repo := &memoryRepo{zones: map[string]string{"a": "America/Argentina/Buenos_Aires", "b": "Pacific/Kiritimati"}}
	svc := NewService(repo, clock)

	for user, date := range map[string]string{"a": "2028-04-30", "b": "2028-05-01"} {
		list, err := svc.List(ctx, user)
		if err != nil || list.Date != date || repo.lastDate != date {
			t.Fatal(user, list, err, repo.lastDate)
		}
		if err := svc.SetToday(ctx, user, "habit", date, true); err != nil {
			t.Fatal(err)
		}
	}
	clock.now = clock.now.Add(time.Minute)
	if err := svc.SetToday(ctx, "a", "habit", "2028-04-30", true); !errors.Is(err, ErrDayChanged) {
		t.Fatal(err)
	}
	list, err := svc.List(ctx, "a")
	if err != nil || list.Date != "2028-05-01" {
		t.Fatal(list, err)
	}
	if err := svc.SetToday(ctx, "a", "habit", list.Date, false); err != nil {
		t.Fatal(err)
	}
	if len(repo.writes) != 3 || repo.writes[2] != (completion{"a", "habit", "2028-05-01", false}) {
		t.Fatal(repo.writes)
	}
}

func TestTodayRejectsMissingOrInvalidTimezone(t *testing.T) {
	ctx := context.Background()
	repo := &memoryRepo{zones: map[string]string{"empty": "", "local": "Local", "invalid": "No/Existe"}}
	svc := NewService(repo, &testClock{})
	for _, user := range []string{"missing", "empty", "local", "invalid"} {
		if list, err := svc.List(ctx, user); err == nil || list.Date != "" {
			t.Fatal(user, list, err)
		}
		if err := svc.SetToday(ctx, user, "habit", "2028-04-30", true); err == nil {
			t.Fatal(user, err)
		}
	}
	if repo.lastDate != "" || len(repo.writes) != 0 {
		t.Fatal(repo.lastDate, repo.writes)
	}
}
