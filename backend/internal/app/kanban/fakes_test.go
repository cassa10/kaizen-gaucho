package kanban

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/dailyplan"
	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/inbox"
	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/kanban"
	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/reading"
	"github.com/cassa10/kaizen-gaucho/backend/internal/platform/clock"
	"github.com/cassa10/kaizen-gaucho/backend/internal/ports/outbound"
)

var (
	now     = time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	errBoom = errors.New("boom")
)

const (
	userA = "user-1"
	userB = "user-2"
)

// fakeAction es una Acción Siguiente con su estado y el código de su contexto.
type fakeAction struct {
	na   inbox.NextAction // na.ActionDate es la fecha "para hoy"; nil sin fecha
	done bool
	code string
}

// ba es Buenos Aires: UTC-3 sin horario de verano desde 2009, así que un offset fijo alcanza.
var ba = time.FixedZone("UTC-3", -3*60*60)

// dayStart es el inicio del día day (AAAA-MM-DD) en Buenos Aires, en UTC: el instante que guarda la app (ADR-0014).
func dayStart(day string) time.Time {
	t, err := time.ParseInLocation(time.DateOnly, day, ba)
	if err != nil {
		panic(err)
	}
	return t.UTC()
}

func datePtr(day string) *time.Time {
	t := dayStart(day)
	return &t
}

// move es lo que el servicio le pide al repo para mover una acción; delegation es nil si no hay delegación (RN-37).
type move struct {
	userID, actionID, contextID string
	delegation                  *inbox.Delegation
}

type batchCall struct {
	userID string
	ids    []string
}

// postponeCall es lo que el servicio le pide al repo para postergar la fecha objetivo de un proyecto.
type postponeCall struct {
	userID, projectID string
	postponement      inbox.Postponement
}

// reorderCall es lo que el servicio le pide al repo para ordenar la Bolsa.
type reorderCall struct {
	userID string
	ids    []string
}

// statusCall es lo que el servicio le pide al repo para cambiar el estado de un proyecto.
type statusCall struct {
	userID, projectID string
	status            inbox.ProjectStatus
	closeOpen         bool
	moves             []reading.NoteMove
}

// projectEditCall es lo que el servicio le pide al repo para reemplazar título y descripción de un proyecto (RN-67).
type projectEditCall struct {
	userID, projectID, title string
	description              *string
}

// projectDeleteCall es lo que el servicio le pide al repo para borrar un proyecto (RN-67).
type projectDeleteCall struct {
	userID, projectID string
}

// fakeRepo guarda todo en memoria y filtra por usuario como la base. fail inyecta un error por operación (nombre del método). Los métodos de Inbox que el kanban no usa quedan nil: si se llamaran, el test paniquea.
type fakeRepo struct {
	outbound.InboxRepository

	fail map[string]error

	seeded      int
	ctxByUser   map[string][]inbox.Context
	segsByUser  map[string][]inbox.Segment
	projects    []inbox.Project
	actions     []fakeAction
	filters     map[string]kanban.Filter
	checked     kanban.Filter
	gotFilter   kanban.Filter
	opened      int
	moves       []move
	batches     []batchCall
	reorders    []reorderCall
	statusSets  []statusCall
	postponed   []postponeCall
	inserted    []inbox.NextAction
	completed   []completeCall
	timezones   map[string]string
	dateSets    []dateCall
	reschedules []rescheduleCall
	somedaySets []somedayCall
	todayCalls  int
	findCalls   int
	edits       []editCall

	projectEdits   []projectEditCall
	projectDeletes []projectDeleteCall
	// raceSave, si no es nil, corre antes de responder EditAction: deja la acción como la dejó el guardado que ganó la carrera.
	raceSave func()
}

// editCall es lo que el servicio le pide al repo para editar una acción (RN-60).
type editCall struct {
	userID, actionID string
	edit             outbound.ActionEdit
}

