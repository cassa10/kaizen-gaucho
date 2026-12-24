package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/dailyplan"
	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/inbox"
	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/kanban"
	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/settings"
	"github.com/cassa10/kaizen-gaucho/backend/internal/ports/outbound"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// DailyPlanRepository implementa outbound.DailyPlanRepository sobre daily_plans y daily_plan_items (migración 00007). Embebe KanbanRepository: UserTimezone viene de ahí.
type DailyPlanRepository struct {
	KanbanRepository
}

var _ outbound.DailyPlanRepository = DailyPlanRepository{}

func NewDailyPlanRepository(pool *pgxpool.Pool, ids outbound.IDGenerator) DailyPlanRepository {
	return DailyPlanRepository{KanbanRepository: NewKanbanRepository(pool, ids)}
}

// planActionSelect es la proyección de las acciones del plan: lo que necesitan la vista y las reglas de elegibilidad (hecha, recordatorio, delegada, Algún día, fecha). Sin JOIN: el plan no muestra el segmento. Filtra por usuario ($1) y por ids ($2).
const planActionSelect = `SELECT na.id::text, na.title, na.context_id::text, na.done, na.is_reminder, na.action_date, na.delegated_to, na.follow_up_date, na.someday FROM next_actions na WHERE na.user_id = $1 AND na.id = ANY($2::uuid[])`

// querier es lo que comparten el pool y una transacción para leer.
type querier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

// rowQuerier es lo que comparten el pool y una transacción para leer una fila.
type rowQuerier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// MaxSecondaries devuelve el tope de acciones secundarias del usuario (user_settings, migración 00023), o el por defecto si no tiene preferencias guardadas.
func (r DailyPlanRepository) MaxSecondaries(ctx context.Context, userID string) (int, error) {
	return maxSecondaries(ctx, r.pool, userID)
}

// Los planes comparten el bloqueo de la cuenta y esperan a WithPlanLimitLock.
// La consulta siguiente ya ve el máximo confirmado, incluso en el primer guardado.
func lockedMaxSecondaries(ctx context.Context, tx pgx.Tx, userID string) (int, error) {
	if _, err := tx.Exec(ctx, `SELECT 1 FROM users WHERE id = $1 FOR SHARE`, userID); err != nil {
		return 0, fmt.Errorf("bloquear máximo de secundarias: %w", err)
	}
	return maxSecondaries(ctx, tx, userID)
}

// maxSecondaries lee el tope de acciones secundarias del usuario dentro de q. Sin fila, el por defecto (settings.DefaultMaxSecondaries).
func maxSecondaries(ctx context.Context, q rowQuerier, userID string) (int, error) {
	var n int
	err := q.QueryRow(ctx, `SELECT max_secondaries FROM user_settings WHERE user_id = $1`, userID).Scan(&n)
	if errors.Is(err, pgx.ErrNoRows) {
		return settings.DefaultMaxSecondaries, nil
	}
	if err != nil {
		return 0, fmt.Errorf("leer máximo de secundarias: %w", err)
	}
	return n, nil
}

// writePlanItems reemplaza las acciones del plan planID por las de p, con su rol y su posición (la Roca primero). Lo llama quien ya tiene el plan bloqueado, dentro de su transacción.
func writePlanItems(ctx context.Context, tx pgx.Tx, userID, planID string, p dailyplan.Plan) error {
	if _, err := tx.Exec(ctx, `DELETE FROM daily_plan_items WHERE plan_id = $2 AND user_id = $1`, userID, planID); err != nil {
		return fmt.Errorf("quitar acciones del plan: %w", err)
	}
	for position, id := range p.ActionIDs() {
		role := "secondary"
		if p.RockID != nil && position == 0 {
			role = "rock"
		}
		_, err := tx.Exec(ctx,
			`INSERT INTO daily_plan_items (plan_id, user_id, action_id, role, position) VALUES ($2, $1, $3, $4, $5)`,
			userID, planID, id, role, position)
		if isForeignKeyViolation(err) {
			return kanban.ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("guardar acción del plan: %w", err)
		}
	}
	return nil
}

// GetPlan devuelve el plan del usuario para date, el día local AAAA-MM-DD (ADR-0015). Sin plan guardado, el vacío de esa fecha (Plan{Date: date}).
func (r DailyPlanRepository) GetPlan(ctx context.Context, userID, date string) (dailyplan.Plan, error) {
	return readPlan(ctx, r.pool, userID, date)
}

