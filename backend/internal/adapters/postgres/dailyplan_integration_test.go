//go:build integration

package postgres

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	dailyplansvc "github.com/cassa10/kaizen-gaucho/backend/internal/app/dailyplan"
	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/dailyplan"
	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/identidad"
	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/inbox"
	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/kanban"
	"github.com/cassa10/kaizen-gaucho/backend/internal/platform/clock"
	"github.com/cassa10/kaizen-gaucho/backend/internal/platform/ids"
	"github.com/cassa10/kaizen-gaucho/backend/internal/ports/inbound"
)

// planDate y planDate2 son días de calendario AAAA-MM-DD: la clave del plan no depende de la zona del usuario (ADR-0015).
const (
	planDate  = "2026-12-09"
	planDate2 = "2026-12-10"
)

// planEnv es un usuario con el Kanban sembrado (para tener contexto y segmento) y el repositorio del plan del día.
type planEnv struct {
	e     *testEnv
	repo  DailyPlanRepository
	user  identidad.User
	ctxID string
	segID string
}

func newPlanEnv(t *testing.T, e *testEnv) planEnv {
	t.Helper()
	u := e.newUser(identidad.RoleMember)
	krepo, segs := seededKanban(t, e, u.ID)
	return planEnv{
		e:     e,
		repo:  NewDailyPlanRepository(e.pool, ids.Generator{}),
		user:  u,
		ctxID: e.contextID(t, krepo, u.ID, "computer"),
		segID: segs[0].ID,
	}
}

// action inserta una Acción Siguiente abierta del usuario.
func (p planEnv) action(t *testing.T, title string) string {
	t.Helper()
	return newAction(t, p.e, p.user.ID, title, p.ctxID, p.segID, nil)
}

// reminder inserta un recordatorio del usuario (is_reminder y reminder_at van juntos: next_actions_reminder_coherence).
func (p planEnv) reminder(t *testing.T) string {
	t.Helper()
	id := p.e.newID()
	if _, err := p.e.pool.Exec(context.Background(),
		`INSERT INTO next_actions (id, user_id, title, context_id, segment_id, is_reminder, reminder_at) VALUES ($1, $2, 'recordatorio', $3, $4, true, now())`,
		id, p.user.ID, p.ctxID, p.segID); err != nil {
		t.Fatalf("insertar recordatorio: %v", err)
	}
	return id
}

func (p planEnv) save(t *testing.T, plan dailyplan.Plan) {
	t.Helper()
	if err := p.repo.SavePlan(context.Background(), p.user.ID, plan, planActionDate); err != nil {
		t.Fatalf("SavePlan: %v", err)
	}
}

func (p planEnv) get(t *testing.T, date string) dailyplan.Plan {
	t.Helper()
	got, err := p.repo.GetPlan(context.Background(), p.user.ID, date)
	if err != nil {
		t.Fatalf("GetPlan: %v", err)
	}
	return got
}

// count cuenta las filas del usuario en daily_plans o en daily_plan_items.
func (p planEnv) count(t *testing.T, table string) int {
	t.Helper()
	var n int
	if err := p.e.pool.QueryRow(context.Background(), `SELECT count(*) FROM `+table+` WHERE user_id = $1`, p.user.ID).Scan(&n); err != nil {
		t.Fatalf("contar %s: %v", table, err)
	}
	return n
}

// requirePlan compara dos planes entero: id, fecha, Roca, secundarias en orden y ritual.
func requirePlan(t *testing.T, got, want dailyplan.Plan) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("plan = %s, want %s", describePlan(got), describePlan(want))
	}
}

func describePlan(p dailyplan.Plan) string {
	rock := "nil"
	if p.RockID != nil {
		rock = *p.RockID
	}
	return fmt.Sprintf("{id=%s date=%s rock=%s secondary=%q ritual=%+v}", p.ID, p.Date, rock, p.SecondaryIDs, p.Ritual)
}

// Sin plan guardado, GetPlan devuelve el plan vacío de esa fecha.
func TestDailyPlanGetWithoutPlan(t *testing.T) {
	p := newPlanEnv(t, newTestEnv(t))
	requirePlan(t, p.get(t, planDate), dailyplan.Plan{Date: planDate})
}

