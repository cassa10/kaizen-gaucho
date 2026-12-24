// Package kanban tiene los casos de uso del tablero por contexto (E4). Depende solo de domain y ports.
package kanban

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"time"

	// La imagen distroless no trae zoneinfo; el binario lo embebe (ADR-0011).
	_ "time/tzdata"

	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/inbox"
	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/kanban"
	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/reading"
	"github.com/cassa10/kaizen-gaucho/backend/internal/ports/inbound"
	"github.com/cassa10/kaizen-gaucho/backend/internal/ports/outbound"
)

// Service implementa inbound.Kanban.
type Service struct {
	repo  outbound.KanbanRepository
	ids   outbound.IDGenerator
	clock outbound.Clock
}

var _ inbound.Kanban = (*Service)(nil)

// startOfDay es un seam para los tests: ninguna zona IANA dispara su error (±36 h), así que sin él esas ramas no se cubren.
var startOfDay = kanban.StartOfDay

func NewService(repo outbound.KanbanRepository, ids outbound.IDGenerator, clock outbound.Clock) *Service {
	return &Service{repo: repo, ids: ids, clock: clock}
}

// Board arma el tablero: una columna por contexto del usuario, en su orden, con las acciones abiertas que cumplen el filtro. Siembra antes de revisar el filtro: los segmentos por defecto tienen que existir; un filtro ajeno o inexistente responde kanban.ErrNotFound (404) sin listar acciones.
func (s *Service) Board(ctx context.Context, userID string, f kanban.Filter) ([]kanban.Group, error) {
	if err := s.seed(ctx, userID); err != nil {
		return nil, err
	}
	contexts, err := s.repo.ListContexts(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("listar contextos: %w", err)
	}
	if err := s.repo.CheckFilter(ctx, userID, f); err != nil {
		return nil, fmt.Errorf("revisar filtro: %w", err)
	}
	actions, err := s.repo.OpenActions(ctx, userID, f)
	if err != nil {
		return nil, fmt.Errorf("listar acciones: %w", err)
	}
	return kanban.GroupByContext(contexts, actions), nil
}

// Segments lista los segmentos del usuario en su orden. Siembra antes: un usuario nuevo tiene que ver los dos por defecto.
func (s *Service) Segments(ctx context.Context, userID string) ([]inbox.Segment, error) {
	if err := s.seed(ctx, userID); err != nil {
		return nil, err
	}
	segs, err := s.repo.ListSegments(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("listar segmentos: %w", err)
	}
	return segs, nil
}

func (s *Service) Projects(ctx context.Context, userID string, status *inbox.ProjectStatus) ([]inbox.Project, error) {
	projs, err := s.repo.ListProjects(ctx, userID, status)
	if err != nil {
		return nil, fmt.Errorf("listar proyectos: %w", err)
	}
	return projs, nil
}

// ProjectDetail devuelve el proyecto con sus acciones. Lo ajeno o inexistente es inbox.ErrProjectNotFound (RN-19).
func (s *Service) ProjectDetail(ctx context.Context, userID string, projectID string) (inbox.ProjectDetail, error) {
	d, err := s.repo.FindProjectDetail(ctx, userID, projectID)
	if errors.Is(err, kanban.ErrNotFound) {
		return inbox.ProjectDetail{}, inbox.ErrProjectNotFound
	}
	if err != nil {
		return inbox.ProjectDetail{}, fmt.Errorf("buscar proyecto: %w", err)
	}
	return d, nil
}

// UpdateProjectStatus cambia el estado del proyecto. El sello lo pone el repo después de bloquear el proyecto. Lo ajeno o inexistente es inbox.ErrProjectNotFound (RN-19); el cierre bloqueado (RN-31) sube tal cual, envuelto, como kanban.OpenActionsError.
func (s *Service) UpdateProjectStatus(ctx context.Context, userID string, projectID string, status inbox.ProjectStatus, closeOpen bool, moves []reading.NoteMove) (inbox.Project, error) {
	if err := reading.ValidateMoves(moves); err != nil {
		return inbox.Project{}, err
	}
	if len(moves) > 0 && !kanban.IsClosing(status) {
		return inbox.Project{}, reading.ErrNoteMoves
	}
	p, err := s.repo.UpdateProjectStatus(ctx, userID, projectID, status, closeOpen, moves)
	if errors.Is(err, kanban.ErrNotFound) {
		return inbox.Project{}, inbox.ErrProjectNotFound
	}
	if err != nil {
		return inbox.Project{}, fmt.Errorf("cambiar estado del proyecto: %w", err)
	}
	return p, nil
}

// EditProject valida título y descripción (cada campo inválido suma su error con errors.Join; una descripción nil es ausente y también lo es) y deja que el repo reemplace solo esos dos campos. Lo ajeno o inexistente es inbox.ErrProjectNotFound (RN-19).
func (s *Service) EditProject(ctx context.Context, userID, projectID string, cmd inbound.EditProjectCommand) (inbox.Project, error) {
	title, titleErr := kanban.ValidateProjectTitle(cmd.Title)
	var desc *string
	var descErr error
	if cmd.Description == nil {
		descErr = kanban.ErrInvalidProjectDescription
	} else {
		desc, descErr = kanban.NormalizeProjectDescription(*cmd.Description)
	}
	if err := errors.Join(titleErr, descErr); err != nil {
		return inbox.Project{}, err
	}
	p, err := s.repo.EditProject(ctx, userID, projectID, title, desc)
	if errors.Is(err, kanban.ErrNotFound) {
		return inbox.Project{}, inbox.ErrProjectNotFound
	}
	if err != nil {
		return inbox.Project{}, fmt.Errorf("editar proyecto: %w", err)
	}
	return p, nil
}