// EditAction guarda la llamada. El fake no modela la base: responde el error inyectado (con raceSave, antes deja la acción como la dejó el otro guardado).
func (f *fakeRepo) EditAction(_ context.Context, userID, actionID string, e outbound.ActionEdit) error {
	if f.raceSave != nil {
		f.raceSave()
	}
	if err := f.err("EditAction"); err != nil {
		return err
	}
	f.edits = append(f.edits, editCall{userID: userID, actionID: actionID, edit: e})
	return nil
}

// rescheduleCall es lo que el servicio le pide al repo para reprogramar un recordatorio.
type rescheduleCall struct {
	userID, actionID string
	reminderAt       time.Time
	warnBeforeHours  int
}

// completeCall es lo que el servicio le pide al repo para marcar hecha una acción.
type completeCall struct {
	userID, actionID string
}

// dateCall es lo que el servicio le pide al repo para fijar o quitar la fecha "para hoy" o "para mañana" de una acción y sincronizar sus planes.
type dateCall struct {
	userID, actionID string
	date             *time.Time
	add              *string
	remove           []string
	planID           string
}

func newFakeRepo() *fakeRepo {
	return &fakeRepo{
		fail:       map[string]error{},
		ctxByUser:  map[string][]inbox.Context{},
		segsByUser: map[string][]inbox.Segment{},
		filters:    map[string]kanban.Filter{},
		timezones:  map[string]string{},
	}
}

// fixture arma un usuario con dos contextos, tres acciones (una hecha) y dos proyectos (activo y futuro), y un usuario ajeno con su propio contexto, acción, segmento y proyecto. El usuario A no tiene segmentos: los siembra EnsureDefaults. Su zona es Buenos Aires.
func fixture() *fakeRepo {
	f := newFakeRepo()
	f.timezones[userA] = "America/Argentina/Buenos_Aires"
	f.addContext(userA, inbox.Context{ID: "ctx-rock", Code: "rock", Name: "Roca", Color: inbox.ColorRed, IsSystem: true})
	f.addContext(userA, inbox.Context{ID: "ctx-compu", Code: "computer", Name: "Compu", Color: inbox.ColorCeleste, IsSystem: true})
	f.addContext(userB, inbox.Context{ID: "ctx-ajeno", Code: "computer", Name: "Compu", Color: inbox.ColorCeleste, IsSystem: true})
	f.addAction(fakeAction{na: inbox.NextAction{ID: "act-1", UserID: userA, Title: "Revisar contrato", ContextID: "ctx-compu"}, code: "computer"})
	f.addAction(fakeAction{na: inbox.NextAction{ID: "act-2", UserID: userA, Title: "Ya hecha", ContextID: "ctx-rock"}, done: true, code: "rock"})
	f.addAction(fakeAction{na: inbox.NextAction{ID: "act-ajena", UserID: userB, Title: "Del otro", ContextID: "ctx-ajeno"}, code: "computer"})
	f.segsByUser[userB] = []inbox.Segment{{ID: "seg-ajeno", Name: "Ajeno", SortOrder: 1}}
	f.projects = []inbox.Project{
		{ID: "proj-1", UserID: userA, SegmentID: "seg-trabajo", Title: "Renovar licencia", Status: inbox.ProjectActive, ActionsTotal: 3, ActionsDone: 1},
		{ID: "proj-futuro", UserID: userA, SegmentID: "seg-personal", Title: "Viaje", Status: inbox.ProjectFuture},
		{ID: "proj-ajeno", UserID: userB, SegmentID: "seg-ajeno", Title: "Del otro", Status: inbox.ProjectActive},
	}
	return f
}

func (f *fakeRepo) addContext(user string, c inbox.Context) {
	f.ctxByUser[user] = append(f.ctxByUser[user], c)
}

func (f *fakeRepo) addAction(a fakeAction) { f.actions = append(f.actions, a) }

func (f *fakeRepo) err(op string) error { return f.fail[op] }

// EnsureDefaults siembra Trabajo y Personal si el usuario no tiene segmentos, como la base (ON CONFLICT DO NOTHING).
func (f *fakeRepo) EnsureDefaults(_ context.Context, userID string) error {
	if err := f.err("EnsureDefaults"); err != nil {
		return err
	}
	f.seeded++
	if len(f.segsByUser[userID]) == 0 {
		f.segsByUser[userID] = []inbox.Segment{{ID: "seg-trabajo", Name: "Trabajo", SortOrder: 1}, {ID: "seg-personal", Name: "Personal", SortOrder: 2}}
	}
	return nil
}

