//go:build integration

package postgres

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	kanbansvc "github.com/cassa10/kaizen-gaucho/backend/internal/app/kanban"
	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/identidad"
	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/inbox"
	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/kanban"
	"github.com/cassa10/kaizen-gaucho/backend/internal/platform/clock"
	"github.com/cassa10/kaizen-gaucho/backend/internal/platform/ids"
	"github.com/cassa10/kaizen-gaucho/backend/internal/ports/inbound"
	"github.com/cassa10/kaizen-gaucho/backend/migrations"
	"github.com/jackc/pgx/v5"
)

// countPostponements cuenta las filas del historial del proyecto del usuario: las pruebas afirman que un pedido rechazado no escribió nada.
func countPostponements(t *testing.T, e *testEnv, projectID, userID string) int {
	t.Helper()
	var n int
	if err := e.pool.QueryRow(context.Background(), `SELECT count(*) FROM project_postponements WHERE project_id = $1 AND user_id = $2`, projectID, userID).Scan(&n); err != nil {
		t.Fatalf("contar postergaciones: %v", err)
	}
	return n
}

// newDatedProject inserta un proyecto del usuario con fecha objetivo: el inicio de ese día en su zona (ADR-0014).
func newDatedProject(t *testing.T, e *testEnv, repo KanbanRepository, userID, segmentID, day string) string {
	t.Helper()
	id, target := e.newID(), dayStart(t, day)
	if err := repo.InsertProject(context.Background(), inbox.Project{ID: id, UserID: userID, SegmentID: segmentID, Title: "Con fecha", Status: inbox.ProjectActive, TargetDate: &target}); err != nil {
		t.Fatalf("InsertProject: %v", err)
	}
	return id
}

// lockProject toma el FOR UPDATE del proyecto del usuario en una transacción que queda abierta hasta que el test la cierre. Devuelve la transacción y el pid de su sesión, para contar a las sesiones que esperan por ella.
func lockProject(t *testing.T, e *testEnv, userID, projectID string) (pgx.Tx, int32) {
	t.Helper()
	ctx := context.Background()
	tx, err := e.pool.Begin(ctx)
	if err != nil {
		t.Fatalf("abrir transacción: %v", err)
	}
	t.Cleanup(func() { _ = tx.Rollback(ctx) }) // si el test corta antes, suelta el bloqueo: si no, el DELETE del usuario se colgaría
	var pid int32
	if err := tx.QueryRow(ctx, `SELECT pg_backend_pid()`).Scan(&pid); err != nil {
		t.Fatalf("leer pid: %v", err)
	}
	if _, err := tx.Exec(ctx, `SELECT 1 FROM projects WHERE id = $1 AND user_id = $2 FOR UPDATE`, projectID, userID); err != nil {
		t.Fatalf("bloquear proyecto: %v", err)
	}
	return tx, pid
}

// queuedBehind cuenta las sesiones de esta corrida que esperan detrás de holderPID, directa o indirectamente. Mira pg_stat_activity filtrado por testAppName y por la base actual. La cola es recursiva: la segunda en esperar tiene como bloqueador a la primera, no al holder.
func queuedBehind(ctx context.Context, t *testing.T, e *testEnv, holderPID int32) int {
	t.Helper()
	var waiting int
	if err := e.pool.QueryRow(ctx,
		`WITH RECURSIVE queue AS (SELECT pid FROM pg_stat_activity WHERE datname = current_database() AND application_name = $2 AND wait_event_type = 'Lock' AND $1 = ANY(pg_blocking_pids(pid)) UNION SELECT a.pid FROM pg_stat_activity a JOIN queue q ON q.pid = ANY(pg_blocking_pids(a.pid)) WHERE a.datname = current_database() AND a.application_name = $2 AND a.wait_event_type = 'Lock') SELECT count(*) FROM queue`, holderPID, testAppName).Scan(&waiting); err != nil {
		t.Fatalf("contar sesiones bloqueadas: %v", err)
	}
	return waiting
}

