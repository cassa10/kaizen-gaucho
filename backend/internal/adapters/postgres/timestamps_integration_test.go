//go:build integration

package postgres

import (
	"context"
	"testing"
	"time"

	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/dailyplan"
	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/identidad"
	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/inbox"
	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/kanban"
	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/settings"
	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/weeklyreview"
	"github.com/jackc/pgx/v5"
)

// lockRow toma el FOR UPDATE de la fila que cumple where (con $1, $2... de args) en otra transacción. Es lockProject para cualquier tabla: table y where son literales del test. Devuelve la transacción y su pid; el cleanup la suelta si el test corta antes.
func lockRow(t *testing.T, e *testEnv, table, where string, args ...any) (pgx.Tx, int32) {
	t.Helper()
	ctx := context.Background()
	tx, err := e.pool.Begin(ctx)
	if err != nil {
		t.Fatalf("abrir transacción: %v", err)
	}
	t.Cleanup(func() { _ = tx.Rollback(ctx) })
	var pid int32
	if err := tx.QueryRow(ctx, `SELECT pg_backend_pid()`).Scan(&pid); err != nil {
		t.Fatalf("leer pid: %v", err)
	}
	if _, err := tx.Exec(ctx, `SELECT 1 FROM `+table+` WHERE `+where+` FOR UPDATE`, args...); err != nil {
		t.Fatalf("bloquear %s: %v", table, err)
	}
	return tx, pid
}

// lockedCall corre call en su goroutine mientras holder tiene la fila bloqueada. Espera a que call entre a la cola del lock, lee con clock_timestamp() el instante en que suelta el bloqueo y hace rollback de holder. Devuelve ese instante y el error de call. Un deadline acota la espera: un método que no espera el lock falla en waitBlockedBy.
func lockedCall(t *testing.T, e *testEnv, holder pgx.Tx, holderPID int32, call func(context.Context) error) (time.Time, error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- call(ctx) }()
	waitBlockedBy(t, e, holderPID, 1)
	var releasedAt time.Time
	if err := holder.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&releasedAt); err != nil {
		t.Fatalf("leer clock_timestamp: %v", err)
	}
	if err := holder.Rollback(ctx); err != nil {
		t.Fatalf("soltar el bloqueo: %v", err)
	}
	select {
	case err := <-done:
		return releasedAt, err
	case <-ctx.Done():
		t.Fatalf("la llamada no terminó: %v", ctx.Err())
		return releasedAt, nil
	}
}

// sealAt lee un instante de sello de la base: la consulta devuelve una sola columna timestamptz.
func sealAt(t *testing.T, e *testEnv, query string, args ...any) time.Time {
	t.Helper()
	var at time.Time
	if err := e.pool.QueryRow(context.Background(), query, args...).Scan(&at); err != nil {
		t.Fatalf("leer sello: %v", err)
	}
	return at
}

// requireSealWindow afirma que todos los sellos son el mismo instante y que cae entre releasedAt (soltar el bloqueo) y after (la hora de la base leída después de la llamada). Un sello con now() (inicio de la transacción) o con el reloj de la app fijado antes del lock queda antes de releasedAt.
func requireSealWindow(t *testing.T, releasedAt, after time.Time, seals ...time.Time) {
	t.Helper()
	for _, s := range seals {
		if s.Before(releasedAt) || s.After(after) {
			t.Fatalf("sello %v fuera de [%v, %v]: want después de soltar el bloqueo y antes de la lectura posterior", s, releasedAt, after)
		}
		if !s.Equal(seals[0]) {
			t.Fatalf("sello %v distinto de %v: want un solo instante por escritura", s, seals[0])
		}
	}
}

// Cada prueba toma el bloqueo de la fila que el método escribe, en otra transacción, y corre el método mientras espera. El sello tiene que caer después de soltar el bloqueo: si el método lo toma antes de esperar, la prueba falla.

