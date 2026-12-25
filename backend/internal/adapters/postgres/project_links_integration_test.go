//go:build integration

package postgres

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/area"
	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/goal"
	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/identidad"
	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/inbox"
	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/kanban"
	"github.com/cassa10/kaizen-gaucho/backend/migrations"
	"github.com/jackc/pgx/v5"
)

// linkEnv arma un usuario con dos áreas (cada una con un objetivo) y un proyecto sin vínculo.
type linkEnv struct {
	e                 *testEnv
	ctx               context.Context
	user              string
	repo              KanbanRepository
	areas             AreaRepository
	goals             GoalRepository
	area1, area2      string
	goal1, goal2      string // goal1 es de area1, goal2 de area2
	project, segments string
}

func newLinkEnv(t *testing.T) linkEnv {
	t.Helper()
	e := newTestEnv(t)
	ctx := context.Background()
	user := e.newUser(identidad.RoleMember).ID
	repo, segs := seededKanban(t, e, user)
	l := linkEnv{e: e, ctx: ctx, user: user, repo: repo, areas: NewAreaRepository(e.pool), goals: NewGoalRepository(e.pool), segments: segs[0].ID}
	l.area1, l.goal1 = l.newAreaGoal(t, user, "Salud")
	l.area2, l.goal2 = l.newAreaGoal(t, user, "Trabajo")
	l.project = newProject(t, e, user, segs[0].ID)
	return l
}

func (l linkEnv) newAreaGoal(t *testing.T, user, name string) (string, string) {
	t.Helper()
	a, err := l.areas.Save(l.ctx, user, area.Area{Name: name, Color: "green"})
	if err != nil {
		t.Fatal(err)
	}
	g, err := l.goals.Save(l.ctx, user, goal.Goal{Title: "Objetivo " + name, AreaID: a.ID, Horizon: goal.LongTerm})
	if err != nil {
		t.Fatal(err)
	}
	return a.ID, g.ID
}

func (l linkEnv) link(t *testing.T, project string, areaIDs, goalIDs []string) inbox.Project {
	t.Helper()
	p, err := l.repo.LinkProject(l.ctx, l.user, project, areaIDs, goalIDs)
	if err != nil {
		t.Fatalf("LinkProject: %v", err)
	}
	return p
}

// get lee el proyecto por el detalle, que comparte la proyección con el listado.
func (l linkEnv) get(t *testing.T, project string) inbox.Project {
	t.Helper()
	d, err := l.repo.FindProjectDetail(l.ctx, l.user, project)
	if err != nil {
		t.Fatal(err)
	}
	return d.Project
}

func wantLink(t *testing.T, p inbox.Project, areas, goals []string) {
	t.Helper()
	if !slices.Equal(p.AreaIDs, areas) || !slices.Equal(p.GoalIDs, goals) {
		t.Fatalf("vínculo = (%v, %v), want (%v, %v)", p.AreaIDs, p.GoalIDs, areas, goals)
	}
}

func strPtr(s string) *string { return &s }

func idList(ids ...string) []string { return ids }

