//go:build integration

package postgres

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/identidad"
	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/inbox"
	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/kanban"
)

// newSomeday inserta una acción abierta ya marcada Algún día, directo en SQL.
func newSomeday(t *testing.T, e *testEnv, userID, title, contextID, segmentID string, projectID any) string {
	t.Helper()
	id := newAction(t, e, userID, title, contextID, segmentID, projectID)
	setSomeday(t, e, id)
	return id
}

func setSomeday(t *testing.T, e *testEnv, actionID string) {
	t.Helper()
	if _, err := e.pool.Exec(context.Background(), `UPDATE next_actions SET someday = true WHERE id = $1`, actionID); err != nil {
		t.Fatalf("marcar Algún día: %v", err)
	}
}

func readSomeday(t *testing.T, e *testEnv, actionID string) bool {
	t.Helper()
	var s bool
	if err := e.pool.QueryRow(context.Background(), `SELECT someday FROM next_actions WHERE id = $1`, actionID).Scan(&s); err != nil {
		t.Fatalf("leer Algún día: %v", err)
	}
	return s
}

// SetSomeday marca y reactiva solo la marca: fecha y contexto quedan como estaban. Con y sin proyecto. Lo ajeno o inexistente es ErrNotFound (RN-19) y lo hecho ErrAlreadyDone; ninguno escribe.
func TestKanbanSetSomeday(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	u := e.newUser(identidad.RoleMember)
	other := e.newUser(identidad.RoleMember)
	repo, segs := seededKanban(t, e, u.ID)
	otherRepo, otherSegs := seededKanban(t, e, other.ID)
	computer := e.contextID(t, repo, u.ID, "computer")
	otherComputer := e.contextID(t, otherRepo, other.ID, "computer")
	date := dayStart(t, "2026-12-08")
	proj := newProject(t, e, u.ID, segs[0].ID)

	for name, projectID := range map[string]any{"con proyecto": proj, "sin proyecto": nil} {
		t.Run("marca y reactiva "+name, func(t *testing.T) {
			id := newAction(t, e, u.ID, "A", computer, segs[0].ID, projectID)
			setActionDate(t, e, id, date)
			for _, want := range []bool{true, false} {
				if err := repo.SetSomeday(ctx, u.ID, id, want); err != nil {
					t.Fatalf("SetSomeday(%v): %v", want, err)
				}
				if got := readSomeday(t, e, id); got != want {
					t.Fatalf("someday = %v, want %v", got, want)
				}
				if d := readActionDate(t, e, id); d == nil || !d.Equal(date) {
					t.Fatalf("action_date = %v, want %v sin cambios", d, date)
				}
				if _, _, ctxID := readAction(t, e, id); ctxID != computer {
					t.Fatalf("contexto = %s, want %s sin cambios", ctxID, computer)
				}
			}
		})
	}

	t.Run("ajena: ErrNotFound y no escribe", func(t *testing.T) {
		theirs := newAction(t, e, other.ID, "Ajena", otherComputer, otherSegs[0].ID, nil)
		if err := repo.SetSomeday(ctx, u.ID, theirs, true); !errors.Is(err, kanban.ErrNotFound) {
			t.Fatalf("err = %v, want ErrNotFound", err)
		}
		if readSomeday(t, e, theirs) {
			t.Fatal("la acción ajena quedó en Algún día")
		}
	})
	t.Run("inexistente: ErrNotFound", func(t *testing.T) {
		if err := repo.SetSomeday(ctx, u.ID, e.newID(), true); !errors.Is(err, kanban.ErrNotFound) {
			t.Fatalf("err = %v, want ErrNotFound", err)
		}
	})
	t.Run("hecha: ErrAlreadyDone y no escribe", func(t *testing.T) {
		id := newAction(t, e, u.ID, "Hecha", computer, segs[0].ID, nil)
		setDone(t, e, id)
		if err := repo.SetSomeday(ctx, u.ID, id, true); !errors.Is(err, kanban.ErrAlreadyDone) {
			t.Fatalf("err = %v, want ErrAlreadyDone", err)
		}
		if readSomeday(t, e, id) {
			t.Fatal("la acción hecha quedó en Algún día")
		}
	})
}

