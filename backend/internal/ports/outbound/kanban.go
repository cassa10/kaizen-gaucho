package outbound

import (
	"context"
	"time"

	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/inbox"
	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/kanban"
)

// KanbanRepository es el acceso del kanban. Reusa los métodos del Inbox (contextos, siembra y contexto por id). Toda consulta filtra por user_id (RN-19): un recurso ajeno no se encuentra.
type KanbanRepository interface {
	InboxRepository
	// CheckFilter devuelve kanban.ErrNotFound si el segmento o el proyecto del filtro no existen o son de otro usuario. Un campo nil no se revisa.
	CheckFilter(ctx context.Context, userID string, f kanban.Filter) error
	// OpenActions devuelve las Acciones Siguientes abiertas del usuario que cumplen el filtro.
	OpenActions(ctx context.Context, userID string, f kanban.Filter) ([]inbox.NextAction, error)
	// ListProjects devuelve los proyectos del usuario, ordenados por título, con el conteo de sus acciones (RN-32). Un status nil no filtra.
	ListProjects(ctx context.Context, userID string, status *inbox.ProjectStatus) ([]inbox.Project, error)
	// InsertProject guarda un proyecto del usuario p.UserID. Devuelve kanban.ErrNotFound si el segmento no es suyo (RN-19).
	InsertProject(ctx context.Context, p inbox.Project) error
	// InsertNextAction guarda una Acción Siguiente abierta del usuario en su proyecto, en una transacción que bloquea la fila del proyecto y hereda su segmento. Devuelve inbox.ErrProjectNotFound o inbox.ErrContextNotFound si el proyecto o el contexto no existen o son de otro usuario (RN-19).
	InsertNextAction(ctx context.Context, a inbox.NextAction) (inbox.NextAction, error)
	// CompleteNextAction marca hecha la acción del usuario con at, salvo que ya lo esté: entonces la devuelve sin cambios (idempotente). Devuelve kanban.ErrNotFound si no existe o es de otro usuario.
	CompleteNextAction(ctx context.Context, userID, actionID string, at time.Time) (inbox.NextAction, error)
	// FindProjectDetail devuelve el proyecto del usuario con sus acciones (abiertas primero). Devuelve kanban.ErrNotFound si no existe o es de otro usuario.
	FindProjectDetail(ctx context.Context, userID string, projectID string) (inbox.ProjectDetail, error)
	// UpdateProjectStatus cambia el estado del proyecto del usuario en una transacción que bloquea su fila y aplica la regla de cierre (RN-31). Devuelve kanban.OpenActionsError si cierra con acciones abiertas sin confirmar, y kanban.ErrNotFound si no existe o es de otro usuario.
	UpdateProjectStatus(ctx context.Context, userID, projectID string, status inbox.ProjectStatus, closeOpen bool, at time.Time) (inbox.Project, error)
	// FindAction devuelve kanban.ErrNotFound si la acción no existe o es de otro usuario.
	FindAction(ctx context.Context, userID, id string) (kanban.ActionSnapshot, error)
	// MoveAction cambia el contexto de la acción. Devuelve kanban.ErrAlreadyDone si la acción ya estaba hecha al escribir.
	MoveAction(ctx context.Context, userID, actionID, contextID string) error
	// BatchDone bloquea las acciones pedidas, llama a kanban.CheckBatch y, si pasa, las marca hechas con doneAt en una transacción.
	BatchDone(ctx context.Context, userID string, ids []string, doneAt time.Time) error
	// InsertContext guarda un contexto propio al final de la lista (sort_order = máximo + 1).
	InsertContext(ctx context.Context, userID string, c inbox.Context) error
	// Filters devuelve el filtro guardado del usuario en user_settings, vacío si no hay.
	Filters(ctx context.Context, userID string) (kanban.Filter, error)
	SaveFilters(ctx context.Context, userID string, f kanban.Filter) error
}
