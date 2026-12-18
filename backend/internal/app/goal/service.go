// Package goal administra los objetivos de la cuenta.
package goal

import (
	"context"

	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/goal"
	"github.com/cassa10/kaizen-gaucho/backend/internal/ports/outbound"
)

type Service struct{ repo outbound.GoalRepository }

func NewService(repo outbound.GoalRepository) *Service { return &Service{repo: repo} }

func (s *Service) List(ctx context.Context, userID string) ([]goal.Goal, error) {
	return s.repo.List(ctx, userID)
}

// Save crea el objetivo si g.ID está vacío y si no lo reemplaza (RN-56).
func (s *Service) Save(ctx context.Context, userID string, g goal.Goal) (goal.Goal, error) {
	valid, err := g.Validate()
	if err != nil {
		return goal.Goal{}, err
	}
	return s.repo.Save(ctx, userID, valid)
}

func (s *Service) Delete(ctx context.Context, userID, id string) error {
	return s.repo.Delete(ctx, userID, id)
}