// Una acción de Algún día sale de todo lo activo: tablero, Para hoy, delegadas y recordatorios de En Espera (RN-45). Reactivarla la devuelve. Sigue en el detalle del proyecto, con la marca.
func TestKanbanSomedayIsExcludedFromActive(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	u := e.newUser(identidad.RoleMember)
	repo, segs := seededKanban(t, e, u.ID)
	computer := e.contextID(t, repo, u.ID, "computer")
	delegate := e.contextID(t, repo, u.ID, inbox.DelegateContextCode)
	proj := newProject(t, e, u.ID, segs[0].ID)
	day := dayStart(t, "2026-12-08")
	before := dayStart(t, "2026-12-09")

	plain := newAction(t, e, u.ID, "Común", computer, segs[0].ID, proj)
	dated := newAction(t, e, u.ID, "Con fecha", computer, segs[0].ID, proj)
	setActionDate(t, e, dated, day)
	delegated := newAction(t, e, u.ID, "Delegada", delegate, segs[0].ID, proj)
	setDelegation(t, e, delegated, inbox.Delegation{To: "Ana", FollowUp: day})
	reminder := newReminder(t, e, u.ID, "Recordatorio", computer, segs[0].ID, nil, day, 24)
	all := []string{plain, dated, delegated, reminder}

	listings := func(t *testing.T) (board, today, delegates, reminders []string) {
		t.Helper()
		acts, err := repo.OpenActions(ctx, u.ID, kanban.Filter{})
		if err != nil {
			t.Fatalf("OpenActions: %v", err)
		}
		td, err := repo.TodayActions(ctx, u.ID, before)
		if err != nil {
			t.Fatalf("TodayActions: %v", err)
		}
		dd, err := repo.DelegatedDue(ctx, u.ID, before)
		if err != nil {
			t.Fatalf("DelegatedDue: %v", err)
		}
		rs, err := repo.OpenReminders(ctx, u.ID)
		if err != nil {
			t.Fatalf("OpenReminders: %v", err)
		}
		for _, a := range td {
			today = append(today, a.ID)
		}
		for _, r := range rs {
			reminders = append(reminders, r.ID)
		}
		return actionIDs(acts), today, actionIDs(dd), reminders
	}

	t.Run("activas: aparecen", func(t *testing.T) {
		board, today, delegates, reminders := listings(t)
		if len(board) != 3 || !slices.Contains(board, plain) || !slices.Contains(board, dated) || !slices.Contains(board, delegated) || !slices.Equal(today, []string{dated}) || !slices.Equal(delegates, []string{delegated}) || !slices.Equal(reminders, []string{reminder}) {
			t.Fatalf("tablero %v, hoy %v, delegadas %v, recordatorios %v", board, today, delegates, reminders)
		}
	})

	for _, id := range all {
		if err := repo.SetSomeday(ctx, u.ID, id, true); err != nil {
			t.Fatalf("SetSomeday: %v", err)
		}
	}
	t.Run("en Algún día: ninguna aparece", func(t *testing.T) {
		board, today, delegates, reminders := listings(t)
		if len(board)+len(today)+len(delegates)+len(reminders) != 0 {
			t.Fatalf("tablero %v, hoy %v, delegadas %v, recordatorios %v; want todo vacío", board, today, delegates, reminders)
		}
	})
	t.Run("el detalle del proyecto las conserva con la marca", func(t *testing.T) {
		d, err := repo.FindProjectDetail(ctx, u.ID, proj)
		if err != nil {
			t.Fatalf("FindProjectDetail: %v", err)
		}
		if len(d.Actions) != 3 || d.Project.ActionsTotal != 3 || d.Project.ActionsDone != 0 || d.Project.ActionsSomeday != 3 {
			t.Fatalf("detalle = %+v, want 3 acciones, 0 hechas y 3 en Algún día", d)
		}
		for _, a := range d.Actions {
			if !a.Someday {
				t.Fatalf("acción %s sin la marca", a.ID)
			}
		}
	})
	t.Run("reactivadas: vuelven", func(t *testing.T) {
		for _, id := range all {
			if err := repo.SetSomeday(ctx, u.ID, id, false); err != nil {
				t.Fatalf("SetSomeday: %v", err)
			}
		}
		board, today, delegates, reminders := listings(t)
		if len(board) != 3 || len(today) != 1 || len(delegates) != 1 || len(reminders) != 1 {
			t.Fatalf("tablero %v, hoy %v, delegadas %v, recordatorios %v", board, today, delegates, reminders)
		}
	})
}

