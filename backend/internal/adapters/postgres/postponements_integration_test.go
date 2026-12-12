//go:build integration

package postgres

import (
	"context"
	"errors"
	"testing"
	"time"

	kanbansvc "github.com/cassa10/kaizen-gaucho/backend/internal/app/kanban"
	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/identidad"
	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/inbox"
	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/kanban"
	"github.com/cassa10/kaizen-gaucho/backend/internal/platform/clock"
	"github.com/cassa10/kaizen-gaucho/backend/internal/platform/ids"
)

// countPostponements cuenta las filas del historial del proyecto, sin filtrar por usuario: las pruebas afirman que un pedido rechazado no escribió nada.
func countPostponements(t *testing.T, e *testEnv, projectID string) int {
	t.Helper()
	var n int
	if err := e.pool.QueryRow(context.Background(), `SELECT count(*) FROM project_postponements WHERE project_id = $1`, projectID).Scan(&n); err != nil {
		t.Fatalf("contar postergaciones: %v", err)
	}
	return n
}

// Postergar la fecha objetivo (RN-47) guarda la postergación y cambia target_date en una transacción: el detalle la lista por created_at; un rechazo no escribe nada; lo ajeno responde 404 (RN-19).
func TestKanbanPostponeTargetDate(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	first := time.Date(2026, 12, 9, 15, 0, 0, 0, time.UTC)
	second := first.Add(time.Hour)
	u := e.newUser(identidad.RoleMember)
	other := e.newUser(identidad.RoleMember)
	repo, segs := seededKanban(t, e, u.ID)
	_, otherSegs := seededKanban(t, e, other.ID)
	svcFirst := kanbansvc.NewService(repo, ids.Generator{}, clock.Fake{T: first})
	svcSecond := kanbansvc.NewService(repo, ids.Generator{}, clock.Fake{T: second})
	// datedProject crea un proyecto con fecha objetivo: el inicio de ese día local, como lo guarda el app (ADR-0014).
	datedProject := func(t *testing.T, userID, segmentID, day string) string {
		t.Helper()
		id, target := e.newID(), dayStart(t, day)
		if err := repo.InsertProject(ctx, inbox.Project{ID: id, UserID: userID, SegmentID: segmentID, Title: "Con fecha", Status: inbox.ProjectActive, TargetDate: &target}); err != nil {
			t.Fatalf("InsertProject: %v", err)
		}
		return id
	}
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
		if len(d.Postponements) != 0 || countPostponements(t, e, projectID) != 0 {
			t.Fatalf("postergaciones = %+v, want ninguna", d.Postponements)
		}
	}

	proj := datedProject(t, u.ID, segs[0].ID, "2026-12-20")
	var firstID, secondID string

	t.Run("guarda la postergación, cambia la fecha objetivo y la devuelve con la fecha anterior", func(t *testing.T) {
		got, err := svcFirst.PostponeTargetDate(ctx, u.ID, proj, "2026-12-31", "  Se retrasó el proveedor  ")
		if err != nil {
			t.Fatalf("PostponeTargetDate: %v", err)
		}
		firstID = got.ID
		if got.ID == "" || !got.PreviousDate.Equal(dayStart(t, "2026-12-20")) || !got.NewDate.Equal(dayStart(t, "2026-12-31")) || got.Reason != "Se retrasó el proveedor" || !got.PostponedAt.Equal(first) {
			t.Fatalf("postergación = %+v, want de 2026-12-20 a 2026-12-31, motivo recortado y %v", got, first)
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
		if p.ID != got.ID || !p.PreviousDate.Equal(got.PreviousDate) || !p.NewDate.Equal(got.NewDate) || p.Reason != got.Reason || !p.PostponedAt.Equal(first) {
			t.Fatalf("postergación leída = %+v, want %+v", p, got)
		}
	})

	t.Run("la segunda parte de la fecha que dejó la primera y el detalle las lista de la más vieja a la más nueva", func(t *testing.T) {
		got, err := svcSecond.PostponeTargetDate(ctx, u.ID, proj, "2027-01-15", "Faltó presupuesto")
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
		p := datedProject(t, u.ID, segs[0].ID, "2026-12-20")
		for _, day := range []string{"2026-12-20", "2026-12-19"} {
			if _, err := svcFirst.PostponeTargetDate(ctx, u.ID, p, day, "Motivo"); !errors.Is(err, kanban.ErrInvalidPostponementDate) {
				t.Fatalf("fecha %s: err = %v, want kanban.ErrInvalidPostponementDate", day, err)
			}
		}
		requireUntouched(t, u.ID, p, "2026-12-20")
	})

	t.Run("sin fecha objetivo: ErrNoTargetDate y no escribe nada", func(t *testing.T) {
		p := newProject(t, e, u.ID, segs[0].ID)
		if _, err := svcFirst.PostponeTargetDate(ctx, u.ID, p, "2026-12-31", "Motivo"); !errors.Is(err, kanban.ErrNoTargetDate) {
			t.Fatalf("err = %v, want kanban.ErrNoTargetDate", err)
		}
		requireUntouched(t, u.ID, p, "")
	})

	t.Run("proyecto ajeno, inexistente o id que no es uuid: ErrProjectNotFound y no cambia nada (RN-19)", func(t *testing.T) {
		mine := datedProject(t, u.ID, segs[0].ID, "2026-12-20")
		theirs := datedProject(t, other.ID, otherSegs[0].ID, "2026-12-20")
		// El otro usuario pide sobre mi proyecto, y yo sobre el suyo.
		if _, err := svcFirst.PostponeTargetDate(ctx, other.ID, mine, "2026-12-31", "Motivo"); !errors.Is(err, inbox.ErrProjectNotFound) {
			t.Fatalf("proyecto ajeno (mío visto por el otro): err = %v, want inbox.ErrProjectNotFound", err)
		}
		for _, id := range []string{theirs, e.newID(), "no-es-un-uuid"} {
			if _, err := svcFirst.PostponeTargetDate(ctx, u.ID, id, "2026-12-31", "Motivo"); !errors.Is(err, inbox.ErrProjectNotFound) {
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
		p := datedProject(t, u.ID, segs[0].ID, "2026-12-20")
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
		if n := countPostponements(t, e, proj); n != 2 {
			t.Fatalf("postergaciones = %d, want 2 antes de borrar", n)
		}
		if _, err := e.pool.Exec(ctx, `DELETE FROM projects WHERE id = $1 AND user_id = $2`, proj, u.ID); err != nil {
			t.Fatalf("borrar proyecto: %v", err)
		}
		if n := countPostponements(t, e, proj); n != 0 {
			t.Fatalf("postergaciones = %d, want 0 tras borrar el proyecto", n)
		}
	})
}