// DeleteProject borra el proyecto del usuario, en cualquier estado (RN-67). Lo ajeno o inexistente es inbox.ErrProjectNotFound (RN-19).
func (s *Service) DeleteProject(ctx context.Context, userID, projectID string) error {
	err := s.repo.DeleteProject(ctx, userID, projectID)
	if errors.Is(err, kanban.ErrNotFound) {
		return inbox.ErrProjectNotFound
	}
	if err != nil {
		return fmt.Errorf("borrar proyecto: %w", err)
	}
	return nil
}

// PostponeTargetDate valida la nueva fecha y el motivo (cada campo inválido suma su error con errors.Join), pasa la fecha al inicio de ese día en la zona del usuario (ADR-0014) y deja que el repo, en su transacción, compruebe que sea posterior a la actual (RN-47) y guarde la postergación con el instante que sella la base. Lo ajeno o inexistente es inbox.ErrProjectNotFound (RN-19); sin fecha objetivo o con una fecha que no es posterior, suben kanban.ErrNoTargetDate y kanban.ErrInvalidPostponementDate, envueltos.
func (s *Service) PostponeTargetDate(ctx context.Context, userID, projectID, rawNewDate, rawReason string) (inbox.Postponement, error) {
	_, dateErr := kanban.ParseTargetDate(rawNewDate)
	if dateErr != nil {
		dateErr = kanban.ErrInvalidNewDate
	}
	reason, reasonErr := kanban.ValidatePostponementReason(rawReason)
	if err := errors.Join(dateErr, reasonErr); err != nil {
		return inbox.Postponement{}, err
	}
	loc, err := s.userLocation(ctx, userID)
	if err != nil {
		return inbox.Postponement{}, err
	}
	newDate, err := startOfDay(rawNewDate, loc)
	if err != nil {
		return inbox.Postponement{}, fmt.Errorf("%w: %w", kanban.ErrInvalidNewDate, err)
	}
	id, err := s.ids.New()
	if err != nil {
		return inbox.Postponement{}, fmt.Errorf("generar id: %w", err)
	}
	p, err := s.repo.PostponeTargetDate(ctx, userID, projectID, inbox.Postponement{ID: id, NewDate: newDate, Reason: reason})
	if errors.Is(err, kanban.ErrNotFound) {
		return inbox.Postponement{}, inbox.ErrProjectNotFound
	}
	if err != nil {
		return inbox.Postponement{}, fmt.Errorf("postergar fecha objetivo: %w", err)
	}
	return p, nil
}

// ReorderFutureProjects guarda el orden de la Bolsa (RN-44). Que ids sea exactamente la Bolsa del usuario lo decide el repo dentro de su transacción, con kanban.CheckFutureOrder: sube tal cual, envuelto, como kanban.ErrInvalidFutureOrder.
func (s *Service) ReorderFutureProjects(ctx context.Context, userID string, ids []string) error {
	if err := s.repo.ReorderFutureProjects(ctx, userID, ids); err != nil {
		return fmt.Errorf("ordenar la Bolsa: %w", err)
	}
	return nil
}

// CreateProject valida el pedido, comprueba que el segmento sea del usuario (RN-19) y guarda el proyecto. El estado por defecto es active (RN-30). La fecha objetivo se guarda al inicio de ese día en la zona del usuario (ADR-0014). Cada campo inválido suma su error (errors.Join) y, con alguno, no se mira el segmento.
func (s *Service) CreateProject(ctx context.Context, userID string, cmd inbound.CreateProjectCommand) (inbox.Project, error) {
	title, titleErr := kanban.ValidateProjectTitle(cmd.Title)
	status, statusErr := inbox.ProjectActive, error(nil)
	if cmd.Status != nil {
		status, statusErr = kanban.ParseNewProjectStatus(*cmd.Status)
	}
	desc, descErr := kanban.NormalizeProjectDescription(cmd.Description)
	var targetDate *time.Time
	var dateErr error
	if cmd.TargetDate != nil {
		targetDate, dateErr = kanban.ParseTargetDate(*cmd.TargetDate)
	}
	if err := errors.Join(titleErr, statusErr, descErr, dateErr); err != nil {
		return inbox.Project{}, err
	}
	if cmd.TargetDate != nil {
		loc, err := s.userLocation(ctx, userID)
		if err != nil {
			return inbox.Project{}, err
		}
		start, err := startOfDay(*cmd.TargetDate, loc)
		if err != nil {
			return inbox.Project{}, fmt.Errorf("%w: %w", kanban.ErrInvalidTargetDate, err)
		}
		targetDate = &start
	}
	seg, err := s.repo.FindSegment(ctx, userID, cmd.SegmentID)
	if errors.Is(err, inbox.ErrNotFound) {
		return inbox.Project{}, inbox.ErrSegmentNotFound
	}
	if err != nil {
		return inbox.Project{}, fmt.Errorf("buscar segmento: %w", err)
	}
	id, err := s.ids.New()
	if err != nil {
		return inbox.Project{}, fmt.Errorf("generar id: %w", err)
	}
	p := inbox.Project{ID: id, UserID: userID, SegmentID: seg.ID, Title: title, Status: status, Description: desc, TargetDate: targetDate}
	if err := s.repo.InsertProject(ctx, p); err != nil {
		// El segmento se borró entre FindSegment y el insert: la FK compuesta responde kanban.ErrNotFound.
		if errors.Is(err, kanban.ErrNotFound) {
			return inbox.Project{}, inbox.ErrSegmentNotFound
		}
		return inbox.Project{}, fmt.Errorf("guardar proyecto: %w", err)
	}
	return p, nil
}