// Guardar dos veces la misma fecha actualiza el plan (con el id del primer guardado) y reemplaza sus acciones; otra fecha es otro plan.
func TestDailyPlanSaveUpserts(t *testing.T) {
	p := newPlanEnv(t, newTestEnv(t))
	a, b, c := p.action(t, "a"), p.action(t, "b"), p.action(t, "c")

	first := dailyplan.Plan{ID: p.e.newID(), Date: planDate, RockID: &a, SecondaryIDs: []string{b}, Ritual: dailyplan.Ritual{Calendar: true}}
	p.save(t, first)
	requirePlan(t, p.get(t, planDate), first)

	second := dailyplan.Plan{ID: p.e.newID(), Date: planDate, RockID: &b, SecondaryIDs: []string{c, a}, Ritual: dailyplan.Ritual{Calendar: true, FreeTime: true, NextActions: true}}
	p.save(t, second)
	want := second
	want.ID = first.ID
	requirePlan(t, p.get(t, planDate), want)
	if plans, items := p.count(t, "daily_plans"), p.count(t, "daily_plan_items"); plans != 1 || items != 3 {
		t.Fatalf("filas = %d planes y %d ítems, want 1 y 3: el upsert no duplica", plans, items)
	}

	other := dailyplan.Plan{ID: p.e.newID(), Date: planDate2, Ritual: dailyplan.Ritual{Inbox: true}}
	p.save(t, other)
	requirePlan(t, p.get(t, planDate2), other)
	requirePlan(t, p.get(t, planDate), want)
	if plans := p.count(t, "daily_plans"); plans != 2 {
		t.Fatalf("planes = %d, want 2: una fecha nueva es otro plan", plans)
	}
}

// El plan vacío (sin Roca ni secundarias) se guarda y se lee; guardarlo sobre un plan con acciones las quita.
func TestDailyPlanSaveEmpty(t *testing.T) {
	p := newPlanEnv(t, newTestEnv(t))
	empty := dailyplan.Plan{ID: p.e.newID(), Date: planDate, Ritual: dailyplan.Ritual{Waiting: true, WeeklyPriorities: true}}
	p.save(t, empty)
	requirePlan(t, p.get(t, planDate), empty)
	if items := p.count(t, "daily_plan_items"); items != 0 {
		t.Fatalf("ítems = %d, want 0", items)
	}

	a := p.action(t, "a")
	p.save(t, dailyplan.Plan{ID: p.e.newID(), Date: planDate, RockID: &a, SecondaryIDs: []string{p.action(t, "b")}})
	p.save(t, dailyplan.Plan{ID: p.e.newID(), Date: planDate, Ritual: dailyplan.Ritual{Inbox: true}})
	requirePlan(t, p.get(t, planDate), dailyplan.Plan{ID: empty.ID, Date: planDate, Ritual: dailyplan.Ritual{Inbox: true}})
	if items := p.count(t, "daily_plan_items"); items != 0 {
		t.Fatalf("ítems = %d, want 0 tras vaciar el plan", items)
	}
}

// Borrar una acción la saca del plan (ON DELETE CASCADE) y borrar el plan borra sus ítems.
func TestDailyPlanCascade(t *testing.T) {
	p := newPlanEnv(t, newTestEnv(t))
	ctx := context.Background()
	a, b := p.action(t, "a"), p.action(t, "b")
	planID := p.e.newID()
	p.save(t, dailyplan.Plan{ID: planID, Date: planDate, RockID: &a, SecondaryIDs: []string{b}})

	if _, err := p.e.pool.Exec(ctx, `DELETE FROM next_actions WHERE id = $1`, a); err != nil {
		t.Fatalf("borrar acción: %v", err)
	}
	requirePlan(t, p.get(t, planDate), dailyplan.Plan{ID: planID, Date: planDate, SecondaryIDs: []string{b}})

	if _, err := p.e.pool.Exec(ctx, `DELETE FROM daily_plans WHERE id = $1`, planID); err != nil {
		t.Fatalf("borrar plan: %v", err)
	}
	if items := p.count(t, "daily_plan_items"); items != 0 {
		t.Fatalf("ítems = %d, want 0 tras borrar el plan", items)
	}
}