func TestSealsAfterLockMoveAction(t *testing.T) {
	e := newTestEnv(t)
	u := e.newUser(identidad.RoleMember)
	repo, segs := seededKanban(t, e, u.ID)
	computer := e.contextID(t, repo, u.ID, "computer")
	under := e.contextID(t, repo, u.ID, "under_10_min")
	action := newAction(t, e, u.ID, "mover", computer, segs[0].ID, nil)

	holder, pid := lockRow(t, e, "next_actions", "id = $1 AND user_id = $2", action, u.ID)
	releasedAt, err := lockedCall(t, e, holder, pid, func(c context.Context) error {
		return repo.MoveAction(c, u.ID, action, under, nil)
	})
	if err != nil {
		t.Fatalf("MoveAction: %v", err)
	}
	after := dbNow(t, e)
	requireSealWindow(t, releasedAt, after, sealAt(t, e, `SELECT updated_at FROM next_actions WHERE id = $1`, action))
}

func TestSealsAfterLockSetActionDay(t *testing.T) {
	e := newTestEnv(t)
	u := e.newUser(identidad.RoleMember)
	repo, segs := seededKanban(t, e, u.ID)
	computer := e.contextID(t, repo, u.ID, "computer")
	action := newAction(t, e, u.ID, "con fecha", computer, segs[0].ID, nil)

	day := time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC)
	holder, pid := lockRow(t, e, "next_actions", "id = $1 AND user_id = $2", action, u.ID)
	releasedAt, err := lockedCall(t, e, holder, pid, func(c context.Context) error {
		return repo.SetActionDay(c, u.ID, action, &day, nil, nil, "")
	})
	if err != nil {
		t.Fatalf("SetActionDay: %v", err)
	}
	after := dbNow(t, e)
	requireSealWindow(t, releasedAt, after, sealAt(t, e, `SELECT updated_at FROM next_actions WHERE id = $1`, action))
}

func TestSealsAfterLockSetSomeday(t *testing.T) {
	e := newTestEnv(t)
	u := e.newUser(identidad.RoleMember)
	repo, segs := seededKanban(t, e, u.ID)
	computer := e.contextID(t, repo, u.ID, "computer")
	action := newAction(t, e, u.ID, "algún día", computer, segs[0].ID, nil)

	holder, pid := lockRow(t, e, "next_actions", "id = $1 AND user_id = $2", action, u.ID)
	releasedAt, err := lockedCall(t, e, holder, pid, func(c context.Context) error {
		return repo.SetSomeday(c, u.ID, action, true)
	})
	if err != nil {
		t.Fatalf("SetSomeday: %v", err)
	}
	after := dbNow(t, e)
	requireSealWindow(t, releasedAt, after, sealAt(t, e, `SELECT updated_at FROM next_actions WHERE id = $1`, action))
}

func TestSealsAfterLockRescheduleReminder(t *testing.T) {
	e := newTestEnv(t)
	u := e.newUser(identidad.RoleMember)
	repo, segs := seededKanban(t, e, u.ID)
	computer := e.contextID(t, repo, u.ID, "computer")
	at := time.Date(2026, 12, 9, 15, 0, 0, 0, time.UTC)
	reminder := newReminder(t, e, u.ID, "Recordatorio", computer, segs[0].ID, nil, at, 24)

	holder, pid := lockRow(t, e, "next_actions", "id = $1 AND user_id = $2", reminder, u.ID)
	releasedAt, err := lockedCall(t, e, holder, pid, func(c context.Context) error {
		return repo.RescheduleReminder(c, u.ID, reminder, at.Add(time.Hour), 2)
	})
	if err != nil {
		t.Fatalf("RescheduleReminder: %v", err)
	}
	after := dbNow(t, e)
	requireSealWindow(t, releasedAt, after, sealAt(t, e, `SELECT updated_at FROM next_actions WHERE id = $1`, reminder))
}