func TestLinkProjectLinkUnlink(t *testing.T) {
	l := newLinkEnv(t)
	// Los proyectos existentes cargan sin vínculo, en detalle y en listado.
	wantLink(t, l.get(t, l.project), nil, nil)
	if list, err := l.repo.ListProjects(l.ctx, l.user, nil); err != nil || len(list) != 1 {
		t.Fatal(list, err)
	} else {
		wantLink(t, list[0], nil, nil)
	}

	wantLink(t, l.link(t, l.project, idList(l.area1), idList(l.goal1)), idList(l.area1), idList(l.goal1))
	wantLink(t, l.get(t, l.project), idList(l.area1), idList(l.goal1))
	list, err := l.repo.ListProjects(l.ctx, l.user, nil)
	if err != nil {
		t.Fatal(err)
	}
	wantLink(t, list[0], idList(l.area1), idList(l.goal1))

	// Solo el área: el objetivo se va.
	wantLink(t, l.link(t, l.project, idList(l.area1), nil), idList(l.area1), nil)
	// Otra área con su objetivo.
	wantLink(t, l.link(t, l.project, idList(l.area2), idList(l.goal2)), idList(l.area2), idList(l.goal2))
	// Varias áreas y objetivos: vuelven por orden de creación, no por el del pedido, en la respuesta, el detalle y el listado.
	both, goals := idList(l.area1, l.area2), idList(l.goal1, l.goal2)
	wantLink(t, l.link(t, l.project, idList(l.area2, l.area1), idList(l.goal2, l.goal1)), both, goals)
	wantLink(t, l.get(t, l.project), both, goals)
	if list, err = l.repo.ListProjects(l.ctx, l.user, nil); err != nil {
		t.Fatal(err)
	}
	wantLink(t, list[0], both, goals)
	// Quitar el vínculo.
	wantLink(t, l.link(t, l.project, nil, nil), nil, nil)
	wantLink(t, l.get(t, l.project), nil, nil)
}

func TestLinkProjectAnyStatusKeepsCounts(t *testing.T) {
	l := newLinkEnv(t)
	cid := l.e.contextID(t, l.repo, l.user, "computer")
	newAction(t, l.e, l.user, "Una", cid, l.segments, l.project)
	for _, st := range []inbox.ProjectStatus{inbox.ProjectCompleted, inbox.ProjectArchived, inbox.ProjectFuture, inbox.ProjectPaused} {
		if _, err := l.e.pool.Exec(l.ctx, `UPDATE projects SET status = $2 WHERE id = $1`, l.project, string(st)); err != nil {
			t.Fatal(err)
		}
		p := l.link(t, l.project, idList(l.area1), nil)
		if p.Status != st || p.ActionsTotal != 1 {
			t.Fatalf("proyecto = %+v, want estado %s y 1 acción", p, st)
		}
	}
}

func TestLinkProjectRejectsWrongAreaGoalAndForeign(t *testing.T) {
	l := newLinkEnv(t)
	other := l.e.newUser(identidad.RoleMember).ID
	otherArea, otherGoal := l.newAreaGoal(t, other, "Ajena")
	missing := l.e.newID()

	for _, tc := range []struct {
		name         string
		areas, goals []string
		want         []error
	}{
		{"objetivo de un área fuera de la lista", idList(l.area1), idList(l.goal1, l.goal2), []error{kanban.ErrInvalidLinkGoal}},
		{"un área ajena entre propias", idList(l.area1, otherArea), nil, []error{kanban.ErrInvalidLinkArea}},
		{"área ajena", idList(otherArea), nil, []error{kanban.ErrInvalidLinkArea}},
		{"área inexistente", idList(missing), nil, []error{kanban.ErrInvalidLinkArea}},
		{"objetivo ajeno con área propia", idList(l.area1), idList(otherGoal), []error{kanban.ErrInvalidLinkGoal}},
		{"objetivo inexistente", idList(l.area1), idList(missing), []error{kanban.ErrInvalidLinkGoal}},
		{"área y objetivo ajenos juntos", idList(otherArea), idList(otherGoal), []error{kanban.ErrInvalidLinkArea, kanban.ErrInvalidLinkGoal}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Parte de un vínculo válido: el rechazo no debe tocarlo.
			l.link(t, l.project, idList(l.area2), idList(l.goal2))
			_, err := l.repo.LinkProject(l.ctx, l.user, l.project, tc.areas, tc.goals)
			for _, want := range tc.want {
				if !errors.Is(err, want) {
					t.Fatalf("err = %v, want %v", err, want)
				}
			}
			if u, ok := err.(interface{ Unwrap() []error }); len(tc.want) > 1 && (!ok || len(u.Unwrap()) != len(tc.want)) {
				t.Fatalf("err = %v, want %d errores", err, len(tc.want))
			}
			wantLink(t, l.get(t, l.project), idList(l.area2), idList(l.goal2))
		})
	}

}