func (f *fakeRepo) ListContexts(_ context.Context, userID string) ([]inbox.Context, error) {
	if err := f.err("ListContexts"); err != nil {
		return nil, err
	}
	return f.ctxByUser[userID], nil
}

func (f *fakeRepo) ListSegments(_ context.Context, userID string) ([]inbox.Segment, error) {
	if err := f.err("ListSegments"); err != nil {
		return nil, err
	}
	return f.segsByUser[userID], nil
}

// ListProjects devuelve los proyectos del usuario con el estado pedido (nil: todos). El conteo de acciones ya viene en cada proyecto: calcularlo es cosa de la base.
func (f *fakeRepo) ListProjects(_ context.Context, userID string, status *inbox.ProjectStatus) ([]inbox.Project, error) {
	if err := f.err("ListProjects"); err != nil {
		return nil, err
	}
	var out []inbox.Project
	for _, p := range f.projects {
		if p.UserID == userID && (status == nil || p.Status == *status) {
			out = append(out, p)
		}
	}
	return out, nil
}

// FindProjectDetail devuelve el proyecto del usuario con las acciones que lo citan. Lo ajeno o inexistente es kanban.ErrNotFound.
func (f *fakeRepo) FindProjectDetail(_ context.Context, userID, id string) (inbox.ProjectDetail, error) {
	if err := f.err("FindProjectDetail"); err != nil {
		return inbox.ProjectDetail{}, err
	}
	for _, p := range f.projects {
		if p.ID == id && p.UserID == userID {
			d := inbox.ProjectDetail{Project: p}
			for _, a := range f.actions {
				if a.na.UserID == userID && a.na.ProjectID != nil && *a.na.ProjectID == id {
					na := a.na
					na.Done = a.done
					d.Actions = append(d.Actions, na)
				}
			}
			return d, nil
		}
	}
	return inbox.ProjectDetail{}, kanban.ErrNotFound
}

// UpdateProjectStatus guarda la llamada y cambia el estado del proyecto del usuario. La regla de cierre vive en domain (CheckClosure) y la aplica el adaptador: aquí el error se inyecta con fail. Lo ajeno o inexistente es kanban.ErrNotFound.
func (f *fakeRepo) UpdateProjectStatus(_ context.Context, userID, projectID string, status inbox.ProjectStatus, closeOpen bool, moves []reading.NoteMove) (inbox.Project, error) {
	if err := f.err("UpdateProjectStatus"); err != nil {
		return inbox.Project{}, err
	}
	f.statusSets = append(f.statusSets, statusCall{userID: userID, projectID: projectID, status: status, closeOpen: closeOpen, moves: moves})
	for i, p := range f.projects {
		if p.ID == projectID && p.UserID == userID {
			f.projects[i].Status = status
			return f.projects[i], nil
		}
	}
	return inbox.Project{}, kanban.ErrNotFound
}

// PostponeTargetDate guarda la llamada y cambia la fecha objetivo del proyecto del usuario; devuelve la postergación con la fecha que había y sellada con now, como la base con su reloj. Que la nueva sea posterior (CheckPostponement) lo decide la base: aquí el error se inyecta con fail. Lo ajeno o inexistente es kanban.ErrNotFound.
func (f *fakeRepo) PostponeTargetDate(_ context.Context, userID, projectID string, p inbox.Postponement) (inbox.Postponement, error) {
	if err := f.err("PostponeTargetDate"); err != nil {
		return inbox.Postponement{}, err
	}
	f.postponed = append(f.postponed, postponeCall{userID: userID, projectID: projectID, postponement: p})
	for i, pr := range f.projects {
		if pr.ID == projectID && pr.UserID == userID {
			if pr.TargetDate != nil {
				p.PreviousDate = *pr.TargetDate
			}
			p.PostponedAt = now
			f.projects[i].TargetDate = &p.NewDate
			return p, nil
		}
	}
	return inbox.Postponement{}, kanban.ErrNotFound
}