// Una acción ajena o inexistente no aparece en PlanActions y SavePlan responde ErrNotFound sin guardar nada (RN-19).
func TestDailyPlanForeignAction(t *testing.T) {
	e := newTestEnv(t)
	p := newPlanEnv(t, e)
	theirs := newPlanEnv(t, e).action(t, "ajena")
	mine := p.action(t, "propia")
	missing := e.newID()

	found, err := p.repo.PlanActions(context.Background(), p.user.ID, []string{mine, theirs, missing})
	if err != nil {
		t.Fatalf("PlanActions: %v", err)
	}
	if a, ok := found[mine]; len(found) != 1 || !ok || a.Title != "propia" || a.Done || a.IsReminder {
		t.Fatalf("PlanActions = %+v, want solo la propia abierta", found)
	}

	for name, plan := range map[string]dailyplan.Plan{
		"Roca ajena":           {ID: e.newID(), Date: planDate, RockID: &theirs},
		"secundaria ajena":     {ID: e.newID(), Date: planDate, RockID: &mine, SecondaryIDs: []string{theirs}},
		"Roca inexistente":     {ID: e.newID(), Date: planDate, RockID: &missing},
		"propia e inexistente": {ID: e.newID(), Date: planDate, SecondaryIDs: []string{mine, missing}},
	} {
		if err := p.repo.SavePlan(context.Background(), p.user.ID, plan, planActionDate); !errors.Is(err, kanban.ErrNotFound) {
			t.Fatalf("%s: SavePlan = %v, want kanban.ErrNotFound", name, err)
		}
	}
	requirePlan(t, p.get(t, planDate), dailyplan.Plan{Date: planDate})
	if plans := p.count(t, "daily_plans"); plans != 0 {
		t.Fatalf("planes = %d, want 0: el rechazo no guarda nada", plans)
	}
}

// La FK compuesta (action_id, user_id) de daily_plan_items rechaza en la base una acción de otro usuario (RN-19), sin pasar por el repositorio. Una propia entra: el rechazo es por el dueño, no por otra restricción.
func TestDailyPlanItemsRejectForeignActionInSQL(t *testing.T) {
	e := newTestEnv(t)
	p := newPlanEnv(t, e)
	ctx := context.Background()
	planID := p.e.newID()
	p.save(t, dailyplan.Plan{ID: planID, Date: planDate})
	theirs := newPlanEnv(t, e).action(t, "ajena")
	const insertItem = `INSERT INTO daily_plan_items (plan_id, user_id, action_id, role, position) VALUES ($1, $2, $3, 'secondary', 0)`

	_, err := e.pool.Exec(ctx, insertItem, planID, p.user.ID, theirs)
	requireSQLState(t, err, "23503")
	if items := p.count(t, "daily_plan_items"); items != 0 {
		t.Fatalf("ítems = %d, want 0 tras el rechazo", items)
	}
	if _, err := e.pool.Exec(ctx, insertItem, planID, p.user.ID, p.action(t, "propia")); err != nil {
		t.Fatalf("insertar acción propia: %v", err)
	}
}

// Las restricciones de la migración 00007 rechazan lo que el dominio no admite: tiempo libre sin calendario y una posición fuera de 0 a 2. También hay un índice para la FK hacia next_actions.
func TestDailyPlanMigrationConstraints(t *testing.T) {
	e := newTestEnv(t)
	p := newPlanEnv(t, e)
	ctx := context.Background()
	const insertPlan = `INSERT INTO daily_plans (id, user_id, plan_date, calendar, free_time) VALUES ($1, $2, $3, $4, $5)`

	t.Run("free_time sin calendar", func(t *testing.T) {
		_, err := e.pool.Exec(ctx, insertPlan, e.newID(), p.user.ID, planDate, false, true)
		requireSQLState(t, err, "23514")
		planID := e.newID()
		p.save(t, dailyplan.Plan{ID: planID, Date: planDate2, Ritual: dailyplan.Ritual{Calendar: true, FreeTime: true}})
		_, err = e.pool.Exec(ctx, `UPDATE daily_plans SET calendar = false WHERE id = $1`, planID)
		requireSQLState(t, err, "23514")
	})

	t.Run("free_time con calendar y ninguna de las dos pasan", func(t *testing.T) {
		for i, ritual := range [][2]bool{{true, true}, {true, false}, {false, false}} {
			if _, err := e.pool.Exec(ctx, insertPlan, e.newID(), p.user.ID, fmt.Sprintf("2027-01-%02d", i+1), ritual[0], ritual[1]); err != nil {
				t.Fatalf("calendar=%v free_time=%v: %v", ritual[0], ritual[1], err)
			}
		}
	})

	t.Run("position fuera de 0 a 2", func(t *testing.T) {
		planID := e.newID()
		p.save(t, dailyplan.Plan{ID: planID, Date: "2027-02-01"})
		for _, pos := range []int{-1, 3} {
			_, err := e.pool.Exec(ctx, `INSERT INTO daily_plan_items (plan_id, user_id, action_id, role, position) VALUES ($1, $2, $3, 'secondary', $4)`, planID, p.user.ID, p.action(t, "a"), pos)
			requireSQLState(t, err, "23514")
		}
	})

	t.Run("índice sobre action_id y user_id", func(t *testing.T) {
		var n int
		if err := e.pool.QueryRow(ctx, `SELECT count(*) FROM pg_indexes WHERE tablename = 'daily_plan_items' AND indexdef LIKE '%(action_id, user_id)'`).Scan(&n); err != nil {
			t.Fatalf("leer índices: %v", err)
		}
		if n != 1 {
			t.Fatalf("índices sobre (action_id, user_id) = %d, want 1: la FK hacia next_actions lo necesita al borrar acciones", n)
		}
	})
}

