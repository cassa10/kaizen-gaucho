//go:build integration

package postgres

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/dailyplan"
	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/identidad"
	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/inbox"
	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/kanban"
	"github.com/cassa10/kaizen-gaucho/backend/internal/platform/ids"
	"github.com/jackc/pgx/v5"
)

// projectKept son las columnas del proyecto que editar y borrar no deben tocar, como jsonb para compararlas tal cual. Editar cambia título, descripción y updated_at, pero no esto.
func projectKept(t *testing.T, e *testEnv, userID, projectID string) string {
	t.Helper()
	var state string
	if err := e.pool.QueryRow(context.Background(),
		`SELECT jsonb_build_object('segment_id', segment_id, 'status', status, 'target_date', target_date, 'areas', ARRAY(SELECT area_id FROM project_areas WHERE project_id = projects.id ORDER BY area_id), 'goals', ARRAY(SELECT goal_id FROM project_goals WHERE project_id = projects.id ORDER BY goal_id), 'position', position)::text FROM projects WHERE id = $1 AND user_id = $2`,
		projectID, userID).Scan(&state); err != nil {
		t.Fatalf("leer proyecto: %v", err)
	}
	return state
}

// projectText son el título y la descripción del proyecto, y su updated_at.
func projectText(t *testing.T, e *testEnv, userID, projectID string) (string, time.Time) {
	t.Helper()
	var state string
	var updatedAt time.Time
	if err := e.pool.QueryRow(context.Background(),
		`SELECT jsonb_build_object('title', title, 'description', description)::text, updated_at FROM projects WHERE id = $1 AND user_id = $2`,
		projectID, userID).Scan(&state, &updatedAt); err != nil {
		t.Fatalf("leer título y descripción: %v", err)
	}
	return state, updatedAt
}

// actionState es la fila de una acción como jsonb, sin project_id: lo que borrar el proyecto no debe tocar.
func actionState(t *testing.T, e *testEnv, actionID string) string {
	t.Helper()
	var state string
	if err := e.pool.QueryRow(context.Background(),
		`SELECT jsonb_build_object('title', title, 'segment_id', segment_id, 'context_id', context_id, 'done', done, 'done_at', done_at, 'action_date', action_date, 'someday', someday, 'is_reminder', is_reminder, 'reminder_at', reminder_at, 'warn_before_hours', warn_before_hours, 'delegated_to', delegated_to, 'follow_up_date', follow_up_date, 'created_at', created_at, 'updated_at', updated_at)::text FROM next_actions WHERE id = $1`,
		actionID).Scan(&state); err != nil {
		t.Fatalf("leer acción: %v", err)
	}
	return state
}

// actionProject devuelve el proyecto de la acción directo en la base: nil si no tiene.
func actionProject(t *testing.T, e *testEnv, actionID string) *string {
	t.Helper()
	var projectID *string
	if err := e.pool.QueryRow(context.Background(), `SELECT project_id::text FROM next_actions WHERE id = $1`, actionID).Scan(&projectID); err != nil {
		t.Fatalf("leer proyecto de la acción: %v", err)
	}
	return projectID
}

// lockSettingsRow toma el FOR UPDATE de la fila de preferencias del usuario en una transacción que queda abierta hasta que el test la cierre. Devuelve la transacción y el pid de su sesión, como lockActions.
func lockSettingsRow(t *testing.T, e *testEnv, userID string) (pgx.Tx, int32) {
	t.Helper()
	ctx := context.Background()
	tx, err := e.pool.Begin(ctx)
	if err != nil {
		t.Fatalf("abrir transacción: %v", err)
	}
	t.Cleanup(func() { _ = tx.Rollback(ctx) }) // si el test corta antes, suelta el bloqueo
	var pid int32
	if err := tx.QueryRow(ctx, `SELECT pg_backend_pid()`).Scan(&pid); err != nil {
		t.Fatalf("leer pid: %v", err)
	}
	if _, err := tx.Exec(ctx, `SELECT 1 FROM user_settings WHERE user_id = $1 FOR UPDATE`, userID); err != nil {
		t.Fatalf("bloquear preferencias: %v", err)
	}
	return tx, pid
}