func (f *fakeRepo) FindSegment(_ context.Context, userID, id string) (inbox.Segment, error) {
	if err := f.err("FindSegment"); err != nil {
		return inbox.Segment{}, err
	}
	for _, s := range f.segsByUser[userID] {
		if s.ID == id {
			return s, nil
		}
	}
	return inbox.Segment{}, inbox.ErrNotFound
}

func (f *fakeRepo) InsertProject(_ context.Context, p inbox.Project) error {
	if err := f.err("InsertProject"); err != nil {
		return err
	}
	f.projects = append(f.projects, p)
	return nil
}

// InsertNextAction toma el segmento del proyecto del usuario y exige que el contexto sea suyo, como la base. Lo ajeno o inexistente responde inbox.ErrProjectNotFound o inbox.ErrContextNotFound.
func (f *fakeRepo) InsertNextAction(ctx context.Context, a inbox.NextAction) (inbox.NextAction, error) {
	if err := f.err("InsertNextAction"); err != nil {
		return inbox.NextAction{}, err
	}
	found := false
	for _, p := range f.projects {
		if p.ID == *a.ProjectID && p.UserID == a.UserID {
			a.SegmentID, found = p.SegmentID, true
		}
	}
	if !found {
		return inbox.NextAction{}, inbox.ErrProjectNotFound
	}
	if _, err := f.FindContext(ctx, a.UserID, a.ContextID); err != nil {
		return inbox.NextAction{}, inbox.ErrContextNotFound
	}
	f.inserted = append(f.inserted, a)
	return a, nil
}

// CompleteNextAction guarda la llamada y devuelve la acción del usuario marcada hecha. Lo ajeno o inexistente es kanban.ErrNotFound (RN-19). El estado guardado no cambia: la idempotencia la prueba la integración.
func (f *fakeRepo) CompleteNextAction(_ context.Context, userID, actionID string) (inbox.NextAction, error) {
	if err := f.err("CompleteNextAction"); err != nil {
		return inbox.NextAction{}, err
	}
	f.completed = append(f.completed, completeCall{userID: userID, actionID: actionID})
	for _, a := range f.actions {
		if a.na.ID == actionID && a.na.UserID == userID {
			na := a.na
			na.Done = true
			return na, nil
		}
	}
	return inbox.NextAction{}, kanban.ErrNotFound
}

func (f *fakeRepo) FindContext(_ context.Context, userID, id string) (inbox.Context, error) {
	if err := f.err("FindContext"); err != nil {
		return inbox.Context{}, err
	}
	for _, c := range f.ctxByUser[userID] {
		if c.ID == id {
			return c, nil
		}
	}
	return inbox.Context{}, inbox.ErrNotFound
}

// CheckFilter guarda el filtro revisado. Que el segmento o proyecto sea del usuario lo decide la base.
func (f *fakeRepo) CheckFilter(_ context.Context, _ string, flt kanban.Filter) error {
	f.checked = flt
	return f.err("CheckFilter")
}

// OpenActions devuelve las abiertas del usuario y guarda el filtro recibido. Aplicar el filtro en SQL es cosa de la base.
func (f *fakeRepo) OpenActions(_ context.Context, userID string, flt kanban.Filter) ([]inbox.NextAction, error) {
	f.opened++
	if err := f.err("OpenActions"); err != nil {
		return nil, err
	}
	f.gotFilter = flt
	var out []inbox.NextAction
	for _, a := range f.actions {
		if a.na.UserID == userID && !a.done {
			out = append(out, a.na)
		}
	}
	return out, nil
}