// Un id que no es uuid no existe: ni PlanActions ni SavePlan llegan a la base con él (sin error 500). Uno en mayúsculas sí existe y se guarda canónico.
func TestDailyPlanMalformedID(t *testing.T) {
	p := newPlanEnv(t, newTestEnv(t))
	ctx := context.Background()
	mine := p.action(t, "propia")

	found, err := p.repo.PlanActions(ctx, p.user.ID, []string{"no-es-uuid", "", mine})
	if err != nil || len(found) != 1 || found[mine].ID != mine {
		t.Fatalf("PlanActions = %+v, %v; want solo la propia y sin error", found, err)
	}
	if found, err := p.repo.PlanActions(ctx, p.user.ID, nil); err != nil || len(found) != 0 {
		t.Fatalf("PlanActions sin ids = %+v, %v; want vacío", found, err)
	}

	bad := "no-es-uuid"
	for name, plan := range map[string]dailyplan.Plan{
		"Roca mal formada":       {ID: p.e.newID(), Date: planDate, RockID: &bad},
		"secundaria mal formada": {ID: p.e.newID(), Date: planDate, SecondaryIDs: []string{mine, bad}},
	} {
		if err := p.repo.SavePlan(ctx, p.user.ID, plan, planActionDate); !errors.Is(err, kanban.ErrNotFound) {
			t.Fatalf("%s: SavePlan = %v, want kanban.ErrNotFound", name, err)
		}
	}

	upper := strings.ToUpper(mine)
	if found, err := p.repo.PlanActions(ctx, p.user.ID, []string{upper}); err != nil || found[upper].ID != mine {
		t.Fatalf("PlanActions en mayúsculas = %+v, %v; want la acción bajo la clave pedida", found, err)
	}
	p.save(t, dailyplan.Plan{ID: p.e.newID(), Date: planDate, RockID: &upper})
	if got := p.get(t, planDate); got.RockID == nil || *got.RockID != mine {
		t.Fatalf("Roca = %v, want %s en forma canónica", got.RockID, mine)
	}
}

// delegated inserta una acción abierta del contexto Delegar, con persona y fecha de seguimiento (RN-37).
func (p planEnv) delegated(t *testing.T) string {
	t.Helper()
	delegar := p.e.contextByCode(t, p.repo.InboxRepository, p.user.ID, inbox.DelegateContextCode).ID
	id := p.e.newID()
	if _, err := p.e.pool.Exec(context.Background(),
		`INSERT INTO next_actions (id, user_id, title, context_id, segment_id, delegated_to, follow_up_date) VALUES ($1, $2, 'delegada', $3, $4, 'Ana', '2026-12-20')`,
		id, p.user.ID, delegar, p.segID); err != nil {
		t.Fatalf("insertar delegada: %v", err)
	}
	return id
}

// Una acción hecha, un recordatorio o una delegada que no estaban en el plan guardado se rechazan con ErrActionNotPlannable, y el plan guardado queda como estaba.
func TestDailyPlanNotPlannable(t *testing.T) {
	p := newPlanEnv(t, newTestEnv(t))
	ctx := context.Background()
	open, done, reminder, delegada := p.action(t, "abierta"), p.action(t, "hecha"), p.reminder(t), p.delegated(t)
	setDone(t, p.e, done)
	saved := dailyplan.Plan{ID: p.e.newID(), Date: planDate, RockID: &open, Ritual: dailyplan.Ritual{Calendar: true}}
	p.save(t, saved)

	for name, plan := range map[string]dailyplan.Plan{
		"Roca hecha":              {ID: p.e.newID(), Date: planDate, RockID: &done},
		"secundaria hecha":        {ID: p.e.newID(), Date: planDate, RockID: &open, SecondaryIDs: []string{done}},
		"secundaria recordatorio": {ID: p.e.newID(), Date: planDate, SecondaryIDs: []string{reminder}},
		"Roca recordatorio":       {ID: p.e.newID(), Date: planDate, RockID: &reminder},
		"secundaria delegada":     {ID: p.e.newID(), Date: planDate, SecondaryIDs: []string{delegada}},
	} {
		if err := p.repo.SavePlan(ctx, p.user.ID, plan, planActionDate); !errors.Is(err, dailyplan.ErrActionNotPlannable) {
			t.Fatalf("%s: SavePlan = %v, want dailyplan.ErrActionNotPlannable", name, err)
		}
	}
	requirePlan(t, p.get(t, planDate), saved)
}

