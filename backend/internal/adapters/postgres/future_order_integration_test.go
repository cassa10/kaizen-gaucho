//go:build integration

package postgres

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/identidad"
	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/inbox"
	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/kanban"
	"github.com/cassa10/kaizen-gaucho/backend/migrations"
)

// addProject guarda un proyecto por InsertProject, el camino del alta, y devuelve su id.
func addProject(t *testing.T, e *testEnv, repo KanbanRepository, userID, segmentID, title string, status inbox.ProjectStatus) string {
	t.Helper()
	id := e.newID()
	if err := repo.InsertProject(context.Background(), inbox.Project{ID: id, UserID: userID, SegmentID: segmentID, Title: title, Status: status}); err != nil {
		t.Fatalf("InsertProject %q: %v", title, err)
	}
	return id
}

// positionOf lee position tal cual está guardado: nil es NULL.
func positionOf(t *testing.T, e *testEnv, projectID string) *int {
	t.Helper()
	var pos *int
	if err := e.pool.QueryRow(context.Background(), `SELECT position FROM projects WHERE id = $1`, projectID).Scan(&pos); err != nil {
		t.Fatalf("leer position: %v", err)
	}
	return pos
}

// requirePosition afirma el position guardado; want 0 es NULL.
func requirePosition(t *testing.T, e *testEnv, projectID string, want int) {
	t.Helper()
	got := positionOf(t, e, projectID)
	switch {
	case want == 0 && got != nil:
		t.Fatalf("position = %d, want NULL", *got)
	case want != 0 && (got == nil || *got != want):
		t.Fatalf("position = %v, want %d", got, want)
	}
}

// bolsa devuelve los ids de los proyectos future del usuario, en el orden del listado.
func bolsa(t *testing.T, repo KanbanRepository, userID string) []string {
	t.Helper()
	future := inbox.ProjectFuture
	projs, err := repo.ListProjects(context.Background(), userID, &future)
	if err != nil {
		t.Fatalf("ListProjects: %v", err)
	}
	out := make([]string, 0, len(projs))
	for _, p := range projs {
		out = append(out, p.ID)
	}
	return out
}

// requireBolsa afirma el orden de la Bolsa del usuario.
func requireBolsa(t *testing.T, repo KanbanRepository, userID string, want ...string) {
	t.Helper()
	if got := bolsa(t, repo, userID); !slices.Equal(got, want) {
		t.Fatalf("Bolsa = %v, want %v", got, want)
	}
}

// Un proyecto que entra a la Bolsa al crearlo va al final (RN-44), por usuario. Uno que no es future no lleva position.
func TestKanbanFutureAppendOnInsert(t *testing.T) {
	e := newTestEnv(t)
	u := e.newUser(identidad.RoleMember)
	other := e.newUser(identidad.RoleMember)
	repo, segs := seededKanban(t, e, u.ID)
	otherRepo, otherSegs := seededKanban(t, e, other.ID)
	work := segs[0].ID

	// Los títulos van al revés del alfabeto: el orden es el de entrada, no el del título.
	c := addProject(t, e, repo, u.ID, work, "c", inbox.ProjectFuture)
	active := addProject(t, e, repo, u.ID, work, "activo", inbox.ProjectActive)
	b := addProject(t, e, repo, u.ID, work, "b", inbox.ProjectFuture)
	a := addProject(t, e, repo, u.ID, work, "a", inbox.ProjectFuture)
	foreign := addProject(t, e, otherRepo, other.ID, otherSegs[0].ID, "ajeno", inbox.ProjectFuture)

	requirePosition(t, e, c, 1)
	requirePosition(t, e, b, 2)
	requirePosition(t, e, a, 3)
	requirePosition(t, e, active, 0)
	requirePosition(t, e, foreign, 1)
	requireBolsa(t, repo, u.ID, c, b, a)
}

