package habit

import (
	"context"

	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/habit"
)

type repository interface {
	List(ctx context.Context, userID string) ([]habit.Habit, error)
	Create(ctx context.Context, userID string, h habit.Habit) (habit.Habit, error)
}

type Service struct{ repo repository }

func NewService(repo repository) *Service { return &Service{repo: repo} }

func (s *Service) List(ctx context.Context, userID string) ([]habit.Habit, error) {
	return s.repo.List(ctx, userID)
}

func (s *Service) Create(ctx context.Context, userID string, h habit.Habit) (habit.Habit, error) {
	valid, err := h.Validate()
	if err != nil {
		return habit.Habit{}, err
	}
	return s.repo.Create(ctx, userID, valid)
}
