//go:build integration

package postgres

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/identidad"
	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/inbox"
	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/kanban"
)

// segmentNames devuelve los nombres de los segmentos del usuario, en su orden.
func segmentNames(t *testing.T, repo KanbanRepository, userID string) []string {
	t.Helper()
	segs, err := repo.ListSegments(context.Background(), userID)
	if err != nil {
		t.Fatalf("ListSegments: %v", err)
	}
	names := make([]string, 0, len(segs))
	for _, s := range segs {
		names = append(names, s.Name)
	}
	return names
}

// newSegment guarda un segmento propio del usuario, con un id nuevo, y lo devuelve.
func newSegment(t *testing.T, e *testEnv, repo KanbanRepository, userID, name string) inbox.Segment {
	t.Helper()
	s := inbox.Segment{ID: e.newID(), Name: name}
	if err := repo.InsertSegment(context.Background(), userID, s); err != nil {
		t.Fatalf("InsertSegment: %v", err)
	}
	return s
}

// El segmento nuevo va al final de la lista, después de los predefinidos. Un nombre repetido, sin distinguir mayúsculas, responde ErrSegmentNameTaken.
func TestSegmentsInsertAppendsAtEnd(t *testing.T) {
	e := newTestEnv(t)
	u := e.newUser(identidad.RoleMember)
	repo, _ := seededKanban(t, e, u.ID)

	laboral := newSegment(t, e, repo, u.ID, "Laboral")
	otro := newSegment(t, e, repo, u.ID, "Otro")
	if got, want := segmentNames(t, repo, u.ID), []string{"Trabajo", "Personal", "Laboral", "Otro"}; !slices.Equal(got, want) {
		t.Fatalf("segmentos = %v, want %v", got, want)
	}
	// Los predefinidos llevan 1 y 2: cada alta toma el máximo del usuario + 1.
	for _, c := range []struct {
		id   string
		want int
	}{{laboral.ID, 3}, {otro.ID, 4}} {
		var got int
		if err := e.pool.QueryRow(context.Background(), `SELECT sort_order FROM segments WHERE id = $1`, c.id).Scan(&got); err != nil {
			t.Fatalf("leer sort_order: %v", err)
		}
		if got != c.want {
			t.Fatalf("sort_order = %d, want %d", got, c.want)
		}
	}
	err := repo.InsertSegment(context.Background(), u.ID, inbox.Segment{ID: e.newID(), Name: "PERSONAL"})
	if !errors.Is(err, kanban.ErrSegmentNameTaken) {
		t.Fatalf("nombre repetido err = %v, want ErrSegmentNameTaken", err)
	}
}

// Renombrar cambia el nombre y devuelve el segmento con su id. Lo ajeno, lo inexistente y un id mal formado responden ErrNotFound; un nombre que ya usa otro segmento, ErrSegmentNameTaken.
func TestSegmentsRename(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	u := e.newUser(identidad.RoleMember)
	other := e.newUser(identidad.RoleMember)
	repo, segs := seededKanban(t, e, u.ID)
	otherRepo, otherSegs := seededKanban(t, e, other.ID)
	trabajo := segs[0]

	// El id llega en mayúsculas: el repo lo canoniza.
	got, err := repo.RenameSegment(ctx, u.ID, strings.ToUpper(trabajo.ID), "Oficina")
	if err != nil {
		t.Fatalf("RenameSegment: %v", err)
	}
	if got.ID != trabajo.ID || got.Name != "Oficina" || got.SortOrder != trabajo.SortOrder {
		t.Fatalf("segmento = %+v, want id %s, nombre Oficina y sort_order %d", got, trabajo.ID, trabajo.SortOrder)
	}
	// Cambiar solo la capitalización es el mismo segmento: no choca consigo mismo.
	if _, err := repo.RenameSegment(ctx, u.ID, trabajo.ID, "oficina"); err != nil {
		t.Fatalf("RenameSegment con otra capitalización: %v", err)
	}

	for _, id := range []string{otherSegs[0].ID, "no-es-uuid", e.newID()} {
		if _, err := repo.RenameSegment(ctx, u.ID, id, "Robado"); !errors.Is(err, kanban.ErrNotFound) {
			t.Fatalf("RenameSegment(%s) err = %v, want ErrNotFound", id, err)
		}
	}
	if _, err := repo.RenameSegment(ctx, u.ID, trabajo.ID, "Personal"); !errors.Is(err, kanban.ErrSegmentNameTaken) {
		t.Fatalf("nombre repetido err = %v, want ErrSegmentNameTaken", err)
	}

	if got := segmentNames(t, repo, u.ID); !slices.Equal(got, []string{"oficina", "Personal"}) {
		t.Fatalf("segmentos de u = %v, want oficina y Personal", got)
	}
	if got := segmentNames(t, otherRepo, other.ID); !slices.Equal(got, []string{"Trabajo", "Personal"}) {
		t.Fatalf("segmentos del otro = %v, want sin cambios", got)
	}
}