// CreateNextAction resuelve el contexto y el proyecto del usuario (RN-19), normaliza el título (inbox.NormalizeTitle) y valida la delegación según ese contexto (RN-37). Guarda la acción en su proyecto con el id generado. El segmento lo hereda el repo, del proyecto.
func (s *Service) CreateNextAction(ctx context.Context, userID string, cmd inbound.CreateNextActionCommand) (inbox.NextAction, error) {
	c, err := s.repo.FindContext(ctx, userID, cmd.ContextID)
	if errors.Is(err, inbox.ErrNotFound) {
		return inbox.NextAction{}, inbox.ErrContextNotFound
	}
	if err != nil {
		return inbox.NextAction{}, fmt.Errorf("buscar contexto: %w", err)
	}
	// El contexto y el proyecto van antes que el título y la delegación: uno ajeno o inexistente responde 404 aunque el título o los campos de Delegar estén mal (RN-19).
	if _, err := s.ProjectDetail(ctx, userID, cmd.ProjectID); err != nil {
		return inbox.NextAction{}, err
	}
	title, err := inbox.NormalizeTitle(cmd.Title)
	if err != nil {
		return inbox.NextAction{}, err
	}
	// Una acción nueva nunca es recordatorio: los campos de Delegar valen solo en el contexto Delegar (RN-37).
	d, err := inbox.NewDelegation(c.Code, false, cmd.DelegatedTo, cmd.FollowUpDate)
	if err != nil {
		return inbox.NextAction{}, err
	}
	if err := s.followUpInUserZone(ctx, userID, d); err != nil {
		return inbox.NextAction{}, err
	}
	id, err := s.ids.New()
	if err != nil {
		return inbox.NextAction{}, fmt.Errorf("generar id: %w", err)
	}
	a, err := s.repo.InsertNextAction(ctx, inbox.NextAction{ID: id, UserID: userID, Title: title, ContextID: cmd.ContextID, ProjectID: &cmd.ProjectID, Delegation: d})
	if err != nil {
		return inbox.NextAction{}, fmt.Errorf("guardar acción: %w", err)
	}
	return a, nil
}

// CompleteNextAction marca hecha la acción. El sello (done_at y updated_at) lo pone el repo después de bloquear la fila. Lo ajeno o inexistente es inbox.ErrNextActionNotFound (RN-19); una acción ya hecha vuelve sin cambios.
func (s *Service) CompleteNextAction(ctx context.Context, userID, actionID string) (inbox.NextAction, error) {
	a, err := s.repo.CompleteNextAction(ctx, userID, actionID)
	if errors.Is(err, kanban.ErrNotFound) {
		return inbox.NextAction{}, inbox.ErrNextActionNotFound
	}
	if err != nil {
		return inbox.NextAction{}, fmt.Errorf("completar acción: %w", err)
	}
	return a, nil
}

func (s *Service) Filters(ctx context.Context, userID string) (kanban.Filter, error) {
	f, err := s.repo.Filters(ctx, userID)
	if err != nil {
		return kanban.Filter{}, fmt.Errorf("leer filtros: %w", err)
	}
	return f, nil
}

func (s *Service) SaveFilters(ctx context.Context, userID string, f kanban.Filter) error {
	if err := s.repo.SaveFilters(ctx, userID, f); err != nil {
		return fmt.Errorf("guardar filtros: %w", err)
	}
	return nil
}

// moveAction pasa la acción a otro contexto del usuario y fija su delegación según el contexto de destino (RN-37). Lo usa UpdateNextAction; no está en el puerto. Se verifican la acción y el contexto (404), después la delegación (422) y por último si la acción está hecha (409).
func (s *Service) moveAction(ctx context.Context, userID, actionID, contextID string, delegatedTo, followUpDate *string) error {
	action, err := s.repo.FindAction(ctx, userID, actionID)
	if err != nil {
		return fmt.Errorf("buscar acción: %w", err)
	}
	c, err := s.repo.FindContext(ctx, userID, contextID)
	if err != nil {
		if errors.Is(err, inbox.ErrNotFound) {
			return kanban.ErrNotFound
		}
		return fmt.Errorf("buscar contexto: %w", err)
	}
	// Un d nil hace que el repo guarde NULL en los dos campos: así salir de Delegar los borra (RN-37).
	d, err := inbox.NewDelegation(c.Code, action.IsReminder, delegatedTo, followUpDate)
	if err != nil {
		return err
	}
	if action.Done {
		return kanban.ErrAlreadyDone
	}
	if err := s.followUpInUserZone(ctx, userID, d); err != nil {
		return err
	}
	if err := s.repo.MoveAction(ctx, userID, actionID, contextID, d); err != nil {
		return fmt.Errorf("mover acción: %w", err)
	}
	return nil
}