// waitBlockedBy espera a que n sesiones de esta corrida esperen detrás de holderPID (queuedBehind). Entre consultas duerme 5 ms; el deadline del contexto corta la espera.
func waitBlockedBy(t *testing.T, e *testEnv, holderPID int32, n int) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	for {
		waiting := queuedBehind(ctx, t, e, holderPID)
		if waiting >= n {
			return
		}
		select {
		case <-ctx.Done():
			t.Fatalf("sesiones bloqueadas = %d, want %d: %v", waiting, n, ctx.Err())
		case <-time.After(5 * time.Millisecond):
		}
	}
}

// runQueued corre cada llamada en su goroutine con el proyecto del usuario bloqueado por una transacción abierta. Lanza cada llamada cuando waitBlockedBy ve esperando a las anteriores, así que al soltar el lock están todas en la cola del FOR UPDATE. El orden de los argumentos fija el encolado, no el otorgamiento: qué llamada recibe el lock primero lo decide Postgres, y los tests no lo asumen. releasedAt es el instante en que suelta el bloqueo (clock_timestamp() antes del rollback). Devuelve el error de cada llamada, en el orden de los argumentos, y ese instante. Un deadline acota la espera: un colgado falla el test en vez de colgarlo.
func runQueued(t *testing.T, e *testEnv, userID, projectID string, calls ...func(context.Context) error) ([]error, time.Time) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	holder, holderPID := lockProject(t, e, userID, projectID)
	errs := make([]error, len(calls))
	done := make(chan struct{}, len(calls))
	for i, call := range calls {
		go func() {
			errs[i] = call(ctx)
			done <- struct{}{}
		}()
		waitBlockedBy(t, e, holderPID, i+1)
	}
	var releasedAt time.Time
	if err := holder.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&releasedAt); err != nil {
		t.Fatalf("leer clock_timestamp: %v", err)
	}
	if err := holder.Rollback(ctx); err != nil {
		t.Fatalf("soltar el bloqueo: %v", err)
	}
	for range calls {
		select {
		case <-done:
		case <-ctx.Done():
			t.Fatalf("una llamada no terminó: %v", ctx.Err())
		}
	}
	return errs, releasedAt
}

// requireNil afirma que ninguna llamada de runQueued falló.
func requireNil(t *testing.T, errs []error) {
	t.Helper()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("llamada %d: %v", i, err)
		}
	}
}

// requireSealedAfter afirma que cada postergación se selló después de soltar el bloqueo, no al abrir la transacción, y que updated_at del proyecto quedó con el instante de la última.
func requireSealedAfter(t *testing.T, e *testEnv, userID, projectID string, ps []inbox.Postponement, releasedAt time.Time) {
	t.Helper()
	if len(ps) == 0 {
		t.Fatalf("sin postergaciones para mirar el sellado")
	}
	for _, p := range ps {
		if p.PostponedAt.IsZero() || !p.PostponedAt.After(releasedAt) {
			t.Fatalf("postergación %s sellada en %v, want después de soltar el bloqueo (%v)", p.ID, p.PostponedAt, releasedAt)
		}
	}
	var updatedAt time.Time
	if err := e.pool.QueryRow(context.Background(), `SELECT updated_at FROM projects WHERE id = $1 AND user_id = $2`, projectID, userID).Scan(&updatedAt); err != nil {
		t.Fatalf("leer updated_at: %v", err)
	}
	if last := ps[len(ps)-1]; !updatedAt.Equal(last.PostponedAt) {
		t.Fatalf("updated_at = %v, want %v (el sellado de la última postergación)", updatedAt, last.PostponedAt)
	}
}