// Editar cambia título, descripción y updated_at, y nada más: estado, fechas, vínculo, segmento y posición quedan como estaban, en cualquier estado (RN-67).
func TestProjectEditChangesOnlyTextAndVersion(t *testing.T) {
	l := newLinkEnv(t)
	l.link(t, l.project, idList(l.area1), idList(l.goal1))
	if _, err := l.repo.UpdateProjectStatus(l.ctx, l.user, l.project, inbox.ProjectFuture, false, nil); err != nil {
		t.Fatalf("pasar a la Bolsa: %v", err)
	}
	if _, err := l.e.pool.Exec(l.ctx, `UPDATE projects SET target_date = $3 WHERE id = $2 AND user_id = $1`, l.user, l.project, dayStart(t, "2027-03-15")); err != nil {
		t.Fatalf("fijar fecha objetivo: %v", err)
	}
	for _, st := range []inbox.ProjectStatus{inbox.ProjectFuture, inbox.ProjectPaused, inbox.ProjectCompleted, inbox.ProjectArchived, inbox.ProjectActive} {
		if _, err := l.e.pool.Exec(l.ctx, `UPDATE projects SET status = $3 WHERE id = $2 AND user_id = $1`, l.user, l.project, string(st)); err != nil {
			t.Fatalf("fijar estado: %v", err)
		}
		title := "Título en " + string(st)
		kept := projectKept(t, l.e, l.user, l.project)
		text, textAt := projectText(t, l.e, l.user, l.project)
		p, err := l.repo.EditProject(l.ctx, l.user, l.project, title, strPtr("Descripción nueva"))
		if err != nil {
			t.Fatalf("EditProject en %s: %v", st, err)
		}
		if p.Title != title || p.Description == nil || *p.Description != "Descripción nueva" || p.Status != st {
			t.Fatalf("respuesta = %+v, want título y descripción nuevos y estado %s", p, st)
		}
		if got := projectKept(t, l.e, l.user, l.project); got != kept {
			t.Fatalf("en %s cambió estado, fechas, vínculo, segmento o posición:\nantes %s\ndespués %s", st, kept, got)
		}
		newText, newAt := projectText(t, l.e, l.user, l.project)
		if newText == text {
			t.Fatalf("en %s no cambió el título ni la descripción", st)
		}
		if !newAt.After(textAt) {
			t.Fatalf("en %s updated_at = %v, want posterior a %v", st, newAt, textAt)
		}
	}
	// Sin descripción se guarda NULL, no una cadena vacía.
	if _, err := l.repo.EditProject(l.ctx, l.user, l.project, "Sin descripción", nil); err != nil {
		t.Fatalf("quitar la descripción: %v", err)
	}
	var cleared bool
	if err := l.e.pool.QueryRow(l.ctx, `SELECT description IS NULL FROM projects WHERE id = $1`, l.project).Scan(&cleared); err != nil || !cleared {
		t.Fatalf("description IS NULL = %v (err %v), want true", cleared, err)
	}
}

// Un proyecto ajeno, inexistente o con id mal formado responde kanban.ErrNotFound (RN-19) y no cambia nada, ni al editarlo ni al borrarlo.
func TestProjectEditAndDeleteForeignIsNotFound(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	u := e.newUser(identidad.RoleMember)
	other := e.newUser(identidad.RoleMember)
	repo, _ := seededKanban(t, e, u.ID)
	_, otherSegs := seededKanban(t, e, other.ID)
	ajeno := newProject(t, e, other.ID, otherSegs[0].ID)
	textBefore, atBefore := projectText(t, e, other.ID, ajeno)
	for _, id := range []string{ajeno, e.newID(), "abc"} {
		if _, err := repo.EditProject(ctx, u.ID, id, "Robado", strPtr("Robada")); !errors.Is(err, kanban.ErrNotFound) {
			t.Fatalf("EditProject(%q): err = %v, want kanban.ErrNotFound", id, err)
		}
		if err := repo.DeleteProject(ctx, u.ID, id); !errors.Is(err, kanban.ErrNotFound) {
			t.Fatalf("DeleteProject(%q): err = %v, want kanban.ErrNotFound", id, err)
		}
	}
	if d, err := repo.FindProjectDetail(ctx, other.ID, ajeno); err != nil || d.Project.Title != "Proyecto de prueba" {
		t.Fatalf("proyecto ajeno = %+v, %v; want intacto", d.Project, err)
	}
	if text, at := projectText(t, e, other.ID, ajeno); text != textBefore || !at.Equal(atBefore) {
		t.Fatalf("proyecto ajeno cambió: %s (%v), antes %s (%v)", text, at, textBefore, atBefore)
	}
}

