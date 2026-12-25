package postgres

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"time"

	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/dailyplan"
	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/inbox"
	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/kanban"
	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/reading"
	"github.com/cassa10/kaizen-gaucho/backend/internal/ports/outbound"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// pgForeignKeyViolation es SQLSTATE 23503 (foreign_key_violation): una FK compuesta rechaza un recurso de otro usuario.
const pgForeignKeyViolation = "23503"

// KanbanRepository implementa outbound.KanbanRepository sobre las tablas del Kanban (migraciones 00004 y 00005). Embebe InboxRepository: contextos, siembra y segmentos vienen de ahí.
type KanbanRepository struct {
	InboxRepository
}

var _ outbound.KanbanRepository = KanbanRepository{}

func NewKanbanRepository(pool *pgxpool.Pool, ids outbound.IDGenerator) KanbanRepository {
	return KanbanRepository{InboxRepository: NewInboxRepository(pool, ids)}
}

// OpenActions devuelve las acciones abiertas del usuario que no son recordatorios ni Algún día (RN-45): el tablero no los muestra (tienen su lista). Los filtros se combinan con AND; un campo nil no filtra. Orden: created_at, id.
// Las de un proyecto En Pausa (RN-46) solo salen con f.ShowPaused o con f.ProjectID: filtrar por un proyecto lo muestra aunque esté pausado, porque el Usuario lo pidió de forma explícita. Una acción sin proyecto o de un proyecto que no está pausado sale siempre.
// El JOIN con segments trae el nombre del segmento y exige el mismo usuario (RN-19). segment_id es NOT NULL con FK compuesta: no pierde filas.
func (r KanbanRepository) OpenActions(ctx context.Context, userID string, f kanban.Filter) ([]inbox.NextAction, error) {
	rows, err := r.pool.Query(ctx,
		`SELECT na.id::text, na.user_id::text, na.title, na.context_id::text, na.segment_id::text, s.name, na.project_id::text, na.done, na.is_reminder, na.action_date, na.someday, na.description, na.delegated_to, na.follow_up_date, na.updated_at FROM next_actions na JOIN segments s ON s.id = na.segment_id AND s.user_id = na.user_id WHERE na.user_id = $1 AND NOT na.done AND NOT na.is_reminder AND NOT na.someday AND ($2::uuid IS NULL OR na.segment_id = $2) AND ($3::uuid IS NULL OR na.project_id = $3) AND ($4::bool OR $3::uuid IS NOT NULL OR NOT EXISTS (SELECT 1 FROM projects p WHERE p.id = na.project_id AND p.user_id = na.user_id AND p.status = 'paused')) ORDER BY na.created_at, na.id`,
		userID, f.SegmentID, f.ProjectID, f.ShowPaused)
	if err != nil {
		return nil, fmt.Errorf("listar acciones: %w", err)
	}
	actions, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (inbox.NextAction, error) {
		var a inbox.NextAction
		var to *string
		var followUp *time.Time
		err := row.Scan(append(actionFields(&a), &to, &followUp, &a.UpdatedAt)...)
		if to != nil && followUp != nil {
			a.Delegation = &inbox.Delegation{To: *to, FollowUp: *followUp}
		}
		return a, err
	})
	if err != nil {
		return nil, fmt.Errorf("leer acciones: %w", err)
	}
	return actions, nil
}

// projectsSelect es la proyección de un proyecto con el conteo de sus acciones: actions_total cuenta todas (hechas o no) y actions_done las hechas (RN-32); actions_someday cuenta las abiertas en Algún día (RN-45).
// Las áreas vinculadas van por orden de creación, y los objetivos por área y orden de creación (RN-57).
// ListProjects y FindProjectDetail la comparten para que el conteo sea el mismo. El agregado filtra por user_id igual que projects (RN-19).
const projectsSelect = `SELECT p.id::text, p.segment_id::text, p.title, p.status, p.description, ARRAY(SELECT pa.area_id::text FROM project_areas pa WHERE pa.project_id = p.id AND pa.user_id = $1 ORDER BY pa.area_id), ARRAY(SELECT pg.goal_id::text FROM project_goals pg WHERE pg.project_id = p.id AND pg.user_id = $1 ORDER BY pg.area_id, pg.goal_id), p.target_date, COALESCE(a.total, 0), COALESCE(a.done, 0), COALESCE(a.someday, 0) FROM projects p LEFT JOIN (SELECT project_id, count(*) AS total, count(*) FILTER (WHERE done) AS done, count(*) FILTER (WHERE someday AND NOT done) AS someday FROM next_actions WHERE user_id = $1 AND project_id IS NOT NULL GROUP BY project_id) a ON a.project_id = p.id`

// ListProjects devuelve los proyectos del usuario con el conteo de sus acciones (RN-32). Con status future van por position (RN-44); con cualquier otro filtro, o sin filtro, por título. Un status nil no filtra.
func (r KanbanRepository) ListProjects(ctx context.Context, userID string, status *inbox.ProjectStatus) ([]inbox.Project, error) {
	rows, err := r.pool.Query(ctx,
		projectsSelect+` WHERE p.user_id = $1 AND ($2::text IS NULL OR p.status = $2) ORDER BY CASE WHEN $2::text = 'future' THEN p.position END NULLS LAST, lower(p.title), p.id`,
		userID, status)
	if err != nil {
		return nil, fmt.Errorf("listar proyectos: %w", err)
	}
	projs, err := pgx.CollectRows(rows, scanProject)
	if err != nil {
		return nil, fmt.Errorf("leer proyectos: %w", err)
	}
	return projs, nil
}

// FindProjectDetail devuelve el proyecto del usuario con sus acciones (abiertas primero, luego hechas, por id en cada grupo) y sus postergaciones (RN-47), en el orden en que se hicieron (seq). Un id que no es uuid no existe (como FindItem). Lo ajeno o inexistente es kanban.ErrNotFound (RN-19).
func (r KanbanRepository) FindProjectDetail(ctx context.Context, userID, projectID string) (inbox.ProjectDetail, error) {
	cid, ok := canonicalID(projectID)
	if !ok {
		return inbox.ProjectDetail{}, kanban.ErrNotFound
	}
	// El alta de una acción solo verifica la existencia del proyecto y ya tiene transacción.
	tx, inCreation := ctx.Value(creationTxKey{}).(pgx.Tx)
	if !inCreation {
		var err error
		tx, err = r.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
		if err != nil {
			return inbox.ProjectDetail{}, fmt.Errorf("abrir transacción: %w", err)
		}
		defer func() { _ = tx.Rollback(ctx) }() // cierra la lectura: no hay nada que confirmar
	}

	rows, err := tx.Query(ctx, projectsSelect+` WHERE p.user_id = $1 AND p.id = $2`, userID, cid)
	if err != nil {
		return inbox.ProjectDetail{}, fmt.Errorf("buscar proyecto: %w", err)
	}
	p, err := pgx.CollectOneRow(rows, scanProject)
	if errors.Is(err, pgx.ErrNoRows) {
		return inbox.ProjectDetail{}, kanban.ErrNotFound
	}
	if err != nil {
		return inbox.ProjectDetail{}, fmt.Errorf("leer proyecto: %w", err)
	}
	rows, err = tx.Query(ctx,
		`SELECT na.id::text, na.user_id::text, na.title, na.context_id::text, na.segment_id::text, s.name, na.project_id::text, na.done, na.is_reminder, na.action_date, na.someday, na.description FROM next_actions na JOIN segments s ON s.id = na.segment_id AND s.user_id = na.user_id WHERE na.user_id = $1 AND na.project_id = $2 ORDER BY na.done, na.id`,
		userID, cid)
	if err != nil {
		return inbox.ProjectDetail{}, fmt.Errorf("listar acciones del proyecto: %w", err)
	}
	actions, err := pgx.CollectRows(rows, scanNextAction)
	if err != nil {
		return inbox.ProjectDetail{}, fmt.Errorf("leer acciones del proyecto: %w", err)
	}
	rows, err = tx.Query(ctx,
		`SELECT id::text, previous_date, new_date, reason, created_at FROM project_postponements WHERE user_id = $1 AND project_id = $2 ORDER BY seq`,
		userID, cid)
	if err != nil {
		return inbox.ProjectDetail{}, fmt.Errorf("listar postergaciones: %w", err)
	}
	postponements, err := pgx.CollectRows(rows, scanPostponement)
	if err != nil {
		return inbox.ProjectDetail{}, fmt.Errorf("leer postergaciones: %w", err)
	}
	return inbox.ProjectDetail{Project: p, Actions: actions, Postponements: postponements}, nil
}