func TestLinkProjectNotFound(t *testing.T) {
	l := newLinkEnv(t)
	other := l.e.newUser(identidad.RoleMember).ID
	_, otherSegs := seededKanban(t, l.e, other)
	foreign := newProject(t, l.e, other, otherSegs[0].ID)
	for _, id := range []string{foreign, l.e.newID(), "abc"} {
		if _, err := l.repo.LinkProject(l.ctx, l.user, id, idList(l.area1), nil); !errors.Is(err, kanban.ErrNotFound) {
			t.Fatalf("proyecto %q: err = %v, want ErrNotFound", id, err)
		}
	}
	var n int
	if err := l.e.pool.QueryRow(l.ctx, `SELECT count(*) FROM project_areas WHERE project_id = $1`, foreign).Scan(&n); err != nil || n != 0 {
		t.Fatal("el proyecto ajeno no debió cambiar", n, err)
	}
}

func TestLinkProjectSharedAreaAcrossSegments(t *testing.T) {
	l := newLinkEnv(t)
	segs, err := l.repo.ListSegments(l.ctx, l.user)
	if err != nil || len(segs) < 2 {
		t.Fatal(segs, err)
	}
	second := newProject(t, l.e, l.user, segs[1].ID)
	l.link(t, l.project, idList(l.area1), idList(l.goal1))
	l.link(t, second, idList(l.area1), idList(l.goal1))
	wantLink(t, l.get(t, l.project), idList(l.area1), idList(l.goal1))
	wantLink(t, l.get(t, second), idList(l.area1), idList(l.goal1))
}

func TestLinkedProjectsOnDelete(t *testing.T) {
	l := newLinkEnv(t)
	second := newProject(t, l.e, l.user, l.segments)
	l.link(t, l.project, idList(l.area1), idList(l.goal1))
	l.link(t, second, idList(l.area2), nil)

	// Eliminar el objetivo deja el área.
	if err := l.goals.Delete(l.ctx, l.user, l.goal1); err != nil {
		t.Fatal(err)
	}
	wantLink(t, l.get(t, l.project), idList(l.area1), nil)

	// Eliminar un área quita solo esa área y sus objetivos.
	area3, goal3 := l.newAreaGoal(t, l.user, "Hogar")
	l.link(t, l.project, idList(l.area2, area3), idList(l.goal2, goal3))
	if err := l.areas.Delete(l.ctx, l.user, l.area2); err != nil {
		t.Fatal(err)
	}
	wantLink(t, l.get(t, l.project), idList(area3), idList(goal3))
	wantLink(t, l.get(t, second), nil, nil)
}

func TestGoalMovingAreaUnlinksGoalKeepsArea(t *testing.T) {
	l := newLinkEnv(t)
	sameArea := newProject(t, l.e, l.user, l.segments)
	l.link(t, l.project, idList(l.area1), idList(l.goal1))
	l.link(t, sameArea, idList(l.area1), idList(l.goal1))
	g := goal.Goal{ID: l.goal1, Title: "Objetivo Salud", AreaID: l.area1, Horizon: goal.LongTerm}

	// Guardar sin cambiar de área no desvincula.
	if _, err := l.goals.Save(l.ctx, l.user, g); err != nil {
		t.Fatal(err)
	}
	wantLink(t, l.get(t, l.project), idList(l.area1), idList(l.goal1))

	g.AreaID = l.area2
	if _, err := l.goals.Save(l.ctx, l.user, g); err != nil {
		t.Fatal(err)
	}
	wantLink(t, l.get(t, l.project), idList(l.area1), nil)
	wantLink(t, l.get(t, sameArea), idList(l.area1), nil)

	// Con el área nueva también vinculada, el proyecto conserva el objetivo y sus áreas; al que no la tiene se le quita.
	l.link(t, l.project, idList(l.area1, l.area2), idList(l.goal1, l.goal2))
	l.link(t, sameArea, idList(l.area2), idList(l.goal1))
	g.AreaID = l.area1
	if _, err := l.goals.Save(l.ctx, l.user, g); err != nil {
		t.Fatal(err)
	}
	wantLink(t, l.get(t, l.project), idList(l.area1, l.area2), idList(l.goal1, l.goal2))
	wantLink(t, l.get(t, sameArea), idList(l.area2), nil)
	g.AreaID = l.area2
	if _, err := l.goals.Save(l.ctx, l.user, g); err != nil {
		t.Fatal(err)
	}

	// Un objetivo ajeno no toca nada ni desvincula proyectos ajenos; un área ajena falla y deshace todo.
	l.link(t, l.project, idList(l.area2), idList(l.goal1))
	other := l.e.newUser(identidad.RoleMember).ID
	otherArea, _ := l.newAreaGoal(t, other, "Ajena")
	g.AreaID = otherArea
	if _, err := l.goals.Save(l.ctx, l.user, g); !errors.Is(err, goal.ErrArea) {
		t.Fatal(err)
	}
	wantLink(t, l.get(t, l.project), idList(l.area2), idList(l.goal1))
	g.ID = l.e.newID()
	if _, err := l.goals.Save(l.ctx, l.user, g); !errors.Is(err, goal.ErrNotFound) {
		t.Fatal(err)
	}
}