// UpdateNextAction cambia el contexto, fija/quita la acción de "Para hoy" o de "Para mañana", reprograma un recordatorio o la manda a Algún día o la reactiva (RN-45). Exige exactamente un campo: ninguno o más de uno responde kanban.ErrInvalidUpdate antes de tocar el repo. La persona y la fecha de Delegar no cuentan como campo: van solo con context_id. Fijar o quitar para hoy o para mañana usa la fecha local del usuario y sincroniza los planes de hoy y de mañana en el repo, en la misma transacción (issue #172).
func (s *Service) UpdateNextAction(ctx context.Context, userID, actionID string, in inbound.UpdateInput) error {
	set := 0
	for _, present := range []bool{in.ContextID != nil, in.Today != nil, in.Tomorrow != nil, in.Reminder != nil, in.Someday != nil} {
		if present {
			set++
		}
	}
	if set != 1 {
		return kanban.ErrInvalidUpdate
	}
	if in.ContextID != nil {
		return s.moveAction(ctx, userID, actionID, *in.ContextID, in.DelegatedTo, in.FollowUpDate)
	}
	if in.DelegatedTo != nil || in.FollowUpDate != nil {
		return kanban.ErrInvalidUpdate
	}
	if r := in.Reminder; r != nil {
		if err := kanban.ValidateWarnBeforeHours(r.WarnBeforeHours); err != nil {
			return err
		}
		if err := s.repo.RescheduleReminder(ctx, userID, actionID, r.ReminderAt, r.WarnBeforeHours); err != nil {
			return fmt.Errorf("reprogramar recordatorio: %w", err)
		}
		return nil
	}
	if in.Someday != nil {
		if err := s.repo.SetSomeday(ctx, userID, actionID, *in.Someday); err != nil {
			return fmt.Errorf("marcar Algún día: %w", err)
		}
		return nil
	}
	// Llegado acá viene today o tomorrow: true la fija en ese día, false la quita.
	if in.Today != nil {
		return s.setActionDay(ctx, userID, actionID, false, *in.Today)
	}
	return s.setActionDay(ctx, userID, actionID, true, *in.Tomorrow)
}

// setActionDay fija la acción para hoy o para mañana (forTomorrow) de la fecha local del usuario, o la quita (on false). Con true, entra al plan de ese día, y Para hoy la saca del plan de mañana. Con false, sale del plan de ese día; quitar Para mañana la saca también del de hoy. El repo lo hace todo en una transacción: si un plan no admite más secundarias, no cambia nada (plan-full).
func (s *Service) setActionDay(ctx context.Context, userID, actionID string, forTomorrow, on bool) error {
	loc, err := s.userLocation(ctx, userID)
	if err != nil {
		return err
	}
	now := s.clock.Now()
	today, tomorrow := kanban.LocalDate(now, loc), kanban.Tomorrow(now, loc)
	target := today
	if forTomorrow {
		target = tomorrow
	}
	var date *time.Time
	var add *string
	var remove []string
	switch {
	case on:
		start, err := startOfDay(target, loc)
		if err != nil {
			return fmt.Errorf("inicio del día: %w", err)
		}
		date, add = &start, &target
		if !forTomorrow {
			remove = []string{tomorrow}
		}
	case forTomorrow:
		remove = []string{today, tomorrow}
	default:
		remove = []string{today}
	}
	id, err := s.ids.New()
	if err != nil {
		return fmt.Errorf("generar id: %w", err)
	}
	if err := s.repo.SetActionDay(ctx, userID, actionID, date, add, remove, id); err != nil {
		return fmt.Errorf("fijar fecha de la acción: %w", err)
	}
	return nil
}

// EditNextAction reemplaza título, descripción y fechas de una acción o de un recordatorio (RN-60). Valida antes de tocar el repo: título y descripción, la acción (hecha, 409) y que cada campo sea de su tipo. Un recordatorio exige hora y aviso; una acción común, fecha y delegación. Con fecha nueva, editDay arma el cambio de planes. El repo escribe todo en una transacción. Si la versión cambió, sameAsStored decide: lo ya guardado igual a lo pedido es un reintento y no escribe.
func (s *Service) EditNextAction(ctx context.Context, userID, actionID string, in inbound.EditInput) error {
	title, err := inbox.NormalizeTitle(in.Title)
	if err != nil {
		return err
	}
	desc, err := kanban.NormalizeActionDescription(in.Description)
	if err != nil {
		return err
	}
	action, err := s.repo.FindAction(ctx, userID, actionID)
	if err != nil {
		return fmt.Errorf("buscar acción: %w", err)
	}
	if action.Done {
		return kanban.ErrAlreadyDone
	}
	if !action.UpdatedAt.Equal(in.UpdatedAt) {
		return s.sameAsStored(ctx, userID, action, title, desc, in)
	}
	e := outbound.ActionEdit{Title: title, Description: desc, UpdatedAt: in.UpdatedAt}
	if action.IsReminder {
		if in.ActionDate != nil {
			return kanban.ErrActionDateNotAllowed
		}
		if in.DelegatedTo != nil || in.FollowUpDate != nil {
			return inbox.ErrReminderNotDelegable
		}
		if in.ReminderAt == nil {
			return inbox.ErrInvalidReminder
		}
		if in.WarnBeforeHours == nil {
			return kanban.ErrInvalidWarnBeforeHours
		}
		if err := kanban.ValidateWarnBeforeHours(*in.WarnBeforeHours); err != nil {
			return err
		}
		e.Reminder = &outbound.ReminderEdit{At: *in.ReminderAt, WarnBeforeHours: *in.WarnBeforeHours}
	} else {
		if in.ReminderAt != nil || in.WarnBeforeHours != nil {
			return kanban.ErrNotAReminder
		}
		d, err := inbox.NewDelegation(action.ContextCode, false, in.DelegatedTo, in.FollowUpDate)
		if err != nil {
			return err
		}
		if err := s.followUpInUserZone(ctx, userID, d); err != nil {
			return err
		}
		e.Delegation = d
		// Una delegada no lleva fecha de Para hoy ni de Para mañana (RN-37).
		if d != nil && in.ActionDate != nil {
			return kanban.ErrActionDateNotAllowed
		}
		if d == nil {
			if e.Day, err = s.editDay(ctx, userID, action.ActionDate, in.ActionDate); err != nil {
				return err
			}
		}
	}
	if err := s.repo.EditAction(ctx, userID, actionID, e); err != nil {
		if !errors.Is(err, kanban.ErrActionChanged) {
			return fmt.Errorf("editar acción: %w", err)
		}
		// Otro guardado ganó la carrera después de nuestra lectura: se relee y, si ya dejó lo pedido, es un reintento.
		again, err := s.repo.FindAction(ctx, userID, actionID)
		if err != nil {
			return fmt.Errorf("buscar acción: %w", err)
		}
		if again.Done {
			return kanban.ErrAlreadyDone
		}
		return s.sameAsStored(ctx, userID, again, title, desc, in)
	}
	return nil
}

