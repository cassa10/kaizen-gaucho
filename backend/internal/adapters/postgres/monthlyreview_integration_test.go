//go:build integration

package postgres

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/cassa10/kaizen-gaucho/backend/internal/app/monthlyreview"
	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/identidad"
	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/settings"
	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/weeklyreview"
)

func TestMonthlyReviewOwnershipAndWeeklyIndependence(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	a, b := e.newUser(identidad.RoleMember), e.newUser(identidad.RoleMember)
	repo := NewMonthlyReviewRepository(e.pool)
	prefs := NewSettingsRepository(e.pool)
	weekly := newWeeklyReviewRepo(e)
	day, friday := 1, time.Friday
	pref := settings.Settings{
		MonthlyReview:  &settings.MonthlyReview{Kind: settings.MonthlyKindDay, Day: &day, Time: "00:00"},
		WeeklyReview:   &settings.WeeklyReview{Weekday: friday, Time: "18:30"},
		MaxSecondaries: settings.DefaultMaxSecondaries,
	}
	if err := prefs.Save(ctx, a.ID, pref, nil, nil); err != nil {
		t.Fatal(err)
	}
	schedule, err := repo.Schedule(ctx, a.ID)
	if err != nil || schedule.Rule == nil || schedule.Since.Day() != 1 || !reflect.DeepEqual(schedule.Rule, pref.MonthlyReview) {
		t.Fatal(schedule, err)
	}
	// Una edición de preferencias conserva el primer mes en vez de mover la agenda.
	pref.NotebookLMURL = ptr(notebookURL)
	if err := prefs.Save(ctx, a.ID, pref, nil, nil); err != nil {
		t.Fatal(err)
	}
	if next, err := repo.Schedule(ctx, a.ID); err != nil || !next.Since.Equal(schedule.Since) {
		t.Fatal(next, err)
	}
	period := schedule.Since
	month := period.Format(time.DateOnly)
	svc := monthlyreview.NewService(repo, visionClock{period.AddDate(0, 1, 1)})
	entry := weeklyreview.Review{ID: e.newID(), WeekStart: month, Checklist: weeklyreview.Checklist{InboxEmpty: true}, Goals: []weeklyreview.Goal{}}
	if err := weekly.Upsert(ctx, a.ID, entry); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Put(ctx, a.ID, month, 3); err != nil {
		t.Fatal(err)
	}
	if list, err := svc.List(ctx, b.ID); err != nil || list.Configured || len(list.Reviews) > 0 {
		t.Fatal(list, err)
	}
	if _, err := svc.Put(ctx, b.ID, month, 5); !errors.Is(err, monthlyreview.ErrNotDue) {
		t.Fatalf("la cuenta B pudo avanzar el mes de A: %v", err)
	}
	if err := prefs.Save(ctx, b.ID, pref, nil, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Put(ctx, b.ID, month, 1); err != nil {
		t.Fatal(err)
	}
	if got, err := repo.Advance(ctx, a.ID, monthlyreview.Review{MonthStart: month, StepsCompleted: 2}); err != nil || got.StepsCompleted != 3 {
		t.Fatalf("escritura vieja retrocedió el avance: %+v %v", got, err)
	}
	if got, err := svc.Put(ctx, a.ID, month, 5); err != nil || got.StepsCompleted != 5 {
		t.Fatal(got, err)
	}
	if got, err := repo.Reviews(ctx, b.ID); err != nil || !reflect.DeepEqual(got, []monthlyreview.Review{{MonthStart: month, StepsCompleted: 1}}) {
		t.Fatal(got, err)
	}
	if got, err := weekly.ListReviews(ctx, a.ID, month, period.AddDate(0, 0, 7).Format(time.DateOnly), true); err != nil || !reflect.DeepEqual(got, []weeklyreview.Review{entry}) {
		t.Fatal(got, err)
	}
	if got, err := prefs.Get(ctx, a.ID); err != nil || !reflect.DeepEqual(got.WeeklyReview, pref.WeeklyReview) {
		t.Fatal(got, err)
	}
}
