// Package settings tiene los casos de uso de las preferencias del usuario (RN-39 y RN-40). Depende solo de domain y ports.
package settings

import (
	"context"
	"fmt"

	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/settings"
	"github.com/cassa10/kaizen-gaucho/backend/internal/ports/inbound"
	"github.com/cassa10/kaizen-gaucho/backend/internal/ports/outbound"
)

// Service implementa inbound.Settings.
type Service struct {
	repo outbound.SettingsRepository
}

var _ inbound.Settings = (*Service)(nil)

func NewService(repo outbound.SettingsRepository) *Service {
	return &Service{repo: repo}
}

func (s *Service) Get(ctx context.Context, userID string) (settings.Settings, error) {
	st, err := s.repo.Get(ctx, userID)
	if err != nil {
		return settings.Settings{}, fmt.Errorf("leer preferencias: %w", err)
	}
	return st, nil
}

// Save valida la Revisión semanal y el enlace antes de tocar la base: si algo no pasa, no se guarda nada.
func (s *Service) Save(ctx context.Context, userID string, in inbound.SettingsInput) (settings.Settings, error) {
	if in.WeeklyReview != nil {
		if err := in.WeeklyReview.Validate(); err != nil {
			return settings.Settings{}, err
		}
	}
	url, err := settings.NormalizeNotebookLMURL(in.NotebookLMURL)
	if err != nil {
		return settings.Settings{}, err
	}
	st := settings.Settings{DefaultSegmentID: in.DefaultSegmentID, WeeklyReview: in.WeeklyReview, NotebookLMURL: url}
	if err := s.repo.Save(ctx, userID, st); err != nil {
		return settings.Settings{}, fmt.Errorf("guardar preferencias: %w", err)
	}
	return st, nil
}