// Un proyecto o una Acción Siguiente que usa el segmento lo deja en uso: no se borra.
func TestSegmentsDeleteInUse(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	u := e.newUser(identidad.RoleMember)
	repo, segs := seededKanban(t, e, u.ID)

	newProject(t, e, u.ID, segs[0].ID)
	if err := repo.DeleteSegment(ctx, u.ID, segs[0].ID); !errors.Is(err, kanban.ErrSegmentInUse) {
		t.Fatalf("borrar con proyecto err = %v, want ErrSegmentInUse", err)
	}

	newAction(t, e, u.ID, "Llamar al banco", e.contextID(t, repo, u.ID, "rock"), segs[1].ID, nil)
	if err := repo.DeleteSegment(ctx, u.ID, segs[1].ID); !errors.Is(err, kanban.ErrSegmentInUse) {
		t.Fatalf("borrar con acción err = %v, want ErrSegmentInUse", err)
	}

	if got := segmentNames(t, repo, u.ID); !slices.Equal(got, []string{"Trabajo", "Personal"}) {
		t.Fatalf("segmentos = %v, want los dos sin cambios", got)
	}
}

// Un usuario conserva al menos un segmento: el último no se borra, aunque no lo use nadie.
func TestSegmentsDeleteLast(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	u := e.newUser(identidad.RoleMember)
	repo, segs := seededKanban(t, e, u.ID)

	if err := repo.DeleteSegment(ctx, u.ID, segs[1].ID); err != nil {
		t.Fatalf("DeleteSegment sin uso: %v", err)
	}
	if err := repo.DeleteSegment(ctx, u.ID, segs[0].ID); !errors.Is(err, kanban.ErrLastSegment) {
		t.Fatalf("borrar el último err = %v, want ErrLastSegment", err)
	}
	if got := segmentNames(t, repo, u.ID); !slices.Equal(got, []string{"Trabajo"}) {
		t.Fatalf("segmentos = %v, want Trabajo", got)
	}
}

// Dos borrados a la vez de los dos únicos segmentos: solo uno pasa. Los dos arrancan detrás de la misma barrera; el conteo del último va bloqueado (FOR UPDATE), así que el otro ve que es el último.
func TestSegmentsDeleteConcurrentKeepsOne(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	for range 50 {
		u := e.newUser(identidad.RoleMember)
		repo, segs := seededKanban(t, e, u.ID)

		start := make(chan struct{})
		errs := make([]error, len(segs))
		var wg sync.WaitGroup
		for i, s := range segs {
			wg.Add(1)
			go func() {
				defer wg.Done()
				<-start
				errs[i] = repo.DeleteSegment(ctx, u.ID, s.ID)
			}()
		}
		close(start)
		wg.Wait()

		var deleted, last int
		for _, err := range errs {
			switch {
			case err == nil:
				deleted++
			case errors.Is(err, kanban.ErrLastSegment):
				last++
			default:
				t.Fatalf("DeleteSegment concurrente err = %v", err)
			}
		}
		if deleted != 1 || last != 1 {
			t.Fatalf("borrados = %d, último = %d; want 1 y 1 (%v)", deleted, last, errs)
		}
		if n := len(segmentNames(t, repo, u.ID)); n != 1 {
			t.Fatalf("segmentos = %d, want 1", n)
		}
	}
}

