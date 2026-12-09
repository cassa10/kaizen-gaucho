package inbound

import (
	"context"

	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/inbox"
	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/kanban"
)

// CreateProjectCommand es el pedido de crear un proyecto tal como llega del cliente. Un campo vacío es un campo ausente.
type CreateProjectCommand struct {
	Title       string
	SegmentID   string
	Status      string // vacío: active
	Description string
	TargetDate  string // AAAA-MM-DD
}

// CreateNextActionCommand es el pedido de crear una Acción Siguiente en un proyecto tal como llega del cliente. Los ids ya vienen canonizados.
type CreateNextActionCommand struct {
	Title     string
	ContextID string
	ProjectID string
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
	// UpdateProjectStatus cambia el estado de un proyecto. Cerrar con acciones abiertas exige closeOpen (RN-31); lo ajeno o inexistente responde inbox.ErrProjectNotFound.
	UpdateProjectStatus(ctx context.Context, userID string, projectID string, status inbox.ProjectStatus, closeOpen bool) (inbox.Project, error)
	// CreateNextAction crea una Acción Siguiente abierta en un proyecto del usuario y hereda su segmento. Lo ajeno o inexistente, proyecto o contexto, responde inbox.ErrProjectNotFound o inbox.ErrContextNotFound (RN-19).
	CreateNextAction(ctx context.Context, userID string, cmd CreateNextActionCommand) (inbox.NextAction, error)
	// CompleteNextAction marca hecha una Acción Siguiente del usuario; si ya estaba hecha, la devuelve sin cambios. Lo ajeno o inexistente responde inbox.ErrNextActionNotFound (RN-19).
	CompleteNextAction(ctx context.Context, userID string, actionID string) (inbox.NextAction, error)
	Filters(ctx context.Context, userID string) (kanban.Filter, error)
	SaveFilters(ctx context.Context, userID string, f kanban.Filter) error
	MoveAction(ctx context.Context, userID, actionID, contextID string) error
	BatchDone(ctx context.Context, userID string, ids []string) error
	CreateContext(ctx context.Context, userID, name string) (inbox.Context, error)
}