// PostponeTargetDate pospone la fecha objetivo en una transacción. El FOR UPDATE bloquea el proyecto: dos postergaciones a la vez se ordenan y la segunda compara contra la fecha que dejó la primera. kanban.CheckPostponement decide con la fecha bloqueada; si rechaza, el rollback no deja nada escrito (RN-47). Lo ajeno, inexistente o con id mal formado es kanban.ErrNotFound (RN-19).
func (r KanbanRepository) PostponeTargetDate(ctx context.Context, userID, projectID string, p inbox.Postponement) (inbox.Postponement, error) {
	cid, ok := canonicalID(projectID)
	if !ok {
		return inbox.Postponement{}, kanban.ErrNotFound
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return inbox.Postponement{}, fmt.Errorf("abrir transacción: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }() // no-op después de Commit

	var current *time.Time
	err = tx.QueryRow(ctx, `SELECT target_date FROM projects WHERE id = $2 AND user_id = $1 FOR UPDATE`, userID, cid).Scan(&current)
	if errors.Is(err, pgx.ErrNoRows) {
		return inbox.Postponement{}, kanban.ErrNotFound
	}
	if err != nil {
		return inbox.Postponement{}, fmt.Errorf("bloquear proyecto: %w", err)
	}
	if err := kanban.CheckPostponement(current, p.NewDate); err != nil {
		return inbox.Postponement{}, err
	}
	p.PreviousDate = *current
	// El instante lo sella la base después del bloqueo, con clock_timestamp() y no now() (es el inicio de la transacción). Historial y updated_at usan ese mismo valor.
	if err := tx.QueryRow(ctx,
		`INSERT INTO project_postponements (id, user_id, project_id, previous_date, new_date, reason, created_at) VALUES ($1, $2, $3, $4, $5, $6, clock_timestamp()) RETURNING created_at`,
		p.ID, userID, cid, p.PreviousDate, p.NewDate, p.Reason).Scan(&p.PostponedAt); err != nil {
		return inbox.Postponement{}, fmt.Errorf("insertar postergación: %w", err)
	}
	if _, err := tx.Exec(ctx,
		`UPDATE projects SET target_date = $3, updated_at = $4 WHERE id = $2 AND user_id = $1`,
		userID, cid, p.NewDate, p.PostponedAt); err != nil {
		return inbox.Postponement{}, fmt.Errorf("cambiar fecha objetivo: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return inbox.Postponement{}, fmt.Errorf("confirmar postergación: %w", err)
	}
	return p, nil
}

// clockAfterLock lee clock_timestamp() dentro de la transacción, después de su bloqueo (FOR UPDATE o FOR NO KEY UPDATE): es el sello de las escrituras que siguen. No es now(), que es el inicio de la transacción, anterior a la espera del bloqueo.
func clockAfterLock(ctx context.Context, tx pgx.Tx) (time.Time, error) {
	var at time.Time
	if err := tx.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&at); err != nil {
		return time.Time{}, fmt.Errorf("leer el instante del bloqueo: %w", err)
	}
	return at, nil
}

// UpdateProjectStatus cambia el estado en una transacción. El FOR UPDATE bloquea el proyecto: ninguna acción abierta aparece entre el conteo y el cierre. El conteo es el de las acciones abiertas bloqueadas por id: una que se hace a la vez espera al commit. kanban.CheckClosure decide con ese conteo; si bloquea, el rollback deja todo como estaba (RN-31). Lo ajeno o inexistente es kanban.ErrNotFound (RN-19). El sello (updated_at del proyecto, y done_at y updated_at de las acciones que cierra) es el mismo instante, leído después de todos los bloqueos.
// Orden de locks: el proyecto y, al cerrar, sus acciones abiertas por id, como BatchDone y SavePlan; después, las notas de moves y la FK de su destino.
func (r KanbanRepository) UpdateProjectStatus(ctx context.Context, userID, projectID string, status inbox.ProjectStatus, closeOpen bool, moves []reading.NoteMove) (inbox.Project, error) {
	cid, ok := canonicalID(projectID)
	if !ok {
		return inbox.Project{}, kanban.ErrNotFound
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return inbox.Project{}, fmt.Errorf("abrir transacción: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }() // no-op después de Commit

	var locked int
	err = tx.QueryRow(ctx, `SELECT 1 FROM projects WHERE id = $2 AND user_id = $1 FOR UPDATE`, userID, cid).Scan(&locked)
	if errors.Is(err, pgx.ErrNoRows) {
		return inbox.Project{}, kanban.ErrNotFound
	}
	if err != nil {
		return inbox.Project{}, fmt.Errorf("bloquear proyecto: %w", err)
	}
	// Al cerrar, las abiertas se bloquean por id antes de contarlas: el conteo sale de las filas bloqueadas, y el UPDATE de cierre, sin ORDER BY, no se cruza con un lote (40P01). Otro estado no toca acciones: CheckClosure ignora el conteo.
	var open []string
	if kanban.IsClosing(status) {
		openRows, err := tx.Query(ctx, `SELECT id::text FROM next_actions WHERE user_id = $1 AND project_id = $2 AND NOT done ORDER BY id FOR UPDATE`, userID, cid)
		if err != nil {
			return inbox.Project{}, fmt.Errorf("bloquear acciones abiertas: %w", err)
		}
		open, err = pgx.CollectRows(openRows, pgx.RowTo[string])
		if err != nil {
			return inbox.Project{}, fmt.Errorf("leer acciones abiertas: %w", err)
		}
	}
	if err := kanban.CheckClosure(status, len(open), closeOpen); err != nil {
		return inbox.Project{}, err
	}
	at, err := clockAfterLock(ctx, tx)
	if err != nil {
		return inbox.Project{}, err
	}
	if closeOpen && kanban.IsClosing(status) {
		if _, err := tx.Exec(ctx, `UPDATE next_actions SET done = true, done_at = $3, updated_at = $3 WHERE user_id = $1 AND project_id = $2 AND NOT done`, userID, cid, at); err != nil {
			return inbox.Project{}, fmt.Errorf("cerrar acciones abiertas: %w", err)
		}
	}
	if len(moves) > 0 {
		if err := moveProjectNotes(ctx, tx, userID, cid, moves); err != nil {
			return inbox.Project{}, err
		}
	}
	// Entrar a la Bolsa (RN-44) manda el proyecto al final, con el shortcut de newProjectPosition. Si ya estaba en future, conserva su lugar. Salir no toca position.
	if _, err := tx.Exec(ctx,
		`UPDATE projects SET status = $3, position = CASE WHEN $3 = 'future' AND status <> 'future' THEN (SELECT COALESCE(MAX(position), 0) + 1 FROM projects WHERE user_id = $1 AND status = 'future') ELSE position END, updated_at = $4 WHERE id = $2 AND user_id = $1`,
		userID, cid, string(status), at); err != nil {
		return inbox.Project{}, fmt.Errorf("cambiar estado: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return inbox.Project{}, fmt.Errorf("confirmar cambio de estado: %w", err)
	}
	rows, err := r.pool.Query(ctx, projectsSelect+` WHERE p.user_id = $1 AND p.id = $2`, userID, cid)
	if err != nil {
		return inbox.Project{}, fmt.Errorf("leer proyecto: %w", err)
	}
	p, err := pgx.CollectOneRow(rows, scanProject)
	if err != nil {
		return inbox.Project{}, fmt.Errorf("leer proyecto: %w", err)
	}
	return p, nil
}

// moveProjectNotes cambia de lugar notas sin archivar del proyecto; las columnas quedan como en PlaceNote (archivar conserva el proyecto de origen). Una repetida, ajena, archivada o de otro proyecto deja filas sin tocar, y un destino ajeno o inexistente choca con la FK compuesta (23503): reading.ErrNoteMoves.
func moveProjectNotes(ctx context.Context, tx pgx.Tx, userID, projectID string, moves []reading.NoteMove) error {
	ids := make([]string, len(moves))
	types := make([]string, len(moves))
	targets := make([]*string, len(moves))
	for i, m := range moves {
		ids[i], types[i], targets[i] = m.ID, string(m.Place.Type), m.Place.ID
	}
	tag, err := tx.Exec(ctx, `UPDATE saved_items s SET archived = m.type = 'archive',
 project_id = CASE m.type WHEN 'archive' THEN s.project_id END,
 area_id = CASE m.type WHEN 'area' THEN m.target END,
 resource_id = CASE m.type WHEN 'resource' THEN m.target END
 FROM unnest($3::uuid[], $4::text[], $5::uuid[]) AS m(id, type, target)
 WHERE s.user_id = $1 AND s.project_id = $2 AND s.id = m.id AND NOT s.archived AND s.noted_at IS NOT NULL`,
		userID, projectID, ids, types, targets)
	if isForeignKeyViolation(err) {
		return reading.ErrNoteMoves
	}
	if err != nil {
		return fmt.Errorf("mover notas del proyecto: %w", err)
	}
	if tag.RowsAffected() != int64(len(moves)) {
		return reading.ErrNoteMoves
	}
	return nil
}

// newProjectPosition es el position de un proyecto que se inserta: al final de la Bolsa si entra como future (RN-44) y NULL si no. Lo comparten los INSERT de InsertProject y de Process: $2 es el user_id y $5 el status.
// shortcut: dos proyectos que entran a la Bolsa a la vez pueden repetir position (el orden sigue siendo determinístico por título e id), subir a bloquear al usuario si el orden exacto importa.
const newProjectPosition = `CASE WHEN $5::text = 'future' THEN (SELECT COALESCE(MAX(position), 0) + 1 FROM projects WHERE user_id = $2 AND status = 'future') END`

// InsertProject guarda el proyecto con su user_id. Un segmento de otro usuario choca con la FK compuesta (23503): kanban.ErrNotFound (RN-19).
func (r KanbanRepository) InsertProject(ctx context.Context, p inbox.Project) error {
	_, err := creationDBFor(ctx, r.pool).Exec(ctx,
		`INSERT INTO projects (id, user_id, segment_id, title, status, description, target_date, position) VALUES ($1, $2, $3, $4, $5, $6, $7, `+newProjectPosition+`)`,
		p.ID, p.UserID, p.SegmentID, p.Title, string(p.Status), p.Description, p.TargetDate)
	if isForeignKeyViolation(err) {
		return kanban.ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("insertar proyecto: %w", err)
	}
	return nil
}

// ReorderFutureProjects guarda el orden de la Bolsa en una transacción. Bloquea los proyectos future del usuario (FOR UPDATE): un cambio de estado concurrente de alguno espera al commit. kanban.CheckFutureOrder compara ids con lo bloqueado; si no coincide (también ante un id ajeno, que no se ve) el rollback no deja nada escrito. position es el lugar en ids, desde 1 (RN-44). Orden de locks: los proyectos por id.
func (r KanbanRepository) ReorderFutureProjects(ctx context.Context, userID string, ids []string) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("abrir transacción: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }() // no-op después de Commit

	rows, err := tx.Query(ctx, `SELECT id::text FROM projects WHERE user_id = $1 AND status = 'future' ORDER BY id FOR UPDATE`, userID)
	if err != nil {
		return fmt.Errorf("bloquear la Bolsa: %w", err)
	}
	current, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return fmt.Errorf("leer la Bolsa: %w", err)
	}
	if err := kanban.CheckFutureOrder(ids, current); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx,
		`UPDATE projects p SET position = o.ord FROM unnest($2::uuid[]) WITH ORDINALITY AS o(id, ord) WHERE p.user_id = $1 AND p.id = o.id`,
		userID, ids); err != nil {
		return fmt.Errorf("guardar orden: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("confirmar orden: %w", err)
	}
	return nil
}

// nextActionSelect es la proyección de una Acción Siguiente con el nombre de su segmento, sin WHERE: cada consulta agrega el suyo.
const nextActionSelect = `SELECT na.id::text, na.user_id::text, na.title, na.context_id::text, na.segment_id::text, s.name, na.project_id::text, na.done, na.is_reminder, na.action_date, na.someday, na.description FROM next_actions na JOIN segments s ON s.id = na.segment_id AND s.user_id = na.user_id`

// InsertNextAction guarda la acción en una transacción. El FOR UPDATE bloquea el proyecto y su segmento es el que hereda la acción. El chequeo explícito del contexto y la violación de su FK (un DeleteContext entre los dos) dan inbox.ErrContextNotFound: sin eso, un 500. La fila que se devuelve se lee dentro de la transacción. Guarda también la delegación (RN-37): sin ella, los dos campos quedan NULL. Si el proyecto estaba En Pausa, kanban.StatusAfterNewAction lo pasa a active en la misma transacción (RN-46). El sello (created_at y updated_at de la acción, y updated_at del proyecto si reactiva) es el mismo clock_timestamp() leído después del bloqueo, como PostponeTargetDate: now() es el inicio de la transacción, anterior a la espera del FOR UPDATE. Orden de locks: el proyecto y después el contexto y el segmento, que el INSERT toma por FK (KEY SHARE).
func (r KanbanRepository) InsertNextAction(ctx context.Context, a inbox.NextAction) (inbox.NextAction, error) {
	tx, err := creationDBFor(ctx, r.pool).Begin(ctx)
	if err != nil {
		return inbox.NextAction{}, fmt.Errorf("abrir transacción: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }() // no-op después de Commit

	var segmentID, status string
	err = tx.QueryRow(ctx, `SELECT segment_id::text, status FROM projects WHERE id = $2 AND user_id = $1 FOR UPDATE`, a.UserID, *a.ProjectID).Scan(&segmentID, &status)
	if errors.Is(err, pgx.ErrNoRows) {
		return inbox.NextAction{}, inbox.ErrProjectNotFound
	}
	if err != nil {
		return inbox.NextAction{}, fmt.Errorf("bloquear proyecto: %w", err)
	}
	var found int
	err = tx.QueryRow(ctx, `SELECT 1 FROM contexts WHERE id = $2 AND user_id = $1`, a.UserID, a.ContextID).Scan(&found)
	if errors.Is(err, pgx.ErrNoRows) {
		return inbox.NextAction{}, inbox.ErrContextNotFound
	}
	if err != nil {
		return inbox.NextAction{}, fmt.Errorf("buscar contexto: %w", err)
	}
	// Delegar (RN-37): sin delegación, los dos campos quedan NULL; la CHECK de la base exige que vayan juntos.
	var delegatedTo *string
	var followUp *time.Time
	if a.Delegation != nil {
		delegatedTo, followUp = &a.Delegation.To, &a.Delegation.FollowUp
	}
	at, err := clockAfterLock(ctx, tx)
	if err != nil {
		return inbox.NextAction{}, err
	}
	_, err = tx.Exec(ctx,
		`INSERT INTO next_actions (id, user_id, title, context_id, segment_id, project_id, done, delegated_to, follow_up_date, created_at, updated_at) VALUES ($1, $2, $3, $4, $5, $6, false, $7, $8, $9, $9)`,
		a.ID, a.UserID, a.Title, a.ContextID, segmentID, *a.ProjectID, delegatedTo, followUp, at)
	if violates(err, pgForeignKeyViolation, actionContextFK) {
		return inbox.NextAction{}, inbox.ErrContextNotFound // un DeleteContext entre el chequeo y el INSERT
	}
	if err != nil {
		return inbox.NextAction{}, fmt.Errorf("insertar acción: %w", err)
	}
	if next := kanban.StatusAfterNewAction(inbox.ProjectStatus(status)); string(next) != status {
		if _, err := tx.Exec(ctx, `UPDATE projects SET status = $3, updated_at = $4 WHERE id = $2 AND user_id = $1`, a.UserID, *a.ProjectID, string(next), at); err != nil {
			return inbox.NextAction{}, fmt.Errorf("reactivar proyecto: %w", err)
		}
	}
	rows, err := tx.Query(ctx, nextActionSelect+` WHERE na.user_id = $1 AND na.id = $2`, a.UserID, a.ID)
	if err != nil {
		return inbox.NextAction{}, fmt.Errorf("leer acción: %w", err)
	}
	out, err := pgx.CollectOneRow(rows, scanNextAction)
	if err != nil {
		return inbox.NextAction{}, fmt.Errorf("leer acción: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return inbox.NextAction{}, fmt.Errorf("confirmar acción: %w", err)
	}
	return out, nil
}

// CompleteNextAction marca hecha la acción. Bloquea su fila, lee el instante después de esa espera y lo guarda como done_at y updated_at (el mismo). Si ya estaba hecha, el UPDATE no toca nada y una lectura la devuelve sin cambios; lo ajeno o inexistente es kanban.ErrNotFound (RN-19). Un id que no es uuid no existe (como FindProjectDetail).
func (r KanbanRepository) CompleteNextAction(ctx context.Context, userID, actionID string) (inbox.NextAction, error) {
	cid, ok := canonicalID(actionID)
	if !ok {
		return inbox.NextAction{}, kanban.ErrNotFound
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return inbox.NextAction{}, fmt.Errorf("abrir transacción: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }() // no-op después de Commit

	if _, err := tx.Exec(ctx, `SELECT 1 FROM next_actions WHERE user_id = $1 AND id = $2 FOR UPDATE`, userID, cid); err != nil {
		return inbox.NextAction{}, fmt.Errorf("bloquear acción: %w", err)
	}
	at, err := clockAfterLock(ctx, tx)
	if err != nil {
		return inbox.NextAction{}, err
	}
	rows, err := tx.Query(ctx,
		`UPDATE next_actions na SET done = true, done_at = $3, updated_at = $3 FROM segments s WHERE na.user_id = $1 AND na.id = $2 AND NOT na.done AND s.id = na.segment_id AND s.user_id = na.user_id RETURNING na.id::text, na.user_id::text, na.title, na.context_id::text, na.segment_id::text, s.name, na.project_id::text, na.done, na.is_reminder, na.action_date, na.someday, na.description`,
		userID, cid, at)
	if err != nil {
		return inbox.NextAction{}, fmt.Errorf("marcar acción hecha: %w", err)
	}
	a, err := pgx.CollectOneRow(rows, scanNextAction)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return inbox.NextAction{}, fmt.Errorf("leer acción marcada: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return inbox.NextAction{}, fmt.Errorf("confirmar marca de acción: %w", err)
	}
	if err == nil {
		return a, nil
	}
	rows, err = r.pool.Query(ctx, nextActionSelect+` WHERE na.user_id = $1 AND na.id = $2`, userID, cid)
	if err != nil {
		return inbox.NextAction{}, fmt.Errorf("buscar acción: %w", err)
	}
	a, err = pgx.CollectOneRow(rows, scanNextAction)
	if errors.Is(err, pgx.ErrNoRows) {
		return inbox.NextAction{}, kanban.ErrNotFound
	}
	if err != nil {
		return inbox.NextAction{}, fmt.Errorf("leer acción: %w", err)
	}
	return a, nil
}

// CheckFilter devuelve kanban.ErrNotFound si el segmento o el proyecto del filtro no existen para ese usuario (RN-19). Un campo nil no se revisa.
func (r KanbanRepository) CheckFilter(ctx context.Context, userID string, f kanban.Filter) error {
	var ok bool
	if err := r.pool.QueryRow(ctx,
		`SELECT ($2::uuid IS NULL OR EXISTS (SELECT 1 FROM segments WHERE id = $2 AND user_id = $1)) AND ($3::uuid IS NULL OR EXISTS (SELECT 1 FROM projects WHERE id = $3 AND user_id = $1))`,
		userID, f.SegmentID, f.ProjectID).Scan(&ok); err != nil {
		return fmt.Errorf("revisar filtro: %w", err)
	}
	if !ok {
		return kanban.ErrNotFound
	}
	return nil
}

// FindAction devuelve kanban.ErrNotFound si la acción no existe o es de otro usuario. El join con contexts exige el mismo usuario (RN-19). Trae también lo que compara una edición (RN-60): título, descripción, delegación y recordatorio.
func (r KanbanRepository) FindAction(ctx context.Context, userID, id string) (kanban.ActionSnapshot, error) {
	var s kanban.ActionSnapshot
	var to *string
	var followUp *time.Time
	err := r.pool.QueryRow(ctx,
		`SELECT na.id::text, na.done, c.code, na.is_reminder, na.action_date, na.updated_at, na.title, na.description, na.delegated_to, na.follow_up_date, na.reminder_at, na.warn_before_hours FROM next_actions na JOIN contexts c ON c.id = na.context_id AND c.user_id = na.user_id WHERE na.id = $2 AND na.user_id = $1`,
		userID, id).Scan(&s.ID, &s.Done, &s.ContextCode, &s.IsReminder, &s.ActionDate, &s.UpdatedAt, &s.Title, &s.Description, &to, &followUp, &s.ReminderAt, &s.WarnBeforeHours)
	if errors.Is(err, pgx.ErrNoRows) {
		return kanban.ActionSnapshot{}, kanban.ErrNotFound
	}
	if err != nil {
		return kanban.ActionSnapshot{}, fmt.Errorf("buscar acción: %w", err)
	}
	if to != nil && followUp != nil {
		s.Delegation = &inbox.Delegation{To: *to, FollowUp: *followUp}
	}
	return s, nil
}

// MoveAction cambia el contexto y la delegación de la acción en una transacción. La acción queda bloqueada (FOR UPDATE): un BatchDone concurrente espera al commit y no la marca entre la lectura y el UPDATE. Con d nil, delegated_to y follow_up_date quedan NULL (RN-37). updated_at es clock_timestamp(), leído después del bloqueo.
func (r KanbanRepository) MoveAction(ctx context.Context, userID, actionID, contextID string, d *inbox.Delegation) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("abrir transacción: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }() // no-op después de Commit

	var done bool
	err = tx.QueryRow(ctx,
		`SELECT done FROM next_actions WHERE id = $2 AND user_id = $1 FOR UPDATE`, userID, actionID).Scan(&done)
	if errors.Is(err, pgx.ErrNoRows) {
		return kanban.ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("bloquear acción: %w", err)
	}
	var contextExists bool
	if err := tx.QueryRow(ctx,
		`SELECT EXISTS (SELECT 1 FROM contexts WHERE id = $2 AND user_id = $1)`, userID, contextID).Scan(&contextExists); err != nil {
		return fmt.Errorf("buscar contexto: %w", err)
	}
	if !contextExists {
		return kanban.ErrNotFound
	}
	if done {
		return kanban.ErrAlreadyDone
	}
	var delegatedTo *string
	var followUp *time.Time
	if d != nil {
		delegatedTo, followUp = &d.To, &d.FollowUp
	}
	tag, err := tx.Exec(ctx,
		`UPDATE next_actions SET context_id = $3, delegated_to = $4, follow_up_date = $5, updated_at = clock_timestamp() WHERE user_id = $1 AND id = $2 AND done = false`,
		userID, actionID, contextID, delegatedTo, followUp)
	if isForeignKeyViolation(err) {
		return kanban.ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("mover acción: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return kanban.ErrAlreadyDone
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("confirmar movimiento: %w", err)
	}
	return nil
}

// SetActionDay fija o quita action_date y sincroniza los planes del día en una transacción (issue #172). Mismo orden de locks que SavePlan: primero la cuenta, luego los planes de add y de remove por fecha asc (el de add se crea con newPlanID si falta; el de remove que no existe no se crea) y después, con un solo FOR UPDATE ORDER BY id, la acción y las de esos planes. Lo ajeno o inexistente es kanban.ErrNotFound (RN-19), la hecha kanban.ErrAlreadyDone, un recordatorio con fecha kanban.ErrReminderNotTodayable y una delegada o de Algún día con fecha dailyplan.ErrActionNotPlannable. La acción entra como Roca si es del contexto rock y el plan no tiene Roca; si no, como secundaria, con dailyplan.ErrPlanFull si no hay lugar. Un plan que no cambia no se reescribe. Ningún error escribe. updated_at de la acción es clock_timestamp(), leído después del bloqueo.
func (r KanbanRepository) SetActionDay(ctx context.Context, userID, actionID string, date *time.Time, add *string, remove []string, newPlanID string) error {
	cid, ok := canonicalID(actionID)
	if !ok {
		return kanban.ErrNotFound
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("abrir transacción: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }() // no-op después de Commit

	if err := applyActionDay(ctx, tx, userID, cid, outbound.DayChange{Date: date, Add: add, Remove: remove, NewPlanID: newPlanID}, nil); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("confirmar fecha: %w", err)
	}
	return nil
}

// applyActionDay toma los locks de cuenta, planes y acciones, en ese orden. Si expected viene de EditAction, compara la versión bloqueada antes de cambiar la fecha y los ítems. Ante un error, la transacción llamadora revierte todos los cambios.
func applyActionDay(ctx context.Context, tx pgx.Tx, userID, cid string, day outbound.DayChange, expected *time.Time) error {
	date, add, remove, newPlanID := day.Date, day.Add, day.Remove, day.NewPlanID
	limit, err := lockedMaxSecondaries(ctx, tx, userID)
	if err != nil {
		return err
	}
	days := slices.Clone(remove)
	if add != nil {
		days = append(days, *add)
	}
	slices.Sort(days)
	// Los planes, por fecha. El de add se crea si falta; ON CONFLICT DO NOTHING no bloquea una fila que ya existe, así que el SELECT FOR UPDATE la toma en cualquier caso.
	for _, day := range days {
		if add != nil && day == *add {
			if _, err := tx.Exec(ctx,
				`WITH sello AS (SELECT clock_timestamp() AS ts) INSERT INTO daily_plans (id, user_id, plan_date, created_at, updated_at) VALUES ($2, $1, $3::date, (SELECT ts FROM sello), (SELECT ts FROM sello)) ON CONFLICT (user_id, plan_date) DO NOTHING`,
				userID, newPlanID, day); err != nil {
				return fmt.Errorf("guardar plan: %w", err)
			}
		}
		if _, err := tx.Exec(ctx,
			`SELECT 1 FROM daily_plans WHERE user_id = $1 AND plan_date = $2::date FOR UPDATE`, userID, day); err != nil {
			return fmt.Errorf("bloquear plan: %w", err)
		}
	}
	plans := make([]dailyplan.Plan, 0, len(days))
	ids := []string{cid}
	for _, day := range days {
		plan, err := readPlan(ctx, tx, userID, day)
		if err != nil {
			return err
		}
		plans = append(plans, plan)
		ids = append(ids, plan.ActionIDs()...)
	}
	// Después, la acción y las de esos planes con un solo FOR UPDATE ORDER BY id. Los ítems no cambian mientras los planes estén bloqueados.
	if _, err := tx.Exec(ctx,
		`SELECT 1 FROM next_actions WHERE user_id = $1 AND id = ANY($2::uuid[]) ORDER BY id FOR UPDATE`, userID, ids); err != nil {
		return fmt.Errorf("bloquear acciones: %w", err)
	}

	var done, reminder, someday, delegated, rock bool
	var updatedAt time.Time
	err = tx.QueryRow(ctx,
		`SELECT na.done, na.is_reminder, na.someday, na.delegated_to IS NOT NULL, c.code = 'rock', na.updated_at FROM next_actions na JOIN contexts c ON c.id = na.context_id AND c.user_id = na.user_id WHERE na.id = $2 AND na.user_id = $1`,
		userID, cid).Scan(&done, &reminder, &someday, &delegated, &rock, &updatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return kanban.ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("leer acción: %w", err)
	}
	if done {
		return kanban.ErrAlreadyDone
	}
	if expected != nil && !updatedAt.Equal(*expected) {
		return kanban.ErrActionChanged
	}
	if date != nil {
		if reminder {
			return kanban.ErrReminderNotTodayable
		}
		if someday || delegated {
			return dailyplan.ErrActionNotPlannable
		}
	}
	if _, err := tx.Exec(ctx,
		`UPDATE next_actions SET action_date = $3, updated_at = clock_timestamp() WHERE user_id = $1 AND id = $2`,
		userID, cid, date); err != nil {
		return fmt.Errorf("fijar fecha: %w", err)
	}

	for _, plan := range plans {
		if plan.ID == "" { // sin plan no hay nada que quitar
			continue
		}
		var next dailyplan.Plan
		if add != nil && plan.Date == *add {
			if next, err = plan.AddAction(cid, rock, limit); err != nil {
				return err
			}
		} else {
			next = plan.RemoveAction(cid)
		}
		if sameItems(plan, next) { // la acción ya estaba o no estaba: el plan no cambia
			continue
		}
		if err := writePlanItems(ctx, tx, userID, plan.ID, next); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE daily_plans SET updated_at = clock_timestamp() WHERE user_id = $1 AND id = $2`, userID, plan.ID); err != nil {
			return fmt.Errorf("sellar plan: %w", err)
		}
	}
	return nil
}

// sameItems dice si dos planes tienen la misma Roca y las mismas secundarias, en el mismo orden.
func sameItems(a, b dailyplan.Plan) bool {
	return reflect.DeepEqual(a.RockID, b.RockID) && slices.Equal(a.SecondaryIDs, b.SecondaryIDs)
}

// EditAction comprueba la versión bajo el bloqueo de la acción antes de reemplazar sus campos (RN-60). Si hay Day, applyActionDay toma los locks en el orden de SetActionDay y comprueba la versión antes de cambiar la fecha y sus planes.
func (r KanbanRepository) EditAction(ctx context.Context, userID, actionID string, e outbound.ActionEdit) error {
	cid, ok := canonicalID(actionID)
	if !ok {
		return kanban.ErrNotFound
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("abrir transacción: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }() // no-op después de Commit

	if e.Day != nil {
		if err := applyActionDay(ctx, tx, userID, cid, *e.Day, &e.UpdatedAt); err != nil {
			return err
		}
	}
	var done, reminder, delegated bool
	var updatedAt time.Time
	err = tx.QueryRow(ctx,
		`SELECT done, is_reminder, delegated_to IS NOT NULL, updated_at FROM next_actions WHERE id = $2 AND user_id = $1 FOR UPDATE`,
		userID, cid).Scan(&done, &reminder, &delegated, &updatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return kanban.ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("bloquear acción: %w", err)
	}
	if done {
		return kanban.ErrAlreadyDone
	}
	if e.Day == nil && !updatedAt.Equal(e.UpdatedAt) {
		return kanban.ErrActionChanged
	}
	if (e.Delegation != nil) != delegated || (e.Reminder != nil) != reminder {
		return kanban.ErrInvalidUpdate
	}
	var to *string
	var followUp *time.Time
	if e.Delegation != nil {
		to, followUp = &e.Delegation.To, &e.Delegation.FollowUp
	}
	var at *time.Time
	var warn *int
	if e.Reminder != nil {
		at, warn = &e.Reminder.At, &e.Reminder.WarnBeforeHours
	}
	if _, err := tx.Exec(ctx,
		`UPDATE next_actions SET title = $3, description = $4, delegated_to = COALESCE($5, delegated_to), follow_up_date = COALESCE($6, follow_up_date), reminder_at = COALESCE($7, reminder_at), warn_before_hours = COALESCE($8, warn_before_hours), updated_at = clock_timestamp() WHERE user_id = $1 AND id = $2`,
		userID, cid, e.Title, e.Description, to, followUp, at, warn); err != nil {
		return fmt.Errorf("editar acción: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("confirmar edición: %w", err)
	}
	return nil
}

// SetSomeday marca o reactiva la acción como Algún día (RN-45) en una transacción. El FOR UPDATE bloquea la acción: lo ajeno o inexistente es kanban.ErrNotFound (RN-19) y la hecha kanban.ErrAlreadyDone. Solo cambia la marca: action_date, contexto y recordatorio quedan como estaban. updated_at es clock_timestamp(), leído después del bloqueo.
func (r KanbanRepository) SetSomeday(ctx context.Context, userID, actionID string, someday bool) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("abrir transacción: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }() // no-op después de Commit

	var done bool
	err = tx.QueryRow(ctx,
		`SELECT done FROM next_actions WHERE id = $2 AND user_id = $1 FOR UPDATE`, userID, actionID).Scan(&done)
	if errors.Is(err, pgx.ErrNoRows) {
		return kanban.ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("bloquear acción: %w", err)
	}
	if done {
		return kanban.ErrAlreadyDone
	}
	if _, err := tx.Exec(ctx,
		`UPDATE next_actions SET someday = $3, updated_at = clock_timestamp() WHERE user_id = $1 AND id = $2`,
		userID, actionID, someday); err != nil {
		return fmt.Errorf("marcar Algún día: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("confirmar Algún día: %w", err)
	}
	return nil
}

// OpenSomeday devuelve las acciones abiertas del usuario en Algún día (RN-45), con recordatorios incluidos, por created_at e id.
func (r KanbanRepository) OpenSomeday(ctx context.Context, userID string) ([]inbox.NextAction, error) {
	rows, err := r.pool.Query(ctx,
		nextActionSelect+` WHERE na.user_id = $1 AND NOT na.done AND na.someday ORDER BY na.created_at, na.id`, userID)
	if err != nil {
		return nil, fmt.Errorf("listar Algún día: %w", err)
	}
	actions, err := pgx.CollectRows(rows, scanNextAction)
	if err != nil {
		return nil, fmt.Errorf("leer Algún día: %w", err)
	}
	return actions, nil
}

// OpenReminders devuelve los recordatorios abiertos del usuario, sin los de Algún día (RN-45), por reminder_at e id (el índice de la migración 00008). El vencimiento lo pone el app.
func (r KanbanRepository) OpenReminders(ctx context.Context, userID string) ([]kanban.ReminderView, error) {
	rows, err := r.pool.Query(ctx,
		`SELECT id::text, title, context_id::text, segment_id::text, project_id::text, reminder_at, warn_before_hours, description, updated_at FROM next_actions WHERE user_id = $1 AND is_reminder AND NOT done AND NOT someday ORDER BY reminder_at, id`,
		userID)
	if err != nil {
		return nil, fmt.Errorf("listar recordatorios: %w", err)
	}
	reminders, err := pgx.CollectRows(rows, scanReminder)
	if err != nil {
		return nil, fmt.Errorf("leer recordatorios: %w", err)
	}
	return reminders, nil
}

// DelegatedDue devuelve las delegadas abiertas del usuario con follow_up_date antes de before (el inicio del día siguiente, ADR-0014), por fecha e id: vencidas y de hoy (RN-37). Filtra por el contexto Delegar y excluye los recordatorios y las de Algún día (RN-45). Trae solo id, título, contexto y delegación, lo que En Espera necesita.
func (r KanbanRepository) DelegatedDue(ctx context.Context, userID string, before time.Time) ([]inbox.NextAction, error) {
	rows, err := r.pool.Query(ctx,
		`SELECT na.id::text, na.title, na.context_id::text, na.delegated_to, na.follow_up_date FROM next_actions na JOIN contexts c ON c.id = na.context_id AND c.user_id = na.user_id WHERE na.user_id = $1 AND NOT na.done AND NOT na.is_reminder AND NOT na.someday AND c.code = $3 AND na.follow_up_date < $2 ORDER BY na.follow_up_date, na.id`,
		userID, before, inbox.DelegateContextCode)
	if err != nil {
		return nil, fmt.Errorf("listar delegadas: %w", err)
	}
	actions, err := pgx.CollectRows(rows, scanDelegated)
	if err != nil {
		return nil, fmt.Errorf("leer delegadas: %w", err)
	}
	return actions, nil
}

// RescheduleReminder cambia reminder_at y warn_before_hours en una transacción. El FOR UPDATE bloquea la acción: lo ajeno, inexistente o con id mal formado es kanban.ErrNotFound (RN-19), la hecha kanban.ErrAlreadyDone y la que no es recordatorio kanban.ErrNotAReminder, en ese orden. Ningún error escribe. updated_at es clock_timestamp(), leído después del bloqueo.
func (r KanbanRepository) RescheduleReminder(ctx context.Context, userID, actionID string, reminderAt time.Time, warnBeforeHours int) error {
	cid, ok := canonicalID(actionID)
	if !ok {
		return kanban.ErrNotFound
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("abrir transacción: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }() // no-op después de Commit

	var done, reminder bool
	err = tx.QueryRow(ctx,
		`SELECT done, is_reminder FROM next_actions WHERE id = $2 AND user_id = $1 FOR UPDATE`, userID, cid).Scan(&done, &reminder)
	if errors.Is(err, pgx.ErrNoRows) {
		return kanban.ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("bloquear acción: %w", err)
	}
	if done {
		return kanban.ErrAlreadyDone
	}
	if !reminder {
		return kanban.ErrNotAReminder
	}
	if _, err := tx.Exec(ctx,
		`UPDATE next_actions SET reminder_at = $3, warn_before_hours = $4, updated_at = clock_timestamp() WHERE user_id = $1 AND id = $2`,
		userID, cid, reminderAt, warnBeforeHours); err != nil {
		return fmt.Errorf("reprogramar recordatorio: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("confirmar reprogramación: %w", err)
	}
	return nil
}

// UserTimezone lee users.timezone de la fila del propio usuario. Sin fila, kanban.ErrNotFound.
func (r KanbanRepository) UserTimezone(ctx context.Context, userID string) (string, error) {
	var tz string
	err := creationDBFor(ctx, r.pool).QueryRow(ctx, `SELECT timezone FROM users WHERE id = $1`, userID).Scan(&tz)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", kanban.ErrNotFound
	}
	if err != nil {
		return "", fmt.Errorf("leer zona horaria: %w", err)
	}
	return tz, nil
}

// TodayActions devuelve las abiertas del usuario que no son recordatorios ni Algún día (RN-45) y tienen action_date antes de before (corte exclusivo: el inicio de mañana en la zona del usuario para Para hoy, o el del próximo lunes para En Espera, ADR-0014), por fecha, creación e id. Las del día y las vencidas entran por igual; el app les pone el vencimiento. Las del contexto Delegar no entran: aparecen en En Espera.
func (r KanbanRepository) TodayActions(ctx context.Context, userID string, before time.Time) ([]kanban.TodayAction, error) {
	rows, err := r.pool.Query(ctx,
		`SELECT na.id::text, na.user_id::text, na.title, na.context_id::text, na.segment_id::text, s.name, na.project_id::text, na.done, na.is_reminder, na.action_date, na.someday, na.description, na.updated_at FROM next_actions na JOIN segments s ON s.id = na.segment_id AND s.user_id = na.user_id WHERE na.user_id = $1 AND NOT na.done AND NOT na.is_reminder AND NOT na.someday AND na.action_date IS NOT NULL AND na.action_date < $2 AND NOT EXISTS (SELECT 1 FROM contexts c WHERE c.id = na.context_id AND c.user_id = na.user_id AND c.code = $3) ORDER BY na.action_date, na.created_at, na.id`,
		userID, before, inbox.DelegateContextCode)
	if err != nil {
		return nil, fmt.Errorf("listar acciones de hoy: %w", err)
	}
	actions, err := pgx.CollectRows(rows, scanTodayAction)
	if err != nil {
		return nil, fmt.Errorf("leer acciones de hoy: %w", err)
	}
	return actions, nil
}

// BatchDone bloquea las acciones del lote, corre kanban.CheckBatch y, si pasa, las marca hechas con done_at y updated_at iguales: clock_timestamp() leído después del bloqueo. Si no pasa, el rollback deja todo como estaba. Orden de locks: las acciones por id.
func (r KanbanRepository) BatchDone(ctx context.Context, userID string, ids []string) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("abrir transacción: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }() // no-op después de Commit

	rows, err := tx.Query(ctx,
		`SELECT na.id::text, na.done, c.code FROM next_actions na JOIN contexts c ON c.id = na.context_id AND c.user_id = na.user_id WHERE na.user_id = $1 AND na.id = ANY($2::uuid[]) ORDER BY na.id FOR UPDATE OF na`,
		userID, ids)
	if err != nil {
		return fmt.Errorf("bloquear lote: %w", err)
	}
	found, err := pgx.CollectRows(rows, scanActionSnapshot)
	if err != nil {
		return fmt.Errorf("leer lote: %w", err)
	}
	if err := kanban.CheckBatch(ids, found); err != nil {
		return err
	}
	at, err := clockAfterLock(ctx, tx)
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx,
		`UPDATE next_actions SET done = true, done_at = $3, updated_at = $3 WHERE user_id = $1 AND id = ANY($2::uuid[]) AND done = false`,
		userID, ids, at); err != nil {
		return fmt.Errorf("marcar lote hecho: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("confirmar lote: %w", err)
	}
	return nil
}

// InsertContext guarda un contexto propio al final de la lista. inbox.Context no trae orden: sort_order = máximo del usuario + 1, calculado en el mismo INSERT.
// shortcut: dos altas concurrentes del mismo usuario pueden repetir sort_order (el orden sigue siendo determinístico por id), subir a bloquear al usuario si el orden exacto importa.
func (r KanbanRepository) InsertContext(ctx context.Context, userID string, c inbox.Context) error {
	if _, err := creationDBFor(ctx, r.pool).Exec(ctx,
		`INSERT INTO contexts (id, user_id, code, name, color, sort_order, is_system) VALUES ($1, $2, $3, $4, $5, (SELECT COALESCE(MAX(sort_order), 0) + 1 FROM contexts WHERE user_id = $2), false)`,
		c.ID, userID, c.Code, c.Name, c.Color); err != nil {
		return fmt.Errorf("insertar contexto: %w", err)
	}
	return nil
}

// UpdateContext cambia el nombre y/o el color de un contexto del usuario; nil no toca ese campo. Un nombre no entra en un predefinido (el UPDATE lo filtra con NOT is_system): ahí, con nombre, kanban.ErrSystemContext; el color sí. Lo ajeno, inexistente o mal formado es kanban.ErrNotFound (RN-19). Una acción que lo use no lo impide (RN-42): solo el borrado mira el uso. El bloqueo es FOR NO KEY UPDATE, el mismo que toma el UPDATE: así no frena los INSERT que solo referencian la fila por FK.
func (r KanbanRepository) UpdateContext(ctx context.Context, userID, contextID string, name *string, color *inbox.ContextColor) error {
	cid, ok := canonicalID(contextID)
	if !ok {
		return kanban.ErrNotFound
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("abrir transacción: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }() // no-op después de Commit

	if _, err := tx.Exec(ctx, `SELECT 1 FROM contexts WHERE id = $2 AND user_id = $1 FOR NO KEY UPDATE`, userID, cid); err != nil {
		return fmt.Errorf("bloquear contexto: %w", err)
	}
	at, err := clockAfterLock(ctx, tx)
	if err != nil {
		return err
	}
	tag, err := tx.Exec(ctx,
		`UPDATE contexts SET name = COALESCE($3, name), color = COALESCE($4, color), updated_at = $5 WHERE id = $2 AND user_id = $1 AND ($3::text IS NULL OR NOT is_system)`,
		userID, cid, name, color, at)
	if err != nil {
		return fmt.Errorf("actualizar contexto: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return r.missingContext(ctx, tx, userID, cid)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("confirmar actualización: %w", err)
	}
	return nil
}

// DeleteContext borra un contexto propio del usuario. Igual que el renombrado, no toca los predefinidos (NOT is_system) y, con 0 filas, lo explica missingContext. Una acción que lo usa hace fallar el DELETE con 23503 (FK sin ON DELETE): kanban.ErrContextInUse.
func (r KanbanRepository) DeleteContext(ctx context.Context, userID, contextID string) error {
	cid, ok := canonicalID(contextID)
	if !ok {
		return kanban.ErrNotFound
	}
	tag, err := r.pool.Exec(ctx, `DELETE FROM contexts WHERE id = $2 AND user_id = $1 AND NOT is_system`, userID, cid)
	if violates(err, pgForeignKeyViolation, actionContextFK) {
		return kanban.ErrContextInUse
	}
	if err != nil {
		return fmt.Errorf("borrar contexto: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return r.missingContext(ctx, r.pool, userID, cid)
	}
	return nil
}

// missingContext dice por qué el UPDATE o el DELETE no tocaron ninguna fila: un predefinido es kanban.ErrSystemContext; lo ajeno, inexistente o mal formado, kanban.ErrNotFound (RN-19). q es el pool, o la transacción del UPDATE si sigue abierta.
func (r KanbanRepository) missingContext(ctx context.Context, q interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}, userID, contextID string) error {
	var system bool
	err := q.QueryRow(ctx, `SELECT is_system FROM contexts WHERE id = $2 AND user_id = $1`, userID, contextID).Scan(&system)
	if errors.Is(err, pgx.ErrNoRows) {
		return kanban.ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("leer contexto: %w", err)
	}
	if system {
		return kanban.ErrSystemContext
	}
	return kanban.ErrNotFound
}

// InsertSegment guarda un segmento propio al final de la lista: sort_order = máximo del usuario + 1, en el mismo INSERT, como InsertContext.
// shortcut: dos altas concurrentes del mismo usuario pueden repetir sort_order (el orden sigue siendo determinístico por id), subir a bloquear al usuario si el orden exacto importa.
func (r KanbanRepository) InsertSegment(ctx context.Context, userID string, s inbox.Segment) error {
	_, err := creationDBFor(ctx, r.pool).Exec(ctx,
		`INSERT INTO segments (id, user_id, name, sort_order) VALUES ($1, $2, $3, (SELECT COALESCE(MAX(sort_order), 0) + 1 FROM segments WHERE user_id = $2))`,
		s.ID, userID, s.Name)
	if violates(err, pgUniqueViolation, segmentNameIndex) {
		return kanban.ErrSegmentNameTaken
	}
	if err != nil {
		return fmt.Errorf("insertar segmento: %w", err)
	}
	return nil
}

// RenameSegment cambia el nombre del segmento del usuario y lo devuelve. Un id mal formado, inexistente o ajeno responde kanban.ErrNotFound (RN-19). El bloqueo es FOR NO KEY UPDATE, el mismo que toma el UPDATE: así no frena los INSERT que solo referencian la fila por FK.
func (r KanbanRepository) RenameSegment(ctx context.Context, userID, segmentID, name string) (inbox.Segment, error) {
	sid, ok := canonicalID(segmentID)
	if !ok {
		return inbox.Segment{}, kanban.ErrNotFound
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return inbox.Segment{}, fmt.Errorf("abrir transacción: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }() // no-op después de Commit

	if _, err := tx.Exec(ctx, `SELECT 1 FROM segments WHERE id = $2 AND user_id = $1 FOR NO KEY UPDATE`, userID, sid); err != nil {
		return inbox.Segment{}, fmt.Errorf("bloquear segmento: %w", err)
	}
	at, err := clockAfterLock(ctx, tx)
	if err != nil {
		return inbox.Segment{}, err
	}
	var s inbox.Segment
	err = tx.QueryRow(ctx,
		`UPDATE segments SET name = $3, updated_at = $4 WHERE id = $2 AND user_id = $1 RETURNING id::text, name, sort_order`,
		userID, sid, name, at).Scan(&s.ID, &s.Name, &s.SortOrder)
	if errors.Is(err, pgx.ErrNoRows) {
		return inbox.Segment{}, kanban.ErrNotFound
	}
	if violates(err, pgUniqueViolation, segmentNameIndex) {
		return inbox.Segment{}, kanban.ErrSegmentNameTaken
	}
	if err != nil {
		return inbox.Segment{}, fmt.Errorf("renombrar segmento: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return inbox.Segment{}, fmt.Errorf("confirmar renombrado: %w", err)
	}
	return s, nil
}

// DeleteSegment borra el segmento del usuario en una transacción que bloquea primero su fila de preferencias (como Save y SaveFilters) y después todos sus segmentos (FOR UPDATE): el conteo del último no se cruza con otro borrado, y el SET NULL no invierte el orden de bloqueo. Orden de locks: settings → segmentos. Un proyecto o una acción que lo usa es kanban.ErrSegmentInUse: se busca con un SELECT sin lock antes del DELETE, porque el chequeo de FK del DELETE toma FOR KEY SHARE sobre esas filas y puede ciclar con una alta que ya bloqueó su proyecto (40P01). El 23503 del DELETE queda como red de seguridad.
func (r KanbanRepository) DeleteSegment(ctx context.Context, userID, segmentID string) error {
	sid, ok := canonicalID(segmentID)
	if !ok {
		return kanban.ErrNotFound
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("abrir transacción: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }() // no-op después de Commit

	// Con fila de preferencias, la toma antes que los segmentos, como Save y SaveFilters: así el SET NULL de user_settings no cruza el orden con ellos. Sin fila no toma nada, y no hay SET NULL que cruzar: lo que serializa dos borrados del usuario es el FOR UPDATE de sus segmentos, por id.
	if _, err := tx.Exec(ctx, `SELECT 1 FROM user_settings WHERE user_id = $1 FOR UPDATE`, userID); err != nil {
		return fmt.Errorf("bloquear preferencias: %w", err)
	}
	rows, err := tx.Query(ctx, `SELECT id::text FROM segments WHERE user_id = $1 ORDER BY id FOR UPDATE`, userID)
	if err != nil {
		return fmt.Errorf("bloquear segmentos: %w", err)
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return fmt.Errorf("leer segmentos: %w", err)
	}
	if !slices.Contains(ids, sid) {
		return kanban.ErrNotFound
	}
	if len(ids) == 1 {
		return kanban.ErrLastSegment
	}
	// Sin lock: el DELETE no debe llegar a tomar FOR KEY SHARE sobre las filas que usan el segmento.
	var inUse bool
	if err := tx.QueryRow(ctx,
		`SELECT EXISTS (SELECT 1 FROM projects WHERE user_id = $1 AND segment_id = $2) OR EXISTS (SELECT 1 FROM next_actions WHERE user_id = $1 AND segment_id = $2)`,
		userID, sid).Scan(&inUse); err != nil {
		return fmt.Errorf("revisar uso del segmento: %w", err)
	}
	if inUse {
		return kanban.ErrSegmentInUse
	}
	if _, err := tx.Exec(ctx, `DELETE FROM segments WHERE id = $2 AND user_id = $1`, userID, sid); err != nil {
		if violates(err, pgForeignKeyViolation, projectSegmentFK, actionSegmentFK) {
			return kanban.ErrSegmentInUse
		}
		return fmt.Errorf("borrar segmento: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("confirmar borrado: %w", err)
	}
	return nil
}

// Filters lee el filtro guardado en user_settings. Sin fila, el filtro está vacío.
func (r KanbanRepository) Filters(ctx context.Context, userID string) (kanban.Filter, error) {
	var f kanban.Filter
	err := r.pool.QueryRow(ctx,
		`SELECT kanban_segment_id::text, kanban_project_id::text, kanban_show_paused FROM user_settings WHERE user_id = $1`, userID).
		Scan(&f.SegmentID, &f.ProjectID, &f.ShowPaused)
	if errors.Is(err, pgx.ErrNoRows) {
		return kanban.Filter{}, nil
	}
	if err != nil {
		return kanban.Filter{}, fmt.Errorf("leer filtros: %w", err)
	}
	return f, nil
}

// SaveFilters hace upsert en user_settings por user_id. Solo user_id es NOT NULL sin default, así que el INSERT no necesita más columnas.
// Un segmento o proyecto de otro usuario choca con la FK compuesta (23503): kanban.ErrNotFound (RN-19).
func (r KanbanRepository) SaveFilters(ctx context.Context, userID string, f kanban.Filter) error {
	_, err := r.pool.Exec(ctx,
		`INSERT INTO user_settings (user_id, kanban_segment_id, kanban_project_id, kanban_show_paused) VALUES ($1, $2, $3, $4) ON CONFLICT (user_id) DO UPDATE SET kanban_segment_id = EXCLUDED.kanban_segment_id, kanban_project_id = EXCLUDED.kanban_project_id, kanban_show_paused = EXCLUDED.kanban_show_paused, updated_at = clock_timestamp()`,
		userID, f.SegmentID, f.ProjectID, f.ShowPaused)
	if isForeignKeyViolation(err) {
		return kanban.ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("guardar filtros: %w", err)
	}
	return nil
}

// isForeignKeyViolation indica que la base rechazó una FK (23503).
func isForeignKeyViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == pgForeignKeyViolation
}

// Restricciones de segmentos y contextos que el repo traduce a errores de dominio (migraciones 00003 y 00015). Por nombre: otra restricción del mismo SQLSTATE sigue siendo error.
const (
	segmentNameIndex = "segments_user_name"
	projectSegmentFK = "projects_segment_id_user_id_fkey"
	actionSegmentFK  = "next_actions_segment_id_user_id_fkey"
	actionContextFK  = "next_actions_context_id_user_id_fkey"
)

// violates indica que la base rechazó err con ese SQLSTATE por una de esas restricciones, por nombre.
func violates(err error, code string, constraints ...string) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == code && slices.Contains(constraints, pgErr.ConstraintName)
}

func actionFields(a *inbox.NextAction) []any {
	return []any{&a.ID, &a.UserID, &a.Title, &a.ContextID, &a.SegmentID, &a.SegmentName, &a.ProjectID, &a.Done, &a.IsReminder, &a.ActionDate, &a.Someday, &a.Description}
}

func scanNextAction(row pgx.CollectableRow) (inbox.NextAction, error) {
	var a inbox.NextAction
	err := row.Scan(actionFields(&a)...)
	return a, err
}

// scanTodayAction lee las columnas de TodayActions: las de nextActionSelect y updated_at. El vencimiento lo pone el app.
func scanTodayAction(row pgx.CollectableRow) (kanban.TodayAction, error) {
	var a inbox.NextAction
	err := row.Scan(append(actionFields(&a), &a.UpdatedAt)...)
	return kanban.TodayAction{NextAction: a}, err
}

// scanDelegated lee las columnas de DelegatedDue, en el mismo orden del SELECT. Con follow_up_date no nulo, la CHECK de la base garantiza delegated_to no nulo.
func scanDelegated(row pgx.CollectableRow) (inbox.NextAction, error) {
	var a inbox.NextAction
	var d inbox.Delegation
	err := row.Scan(&a.ID, &a.Title, &a.ContextID, &d.To, &d.FollowUp)
	a.Delegation = &d
	return a, err
}

// scanReminder lee las columnas de OpenReminders, en el mismo orden del SELECT. El vencimiento lo pone el app.
func scanReminder(row pgx.CollectableRow) (kanban.ReminderView, error) {
	var r kanban.ReminderView
	err := row.Scan(&r.ID, &r.Title, &r.ContextID, &r.SegmentID, &r.ProjectID, &r.ReminderAt, &r.WarnBeforeHours, &r.Description, &r.UpdatedAt)
	return r, err
}

// scanProject lee las columnas de ListProjects, en el mismo orden del SELECT. El estado llega como texto.
func scanProject(row pgx.CollectableRow) (inbox.Project, error) {
	var p inbox.Project
	var status string
	if err := row.Scan(&p.ID, &p.SegmentID, &p.Title, &status, &p.Description, &p.AreaIDs, &p.GoalIDs, &p.TargetDate, &p.ActionsTotal, &p.ActionsDone, &p.ActionsSomeday); err != nil {
		return inbox.Project{}, err
	}
	p.Status = inbox.ProjectStatus(status)
	return p, nil
}

// scanPostponement lee las columnas de la consulta de postergaciones de FindProjectDetail, en el mismo orden del SELECT.
func scanPostponement(row pgx.CollectableRow) (inbox.Postponement, error) {
	var p inbox.Postponement
	err := row.Scan(&p.ID, &p.PreviousDate, &p.NewDate, &p.Reason, &p.PostponedAt)
	return p, err
}

func scanActionSnapshot(row pgx.CollectableRow) (kanban.ActionSnapshot, error) {
	var s kanban.ActionSnapshot
	err := row.Scan(&s.ID, &s.Done, &s.ContextCode)
	return s, err
}

// LinkProject reemplaza el vínculo completo del proyecto en una transacción (RN-57). Bloquea la fila del proyecto y después las áreas y los objetivos pedidos; junta los dos errores si fallan los dos. Lo ajeno o inexistente es kanban.ErrNotFound (RN-19).
func (r KanbanRepository) LinkProject(ctx context.Context, userID, projectID string, areaIDs, goalIDs []string) (inbox.Project, error) {
	cid, ok := canonicalID(projectID)
	if !ok {
		return inbox.Project{}, kanban.ErrNotFound
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return inbox.Project{}, fmt.Errorf("abrir transacción: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }() // no-op después de Commit

	var locked int
	err = tx.QueryRow(ctx, `SELECT 1 FROM projects WHERE id = $2 AND user_id = $1 FOR UPDATE`, userID, cid).Scan(&locked)
	if errors.Is(err, pgx.ErrNoRows) {
		return inbox.Project{}, kanban.ErrNotFound
	}
	if err != nil {
		return inbox.Project{}, fmt.Errorf("bloquear proyecto: %w", err)
	}
	// FOR KEY SHARE espera a un borrado o a un cambio de área en curso y los frena hasta el commit: lo que se comprueba acá sigue valiendo al insertar. Va antes de tocar las tablas de unión para no trabarse con esos borrados; por eso también se bloquean las áreas que el proyecto ya tenía.
	if _, err := tx.Exec(ctx, `SELECT 1 FROM areas WHERE user_id = $1 AND id IN (SELECT area_id FROM project_areas WHERE user_id = $1 AND project_id = $2) ORDER BY id FOR KEY SHARE`, userID, cid); err != nil {
		return inbox.Project{}, fmt.Errorf("bloquear áreas vinculadas: %w", err)
	}
	areas, err := tx.Exec(ctx, `SELECT 1 FROM areas WHERE user_id = $1 AND id = ANY($2::uuid[]) ORDER BY id FOR KEY SHARE`, userID, areaIDs)
	if err != nil {
		return inbox.Project{}, fmt.Errorf("buscar áreas: %w", err)
	}
	goals, err := tx.Exec(ctx, `SELECT 1 FROM goals WHERE user_id = $1 AND id = ANY($2::uuid[]) AND area_id = ANY($3::uuid[]) ORDER BY id FOR KEY SHARE`, userID, goalIDs, areaIDs)
	if err != nil {
		return inbox.Project{}, fmt.Errorf("buscar objetivos: %w", err)
	}
	var areaErr, goalErr error
	if areas.RowsAffected() != int64(len(areaIDs)) {
		areaErr = kanban.ErrInvalidLinkArea
	}
	if goals.RowsAffected() != int64(len(goalIDs)) {
		goalErr = kanban.ErrInvalidLinkGoal
	}
	if err := errors.Join(areaErr, goalErr); err != nil {
		return inbox.Project{}, err
	}
	at, err := clockAfterLock(ctx, tx)
	if err != nil {
		return inbox.Project{}, err
	}
	for _, q := range []struct {
		sql  string
		args []any
	}{
		{`DELETE FROM project_goals WHERE user_id = $1 AND project_id = $2`, []any{userID, cid}},
		{`DELETE FROM project_areas WHERE user_id = $1 AND project_id = $2`, []any{userID, cid}},
		{`INSERT INTO project_areas (project_id, area_id, user_id) SELECT $2, id, user_id FROM areas WHERE user_id = $1 AND id = ANY($3::uuid[])`, []any{userID, cid, areaIDs}},
		{`INSERT INTO project_goals (project_id, goal_id, area_id, user_id) SELECT $2, id, area_id, user_id FROM goals WHERE user_id = $1 AND id = ANY($3::uuid[])`, []any{userID, cid, goalIDs}},
		{`UPDATE projects SET updated_at = $3 WHERE user_id = $1 AND id = $2`, []any{userID, cid, at}},
	} {
		if _, err := tx.Exec(ctx, q.sql, q.args...); err != nil {
			return inbox.Project{}, fmt.Errorf("vincular proyecto: %w", err)
		}
	}
	rows, err := tx.Query(ctx, projectsSelect+` WHERE p.user_id = $1 AND p.id = $2`, userID, cid)
	if err != nil {
		return inbox.Project{}, fmt.Errorf("leer proyecto: %w", err)
	}
	p, err := pgx.CollectOneRow(rows, scanProject)
	if err != nil {
		return inbox.Project{}, fmt.Errorf("leer proyecto: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return inbox.Project{}, fmt.Errorf("confirmar vínculo: %w", err)
	}
	return p, nil
}

// EditProject reemplaza título y descripción en una transacción que bloquea la fila del proyecto (RN-67). El sello (updated_at) es clock_timestamp() leído después del bloqueo, como LinkProject. Solo esas dos columnas cambian: estado, fechas, vínculos y posición quedan como estaban. Lo ajeno o inexistente es kanban.ErrNotFound (RN-19).
func (r KanbanRepository) EditProject(ctx context.Context, userID, projectID, title string, description *string) (inbox.Project, error) {
	cid, ok := canonicalID(projectID)
	if !ok {
		return inbox.Project{}, kanban.ErrNotFound
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return inbox.Project{}, fmt.Errorf("abrir transacción: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }() // no-op después de Commit

	var locked int
	err = tx.QueryRow(ctx, `SELECT 1 FROM projects WHERE id = $2 AND user_id = $1 FOR UPDATE`, userID, cid).Scan(&locked)
	if errors.Is(err, pgx.ErrNoRows) {
		return inbox.Project{}, kanban.ErrNotFound
	}
	if err != nil {
		return inbox.Project{}, fmt.Errorf("bloquear proyecto: %w", err)
	}
	at, err := clockAfterLock(ctx, tx)
	if err != nil {
		return inbox.Project{}, err
	}
	if _, err := tx.Exec(ctx, `UPDATE projects SET title = $3, description = $4, updated_at = $5 WHERE id = $2 AND user_id = $1`, userID, cid, title, description, at); err != nil {
		return inbox.Project{}, fmt.Errorf("editar proyecto: %w", err)
	}
	rows, err := tx.Query(ctx, projectsSelect+` WHERE p.user_id = $1 AND p.id = $2`, userID, cid)
	if err != nil {
		return inbox.Project{}, fmt.Errorf("leer proyecto: %w", err)
	}
	p, err := pgx.CollectOneRow(rows, scanProject)
	if err != nil {
		return inbox.Project{}, fmt.Errorf("leer proyecto: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return inbox.Project{}, fmt.Errorf("confirmar edición: %w", err)
	}
	return p, nil
}

// DeleteProject borra el proyecto del usuario, en cualquier estado (RN-67). Sus acciones quedan sin proyecto (FK SET NULL) y su historial se borra (CASCADE). Lo ajeno o inexistente es kanban.ErrNotFound (RN-19).
func (r KanbanRepository) DeleteProject(ctx context.Context, userID, projectID string) error {
	cid, ok := canonicalID(projectID)
	if !ok {
		return kanban.ErrNotFound
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("abrir transacción: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }() // no-op después de Commit

	// Orden de locks: preferencias (como SaveFilters y DeleteSegment), proyecto y acciones por id. Sin el SELECT por id, el SET NULL de la FK tomaría las acciones en orden físico y se cruzaría con BatchDone, que las toma por id (40P01).
	if _, err := tx.Exec(ctx, `SELECT 1 FROM user_settings WHERE user_id = $1 FOR UPDATE`, userID); err != nil {
		return fmt.Errorf("bloquear preferencias: %w", err)
	}
	var locked int
	err = tx.QueryRow(ctx, `SELECT 1 FROM projects WHERE id = $2 AND user_id = $1 FOR UPDATE`, userID, cid).Scan(&locked)
	if errors.Is(err, pgx.ErrNoRows) {
		return kanban.ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("bloquear proyecto: %w", err)
	}
	if _, err := tx.Exec(ctx, `SELECT 1 FROM next_actions WHERE user_id = $1 AND project_id = $2 ORDER BY id FOR UPDATE`, userID, cid); err != nil {
		return fmt.Errorf("bloquear acciones del proyecto: %w", err)
	}
	if _, err := tx.Exec(ctx, `DELETE FROM projects WHERE id = $2 AND user_id = $1`, userID, cid); err != nil {
		return fmt.Errorf("borrar proyecto: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("confirmar borrado: %w", err)
	}
	return nil
}