// PlanActions devuelve las acciones del usuario entre ids, por el id tal como lo pidieron. Las ajenas, las inexistentes y las que no son uuid no aparecen (RN-19).
func (r DailyPlanRepository) PlanActions(ctx context.Context, userID string, ids []string) (map[string]inbox.NextAction, error) {
	asked := make(map[string]string, len(ids)) // id canónico -> id como lo pidieron
	canonical := make([]string, 0, len(ids))
	for _, id := range ids {
		if c, ok := canonicalID(id); ok {
			asked[c] = id
			canonical = append(canonical, c)
		}
	}
	found := make(map[string]inbox.NextAction, len(canonical))
	if len(canonical) == 0 {
		return found, nil
	}
	rows, err := r.pool.Query(ctx, planActionSelect, userID, canonical)
	if err != nil {
		return nil, fmt.Errorf("listar acciones del plan: %w", err)
	}
	actions, err := pgx.CollectRows(rows, scanPlanAction)
	if err != nil {
		return nil, fmt.Errorf("leer acciones del plan: %w", err)
	}
	for _, a := range actions {
		found[asked[a.ID]] = a
	}
	return found, nil
}

// SavePlan crea o reemplaza el plan de p.Date en una transacción: upsert del plan (conserva el id que ya tenía; p.ID se usa solo al crear) y reemplazo de sus ítems. Orden de locks: la cuenta, el plan y después sus acciones por id. created_at y updated_at de un plan nuevo son el mismo instante (una CTE). El updated_at de un plan existente es clock_timestamp() en el ON CONFLICT: ese camino toma el bloqueo de la fila antes de evaluar el SET, así que el instante es posterior a la espera. Con now() sería el inicio de la transacción, anterior a la espera.
// Las acciones se revalidan adentro, con FOR UPDATE: una acción que se hace o se borra a la vez espera al commit, así que no hay ventana entre revisar y guardar. Una ajena o inexistente es kanban.ErrNotFound (RN-19); un recordatorio o una delegada, siempre; una hecha o en Algún día (RN-45), si no estaba ya en el plan guardado: dailyplan.ErrActionNotPlannable.
// Al final, las acciones nuevas en el plan toman action_date = actionDate (RN-53), en la misma transacción.
func (r DailyPlanRepository) SavePlan(ctx context.Context, userID string, p dailyplan.Plan, actionDate time.Time) error {
	p, ok := canonicalActions(p)
	if !ok {
		return kanban.ErrNotFound
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("abrir transacción: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }() // no-op después de Commit

	// El máximo pudo bajar desde la validación previa de Put.
	limit, err := lockedMaxSecondaries(ctx, tx, userID)
	if err != nil {
		return err
	}
	if err := p.Validate(limit); err != nil {
		return err
	}

	// El upsert bloquea la fila del plan: dos guardados de la misma fecha se turnan y el segundo lee los ítems del primero.
	var planID string
	err = tx.QueryRow(ctx,
		`WITH sello AS (SELECT clock_timestamp() AS ts) INSERT INTO daily_plans (id, user_id, plan_date, calendar, free_time, inbox, waiting, weekly_priorities, next_actions, created_at, updated_at) VALUES ($2, $1, $3::date, $4, $5, $6, $7, $8, $9, (SELECT ts FROM sello), (SELECT ts FROM sello)) ON CONFLICT (user_id, plan_date) DO UPDATE SET calendar = EXCLUDED.calendar, free_time = EXCLUDED.free_time, inbox = EXCLUDED.inbox, waiting = EXCLUDED.waiting, weekly_priorities = EXCLUDED.weekly_priorities, next_actions = EXCLUDED.next_actions, updated_at = clock_timestamp() RETURNING id::text`,
		userID, p.ID, p.Date, p.Ritual.Calendar, p.Ritual.FreeTime, p.Ritual.Inbox, p.Ritual.Waiting, p.Ritual.WeeklyPriorities, p.Ritual.NextActions).Scan(&planID)
	if isForeignKeyViolation(err) {
		return kanban.ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("guardar plan: %w", err)
	}

	saved, err := readPlan(ctx, tx, userID, p.Date)
	if err != nil {
		return err
	}
	rows, err := tx.Query(ctx, planActionSelect+` ORDER BY na.id FOR UPDATE`, userID, p.ActionIDs())
	if err != nil {
		return fmt.Errorf("bloquear acciones del plan: %w", err)
	}
	locked, err := pgx.CollectRows(rows, scanPlanAction)
	if err != nil {
		return fmt.Errorf("leer acciones del plan: %w", err)
	}
	found := make(map[string]inbox.NextAction, len(locked))
	for _, a := range locked {
		found[a.ID] = a
	}
	if err := p.CheckPlannable(saved, found); err != nil {
		return err
	}

	if err := writePlanItems(ctx, tx, userID, planID, p); err != nil {
		return err
	}
	// La Roca pasa al contexto rock (RN-52) solo si es nueva en el plan (saved es el plan previo, leído con el plan bloqueado): guardar la misma Roca no la vuelve a mover. No toca hechas ni Algún día. Limpiar delegated_to/follow_up_date es defensivo: CheckPlannable ya rechaza las delegadas (RN-35). El contexto rock siempre existe y no se borra (RN-42): 0 filas actualizadas no es un error.
	if p.RockID != nil && (saved.RockID == nil || *saved.RockID != *p.RockID) {
		if _, err := tx.Exec(ctx,
			`UPDATE next_actions SET context_id = c.id, delegated_to = NULL, follow_up_date = NULL, updated_at = clock_timestamp() FROM contexts c WHERE c.user_id = $1 AND c.code = 'rock' AND next_actions.user_id = $1 AND next_actions.id = $2 AND next_actions.done = false AND next_actions.someday = false AND next_actions.context_id <> c.id`,
			userID, *p.RockID); err != nil {
			return fmt.Errorf("mover la Roca a su contexto: %w", err)
		}
	}
	// Las acciones nuevas en el plan (saved es el plan previo, leído con el plan bloqueado) quedan para ese día (RN-53): pisan su action_date. Ya están bloqueadas y revalidadas arriba: abiertas, sin Algún día, ni recordatorios ni delegadas. Una que ya tiene esa fecha no se toca (updated_at queda como estaba).
	if added := p.AddedIDs(saved); len(added) > 0 {
		if _, err := tx.Exec(ctx,
			`UPDATE next_actions SET action_date = $3, updated_at = clock_timestamp() WHERE user_id = $1 AND id = ANY($2::uuid[]) AND action_date IS DISTINCT FROM $3`,
			userID, added, actionDate); err != nil {
			return fmt.Errorf("fijar la fecha de las acciones del plan: %w", err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("confirmar plan: %w", err)
	}
	return nil
}

// readPlan lee el plan y sus acciones en una sola consulta, así que ve un único estado de la base. Sin plan, devuelve Plan{Date: date}. Las acciones salen por position: la Roca primero.
func readPlan(ctx context.Context, q querier, userID, date string) (dailyplan.Plan, error) {
	rows, err := q.Query(ctx,
		`SELECT p.id::text, p.calendar, p.free_time, p.inbox, p.waiting, p.weekly_priorities, p.next_actions, i.action_id::text, i.role FROM daily_plans p LEFT JOIN daily_plan_items i ON i.plan_id = p.id AND i.user_id = p.user_id WHERE p.user_id = $1 AND p.plan_date = $2::date ORDER BY i.position`,
		userID, date)
	if err != nil {
		return dailyplan.Plan{}, fmt.Errorf("leer plan: %w", err)
	}
	plan := dailyplan.Plan{Date: date}
	var (
		ritual         dailyplan.Ritual
		actionID, role *string // NULL si el plan no tiene acciones
	)
	scans := []any{&plan.ID, &ritual.Calendar, &ritual.FreeTime, &ritual.Inbox, &ritual.Waiting, &ritual.WeeklyPriorities, &ritual.NextActions, &actionID, &role}
	if _, err := pgx.ForEachRow(rows, scans, func() error {
		plan.Ritual = ritual
		switch {
		case actionID == nil:
		case *role == "rock":
			rock := *actionID
			plan.RockID = &rock
		default:
			plan.SecondaryIDs = append(plan.SecondaryIDs, *actionID)
		}
		return nil
	}); err != nil {
		return dailyplan.Plan{}, fmt.Errorf("leer plan: %w", err)
	}
	return plan, nil
}

// canonicalActions devuelve el plan con los ids de sus acciones en forma canónica. ok es false si alguno no es uuid: no puede existir (RN-19).
func canonicalActions(p dailyplan.Plan) (dailyplan.Plan, bool) {
	if p.RockID != nil {
		id, ok := canonicalID(*p.RockID)
		if !ok {
			return p, false
		}
		p.RockID = &id
	}
	secondary := make([]string, len(p.SecondaryIDs))
	for i, s := range p.SecondaryIDs {
		id, ok := canonicalID(s)
		if !ok {
			return p, false
		}
		secondary[i] = id
	}
	p.SecondaryIDs = secondary
	return p, true
}

// scanPlanAction lee las columnas de planActionSelect. Una delegada trae Delegation (persona y fecha, de a par por la CHECK de la base): así la regla del plan la ve sin saber el nombre del contexto.
func scanPlanAction(row pgx.CollectableRow) (inbox.NextAction, error) {
	var a inbox.NextAction
	var to *string
	var followUp *time.Time
	err := row.Scan(&a.ID, &a.Title, &a.ContextID, &a.Done, &a.IsReminder, &a.ActionDate, &to, &followUp, &a.Someday)
	if to != nil && followUp != nil {
		a.Delegation = &inbox.Delegation{To: *to, FollowUp: *followUp}
	}
	return a, err
}