// Postergar la fecha objetivo (RN-47) guarda la postergación y cambia target_date en una transacción: el detalle la lista por seq; un rechazo no escribe nada; lo ajeno responde 404 (RN-19).
func TestKanbanPostponeTargetDate(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	u := e.newUser(identidad.RoleMember)
	other := e.newUser(identidad.RoleMember)
	repo, segs := seededKanban(t, e, u.ID)
	_, otherSegs := seededKanban(t, e, other.ID)
	// El instante de la postergación lo sella la base (#112): el reloj del servicio no interviene.
	svc := kanbansvc.NewService(repo, ids.Generator{}, clock.Fake{T: time.Date(2026, 12, 9, 15, 0, 0, 0, time.UTC)})
	// requireUntouched afirma que el proyecto sigue con esa fecha objetivo (vacía: sin fecha) y sin postergaciones.
	requireUntouched := func(t *testing.T, userID, projectID, day string) {
		t.Helper()
		d, err := repo.FindProjectDetail(ctx, userID, projectID)
		if err != nil {
			t.Fatalf("FindProjectDetail: %v", err)
		}
		switch {
		case day == "" && d.Project.TargetDate != nil:
			t.Fatalf("fecha objetivo = %v, want sin fecha", d.Project.TargetDate)
		case day != "" && (d.Project.TargetDate == nil || !d.Project.TargetDate.Equal(dayStart(t, day))):
			t.Fatalf("fecha objetivo = %v, want %s sin cambios", d.Project.TargetDate, day)
		}
		if len(d.Postponements) != 0 || countPostponements(t, e, projectID, userID) != 0 {
			t.Fatalf("postergaciones = %+v, want ninguna", d.Postponements)
		}
	}

	proj := newDatedProject(t, e, repo, u.ID, segs[0].ID, "2026-12-20")
	var firstID, secondID string

	t.Run("guarda la postergación, cambia la fecha objetivo y la devuelve con la fecha anterior", func(t *testing.T) {
		got, err := svc.PostponeTargetDate(ctx, u.ID, proj, "2026-12-31", "  Se retrasó el proveedor  ")
		if err != nil {
			t.Fatalf("PostponeTargetDate: %v", err)
		}
		firstID = got.ID
		if got.ID == "" || !got.PreviousDate.Equal(dayStart(t, "2026-12-20")) || !got.NewDate.Equal(dayStart(t, "2026-12-31")) || got.Reason != "Se retrasó el proveedor" || got.PostponedAt.IsZero() {
			t.Fatalf("postergación = %+v, want de 2026-12-20 a 2026-12-31, motivo recortado y PostponedAt sellado", got)
		}
		d, err := repo.FindProjectDetail(ctx, u.ID, proj)
		if err != nil {
			t.Fatalf("FindProjectDetail: %v", err)
		}
		if d.Project.TargetDate == nil || !d.Project.TargetDate.Equal(dayStart(t, "2026-12-31")) {
			t.Fatalf("fecha objetivo = %v, want 2026-12-31", d.Project.TargetDate)
		}
		if len(d.Postponements) != 1 {
			t.Fatalf("postergaciones = %+v, want una", d.Postponements)
		}
		p := d.Postponements[0]
		if p.ID != got.ID || !p.PreviousDate.Equal(got.PreviousDate) || !p.NewDate.Equal(got.NewDate) || p.Reason != got.Reason || !p.PostponedAt.Equal(got.PostponedAt) {
			t.Fatalf("postergación leída = %+v, want %+v", p, got)
		}
	})

	t.Run("la segunda parte de la fecha que dejó la primera y el detalle las lista de la más vieja a la más nueva", func(t *testing.T) {
		got, err := svc.PostponeTargetDate(ctx, u.ID, proj, "2027-01-15", "Faltó presupuesto")
		if err != nil {
			t.Fatalf("PostponeTargetDate: %v", err)
		}
		secondID = got.ID
		if !got.PreviousDate.Equal(dayStart(t, "2026-12-31")) || !got.NewDate.Equal(dayStart(t, "2027-01-15")) {
			t.Fatalf("postergación = %+v, want de 2026-12-31 a 2027-01-15", got)
		}
		d, err := repo.FindProjectDetail(ctx, u.ID, proj)
		if err != nil {
			t.Fatalf("FindProjectDetail: %v", err)
		}
		if len(d.Postponements) != 2 || d.Postponements[0].ID != firstID || d.Postponements[1].ID != secondID {
			t.Fatalf("postergaciones = %+v, want %s y %s en ese orden", d.Postponements, firstID, secondID)
		}
		if d.Project.TargetDate == nil || !d.Project.TargetDate.Equal(dayStart(t, "2027-01-15")) {
			t.Fatalf("fecha objetivo = %v, want 2027-01-15", d.Project.TargetDate)
		}
	})

	t.Run("la misma fecha o una anterior: ErrInvalidPostponementDate y no escribe nada", func(t *testing.T) {
		p := newDatedProject(t, e, repo, u.ID, segs[0].ID, "2026-12-20")
		for _, day := range []string{"2026-12-20", "2026-12-19"} {
			if _, err := svc.PostponeTargetDate(ctx, u.ID, p, day, "Motivo"); !errors.Is(err, kanban.ErrInvalidPostponementDate) {
				t.Fatalf("fecha %s: err = %v, want kanban.ErrInvalidPostponementDate", day, err)
			}
		}
		requireUntouched(t, u.ID, p, "2026-12-20")
	})

	t.Run("sin fecha objetivo: ErrNoTargetDate y no escribe nada", func(t *testing.T) {
		p := newProject(t, e, u.ID, segs[0].ID)
		if _, err := svc.PostponeTargetDate(ctx, u.ID, p, "2026-12-31", "Motivo"); !errors.Is(err, kanban.ErrNoTargetDate) {
			t.Fatalf("err = %v, want kanban.ErrNoTargetDate", err)
		}
		requireUntouched(t, u.ID, p, "")
	})

	t.Run("proyecto ajeno, inexistente o id que no es uuid: ErrProjectNotFound y no cambia nada (RN-19)", func(t *testing.T) {
		mine := newDatedProject(t, e, repo, u.ID, segs[0].ID, "2026-12-20")
		theirs := newDatedProject(t, e, repo, other.ID, otherSegs[0].ID, "2026-12-20")
		// El otro usuario pide sobre mi proyecto, y yo sobre el suyo.
		if _, err := svc.PostponeTargetDate(ctx, other.ID, mine, "2026-12-31", "Motivo"); !errors.Is(err, inbox.ErrProjectNotFound) {
			t.Fatalf("proyecto ajeno (mío visto por el otro): err = %v, want inbox.ErrProjectNotFound", err)
		}
		for _, id := range []string{theirs, e.newID(), "no-es-un-uuid"} {
			if _, err := svc.PostponeTargetDate(ctx, u.ID, id, "2026-12-31", "Motivo"); !errors.Is(err, inbox.ErrProjectNotFound) {
				t.Fatalf("proyecto %q: err = %v, want inbox.ErrProjectNotFound", id, err)
			}
		}
		requireUntouched(t, u.ID, mine, "2026-12-20")
		requireUntouched(t, other.ID, theirs, "2026-12-20")
	})

	t.Run("el historial de un proyecto no se ve desde otro usuario", func(t *testing.T) {
		if _, err := repo.FindProjectDetail(ctx, other.ID, proj); !errors.Is(err, kanban.ErrNotFound) {
			t.Fatalf("err = %v, want kanban.ErrNotFound", err)
		}
	})

	t.Run("la base exige un motivo con texto, una fecha nueva posterior y un proyecto del mismo usuario", func(t *testing.T) {
		p := newDatedProject(t, e, repo, u.ID, segs[0].ID, "2026-12-20")
		// insert guarda la fecha nueva a days días de la anterior (now()).
		insert := func(userID, reason string, days int) error {
			_, err := e.pool.Exec(ctx,
				`INSERT INTO project_postponements (id, user_id, project_id, previous_date, new_date, reason) VALUES ($1, $2, $3, now(), now() + make_interval(days => $5), $4)`,
				e.newID(), userID, p, reason, days)
			return err
		}
		if err := insert(u.ID, "   ", 1); err == nil {
			t.Fatalf("la base aceptó un motivo en blanco")
		}
		for _, days := range []int{0, -1} {
			if err := insert(u.ID, "Motivo", days); !violates(err, "23514", "project_postponements_dates_order") {
				t.Fatalf("fecha nueva a %d días: err = %v, want violación de project_postponements_dates_order", days, err)
			}
		}
		if err := insert(other.ID, "Motivo", 1); !isForeignKeyViolation(err) {
			t.Fatalf("err = %v, want violación de la FK compuesta con el proyecto de otro usuario", err)
		}
		if err := insert(u.ID, "Motivo", 1); err != nil {
			t.Fatalf("insertar postergación válida: %v", err)
		}
	})

	t.Run("borrar el proyecto borra su historial", func(t *testing.T) {
		if n := countPostponements(t, e, proj, u.ID); n != 2 {
			t.Fatalf("postergaciones = %d, want 2 antes de borrar", n)
		}
		if _, err := e.pool.Exec(ctx, `DELETE FROM projects WHERE id = $1 AND user_id = $2`, proj, u.ID); err != nil {
			t.Fatalf("borrar proyecto: %v", err)
		}
		if n := countPostponements(t, e, proj, u.ID); n != 0 {
			t.Fatalf("postergaciones = %d, want 0 tras borrar el proyecto", n)
		}
	})
}