// Una acción que ya estaba en el plan guardado se mantiene aunque se haya hecho: tildar el ritual después de cerrar la Roca no falla (RN-35).
func TestDailyPlanKeepsSavedDoneAction(t *testing.T) {
	p := newPlanEnv(t, newTestEnv(t))
	rock, secondary, fresh := p.action(t, "roca"), p.action(t, "secundaria"), p.action(t, "nueva")
	planID := p.e.newID()
	p.save(t, dailyplan.Plan{ID: planID, Date: planDate, RockID: &rock, SecondaryIDs: []string{secondary}})
	setDone(t, p.e, rock)
	setDone(t, p.e, secondary)

	next := dailyplan.Plan{ID: p.e.newID(), Date: planDate, RockID: &rock, SecondaryIDs: []string{secondary, fresh}, Ritual: dailyplan.Ritual{Calendar: true, Inbox: true}}
	p.save(t, next)
	next.ID = planID
	requirePlan(t, p.get(t, planDate), next)
}

// Una acción en Algún día (RN-45) no entra al plan como Roca ni como secundaria; una que ya estaba en el plan guardado se mantiene aunque se mande a Algún día después.
func TestDailyPlanSomeday(t *testing.T) {
	p := newPlanEnv(t, newTestEnv(t))
	ctx := context.Background()
	open, saved, later := p.action(t, "abierta"), p.action(t, "guardada"), p.action(t, "después")
	setSomeday(t, p.e, later)
	planID := p.e.newID()
	first := dailyplan.Plan{ID: planID, Date: planDate, RockID: &saved}
	p.save(t, first)
	setSomeday(t, p.e, saved)

	for name, plan := range map[string]dailyplan.Plan{
		"Roca en Algún día":        {ID: p.e.newID(), Date: planDate, RockID: &later},
		"secundaria en Algún día":  {ID: p.e.newID(), Date: planDate, RockID: &saved, SecondaryIDs: []string{later}},
		"otra fecha, Roca":         {ID: p.e.newID(), Date: planDate2, RockID: &saved},
		"otra fecha, secundaria":   {ID: p.e.newID(), Date: planDate2, SecondaryIDs: []string{saved}},
		"Algún día entre abiertas": {ID: p.e.newID(), Date: planDate, RockID: &open, SecondaryIDs: []string{later}},
	} {
		if err := p.repo.SavePlan(ctx, p.user.ID, plan, planActionDate); !errors.Is(err, dailyplan.ErrActionNotPlannable) {
			t.Fatalf("%s: SavePlan = %v, want dailyplan.ErrActionNotPlannable", name, err)
		}
	}
	requirePlan(t, p.get(t, planDate), first)

	next := dailyplan.Plan{ID: p.e.newID(), Date: planDate, RockID: &saved, SecondaryIDs: []string{open}, Ritual: dailyplan.Ritual{Calendar: true}}
	p.save(t, next)
	next.ID = planID
	requirePlan(t, p.get(t, planDate), next)
}

// Cada usuario ve solo su plan: la misma fecha en otro usuario es otro plan, y no se pisan.
func TestDailyPlanUserIsolation(t *testing.T) {
	e := newTestEnv(t)
	mine, theirs := newPlanEnv(t, e), newPlanEnv(t, e)
	a := mine.action(t, "a")
	planA := dailyplan.Plan{ID: e.newID(), Date: planDate, RockID: &a, Ritual: dailyplan.Ritual{Calendar: true}}
	mine.save(t, planA)

	requirePlan(t, theirs.get(t, planDate), dailyplan.Plan{Date: planDate})

	b := theirs.action(t, "b")
	planB := dailyplan.Plan{ID: e.newID(), Date: planDate, RockID: &b, Ritual: dailyplan.Ritual{Waiting: true}}
	theirs.save(t, planB)
	requirePlan(t, mine.get(t, planDate), planA)
	requirePlan(t, theirs.get(t, planDate), planB)
}