// FindAction devuelve lo que la edición compara. Falla "FindAction#n" solo en la n-ésima lectura: la edición relee al perder la carrera.
func (f *fakeRepo) FindAction(_ context.Context, userID, id string) (kanban.ActionSnapshot, error) {
	f.findCalls++
	if err := f.err(fmt.Sprintf("FindAction#%d", f.findCalls)); err != nil {
		return kanban.ActionSnapshot{}, err
	}
	if err := f.err("FindAction"); err != nil {
		return kanban.ActionSnapshot{}, err
	}
	for _, a := range f.actions {
		if a.na.ID == id && a.na.UserID == userID {
			return kanban.ActionSnapshot{ID: id, Done: a.done, ContextCode: a.code, IsReminder: a.na.IsReminder, ActionDate: a.na.ActionDate, UpdatedAt: a.na.UpdatedAt, Title: a.na.Title, Description: a.na.Description, Delegation: a.na.Delegation, ReminderAt: a.na.ReminderAt, WarnBeforeHours: a.na.WarnBeforeHours}, nil
		}
	}
	return kanban.ActionSnapshot{}, kanban.ErrNotFound
}

func (f *fakeRepo) MoveAction(_ context.Context, userID, actionID, contextID string, d *inbox.Delegation) error {
	if err := f.err("MoveAction"); err != nil {
		return err
	}
	f.moves = append(f.moves, move{userID: userID, actionID: actionID, contextID: contextID, delegation: d})
	return nil
}

// UserTimezone devuelve la zona horaria del usuario. Lo ajeno o inexistente es kanban.ErrNotFound.
func (f *fakeRepo) UserTimezone(_ context.Context, userID string) (string, error) {
	if err := f.err("UserTimezone"); err != nil {
		return "", err
	}
	tz, ok := f.timezones[userID]
	if !ok {
		return "", kanban.ErrNotFound
	}
	return tz, nil
}

// TodayActions devuelve las abiertas del usuario que no son recordatorios ni del contexto Delegar, y tienen fecha antes de before (RN-37). Ordenar es cosa de la base.
func (f *fakeRepo) TodayActions(_ context.Context, userID string, before time.Time) ([]kanban.TodayAction, error) {
	f.todayCalls++
	if err := f.err(fmt.Sprintf("TodayActions#%d", f.todayCalls)); err != nil { // falla solo la n-ésima llamada: Today consulta dos veces
		return nil, err
	}
	if err := f.err("TodayActions"); err != nil {
		return nil, err
	}
	var out []kanban.TodayAction
	for _, a := range f.actions {
		if a.na.UserID == userID && !a.done && !a.na.IsReminder && !a.na.Someday && a.code != inbox.DelegateContextCode && a.na.ActionDate != nil && a.na.ActionDate.Before(before) {
			out = append(out, kanban.TodayAction{NextAction: a.na})
		}
	}
	return out, nil
}

// SetActionDay aplica el contrato del puerto a la acción: ajena o inexistente es kanban.ErrNotFound, hecha es kanban.ErrAlreadyDone, un recordatorio con fecha es kanban.ErrReminderNotTodayable y una delegada o de Algún día con fecha es dailyplan.ErrActionNotPlannable (quitar la fecha siempre se permite). Los planes no los modela: guarda la llamada (fecha, planes y id nuevo) solo si escribe.
func (f *fakeRepo) SetActionDay(_ context.Context, userID, actionID string, date *time.Time, add *string, remove []string, newPlanID string) error {
	if err := f.err("SetActionDay"); err != nil {
		return err
	}
	for i, a := range f.actions {
		if a.na.ID == actionID && a.na.UserID == userID {
			switch {
			case a.done:
				return kanban.ErrAlreadyDone
			case a.na.IsReminder && date != nil:
				return kanban.ErrReminderNotTodayable
			case date != nil && (a.na.Someday || a.na.Delegation != nil):
				return dailyplan.ErrActionNotPlannable
			}
			f.dateSets = append(f.dateSets, dateCall{userID: userID, actionID: actionID, date: date, add: add, remove: remove, planID: newPlanID})
			f.actions[i].na.ActionDate = date
			return nil
		}
	}
	return kanban.ErrNotFound
}

