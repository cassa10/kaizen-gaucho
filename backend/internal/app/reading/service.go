// Package reading administra las lecturas de la cuenta.
package reading

import (
	"context"

	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/reading"
	"github.com/cassa10/kaizen-gaucho/backend/internal/ports/outbound"
)

type Service struct{ repo outbound.ReadingRepository }

func NewService(repo outbound.ReadingRepository) *Service { return &Service{repo: repo} }

func (s *Service) List(ctx context.Context, userID string) ([]reading.Reading, error) {
	return s.repo.List(ctx, userID)
}

// Save crea la lectura si r.ID está vacío y, si no, reemplaza todos sus datos. Una nueva arranca sin empezar y sin puntaje (RN-69).
func (s *Service) Save(ctx context.Context, userID string, r reading.Reading) (reading.Reading, error) {
	if r.ID == "" {
		r.Status, r.Rating = reading.StatusUnread, nil
	}
	valid, err := r.Validate()
	if err != nil {
		return reading.Reading{}, err
	}
	return s.repo.Save(ctx, userID, valid)
}

func (s *Service) Delete(ctx context.Context, userID, id string) error {
	return s.repo.Delete(ctx, userID, id)
}