// Dos postergaciones con la misma nueva fecha, a la vez (RN-47): la que reciba el FOR UPDATE primero guarda; la otra compara con la fecha que dejó la primera y responde ErrInvalidPostponementDate, en cualquier orden. Queda una sola fila en el historial.
func TestKanbanPostponeTargetDateSameDateConcurrent(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	u := e.newUser(identidad.RoleMember)
	repo, segs := seededKanban(t, e, u.ID)
	svc := kanbansvc.NewService(repo, ids.Generator{}, clock.Fake{T: time.Date(2026, 12, 9, 15, 0, 0, 0, time.UTC)})
	proj := newDatedProject(t, e, repo, u.ID, segs[0].ID, "2026-12-20")
	post := func(reason string) func(context.Context) error {
		return func(c context.Context) error {
			_, err := svc.PostponeTargetDate(c, u.ID, proj, "2027-01-10", reason)
			return err
		}
	}

	errs, releasedAt := runQueued(t, e, u.ID, proj, post("Motivo uno"), post("Motivo dos"))
	wins := 0
	for _, err := range errs {
		switch {
		case err == nil:
			wins++
		case !errors.Is(err, kanban.ErrInvalidPostponementDate):
			t.Fatalf("err = %v, want nil o kanban.ErrInvalidPostponementDate", err)
		}
	}
	if wins != 1 {
		t.Fatalf("postergaciones que pasaron = %d, want 1", wins)
	}
	if n := countPostponements(t, e, proj, u.ID); n != 1 {
		t.Fatalf("postergaciones = %d, want 1", n)
	}
	d, err := repo.FindProjectDetail(ctx, u.ID, proj)
	if err != nil {
		t.Fatalf("FindProjectDetail: %v", err)
	}
	if d.Project.TargetDate == nil || !d.Project.TargetDate.Equal(dayStart(t, "2027-01-10")) {
		t.Fatalf("fecha objetivo = %v, want 2027-01-10", d.Project.TargetDate)
	}
	requireSealedAfter(t, e, u.ID, proj, d.Postponements, releasedAt)
}

