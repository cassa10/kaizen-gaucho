package habit

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/habit"
	"github.com/cassa10/kaizen-gaucho/backend/internal/ports/outbound"
)

var ErrDayChanged = errors.New("habit: cambió el día de la cuenta")

type repository interface {
	UserTimezone(ctx context.Context, userID string) (string, error)
	List(ctx context.Context, userID, date string, archived bool) ([]habit.Tracking, error)
	Create(ctx context.Context, userID string, h habit.Habit) (habit.Habit, error)
	Update(ctx context.Context, userID, date string, h habit.Habit) error
	Archive(ctx context.Context, userID, id, date string) error
	Unarchive(ctx context.Context, userID, id, date string) error
	Delete(ctx context.Context, userID, id string) error
	SetCompletion(ctx context.Context, userID, id, date string, completed bool) error
	Progress(ctx context.Context, userID, id, date string) (habit.Progress, error)
}

type Today struct {
	Date   string
	Habits []habit.Tracking
}

type Service struct {
	repo  repository
	clock outbound.Clock
}

func NewService(repo repository, clock outbound.Clock) *Service {
	return &Service{repo: repo, clock: clock}
}

func (s *Service) List(ctx context.Context, userID string, archived bool) (Today, error) {
	date, err := s.localDate(ctx, userID)
	if err != nil {
		return Today{}, err
	}
	habits, err := s.repo.List(ctx, userID, date, archived)
	return Today{Date: date, Habits: habits}, err
}

func (s *Service) Progress(ctx context.Context, userID, id string) (habit.Progress, error) {
	date, err := s.localDate(ctx, userID)
	if err != nil {
		return habit.Progress{}, err
	}
	return s.repo.Progress(ctx, userID, id, date)
}

func (s *Service) SetToday(ctx context.Context, userID, id, date string, completed bool) error {
	today, err := s.localDate(ctx, userID)
	if err != nil {
		return err
	}
	// Un toque o un reintento desde un listado viejo no debe tocar otro día.
	if date != today {
		return ErrDayChanged
	}
	return s.repo.SetCompletion(ctx, userID, id, today, completed)
}

func (s *Service) localDate(ctx context.Context, userID string) (string, error) {
	tz, err := s.repo.UserTimezone(ctx, userID)
	if err != nil {
		return "", err
	}
	if tz == "" || tz == "Local" {
		return "", fmt.Errorf("zona horaria %q no es IANA", tz)
	}
	loc, err := time.LoadLocation(tz)
	if err != nil {
		return "", fmt.Errorf("cargar zona horaria %q: %w", tz, err)
	}
	return s.clock.Now().In(loc).Format(time.DateOnly), nil
}

func (s *Service) Update(ctx context.Context, userID string, h habit.Habit) error {
	valid, err := h.Validate()
	if err != nil {
		return err
	}
	date, err := s.localDate(ctx, userID)
	if err != nil {
		return err
	}
	return s.repo.Update(ctx, userID, date, valid)
}

func (s *Service) Archive(ctx context.Context, userID, id string) error {
	date, err := s.localDate(ctx, userID)
	if err != nil {
		return err
	}
	return s.repo.Archive(ctx, userID, id, date)
}

func (s *Service) Unarchive(ctx context.Context, userID, id string) error {
	date, err := s.localDate(ctx, userID)
	if err != nil {
		return err
	}
	return s.repo.Unarchive(ctx, userID, id, date)
}

func (s *Service) Delete(ctx context.Context, userID, id string) error {
	return s.repo.Delete(ctx, userID, id)
}

func (s *Service) Create(ctx context.Context, userID string, h habit.Habit) (habit.Habit, error) {
	valid, err := h.Validate()
	if err != nil {
		return habit.Habit{}, err
	}
	return s.repo.Create(ctx, userID, valid)
}
