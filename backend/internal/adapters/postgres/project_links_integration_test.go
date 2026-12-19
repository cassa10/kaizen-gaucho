//go:build integration

package postgres

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/area"
	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/goal"
	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/identidad"
	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/inbox"
	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/kanban"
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

func (l linkEnv) link(t *testing.T, project string, areaID, goalID *string) inbox.Project {
	t.Helper()
	p, err := l.repo.LinkProject(l.ctx, l.user, project, areaID, goalID)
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

func eq(a, b *string) bool { return (a == nil) == (b == nil) && (a == nil || *a == *b) }

func wantLink(t *testing.T, p inbox.Project, area, goal *string) {
	t.Helper()
	if !eq(p.AreaID, area) || !eq(p.GoalID, goal) {
		t.Fatalf("vínculo = (%v, %v), want (%v, %v)", deref(p.AreaID), deref(p.GoalID), deref(area), deref(goal))
	}
}

func deref(s *string) string {
	if s == nil {
		return "<nil>"
	}
	return *s
}

func strPtr(s string) *string { return &s }

func TestLinkProjectLinkUnlink(t *testing.T) {
	l := newLinkEnv(t)
	// Los proyectos existentes cargan sin vínculo, en detalle y en listado.
	wantLink(t, l.get(t, l.project), nil, nil)
	if list, err := l.repo.ListProjects(l.ctx, l.user, nil); err != nil || len(list) != 1 {
		t.Fatal(list, err)
	} else {
		wantLink(t, list[0], nil, nil)
	}

	wantLink(t, l.link(t, l.project, strPtr(l.area1), strPtr(l.goal1)), strPtr(l.area1), strPtr(l.goal1))
	wantLink(t, l.get(t, l.project), strPtr(l.area1), strPtr(l.goal1))
	list, err := l.repo.ListProjects(l.ctx, l.user, nil)
	if err != nil {
		t.Fatal(err)
	}
	wantLink(t, list[0], strPtr(l.area1), strPtr(l.goal1))

	// Solo el área: el objetivo se va.
	wantLink(t, l.link(t, l.project, strPtr(l.area1), nil), strPtr(l.area1), nil)
	// Otra área con su objetivo.
	wantLink(t, l.link(t, l.project, strPtr(l.area2), strPtr(l.goal2)), strPtr(l.area2), strPtr(l.goal2))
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
		p := l.link(t, l.project, strPtr(l.area1), nil)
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
		name       string
		area, goal *string
		want       []error
	}{
		{"objetivo de otra área", strPtr(l.area1), strPtr(l.goal2), []error{kanban.ErrInvalidLinkGoal}},
		{"área ajena", strPtr(otherArea), nil, []error{kanban.ErrInvalidLinkArea}},
		{"área inexistente", strPtr(missing), nil, []error{kanban.ErrInvalidLinkArea}},
		{"objetivo ajeno con área propia", strPtr(l.area1), strPtr(otherGoal), []error{kanban.ErrInvalidLinkGoal}},
		{"objetivo inexistente", strPtr(l.area1), strPtr(missing), []error{kanban.ErrInvalidLinkGoal}},
		{"área y objetivo ajenos juntos", strPtr(otherArea), strPtr(otherGoal), []error{kanban.ErrInvalidLinkArea, kanban.ErrInvalidLinkGoal}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Parte de un vínculo válido: el rechazo no debe tocarlo.
			l.link(t, l.project, strPtr(l.area2), strPtr(l.goal2))
			_, err := l.repo.LinkProject(l.ctx, l.user, l.project, tc.area, tc.goal)
			for _, want := range tc.want {
				if !errors.Is(err, want) {
					t.Fatalf("err = %v, want %v", err, want)
				}
			}
			if u, ok := err.(interface{ Unwrap() []error }); len(tc.want) > 1 && (!ok || len(u.Unwrap()) != len(tc.want)) {
				t.Fatalf("err = %v, want %d errores", err, len(tc.want))
			}
			wantLink(t, l.get(t, l.project), strPtr(l.area2), strPtr(l.goal2))
		})
	}

}

