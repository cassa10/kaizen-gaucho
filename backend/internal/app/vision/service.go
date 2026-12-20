// Package vision permite consultar las visiones de la cuenta y editar la vigente.
package vision

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/vision"
	"github.com/cassa10/kaizen-gaucho/backend/internal/ports/outbound"
)

type Service struct {
	repo  outbound.VisionRepository
	clock outbound.Clock
}

func NewService(repo outbound.VisionRepository, clock outbound.Clock) *Service {
	return &Service{repo: repo, clock: clock}
}

func (s *Service) localNow(ctx context.Context, userID string) (time.Time, error) {
	tz, err := s.repo.UserTimezone(ctx, userID)
	if err != nil {
		return time.Time{}, err
	}
	if tz == "" || tz == "Local" {
		return time.Time{}, fmt.Errorf("zona horaria inválida: %q", tz)
	}
	loc, err := time.LoadLocation(tz)
	if err != nil {
		return time.Time{}, fmt.Errorf("cargar zona horaria: %w", err)
	}
	return s.clock.Now().In(loc), nil
}

func (s *Service) Current(ctx context.Context, userID string) (vision.Annual, error) {
	now, err := s.localNow(ctx, userID)
	if err != nil {
		return vision.Annual{}, err
	}
	v, err := s.repo.Get(ctx, userID, now.Year())
	if err != nil {
		return vision.Annual{}, err
	}
	if !v.UpdatedAt.IsZero() {
		v.UpdatedAt = v.UpdatedAt.In(now.Location())
	}
	if v.Text == "" && now.Month() >= time.March {
		previous, err := s.repo.Get(ctx, userID, now.Year()-1)
		if err != nil {
			return vision.Annual{}, err
		}
		v.RenewalDue = previous.Text != ""
	}
	return v, nil
}

func (s *Service) History(ctx context.Context, userID string) ([]vision.Annual, error) {
	now, err := s.localNow(ctx, userID)
	if err != nil {
		return nil, err
	}
	return s.repo.ListBefore(ctx, userID, now.Year())
}

func (s *Service) Put(ctx context.Context, userID string, year int, text string) (vision.Annual, error) {
	now, err := s.localNow(ctx, userID)
	if err != nil {
		return vision.Annual{}, err
	}
	if year != now.Year() {
		return vision.Annual{}, vision.ErrWrongYear
	}
	text = strings.TrimSpace(text)
	if text == "" || strings.ContainsRune(text, 0) {
		return vision.Annual{}, vision.ErrInvalidText
	}
	v := vision.Annual{Year: year, Text: text, UpdatedAt: now}
	if err := s.repo.Upsert(ctx, userID, v); err != nil {
		return vision.Annual{}, err
	}
	return v, nil
}