// OpenSomeday trae solo las abiertas del usuario en Algún día, con proyecto o sin él y recordatorios incluidos, por created_at e id. Las hechas, las activas y las ajenas no entran.
func TestKanbanOpenSomeday(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	u := e.newUser(identidad.RoleMember)
	other := e.newUser(identidad.RoleMember)
	repo, segs := seededKanban(t, e, u.ID)
	otherRepo, otherSegs := seededKanban(t, e, other.ID)
	computer := e.contextID(t, repo, u.ID, "computer")
	otherComputer := e.contextID(t, otherRepo, other.ID, "computer")
	proj := newProject(t, e, u.ID, segs[0].ID)

	first := newSomeday(t, e, u.ID, "Primera", computer, segs[0].ID, nil)
	second := newSomeday(t, e, u.ID, "Segunda, con proyecto", computer, segs[0].ID, proj)
	rem := newReminder(t, e, u.ID, "Recordatorio", computer, segs[0].ID, nil, time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC), 24)
	setSomeday(t, e, rem)
	setDone(t, e, newSomeday(t, e, u.ID, "Hecha", computer, segs[0].ID, nil))
	newAction(t, e, u.ID, "Activa", computer, segs[0].ID, nil)
	newSomeday(t, e, other.ID, "Ajena", otherComputer, otherSegs[0].ID, nil)

	got, err := repo.OpenSomeday(ctx, u.ID)
	if err != nil {
		t.Fatalf("OpenSomeday: %v", err)
	}
	if want := []string{first, second, rem}; !slices.Equal(actionIDs(got), want) {
		t.Fatalf("Algún día = %v, want %v", actionIDs(got), want)
	}
	for _, a := range got {
		if !a.Someday || a.UserID != u.ID || a.SegmentName == "" {
			t.Fatalf("acción = %+v, want Someday, del usuario y con segmento", a)
		}
	}
	if !got[2].IsReminder {
		t.Fatalf("el recordatorio marcado debe figurar con is_reminder: %+v", got[2])
	}
	if mine, err := otherRepo.OpenSomeday(ctx, other.ID); err != nil || len(mine) != 1 {
		t.Fatalf("OpenSomeday ajeno = %d, %v; want 1", len(mine), err)
	}
}

// actions_someday cuenta las acciones abiertas en Algún día de cada proyecto: las hechas y las activas no suman.
func TestKanbanListProjectsSomedayCount(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	u := e.newUser(identidad.RoleMember)
	repo, segs := seededKanban(t, e, u.ID)
	computer := e.contextID(t, repo, u.ID, "computer")
	onlySomeday, mixed := newProject(t, e, u.ID, segs[0].ID), newProject(t, e, u.ID, segs[0].ID)
	newSomeday(t, e, u.ID, "Algún día", computer, segs[0].ID, onlySomeday)
	newSomeday(t, e, u.ID, "Algún día 1", computer, segs[0].ID, mixed)
	newAction(t, e, u.ID, "Activa", computer, segs[0].ID, mixed)
	setDone(t, e, newSomeday(t, e, u.ID, "Hecha", computer, segs[0].ID, mixed))

	got, err := repo.ListProjects(ctx, u.ID, nil)
	if err != nil {
		t.Fatalf("ListProjects: %v", err)
	}
	counts := map[string][3]int{}
	for _, p := range got {
		counts[p.ID] = [3]int{p.ActionsTotal, p.ActionsDone, p.ActionsSomeday}
	}
	if counts[onlySomeday] != [3]int{1, 0, 1} || counts[mixed] != [3]int{3, 1, 1} {
		t.Fatalf("conteos = %v, want solo-Algún-día {1 0 1} y mixto {3 1 1}", counts)
	}
}

// El corte de En Espera para las acciones con fecha es el inicio del próximo lunes: TodayActions con ese corte trae lo anterior (esta semana y lo viejo, vencidas incluidas) y deja fuera lo igual o posterior, y respeta el resto del filtro.
func TestKanbanTodayActionsWeekBound(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	u := e.newUser(identidad.RoleMember)
	repo, segs := seededKanban(t, e, u.ID)
	computer := e.contextID(t, repo, u.ID, "computer")
	delegate := e.contextID(t, repo, u.ID, inbox.DelegateContextCode)
	nextMonday := dayStart(t, "2026-12-14")

	dated := func(title, day string) string {
		id := newAction(t, e, u.ID, title, computer, segs[0].ID, nil)
		setActionDate(t, e, id, dayStart(t, day))
		return id
	}
	old, sunday, tomorrow, next := dated("Vieja", "2026-12-01"), dated("Domingo", "2026-12-13"), dated("Mañana", "2026-12-09"), dated("Lunes siguiente", "2026-12-14")
	setSomeday(t, e, tomorrow)
	delegada := newAction(t, e, u.ID, "Delegada", delegate, segs[0].ID, nil)
	setActionDate(t, e, delegada, dayStart(t, "2026-12-02"))
	newAction(t, e, u.ID, "Sin fecha", computer, segs[0].ID, nil)

	got, err := repo.TodayActions(ctx, u.ID, nextMonday)
	if err != nil {
		t.Fatalf("TodayActions: %v", err)
	}
	var ids []string
	for _, a := range got {
		ids = append(ids, a.ID)
	}
	if want := []string{old, sunday}; !slices.Equal(ids, want) {
		t.Fatalf("acciones = %v, want %v (sin Algún día, sin delegada, sin el lunes %s)", ids, want, next)
	}
}