// sameAsStored responde nil si lo guardado ya es lo que pide la edición (un reintento de un guardado que llegó, RN-60) y kanban.ErrActionChanged si no. Compara como lo guardaría la base: título, descripción (vacía es NULL) y lo que sea del tipo guardado. Un campo de otro tipo no coincide, así que la versión vieja no sube un 422. No escribe.
func (s *Service) sameAsStored(ctx context.Context, userID string, a kanban.ActionSnapshot, title string, desc *string, in inbound.EditInput) error {
	if a.Title != title || !reflect.DeepEqual(a.Description, desc) {
		return kanban.ErrActionChanged
	}
	if a.IsReminder {
		if in.ActionDate != nil || in.DelegatedTo != nil || in.FollowUpDate != nil || in.ReminderAt == nil || in.WarnBeforeHours == nil {
			return kanban.ErrActionChanged
		}
		// pgx guarda el instante truncado a microsegundos: se compara así.
		if a.ReminderAt == nil || !a.ReminderAt.Equal(in.ReminderAt.Truncate(time.Microsecond)) || a.WarnBeforeHours != *in.WarnBeforeHours {
			return kanban.ErrActionChanged
		}
		return nil
	}
	if in.ReminderAt != nil || in.WarnBeforeHours != nil {
		return kanban.ErrActionChanged
	}
	// Un error de NewDelegation es un campo que el tipo guardado no admite: no coincide.
	d, err := inbox.NewDelegation(a.ContextCode, false, in.DelegatedTo, in.FollowUpDate)
	if err != nil || (d != nil && in.ActionDate != nil) {
		return kanban.ErrActionChanged
	}
	if d != nil {
		if err := s.followUpInUserZone(ctx, userID, d); err != nil {
			return err
		}
		if a.Delegation == nil || a.Delegation.To != d.To || !a.Delegation.FollowUp.Equal(d.FollowUp) {
			return kanban.ErrActionChanged
		}
		return nil
	}
	loc, err := s.userLocation(ctx, userID)
	if err != nil {
		return err
	}
	if (a.ActionDate == nil) != (in.ActionDate == nil) || (in.ActionDate != nil && kanban.LocalDate(*a.ActionDate, loc) != *in.ActionDate) {
		return kanban.ErrActionChanged
	}
	return nil
}

// editDay arma el cambio de planes que lleva la acción a la fecha pedida (day nil: sin fecha), según la tabla de RN-60. La fecha pedida se valida antes de mirar la guardada. Si no cambia, devuelve nil y el repo no toca los planes.
func (s *Service) editDay(ctx context.Context, userID string, stored *time.Time, day *string) (*outbound.DayChange, error) {
	want := ""
	if day != nil {
		if err := kanban.ValidateDay(*day); err != nil {
			return nil, err
		}
		want = *day
	}
	loc, err := s.userLocation(ctx, userID)
	if err != nil {
		return nil, err
	}
	have := ""
	if stored != nil {
		have = kanban.LocalDate(*stored, loc)
	}
	if want == have {
		return nil, nil
	}
	now := s.clock.Now()
	today, tomorrow := kanban.LocalDate(now, loc), kanban.Tomorrow(now, loc)
	change := outbound.DayChange{Remove: []string{today, tomorrow}}
	if want != "" {
		start, err := startOfDay(want, loc)
		if err != nil {
			return nil, fmt.Errorf("inicio del día: %w", err)
		}
		change.Date = &start
	}
	switch want {
	case today: // entra al plan de hoy y sale del de mañana
		change.Add, change.Remove = &today, []string{tomorrow}
	case tomorrow: // entra al plan de mañana; el de hoy no cambia
		change.Add, change.Remove = &tomorrow, nil
	}
	id, err := s.ids.New()
	if err != nil {
		return nil, fmt.Errorf("generar id: %w", err)
	}
	change.NewPlanID = id
	return &change, nil
}

// Today arma la vista "Para hoy": las acciones abiertas, propias y con fecha hasta hoy, cada una con su estado de vencimiento, y Recordatorios / En Espera de hoy y de mañana (RN-38).
func (s *Service) Today(ctx context.Context, userID string) (kanban.TodayView, error) {
	loc, err := s.userLocation(ctx, userID)
	if err != nil {
		return kanban.TodayView{}, err
	}
	now := s.clock.Now()
	today := kanban.LocalDate(now, loc)
	// El corte es el inicio de mañana en la zona del usuario (ADR-0014): hoy incluido, mañana no.
	before, err := startOfDay(kanban.Tomorrow(now, loc), loc)
	if err != nil {
		return kanban.TodayView{}, fmt.Errorf("inicio del día siguiente: %w", err)
	}
	actions, err := s.repo.TodayActions(ctx, userID, before)
	if err != nil {
		return kanban.TodayView{}, fmt.Errorf("listar acciones de hoy: %w", err)
	}
	for i := range actions {
		actions[i].DueStatus = kanban.DueStatus(actions[i].ActionDate, today, loc)
	}
	waiting, waitingTomorrow, err := s.waiting(ctx, userID, now, loc, before)
	if err != nil {
		return kanban.TodayView{}, err
	}
	return kanban.TodayView{Date: today, Actions: actions, Waiting: waiting, WaitingTomorrow: waitingTomorrow}, nil
}