func TestSealsAfterLockBatchDone(t *testing.T) {
	e := newTestEnv(t)
	u := e.newUser(identidad.RoleMember)
	repo, segs := seededKanban(t, e, u.ID)
	under := e.contextID(t, repo, u.ID, "under_10_min")
	action := newAction(t, e, u.ID, "rápida", under, segs[0].ID, nil)

	holder, pid := lockRow(t, e, "next_actions", "id = $1 AND user_id = $2", action, u.ID)
	releasedAt, err := lockedCall(t, e, holder, pid, func(c context.Context) error {
		return repo.BatchDone(c, u.ID, []string{action})
	})
	if err != nil {
		t.Fatalf("BatchDone: %v", err)
	}
	after := dbNow(t, e)
	requireSealWindow(t, releasedAt, after,
		sealAt(t, e, `SELECT done_at FROM next_actions WHERE id = $1`, action),
		sealAt(t, e, `SELECT updated_at FROM next_actions WHERE id = $1`, action))
}

func TestSealsAfterLockCompleteNextAction(t *testing.T) {
	e := newTestEnv(t)
	u := e.newUser(identidad.RoleMember)
	repo, segs := seededKanban(t, e, u.ID)
	computer := e.contextID(t, repo, u.ID, "computer")
	action := newAction(t, e, u.ID, "hacer", computer, segs[0].ID, nil)

	holder, pid := lockRow(t, e, "next_actions", "id = $1 AND user_id = $2", action, u.ID)
	releasedAt, err := lockedCall(t, e, holder, pid, func(c context.Context) error {
		_, err := repo.CompleteNextAction(c, u.ID, action)
		return err
	})
	if err != nil {
		t.Fatalf("CompleteNextAction: %v", err)
	}
	after := dbNow(t, e)
	requireSealWindow(t, releasedAt, after,
		sealAt(t, e, `SELECT done_at FROM next_actions WHERE id = $1`, action),
		sealAt(t, e, `SELECT updated_at FROM next_actions WHERE id = $1`, action))
}

// SavePlan espera en el upsert del plan: el ON CONFLICT toma la fila del plan del día, así que el bloqueo va sobre daily_plans.
func TestSealsAfterLockSavePlan(t *testing.T) {
	e := newTestEnv(t)
	p := newPlanEnv(t, e)
	a := p.action(t, "a")
	p.save(t, dailyplan.Plan{ID: e.newID(), Date: planDate, RockID: &a, Ritual: dailyplan.Ritual{Calendar: true}})

	holder, pid := lockRow(t, e, "daily_plans", "user_id = $1 AND plan_date = $2", p.user.ID, planDate)
	releasedAt, err := lockedCall(t, e, holder, pid, func(c context.Context) error {
		return p.repo.SavePlan(c, p.user.ID, dailyplan.Plan{ID: e.newID(), Date: planDate, RockID: &a, Ritual: dailyplan.Ritual{Calendar: true, NextActions: true}}, planActionDate)
	})
	if err != nil {
		t.Fatalf("SavePlan: %v", err)
	}
	after := dbNow(t, e)
	requireSealWindow(t, releasedAt, after, sealAt(t, e, `SELECT updated_at FROM daily_plans WHERE user_id = $1 AND plan_date = $2`, p.user.ID, planDate))
}

func TestSealsAfterLockUpdateContext(t *testing.T) {
	e := newTestEnv(t)
	u := e.newUser(identidad.RoleMember)
	repo, _ := seededKanban(t, e, u.ID)
	custom := newCustomContext(t, e, repo, u.ID, "Taller")

	holder, pid := lockRow(t, e, "contexts", "id = $1 AND user_id = $2", custom.ID, u.ID)
	releasedAt, err := lockedCall(t, e, holder, pid, func(c context.Context) error {
		return repo.UpdateContext(c, u.ID, custom.ID, ptr("Taller nuevo"), nil)
	})
	if err != nil {
		t.Fatalf("UpdateContext: %v", err)
	}
	after := dbNow(t, e)
	requireSealWindow(t, releasedAt, after, sealAt(t, e, `SELECT updated_at FROM contexts WHERE id = $1`, custom.ID))
}

