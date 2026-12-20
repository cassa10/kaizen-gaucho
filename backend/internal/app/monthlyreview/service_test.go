package monthlyreview

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/settings"
)

type clockAt struct{ at time.Time }

func (c *clockAt) Now() time.Time { return c.at }

type repoStub struct {
	schedule                          Schedule
	saved                             []Review
	scheduleErr, reviewsErr, writeErr error
	writes                            int
}

func (r *repoStub) Schedule(context.Context, string) (Schedule, error) {
	return r.schedule, r.scheduleErr
}

func (r *repoStub) Reviews(context.Context, string) ([]Review, error) {
	return r.saved, r.reviewsErr
}

func (r *repoStub) Advance(_ context.Context, _ string, review Review) (Review, error) {
	r.writes++
	if r.writeErr != nil {
		return Review{}, r.writeErr
	}
	for i, saved := range r.saved {
		if saved.MonthStart == review.MonthStart {
			r.saved[i] = review
			return review, nil
		}
	}
	r.saved = append(r.saved, review)
	return review, nil
}

func TestListBecomesDueAtAccountDayAndTime(t *testing.T) {
	ctx := context.Background()
	day, sunday := 1, time.Sunday
	for _, tc := range []struct {
		name   string
		rule   settings.MonthlyReview
		month  time.Time
		dueUTC time.Time
		zone   string
	}{
		{"día fijo cruza el día UTC", settings.MonthlyReview{Kind: settings.MonthlyKindDay, Day: &day, Time: "23:59"},
			time.Date(2028, 3, 1, 0, 0, 0, 0, time.UTC), time.Date(2028, 3, 2, 2, 59, 0, 0, time.UTC), "America/Argentina/Buenos_Aires"},
		{"último domingo", settings.MonthlyReview{Kind: settings.MonthlyKindLastWeekday, Weekday: &sunday, Time: "11:30"},
			time.Date(2028, 2, 1, 0, 0, 0, 0, time.UTC), time.Date(2028, 2, 27, 14, 30, 0, 0, time.UTC), "America/Argentina/Buenos_Aires"},
		{"último día bisiesto", settings.MonthlyReview{Kind: settings.MonthlyKindLastDay, Time: "23:59"},
			time.Date(2028, 2, 1, 0, 0, 0, 0, time.UTC), time.Date(2028, 3, 1, 2, 59, 0, 0, time.UTC), "America/Argentina/Buenos_Aires"},
		{"hora salteada", settings.MonthlyReview{Kind: settings.MonthlyKindLastWeekday, Weekday: &sunday, Time: "02:30"},
			time.Date(2028, 3, 1, 0, 0, 0, 0, time.UTC), time.Date(2028, 3, 26, 1, 0, 0, 0, time.UTC), "Europe/Madrid"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := &repoStub{schedule: Schedule{Timezone: tc.zone, Since: tc.month, Rule: &tc.rule}}
			clock := &clockAt{tc.dueUTC.Add(-time.Second)}
			s := NewService(r, clock)
			month := tc.month.Format(time.DateOnly)
			if got, err := s.List(ctx, "a"); err != nil || !got.Configured || got.CurrentMonth != month || len(got.Reviews) != 0 {
				t.Fatalf("antes de la hora: %+v %v", got, err)
			}
			if _, err := s.Put(ctx, "a", month, 1); !errors.Is(err, ErrNotDue) {
				t.Fatal(err)
			}
			clock.at = tc.dueUTC
			if got, err := s.List(ctx, "a"); err != nil || !reflect.DeepEqual(got.Reviews, []Review{{MonthStart: month}}) {
				t.Fatalf("a la hora: %+v %v", got, err)
			}
		})
	}
}