// waiting arma Recordatorios / En Espera (RN-38), por fecha local. ws es el de hoy: las delegadas con seguimiento hasta hoy, los recordatorios de hoy o vencidos y las acciones con fecha de esta semana (lunes a domingo) o estancadas (3 días o más). next es el de mañana: delegadas y recordatorios de esa fecha. La fecha clave es el inicio del día de follow_up_date, del día local de reminder_at o action_date (ADR-0014); SortWaiting ordena. beforeToday es el inicio de mañana.
func (s *Service) waiting(ctx context.Context, userID string, now time.Time, loc *time.Location, beforeToday time.Time) (ws, next []kanban.WaitingItem, err error) {
	today := kanban.LocalDate(now, loc)
	tomorrow := kanban.Tomorrow(now, loc)
	// Las delegadas se piden hasta el inicio de pasado mañana, para que entren las de mañana.
	beforeTomorrow, err := startOfDay(kanban.Tomorrow(beforeToday, loc), loc)
	if err != nil {
		return nil, nil, fmt.Errorf("inicio de pasado mañana: %w", err)
	}
	delegated, err := s.repo.DelegatedDue(ctx, userID, beforeTomorrow)
	if err != nil {
		return nil, nil, fmt.Errorf("listar delegadas: %w", err)
	}
	reminders, err := s.repo.OpenReminders(ctx, userID)
	if err != nil {
		return nil, nil, fmt.Errorf("listar recordatorios: %w", err)
	}
	for _, a := range delegated {
		// La base no devuelve una delegada sin Delegation (el filtro exige follow_up_date y la CHECK de par, migración 00009, pone delegated_to con él). Si llega, no se muestra: sin persona ni fecha no hay ítem que mostrar.
		if a.Delegation == nil {
			continue
		}
		key := a.Delegation.FollowUp
		to := a.Delegation.To
		item := kanban.WaitingItem{ID: a.ID, Title: a.Title, ContextID: a.ContextID, Kind: kanban.WaitingDelegated, DelegatedTo: &to, FollowUpDate: &key, DateKey: key, DueStatus: kanban.DueStatus(&key, today, loc)}
		if kanban.LocalDate(key, loc) <= today {
			ws = append(ws, item)
		} else {
			next = append(next, item)
		}
	}
	for _, r := range reminders {
		// Manda la fecha, no la ventana de aviso: el de hoy entra aunque todavía no avise.
		day := kanban.LocalDate(r.ReminderAt, loc)
		if day > tomorrow {
			continue
		}
		key, err := startOfDay(day, loc)
		if err != nil {
			return nil, nil, fmt.Errorf("inicio del día del recordatorio: %w", err)
		}
		due := kanban.ReminderDueStatus(now, r.ReminderAt, r.WarnBeforeHours)
		item := kanban.WaitingItem{ID: r.ID, Title: r.Title, ContextID: r.ContextID, Kind: kanban.WaitingReminder, DateKey: key, At: r.ReminderAt, WarnBeforeHours: r.WarnBeforeHours, DueStatus: due}
		if day <= today {
			ws = append(ws, item)
		} else {
			next = append(next, item)
		}
	}
	// Las acciones con fecha de esta semana o estancadas: el corte es el inicio del próximo lunes (exclusivo). TodayActions trae todo lo anterior, incluidas las más viejas que el lunes, y ScheduledKind separa estancadas y de la semana (una estancada puede ser de esta semana) y descarta el resto.
	weekEnd, err := startOfDay(kanban.NextWeekStart(today), loc)
	if err != nil {
		return nil, nil, fmt.Errorf("inicio de la semana siguiente: %w", err)
	}
	scheduled, err := s.repo.TodayActions(ctx, userID, weekEnd)
	if err != nil {
		return nil, nil, fmt.Errorf("listar acciones con fecha: %w", err)
	}
	for _, a := range scheduled {
		if a.ActionDate == nil { // la base filtra action_date < corte, así que no llega; sin fecha no hay semana ni atraso que medir
			continue
		}
		kind, days := kanban.ScheduledKind(kanban.LocalDate(*a.ActionDate, loc), today)
		if kind == "" {
			continue
		}
		ws = append(ws, kanban.WaitingItem{ID: a.ID, Title: a.Title, ContextID: a.ContextID, Kind: kind, ActionDate: a.ActionDate, DaysPending: days, DateKey: *a.ActionDate, DueStatus: kanban.DueStatus(a.ActionDate, today, loc)})
	}
	kanban.SortWaiting(ws)
	kanban.SortWaiting(next)
	return ws, next, nil
}

// Reminders lista los recordatorios abiertos del usuario con su vencimiento respecto del reloj (ADR-0011) y en el orden de la lista: vencidos, próximos y el resto.
func (s *Service) Reminders(ctx context.Context, userID string) ([]kanban.ReminderView, error) {
	rs, err := s.repo.OpenReminders(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("listar recordatorios: %w", err)
	}
	now := s.clock.Now()
	for i := range rs {
		rs[i].DueStatus = kanban.ReminderDueStatus(now, rs[i].ReminderAt, rs[i].WarnBeforeHours)
	}
	kanban.SortReminders(rs)
	return rs, nil
}

