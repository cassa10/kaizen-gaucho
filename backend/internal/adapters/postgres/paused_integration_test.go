//go:build integration

package postgres

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	kanbansvc "github.com/cassa10/kaizen-gaucho/backend/internal/app/kanban"
	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/identidad"
	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/inbox"
	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/kanban"
	"github.com/cassa10/kaizen-gaucho/backend/internal/platform/clock"
	"github.com/cassa10/kaizen-gaucho/backend/internal/platform/ids"
	"github.com/cassa10/kaizen-gaucho/backend/internal/ports/inbound"
)

// projectIDs devuelve los ids de los proyectos en el orden recibido.
func projectIDs(projects []inbox.Project) []string {
	out := make([]string, 0, len(projects))
	for _, p := range projects {
		out = append(out, p.ID)
	}
	return out
}

// En Pausa (RN-46): se pasa a paused a mano, sin confirmación y sin tocar las acciones; el listado la separa de active; y crear una acción en el proyecto lo reactiva en la misma transacción. Los demás estados no cambian.
func TestKanbanPausedProject(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	at := time.Date(2026, 12, 9, 15, 0, 0, 0, time.UTC)
	u := e.newUser(identidad.RoleMember)
	other := e.newUser(identidad.RoleMember)
	repo, segs := seededKanban(t, e, u.ID)
	_, otherSegs := seededKanban(t, e, other.ID)
	svc := kanbansvc.NewService(repo, ids.Generator{}, clock.Fake{T: at})
	computer := e.contextID(t, repo, u.ID, "computer")
	work := segs[0].ID
	baseCmd := inbound.CreateNextActionCommand{Title: "Llamar al banco", ContextID: computer}

	t.Run("pausar con acciones abiertas no pide confirmación y no las toca", func(t *testing.T) {
		proj := newProject(t, e, u.ID, work)
		open := newAction(t, e, u.ID, "abierta", computer, work, proj)
		got, err := svc.UpdateProjectStatus(ctx, u.ID, proj, inbox.ProjectPaused, false)
		if err != nil || got.Status != inbox.ProjectPaused || got.ActionsTotal != 1 || got.ActionsDone != 0 {
			t.Fatalf("got %+v, %v; want paused con la acción abierta", got, err)
		}
		requireNotDone(t, e, open)
	})

	t.Run("el listado separa active de paused y no mezcla usuarios", func(t *testing.T) {
		active := newProject(t, e, u.ID, work)
		paused := newProject(t, e, u.ID, work)
		if _, err := svc.UpdateProjectStatus(ctx, u.ID, paused, inbox.ProjectPaused, false); err != nil {
			t.Fatalf("pausar: %v", err)
		}
		otherPaused := newProject(t, e, other.ID, otherSegs[0].ID)
		if _, err := svc.UpdateProjectStatus(ctx, other.ID, otherPaused, inbox.ProjectPaused, false); err != nil {
			t.Fatalf("pausar el ajeno: %v", err)
		}
		pausedStatus, activeStatus := inbox.ProjectPaused, inbox.ProjectActive
		gotPaused, err := repo.ListProjects(ctx, u.ID, &pausedStatus)
		if err != nil {
			t.Fatalf("ListProjects paused: %v", err)
		}
		gotActive, err := repo.ListProjects(ctx, u.ID, &activeStatus)
		if err != nil {
			t.Fatalf("ListProjects active: %v", err)
		}
		if ids := projectIDs(gotPaused); !slices.Contains(ids, paused) || slices.Contains(ids, active) || slices.Contains(ids, otherPaused) {
			t.Fatalf("paused = %v, want el proyecto pausado y ni el activo ni el ajeno", ids)
		}
		for _, p := range gotPaused {
			if p.Status != inbox.ProjectPaused {
				t.Fatalf("proyecto %s con estado %q en el listado paused", p.ID, p.Status)
			}
		}
		if ids := projectIDs(gotActive); !slices.Contains(ids, active) || slices.Contains(ids, paused) {
			t.Fatalf("active = %v, want el activo y no el pausado", ids)
		}
	})

	t.Run("una acción nueva reactiva el proyecto en pausa", func(t *testing.T) {
		proj := newProject(t, e, u.ID, work)
		if _, err := svc.UpdateProjectStatus(ctx, u.ID, proj, inbox.ProjectPaused, false); err != nil {
			t.Fatalf("pausar: %v", err)
		}
		cmd := baseCmd
		cmd.ProjectID = proj
		got, err := svc.CreateNextAction(ctx, u.ID, cmd)
		if err != nil || got.ProjectID == nil || *got.ProjectID != proj {
			t.Fatalf("CreateNextAction: %+v, %v; want la acción en el proyecto", got, err)
		}
		if s := projectStatus(t, repo, u.ID, proj); s != inbox.ProjectActive {
			t.Fatalf("estado = %q, want active", s)
		}
	})

	for _, st := range []inbox.ProjectStatus{inbox.ProjectActive, inbox.ProjectFuture, inbox.ProjectCompleted, inbox.ProjectArchived} {
		t.Run("proyecto "+string(st)+": una acción nueva no cambia el estado", func(t *testing.T) {
			proj := newProject(t, e, u.ID, work)
			if _, err := svc.UpdateProjectStatus(ctx, u.ID, proj, st, false); err != nil {
				t.Fatalf("pasar a %s: %v", st, err)
			}
			cmd := baseCmd
			cmd.ProjectID = proj
			if _, err := svc.CreateNextAction(ctx, u.ID, cmd); err != nil {
				t.Fatalf("CreateNextAction: %v", err)
			}
			if s := projectStatus(t, repo, u.ID, proj); s != st {
				t.Fatalf("estado = %q, want %q", s, st)
			}
		})
	}

	t.Run("proyecto ajeno en pausa: 404 y sigue en pausa", func(t *testing.T) {
		proj := newProject(t, e, other.ID, otherSegs[0].ID)
		if _, err := repo.UpdateProjectStatus(ctx, other.ID, proj, inbox.ProjectPaused, false, at); err != nil {
			t.Fatalf("pausar: %v", err)
		}
		cmd := baseCmd
		cmd.ProjectID = proj
		if _, err := svc.CreateNextAction(ctx, u.ID, cmd); !errors.Is(err, inbox.ErrProjectNotFound) {
			t.Fatalf("err = %v, want inbox.ErrProjectNotFound", err)
		}
		if s := projectStatus(t, repo, other.ID, proj); s != inbox.ProjectPaused {
			t.Fatalf("estado = %q, want paused sin cambios", s)
		}
	})

	t.Run("contexto ajeno o inexistente: 404 y el proyecto sigue en pausa", func(t *testing.T) {
		proj := newProject(t, e, u.ID, work)
		if _, err := svc.UpdateProjectStatus(ctx, u.ID, proj, inbox.ProjectPaused, false); err != nil {
			t.Fatalf("pausar: %v", err)
		}
		cmd := baseCmd
		cmd.ProjectID, cmd.ContextID = proj, e.newID()
		if _, err := svc.CreateNextAction(ctx, u.ID, cmd); !errors.Is(err, inbox.ErrContextNotFound) {
			t.Fatalf("err = %v, want inbox.ErrContextNotFound", err)
		}
		if s := projectStatus(t, repo, u.ID, proj); s != inbox.ProjectPaused {
			t.Fatalf("estado = %q, want paused sin cambios", s)
		}
	})
}