// La Roca pasa a contexto rock al guardar; las secundarias no cambian; sacar la Roca no la revierte; guardar la misma Roca no la vuelve a mover (RN-52).
func TestDailyPlanRockMovesToRockContext(t *testing.T) {
	e := newTestEnv(t)
	p := newPlanEnv(t, e)
	rockCtx := e.contextID(t, NewKanbanRepository(e.pool, ids.Generator{}), p.user.ID, "rock")
	ctxOf := func(id string) string {
		var c string
		if err := e.pool.QueryRow(context.Background(), `SELECT context_id::text FROM next_actions WHERE id = $1`, id).Scan(&c); err != nil {
			t.Fatalf("leer contexto: %v", err)
		}
		return c
	}
	// moveTo simula que el usuario la pasó a otro contexto desde el tablero.
	moveTo := func(id string) {
		if _, err := e.pool.Exec(context.Background(), `UPDATE next_actions SET context_id = $2 WHERE id = $1`, id, p.ctxID); err != nil {
			t.Fatalf("mover acción: %v", err)
		}
	}
	updatedAt := func(id string) time.Time {
		var u time.Time
		if err := e.pool.QueryRow(context.Background(), `SELECT updated_at FROM next_actions WHERE id = $1`, id).Scan(&u); err != nil {
			t.Fatalf("leer updated_at: %v", err)
		}
		return u
	}

	t.Run("nueva Roca pasa a rock, secundaria y anterior no cambian", func(t *testing.T) {
		a, b, c := p.action(t, "a"), p.action(t, "b"), p.action(t, "c")
		p.save(t, dailyplan.Plan{ID: e.newID(), Date: planDate, RockID: &a, SecondaryIDs: []string{b}})
		if ctxOf(a) != rockCtx || ctxOf(b) != p.ctxID {
			t.Fatalf("contextos = Roca %s, secundaria %s; want %s y %s", ctxOf(a), ctxOf(b), rockCtx, p.ctxID)
		}
		p.save(t, dailyplan.Plan{ID: e.newID(), Date: planDate, RockID: &c})
		if ctxOf(a) != rockCtx || ctxOf(c) != rockCtx {
			t.Fatalf("la Roca anterior no debe revertirse y la nueva pasa a rock")
		}
	})

	t.Run("Roca que ya está en rock no se toca", func(t *testing.T) {
		a := p.action(t, "ya en rock")
		p.save(t, dailyplan.Plan{ID: e.newID(), Date: planDate2, RockID: &a})
		before := updatedAt(a)
		p.save(t, dailyplan.Plan{ID: e.newID(), Date: planDate, RockID: &a})
		if !updatedAt(a).Equal(before) {
			t.Fatalf("updated_at cambió para una Roca que ya estaba en rock")
		}
	})

	t.Run("guardar la misma Roca no la vuelve a mover", func(t *testing.T) {
		a, b := p.action(t, "movida"), p.action(t, "secundaria")
		p.save(t, dailyplan.Plan{ID: e.newID(), Date: planDate, RockID: &a})
		moveTo(a)
		p.save(t, dailyplan.Plan{ID: e.newID(), Date: planDate, RockID: &a, SecondaryIDs: []string{b}, Ritual: dailyplan.Ritual{Calendar: true}})
		if ctxOf(a) != p.ctxID {
			t.Fatalf("contexto = %s, want %s: no se debe volver a mover", ctxOf(a), p.ctxID)
		}
	})

	t.Run("Roca hecha que sigue en el plan no cambia de contexto", func(t *testing.T) {
		a := p.action(t, "hecha")
		p.save(t, dailyplan.Plan{ID: e.newID(), Date: planDate, RockID: &a})
		moveTo(a)
		setDone(t, e, a)
		p.save(t, dailyplan.Plan{ID: e.newID(), Date: planDate, RockID: &a, Ritual: dailyplan.Ritual{Inbox: true}})
		if ctxOf(a) != p.ctxID {
			t.Fatalf("contexto = %s, want %s", ctxOf(a), p.ctxID)
		}
	})

	t.Run("Roca en Algún día que sigue en el plan no cambia de contexto", func(t *testing.T) {
		a := p.action(t, "algún día")
		p.save(t, dailyplan.Plan{ID: e.newID(), Date: planDate, RockID: &a})
		moveTo(a)
		setSomeday(t, e, a)
		p.save(t, dailyplan.Plan{ID: e.newID(), Date: planDate, RockID: &a, Ritual: dailyplan.Ritual{Inbox: true}})
		if ctxOf(a) != p.ctxID {
			t.Fatalf("contexto = %s, want %s", ctxOf(a), p.ctxID)
		}
	})
}