// Borrar el proyecto deja sus acciones con solo project_id en NULL: abiertas, hechas, delegadas, de Algún día y recordatorios conservan segmento, contexto, fechas y estado (RN-67).
func TestProjectDeleteKeepsItsActions(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	u := e.newUser(identidad.RoleMember)
	repo, segs := seededKanban(t, e, u.ID)
	seg := segs[0].ID
	computer := e.contextID(t, repo, u.ID, "computer")
	delegar := e.contextID(t, repo, u.ID, inbox.DelegateContextCode)
	proj := newProject(t, e, u.ID, seg)
	open := newAction(t, e, u.ID, "abierta", computer, seg, proj)
	setActionDate(t, e, open, dayStart(t, "2026-12-20"))
	done := newAction(t, e, u.ID, "hecha", computer, seg, proj)
	setDone(t, e, done)
	delegada := newAction(t, e, u.ID, "delegada", delegar, seg, proj)
	setDelegation(t, e, delegada, inbox.Delegation{To: "Ana", FollowUp: dayStart(t, "2026-12-22")})
	someday := newAction(t, e, u.ID, "algún día", computer, seg, proj)
	if err := repo.SetSomeday(ctx, u.ID, someday, true); err != nil {
		t.Fatalf("SetSomeday: %v", err)
	}
	reminder := newReminder(t, e, u.ID, "recordatorio", computer, seg, proj, time.Date(2027, 1, 5, 10, 0, 0, 0, time.UTC), 6)

	actions := []string{open, done, delegada, someday, reminder}
	before := make(map[string]string, len(actions))
	for _, id := range actions {
		before[id] = actionState(t, e, id)
	}
	if err := repo.DeleteProject(ctx, u.ID, proj); err != nil {
		t.Fatalf("DeleteProject: %v", err)
	}
	for _, id := range actions {
		if got := actionState(t, e, id); got != before[id] {
			t.Errorf("acción %s cambió:\nantes %s\ndespués %s", id, before[id], got)
		}
		if p := actionProject(t, e, id); p != nil {
			t.Errorf("acción %s sigue en el proyecto %s", id, *p)
		}
	}
}

// Las acciones del plan del día siguen en el plan, con el mismo id, después de borrar su proyecto (RN-67).
func TestProjectDeleteKeepsDailyPlanItems(t *testing.T) {
	p := newPlanEnv(t, newTestEnv(t))
	repo := NewKanbanRepository(p.e.pool, ids.Generator{})
	proj := newProject(t, p.e, p.user.ID, p.segID)
	inProject := newAction(t, p.e, p.user.ID, "del proyecto", p.ctxID, p.segID, proj)
	loose := p.action(t, "suelta")
	p.save(t, dailyplan.Plan{ID: p.e.newID(), Date: planDate, RockID: &inProject, SecondaryIDs: []string{loose}, Ritual: dailyplan.Ritual{Calendar: true}})
	before := p.get(t, planDate)

	if err := repo.DeleteProject(context.Background(), p.user.ID, proj); err != nil {
		t.Fatalf("DeleteProject: %v", err)
	}
	requirePlan(t, p.get(t, planDate), before)
}

// El filtro guardado pierde solo su proyecto: el segmento y mostrar en pausa quedan como estaban (RN-67).
func TestProjectDeleteClearsOnlyTheSavedFilterProject(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	u := e.newUser(identidad.RoleMember)
	repo, segs := seededKanban(t, e, u.ID)
	seg := segs[0].ID
	proj := newProject(t, e, u.ID, seg)
	if err := repo.SaveFilters(ctx, u.ID, kanban.Filter{SegmentID: &seg, ProjectID: &proj, ShowPaused: true}); err != nil {
		t.Fatalf("SaveFilters: %v", err)
	}
	if err := repo.DeleteProject(ctx, u.ID, proj); err != nil {
		t.Fatalf("DeleteProject: %v", err)
	}
	f, err := repo.Filters(ctx, u.ID)
	if err != nil || f.SegmentID == nil || *f.SegmentID != seg || f.ProjectID != nil || !f.ShowPaused {
		t.Fatalf("filtro = %+v, %v; want segmento %s, sin proyecto y mostrar en pausa", f, err, seg)
	}
}

