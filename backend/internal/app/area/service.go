// Package area administra las áreas de responsabilidad de la cuenta.
package area

import (
	"context"

	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/area"
	"github.com/cassa10/kaizen-gaucho/backend/internal/ports/outbound"
)

type Service struct{ repo outbound.AreaRepository }

func NewService(repo outbound.AreaRepository) *Service { return &Service{repo: repo} }

func (s *Service) List(ctx context.Context, userID string) ([]area.Area, error) {
	return s.repo.List(ctx, userID)
}

func (s *Service) Save(ctx context.Context, userID string, a area.Area) (area.Area, error) {
	valid, err := a.Validate()
	if err != nil {
		return area.Area{}, err
	}
	return s.repo.Save(ctx, userID, valid)
}

func (s *Service) Delete(ctx context.Context, userID, id string) error {
	return s.repo.Delete(ctx, userID, id)
}