func TestProjectLinkConstraints(t *testing.T) {
	l := newLinkEnv(t)
	l.link(t, l.project, idList(l.area1), nil)
	other := l.e.newUser(identidad.RoleMember).ID
	otherArea, _ := l.newAreaGoal(t, other, "Ajena")
	// La base no admite un objetivo sin su área, uno con el área cambiada ni un área ajena, aunque el adaptador falle.
	for name, tc := range map[string]struct {
		sql  string
		args []any
	}{
		"objetivo sin su área":     {`INSERT INTO project_goals (project_id, goal_id, area_id, user_id) VALUES ($1, $2, $3, $4)`, []any{l.project, l.goal2, l.area2, l.user}},
		"objetivo con otra área":   {`INSERT INTO project_goals (project_id, goal_id, area_id, user_id) VALUES ($1, $2, $3, $4)`, []any{l.project, l.goal2, l.area1, l.user}},
		"área ajena":               {`INSERT INTO project_areas (project_id, area_id, user_id) VALUES ($1, $2, $3)`, []any{l.project, otherArea, l.user}},
		"área ajena con su cuenta": {`INSERT INTO project_areas (project_id, area_id, user_id) VALUES ($1, $2, $3)`, []any{l.project, otherArea, other}},
	} {
		if _, err := l.e.pool.Exec(l.ctx, tc.sql, tc.args...); err == nil {
			t.Fatalf("%s: la base lo aceptó", name)
		}
	}
}

// linkSQL vincula un proyecto con un área y un objetivo sin pasar por el repositorio.
const linkSQL = `WITH a AS (INSERT INTO project_areas (project_id, area_id, user_id) VALUES ($1, $2, $4))
 INSERT INTO project_goals (project_id, goal_id, area_id, user_id) VALUES ($1, $3, $2, $4)`

// afterHolder corre call en su goroutine mientras holder (con trabajo sin confirmar) tiene bloqueos, espera a que call quede en la cola de ese pid, confirma holder y devuelve el error de call. Un deadline acota la espera.
func afterHolder(t *testing.T, l linkEnv, holder pgx.Tx, pid int32, call func(context.Context) error) error {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- call(ctx) }()
	waitBlockedBy(t, l.e, pid, 1)
	if err := holder.Commit(ctx); err != nil {
		t.Fatalf("confirmar holder: %v", err)
	}
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
		t.Fatalf("la llamada no terminó: %v", ctx.Err())
		return nil
	}
}