// El historial de postergaciones se borra con el proyecto (RN-47, RN-67).
func TestProjectDeleteRemovesPostponements(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	u := e.newUser(identidad.RoleMember)
	repo, segs := seededKanban(t, e, u.ID)
	proj := newDatedProject(t, e, repo, u.ID, segs[0].ID, "2026-12-20")
	if _, err := repo.PostponeTargetDate(ctx, u.ID, proj, inbox.Postponement{ID: e.newID(), NewDate: dayStart(t, "2027-01-10"), Reason: "Se retrasó"}); err != nil {
		t.Fatalf("PostponeTargetDate: %v", err)
	}
	if n := countPostponements(t, e, proj, u.ID); n != 1 {
		t.Fatalf("postergaciones = %d, want 1", n)
	}
	if err := repo.DeleteProject(ctx, u.ID, proj); err != nil {
		t.Fatalf("DeleteProject: %v", err)
	}
	if n := countPostponements(t, e, proj, u.ID); n != 0 {
		t.Fatalf("postergaciones = %d, want 0 después de borrar el proyecto", n)
	}
}

// Borrar el proyecto no toca su área, su objetivo ni su segmento (RN-67).
func TestProjectDeleteKeepsAreaGoalAndSegment(t *testing.T) {
	l := newLinkEnv(t)
	l.link(t, l.project, idList(l.area1), idList(l.goal1))
	if err := l.repo.DeleteProject(l.ctx, l.user, l.project); err != nil {
		t.Fatalf("DeleteProject: %v", err)
	}
	for _, row := range []struct{ table, id string }{{"areas", l.area1}, {"goals", l.goal1}, {"segments", l.segments}} {
		var n int
		if err := l.e.pool.QueryRow(l.ctx, fmt.Sprintf(`SELECT count(*) FROM %s WHERE id = $1`, row.table), row.id).Scan(&n); err != nil || n != 1 {
			t.Fatalf("filas en %s con id %s = %d, %v; want 1", row.table, row.id, n, err)
		}
	}
}

// Las acciones de un proyecto En Pausa vuelven al tablero por defecto cuando el proyecto se borra (RN-46, RN-67).
func TestProjectDeleteReturnsPausedActionsToBoard(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	u := e.newUser(identidad.RoleMember)
	repo, segs := seededKanban(t, e, u.ID)
	seg := segs[0].ID
	proj := newProject(t, e, u.ID, seg)
	act := newAction(t, e, u.ID, "en pausa", e.contextID(t, repo, u.ID, "computer"), seg, proj)
	if _, err := repo.UpdateProjectStatus(ctx, u.ID, proj, inbox.ProjectPaused, false, nil); err != nil {
		t.Fatalf("pausar: %v", err)
	}
	board := func() []string {
		t.Helper()
		open, err := repo.OpenActions(ctx, u.ID, kanban.Filter{})
		if err != nil {
			t.Fatalf("OpenActions: %v", err)
		}
		return actionIDs(open)
	}
	if slices.Contains(board(), act) {
		t.Fatal("el tablero muestra una acción de un proyecto En Pausa")
	}
	if err := repo.DeleteProject(ctx, u.ID, proj); err != nil {
		t.Fatalf("DeleteProject: %v", err)
	}
	if !slices.Contains(board(), act) {
		t.Fatal("tras borrar el proyecto, la acción no vuelve al tablero")
	}
}