// Borrar el segmento deja sin segmento la preferencia por defecto y el filtro del Kanban que lo usaban (RN-41).
func TestSegmentsDeleteClearsDefaultAndFilter(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	u := e.newUser(identidad.RoleMember)
	repo, segs := seededKanban(t, e, u.ID)
	personal := segs[1]

	if _, err := e.pool.Exec(ctx, `INSERT INTO user_settings (user_id, default_segment_id, kanban_segment_id) VALUES ($1, $2, $2)`, u.ID, personal.ID); err != nil {
		t.Fatalf("insertar preferencias: %v", err)
	}
	if err := repo.DeleteSegment(ctx, u.ID, personal.ID); err != nil {
		t.Fatalf("DeleteSegment: %v", err)
	}

	var def, kanbanSeg *string
	if err := e.pool.QueryRow(ctx, `SELECT default_segment_id::text, kanban_segment_id::text FROM user_settings WHERE user_id = $1`, u.ID).Scan(&def, &kanbanSeg); err != nil {
		t.Fatalf("leer preferencias: %v", err)
	}
	if def != nil || kanbanSeg != nil {
		t.Fatalf("default = %v, filtro = %v; want los dos NULL", def, kanbanSeg)
	}
}

// Lo ajeno responde ErrNotFound y no se toca (RN-19).
func TestSegmentsDeleteForeignIsNotFound(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	u := e.newUser(identidad.RoleMember)
	other := e.newUser(identidad.RoleMember)
	repo, _ := seededKanban(t, e, u.ID)
	otherRepo, otherSegs := seededKanban(t, e, other.ID)

	for _, id := range []string{otherSegs[1].ID, "no-es-uuid"} {
		if err := repo.DeleteSegment(ctx, u.ID, id); !errors.Is(err, kanban.ErrNotFound) {
			t.Fatalf("DeleteSegment(%s) err = %v, want ErrNotFound", id, err)
		}
	}
	if got := segmentNames(t, otherRepo, other.ID); !slices.Equal(got, []string{"Trabajo", "Personal"}) {
		t.Fatalf("segmentos del otro = %v, want sin cambios", got)
	}
}

// Los predefinidos no vuelven a sembrarse en cada lectura: borrar o renombrar uno lo deja así (RN-41).
func TestSegmentsDefaultsStayChanged(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	u := e.newUser(identidad.RoleMember)
	repo, segs := seededKanban(t, e, u.ID)

	if err := repo.DeleteSegment(ctx, u.ID, segs[0].ID); err != nil {
		t.Fatalf("DeleteSegment: %v", err)
	}
	if _, err := repo.RenameSegment(ctx, u.ID, segs[1].ID, "Casa"); err != nil {
		t.Fatalf("RenameSegment: %v", err)
	}
	if err := repo.EnsureDefaults(ctx, u.ID); err != nil {
		t.Fatalf("EnsureDefaults: %v", err)
	}
	if got := segmentNames(t, repo, u.ID); !slices.Equal(got, []string{"Casa"}) {
		t.Fatalf("segmentos = %v, want solo Casa", got)
	}
}