// Dos postergaciones seguidas y después un salto de NTP hacia atrás: la segunda queda con created_at anterior a la primera. El detalle sale en el orden en que se hicieron (seq), no por el reloj (RN-47).
func TestKanbanPostponementsOrderSurvivesClockJump(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	u := e.newUser(identidad.RoleMember)
	repo, segs := seededKanban(t, e, u.ID)
	svc := kanbansvc.NewService(repo, ids.Generator{}, clock.Fake{T: time.Date(2026, 12, 9, 15, 0, 0, 0, time.UTC)})
	proj := newDatedProject(t, e, repo, u.ID, segs[0].ID, "2026-12-20")

	first, err := svc.PostponeTargetDate(ctx, u.ID, proj, "2026-12-31", "Primera")
	if err != nil {
		t.Fatalf("primera postergación: %v", err)
	}
	second, err := svc.PostponeTargetDate(ctx, u.ID, proj, "2027-01-15", "Segunda")
	if err != nil {
		t.Fatalf("segunda postergación: %v", err)
	}
	// Simula el salto de NTP: la segunda queda con created_at menor que la primera.
	if _, err := e.pool.Exec(ctx, `UPDATE project_postponements SET created_at = $3 WHERE id = $1 AND user_id = $2`, second.ID, u.ID, first.PostponedAt.Add(-time.Hour)); err != nil {
		t.Fatalf("forzar created_at de la segunda: %v", err)
	}

	d, err := repo.FindProjectDetail(ctx, u.ID, proj)
	if err != nil {
		t.Fatalf("FindProjectDetail: %v", err)
	}
	if len(d.Postponements) != 2 || d.Postponements[0].ID != first.ID || d.Postponements[1].ID != second.ID {
		t.Fatalf("postergaciones = %+v, want %s y %s en el orden en que se hicieron", d.Postponements, first.ID, second.ID)
	}
}