func TestLinkProjectSetsUpdatedAfterLock(t *testing.T) {
	l := newLinkEnv(t)
	holder, pid := lockRow(t, l.e, "projects", "id = $1 AND user_id = $2", l.project, l.user)
	releasedAt, err := lockedCall(t, l.e, holder, pid, func(c context.Context) error {
		_, err := l.repo.LinkProject(c, l.user, l.project, idList(l.area1), nil)
		return err
	})
	if err != nil {
		t.Fatalf("LinkProject: %v", err)
	}
	after := sealAt(t, l.e, `SELECT clock_timestamp()`)
	requireSealWindow(t, releasedAt, after, sealAt(t, l.e, `SELECT updated_at FROM projects WHERE id = $1`, l.project))
}

// Un LinkProject en curso (vínculo sin confirmar) hace esperar al borrado del área, que después desvincula el proyecto: nada queda apuntando al área borrada ni falla por una FK.
func TestAreaDeleteWaitsForInFlightLink(t *testing.T) {
	l := newLinkEnv(t)
	holder, pid := lockRow(t, l.e, "projects", "id = $1 AND user_id = $2", l.project, l.user)
	if _, err := holder.Exec(l.ctx, linkSQL, l.project, l.area1, l.goal1, l.user); err != nil {
		t.Fatal(err)
	}
	if err := afterHolder(t, l, holder, pid, func(c context.Context) error { return l.areas.Delete(c, l.user, l.area1) }); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	wantLink(t, l.get(t, l.project), nil, nil)
}

// Quitar el vínculo espera al borrado en curso de un área que el proyecto tenía, antes de tocar las tablas de unión: si las tocara primero, los dos podrían trabarse (40P01).
func TestUnlinkWaitsForLinkedAreaDelete(t *testing.T) {
	l := newLinkEnv(t)
	l.link(t, l.project, idList(l.area1), idList(l.goal1))
	holder, pid := lockRow(t, l.e, "areas", "id = $1 AND user_id = $2", l.area1, l.user)
	if err := afterHolder(t, l, holder, pid, func(c context.Context) error {
		_, err := l.repo.LinkProject(c, l.user, l.project, idList(), idList())
		return err
	}); err != nil {
		t.Fatalf("LinkProject: %v", err)
	}
	wantLink(t, l.get(t, l.project), nil, nil)
}

// Un borrado de área en curso hace esperar al vínculo, que falla con el error de dominio (422) y no con un 500.
func TestLinkProjectWaitsForAreaDelete(t *testing.T) {
	l := newLinkEnv(t)
	holder, pid := lockRow(t, l.e, "areas", "id = $1 AND user_id = $2", l.area1, l.user)
	if _, err := holder.Exec(l.ctx, `DELETE FROM areas WHERE id = $1`, l.area1); err != nil {
		t.Fatal(err)
	}
	err := afterHolder(t, l, holder, pid, func(c context.Context) error {
		_, err := l.repo.LinkProject(c, l.user, l.project, idList(l.area1), nil)
		return err
	})
	if !errors.Is(err, kanban.ErrInvalidLinkArea) {
		t.Fatalf("err = %v, want ErrInvalidLinkArea", err)
	}
	wantLink(t, l.get(t, l.project), nil, nil)
}

// Un LinkProject en curso hace esperar al cambio de área del objetivo, que después le quita el objetivo al proyecto y conserva su área.
func TestGoalMoveWaitsForInFlightLink(t *testing.T) {
	l := newLinkEnv(t)
	holder, pid := lockRow(t, l.e, "projects", "id = $1 AND user_id = $2", l.project, l.user)
	if _, err := holder.Exec(l.ctx, linkSQL, l.project, l.area1, l.goal1, l.user); err != nil {
		t.Fatal(err)
	}
	g := goal.Goal{ID: l.goal1, Title: "Objetivo Salud", AreaID: l.area2, Horizon: goal.LongTerm}
	if err := afterHolder(t, l, holder, pid, func(c context.Context) error {
		_, err := l.goals.Save(c, l.user, g)
		return err
	}); err != nil {
		t.Fatalf("Save: %v", err)
	}
	wantLink(t, l.get(t, l.project), idList(l.area1), nil)
}