// Borrar el proyecto mientras se guarda el filtro del Kanban no se traba: los dos empiezan por la fila de preferencias. Con esa fila tomada, ambos esperan detrás del holder; al soltarla, terminan sin 40P01.
func TestProjectDeleteVsFilterSaveNoDeadlock(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	u := e.newUser(identidad.RoleMember)
	repo, segs := seededKanban(t, e, u.ID)
	seg := segs[0].ID
	proj := newProject(t, e, u.ID, seg)
	newAction(t, e, u.ID, "abierta", e.contextID(t, repo, u.ID, "computer"), seg, proj)
	filter := kanban.Filter{SegmentID: &seg, ProjectID: &proj}
	if err := repo.SaveFilters(ctx, u.ID, filter); err != nil {
		t.Fatalf("SaveFilters: %v", err)
	}

	holder, holderPID := lockSettingsRow(t, e, u.ID)
	wctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	deleteDone, saveDone := make(chan struct{}), make(chan struct{})
	var deleteErr, saveErr error
	go func() {
		defer close(deleteDone)
		deleteErr = repo.DeleteProject(wctx, u.ID, proj)
	}()
	go func() {
		defer close(saveDone)
		saveErr = repo.SaveFilters(wctx, u.ID, filter)
	}()
	waitBlockedBy(t, e, holderPID, 2)
	if err := holder.Rollback(wctx); err != nil {
		t.Fatalf("soltar el bloqueo: %v", err)
	}
	for _, done := range []chan struct{}{deleteDone, saveDone} {
		select {
		case <-done:
		case <-wctx.Done():
			t.Fatalf("una llamada no terminó: %v", wctx.Err())
		}
	}
	if deleteErr != nil {
		t.Fatalf("DeleteProject: %v", deleteErr)
	}
	// Si el guardado corre después del borrado, su proyecto ya no existe: la FK responde kanban.ErrNotFound.
	if saveErr != nil && !errors.Is(saveErr, kanban.ErrNotFound) {
		t.Fatalf("SaveFilters: %v, want nil o kanban.ErrNotFound", saveErr)
	}
	if f, err := repo.Filters(ctx, u.ID); err != nil || f.ProjectID != nil || f.SegmentID == nil || *f.SegmentID != seg {
		t.Fatalf("filtro = %+v, %v; want segmento %s y sin proyecto", f, err, seg)
	}
}

// Borrar el proyecto mientras un lote de Menos de 10 min toma sus mismas acciones no se traba: las dos esperan las acciones del holder y terminan sin 40P01 (RN-31, RN-67).
func TestProjectDeleteVsBatchDoneNoDeadlock(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	u := e.newUser(identidad.RoleMember)
	repo, segs := seededKanban(t, e, u.ID)
	seg := segs[0].ID
	under := e.contextID(t, repo, u.ID, "under_10_min")
	proj := newProject(t, e, u.ID, seg)
	// Ids descendentes, insertados en ese orden: el heap no coincide con el orden por id, como en TestKanbanCloseProjectVsBatchDoneNoDeadlock. Así el SET NULL de la FK, si no pidiera las filas por id, se cruzaría con el lote.
	actions := []string{e.newID(), e.newID(), e.newID(), e.newID()}
	slices.Sort(actions)
	slices.Reverse(actions)
	for _, id := range actions {
		if _, err := e.pool.Exec(ctx,
			`INSERT INTO next_actions (id, user_id, title, context_id, segment_id, project_id) VALUES ($1, $2, 'rápida', $3, $4, $5)`,
			id, u.ID, under, seg, proj); err != nil {
			t.Fatalf("insertar acción: %v", err)
		}
	}

	holder, holderPID := lockActions(t, e, u.ID, actions)
	wctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	deleteDone, batchDone := make(chan struct{}), make(chan struct{})
	var deleteErr, batchErr error
	go func() {
		defer close(deleteDone)
		deleteErr = repo.DeleteProject(wctx, u.ID, proj)
	}()
	go func() {
		defer close(batchDone)
		batchErr = repo.BatchDone(wctx, u.ID, actions)
	}()
	waitBlockedBy(t, e, holderPID, 2)
	if err := holder.Rollback(wctx); err != nil {
		t.Fatalf("soltar el bloqueo: %v", err)
	}
	for _, done := range []chan struct{}{deleteDone, batchDone} {
		select {
		case <-done:
		case <-wctx.Done():
			t.Fatalf("una llamada no terminó: %v", wctx.Err())
		}
	}
	if deleteErr != nil {
		t.Fatalf("DeleteProject: %v", deleteErr)
	}
	if batchErr != nil {
		t.Fatalf("BatchDone: %v", batchErr)
	}
	for _, id := range actions {
		if done, _, _ := readAction(t, e, id); !done {
			t.Fatalf("acción %s sin hacer, want hecha por el lote", id)
		}
		if p := actionProject(t, e, id); p != nil {
			t.Fatalf("acción %s sigue en el proyecto %s", id, *p)
		}
	}
}
