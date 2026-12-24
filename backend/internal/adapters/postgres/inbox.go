package postgres

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/inbox"
	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/reading"
	"github.com/cassa10/kaizen-gaucho/backend/internal/ports/outbound"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// InboxRepository implementa outbound.InboxRepository sobre las tablas del Inbox (migración 00003).
type InboxRepository struct {
	pool *pgxpool.Pool
	ids  outbound.IDGenerator
}

func NewInboxRepository(pool *pgxpool.Pool, ids outbound.IDGenerator) InboxRepository {
	return InboxRepository{pool: pool, ids: ids}
}

const itemColumns = `id::text, user_id::text, title, status, COALESCE(outcome, ''), processed_at, created_at`

// canonicalID devuelve el UUID en forma canónica. Un id mal formado no puede existir: no llega a la base (RN-19).
func canonicalID(id string) (string, bool) {
	u, err := uuid.Parse(id)
	if err != nil {
		return "", false
	}
	return u.String(), true
}

// EnsureDefaults siembra los segmentos por defecto solo si el usuario no tiene ninguno: borrarlos o renombrarlos no los vuelve a crear (RN-41). El chequeo y el alta van en un solo INSERT ... SELECT, así un login concurrente no separa uno del otro. Los contextos van con INSERT ... ON CONFLICT DO NOTHING: llamarla de nuevo no duplica nada.
// shortcut: 8 INSERT por request (también GET), subir a sembrar una vez por usuario si el costo se note
func (r InboxRepository) EnsureDefaults(ctx context.Context, userID string) error {
	ids := make([]string, 0, len(inbox.DefaultSegments))
	names := make([]string, 0, len(inbox.DefaultSegments))
	orders := make([]int, 0, len(inbox.DefaultSegments))
	for _, s := range inbox.DefaultSegments {
		id, err := r.ids.New()
		if err != nil {
			return fmt.Errorf("generar id: %w", err)
		}
		ids = append(ids, id)
		names = append(names, s.Name)
		orders = append(orders, s.SortOrder)
	}
	if _, err := creationDBFor(ctx, r.pool).Exec(ctx,
		`INSERT INTO segments (id, user_id, name, sort_order)
		 SELECT s.id, $1::uuid, s.name, s.sort_order FROM unnest($2::uuid[], $3::text[], $4::int[]) AS s(id, name, sort_order)
		 WHERE NOT EXISTS (SELECT 1 FROM segments WHERE user_id = $1::uuid)
		 ON CONFLICT DO NOTHING`,
		userID, ids, names, orders); err != nil {
		return fmt.Errorf("sembrar segmentos: %w", err)
	}
	for _, c := range inbox.DefaultContexts {
		id, err := r.ids.New()
		if err != nil {
			return fmt.Errorf("generar id: %w", err)
		}
		if _, err := creationDBFor(ctx, r.pool).Exec(ctx,
			`INSERT INTO contexts (id, user_id, code, name, color, sort_order, is_system) VALUES ($1, $2, $3, $4, $5, $6, true) ON CONFLICT DO NOTHING`,
			id, userID, c.Code, c.Name, c.Color, c.SortOrder); err != nil {
			return fmt.Errorf("sembrar contexto: %w", err)
		}
	}
	return nil
}

// CountPending cuenta en la base: no trae las filas. Lo cubre el índice inbox_items_pending.
func (r InboxRepository) CountPending(ctx context.Context, userID string) (int, error) {
	var n int
	if err := r.pool.QueryRow(ctx,
		`SELECT count(*) FROM inbox_items WHERE user_id = $1 AND status = 'pending'`, userID).Scan(&n); err != nil {
		return 0, fmt.Errorf("contar ítems: %w", err)
	}
	return n, nil
}

func (r InboxRepository) ListPending(ctx context.Context, userID string) ([]inbox.Item, error) {
	rows, err := r.pool.Query(ctx,
		`SELECT `+itemColumns+` FROM inbox_items WHERE user_id = $1 AND status = 'pending' ORDER BY created_at DESC, id DESC`, userID)
	if err != nil {
		return nil, fmt.Errorf("listar ítems: %w", err)
	}
	items, err := pgx.CollectRows(rows, scanItem)
	if err != nil {
		return nil, fmt.Errorf("leer ítems: %w", err)
	}
	return items, nil
}