// Dos postergaciones crecientes, a la vez (RN-47). Postgres no fija quién recibe el lock primero, así que valen los dos órdenes. La mayor siempre pasa: la fecha que ve al bloquear es la original o la menor, y las dos son anteriores. La menor puede responder ErrInvalidPostponementDate si su turno llega después de la mayor, y entonces no escribe. El camino en que la menor pasa lo cubren TestKanbanPostponeTargetDate y TestKanbanPostponementsOrderSurvivesClockJump, que encadenan dos postergaciones sin concurrencia. Lo guardado, ordenado por seq, queda ordenado por new_date, y target_date es la mayor.
func TestKanbanPostponeTargetDateOrderConcurrent(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	u := e.newUser(identidad.RoleMember)
	repo, segs := seededKanban(t, e, u.ID)
	svc := kanbansvc.NewService(repo, ids.Generator{}, clock.Fake{T: time.Date(2026, 12, 9, 15, 0, 0, 0, time.UTC)})
	days := []string{"2027-01-10", "2027-01-20"} // la menor y la mayor
	// run encola las dos postergaciones en el orden dado, sobre un proyecto nuevo, y afirma los invariantes.
	run := func(t *testing.T, first, second string) {
		proj := newDatedProject(t, e, repo, u.ID, segs[0].ID, "2026-12-20")
		post := func(day string) func(context.Context) error {
			return func(c context.Context) error {
				_, err := svc.PostponeTargetDate(c, u.ID, proj, day, "Motivo")
				return err
			}
		}

		errs, releasedAt := runQueued(t, e, u.ID, proj, post(first), post(second))
		byDay := map[string]error{first: errs[0], second: errs[1]}
		successes := 0
		for _, err := range errs {
			switch {
			case err == nil:
				successes++
			case !errors.Is(err, kanban.ErrInvalidPostponementDate):
				t.Fatalf("err = %v, want nil o kanban.ErrInvalidPostponementDate", err)
			}
		}
		if byDay[days[1]] != nil {
			t.Fatalf("la mayor fecha: err = %v, want nil", byDay[days[1]])
		}
		d, err := repo.FindProjectDetail(ctx, u.ID, proj)
		if err != nil {
			t.Fatalf("FindProjectDetail: %v", err)
		}
		if len(d.Postponements) != successes {
			t.Fatalf("postergaciones guardadas = %d, want %d (las que pasaron)", len(d.Postponements), successes)
		}
		// El detalle sale por seq: cada postergación parte de la fecha que dejó la anterior, y es posterior en fecha.
		for i := 1; i < len(d.Postponements); i++ {
			prev, cur := d.Postponements[i-1], d.Postponements[i]
			if !cur.NewDate.After(prev.NewDate) || !cur.PreviousDate.Equal(prev.NewDate) {
				t.Fatalf("historial fuera de orden: %+v antes que %+v; want new_date creciente y previous_date igual a la new_date anterior", prev, cur)
			}
		}
		if d.Project.TargetDate == nil || !d.Project.TargetDate.Equal(dayStart(t, days[1])) {
			t.Fatalf("fecha objetivo = %v, want %s, la mayor", d.Project.TargetDate, days[1])
		}
		requireSealedAfter(t, e, u.ID, proj, d.Postponements, releasedAt)
	}
	t.Run("la menor encolada primero", func(t *testing.T) { run(t, days[0], days[1]) })
	t.Run("la mayor encolada primero", func(t *testing.T) { run(t, days[1], days[0]) })
}