// OpenReminders devuelve los recordatorios abiertos del usuario en el orden del fixture. Ordenar es cosa del app.
func (f *fakeRepo) OpenReminders(_ context.Context, userID string) ([]kanban.ReminderView, error) {
	if err := f.err("OpenReminders"); err != nil {
		return nil, err
	}
	var out []kanban.ReminderView
	for _, a := range f.actions {
		if a.na.UserID == userID && !a.done && a.na.IsReminder && !a.na.Someday {
			out = append(out, kanban.ReminderView{ID: a.na.ID, Title: a.na.Title, ContextID: a.na.ContextID, SegmentID: a.na.SegmentID, ProjectID: a.na.ProjectID, ReminderAt: *a.na.ReminderAt, WarnBeforeHours: a.na.WarnBeforeHours})
		}
	}
	return out, nil
}

// DelegatedDue devuelve las delegadas abiertas del usuario con follow_up_date antes de before, sin recordatorios. Ordenar es cosa de la base.
func (f *fakeRepo) DelegatedDue(_ context.Context, userID string, before time.Time) ([]inbox.NextAction, error) {
	if err := f.err("DelegatedDue"); err != nil {
		return nil, err
	}
	var out []inbox.NextAction
	for _, a := range f.actions {
		if a.na.UserID == userID && !a.done && !a.na.IsReminder && !a.na.Someday && a.code == inbox.DelegateContextCode && a.na.Delegation != nil && a.na.Delegation.FollowUp.Before(before) {
			out = append(out, a.na)
		}
	}
	return out, nil
}

// RescheduleReminder aplica el contrato del puerto: ajena o inexistente es kanban.ErrNotFound, hecha es kanban.ErrAlreadyDone y una acción común es kanban.ErrNotAReminder. Guarda la llamada solo si escribe.
func (f *fakeRepo) RescheduleReminder(_ context.Context, userID, actionID string, reminderAt time.Time, warnBeforeHours int) error {
	if err := f.err("RescheduleReminder"); err != nil {
		return err
	}
	for _, a := range f.actions {
		if a.na.ID == actionID && a.na.UserID == userID {
			switch {
			case a.done:
				return kanban.ErrAlreadyDone
			case !a.na.IsReminder:
				return kanban.ErrNotAReminder
			}
			f.reschedules = append(f.reschedules, rescheduleCall{userID: userID, actionID: actionID, reminderAt: reminderAt, warnBeforeHours: warnBeforeHours})
			return nil
		}
	}
	return kanban.ErrNotFound
}

func (f *fakeRepo) BatchDone(_ context.Context, userID string, ids []string) error {
	if err := f.err("BatchDone"); err != nil {
		return err
	}
	f.batches = append(f.batches, batchCall{userID: userID, ids: ids})
	return nil
}

// ReorderFutureProjects guarda la llamada. Que ids sea la Bolsa completa del usuario lo decide la base: aquí el error se inyecta con fail.
func (f *fakeRepo) ReorderFutureProjects(_ context.Context, userID string, ids []string) error {
	if err := f.err("ReorderFutureProjects"); err != nil {
		return err
	}
	f.reorders = append(f.reorders, reorderCall{userID: userID, ids: ids})
	return nil
}

func (f *fakeRepo) InsertContext(_ context.Context, userID string, c inbox.Context) error {
	if err := f.err("InsertContext"); err != nil {
		return err
	}
	f.addContext(userID, c)
	return nil
}

// UpdateContext cambia el nombre y/o el color del contexto del usuario, como la base: un nombre no entra en un predefinido (kanban.ErrSystemContext); lo ajeno o inexistente responde kanban.ErrNotFound; una acción que lo use no lo impide (RN-42).
func (f *fakeRepo) UpdateContext(_ context.Context, userID, contextID string, name *string, color *inbox.ContextColor) error {
	if err := f.err("UpdateContext"); err != nil {
		return err
	}
	cs := f.ctxByUser[userID]
	i := slices.IndexFunc(cs, func(c inbox.Context) bool { return c.ID == contextID })
	if i < 0 {
		return kanban.ErrNotFound
	}
	if name != nil {
		if cs[i].IsSystem {
			return kanban.ErrSystemContext
		}
		cs[i].Name = *name
	}
	if color != nil {
		cs[i].Color = *color
	}
	return nil
}