func (r InboxRepository) FindItem(ctx context.Context, userID, id string) (inbox.Item, error) {
	cid, ok := canonicalID(id)
	if !ok {
		return inbox.Item{}, inbox.ErrNotFound
	}
	rows, err := r.pool.Query(ctx, `SELECT `+itemColumns+` FROM inbox_items WHERE id = $2 AND user_id = $1`, userID, cid)
	if err != nil {
		return inbox.Item{}, fmt.Errorf("buscar ítem: %w", err)
	}
	it, err := pgx.CollectOneRow(rows, scanItem)
	if errors.Is(err, pgx.ErrNoRows) {
		return inbox.Item{}, inbox.ErrNotFound
	}
	if err != nil {
		return inbox.Item{}, fmt.Errorf("leer ítem: %w", err)
	}
	return it, nil
}

func (r InboxRepository) InsertItem(ctx context.Context, it inbox.Item) error {
	if _, err := creationDBFor(ctx, r.pool).Exec(ctx,
		`INSERT INTO inbox_items (id, user_id, title, status, created_at, updated_at) VALUES ($1, $2, $3, $4, $5, $5)`,
		it.ID, it.UserID, it.Title, string(it.Status), it.CreatedAt); err != nil {
		return fmt.Errorf("insertar ítem: %w", err)
	}
	return nil
}