// El outcome project del Inbox con estado future también va al final de la Bolsa (RN-44); con active no lleva position.
func TestKanbanFutureAppendOnProcess(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	u := e.newUser(identidad.RoleMember)
	repo, segs := seededKanban(t, e, u.ID)
	first := addProject(t, e, repo, u.ID, segs[0].ID, "primero", inbox.ProjectFuture)

	process := func(title, status string) string {
		t.Helper()
		item, err := repo.FindItem(ctx, u.ID, newInboxItem(t, e, u.ID, title))
		if err != nil {
			t.Fatalf("FindItem: %v", err)
		}
		d, err := inbox.NewDecision("project", segs[1].ID, "", status, "", nil)
		if err != nil {
			t.Fatalf("NewDecision: %v", err)
		}
		processed, err := item.Process(d, time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC))
		if err != nil {
			t.Fatalf("Process dominio: %v", err)
		}
		chosen, err := repo.FindSegment(ctx, u.ID, d.SegmentID)
		if err != nil {
			t.Fatalf("FindSegment: %v", err)
		}
		proj := d.Project(e.newID(), item, chosen)
		if err := repo.Process(ctx, processed, nil, &proj); err != nil {
			t.Fatalf("Process repo: %v", err)
		}
		return proj.ID
	}
	second := process("segundo", "future")
	active := process("activo", "active")
	third := process("tercero", "future")

	requirePosition(t, e, first, 1)
	requirePosition(t, e, second, 2)
	requirePosition(t, e, active, 0)
	requirePosition(t, e, third, 3)
	requireBolsa(t, repo, u.ID, first, second, third)
}

// Pasar un proyecto a future lo manda al final de la Bolsa (RN-44), venga de active o de un estado de cierre. Repetir future no lo mueve y salir de la Bolsa no borra position: al volver, va al final otra vez.
func TestKanbanFutureAppendOnStatusChange(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	at := time.Date(2026, 12, 9, 15, 0, 0, 0, time.UTC)
	u := e.newUser(identidad.RoleMember)
	other := e.newUser(identidad.RoleMember)
	repo, segs := seededKanban(t, e, u.ID)
	otherRepo, otherSegs := seededKanban(t, e, other.ID)
	work := segs[0].ID
	set := func(projectID string, to inbox.ProjectStatus) {
		t.Helper()
		if _, err := repo.UpdateProjectStatus(ctx, u.ID, projectID, to, false, at); err != nil {
			t.Fatalf("UpdateProjectStatus a %s: %v", to, err)
		}
	}

	a := addProject(t, e, repo, u.ID, work, "a", inbox.ProjectFuture)
	b := addProject(t, e, repo, u.ID, work, "b", inbox.ProjectFuture)
	x := addProject(t, e, repo, u.ID, work, "x", inbox.ProjectActive)
	foreign := addProject(t, e, otherRepo, other.ID, otherSegs[0].ID, "ajeno", inbox.ProjectFuture)

	set(x, inbox.ProjectFuture)
	requirePosition(t, e, x, 3)
	requireBolsa(t, repo, u.ID, a, b, x)

	set(a, inbox.ProjectFuture) // ya estaba: conserva su lugar
	requirePosition(t, e, a, 1)
	requireBolsa(t, repo, u.ID, a, b, x)

	set(a, inbox.ProjectActive) // sale de la Bolsa: position queda
	requirePosition(t, e, a, 1)
	requireBolsa(t, repo, u.ID, b, x)

	set(a, inbox.ProjectFuture) // vuelve: al final
	requirePosition(t, e, a, 4)
	requireBolsa(t, repo, u.ID, b, x, a)

	set(b, inbox.ProjectCompleted)
	set(b, inbox.ProjectFuture) // desde un estado de cierre
	requirePosition(t, e, b, 5)
	requireBolsa(t, repo, u.ID, x, a, b)

	requirePosition(t, e, foreign, 1) // la Bolsa de otro usuario no se toca
}

