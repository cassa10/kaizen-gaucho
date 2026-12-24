// Package dailyplan tiene los casos de uso del plan del día (RN-35). Depende solo de domain y ports.
package dailyplan

import (
	"context"
	"fmt"
	"time"

	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/dailyplan"
	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/kanban"
	"github.com/cassa10/kaizen-gaucho/backend/internal/ports/inbound"
	"github.com/cassa10/kaizen-gaucho/backend/internal/ports/outbound"
)

// Service implementa inbound.DailyPlans.
type Service struct {
	repo  outbound.DailyPlanRepository
	ids   outbound.IDGenerator
	clock outbound.Clock
}

var _ inbound.DailyPlans = (*Service)(nil)

func NewService(repo outbound.DailyPlanRepository, ids outbound.IDGenerator, clock outbound.Clock) *Service {
	return &Service{repo: repo, ids: ids, clock: clock}
}

// Get devuelve el plan de la fecha con sus acciones. Sin plan guardado devuelve el vacío. El vencimiento de cada acción se mide contra hoy del usuario, no contra la fecha del plan (ADR-0011).
func (s *Service) Get(ctx context.Context, userID, date string) (dailyplan.View, error) {
	if err := dailyplan.ValidateDate(date); err != nil {
		return dailyplan.View{}, err
	}
	local, err := s.localNow(ctx, userID)
	if err != nil {
		return dailyplan.View{}, err
	}
	loc := local.Location()
	plan, err := s.repo.GetPlan(ctx, userID, date)
	if err != nil {
		return dailyplan.View{}, fmt.Errorf("leer plan: %w", err)
	}
	found, err := s.repo.PlanActions(ctx, userID, plan.ActionIDs())
	if err != nil {
		return dailyplan.View{}, fmt.Errorf("leer acciones del plan: %w", err)
	}
	return dailyplan.NewView(plan, found, local.Format(time.DateOnly), loc), nil
}

// Put reemplaza el plan de la fecha. Valida en orden: fecha, que sea hoy o mañana del usuario, las reglas del plan (con el máximo de secundarias del usuario, max_secondaries) y que las acciones se puedan planear (las que ya estaban en el plan guardado se mantienen aunque estén hechas). El id del plan es el del primer guardado: el repo conserva el que ya tenía. Las acciones nuevas en el plan quedan con action_date = inicio de la fecha del plan en la zona del usuario (RN-53, ADR-0014).
func (s *Service) Put(ctx context.Context, userID, date string, input inbound.DailyPlanInput) (dailyplan.View, error) {
	if err := dailyplan.ValidateDate(date); err != nil {
		return dailyplan.View{}, err
	}
	local, err := s.localNow(ctx, userID)
	if err != nil {
		return dailyplan.View{}, err
	}
	loc := local.Location()
	if err := dailyplan.EditableDate(date, local, loc); err != nil {
		return dailyplan.View{}, err
	}
	plan := dailyplan.Plan{Date: date, RockID: input.RockID, SecondaryIDs: input.SecondaryIDs, Ritual: input.Ritual}
	maxSecondaries, err := s.repo.MaxSecondaries(ctx, userID)
	if err != nil {
		return dailyplan.View{}, fmt.Errorf("leer máximo de secundarias: %w", err)
	}
	if err := plan.Validate(maxSecondaries); err != nil {
		return dailyplan.View{}, err
	}
	actionDate, err := kanban.StartOfDay(date, loc)
	if err != nil {
		return dailyplan.View{}, fmt.Errorf("inicio del día del plan: %w", err)
	}
	saved, err := s.repo.GetPlan(ctx, userID, date)
	if err != nil {
		return dailyplan.View{}, fmt.Errorf("leer plan: %w", err)
	}
	found, err := s.repo.PlanActions(ctx, userID, plan.ActionIDs())
	if err != nil {
		return dailyplan.View{}, fmt.Errorf("leer acciones del plan: %w", err)
	}
	if err := plan.CheckPlannable(saved, found); err != nil {
		return dailyplan.View{}, err
	}
	if plan.ID, err = s.ids.New(); err != nil {
		return dailyplan.View{}, fmt.Errorf("generar id: %w", err)
	}
	if err := s.repo.SavePlan(ctx, userID, plan, actionDate); err != nil {
		return dailyplan.View{}, fmt.Errorf("guardar plan: %w", err)
	}
	// Se releen: el guardado fija la fecha de las nuevas (RN-53) y mueve la Roca a su contexto (RN-52).
	found, err = s.repo.PlanActions(ctx, userID, plan.ActionIDs())
	if err != nil {
		return dailyplan.View{}, fmt.Errorf("releer acciones del plan: %w", err)
	}
	return dailyplan.NewView(plan, found, local.Format(time.DateOnly), loc), nil
}

// localNow es el reloj en la zona de users.timezone, con la misma regla que kanban.Service.todayDate: una zona que no carga es error, no se pasa a UTC. "" y "Local" no son IANA: LoadLocation las da por UTC o por el reloj del servidor, así que se rechazan antes.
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