func TestRepeatedHourDoesNotTakeBackPendingReview(t *testing.T) {
	sunday := time.Sunday
	month := time.Date(2028, 10, 1, 0, 0, 0, 0, time.UTC)
	r := &repoStub{schedule: Schedule{
		Timezone: "Europe/Madrid", Since: month, Rule: &settings.MonthlyReview{Kind: settings.MonthlyKindLastWeekday, Weekday: &sunday, Time: "02:30"},
	}}
	// Ya pasó 02:30 en horario de verano, aunque ahora sean de nuevo las 02:00.
	s := NewService(r, &clockAt{time.Date(2028, 10, 29, 1, 0, 0, 0, time.UTC)})
	if got, err := s.List(context.Background(), "a"); err != nil || len(got.Reviews) != 1 {
		t.Fatal(got, err)
	}
}

func TestProgressSurvivesMonthChangeAndScheduleRemoval(t *testing.T) {
	ctx := context.Background()
	jan := time.Date(2028, 1, 1, 0, 0, 0, 0, time.UTC)
	const feb = "2028-02-01"
	const march = "2028-03-01"
	r := &repoStub{schedule: Schedule{Timezone: "UTC", Since: jan, Rule: &settings.MonthlyReview{Kind: settings.MonthlyKindLastDay, Time: "20:00"}}}
	clock := &clockAt{time.Date(2028, 2, 29, 22, 0, 0, 0, time.UTC)}
	s := NewService(r, clock)
	if got, err := s.Put(ctx, "a", feb, 2); err != nil || got.StepsCompleted != 2 {
		t.Fatal(got, err)
	}
	clock.at = time.Date(2028, 3, 31, 20, 0, 0, 0, time.UTC)
	list, err := s.List(ctx, "a")
	want := []Review{{MonthStart: "2028-01-01"}, {MonthStart: feb, StepsCompleted: 2}, {MonthStart: march}}
	if err != nil || list.CurrentMonth != march || !reflect.DeepEqual(list.Reviews, want) {
		t.Fatal(list, err)
	}
	r.schedule.Rule = nil
	if got, err := s.List(ctx, "a"); err != nil || got.Configured || !reflect.DeepEqual(got.Reviews, want[1:2]) {
		t.Fatal(got, err)
	}
	if got, err := s.Put(ctx, "a", feb, TotalSteps); err != nil || got.StepsCompleted != TotalSteps {
		t.Fatal(got, err)
	}
	if got, err := s.Put(ctx, "a", feb, 2); err != nil || got.StepsCompleted != TotalSteps || r.writes != 2 {
		t.Fatal(got, err, r.writes)
	}
}

func TestValidationAndRepositoryErrors(t *testing.T) {
	ctx := context.Background()
	r := &repoStub{schedule: Schedule{Timezone: "UTC"}}
	s := NewService(r, &clockAt{})
	const month = "2028-02-01"
	for _, bad := range []string{"2028-02", "2028-02-02", "0000-01-01"} {
		if _, err := s.Put(ctx, "a", bad, 1); !errors.Is(err, ErrInvalidMonth) {
			t.Fatal(err)
		}
	}
	for _, steps := range []int{-1, 0, TotalSteps + 1} {
		if _, err := s.Put(ctx, "a", month, steps); !errors.Is(err, ErrInvalidProgress) {
			t.Fatal(err)
		}
	}
	for _, tz := range []string{"", "Local", "zona-inexistente"} {
		r.schedule.Timezone = tz
		if _, err := s.List(ctx, "a"); err == nil {
			t.Fatalf("aceptó zona %q", tz)
		}
	}
	r.schedule.Timezone = "UTC"
	failure := errors.New("base no disponible")
	r.scheduleErr = failure
	if _, err := s.List(ctx, "a"); !errors.Is(err, failure) {
		t.Fatal(err)
	}
	r.scheduleErr, r.reviewsErr = nil, failure
	if _, err := s.Put(ctx, "a", month, 1); !errors.Is(err, failure) {
		t.Fatal(err)
	}
	r.reviewsErr, r.writeErr = nil, failure
	r.saved = []Review{{MonthStart: month, StepsCompleted: 1}}
	if _, err := s.Put(ctx, "a", month, 2); !errors.Is(err, failure) {
		t.Fatal(err)
	}
}
