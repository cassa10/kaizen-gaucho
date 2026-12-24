// Package resource administra los recursos de referencia de la cuenta.
package resource

import (
	"context"

	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/resource"
	"github.com/cassa10/kaizen-gaucho/backend/internal/ports/outbound"
)

type Service struct{ repo outbound.ResourceRepository }

func NewService(repo outbound.ResourceRepository) *Service { return &Service{repo: repo} }

func (s *Service) List(ctx context.Context, userID string) ([]resource.Resource, error) {
	return s.repo.List(ctx, userID)
}

// Save crea el recurso si r.ID está vacío y, si no, reemplaza su nombre y descripción sin tocar el archivado.
func (s *Service) Save(ctx context.Context, userID string, r resource.Resource) (resource.Resource, error) {
	valid, err := r.Validate()
	if err != nil {
		return resource.Resource{}, err
	}
	return s.repo.Save(ctx, userID, valid)
}

func (s *Service) Delete(ctx context.Context, userID, id string) error {
	return s.repo.Delete(ctx, userID, id)
}

func (s *Service) Archive(ctx context.Context, userID, id string) error {
	return s.repo.Archive(ctx, userID, id)
}

func (s *Service) Unarchive(ctx context.Context, userID, id string) error {
	return s.repo.Unarchive(ctx, userID, id)
}