// El tablero oculta por defecto las acciones de un proyecto En Pausa (RN-46). Salen con ShowPaused o al filtrar por ese proyecto; las de otros proyectos y las sueltas salen siempre; no se mezclan usuarios (RN-19).
func TestKanbanOpenActionsPaused(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	at := time.Date(2026, 12, 9, 15, 0, 0, 0, time.UTC)
	u := e.newUser(identidad.RoleMember)
	other := e.newUser(identidad.RoleMember)
	repo, segs := seededKanban(t, e, u.ID)
	otherRepo, otherSegs := seededKanban(t, e, other.ID)
	computer := e.contextID(t, repo, u.ID, "computer")
	work := segs[0].ID
	pausedProj, activeProj := newProject(t, e, u.ID, work), newProject(t, e, u.ID, work)
	inPaused := newAction(t, e, u.ID, "en pausa", computer, work, pausedProj)
	inActive := newAction(t, e, u.ID, "en activo", computer, work, activeProj)
	loose := newAction(t, e, u.ID, "suelta", computer, work, nil)
	if _, err := repo.UpdateProjectStatus(ctx, u.ID, pausedProj, inbox.ProjectPaused, false, at); err != nil {
		t.Fatalf("pausar: %v", err)
	}
	otherProj := newProject(t, e, other.ID, otherSegs[0].ID)
	otherAction := newAction(t, e, other.ID, "ajena en pausa", e.contextID(t, otherRepo, other.ID, "computer"), otherSegs[0].ID, otherProj)
	if _, err := otherRepo.UpdateProjectStatus(ctx, other.ID, otherProj, inbox.ProjectPaused, false, at); err != nil {
		t.Fatalf("pausar el ajeno: %v", err)
	}

	cases := []struct {
		name   string
		userID string
		filter kanban.Filter
		want   []string
	}{
		{"por defecto oculta las del proyecto pausado", u.ID, kanban.Filter{}, []string{inActive, loose}},
		{"con ShowPaused las muestra", u.ID, kanban.Filter{ShowPaused: true}, []string{inPaused, inActive, loose}},
		{"filtrar por el proyecto pausado las muestra aunque ShowPaused sea false", u.ID, kanban.Filter{ProjectID: &pausedProj}, []string{inPaused}},
		{"filtrar por otro proyecto no trae las del pausado", u.ID, kanban.Filter{ProjectID: &activeProj}, []string{inActive}},
		{"el filtro por segmento sigue ocultándolas", u.ID, kanban.Filter{SegmentID: &work}, []string{inActive, loose}},
		{"el ajeno también las oculta por defecto", other.ID, kanban.Filter{}, nil},
		{"el ajeno con ShowPaused ve solo las suyas", other.ID, kanban.Filter{ShowPaused: true}, []string{otherAction}},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			got, err := repo.OpenActions(ctx, tt.userID, tt.filter)
			if err != nil {
				t.Fatalf("OpenActions: %v", err)
			}
			if !slices.Equal(actionIDs(got), tt.want) {
				t.Fatalf("ids = %v, want %v", actionIDs(got), tt.want)
			}
		})
	}
}