// UserTimezone viene del repositorio del Kanban: la zona del propio usuario, y ErrNotFound si no existe.
func TestDailyPlanUserTimezone(t *testing.T) {
	p := newPlanEnv(t, newTestEnv(t))
	tz, err := p.repo.UserTimezone(context.Background(), p.user.ID)
	if err != nil || tz != "America/Argentina/Buenos_Aires" {
		t.Fatalf("UserTimezone = %q, %v; want la zona por defecto", tz, err)
	}
	if _, err := p.repo.UserTimezone(context.Background(), p.e.newID()); !errors.Is(err, kanban.ErrNotFound) {
		t.Fatalf("UserTimezone de usuario inexistente = %v, want kanban.ErrNotFound", err)
	}
}

// Cambiar users.timezone no mueve el plan: la clave es el día local (ADR-0015). Con la zona de Tokyo, leer y guardar el mismo día encuentra el mismo plan, con el mismo id, y no crea otra fila.
func TestDailyPlanSurvivesTimezoneChange(t *testing.T) {
	e := newTestEnv(t)
	p := newPlanEnv(t, e)
	ctx := context.Background()
	a := p.action(t, "a")
	first := dailyplan.Plan{ID: e.newID(), Date: planDate, RockID: &a, Ritual: dailyplan.Ritual{Calendar: true}}
	p.save(t, first)

	if _, err := e.pool.Exec(ctx, `UPDATE users SET timezone = 'Asia/Tokyo' WHERE id = $1`, p.user.ID); err != nil {
		t.Fatalf("cambiar zona: %v", err)
	}
	requirePlan(t, p.get(t, planDate), first)

	second := dailyplan.Plan{ID: e.newID(), Date: planDate, Ritual: dailyplan.Ritual{Inbox: true}}
	p.save(t, second)
	second.ID = first.ID
	requirePlan(t, p.get(t, planDate), second)
	if plans := p.count(t, "daily_plans"); plans != 1 {
		t.Fatalf("planes = %d, want 1: con otra zona el mismo día no crea un segundo plan", plans)
	}
}

// Con el servicio real: Put guarda y devuelve la vista, el plan sobrevive entre Put y Get, y una acción ajena o con id mal formado responde ErrNotFound sin guardar nada.
func TestDailyPlanService(t *testing.T) {
	e := newTestEnv(t)
	p := newPlanEnv(t, e)
	ctx := context.Background()
	svc := dailyplansvc.NewService(p.repo, ids.Generator{}, clock.Fake{T: time.Date(2026, 12, 9, 15, 0, 0, 0, time.UTC)})
	rock, secondary := p.action(t, "Roca"), p.action(t, "Secundaria")
	theirs := newPlanEnv(t, e).action(t, "ajena")

	view, err := svc.Put(ctx, p.user.ID, planDate, inbound.DailyPlanInput{RockID: &rock, SecondaryIDs: []string{secondary}, Ritual: dailyplan.Ritual{Calendar: true, FreeTime: true}})
	if err != nil || view.Rock == nil || view.Rock.Title != "Roca" || len(view.Secondary) != 1 {
		t.Fatalf("Put = %+v, %v; want la vista con la Roca y una secundaria", view, err)
	}
	got, err := svc.Get(ctx, p.user.ID, planDate)
	if err != nil || got.Rock == nil || got.Rock.ID != rock || len(got.Secondary) != 1 || got.Secondary[0].ID != secondary || !got.Ritual.FreeTime {
		t.Fatalf("Get = %+v, %v; want el plan guardado", got, err)
	}

	for _, id := range []string{theirs, "no-es-uuid"} {
		if _, err := svc.Put(ctx, p.user.ID, planDate, inbound.DailyPlanInput{RockID: &id}); !errors.Is(err, kanban.ErrNotFound) {
			t.Fatalf("Put con %q = %v, want kanban.ErrNotFound", id, err)
		}
	}
	if got, err := svc.Get(ctx, p.user.ID, planDate); err != nil || got.Rock == nil || got.Rock.ID != rock {
		t.Fatalf("Get tras rechazos = %+v, %v; want el plan sin cambios", got, err)
	}
}