func TestSealsAfterLockRenameSegment(t *testing.T) {
	e := newTestEnv(t)
	u := e.newUser(identidad.RoleMember)
	repo, segs := seededKanban(t, e, u.ID)

	holder, pid := lockRow(t, e, "segments", "id = $1 AND user_id = $2", segs[0].ID, u.ID)
	releasedAt, err := lockedCall(t, e, holder, pid, func(c context.Context) error {
		_, err := repo.RenameSegment(c, u.ID, segs[0].ID, "Renombrado")
		return err
	})
	if err != nil {
		t.Fatalf("RenameSegment: %v", err)
	}
	after := dbNow(t, e)
	requireSealWindow(t, releasedAt, after, sealAt(t, e, `SELECT updated_at FROM segments WHERE id = $1`, segs[0].ID))
}

// SaveFilters hace upsert sobre la fila de preferencias del usuario: la primera escritura la crea sin conflicto, la segunda espera el bloqueo de esa fila.
func TestSealsAfterLockSaveFilters(t *testing.T) {
	e := newTestEnv(t)
	u := e.newUser(identidad.RoleMember)
	repo, _ := seededKanban(t, e, u.ID)
	if err := repo.SaveFilters(context.Background(), u.ID, kanban.Filter{}); err != nil {
		t.Fatalf("SaveFilters inicial: %v", err)
	}

	holder, pid := lockRow(t, e, "user_settings", "user_id = $1", u.ID)
	releasedAt, err := lockedCall(t, e, holder, pid, func(c context.Context) error {
		return repo.SaveFilters(c, u.ID, kanban.Filter{ShowPaused: true})
	})
	if err != nil {
		t.Fatalf("SaveFilters: %v", err)
	}
	after := dbNow(t, e)
	requireSealWindow(t, releasedAt, after, sealAt(t, e, `SELECT updated_at FROM user_settings WHERE user_id = $1`, u.ID))
}

func TestSealsAfterLockSettingsSave(t *testing.T) {
	e := newTestEnv(t)
	u := e.newUser(identidad.RoleMember)
	repo := NewSettingsRepository(e.pool)
	if err := repo.Save(context.Background(), u.ID, settings.Settings{}, nil, nil); err != nil {
		t.Fatalf("Save inicial: %v", err)
	}

	url := "https://notebooklm.google.com/"
	holder, pid := lockRow(t, e, "user_settings", "user_id = $1", u.ID)
	releasedAt, err := lockedCall(t, e, holder, pid, func(c context.Context) error {
		return repo.Save(c, u.ID, settings.Settings{NotebookLMURL: &url}, nil, nil)
	})
	if err != nil {
		t.Fatalf("Save: %v", err)
	}
	after := dbNow(t, e)
	requireSealWindow(t, releasedAt, after, sealAt(t, e, `SELECT updated_at FROM user_settings WHERE user_id = $1`, u.ID))
}

// Upsert de una revisión existente espera en el ON CONFLICT, que toma la fila de weekly_reviews de esa semana.
func TestSealsAfterLockReviewUpsert(t *testing.T) {
	e := newTestEnv(t)
	u := e.newUser(identidad.RoleMember)
	repo := newWeeklyReviewRepo(e)
	if err := repo.Upsert(context.Background(), u.ID, weeklyreview.Review{ID: e.newID(), WeekStart: "2026-12-07", Goals: []weeklyreview.Goal{}}); err != nil {
		t.Fatalf("Upsert inicial: %v", err)
	}

	holder, pid := lockRow(t, e, "weekly_reviews", "user_id = $1 AND week_start = $2", u.ID, "2026-12-07")
	releasedAt, err := lockedCall(t, e, holder, pid, func(c context.Context) error {
		return repo.Upsert(c, u.ID, weeklyreview.Review{ID: e.newID(), WeekStart: "2026-12-07", Checklist: weeklyreview.Checklist{InboxEmpty: true}, Goals: []weeklyreview.Goal{}})
	})
	if err != nil {
		t.Fatalf("Upsert: %v", err)
	}
	after := dbNow(t, e)
	requireSealWindow(t, releasedAt, after, sealAt(t, e, `SELECT updated_at FROM weekly_reviews WHERE user_id = $1 AND week_start = $2`, u.ID, "2026-12-07"))
}

