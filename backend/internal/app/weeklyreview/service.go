// Package weeklyreview tiene los casos de uso de la revisión semanal (RN-48 a RN-50). Depende solo de domain y ports.
package weeklyreview

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/kanban"
	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/weeklyreview"
	"github.com/cassa10/kaizen-gaucho/backend/internal/ports/inbound"
	"github.com/cassa10/kaizen-gaucho/backend/internal/ports/outbound"
)

// Service implementa inbound.WeeklyReviews.
type Service struct {
	repo  outbound.WeeklyReviewRepository
	ids   outbound.IDGenerator
	clock outbound.Clock
}

var _ inbound.WeeklyReviews = (*Service)(nil)

func NewService(repo outbound.WeeklyReviewRepository, ids outbound.IDGenerator, clock outbound.Clock) *Service {
	return &Service{repo: repo, ids: ids, clock: clock}
}

// List devuelve las revisiones guardadas y las semanas actual y próxima del usuario: hoy en su zona horaria y el día de su Revisión semanal (RN-48).
func (s *Service) List(ctx context.Context, userID string, currentOnly bool) (inbound.WeeklyReviewList, error) {
	current, next, err := s.weeks(ctx, userID)
	if err != nil {
		return inbound.WeeklyReviewList{}, err
	}
	reviews, err := s.repo.ListReviews(ctx, userID, current, next, currentOnly)
	if err != nil {
		return inbound.WeeklyReviewList{}, fmt.Errorf("listar revisiones: %w", err)
	}
	return inbound.WeeklyReviewList{CurrentWeekStart: current, NextWeekStart: next, Reviews: reviews}, nil
}

// Put reemplaza la revisión de la semana. Valida en orden: fecha, que sea la semana actual o la próxima del usuario (RN-49) y las metas (RN-50). Guarda los títulos sin los espacios de los extremos. Devuelve la semana releída del repo, con los ids de meta persistidos y el título y estado de las acciones vinculadas.
func (s *Service) Put(ctx context.Context, userID, weekStart string, in inbound.WeeklyReviewInput) (weeklyreview.Review, error) {
	if _, err := time.Parse(time.DateOnly, weekStart); err != nil {
		return weeklyreview.Review{}, weeklyreview.ErrInvalidWeekStart
	}
	current, _, err := s.weeks(ctx, userID)
	if err != nil {
		return weeklyreview.Review{}, err
	}
	if !weeklyreview.EditableWeek(weekStart, current) {
		return weeklyreview.Review{}, weeklyreview.ErrWeekNotEditable
	}
	if err := weeklyreview.Validate(in.Goals); err != nil {
		return weeklyreview.Review{}, err
	}
	goals := make([]weeklyreview.Goal, len(in.Goals))
	for i, g := range in.Goals {
		g.Title = strings.TrimSpace(g.Title)
		goals[i] = g
	}
	review := weeklyreview.Review{WeekStart: weekStart, Checklist: in.Checklist, Goals: goals}
	if review.ID, err = s.ids.New(); err != nil {
		return weeklyreview.Review{}, fmt.Errorf("generar id: %w", err)
	}
	if err := s.repo.Upsert(ctx, userID, review); err != nil {
		return weeklyreview.Review{}, fmt.Errorf("guardar revisión: %w", err)
	}
	// La relectura va después del commit: si falla, la revisión ya quedó guardada, y un guardado simultáneo de la misma semana puede ser el que se devuelve.
	saved, err := s.repo.ListReviews(ctx, userID, weekStart, weekStart, true)
	if err != nil {
		return weeklyreview.Review{}, fmt.Errorf("leer revisión guardada: %w", err)
	}
	if len(saved) == 0 {
		return weeklyreview.Review{}, kanban.ErrNotFound
	}
	return saved[0], nil
}

// weeks calcula el inicio de la semana actual y de la próxima del usuario. La próxima es 7 días después: se suma sobre la fecha de calendario, no sobre el instante, así el cambio horario no la mueve.
func (s *Service) weeks(ctx context.Context, userID string) (current, next string, err error) {
	local, err := s.localNow(ctx, userID)
	if err != nil {
		return "", "", err
	}
	weekday, err := s.repo.ReviewWeekday(ctx, userID)
	if err != nil {
		return "", "", fmt.Errorf("leer día de la revisión: %w", err)
	}
	y, m, d := local.Date()
	inAWeek := time.Date(y, m, d+7, 0, 0, 0, 0, time.UTC).Format(time.DateOnly)
	return weeklyreview.WeekStart(local.Format(time.DateOnly), weekday), weeklyreview.WeekStart(inAWeek, weekday), nil
}

// localNow es el reloj en la zona de users.timezone, con la misma regla que dailyplan.Service.localNow: una zona que no carga es error, no se pasa a UTC. "" y "Local" no son IANA: LoadLocation las da por UTC o por el reloj del servidor, así que se rechazan antes.
func (s *Service) localNow(ctx context.Context, userID string) (time.Time, error) {
	tz, err := s.repo.UserTimezone(ctx, userID)
	if err != nil {
		return time.Time{}, fmt.Errorf("leer zona horaria: %w", err)
	}
	if tz == "" || tz == "Local" {
		return time.Time{}, fmt.Errorf("zona horaria %q no es IANA", tz)
	}
	loc, err := time.LoadLocation(tz)
	if err != nil {
		return time.Time{}, fmt.Errorf("cargar zona horaria %q: %w", tz, err)
	}
	return s.clock.Now().In(loc), nil
}