// Process corre en una transacción. El filtro status = 'pending' decide la carrera entre dos pedidos: si el ítem ya no está pendiente, no hay fila que actualizar.
func (r InboxRepository) Process(ctx context.Context, it inbox.Item, next *inbox.NextAction, proj *inbox.Project, saved *reading.Reading) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("abrir transacción: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }() // no-op después de Commit

	tag, err := tx.Exec(ctx,
		`UPDATE inbox_items SET status = 'processed', outcome = $3, processed_at = $4, updated_at = $4 WHERE id = $1 AND user_id = $2 AND status = 'pending'`,
		it.ID, it.UserID, string(it.Outcome), it.ProcessedAt)
	if err != nil {
		return fmt.Errorf("marcar ítem procesado: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return inbox.ErrAlreadyProcessed
	}
	// El UPDATE tomó el bloqueo del ítem: el instante de las filas que siguen se lee después de esa espera.
	at, err := clockAfterLock(ctx, tx)
	if err != nil {
		return err
	}
	if next != nil {
		// Delegar (RN-37): sin delegación, los dos campos quedan NULL; la CHECK de la base exige que vayan juntos.
		var delegatedTo *string
		var followUp *time.Time
		if next.Delegation != nil {
			delegatedTo, followUp = &next.Delegation.To, &next.Delegation.FollowUp
		}
		if _, err := tx.Exec(ctx,
			`INSERT INTO next_actions (id, user_id, title, context_id, segment_id, is_reminder, reminder_at, warn_before_hours, delegated_to, follow_up_date, created_at, updated_at) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $11)`,
			next.ID, next.UserID, next.Title, next.ContextID, next.SegmentID, next.IsReminder, next.ReminderAt, next.WarnBeforeHours, delegatedTo, followUp, at); err != nil {
			return fmt.Errorf("insertar acción siguiente: %w", processFKError(err))
		}
	}
	if proj != nil {
		if _, err := tx.Exec(ctx,
			`INSERT INTO projects (id, user_id, segment_id, title, status, position, created_at, updated_at) VALUES ($1, $2, $3, $4, $5, `+newProjectPosition+`, $6, $6)`,
			proj.ID, proj.UserID, proj.SegmentID, proj.Title, string(proj.Status), at); err != nil {
			return fmt.Errorf("insertar proyecto: %w", processFKError(err))
		}
	}
	if saved != nil {
		// Con noted_at es una nota; sin lugar ni comentario quedan los defectos de la tabla (RN-71).
		var notedAt *time.Time
		if it.Outcome == inbox.OutcomeNote {
			notedAt = &at
		}
		if _, err := tx.Exec(ctx,
			`INSERT INTO saved_items (user_id, title, url, noted_at) VALUES ($1, $2, $3, $4)`,
			it.UserID, saved.Title, saved.URL, notedAt); err != nil {
			return fmt.Errorf("insertar lectura o nota: %w", err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("confirmar procesamiento: %w", err)
	}
	return nil
}

// processFKError traduce la FK rota de un INSERT de Process (contexto o segmento borrados después del chequeo del servicio) al not found del dominio. Otros errores pasan sin cambio.
func processFKError(err error) error {
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != pgForeignKeyViolation {
		return err
	}
	if strings.Contains(pgErr.ConstraintName, "context_id") {
		return inbox.ErrContextNotFound
	}
	return inbox.ErrSegmentNotFound
}

func (r InboxRepository) ListContexts(ctx context.Context, userID string) ([]inbox.Context, error) {
	rows, err := r.pool.Query(ctx,
		`SELECT id::text, code, name, color, is_system FROM contexts WHERE user_id = $1 ORDER BY sort_order, id`, userID)
	if err != nil {
		return nil, fmt.Errorf("listar contextos: %w", err)
	}
	cs, err := pgx.CollectRows(rows, scanContext)
	if err != nil {
		return nil, fmt.Errorf("leer contextos: %w", err)
	}
	return cs, nil
}

func (r InboxRepository) FindContext(ctx context.Context, userID, id string) (inbox.Context, error) {
	cid, ok := canonicalID(id)
	if !ok {
		return inbox.Context{}, inbox.ErrNotFound
	}
	rows, err := creationDBFor(ctx, r.pool).Query(ctx,
		`SELECT id::text, code, name, color, is_system FROM contexts WHERE id = $2 AND user_id = $1`, userID, cid)
	if err != nil {
		return inbox.Context{}, fmt.Errorf("buscar contexto: %w", err)
	}
	c, err := pgx.CollectOneRow(rows, scanContext)
	if errors.Is(err, pgx.ErrNoRows) {
		return inbox.Context{}, inbox.ErrNotFound
	}
	if err != nil {
		return inbox.Context{}, fmt.Errorf("leer contexto: %w", err)
	}
	return c, nil
}

func (r InboxRepository) ListSegments(ctx context.Context, userID string) ([]inbox.Segment, error) {
	rows, err := r.pool.Query(ctx,
		`SELECT id::text, name, sort_order FROM segments WHERE user_id = $1 ORDER BY sort_order, id`, userID)
	if err != nil {
		return nil, fmt.Errorf("listar segmentos: %w", err)
	}
	segs, err := pgx.CollectRows(rows, scanSegment)
	if err != nil {
		return nil, fmt.Errorf("leer segmentos: %w", err)
	}
	return segs, nil
}

// UserTimezone lee users.timezone de la fila del propio usuario. Sin fila, inbox.ErrNotFound.
func (r InboxRepository) UserTimezone(ctx context.Context, userID string) (string, error) {
	var tz string
	err := r.pool.QueryRow(ctx, `SELECT timezone FROM users WHERE id = $1`, userID).Scan(&tz)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", inbox.ErrNotFound
	}
	if err != nil {
		return "", fmt.Errorf("leer zona horaria: %w", err)
	}
	return tz, nil
}

func (r InboxRepository) FindSegment(ctx context.Context, userID, id string) (inbox.Segment, error) {
	sid, ok := canonicalID(id)
	if !ok {
		return inbox.Segment{}, inbox.ErrNotFound
	}
	rows, err := creationDBFor(ctx, r.pool).Query(ctx,
		`SELECT id::text, name, sort_order FROM segments WHERE id = $2 AND user_id = $1`, userID, sid)
	if err != nil {
		return inbox.Segment{}, fmt.Errorf("buscar segmento: %w", err)
	}
	s, err := pgx.CollectOneRow(rows, scanSegment)
	if errors.Is(err, pgx.ErrNoRows) {
		return inbox.Segment{}, inbox.ErrNotFound
	}
	if err != nil {
		return inbox.Segment{}, fmt.Errorf("leer segmento: %w", err)
	}
	return s, nil
}

// Los scan* van con pgx.CollectRows y pgx.CollectOneRow. Los textos de la base se convierten a los tipos del dominio.

func scanItem(row pgx.CollectableRow) (inbox.Item, error) {
	var it inbox.Item
	var status, outcome string
	if err := row.Scan(&it.ID, &it.UserID, &it.Title, &status, &outcome, &it.ProcessedAt, &it.CreatedAt); err != nil {
		return inbox.Item{}, err
	}
	it.Status = inbox.Status(status)
	it.Outcome = inbox.Outcome(outcome)
	return it, nil
}

func scanContext(row pgx.CollectableRow) (inbox.Context, error) {
	var c inbox.Context
	err := row.Scan(&c.ID, &c.Code, &c.Name, &c.Color, &c.IsSystem)
	return c, err
}

func scanSegment(row pgx.CollectableRow) (inbox.Segment, error) {
	var s inbox.Segment
	err := row.Scan(&s.ID, &s.Name, &s.SortOrder)
	return s, err
}