func TestLinkProjectNotFound(t *testing.T) {
	l := newLinkEnv(t)
	other := l.e.newUser(identidad.RoleMember).ID
	_, otherSegs := seededKanban(t, l.e, other)
	foreign := newProject(t, l.e, other, otherSegs[0].ID)
	for _, id := range []string{foreign, l.e.newID(), "abc"} {
		if _, err := l.repo.LinkProject(l.ctx, l.user, id, strPtr(l.area1), nil); !errors.Is(err, kanban.ErrNotFound) {
			t.Fatalf("proyecto %q: err = %v, want ErrNotFound", id, err)
		}
	}
	var a *string
	if err := l.e.pool.QueryRow(l.ctx, `SELECT area_id::text FROM projects WHERE id = $1`, foreign).Scan(&a); err != nil || a != nil {
		t.Fatal("el proyecto ajeno no debió cambiar", a, err)
	}
}

func TestLinkProjectSharedAreaAcrossSegments(t *testing.T) {
	l := newLinkEnv(t)
	segs, err := l.repo.ListSegments(l.ctx, l.user)
	if err != nil || len(segs) < 2 {
		t.Fatal(segs, err)
	}
	second := newProject(t, l.e, l.user, segs[1].ID)
	l.link(t, l.project, strPtr(l.area1), strPtr(l.goal1))
	l.link(t, second, strPtr(l.area1), strPtr(l.goal1))
	wantLink(t, l.get(t, l.project), strPtr(l.area1), strPtr(l.goal1))
	wantLink(t, l.get(t, second), strPtr(l.area1), strPtr(l.goal1))
}

func TestLinkedProjectsOnDelete(t *testing.T) {
	l := newLinkEnv(t)
	second := newProject(t, l.e, l.user, l.segments)
	l.link(t, l.project, strPtr(l.area1), strPtr(l.goal1))
	l.link(t, second, strPtr(l.area2), nil)

	// Eliminar el objetivo deja el área.
	if err := l.goals.Delete(l.ctx, l.user, l.goal1); err != nil {
		t.Fatal(err)
	}
	wantLink(t, l.get(t, l.project), strPtr(l.area1), nil)

	// Eliminar el área deja el proyecto vivo, sin área ni objetivo (también el que tenía objetivo).
	l.link(t, l.project, strPtr(l.area2), strPtr(l.goal2))
	if err := l.areas.Delete(l.ctx, l.user, l.area2); err != nil {
		t.Fatal(err)
	}
	wantLink(t, l.get(t, l.project), nil, nil)
	wantLink(t, l.get(t, second), nil, nil)
}

func TestGoalMovingAreaUnlinksGoalKeepsArea(t *testing.T) {
	l := newLinkEnv(t)
	sameArea := newProject(t, l.e, l.user, l.segments)
	l.link(t, l.project, strPtr(l.area1), strPtr(l.goal1))
	l.link(t, sameArea, strPtr(l.area1), strPtr(l.goal1))
	g := goal.Goal{ID: l.goal1, Title: "Objetivo Salud", AreaID: l.area1, Horizon: goal.LongTerm}

	// Guardar sin cambiar de área no desvincula.
	if _, err := l.goals.Save(l.ctx, l.user, g); err != nil {
		t.Fatal(err)
	}
	wantLink(t, l.get(t, l.project), strPtr(l.area1), strPtr(l.goal1))

	g.AreaID = l.area2
	if _, err := l.goals.Save(l.ctx, l.user, g); err != nil {
		t.Fatal(err)
	}
	wantLink(t, l.get(t, l.project), strPtr(l.area1), nil)
	wantLink(t, l.get(t, sameArea), strPtr(l.area1), nil)

	// Un objetivo ajeno no toca nada ni desvincula proyectos ajenos; un área ajena falla y deshace todo.
	l.link(t, l.project, strPtr(l.area2), strPtr(l.goal1))
	other := l.e.newUser(identidad.RoleMember).ID
	otherArea, _ := l.newAreaGoal(t, other, "Ajena")
	g.AreaID = otherArea
	if _, err := l.goals.Save(l.ctx, l.user, g); !errors.Is(err, goal.ErrArea) {
		t.Fatal(err)
	}
	wantLink(t, l.get(t, l.project), strPtr(l.area2), strPtr(l.goal1))
	g.ID = l.e.newID()
	if _, err := l.goals.Save(l.ctx, l.user, g); !errors.Is(err, goal.ErrNotFound) {
		t.Fatal(err)
	}
}