// ReminderCounts cuenta los recordatorios abiertos vencidos y próximos del usuario (RN-62). Reusa Reminders, que ya pone el vencimiento respecto del reloj.
func (s *Service) ReminderCounts(ctx context.Context, userID string) (kanban.ReminderCounts, error) {
	rs, err := s.Reminders(ctx, userID)
	if err != nil {
		return kanban.ReminderCounts{}, err
	}
	var c kanban.ReminderCounts
	for _, r := range rs {
		switch r.DueStatus {
		case kanban.DueOverdue:
			c.Overdue++
		case kanban.DueUpcoming:
			c.Upcoming++
		}
	}
	return c, nil
}

// Someday lista las acciones abiertas del usuario en Algún día (RN-45), por created_at e id.
func (s *Service) Someday(ctx context.Context, userID string) ([]inbox.NextAction, error) {
	as, err := s.repo.OpenSomeday(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("listar Algún día: %w", err)
	}
	return as, nil
}

// userLocation es la zona horaria de users.timezone (ADR-0011). Una zona que no carga es error, no se pasa a UTC. "" y "Local" no son IANA: LoadLocation las da por UTC o por el reloj del servidor, así que se rechazan antes.
func (s *Service) userLocation(ctx context.Context, userID string) (*time.Location, error) {
	tz, err := s.repo.UserTimezone(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("leer zona horaria: %w", err)
	}
	if tz == "" || tz == "Local" {
		return nil, fmt.Errorf("zona horaria %q no es IANA", tz)
	}
	loc, err := time.LoadLocation(tz)
	if err != nil {
		return nil, fmt.Errorf("cargar zona horaria %q: %w", tz, err)
	}
	return loc, nil
}

// followUpInUserZone pasa el seguimiento de Delegar, que el dominio parsea a medianoche UTC, al inicio de ese día en la zona del usuario (ADR-0014). Sin delegación no hace nada.
func (s *Service) followUpInUserZone(ctx context.Context, userID string, d *inbox.Delegation) error {
	if d == nil {
		return nil
	}
	loc, err := s.userLocation(ctx, userID)
	if err != nil {
		return err
	}
	start, err := startOfDay(d.FollowUp.Format(time.DateOnly), loc)
	if err != nil {
		return fmt.Errorf("inicio del seguimiento: %w", err)
	}
	d.FollowUp = start
	return nil
}

// BatchDone valida el lote y lo marca hecho. El repo decide la elegibilidad y pone el sello dentro de su transacción.
func (s *Service) BatchDone(ctx context.Context, userID string, ids []string) error {
	if err := kanban.ValidateBatchIDs(ids); err != nil {
		return err
	}
	if err := s.repo.BatchDone(ctx, userID, ids); err != nil {
		return fmt.Errorf("marcar lote: %w", err)
	}
	return nil
}

// CreateContext guarda un contexto propio al final de la lista del usuario. Sin color (nil) queda en el por defecto (RN-51); uno fuera de la paleta, "" incluido, responde kanban.ErrInvalidContextColor. Siembra antes para que los predefinidos queden primero.
func (s *Service) CreateContext(ctx context.Context, userID, rawName string, rawColor *string) (inbox.Context, error) {
	name, err := kanban.ValidateContextName(rawName)
	if err != nil {
		return inbox.Context{}, err
	}
	color := inbox.DefaultContextColor
	if rawColor != nil {
		if color, err = kanban.ValidateContextColor(*rawColor); err != nil {
			return inbox.Context{}, err
		}
	}
	if err := s.seed(ctx, userID); err != nil {
		return inbox.Context{}, err
	}
	id, err := s.ids.New()
	if err != nil {
		return inbox.Context{}, fmt.Errorf("generar id: %w", err)
	}
	c := inbox.Context{ID: id, Code: kanban.CustomContextCode(id), Name: name, Color: color}
	if err := s.repo.InsertContext(ctx, userID, c); err != nil {
		return inbox.Context{}, fmt.Errorf("guardar contexto: %w", err)
	}
	return c, nil
}

// UpdateContext cambia el nombre y/o el color de un contexto del usuario. Un campo nil no se toca; los dos nil responden kanban.ErrInvalidContextUpdate. El color cambia en cualquier contexto; el nombre, solo en uno propio: en un predefinido, kanban.ErrSystemContext (RN-42). El código no cambia, y una acción que lo use no lo impide (RN-42). Lo ajeno o inexistente es inbox.ErrContextNotFound (RN-19).
func (s *Service) UpdateContext(ctx context.Context, userID, contextID string, rawName, rawColor *string) (inbox.Context, error) {
	if rawName == nil && rawColor == nil {
		return inbox.Context{}, kanban.ErrInvalidContextUpdate
	}
	var name *string
	if rawName != nil {
		v, err := kanban.ValidateContextName(*rawName)
		if err != nil {
			return inbox.Context{}, err
		}
		name = &v
	}
	var color *inbox.ContextColor
	if rawColor != nil {
		v, err := kanban.ValidateContextColor(*rawColor)
		if err != nil {
			return inbox.Context{}, err
		}
		color = &v
	}
	c, err := s.findContext(ctx, userID, contextID)
	if err != nil {
		return inbox.Context{}, err
	}
	if name != nil && c.IsSystem {
		return inbox.Context{}, kanban.ErrSystemContext
	}
	if err := s.repo.UpdateContext(ctx, userID, contextID, name, color); err != nil {
		if errors.Is(err, kanban.ErrNotFound) {
			return inbox.Context{}, inbox.ErrContextNotFound
		}
		return inbox.Context{}, fmt.Errorf("actualizar contexto: %w", err)
	}
	if name != nil {
		c.Name = *name
	}
	if color != nil {
		c.Color = *color
	}
	return c, nil
}