// DeleteContext aplica las reglas de la base: ajeno o inexistente, luego en uso por una acción (la FK).
func (f *fakeRepo) DeleteContext(_ context.Context, userID, contextID string) error {
	if err := f.err("DeleteContext"); err != nil {
		return err
	}
	cs := f.ctxByUser[userID]
	i := slices.IndexFunc(cs, func(c inbox.Context) bool { return c.ID == contextID })
	if i < 0 {
		return kanban.ErrNotFound
	}
	if f.contextInUse(userID, contextID) {
		return kanban.ErrContextInUse
	}
	f.ctxByUser[userID] = slices.Delete(cs, i, i+1)
	return nil
}

// contextInUse dice si una acción del usuario usa el contexto.
func (f *fakeRepo) contextInUse(userID, contextID string) bool {
	return slices.ContainsFunc(f.actions, func(a fakeAction) bool {
		return a.na.UserID == userID && a.na.ContextID == contextID
	})
}

// InsertSegment agrega el segmento al final de la lista del usuario, como la base (sort_order = máximo + 1).
func (f *fakeRepo) InsertSegment(_ context.Context, userID string, s inbox.Segment) error {
	if err := f.err("InsertSegment"); err != nil {
		return err
	}
	f.segsByUser[userID] = append(f.segsByUser[userID], s)
	return nil
}

// RenameSegment cambia el nombre del segmento del usuario. Lo ajeno o inexistente responde kanban.ErrNotFound, como la base.
func (f *fakeRepo) RenameSegment(_ context.Context, userID, segmentID, name string) (inbox.Segment, error) {
	if err := f.err("RenameSegment"); err != nil {
		return inbox.Segment{}, err
	}
	segs := f.segsByUser[userID]
	i := slices.IndexFunc(segs, func(s inbox.Segment) bool { return s.ID == segmentID })
	if i < 0 {
		return inbox.Segment{}, kanban.ErrNotFound
	}
	segs[i].Name = name
	return segs[i], nil
}

// DeleteSegment aplica las reglas de la base: ajeno o inexistente, luego el último, luego en uso por un proyecto o una acción (la FK).
func (f *fakeRepo) DeleteSegment(_ context.Context, userID, segmentID string) error {
	if err := f.err("DeleteSegment"); err != nil {
		return err
	}
	segs := f.segsByUser[userID]
	i := slices.IndexFunc(segs, func(s inbox.Segment) bool { return s.ID == segmentID })
	if i < 0 {
		return kanban.ErrNotFound
	}
	if len(segs) == 1 {
		return kanban.ErrLastSegment
	}
	if f.segmentInUse(userID, segmentID) {
		return kanban.ErrSegmentInUse
	}
	f.segsByUser[userID] = slices.Delete(segs, i, i+1)
	return nil
}

// segmentInUse dice si un proyecto o una acción del usuario usa el segmento.
func (f *fakeRepo) segmentInUse(userID, segmentID string) bool {
	for _, p := range f.projects {
		if p.UserID == userID && p.SegmentID == segmentID {
			return true
		}
	}
	for _, a := range f.actions {
		if a.na.UserID == userID && a.na.SegmentID == segmentID {
			return true
		}
	}
	return false
}

func (f *fakeRepo) Filters(_ context.Context, userID string) (kanban.Filter, error) {
	if err := f.err("Filters"); err != nil {
		return kanban.Filter{}, err
	}
	return f.filters[userID], nil
}

func (f *fakeRepo) SaveFilters(_ context.Context, userID string, flt kanban.Filter) error {
	if err := f.err("SaveFilters"); err != nil {
		return err
	}
	f.filters[userID] = flt
	return nil
}

// fakeIDs genera ids predecibles: new-1, new-2...
type fakeIDs struct {
	n   int
	err error
}

func (f *fakeIDs) New() (string, error) {
	if f.err != nil {
		return "", f.err
	}
	f.n++
	return fmt.Sprintf("new-%d", f.n), nil
}

func newService(f *fakeRepo) (*Service, *fakeIDs) {
	ids := &fakeIDs{}
	return NewService(f, ids, clock.Fake{T: now}), ids
}