func TestSealsAfterLockUpdateTimezone(t *testing.T) {
	e := newTestEnv(t)
	u := e.newUser(identidad.RoleMember)

	holder, pid := lockRow(t, e, "users", "id = $1", u.ID)
	releasedAt, err := lockedCall(t, e, holder, pid, func(c context.Context) error {
		_, err := e.users.UpdateTimezone(c, u.ID, "Asia/Tokyo")
		return err
	})
	if err != nil {
		t.Fatalf("UpdateTimezone: %v", err)
	}
	after := dbNow(t, e)
	requireSealWindow(t, releasedAt, after, sealAt(t, e, `SELECT updated_at FROM users WHERE id = $1`, u.ID))
}

// UpdateLastLogin escribe last_login_at y updated_at con el mismo instante: los dos sellos se miran.
func TestSealsAfterLockUpdateLastLogin(t *testing.T) {
	e := newTestEnv(t)
	u := e.newUser(identidad.RoleMember)

	holder, pid := lockRow(t, e, "users", "id = $1", u.ID)
	releasedAt, err := lockedCall(t, e, holder, pid, func(c context.Context) error {
		return e.users.UpdateLastLogin(c, u.ID)
	})
	if err != nil {
		t.Fatalf("UpdateLastLogin: %v", err)
	}
	after := dbNow(t, e)
	requireSealWindow(t, releasedAt, after,
		sealAt(t, e, `SELECT last_login_at FROM users WHERE id = $1`, u.ID),
		sealAt(t, e, `SELECT updated_at FROM users WHERE id = $1`, u.ID))
}

// Rotate revoca el token viejo después de insertar el nuevo: el UPDATE del viejo es el que espera el bloqueo.
func TestSealsAfterLockRotate(t *testing.T) {
	e := newTestEnv(t)
	u := e.newUser(identidad.RoleMember)
	family := e.newID()
	old := e.newToken(u.ID, family, "hash-seal-old")
	if err := e.tokens.Insert(context.Background(), old); err != nil {
		t.Fatalf("Insert: %v", err)
	}
	next := e.newToken(u.ID, family, "hash-seal-next")

	holder, pid := lockRow(t, e, "refresh_tokens", "id = $1 AND user_id = $2", old.ID, u.ID)
	releasedAt, err := lockedCall(t, e, holder, pid, func(c context.Context) error {
		return e.tokens.Rotate(c, u.ID, old.ID, next)
	})
	if err != nil {
		t.Fatalf("Rotate: %v", err)
	}
	after := dbNow(t, e)
	requireSealWindow(t, releasedAt, after,
		sealAt(t, e, `SELECT revoked_at FROM refresh_tokens WHERE id = $1`, old.ID),
		sealAt(t, e, `SELECT updated_at FROM refresh_tokens WHERE id = $1`, old.ID),
		sealAt(t, e, `SELECT created_at FROM refresh_tokens WHERE id = $1`, next.ID),
		sealAt(t, e, `SELECT updated_at FROM refresh_tokens WHERE id = $1`, next.ID))
}

// RevokeFamily revoca dos tokens con un solo UPDATE: bloqueado uno, los dos quedan con el mismo sello, después de soltar el bloqueo.
func TestSealsAfterLockRevokeFamily(t *testing.T) {
	e := newTestEnv(t)
	u := e.newUser(identidad.RoleMember)
	family := e.newID()
	a := e.newToken(u.ID, family, "hash-seal-a")
	b := e.newToken(u.ID, family, "hash-seal-b")
	for _, tok := range []identidad.RefreshToken{a, b} {
		if err := e.tokens.Insert(context.Background(), tok); err != nil {
			t.Fatalf("Insert: %v", err)
		}
	}

	holder, pid := lockRow(t, e, "refresh_tokens", "id = $1", a.ID)
	releasedAt, err := lockedCall(t, e, holder, pid, func(c context.Context) error {
		return e.tokens.RevokeFamily(c, u.ID, family)
	})
	if err != nil {
		t.Fatalf("RevokeFamily: %v", err)
	}
	after := dbNow(t, e)
	requireSealWindow(t, releasedAt, after,
		sealAt(t, e, `SELECT revoked_at FROM refresh_tokens WHERE id = $1`, a.ID),
		sealAt(t, e, `SELECT updated_at FROM refresh_tokens WHERE id = $1`, a.ID),
		sealAt(t, e, `SELECT revoked_at FROM refresh_tokens WHERE id = $1`, b.ID),
		sealAt(t, e, `SELECT updated_at FROM refresh_tokens WHERE id = $1`, b.ID))
}