// Para hoy no cambia con la pausa (RN-46): la acción abierta de un proyecto En Pausa con fecha hasta hoy sigue en TodayActions, junto a la de un proyecto activo.
func TestKanbanTodayActionsPaused(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	at := time.Date(2026, 12, 9, 15, 0, 0, 0, time.UTC)
	before := time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC) // inicio del día siguiente
	u := e.newUser(identidad.RoleMember)
	repo, segs := seededKanban(t, e, u.ID)
	computer := e.contextID(t, repo, u.ID, "computer")
	pausedProj, activeProj := newProject(t, e, u.ID, segs[0].ID), newProject(t, e, u.ID, segs[0].ID)
	inPaused := newAction(t, e, u.ID, "en pausa", computer, segs[0].ID, pausedProj)
	inActive := newAction(t, e, u.ID, "en activo", computer, segs[0].ID, activeProj)
	setActionDate(t, e, inPaused, time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC))
	setActionDate(t, e, inActive, time.Date(2026, 12, 9, 0, 0, 0, 0, time.UTC))
	if _, err := repo.UpdateProjectStatus(ctx, u.ID, pausedProj, inbox.ProjectPaused, false, at); err != nil {
		t.Fatalf("pausar: %v", err)
	}

	got, err := repo.TodayActions(ctx, u.ID, before)
	if err != nil {
		t.Fatalf("TodayActions: %v", err)
	}
	var ids []string
	for _, a := range got {
		ids = append(ids, a.ID)
	}
	if want := []string{inPaused, inActive}; !slices.Equal(ids, want) {
		t.Fatalf("acciones = %v, want %v", ids, want)
	}
}

// El filtro "Mostrar pausados" se guarda por usuario junto con los demás filtros del tablero y vale false si no hay fila.
func TestKanbanFiltersShowPaused(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	u := e.newUser(identidad.RoleMember)
	other := e.newUser(identidad.RoleMember)
	repo, segs := seededKanban(t, e, u.ID)
	otherRepo, _ := seededKanban(t, e, other.ID)

	if f, err := repo.Filters(ctx, u.ID); err != nil || f.ShowPaused {
		t.Fatalf("Filters sin fila = %+v, %v; want ShowPaused false", f, err)
	}
	if err := repo.SaveFilters(ctx, u.ID, kanban.Filter{SegmentID: &segs[0].ID, ShowPaused: true}); err != nil {
		t.Fatalf("SaveFilters: %v", err)
	}
	if f, err := repo.Filters(ctx, u.ID); err != nil || !f.ShowPaused || f.SegmentID == nil || *f.SegmentID != segs[0].ID {
		t.Fatalf("Filters = %+v, %v; want ShowPaused true y el segmento", f, err)
	}
	if f, err := otherRepo.Filters(ctx, other.ID); err != nil || f.ShowPaused {
		t.Fatalf("Filters del otro usuario = %+v, %v; want ShowPaused false", f, err)
	}
	if err := repo.SaveFilters(ctx, u.ID, kanban.Filter{}); err != nil {
		t.Fatalf("SaveFilters vacío: %v", err)
	}
	if f, err := repo.Filters(ctx, u.ID); err != nil || f.ShowPaused {
		t.Fatalf("Filters tras quitar = %+v, %v; want ShowPaused false", f, err)
	}
}