// Con status future salen por position; con otro filtro o sin filtro, por título, aunque conserven un position viejo.
func TestKanbanListProjectsOrdersFutureByPosition(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	u := e.newUser(identidad.RoleMember)
	repo, segs := seededKanban(t, e, u.ID)
	insert := func(title, status string, position *int) string {
		t.Helper()
		id := e.newID()
		if _, err := e.pool.Exec(ctx, `INSERT INTO projects (id, user_id, segment_id, title, status, position) VALUES ($1, $2, $3, $4, $5, $6)`, id, u.ID, segs[0].ID, title, status, position); err != nil {
			t.Fatalf("insertar proyecto: %v", err)
		}
		return id
	}
	one, two := 1, 2
	z := insert("z", "future", &one)
	a := insert("a", "future", &two)
	// Salieron de la Bolsa: conservan position, pero los activos van por título.
	b := insert("b", "active", &one)
	upperA := insert("A activo", "active", &two)

	requireBolsa(t, repo, u.ID, z, a)
	active := inbox.ProjectActive
	got, err := repo.ListProjects(ctx, u.ID, &active)
	if err != nil || len(got) != 2 || got[0].ID != upperA || got[1].ID != b {
		t.Fatalf("activos = %+v, %v; want por título: %s, %s", got, err, upperA, b)
	}
	all, err := repo.ListProjects(ctx, u.ID, nil)
	if err != nil || len(all) != 4 {
		t.Fatalf("proyectos = %+v, %v; want 4", all, err)
	}
	var order []string
	for _, p := range all {
		order = append(order, p.ID)
	}
	// Por título (sin distinguir mayúsculas): "a" < "A activo" < "b" < "z"; la Bolsa no va primero.
	if want := []string{a, upperA, b, z}; !slices.Equal(order, want) {
		t.Fatalf("sin filtro = %v, want por título: %v", order, want)
	}
}

// ReorderFutureProjects guarda el orden pedido (RN-44). Todo lo que no sea exactamente la Bolsa del usuario (repetidos, falta o sobra uno, un id inexistente, uno ajeno, uno que otra pestaña sacó de la Bolsa) es kanban.ErrInvalidFutureOrder y no escribe nada.
func TestKanbanReorderFutureProjects(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	u := e.newUser(identidad.RoleMember)
	other := e.newUser(identidad.RoleMember)
	repo, segs := seededKanban(t, e, u.ID)
	otherRepo, otherSegs := seededKanban(t, e, other.ID)
	work := segs[0].ID

	p1 := addProject(t, e, repo, u.ID, work, "p1", inbox.ProjectFuture)
	p2 := addProject(t, e, repo, u.ID, work, "p2", inbox.ProjectFuture)
	p3 := addProject(t, e, repo, u.ID, work, "p3", inbox.ProjectFuture)
	active := addProject(t, e, repo, u.ID, work, "activo", inbox.ProjectActive)
	foreign := addProject(t, e, otherRepo, other.ID, otherSegs[0].ID, "ajeno", inbox.ProjectFuture)

	if err := repo.ReorderFutureProjects(ctx, u.ID, []string{p3, p1, p2}); err != nil {
		t.Fatalf("ReorderFutureProjects: %v", err)
	}
	requireBolsa(t, repo, u.ID, p3, p1, p2)
	requirePosition(t, e, p3, 1)
	requirePosition(t, e, p1, 2)
	requirePosition(t, e, p2, 3)
	requirePosition(t, e, active, 0)
	requirePosition(t, e, foreign, 1)

	rejected := []struct {
		name string
		ids  []string
	}{
		{"repetido", []string{p3, p3, p2}},
		{"repetido del largo de la Bolsa", []string{p1, p1, p1}},
		{"falta uno", []string{p1, p2}},
		{"vacío con Bolsa", nil},
		{"sobra uno activo", []string{p1, p2, p3, active}},
		{"cambia uno por uno activo", []string{p1, p2, active}},
		{"id inexistente", []string{p1, p2, e.newID()}},
		{"id ajeno en lugar de uno propio", []string{p1, p2, foreign}},
		{"id ajeno de más", []string{p1, p2, p3, foreign}},
	}
	for _, tt := range rejected {
		t.Run(tt.name, func(t *testing.T) {
			if err := repo.ReorderFutureProjects(ctx, u.ID, tt.ids); !errors.Is(err, kanban.ErrInvalidFutureOrder) {
				t.Fatalf("err = %v, want ErrInvalidFutureOrder", err)
			}
			requireBolsa(t, repo, u.ID, p3, p1, p2)
			requirePosition(t, e, foreign, 1)
		})
	}

	// Otra pestaña sacó p2 de la Bolsa: el orden viejo ya no es la Bolsa.
	t.Run("la Bolsa cambió desde que el cliente la leyó", func(t *testing.T) {
		if _, err := repo.UpdateProjectStatus(ctx, u.ID, p2, inbox.ProjectActive, false, time.Now()); err != nil {
			t.Fatalf("UpdateProjectStatus: %v", err)
		}
		if err := repo.ReorderFutureProjects(ctx, u.ID, []string{p2, p3, p1}); !errors.Is(err, kanban.ErrInvalidFutureOrder) {
			t.Fatalf("err = %v, want ErrInvalidFutureOrder", err)
		}
		requireBolsa(t, repo, u.ID, p3, p1)
		if err := repo.ReorderFutureProjects(ctx, u.ID, []string{p1, p3}); err != nil {
			t.Fatalf("ReorderFutureProjects: %v", err)
		}
		requireBolsa(t, repo, u.ID, p1, p3)
	})

	// El otro usuario ordena su propia Bolsa sin mirar la de u.
	t.Run("cada usuario ordena la suya", func(t *testing.T) {
		if err := otherRepo.ReorderFutureProjects(ctx, other.ID, []string{foreign}); err != nil {
			t.Fatalf("ReorderFutureProjects del otro: %v", err)
		}
		requireBolsa(t, repo, u.ID, p1, p3)
	})

	t.Run("sin proyectos en la Bolsa, el orden vacío es válido", func(t *testing.T) {
		empty := e.newUser(identidad.RoleMember)
		if err := repo.ReorderFutureProjects(ctx, empty.ID, nil); err != nil {
			t.Fatalf("ReorderFutureProjects: %v", err)
		}
	})
}