// Cerrar el proyecto con una acción abierta bloqueada por otra transacción: el cierre espera esa acción, y sus sellos y el del proyecto caen después de soltarla.
func TestSealsAfterLockUpdateProjectStatusOpenAction(t *testing.T) {
	e := newTestEnv(t)
	u := e.newUser(identidad.RoleMember)
	repo, segs := seededKanban(t, e, u.ID)
	computer := e.contextID(t, repo, u.ID, "computer")
	proj := newProject(t, e, u.ID, segs[0].ID)
	open := newAction(t, e, u.ID, "abierta", computer, segs[0].ID, proj)

	holder, pid := lockRow(t, e, "next_actions", "id = $1 AND user_id = $2", open, u.ID)
	releasedAt, err := lockedCall(t, e, holder, pid, func(c context.Context) error {
		_, err := repo.UpdateProjectStatus(c, u.ID, proj, inbox.ProjectArchived, true, nil)
		return err
	})
	if err != nil {
		t.Fatalf("UpdateProjectStatus: %v", err)
	}
	after := dbNow(t, e)
	requireSealWindow(t, releasedAt, after,
		sealAt(t, e, `SELECT done_at FROM next_actions WHERE id = $1`, open),
		sealAt(t, e, `SELECT updated_at FROM next_actions WHERE id = $1`, open),
		sealAt(t, e, `SELECT updated_at FROM projects WHERE id = $1`, proj))
}

// Procesar un ítem de la bandeja con su fila bloqueada: la acción nueva que se inserta después del UPDATE del ítem sella created_at y updated_at después de soltar el bloqueo.
func TestSealsAfterLockInboxProcess(t *testing.T) {
	e := newTestEnv(t)
	u := e.newUser(identidad.RoleMember)
	repo := seededRepo(t, e, u.ID)
	itemID := newInboxItem(t, e, u.ID, "Renovar el seguro")
	item, err := repo.FindItem(context.Background(), u.ID, itemID)
	if err != nil {
		t.Fatalf("FindItem: %v", err)
	}
	ctxRow := e.contextByCode(t, repo, u.ID, "computer")
	segs, _ := repo.ListSegments(context.Background(), u.ID)
	d, err := inbox.NewDecision("reminder", segs[1].ID, ctxRow.ID, "", "2026-12-15T10:30:00-03:00", nil, "")
	if err != nil {
		t.Fatalf("NewDecision: %v", err)
	}
	processed, err := item.Process(d, time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("Process dominio: %v", err)
	}
	chosen, err := repo.FindSegment(context.Background(), u.ID, d.SegmentID)
	if err != nil {
		t.Fatalf("FindSegment: %v", err)
	}
	na := d.NextAction(e.newID(), item, chosen, ctxRow)

	holder, pid := lockRow(t, e, "inbox_items", "id = $1 AND user_id = $2", itemID, u.ID)
	releasedAt, err := lockedCall(t, e, holder, pid, func(c context.Context) error {
		return repo.Process(c, processed, &na, nil, nil)
	})
	if err != nil {
		t.Fatalf("Process: %v", err)
	}
	after := dbNow(t, e)
	requireSealWindow(t, releasedAt, after,
		sealAt(t, e, `SELECT created_at FROM next_actions WHERE id = $1`, na.ID),
		sealAt(t, e, `SELECT updated_at FROM next_actions WHERE id = $1`, na.ID))
}