// La CHECK de la migración 00015 rechaza el nombre vacío, de solo espacios o de más de 60 caracteres, y acepta 60 (igual que los contextos propios).
func TestSegmentsNameCheck(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	u := e.newUser(identidad.RoleMember)

	for _, name := range []string{"", "   ", strings.Repeat("a", 61)} {
		_, err := e.pool.Exec(ctx, `INSERT INTO segments (id, user_id, name) VALUES ($1, $2, $3)`, e.newID(), u.ID, name)
		requireSQLState(t, err, "23514")
	}
	if _, err := e.pool.Exec(ctx, `INSERT INTO segments (id, user_id, name) VALUES ($1, $2, $3)`, e.newID(), u.ID, strings.Repeat("a", 60)); err != nil {
		t.Fatalf("nombre de 60 caracteres: %v", err)
	}
}

// waitSettled espera a que done se cierre (la llamada terminó) o a que n sesiones esperen detrás de holderPID, lo que pase primero. Así el test no supone si la llamada queda bloqueada o responde de una.
func waitSettled(t *testing.T, e *testEnv, holderPID int32, n int, done <-chan struct{}) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	for {
		select {
		case <-done:
			return
		default:
		}
		if queuedBehind(t, e, ctx, holderPID) >= n {
			return
		}
	}
}

// Borrar el segmento de un proyecto mientras se crea una acción en ese proyecto (RN-19): el borrado responde ErrSegmentInUse, la acción se guarda y ninguna sesión termina con 40P01. Un LOCK TABLE en SHARE sobre next_actions frena el INSERT de la acción con el proyecto ya bloqueado; el borrado queda detrás de ella (con el chequeo de FK del DELETE) o responde antes, sin tocar nada.
func TestSegmentsDeleteVsNewActionNoDeadlock(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	u := e.newUser(identidad.RoleMember)
	repo, segs := seededKanban(t, e, u.ID)
	proj := newProject(t, e, u.ID, segs[0].ID)
	computer := e.contextID(t, repo, u.ID, "computer")

	gate, err := e.pool.Begin(ctx)
	if err != nil {
		t.Fatalf("abrir transacción: %v", err)
	}
	t.Cleanup(func() { _ = gate.Rollback(ctx) }) // si el test corta antes, suelta el gate
	var gatePID int32
	if err := gate.QueryRow(ctx, `SELECT pg_backend_pid()`).Scan(&gatePID); err != nil {
		t.Fatalf("leer pid: %v", err)
	}
	if _, err := gate.Exec(ctx, `LOCK TABLE next_actions IN SHARE MODE`); err != nil {
		t.Fatalf("tomar el gate: %v", err)
	}

	insertDone, deleteDone := make(chan struct{}), make(chan struct{})
	var insertErr, deleteErr error
	go func() {
		defer close(insertDone)
		_, insertErr = repo.InsertNextAction(ctx, inbox.NextAction{ID: e.newID(), UserID: u.ID, Title: "Nueva", ContextID: computer, ProjectID: &proj})
	}()
	waitBlockedBy(t, e, gatePID, 1) // la inserción tiene el proyecto bloqueado y espera el gate
	go func() {
		defer close(deleteDone)
		deleteErr = repo.DeleteSegment(ctx, u.ID, segs[0].ID)
	}()
	waitSettled(t, e, gatePID, 2, deleteDone)
	if err := gate.Rollback(ctx); err != nil {
		t.Fatalf("soltar el gate: %v", err)
	}

	wctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	for _, done := range []chan struct{}{insertDone, deleteDone} {
		select {
		case <-done:
		case <-wctx.Done():
			t.Fatalf("una llamada no terminó: %v", wctx.Err())
		}
	}
	if insertErr != nil {
		t.Fatalf("InsertNextAction: %v", insertErr)
	}
	if !errors.Is(deleteErr, kanban.ErrSegmentInUse) {
		t.Fatalf("DeleteSegment err = %v, want kanban.ErrSegmentInUse", deleteErr)
	}
	if n := countNextActions(t, e, u.ID); n != 1 {
		t.Fatalf("acciones = %d, want 1", n)
	}
	if got := segmentNames(t, repo, u.ID); !slices.Equal(got, []string{"Trabajo", "Personal"}) {
		t.Fatalf("segmentos = %v, want los dos sin cambios", got)
	}
}
