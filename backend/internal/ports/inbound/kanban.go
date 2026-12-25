package inbound

import (
	"context"
	"time"

	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/inbox"
	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/kanban"
	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/reading"
)

// CreateProjectCommand es el pedido de crear un proyecto tal como llega del cliente. Description vacía es ausente; en Status y TargetDate nil es ausente y "" es inválido.
type CreateProjectCommand struct {
	Title       string
	SegmentID   string
	Status      *string // nil: active
	Description string
	TargetDate  *string // AAAA-MM-DD; nil: sin fecha
}

// EditProjectCommand es el pedido de editar un proyecto tal como llega del cliente (RN-67). Title ausente llega vacío. Description nil es ausente y el caso de uso lo rechaza; "" la quita (el borde manda "" cuando llega null).
type EditProjectCommand struct {
	Title       string
	Description *string
}

// CreateNextActionCommand es el pedido de crear una Acción Siguiente en un proyecto tal como llega del cliente. Los ids ya vienen canonizados.
type CreateNextActionCommand struct {
	Title     string
	ContextID string
	ProjectID string
	// DelegatedTo y FollowUpDate son la persona y la fecha de Delegar (RN-37). Nil es ausente.
	DelegatedTo  *string
	FollowUpDate *string
}

// UpdateInput es el pedido de actualizar una Acción Siguiente tal como llega del cliente. Exactamente uno de los cinco campos viene; nil es ausente. Today true la pone para hoy y false la quita. Tomorrow true la pone para mañana y la suma al plan de mañana (RN-54), sin tocar el de hoy; false la quita de los planes de hoy y de mañana. Reminder reprograma un recordatorio. Someday true la manda a Algún día y false la reactiva (RN-45).
type UpdateInput struct {
	ContextID *string
	Today     *bool
	Tomorrow  *bool
	Reminder  *ReminderInput
	Someday   *bool
	// DelegatedTo y FollowUpDate son la persona y la fecha de Delegar (RN-37). Solo viajan con ContextID; no cuentan como el campo principal.
	DelegatedTo  *string
	FollowUpDate *string
}

// ReminderInput es la nueva fecha y hora de un recordatorio y sus horas de aviso.
type ReminderInput struct {
	ReminderAt      time.Time
	WarnBeforeHours int
}

// EditInput es el pedido de editar una Acción Siguiente o un recordatorio tal como llega del cliente (RN-60). Reemplaza título, descripción y fechas: Description vacía borra la descripción y ActionDate nil es sin fecha. ReminderAt y WarnBeforeHours van juntos y solo en un recordatorio; lo que falte, o lo que sobre en una acción común, lo responde el caso de uso. DelegatedTo y FollowUpDate solo en una acción de Delegar.
type EditInput struct {
	Title           string
	Description     string
	UpdatedAt       time.Time // versión que vio el cliente
	ActionDate      *string   // AAAA-MM-DD; nil: sin fecha
	DelegatedTo     *string
	FollowUpDate    *string
	ReminderAt      *time.Time
	WarnBeforeHours *int
}