// SavePlan revisa las acciones con FOR UPDATE: si otra transacción está cerrando la acción, espera su commit y después la rechaza. Sin el candado, la vería abierta y la guardaría (ventana entre revisar y guardar).
func TestDailyPlanSaveRevalidatesUnderLock(t *testing.T) {
	p := newPlanEnv(t, newTestEnv(t))
	ctx := context.Background()
	a := p.action(t, "a")
	plan := dailyplan.Plan{ID: p.e.newID(), Date: planDate, RockID: &a}

	closing, err := p.e.pool.Begin(ctx)
	if err != nil {
		t.Fatalf("Begin: %v", err)
	}
	defer func() { _ = closing.Rollback(ctx) }() // no-op después de Commit
	if _, err := closing.Exec(ctx, `UPDATE next_actions SET done = true, done_at = now() WHERE id = $1`, a); err != nil {
		t.Fatalf("cerrar acción: %v", err)
	}

	result := make(chan error, 1)
	go func() { result <- p.repo.SavePlan(ctx, p.user.ID, plan, planActionDate) }()
	select {
	case err := <-result:
		t.Fatalf("SavePlan terminó con %v sin esperar la transacción que cierra la acción", err)
	case <-time.After(300 * time.Millisecond):
	}
	if err := closing.Commit(ctx); err != nil {
		t.Fatalf("Commit: %v", err)
	}
	if err := <-result; !errors.Is(err, dailyplan.ErrActionNotPlannable) {
		t.Fatalf("SavePlan = %v, want dailyplan.ErrActionNotPlannable", err)
	}
	requirePlan(t, p.get(t, planDate), dailyplan.Plan{Date: planDate})
}

// planActionDate es el inicio del día planDate en Buenos Aires, en UTC (ADR-0014): lo que el servicio le pasa a SavePlan.
var planActionDate = time.Date(2026, 12, 9, 3, 0, 0, 0, time.UTC)

// SavePlan fija action_date = actionDate solo en las acciones nuevas en el plan, pisando la fecha previa, en el mismo guardado (RN-53). Las que ya estaban en el plan guardado y las que se sacan no cambian de fecha; otra fecha de plan vuelve a fijarla.
func TestDailyPlanSetsActionDateOfAddedActions(t *testing.T) {
	p := newPlanEnv(t, newTestEnv(t))
	old := time.Date(2026, 12, 1, 3, 0, 0, 0, time.UTC)
	rock, vencida, libre := p.action(t, "roca"), p.action(t, "vencida"), p.action(t, "libre")
	setActionDate(t, p.e, vencida, old)
	setActionDate(t, p.e, rock, old)

	p.save(t, dailyplan.Plan{ID: p.e.newID(), Date: planDate, RockID: &rock, SecondaryIDs: []string{vencida}})
	for name, id := range map[string]string{"Roca vencida": rock, "secundaria vencida": vencida} {
		if d := readActionDate(t, p.e, id); d == nil || !d.Equal(planActionDate) {
			t.Fatalf("%s: action_date = %v, want %v", name, d, planActionDate)
		}
	}
	if d := readActionDate(t, p.e, libre); d != nil {
		t.Fatalf("acción fuera del plan: action_date = %v, want nil", d)
	}

	// Guardar de nuevo con las mismas acciones no las toca; cambiar de rol tampoco; una nueva sí; sacar una no cambia su fecha.
	setActionDate(t, p.e, rock, old)
	p.save(t, dailyplan.Plan{ID: p.e.newID(), Date: planDate, RockID: &vencida, SecondaryIDs: []string{rock, libre}})
	if d := readActionDate(t, p.e, rock); d == nil || !d.Equal(old) {
		t.Fatalf("acción que ya estaba en el plan: action_date = %v, want %v", d, old)
	}
	if d := readActionDate(t, p.e, libre); d == nil || !d.Equal(planActionDate) {
		t.Fatalf("acción nueva: action_date = %v, want %v", d, planActionDate)
	}
	p.save(t, dailyplan.Plan{ID: p.e.newID(), Date: planDate, RockID: &libre})
	if d := readActionDate(t, p.e, vencida); d == nil || !d.Equal(planActionDate) {
		t.Fatalf("acción sacada del plan: action_date = %v, want %v", d, planActionDate)
	}

	// En el plan de otra fecha la acción es nueva: toma la fecha de ese plan.
	tomorrow := planActionDate.Add(24 * time.Hour)
	if err := p.repo.SavePlan(context.Background(), p.user.ID, dailyplan.Plan{ID: p.e.newID(), Date: planDate2, RockID: &rock}, tomorrow); err != nil {
		t.Fatalf("SavePlan: %v", err)
	}
	if d := readActionDate(t, p.e, rock); d == nil || !d.Equal(tomorrow) {
		t.Fatalf("Roca nueva en el plan de mañana: action_date = %v, want %v", d, tomorrow)
	}
}