func TestProjectLinkConstraints(t *testing.T) {
	l := newLinkEnv(t)
	// La base no admite un objetivo sin área ni un objetivo de otra área, aunque el adaptador falle.
	for name, sql := range map[string]string{
		"objetivo sin área":     `UPDATE projects SET goal_id = '` + l.goal1 + `' WHERE id = $1`,
		"objetivo de otra área": `UPDATE projects SET area_id = '` + l.area2 + `', goal_id = '` + l.goal1 + `' WHERE id = $1`,
	} {
		if _, err := l.e.pool.Exec(l.ctx, sql, l.project); err == nil {
			t.Fatalf("%s: la base lo aceptó", name)
		}
	}
}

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
		_, err := l.repo.LinkProject(c, l.user, l.project, strPtr(l.area1), nil)
		return err
	})
	if err != nil {
		t.Fatalf("LinkProject: %v", err)
	}
	after := sealAt(t, l.e, `SELECT clock_timestamp()`)
	requireSealWindow(t, releasedAt, after, sealAt(t, l.e, `SELECT updated_at FROM projects WHERE id = $1`, l.project))
}

// Un LinkProject en curso (vínculo sin confirmar) hace esperar al borrado del área, que después desvincula el proyecto: nada queda apuntando al área borrada ni falla por CHECK o FK.
func TestAreaDeleteWaitsForInFlightLink(t *testing.T) {
	l := newLinkEnv(t)
	holder, pid := lockRow(t, l.e, "projects", "id = $1 AND user_id = $2", l.project, l.user)
	if _, err := holder.Exec(l.ctx, `UPDATE projects SET area_id = $2, goal_id = $3 WHERE id = $1`, l.project, l.area1, l.goal1); err != nil {
		t.Fatal(err)
	}
	if err := afterHolder(t, l, holder, pid, func(c context.Context) error { return l.areas.Delete(c, l.user, l.area1) }); err != nil {
		t.Fatalf("Delete: %v", err)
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
		_, err := l.repo.LinkProject(c, l.user, l.project, strPtr(l.area1), nil)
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
	if _, err := holder.Exec(l.ctx, `UPDATE projects SET area_id = $2, goal_id = $3 WHERE id = $1`, l.project, l.area1, l.goal1); err != nil {
		t.Fatal(err)
	}
	g := goal.Goal{ID: l.goal1, Title: "Objetivo Salud", AreaID: l.area2, Horizon: goal.LongTerm}
	if err := afterHolder(t, l, holder, pid, func(c context.Context) error {
		_, err := l.goals.Save(c, l.user, g)
		return err
	}); err != nil {
		t.Fatalf("Save: %v", err)
	}
	wantLink(t, l.get(t, l.project), strPtr(l.area1), nil)
}

// Un cambio de área del objetivo en curso hace esperar al vínculo, que falla con el error de dominio (422).
func TestLinkProjectWaitsForGoalMove(t *testing.T) {
	l := newLinkEnv(t)
	holder, pid := lockRow(t, l.e, "goals", "id = $1 AND user_id = $2", l.goal1, l.user)
	if _, err := holder.Exec(l.ctx, `UPDATE goals SET area_id = $2 WHERE id = $1`, l.goal1, l.area2); err != nil {
		t.Fatal(err)
	}
	err := afterHolder(t, l, holder, pid, func(c context.Context) error {
		_, err := l.repo.LinkProject(c, l.user, l.project, strPtr(l.area1), strPtr(l.goal1))
		return err
	})
	if !errors.Is(err, kanban.ErrInvalidLinkGoal) {
		t.Fatalf("err = %v, want ErrInvalidLinkGoal", err)
	}
	wantLink(t, l.get(t, l.project), nil, nil)
}

// Borrar al usuario con un proyecto vinculado a área y objetivo borra todo, sin chocar con las FK ni el CHECK del vínculo.
func TestDeleteUserWithLinkedProject(t *testing.T) {
	l := newLinkEnv(t)
	l.link(t, l.project, strPtr(l.area1), strPtr(l.goal1))
	l.e.deleteUser(l.user)
	var n int
	if err := l.e.pool.QueryRow(l.ctx, `SELECT count(*) FROM projects WHERE id = $1`, l.project).Scan(&n); err != nil || n != 0 {
		t.Fatalf("proyectos = %d, err = %v, want 0", n, err)
	}
}