// DeleteContext borra un contexto propio del usuario (RN-42). Lo ajeno o inexistente es inbox.ErrContextNotFound (RN-19); un predefinido, kanban.ErrSystemContext; uno que usa una acción, kanban.ErrContextInUse (la FK lo rechaza en el repo).
func (s *Service) DeleteContext(ctx context.Context, userID, contextID string) error {
	if _, err := s.findCustomContext(ctx, userID, contextID); err != nil {
		return err
	}
	err := s.repo.DeleteContext(ctx, userID, contextID)
	if errors.Is(err, kanban.ErrNotFound) {
		return inbox.ErrContextNotFound
	}
	if err != nil {
		return fmt.Errorf("borrar contexto: %w", err)
	}
	return nil
}

// findContext busca el contexto del usuario. Lo ajeno o inexistente es inbox.ErrContextNotFound (RN-19).
func (s *Service) findContext(ctx context.Context, userID, contextID string) (inbox.Context, error) {
	c, err := s.repo.FindContext(ctx, userID, contextID)
	if errors.Is(err, inbox.ErrNotFound) {
		return inbox.Context{}, inbox.ErrContextNotFound
	}
	if err != nil {
		return inbox.Context{}, fmt.Errorf("buscar contexto: %w", err)
	}
	return c, nil
}

// findCustomContext busca el contexto del usuario. Lo ajeno o inexistente es inbox.ErrContextNotFound (RN-19); un predefinido, kanban.ErrSystemContext: no se borra.
func (s *Service) findCustomContext(ctx context.Context, userID, contextID string) (inbox.Context, error) {
	c, err := s.findContext(ctx, userID, contextID)
	if err != nil {
		return inbox.Context{}, err
	}
	if c.IsSystem {
		return inbox.Context{}, kanban.ErrSystemContext
	}
	return c, nil
}

// CreateSegment guarda un segmento propio al final de la lista del usuario. Siembra antes para que los predefinidos queden primero.
func (s *Service) CreateSegment(ctx context.Context, userID, rawName string) (inbox.Segment, error) {
	name, err := kanban.ValidateSegmentName(rawName)
	if err != nil {
		return inbox.Segment{}, err
	}
	if err := s.seed(ctx, userID); err != nil {
		return inbox.Segment{}, err
	}
	id, err := s.ids.New()
	if err != nil {
		return inbox.Segment{}, fmt.Errorf("generar id: %w", err)
	}
	seg := inbox.Segment{ID: id, Name: name}
	if err := s.repo.InsertSegment(ctx, userID, seg); err != nil {
		return inbox.Segment{}, fmt.Errorf("guardar segmento: %w", err)
	}
	return seg, nil
}

// RenameSegment valida el nombre y lo cambia en un segmento del usuario. Lo ajeno o inexistente es inbox.ErrSegmentNotFound (RN-19).
func (s *Service) RenameSegment(ctx context.Context, userID, segmentID, rawName string) (inbox.Segment, error) {
	name, err := kanban.ValidateSegmentName(rawName)
	if err != nil {
		return inbox.Segment{}, err
	}
	seg, err := s.repo.RenameSegment(ctx, userID, segmentID, name)
	if errors.Is(err, kanban.ErrNotFound) {
		return inbox.Segment{}, inbox.ErrSegmentNotFound
	}
	if err != nil {
		return inbox.Segment{}, fmt.Errorf("renombrar segmento: %w", err)
	}
	return seg, nil
}

// DeleteSegment borra un segmento del usuario. Lo ajeno o inexistente es inbox.ErrSegmentNotFound (RN-19); el repo decide si está en uso o es el último (RN-41).
func (s *Service) DeleteSegment(ctx context.Context, userID, segmentID string) error {
	err := s.repo.DeleteSegment(ctx, userID, segmentID)
	if errors.Is(err, kanban.ErrNotFound) {
		return inbox.ErrSegmentNotFound
	}
	if err != nil {
		return fmt.Errorf("borrar segmento: %w", err)
	}
	return nil
}

// seed siembra los contextos por defecto del usuario, como el Inbox (E3).
func (s *Service) seed(ctx context.Context, userID string) error {
	if err := s.repo.EnsureDefaults(ctx, userID); err != nil {
		return fmt.Errorf("sembrar defaults: %w", err)
	}
	return nil
}

// LinkProject reemplaza el vínculo del proyecto con un área y un objetivo (RN-57). Valida el formato (errors.Join por campo); que el área y el objetivo sean propios y del mismo área lo comprueba el repo. Lo ajeno o inexistente es inbox.ErrProjectNotFound (RN-19).
func (s *Service) LinkProject(ctx context.Context, userID, projectID string, areaID, goalID *string) (inbox.Project, error) {
	if err := kanban.ValidateProjectLink(areaID, goalID); err != nil {
		return inbox.Project{}, err
	}
	p, err := s.repo.LinkProject(ctx, userID, projectID, areaID, goalID)
	if errors.Is(err, kanban.ErrNotFound) {
		return inbox.Project{}, inbox.ErrProjectNotFound
	}
	if err != nil {
		return inbox.Project{}, fmt.Errorf("vincular proyecto: %w", err)
	}
	return p, nil
}
