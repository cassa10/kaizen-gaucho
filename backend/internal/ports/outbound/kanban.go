package outbound

import (
	"context"
	"time"

	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/inbox"
	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/kanban"
	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/reading"
)

// DayChange es el cambio de planes de la fecha de una acción, como lo pide SetActionDay: Date es el inicio del día nuevo (nil quita la fecha), Add la fecha del plan donde entra y Remove las fechas de las que sale. NewPlanID es el id del plan si el de Add no existe.
type DayChange struct {
	Date      *time.Time
	Add       *string
	Remove    []string
	NewPlanID string
}

// ReminderEdit es la nueva hora y las horas de aviso de un recordatorio. Va acá y no el inbound.ReminderInput porque el puerto de salida no importa el de entrada.
type ReminderEdit struct {
	At              time.Time
	WarnBeforeHours int
}

// ActionEdit es lo que EditAction escribe. Day nil no toca la fecha ni los planes.
type ActionEdit struct {
	Title       string
	Description *string
	UpdatedAt   time.Time // versión exigida bajo el bloqueo de la acción
	Delegation  *inbox.Delegation
	Day         *DayChange
	Reminder    *ReminderEdit
}

// KanbanRepository es el acceso del kanban. Reusa los métodos del Inbox (contextos, siembra y contexto por id). Toda consulta filtra por user_id (RN-19): un recurso ajeno no se encuentra.
type KanbanRepository interface {
	InboxRepository
	// CheckFilter devuelve kanban.ErrNotFound si el segmento o el proyecto del filtro no existen o son de otro usuario. Un campo nil no se revisa.
	CheckFilter(ctx context.Context, userID string, f kanban.Filter) error
	// OpenActions devuelve las Acciones Siguientes abiertas del usuario que cumplen el filtro, sin los recordatorios ni Algún día (RN-45). Las de proyectos En Pausa solo salen con f.ShowPaused o con f.ProjectID (RN-46).
	OpenActions(ctx context.Context, userID string, f kanban.Filter) ([]inbox.NextAction, error)
	// ListProjects devuelve los proyectos del usuario con el conteo de sus acciones (RN-32): con status future, en el orden de la Bolsa (RN-44); si no, por título. Un status nil no filtra.
	ListProjects(ctx context.Context, userID string, status *inbox.ProjectStatus) ([]inbox.Project, error)
	// InsertProject guarda un proyecto del usuario p.UserID. Devuelve kanban.ErrNotFound si el segmento no es suyo (RN-19).
	InsertProject(ctx context.Context, p inbox.Project) error
	// InsertNextAction guarda una Acción Siguiente abierta del usuario en su proyecto, en una transacción que bloquea la fila del proyecto y hereda su segmento. Guarda su delegación (RN-37), si tiene. Si el proyecto está En Pausa, lo pasa a active en la misma transacción (RN-46, kanban.StatusAfterNewAction). Devuelve inbox.ErrProjectNotFound o inbox.ErrContextNotFound si el proyecto o el contexto no existen o son de otro usuario (RN-19).
	InsertNextAction(ctx context.Context, a inbox.NextAction) (inbox.NextAction, error)
	// CompleteNextAction marca hecha la acción del usuario, salvo que ya lo esté: entonces la devuelve sin cambios (idempotente). El sello lo pone la base después del bloqueo. Devuelve kanban.ErrNotFound si no existe o es de otro usuario.
	CompleteNextAction(ctx context.Context, userID, actionID string) (inbox.NextAction, error)
	// FindProjectDetail devuelve el proyecto del usuario con sus acciones (abiertas primero) y sus postergaciones (en el orden en que se hicieron, seq). Devuelve kanban.ErrNotFound si no existe o es de otro usuario.
	FindProjectDetail(ctx context.Context, userID string, projectID string) (inbox.ProjectDetail, error)
	// PostponeTargetDate pospone la fecha objetivo del proyecto del usuario en una transacción que bloquea su fila: llama a kanban.CheckPostponement con la fecha bloqueada, guarda p en el historial (ID, NewDate y Reason vienen en p) y cambia target_date a p.NewDate. El instante PostponedAt lo sella el repo dentro de esa transacción, después del bloqueo. Devuelve p con PreviousDate, la fecha que había, y PostponedAt. Devuelve kanban.ErrNotFound si el proyecto no existe o es de otro usuario, kanban.ErrNoTargetDate si no tiene fecha objetivo y kanban.ErrInvalidPostponementDate si la nueva no es posterior. Ningún error escribe.
	PostponeTargetDate(ctx context.Context, userID, projectID string, p inbox.Postponement) (inbox.Postponement, error)
	// UpdateProjectStatus cambia el estado del proyecto del usuario en una transacción que bloquea su fila y aplica la regla de cierre (RN-31). El sello lo pone la base después del bloqueo. Devuelve kanban.OpenActionsError si cierra con acciones abiertas sin confirmar, y kanban.ErrNotFound si no existe o es de otro usuario. moves va en la misma transacción; una nota o un destino que no corresponden es reading.ErrNoteMoves (RN-72).
	UpdateProjectStatus(ctx context.Context, userID, projectID string, status inbox.ProjectStatus, closeOpen bool, moves []reading.NoteMove) (inbox.Project, error)
	// EditProject reemplaza título y descripción del proyecto del usuario en una transacción que bloquea su fila (RN-67). No toca estado, fechas, vínculos ni posición; el sello lo pone la base después del bloqueo. Devuelve kanban.ErrNotFound si no existe o es de otro usuario.
	EditProject(ctx context.Context, userID, projectID, title string, description *string) (inbox.Project, error)
	// DeleteProject borra el proyecto del usuario en una transacción que bloquea sus filas en el orden que documenta el adaptador (RN-67). Devuelve kanban.ErrNotFound si no existe o es de otro usuario.
	DeleteProject(ctx context.Context, userID, projectID string) error
	// LinkProject reemplaza el vínculo completo del proyecto del usuario en una transacción (RN-57): comprueba que las áreas y los objetivos sean del usuario y cada objetivo de una de esas áreas, y si no devuelve kanban.ErrInvalidLinkArea y kanban.ErrInvalidLinkGoal (juntos, errors.Join) sin escribir. Las listas llegan sin repetidos. Devuelve kanban.ErrNotFound si el proyecto no existe o es de otro usuario.
	LinkProject(ctx context.Context, userID, projectID string, areaIDs, goalIDs []string) (inbox.Project, error)
	// ReorderFutureProjects guarda el orden de la Bolsa del usuario en una transacción que bloquea sus proyectos future y llama a kanban.CheckFutureOrder: ids tiene que ser exactamente esos proyectos. Si no, devuelve kanban.ErrInvalidFutureOrder y no escribe.
	ReorderFutureProjects(ctx context.Context, userID string, ids []string) error
	// FindAction devuelve kanban.ErrNotFound si la acción no existe o es de otro usuario.
	FindAction(ctx context.Context, userID, id string) (kanban.ActionSnapshot, error)
	// MoveAction cambia el contexto de la acción y su delegación: con d nil, los campos de Delegar quedan NULL (RN-37). Devuelve kanban.ErrAlreadyDone si la acción ya estaba hecha al escribir.
	MoveAction(ctx context.Context, userID, actionID, contextID string, d *inbox.Delegation) error
	// UserTimezone devuelve la zona horaria IANA del usuario (users.timezone). Lo ajeno o inexistente responde kanban.ErrNotFound.
	UserTimezone(ctx context.Context, userID string) (string, error)
	// TodayActions devuelve las Acciones Siguientes abiertas del usuario que no son recordatorios, Algún día (RN-45) ni del contexto Delegar, y tienen action_date < before, en orden de action_date, created_at e id. before es el corte exclusivo: el inicio de mañana en la zona del usuario (Para hoy) o el del próximo lunes (En Espera) (ADR-0014).
	TodayActions(ctx context.Context, userID string, before time.Time) ([]kanban.TodayAction, error)
	// SetActionDay fija (date no nil) o quita (nil) la fecha "para hoy" o "para mañana" (action_date) de la acción del usuario y sincroniza los planes del día en una transacción. add es la fecha del plan donde entra la acción: si no existe, se crea con newPlanID; remove son las fechas de las que sale, y un plan que no existe no se crea. Devuelve kanban.ErrNotFound si no existe o es de otro usuario, kanban.ErrAlreadyDone si ya está hecha, kanban.ErrReminderNotTodayable si es un recordatorio con fecha, dailyplan.ErrActionNotPlannable si con fecha es delegada o Algún día, y dailyplan.ErrPlanFull si no entra como secundaria. Ningún error escribe.
	SetActionDay(ctx context.Context, userID, actionID string, date *time.Time, add *string, remove []string, newPlanID string) error
	// EditAction reemplaza título, descripción y, según e, fecha y planes, delegación o recordatorio. Si cambia la fecha, conserva el orden de locks de SetActionDay (cuenta, planes, acciones). Compara e.UpdatedAt con la versión bloqueada y devuelve kanban.ErrActionChanged si difiere. Una acción ajena o inexistente da kanban.ErrNotFound y una hecha, kanban.ErrAlreadyDone. Ningún error escribe.
	EditAction(ctx context.Context, userID, actionID string, e ActionEdit) error
	// OpenReminders devuelve los recordatorios abiertos (is_reminder y no hechos) del usuario que no son de Algún día (RN-45). El vencimiento y el orden los pone el app.
	OpenReminders(ctx context.Context, userID string) ([]kanban.ReminderView, error)
	// SetSomeday marca (true) o reactiva (false) la acción del usuario como Algún día (RN-45). Solo cambia la marca. Devuelve kanban.ErrNotFound si no existe o es de otro usuario y kanban.ErrAlreadyDone si ya está hecha.
	SetSomeday(ctx context.Context, userID, actionID string, someday bool) error
	// OpenSomeday devuelve las acciones abiertas del usuario en Algún día (RN-45), por created_at e id.
	OpenSomeday(ctx context.Context, userID string) ([]inbox.NextAction, error)
	// DelegatedDue devuelve las delegadas abiertas del usuario (contexto Delegar, RN-37) que no son recordatorios ni Algún día (RN-45) y tienen follow_up_date < before, en orden de follow_up_date e id. before es el inicio del día siguiente en la zona del usuario (ADR-0014). Trae id, título, contexto y delegación. El vencimiento lo pone el app.
	DelegatedDue(ctx context.Context, userID string, before time.Time) ([]inbox.NextAction, error)
	// RescheduleReminder cambia reminder_at y warn_before_hours del recordatorio del usuario. Devuelve kanban.ErrNotFound si no existe o es de otro usuario, kanban.ErrAlreadyDone si ya está hecho y kanban.ErrNotAReminder si no es un recordatorio.
	RescheduleReminder(ctx context.Context, userID, actionID string, reminderAt time.Time, warnBeforeHours int) error
	// BatchDone bloquea las acciones pedidas, llama a kanban.CheckBatch y, si pasa, las marca hechas en una transacción. El sello (done_at y updated_at) lo pone la base después del bloqueo.
	BatchDone(ctx context.Context, userID string, ids []string) error
	// InsertContext guarda un contexto propio al final de la lista (sort_order = máximo + 1), con el color de c.
	InsertContext(ctx context.Context, userID string, c inbox.Context) error
	// UpdateContext cambia el nombre y/o el color del contexto del usuario; nil no toca ese campo. Un nombre solo cambia en un contexto propio: en un predefinido, kanban.ErrSystemContext; el color cambia en cualquiera (RN-42, RN-51). Devuelve kanban.ErrNotFound si no existe o es de otro usuario; una acción que lo use no lo impide (RN-42).
	UpdateContext(ctx context.Context, userID, contextID string, name *string, color *inbox.ContextColor) error
	// DeleteContext borra el contexto del usuario. Devuelve kanban.ErrNotFound si no existe o es de otro usuario, y kanban.ErrContextInUse si una acción lo usa (la FK no tiene ON DELETE).
	DeleteContext(ctx context.Context, userID, contextID string) error
	// InsertSegment guarda un segmento propio al final de la lista (sort_order = máximo + 1). Un nombre que ya usa otro segmento del usuario responde kanban.ErrSegmentNameTaken.
	InsertSegment(ctx context.Context, userID string, s inbox.Segment) error
	// RenameSegment cambia el nombre del segmento del usuario y lo devuelve. Devuelve kanban.ErrNotFound si no existe o es de otro usuario, y kanban.ErrSegmentNameTaken si el nombre ya lo usa otro.
	RenameSegment(ctx context.Context, userID, segmentID, name string) (inbox.Segment, error)
	// DeleteSegment borra el segmento del usuario en una transacción que bloquea todos sus segmentos (RN-41). Devuelve kanban.ErrNotFound si no existe o es ajeno, kanban.ErrLastSegment si es el único y kanban.ErrSegmentInUse si un proyecto o una acción lo usa.
	DeleteSegment(ctx context.Context, userID, segmentID string) error
	// Filters devuelve el filtro guardado del usuario en user_settings, vacío si no hay.
	Filters(ctx context.Context, userID string) (kanban.Filter, error)
	SaveFilters(ctx context.Context, userID string, f kanban.Filter) error
}