// Un cambio de área del objetivo en curso hace esperar al vínculo, que falla con el error de dominio (422).
func TestLinkProjectWaitsForGoalMove(t *testing.T) {
	l := newLinkEnv(t)
	holder, pid := lockRow(t, l.e, "goals", "id = $1 AND user_id = $2", l.goal1, l.user)
	if _, err := holder.Exec(l.ctx, `UPDATE goals SET area_id = $2 WHERE id = $1`, l.goal1, l.area2); err != nil {
		t.Fatal(err)
	}
	err := afterHolder(t, l, holder, pid, func(c context.Context) error {
		_, err := l.repo.LinkProject(c, l.user, l.project, idList(l.area1), idList(l.goal1))
		return err
	})
	if !errors.Is(err, kanban.ErrInvalidLinkGoal) {
		t.Fatalf("err = %v, want ErrInvalidLinkGoal", err)
	}
	wantLink(t, l.get(t, l.project), nil, nil)
}

// Borrar al usuario con un proyecto vinculado a área y objetivo borra todo, sin chocar con las FK del vínculo.
func TestDeleteUserWithLinkedProject(t *testing.T) {
	l := newLinkEnv(t)
	l.link(t, l.project, idList(l.area1), idList(l.goal1))
	l.e.deleteUser(l.user)
	var n int
	if err := l.e.pool.QueryRow(l.ctx, `SELECT count(*) FROM projects WHERE id = $1`, l.project).Scan(&n); err != nil || n != 0 {
		t.Fatalf("proyectos = %d, err = %v, want 0", n, err)
	}
}

// La migración 00051 copia el vínculo único de antes. Corren sus INSERT sobre tablas temporales con la forma vieja, que en esta transacción sombrean a las reales; el rollback las borra.
func TestProjectLinksBackfill(t *testing.T) {
	l := newLinkEnv(t)
	raw, err := migrations.FS.ReadFile("00051_project_areas_goals.sql")
	if err != nil {
		t.Fatal(err)
	}
	from, to := strings.Index(string(raw), "INSERT INTO project_areas"), strings.Index(string(raw), "-- Se van con")
	if from < 0 || to < from {
		t.Fatal("la migración 00051 no tiene los INSERT del vínculo")
	}
	tx, err := l.e.pool.Begin(l.ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(l.ctx) }()
	full, onlyArea, none := l.e.newID(), l.e.newID(), l.e.newID()
	if _, err := tx.Exec(l.ctx, `CREATE TEMP TABLE projects (id uuid, user_id uuid, area_id uuid, goal_id uuid) ON COMMIT DROP;
 CREATE TEMP TABLE project_areas (project_id uuid, area_id uuid, user_id uuid) ON COMMIT DROP;
 CREATE TEMP TABLE project_goals (project_id uuid, goal_id uuid, area_id uuid, user_id uuid) ON COMMIT DROP`); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(l.ctx, `INSERT INTO projects VALUES ($1, $4, $5, $6), ($2, $4, $5, NULL), ($3, $4, NULL, NULL)`, full, onlyArea, none, l.user, l.area1, l.goal1); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(l.ctx, string(raw[from:to])); err != nil {
		t.Fatal(err)
	}
	var areas, goals int
	if err := tx.QueryRow(l.ctx, `SELECT (SELECT count(*) FROM project_areas WHERE project_id IN ($1, $2) AND area_id = $3 AND user_id = $5), (SELECT count(*) FROM project_goals WHERE project_id = $1 AND goal_id = $4 AND area_id = $3 AND user_id = $5)`,
		full, onlyArea, l.area1, l.goal1, l.user).Scan(&areas, &goals); err != nil || areas != 2 || goals != 1 {
		t.Fatalf("áreas = %d, objetivos = %d, err = %v, want 2 y 1", areas, goals, err)
	}
	if err := tx.QueryRow(l.ctx, `SELECT (SELECT count(*) FROM project_areas), (SELECT count(*) FROM project_goals)`).Scan(&areas, &goals); err != nil || areas != 2 || goals != 1 {
		t.Fatalf("en total: áreas = %d, objetivos = %d, err = %v, want 2 y 1", areas, goals, err)
	}
}