// Kanban son los casos de uso del tablero por contexto (E4). Todos reciben el user_id del token.
type Kanban interface {
	Board(ctx context.Context, userID string, f kanban.Filter) ([]kanban.Group, error)
	Segments(ctx context.Context, userID string) ([]inbox.Segment, error)
	// Projects lista los proyectos del usuario; un status nil no filtra.
	Projects(ctx context.Context, userID string, status *inbox.ProjectStatus) ([]inbox.Project, error)
	CreateProject(ctx context.Context, userID string, cmd CreateProjectCommand) (inbox.Project, error)
	// ProjectDetail devuelve un proyecto con sus acciones; lo ajeno o inexistente responde inbox.ErrProjectNotFound.
	ProjectDetail(ctx context.Context, userID string, projectID string) (inbox.ProjectDetail, error)
	// PostponeTargetDate pospone la fecha objetivo de un proyecto a newDate (AAAA-MM-DD) con un motivo obligatorio (RN-47). Una fecha o un motivo inválidos responden kanban.ErrInvalidNewDate y kanban.ErrInvalidPostponementReason, juntos si son los dos (errors.Join); una fecha que no es posterior a la actual, kanban.ErrInvalidPostponementDate; un proyecto sin fecha objetivo, kanban.ErrNoTargetDate; lo ajeno o inexistente, inbox.ErrProjectNotFound (RN-19).
	PostponeTargetDate(ctx context.Context, userID, projectID, newDate, reason string) (inbox.Postponement, error)
	// UpdateProjectStatus cambia el estado de un proyecto. Cerrar con acciones abiertas exige closeOpen (RN-31); lo ajeno o inexistente responde inbox.ErrProjectNotFound. moves cambia de lugar notas del proyecto en la misma operación, solo al cerrar; si no, reading.ErrNoteMoves (RN-72).
	UpdateProjectStatus(ctx context.Context, userID string, projectID string, status inbox.ProjectStatus, closeOpen bool, moves []reading.NoteMove) (inbox.Project, error)
	// EditProject reemplaza título y descripción de un proyecto del usuario, en cualquier estado (RN-67). Un título o una descripción inválidos, o ausentes, responden kanban.ErrInvalidProjectTitle y kanban.ErrInvalidProjectDescription, juntos si son los dos (errors.Join); lo ajeno o inexistente, inbox.ErrProjectNotFound (RN-19).
	EditProject(ctx context.Context, userID, projectID string, cmd EditProjectCommand) (inbox.Project, error)
	// DeleteProject borra un proyecto del usuario, en cualquier estado (RN-67): sus acciones quedan sin proyecto. Lo ajeno o inexistente responde inbox.ErrProjectNotFound (RN-19).
	DeleteProject(ctx context.Context, userID, projectID string) error
	// LinkProject reemplaza el vínculo completo del proyecto con sus áreas y objetivos (RN-57); las dos listas vacías lo quitan. Una lista ausente (nil), un id vacío, repetido o ajeno, y un objetivo de un área que no está en la lista responden kanban.ErrInvalidLinkArea y kanban.ErrInvalidLinkGoal (juntos, errors.Join). Un proyecto ajeno o inexistente responde inbox.ErrProjectNotFound (RN-19).
	LinkProject(ctx context.Context, userID, projectID string, areaIDs, goalIDs []string) (inbox.Project, error)
	// ReorderFutureProjects guarda el orden de la Bolsa (RN-44): ids tiene que ser exactamente los proyectos future del usuario, sin repetir, en el orden pedido. Otra cosa, un id ajeno incluido, responde kanban.ErrInvalidFutureOrder.
	ReorderFutureProjects(ctx context.Context, userID string, ids []string) error
	// CreateNextAction crea una Acción Siguiente abierta en un proyecto del usuario y hereda su segmento. Lo ajeno o inexistente, proyecto o contexto, responde inbox.ErrProjectNotFound o inbox.ErrContextNotFound (RN-19). Con el contexto Delegar exige persona y fecha; fuera de Delegar no las admite (RN-37).
	CreateNextAction(ctx context.Context, userID string, cmd CreateNextActionCommand) (inbox.NextAction, error)
	// CompleteNextAction marca hecha una Acción Siguiente del usuario; si ya estaba hecha, la devuelve sin cambios. Lo ajeno o inexistente responde inbox.ErrNextActionNotFound (RN-19).
	CompleteNextAction(ctx context.Context, userID string, actionID string) (inbox.NextAction, error)
	Filters(ctx context.Context, userID string) (kanban.Filter, error)
	SaveFilters(ctx context.Context, userID string, f kanban.Filter) error
	// UpdateNextAction cambia el contexto, fija/quita la acción de hoy o de mañana, reprograma un recordatorio o marca/desmarca Algún día. Exige exactamente un campo (kanban.ErrInvalidUpdate). Lo ajeno o inexistente responde kanban.ErrNotFound; la hecha, kanban.ErrAlreadyDone; un recordatorio no va a hoy ni a mañana, kanban.ErrReminderNotTodayable; reprogramar lo que no es recordatorio, kanban.ErrNotAReminder; horas de aviso fuera de 0..720, kanban.ErrInvalidWarnBeforeHours.
	UpdateNextAction(ctx context.Context, userID, actionID string, input UpdateInput) error
	// EditNextAction reemplaza título, descripción y fechas de una Acción Siguiente abierta del usuario o de un recordatorio, en una transacción (RN-60). Lo ajeno o inexistente responde kanban.ErrNotFound (RN-19); la hecha, kanban.ErrAlreadyDone; un título o una descripción inválidos, inbox.ErrInvalidTitle o kanban.ErrInvalidActionDescription; una fecha mal escrita, kanban.ErrInvalidActionDate; reminder_at o warn_before_hours de un recordatorio que faltan, inbox.ErrInvalidReminder o kanban.ErrInvalidWarnBeforeHours; una fecha en un recordatorio o en una delegada, kanban.ErrActionDateNotAllowed; persona o seguimiento en un recordatorio, inbox.ErrReminderNotDelegable; reminder_at o warn_before_hours en una acción común, kanban.ErrNotAReminder; horas de aviso fuera de 0..720, kanban.ErrInvalidWarnBeforeHours; una fecha que no entra en el plan, dailyplan.ErrPlanFull. Ningún error escribe.
	EditNextAction(ctx context.Context, userID, actionID string, in EditInput) error
	// Today devuelve la vista "Para hoy" del usuario, con la fecha de hoy en su zona horaria.
	Today(ctx context.Context, userID string) (kanban.TodayView, error)
	// Reminders devuelve los recordatorios abiertos del usuario con su vencimiento: vencidos, próximos y el resto; dentro de cada grupo, por reminder_at.
	Reminders(ctx context.Context, userID string) ([]kanban.ReminderView, error)
	// ReminderCounts cuenta los recordatorios abiertos del usuario vencidos y próximos (RN-62), sin traer la lista.
	ReminderCounts(ctx context.Context, userID string) (kanban.ReminderCounts, error)
	// Someday devuelve las acciones abiertas del usuario en Algún día (RN-45), por created_at e id.
	Someday(ctx context.Context, userID string) ([]inbox.NextAction, error)
	BatchDone(ctx context.Context, userID string, ids []string) error
	// CreateContext guarda un contexto propio. Sin color (nil) queda en el por defecto (RN-51); uno fuera de la paleta, "" incluido, responde kanban.ErrInvalidContextColor.
	CreateContext(ctx context.Context, userID, name string, color *string) (inbox.Context, error)
	// UpdateContext cambia el nombre y/o el color de un contexto; nil no toca ese campo y los dos nil responden kanban.ErrInvalidContextUpdate. El código no cambia y una acción que lo use no lo bloquea (RN-42). Un nombre inválido responde kanban.ErrInvalidContextName; un color fuera de la paleta, kanban.ErrInvalidContextColor; lo ajeno o inexistente, inbox.ErrContextNotFound (RN-19); un predefinido con nombre, kanban.ErrSystemContext.
	UpdateContext(ctx context.Context, userID, contextID string, name, color *string) (inbox.Context, error)
	// DeleteContext borra un contexto propio (RN-42). Lo ajeno o inexistente responde inbox.ErrContextNotFound; un predefinido, kanban.ErrSystemContext; uno que usa una acción, kanban.ErrContextInUse.
	DeleteContext(ctx context.Context, userID, contextID string) error
	// CreateSegment guarda un segmento propio al final de la lista del usuario. Un nombre inválido responde kanban.ErrInvalidSegmentName (422).
	CreateSegment(ctx context.Context, userID, name string) (inbox.Segment, error)
	// RenameSegment cambia el nombre de un segmento del usuario. Lo ajeno o inexistente responde inbox.ErrSegmentNotFound (RN-19).
	RenameSegment(ctx context.Context, userID, segmentID, name string) (inbox.Segment, error)
	// DeleteSegment borra un segmento del usuario (RN-41). Lo ajeno o inexistente responde inbox.ErrSegmentNotFound; en uso, kanban.ErrSegmentInUse; el último, kanban.ErrLastSegment.
	DeleteSegment(ctx context.Context, userID, segmentID string) error
}