// Caso negativo: un UPDATE suelto con clock_timestamp() en el SET no sella después de la espera, porque el SET se calcula antes de esperar el bloqueo. Por eso la regla exige tomar el bloqueo antes y leer el instante después (ADR-0016).
func TestSealBareUpdateStaysStale(t *testing.T) {
	e := newTestEnv(t)
	u := e.newUser(identidad.RoleMember)

	holder, pid := lockRow(t, e, "users", "id = $1", u.ID)
	releasedAt, err := lockedCall(t, e, holder, pid, func(c context.Context) error {
		_, err := e.pool.Exec(c, `UPDATE users SET updated_at = clock_timestamp() WHERE id = $1`, u.ID)
		return err
	})
	if err != nil {
		t.Fatalf("UPDATE suelto: %v", err)
	}
	if seal := sealAt(t, e, `SELECT updated_at FROM users WHERE id = $1`, u.ID); !seal.Before(releasedAt) {
		t.Fatalf("updated_at = %v, want antes de soltar el bloqueo (%v): el SET se calcula antes de la espera", seal, releasedAt)
	}
}

// holdKeyShare toma FOR KEY SHARE sobre la fila que cumple sql: es el bloqueo que toma el INSERT de una FK hija sobre su fila padre. La transacción queda abierta hasta el cleanup. La consulta tiene que tocar exactamente una fila.
func holdKeyShare(t *testing.T, e *testEnv, sql string, args ...any) {
	t.Helper()
	ctx := context.Background()
	tx, err := e.pool.Begin(ctx)
	if err != nil {
		t.Fatalf("abrir transacción: %v", err)
	}
	t.Cleanup(func() { _ = tx.Rollback(ctx) })
	tag, err := tx.Exec(ctx, sql, args...)
	if err != nil {
		t.Fatalf("tomar FOR KEY SHARE: %v", err)
	}
	if tag.RowsAffected() != 1 {
		t.Fatalf("FOR KEY SHARE tocó %d filas, want 1", tag.RowsAffected())
	}
}

// Un prelock FOR NO KEY UPDATE no frena a los INSERT que solo referencian su fila por FK: esos toman FOR KEY SHARE, que choca con FOR UPDATE pero no con FOR NO KEY UPDATE. Con ese bloqueo abierto, cada método tiene que completar antes de 2 s; con FOR UPDATE, espera y vence el contexto.
func TestPrelockDoesNotBlockFKReferences(t *testing.T) {
	e := newTestEnv(t)
	u := e.newUser(identidad.RoleMember)
	repo, segs := seededKanban(t, e, u.ID)
	custom := newCustomContext(t, e, repo, u.ID, "Taller")

	cases := []struct {
		name string
		lock string
		args []any
		call func(context.Context) error
	}{
		{
			name: "UpdateContext",
			lock: `SELECT 1 FROM contexts WHERE id = $1 AND user_id = $2 FOR KEY SHARE`,
			args: []any{custom.ID, u.ID},
			call: func(c context.Context) error { return repo.UpdateContext(c, u.ID, custom.ID, ptr("Taller nuevo"), nil) },
		},
		{
			name: "RenameSegment",
			lock: `SELECT 1 FROM segments WHERE id = $1 AND user_id = $2 FOR KEY SHARE`,
			args: []any{segs[0].ID, u.ID},
			call: func(c context.Context) error {
				_, err := repo.RenameSegment(c, u.ID, segs[0].ID, "Trabajo nuevo")
				return err
			},
		},
		{
			name: "UpdateLastLogin",
			lock: `SELECT 1 FROM users WHERE id = $1 FOR KEY SHARE`,
			args: []any{u.ID},
			call: func(c context.Context) error { return e.users.UpdateLastLogin(c, u.ID) },
		},
		{
			name: "UpdateTimezone",
			lock: `SELECT 1 FROM users WHERE id = $1 FOR KEY SHARE`,
			args: []any{u.ID},
			call: func(c context.Context) error { _, err := e.users.UpdateTimezone(c, u.ID, "Asia/Tokyo"); return err },
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			holdKeyShare(t, e, tc.lock, tc.args...)
			wctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()
			if err := tc.call(wctx); err != nil {
				t.Fatalf("%s con FOR KEY SHARE abierto: %v", tc.name, err)
			}
		})
	}
}
