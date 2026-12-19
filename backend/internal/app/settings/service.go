// Package settings tiene los casos de uso de las preferencias del usuario (RN-39, RN-40 y RN-58). Depende solo de domain y ports.
package settings

import (
	"context"
	"fmt"
	"time"

	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/kanban"
	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/settings"
	"github.com/cassa10/kaizen-gaucho/backend/internal/ports/inbound"
	"github.com/cassa10/kaizen-gaucho/backend/internal/ports/outbound"
)

// Service implementa inbound.Settings.
type Service struct {
	repo  outbound.SettingsRepository
	clock outbound.Clock
}

var _ inbound.Settings = (*Service)(nil)

func NewService(repo outbound.SettingsRepository, clock outbound.Clock) *Service {
	return &Service{repo: repo, clock: clock}
}

func (s *Service) Get(ctx context.Context, userID string) (settings.Settings, error) {
	st, err := s.repo.Get(ctx, userID)
	if err != nil {
		return settings.Settings{}, fmt.Errorf("leer preferencias: %w", err)
	}
	return st, nil
}

// Save valida las revisiones semanal y mensual, el enlace y el máximo de secundarias antes de tocar la base: si algo no pasa, no se guarda nada. Sin max_secondaries, review_history_weeks ni Revisión mensual (SetMonthlyReview en false) conserva el guardado. Bajar el máximo por debajo de las secundarias del plan de hoy o de mañana (fechas locales del usuario) responde settings.ErrPlanExceedsMaxSecondaries; los planes pasados no se miran.
func (s *Service) Save(ctx context.Context, userID string, in inbound.SettingsInput) (settings.Settings, error) {
	if in.WeeklyReview != nil {
		if err := in.WeeklyReview.Validate(); err != nil {
			return settings.Settings{}, err
		}
	}
	if in.MonthlyReview != nil {
		if err := in.MonthlyReview.Validate(); err != nil {
			return settings.Settings{}, err
		}
	}
	url, err := settings.NormalizeNotebookLMURL(in.NotebookLMURL)
	if err != nil {
		return settings.Settings{}, err
	}
	if in.MaxSecondaries != nil {
		if err := settings.ValidateMaxSecondaries(*in.MaxSecondaries); err != nil {
			return settings.Settings{}, err
		}
	}
	if n := in.ReviewHistoryWeeks; n != nil && (*n < 1 || *n > 20) {
		return settings.Settings{}, settings.ErrInvalidReviewHistoryWeeks
	}
	var st settings.Settings
	err = s.repo.WithPlanLimitLock(ctx, userID, func(tx outbound.SettingsTx) error {
		cur, err := tx.Get(ctx, userID)
		if err != nil {
			return fmt.Errorf("leer preferencias: %w", err)
		}
		limit := cur.MaxSecondaries
		if in.MaxSecondaries != nil {
			limit = *in.MaxSecondaries
			// Solo bajar el máximo puede dejar un plan por encima: subirlo o igualarlo no revisa los planes.
			if limit < cur.MaxSecondaries {
				if err := s.checkPlans(ctx, tx, userID, limit); err != nil {
					return err
				}
			}
		}
		st = settings.Settings{DefaultSegmentID: in.DefaultSegmentID, WeeklyReview: in.WeeklyReview, MonthlyReview: cur.MonthlyReview, NotebookLMURL: url, MaxSecondaries: limit, ReviewHistoryWeeks: cur.ReviewHistoryWeeks}
		if in.SetMonthlyReview {
			st.MonthlyReview = in.MonthlyReview
		}
		if in.ReviewHistoryWeeks != nil {
			st.ReviewHistoryWeeks = *in.ReviewHistoryWeeks
		}
		if err := tx.Save(ctx, userID, st, in.MaxSecondaries, in.ReviewHistoryWeeks); err != nil {
			return fmt.Errorf("guardar preferencias: %w", err)
		}
		return nil
	})
	if err != nil {
		return settings.Settings{}, err
	}
	return st, nil
}

// checkPlans exige que el plan de hoy y el de mañana, en la zona del usuario, no tengan más de limit secundarias. La zona sigue la regla de dailyplan: una que no es IANA es error, no UTC.
func (s *Service) checkPlans(ctx context.Context, tx outbound.SettingsTx, userID string, limit int) error {
	tz, err := tx.UserTimezone(ctx, userID)
	if err != nil {
		return fmt.Errorf("leer zona horaria: %w", err)
	}
	if tz == "" || tz == "Local" {
		return fmt.Errorf("zona horaria %q no es IANA", tz)
	}
	loc, err := time.LoadLocation(tz)
	if err != nil {
		return fmt.Errorf("cargar zona horaria %q: %w", tz, err)
	}
	now := s.clock.Now()
	for _, date := range []string{kanban.LocalDate(now, loc), kanban.Tomorrow(now, loc)} {
		n, err := tx.PlanSecondaryCount(ctx, userID, date)
		if err != nil {
			return fmt.Errorf("contar secundarias del plan: %w", err)
		}
		if n > limit {
			return settings.ErrPlanExceedsMaxSecondaries
		}
	}
	return nil
}