// failStartOfDay hace que startOfDay falle con errBoom para el día day (AAAA-MM-DD) y responde igual que el original para los demás. Los tests que lo usan no van en paralelo: el seam es global. t.Cleanup lo restaura.
func failStartOfDay(t *testing.T, day string) {
	t.Helper()
	orig := startOfDay
	t.Cleanup(func() { startOfDay = orig })
	startOfDay = func(d string, loc *time.Location) (time.Time, error) {
		if d == day {
			return time.Time{}, errBoom
		}
		return orig(d, loc)
	}
}

// somedayCall es lo que el servicio le pide al repo para marcar o reactivar una acción como Algún día.
type somedayCall struct {
	userID, actionID string
	someday          bool
}

// SetSomeday aplica el contrato del puerto: ajena o inexistente es kanban.ErrNotFound y hecha es kanban.ErrAlreadyDone. Guarda la llamada solo si escribe.
func (f *fakeRepo) SetSomeday(_ context.Context, userID, actionID string, someday bool) error {
	if err := f.err("SetSomeday"); err != nil {
		return err
	}
	for i, a := range f.actions {
		if a.na.ID == actionID && a.na.UserID == userID {
			if a.done {
				return kanban.ErrAlreadyDone
			}
			f.somedaySets = append(f.somedaySets, somedayCall{userID: userID, actionID: actionID, someday: someday})
			f.actions[i].na.Someday = someday
			return nil
		}
	}
	return kanban.ErrNotFound
}

// OpenSomeday devuelve las abiertas del usuario en Algún día, en el orden del fixture. Ordenar es cosa de la base.
func (f *fakeRepo) OpenSomeday(_ context.Context, userID string) ([]inbox.NextAction, error) {
	if err := f.err("OpenSomeday"); err != nil {
		return nil, err
	}
	var out []inbox.NextAction
	for _, a := range f.actions {
		if a.na.UserID == userID && !a.done && a.na.Someday {
			out = append(out, a.na)
		}
	}
	return out, nil
}

// LinkProject guarda el vínculo en el proyecto del usuario. Que las áreas y los objetivos sean propios lo decide el adaptador: aquí el error se inyecta con fail. Lo ajeno o inexistente es kanban.ErrNotFound.
func (f *fakeRepo) LinkProject(_ context.Context, userID, projectID string, areaIDs, goalIDs []string) (inbox.Project, error) {
	if err := f.err("LinkProject"); err != nil {
		return inbox.Project{}, err
	}
	for i, p := range f.projects {
		if p.ID == projectID && p.UserID == userID {
			f.projects[i].AreaIDs, f.projects[i].GoalIDs = areaIDs, goalIDs
			return f.projects[i], nil
		}
	}
	return inbox.Project{}, kanban.ErrNotFound
}

// EditProject guarda la llamada y reemplaza título y descripción del proyecto del usuario; el estado, las fechas y los vínculos no cambian. Lo ajeno o inexistente es kanban.ErrNotFound (RN-19).
func (f *fakeRepo) EditProject(_ context.Context, userID, projectID, title string, description *string) (inbox.Project, error) {
	if err := f.err("EditProject"); err != nil {
		return inbox.Project{}, err
	}
	f.projectEdits = append(f.projectEdits, projectEditCall{userID: userID, projectID: projectID, title: title, description: description})
	for i, p := range f.projects {
		if p.ID == projectID && p.UserID == userID {
			f.projects[i].Title, f.projects[i].Description = title, description
			return f.projects[i], nil
		}
	}
	return inbox.Project{}, kanban.ErrNotFound
}

// DeleteProject guarda la llamada y borra el proyecto del usuario. Lo ajeno o inexistente es kanban.ErrNotFound (RN-19).
func (f *fakeRepo) DeleteProject(_ context.Context, userID, projectID string) error {
	if err := f.err("DeleteProject"); err != nil {
		return err
	}
	f.projectDeletes = append(f.projectDeletes, projectDeleteCall{userID: userID, projectID: projectID})
	i := slices.IndexFunc(f.projects, func(p inbox.Project) bool { return p.ID == projectID && p.UserID == userID })
	if i < 0 {
		return kanban.ErrNotFound
	}
	f.projects = slices.Delete(f.projects, i, i+1)
	return nil
}