// Pausar y cerrar sellan updated_at con clock_timestamp() después del FOR UPDATE, y cerrar también done_at de las acciones que cierra. El reloj de la app (9 de diciembre de 2026, fijo en el servicio) no entra: el sello queda después de soltar el bloqueo (runQueued).
func TestKanbanUpdateProjectStatusSealsAfterLock(t *testing.T) {
	e := newTestEnv(t)
	u := e.newUser(identidad.RoleMember)
	repo, segs := seededKanban(t, e, u.ID)
	svc := kanbansvc.NewService(repo, ids.Generator{}, clock.Fake{T: time.Date(2026, 12, 9, 15, 0, 0, 0, time.UTC)})
	computer := e.contextID(t, repo, u.ID, "computer")
	update := func(proj string, to inbox.ProjectStatus, closeOpen bool) func(context.Context) error {
		return func(c context.Context) error {
			_, err := svc.UpdateProjectStatus(c, u.ID, proj, to, closeOpen, nil)
			return err
		}
	}

	t.Run("pausa: updated_at después de soltar el bloqueo", func(t *testing.T) {
		proj := newProject(t, e, u.ID, segs[0].ID)
		errs, releasedAt := runQueued(t, e, u.ID, proj, update(proj, inbox.ProjectPaused, false))
		requireNil(t, errs)
		if _, updatedAt, _ := projectState(t, e, repo, u.ID, proj); updatedAt.Before(releasedAt) {
			t.Fatalf("updated_at = %v, want >= %v (después de soltar el bloqueo)", updatedAt, releasedAt)
		}
	})

	t.Run("cierre: done_at y updated_at de la acción y del proyecto después de soltar el bloqueo", func(t *testing.T) {
		proj := newProject(t, e, u.ID, segs[0].ID)
		open := newAction(t, e, u.ID, "abierta", computer, segs[0].ID, proj)
		errs, releasedAt := runQueued(t, e, u.ID, proj, update(proj, inbox.ProjectArchived, true))
		requireNil(t, errs)
		after := dbNow(t, e)
		done, doneAt, _ := readAction(t, e, open)
		if !done || doneAt.Before(releasedAt) || doneAt.After(after) {
			t.Fatalf("acción: done = %v, done_at = %v, want true y entre %v y %v", done, doneAt, releasedAt, after)
		}
		if at := readUpdatedAt(t, e, open); !at.Equal(doneAt) {
			t.Fatalf("acción: updated_at = %v, want %v (el mismo instante que done_at)", at, doneAt)
		}
		if _, updatedAt, _ := projectState(t, e, repo, u.ID, proj); !updatedAt.Equal(doneAt) {
			t.Fatalf("proyecto: updated_at = %v, want %v (el cierre sella el proyecto con el mismo instante)", updatedAt, doneAt)
		}
	})
}