// La migración 00016 numera la Bolsa que ya existía, por usuario y por título sin distinguir mayúsculas. Los demás estados quedan sin position.
func TestMigrationProjectsPositionBackfill(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	u := e.newUser(identidad.RoleMember)
	other := e.newUser(identidad.RoleMember)
	repo, segs := seededKanban(t, e, u.ID)
	_, otherSegs := seededKanban(t, e, other.ID)
	// Como estaban antes de la migración: future sin position.
	insert := func(userID, segmentID, title, status string) string {
		t.Helper()
		id := e.newID()
		if _, err := e.pool.Exec(ctx, `INSERT INTO projects (id, user_id, segment_id, title, status) VALUES ($1, $2, $3, $4, $5)`, id, userID, segmentID, title, status); err != nil {
			t.Fatalf("insertar proyecto: %v", err)
		}
		return id
	}
	b := insert(u.ID, segs[0].ID, "b", "future")
	upperA := insert(u.ID, segs[1].ID, "A", "future")
	c := insert(u.ID, segs[0].ID, "c", "future")
	active := insert(u.ID, segs[0].ID, "activo", "active")
	archived := insert(u.ID, segs[0].ID, "archivado", "archived")
	foreign := insert(other.ID, otherSegs[0].ID, "z", "future")

	// Se corre el UPDATE del archivo de la migración, el que numera la Bolsa.
	raw, err := migrations.FS.ReadFile("00016_projects_position.sql")
	if err != nil {
		t.Fatalf("leer migración: %v", err)
	}
	_, backfill, ok := strings.Cut(string(raw), "UPDATE projects")
	if !ok {
		t.Fatal("la migración 00016 no tiene el UPDATE del backfill")
	}
	if _, err := e.pool.Exec(ctx, "UPDATE projects"+backfill); err != nil {
		t.Fatalf("backfill: %v", err)
	}

	requirePosition(t, e, upperA, 1)
	requirePosition(t, e, b, 2)
	requirePosition(t, e, c, 3)
	requirePosition(t, e, active, 0)
	requirePosition(t, e, archived, 0)
	requirePosition(t, e, foreign, 1)
	requireBolsa(t, repo, u.ID, upperA, b, c)
}
