// Package reading administra las lecturas y las notas de la cuenta.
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

func (s *Service) ListNotes(ctx context.Context, userID string) ([]reading.Note, error) {
	return s.repo.ListNotes(ctx, userID)
}

// SaveNote crea la nota si n.ID está vacío y, si no, reemplaza sus datos salvo el puntaje. Una nueva arranca sin puntaje (RN-70).
func (s *Service) SaveNote(ctx context.Context, userID string, n reading.Note) (reading.Note, error) {
	if n.ID == "" {
		n.Rating = nil
	}
	valid, err := n.Validate()
	if err != nil {
		return reading.Note{}, err
	}
	return s.repo.SaveNote(ctx, userID, valid)
}

func (s *Service) DeleteNote(ctx context.Context, userID, id string) error {
	return s.repo.DeleteNote(ctx, userID, id)
}

// PlaceNote reemplaza el lugar de una nota (RN-71).
func (s *Service) PlaceNote(ctx context.Context, userID, id string, p reading.Place) (reading.Note, error) {
	if err := p.Validate(); err != nil {
		return reading.Note{}, err
	}
	return s.repo.PlaceNote(ctx, userID, id, p)
}

// Convert pasa una lectura a nota, con cualquier estado (RN-70).
func (s *Service) Convert(ctx context.Context, userID, readingID, comment string) (reading.Note, error) {
	valid, err := reading.ValidateComment(comment)
	if err != nil {
		return reading.Note{}, err
	}
	return s.repo.Convert(ctx, userID, readingID, valid)
}
