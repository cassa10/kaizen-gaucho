// Package monthlyreview guía una revisión por mes local de la cuenta.
package monthlyreview

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"time"

	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/settings"
	"github.com/cassa10/kaizen-gaucho/backend/internal/ports/outbound"
)

const TotalSteps = 5

var (
	ErrInvalidMonth    = errors.New("monthlyreview: fecha de inicio de mes inválida")
	ErrInvalidProgress = errors.New("monthlyreview: avance inválido")
	ErrNotDue          = errors.New("monthlyreview: la revisión todavía no está pendiente")
)

type Schedule struct {
	Timezone string
	Since    time.Time
	Rule     *settings.MonthlyReview
}

type Review struct {
	MonthStart     string `json:"month_start"`
	StepsCompleted int    `json:"steps_completed"`
}

type List struct {
	Configured   bool     `json:"configured"`
	CurrentMonth string   `json:"current_month"`
	Reviews      []Review `json:"reviews"`
}

type repository interface {
	Schedule(ctx context.Context, userID string) (Schedule, error)
	Reviews(ctx context.Context, userID string) ([]Review, error)
	Advance(ctx context.Context, userID string, review Review) (Review, error)
}

type Service struct {
	repo  repository
	clock outbound.Clock
}

func NewService(repo repository, clock outbound.Clock) *Service {
	return &Service{repo: repo, clock: clock}
}

func (s *Service) List(ctx context.Context, userID string) (List, error) {
	schedule, now, err := s.localSchedule(ctx, userID)
	if err != nil {
		return List{}, err
	}
	saved, err := s.repo.Reviews(ctx, userID)
	if err != nil {
		return List{}, err
	}
	current := monthStart(now)
	list := List{
		Configured:   schedule.Rule != nil,
		CurrentMonth: current.Format(time.DateOnly),
		Reviews:      []Review{},
	}
	months := make(map[string]Review, len(saved))
	for _, review := range saved {
		months[review.MonthStart] = review
	}
	if schedule.Rule != nil {
		for month := schedule.Since; !month.After(current); month = month.AddDate(0, 1, 0) {
			if due(*schedule.Rule, month, now) {
				date := month.Format(time.DateOnly)
				if _, exists := months[date]; !exists {
					months[date] = Review{MonthStart: date}
				}
			}
		}
	}
	for _, review := range months {
		list.Reviews = append(list.Reviews, review)
	}
	sort.Slice(list.Reviews, func(i, j int) bool { return list.Reviews[i].MonthStart < list.Reviews[j].MonthStart })
	return list, nil
}

func (s *Service) Put(ctx context.Context, userID, date string, steps int) (Review, error) {
	month, err := time.Parse(time.DateOnly, date)
	if err != nil || month.Day() != 1 || month.Year() < 1 {
		return Review{}, ErrInvalidMonth
	}
	if steps < 1 || steps > TotalSteps {
		return Review{}, ErrInvalidProgress
	}
	list, err := s.List(ctx, userID)
	if err != nil {
		return Review{}, err
	}
	for _, review := range list.Reviews {
		if review.MonthStart == date {
			if steps <= review.StepsCompleted {
				return review, nil
			}
			review.StepsCompleted = steps
			return s.repo.Advance(ctx, userID, review)
		}
	}
	return Review{}, ErrNotDue
}

func (s *Service) localSchedule(ctx context.Context, userID string) (Schedule, time.Time, error) {
	schedule, err := s.repo.Schedule(ctx, userID)
	if err != nil {
		return Schedule{}, time.Time{}, err
	}
	if schedule.Timezone == "" || schedule.Timezone == "Local" {
		return Schedule{}, time.Time{}, fmt.Errorf("zona horaria inválida: %q", schedule.Timezone)
	}
	loc, err := time.LoadLocation(schedule.Timezone)
	if err != nil {
		return Schedule{}, time.Time{}, fmt.Errorf("cargar zona horaria: %w", err)
	}
	return schedule, s.clock.Now().In(loc), nil
}

// Las fechas de período son de calendario. La hora se compara como hora de pared,
// incluso cuando el cambio de horario saltea un minuto o lo hace pasar dos veces.
func monthStart(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, time.UTC)
}

func due(rule settings.MonthlyReview, month, now time.Time) bool {
	last := month.AddDate(0, 1, -1)
	day := last.Day()
	switch rule.Kind {
	case settings.MonthlyKindDay:
		day = *rule.Day
	case settings.MonthlyKindLastWeekday:
		day -= (int(last.Weekday()) - int(*rule.Weekday) + 7) % 7
	}
	date := time.Date(month.Year(), month.Month(), day, 0, 0, 0, 0, time.UTC).Format(time.DateOnly)
	today := now.Format(time.DateOnly)
	if date != today || now.Format("15:04") >= rule.Time {
		return date <= today
	}
	start, _ := now.ZoneBounds()
	beforeChange := start.Add(-time.Nanosecond)
	return beforeChange.Format(time.DateOnly) == today && beforeChange.Format("15:04") >= rule.Time
}