// Crear una acción en un proyecto En Pausa, con el proyecto bloqueado, sella created_at y updated_at de la acción y updated_at del proyecto que reactiva (RN-46) con clock_timestamp() después del FOR UPDATE. Con now() la acción quedaba con el inicio de la transacción, anterior a soltar el bloqueo.
func TestKanbanInsertNextActionSealsAfterLock(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	u := e.newUser(identidad.RoleMember)
	repo, segs := seededKanban(t, e, u.ID)
	svc := kanbansvc.NewService(repo, ids.Generator{}, clock.Fake{T: time.Date(2026, 12, 9, 15, 0, 0, 0, time.UTC)})
	computer := e.contextID(t, repo, u.ID, "computer")
	proj := newProject(t, e, u.ID, segs[0].ID)
	if _, err := svc.UpdateProjectStatus(ctx, u.ID, proj, inbox.ProjectPaused, false, nil); err != nil {
		t.Fatalf("pausar: %v", err)
	}
	var created inbox.NextAction
	insert := func(c context.Context) error {
		a, err := svc.CreateNextAction(c, u.ID, inbound.CreateNextActionCommand{Title: "Llamar al banco", ContextID: computer, ProjectID: proj})
		created = a
		return err
	}

	errs, releasedAt := runQueued(t, e, u.ID, proj, insert)
	requireNil(t, errs)
	var createdAt, updatedAt time.Time
	if err := e.pool.QueryRow(ctx, `SELECT created_at, updated_at FROM next_actions WHERE id = $1`, created.ID).Scan(&createdAt, &updatedAt); err != nil {
		t.Fatalf("leer la acción: %v", err)
	}
	if createdAt.Before(releasedAt) || updatedAt.Before(releasedAt) {
		t.Fatalf("acción: created_at = %v, updated_at = %v, want >= %v (después de soltar el bloqueo)", createdAt, updatedAt, releasedAt)
	}
	if status, projUpdatedAt, _ := projectState(t, e, repo, u.ID, proj); status != inbox.ProjectActive || projUpdatedAt.Before(releasedAt) {
		t.Fatalf("proyecto: estado = %q, updated_at = %v, want active con updated_at >= %v", status, projUpdatedAt, releasedAt)
	}
}

// El relleno de seq (00020) numera las filas que ya existían en orden de created_at, id. Como el backfill de la 00016 (future_order_integration_test.go), corre el UPDATE del archivo de la migración. Ese UPDATE va sobre una tabla temporal de la misma forma: en esta transacción sombrea a project_postponements, así que la tabla real, su identidad y su índice no se tocan. El rollback la borra.
func TestPostponementsBackfillNumbersExistingRows(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	raw, err := migrations.FS.ReadFile("00020_project_postponements_seq.sql")
	if err != nil {
		t.Fatalf("leer migración: %v", err)
	}
	_, rest, ok := strings.Cut(string(raw), "UPDATE project_postponements")
	if !ok {
		t.Fatal("la migración 00020 no tiene el UPDATE del relleno")
	}
	backfill := "UPDATE project_postponements" + strings.SplitN(rest, ";", 2)[0]

	tx, err := e.pool.Begin(ctx)
	if err != nil {
		t.Fatalf("abrir transacción: %v", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `CREATE TEMP TABLE project_postponements (id uuid PRIMARY KEY, created_at timestamptz NOT NULL, seq bigint)`); err != nil {
		t.Fatalf("crear tabla temporal: %v", err)
	}
	// La 2 es la más vieja y la 4 y la 5 empatan en created_at: el desempate es el id.
	day := func(d int) time.Time { return time.Date(2026, 1, d, 0, 0, 0, 0, time.UTC) }
	for _, r := range []struct {
		id string
		at time.Time
	}{
		{"00000000-0000-0000-0000-000000000001", day(3)},
		{"00000000-0000-0000-0000-000000000002", day(1)},
		{"00000000-0000-0000-0000-000000000003", day(2)},
		{"00000000-0000-0000-0000-000000000004", day(4)},
		{"00000000-0000-0000-0000-000000000005", day(4)},
	} {
		if _, err := tx.Exec(ctx, `INSERT INTO project_postponements (id, created_at) VALUES ($1, $2)`, r.id, r.at); err != nil {
			t.Fatalf("insertar fila previa: %v", err)
		}
	}
	if _, err := tx.Exec(ctx, backfill); err != nil {
		t.Fatalf("relleno: %v", err)
	}
	rows, err := tx.Query(ctx, `SELECT id::text FROM project_postponements ORDER BY seq`)
	if err != nil {
		t.Fatalf("leer orden: %v", err)
	}
	got, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatalf("leer orden: %v", err)
	}
	want := []string{
		"00000000-0000-0000-0000-000000000002",
		"00000000-0000-0000-0000-000000000003",
		"00000000-0000-0000-0000-000000000001",
		"00000000-0000-0000-0000-000000000004",
		"00000000-0000-0000-0000-000000000005",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("orden tras el relleno = %v, want %v", got, want)
	}
}
