//go:build integration

package postgres

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	kanbansvc "github.com/cassa10/kaizen-gaucho/backend/internal/app/kanban"
	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/dailyplan"
	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/identidad"
	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/inbox"
	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/kanban"
	"github.com/cassa10/kaizen-gaucho/backend/internal/platform/clock"
	"github.com/cassa10/kaizen-gaucho/backend/internal/platform/ids"
	"github.com/cassa10/kaizen-gaucho/backend/internal/ports/inbound"
	"github.com/cassa10/kaizen-gaucho/backend/internal/ports/outbound"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// seededKanban devuelve el repo del kanban con los segmentos y contextos por defecto del usuario ya sembrados, y sus segmentos (Trabajo, Personal).
func seededKanban(t *testing.T, e *testEnv, userID string) (KanbanRepository, []inbox.Segment) {
	t.Helper()
	repo := NewKanbanRepository(e.pool, ids.Generator{})
	if err := repo.EnsureDefaults(context.Background(), userID); err != nil {
		t.Fatalf("EnsureDefaults: %v", err)
	}
	segs, err := repo.ListSegments(context.Background(), userID)
	if err != nil {
		t.Fatalf("ListSegments: %v", err)
	}
	return repo, segs
}

// contextID devuelve el id del contexto sembrado con ese código.
func (e *testEnv) contextID(t *testing.T, repo KanbanRepository, userID, code string) string {
	t.Helper()
	return e.contextByCode(t, repo.InboxRepository, userID, code).ID
}

// newAction inserta una Acción Siguiente abierta, directo en SQL, para armar el caso sin pasar por el dominio.
func newAction(t *testing.T, e *testEnv, userID, title, contextID, segmentID string, projectID any) string {
	t.Helper()
	id := e.newID()
	if _, err := e.pool.Exec(context.Background(),
		`INSERT INTO next_actions (id, user_id, title, context_id, segment_id, project_id) VALUES ($1, $2, $3, $4, $5, $6)`,
		id, userID, title, contextID, segmentID, projectID); err != nil {
		t.Fatalf("insertar acción: %v", err)
	}
	return id
}

// newProject inserta un proyecto del usuario en el segmento dado.
func newProject(t *testing.T, e *testEnv, userID, segmentID string) string {
	t.Helper()
	id := e.newID()
	if _, err := e.pool.Exec(context.Background(),
		`INSERT INTO projects (id, user_id, segment_id, title) VALUES ($1, $2, $3, 'Proyecto de prueba')`,
		id, userID, segmentID); err != nil {
		t.Fatalf("insertar proyecto: %v", err)
	}
	return id
}

// setDone marca la acción hecha. done y done_at van juntos (next_actions_done_coherence).
func setDone(t *testing.T, e *testEnv, actionID string) {
	t.Helper()
	if _, err := e.pool.Exec(context.Background(), `UPDATE next_actions SET done = true, done_at = now() WHERE id = $1`, actionID); err != nil {
		t.Fatalf("marcar hecha: %v", err)
	}
}

// readAction lee lo que las pruebas afirman de una acción: si está hecha, cuándo (cero si no) y en qué contexto.
func readAction(t *testing.T, e *testEnv, actionID string) (done bool, doneAt time.Time, contextID string) {
	t.Helper()
	var at *time.Time
	if err := e.pool.QueryRow(context.Background(),
		`SELECT done, done_at, context_id::text FROM next_actions WHERE id = $1`, actionID).Scan(&done, &at, &contextID); err != nil {
		t.Fatalf("leer acción: %v", err)
	}
	if at != nil {
		doneAt = *at
	}
	return done, doneAt, contextID
}

// dbNow lee clock_timestamp() de la base: un sello que la base escribe después de esta lectura queda igual o después.
func dbNow(t *testing.T, e *testEnv) time.Time {
	t.Helper()
	var now time.Time
	if err := e.pool.QueryRow(context.Background(), `SELECT clock_timestamp()`).Scan(&now); err != nil {
		t.Fatalf("leer clock_timestamp: %v", err)
	}
	return now
}

// requireNotDone afirma que ninguna de las acciones quedó hecha: un lote rechazado no cambia nada.
func requireNotDone(t *testing.T, e *testEnv, actions ...string) {
	t.Helper()
	for _, id := range actions {
		if done, _, _ := readAction(t, e, id); done {
			t.Fatalf("acción %s quedó hecha, want sin cambios", id)
		}
	}
}

// actionIDs devuelve los ids en el orden recibido.
func actionIDs(actions []inbox.NextAction) []string {
	out := make([]string, 0, len(actions))
	for _, a := range actions {
		out = append(out, a.ID)
	}
	return out
}

// Las Acciones Siguientes abiertas se filtran por segmento y proyecto (AND), salen en orden de creación y no traen las hechas, las ajenas ni los recordatorios.
func TestKanbanOpenActions(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	u := e.newUser(identidad.RoleMember)
	other := e.newUser(identidad.RoleMember)
	repo, segs := seededKanban(t, e, u.ID)
	otherRepo, otherSegs := seededKanban(t, e, other.ID)
	work, personal := segs[0].ID, segs[1].ID
	computer := e.contextID(t, repo, u.ID, "computer")
	rock := e.contextID(t, repo, u.ID, "rock")
	proj := newProject(t, e, u.ID, work)

	a := newAction(t, e, u.ID, "a", computer, work, nil)
	b := newAction(t, e, u.ID, "b", computer, personal, proj)
	f := newAction(t, e, u.ID, "f", rock, work, proj)
	setDone(t, e, newAction(t, e, u.ID, "hecha", computer, work, nil))
	ajena := newAction(t, e, other.ID, "ajena", e.contextID(t, otherRepo, other.ID, "computer"), otherSegs[0].ID, nil)

	cases := []struct {
		name   string
		filter kanban.Filter
		want   []string
	}{
		{"sin filtro", kanban.Filter{}, []string{a, b, f}},
		{"por segmento", kanban.Filter{SegmentID: &work}, []string{a, f}},
		{"por proyecto", kanban.Filter{ProjectID: &proj}, []string{b, f}},
		{"segmento y proyecto con AND", kanban.Filter{SegmentID: &work, ProjectID: &proj}, []string{f}},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			got, err := repo.OpenActions(ctx, u.ID, tt.filter)
			if err != nil {
				t.Fatalf("OpenActions: %v", err)
			}
			if !slices.Equal(actionIDs(got), tt.want) {
				t.Fatalf("ids = %v, want %v", actionIDs(got), tt.want)
			}
		})
	}

	t.Run("devuelve id, usuario, título, contexto, segmento y proyecto", func(t *testing.T) {
		got, err := repo.OpenActions(ctx, u.ID, kanban.Filter{SegmentID: &work, ProjectID: &proj})
		if err != nil {
			t.Fatalf("OpenActions: %v", err)
		}
		if len(got) != 1 || got[0].ID != f || got[0].UserID != u.ID || got[0].Title != "f" || got[0].ContextID != rock || got[0].SegmentID != work {
			t.Fatalf("acciones = %+v, want la acción f", got)
		}
		if got[0].SegmentName != "Trabajo" || got[0].ProjectID == nil || *got[0].ProjectID != proj {
			t.Fatalf("segment_name = %q, project_id = %v; want Trabajo y %s", got[0].SegmentName, got[0].ProjectID, proj)
		}
	})

	// project_id es nil sin proyecto y el uuid con proyecto; segment_name es el del segmento de cada acción.
	t.Run("project_id nil sin proyecto y segment_name del segmento de cada acción", func(t *testing.T) {
		got, err := repo.OpenActions(ctx, u.ID, kanban.Filter{})
		if err != nil {
			t.Fatalf("OpenActions: %v", err)
		}
		byID := map[string]inbox.NextAction{}
		for _, na := range got {
			byID[na.ID] = na
		}
		if na := byID[a]; na.ProjectID != nil || na.SegmentName != "Trabajo" {
			t.Fatalf("a = project_id %v, segment_name %q; want nil y Trabajo", na.ProjectID, na.SegmentName)
		}
		if na := byID[b]; na.ProjectID == nil || *na.ProjectID != proj || na.SegmentName != "Personal" {
			t.Fatalf("b = project_id %v, segment_name %q; want %s y Personal", na.ProjectID, na.SegmentName, proj)
		}
		if na := byID[f]; na.ProjectID == nil || *na.ProjectID != proj || na.SegmentName != "Trabajo" {
			t.Fatalf("f = project_id %v, segment_name %q; want %s y Trabajo", na.ProjectID, na.SegmentName, proj)
		}
	})

	t.Run("no mezcla usuarios", func(t *testing.T) {
		got, err := repo.OpenActions(ctx, other.ID, kanban.Filter{})
		if err != nil {
			t.Fatalf("OpenActions ajeno: %v", err)
		}
		if !slices.Equal(actionIDs(got), []string{ajena}) || got[0].UserID != other.ID {
			t.Fatalf("ids = %v, want solo la ajena %s", actionIDs(got), ajena)
		}
	})

	// Va al final: crea una acción que los casos anteriores no esperan.
	t.Run("el tablero no trae recordatorios (RN-36)", func(t *testing.T) {
		recordatorio := newAction(t, e, u.ID, "recordatorio", computer, work, nil)
		setReminder(t, e, recordatorio)
		got, err := repo.OpenActions(ctx, u.ID, kanban.Filter{})
		if err != nil {
			t.Fatalf("OpenActions: %v", err)
		}
		if want := []string{a, b, f}; !slices.Equal(actionIDs(got), want) {
			t.Fatalf("ids = %v, want %v sin el recordatorio %s", actionIDs(got), want, recordatorio)
		}
	})
}

// FindAction resuelve la acción con el código de su contexto y lo que compara una edición (RN-60): título, descripción, delegación y recordatorio. Lo ajeno y lo inexistente son kanban.ErrNotFound (RN-19).
func TestKanbanFindAction(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	u := e.newUser(identidad.RoleMember)
	other := e.newUser(identidad.RoleMember)
	repo, segs := seededKanban(t, e, u.ID)
	otherRepo, otherSegs := seededKanban(t, e, other.ID)
	a := newAction(t, e, u.ID, "a", e.contextID(t, repo, u.ID, "computer"), segs[0].ID, nil)
	ajena := newAction(t, e, other.ID, "ajena", e.contextID(t, otherRepo, other.ID, "computer"), otherSegs[0].ID, nil)

	t.Run("feliz", func(t *testing.T) {
		got, err := repo.FindAction(ctx, u.ID, a)
		if err != nil {
			t.Fatalf("FindAction: %v", err)
		}
		if want := (kanban.ActionSnapshot{ID: a, Done: false, ContextCode: "computer", UpdatedAt: readUpdatedAt(t, e, a), Title: "a", WarnBeforeHours: 24}); got != want {
			t.Fatalf("snapshot = %+v, want %+v", got, want)
		}
	})
	// Cada tipo trae lo suyo: la fecha y la descripción de una común, la persona y el seguimiento de una delegada, y la hora y las horas de aviso de un recordatorio.
	t.Run("común con fecha y descripción", func(t *testing.T) {
		id := newAction(t, e, u.ID, "con fecha", e.contextID(t, repo, u.ID, "computer"), segs[0].ID, nil)
		day := time.Date(2026, 12, 8, 3, 0, 0, 0, time.UTC)
		if _, err := e.pool.Exec(ctx, `UPDATE next_actions SET description = 'Nota' WHERE id = $1`, id); err != nil {
			t.Fatalf("descripción: %v", err)
		}
		if err := repo.SetActionDay(ctx, u.ID, id, &day, nil, nil, ""); err != nil {
			t.Fatalf("SetActionDay: %v", err)
		}
		got, err := repo.FindAction(ctx, u.ID, id)
		if err != nil {
			t.Fatalf("FindAction: %v", err)
		}
		if got.Title != "con fecha" || got.Description == nil || *got.Description != "Nota" || got.ActionDate == nil || !got.ActionDate.Equal(day) || got.Delegation != nil || got.ReminderAt != nil || got.IsReminder {
			t.Fatalf("snapshot = %+v, want título, descripción y fecha, sin delegación ni recordatorio", got)
		}
	})
	t.Run("delegada", func(t *testing.T) {
		id := newAction(t, e, u.ID, "Pedir el informe", e.contextID(t, repo, u.ID, "computer"), segs[0].ID, nil)
		follow := time.Date(2026, 12, 20, 3, 0, 0, 0, time.UTC)
		if err := repo.MoveAction(ctx, u.ID, id, e.contextID(t, repo, u.ID, "delegate"), &inbox.Delegation{To: "Ana", FollowUp: follow}); err != nil {
			t.Fatalf("MoveAction: %v", err)
		}
		if _, err := e.pool.Exec(ctx, `UPDATE next_actions SET description = 'Con plazo' WHERE id = $1`, id); err != nil {
			t.Fatalf("descripción: %v", err)
		}
		got, err := repo.FindAction(ctx, u.ID, id)
		if err != nil {
			t.Fatalf("FindAction: %v", err)
		}
		if got.ContextCode != "delegate" || got.Title != "Pedir el informe" || got.Description == nil || *got.Description != "Con plazo" {
			t.Fatalf("snapshot = %+v, want contexto Delegar con título y descripción", got)
		}
		if got.Delegation == nil || got.Delegation.To != "Ana" || !got.Delegation.FollowUp.Equal(follow) {
			t.Fatalf("Delegation = %+v, want Ana con seguimiento %v", got.Delegation, follow)
		}
	})
	t.Run("recordatorio", func(t *testing.T) {
		id := newAction(t, e, u.ID, "Llamar al banco", e.contextID(t, repo, u.ID, "computer"), segs[0].ID, nil)
		setReminder(t, e, id)
		at := time.Date(2027, 1, 5, 15, 30, 0, 123456000, time.UTC)
		if err := repo.RescheduleReminder(ctx, u.ID, id, at, 6); err != nil {
			t.Fatalf("RescheduleReminder: %v", err)
		}
		got, err := repo.FindAction(ctx, u.ID, id)
		if err != nil {
			t.Fatalf("FindAction: %v", err)
		}
		if !got.IsReminder || got.ReminderAt == nil || !got.ReminderAt.Equal(at) || got.WarnBeforeHours != 6 || got.Description != nil || got.Delegation != nil {
			t.Fatalf("snapshot = %+v, want recordatorio a %v con 6 horas de aviso", got, at)
		}
	})
	for _, tt := range []struct{ name, id string }{{"ajena", ajena}, {"inexistente", e.newID()}} {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := repo.FindAction(ctx, u.ID, tt.id); !errors.Is(err, kanban.ErrNotFound) {
				t.Fatalf("err = %v, want ErrNotFound", err)
			}
		})
	}
}

// TestKanbanEditRetry corre la edición (RN-60) con el servicio real sobre la base real. Un reintento con la versión vieja y el mismo pedido responde nil y no escribe; otro título con esa versión responde kanban.ErrActionChanged y no cambia nada. Los campos vienen con espacios de sobra, y el recordatorio con nanosegundos, que la base guarda en microsegundos.
func TestKanbanEditRetry(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	u := e.newUser(identidad.RoleMember)
	if _, err := e.pool.Exec(ctx, `UPDATE users SET timezone = 'America/Argentina/Buenos_Aires' WHERE id = $1`, u.ID); err != nil {
		t.Fatalf("zona horaria: %v", err)
	}
	repo, segs := seededKanban(t, e, u.ID)
	svc := kanbansvc.NewService(repo, ids.Generator{}, clock.Fake{T: time.Date(2026, 12, 8, 15, 0, 0, 0, time.UTC)})
	proj := newProject(t, e, u.ID, segs[0].ID)
	computer := e.contextID(t, repo, u.ID, "computer")
	delegate := e.contextID(t, repo, u.ID, "delegate")
	day, persona, follow, warn := "2026-12-09", "  Ana  ", "2026-12-20", 6
	rem := time.Date(2026, 12, 11, 9, 0, 0, 0, time.UTC).Add(789 * time.Nanosecond)

	tests := []struct {
		name  string
		setup func(t *testing.T) string // crea la acción y devuelve su id
		body  inbound.EditInput         // el pedido que se reenvía; UpdatedAt se fija en el test
	}{
		{
			name:  "común con fecha",
			setup: func(t *testing.T) string { return newAction(t, e, u.ID, "Revisar", computer, segs[0].ID, nil) },
			body:  inbound.EditInput{Title: "  Revisar contrato  ", Description: "  Nota  ", ActionDate: &day},
		},
		{
			name: "delegada",
			setup: func(t *testing.T) string {
				a, err := svc.CreateNextAction(ctx, u.ID, inbound.CreateNextActionCommand{Title: "Pedir", ContextID: delegate, ProjectID: proj, DelegatedTo: &persona, FollowUpDate: &follow})
				if err != nil {
					t.Fatalf("CreateNextAction: %v", err)
				}
				return a.ID
			},
			body: inbound.EditInput{Title: "  Pedir el informe  ", Description: "  Con plazo  ", DelegatedTo: &persona, FollowUpDate: &follow},
		},
		{
			name: "recordatorio con nanosegundos",
			setup: func(t *testing.T) string {
				id := newAction(t, e, u.ID, "Llamar", computer, segs[0].ID, nil)
				setReminder(t, e, id)
				return id
			},
			body: inbound.EditInput{Title: "  Llamar al banco  ", ReminderAt: &rem, WarnBeforeHours: &warn},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			id := tt.setup(t)
			storedTitle := func() string {
				t.Helper()
				a, err := repo.FindAction(ctx, u.ID, id)
				if err != nil {
					t.Fatalf("FindAction: %v", err)
				}
				return a.Title
			}
			v0 := readUpdatedAt(t, e, id) // la versión que vio el cliente
			body := tt.body
			body.UpdatedAt = v0
			if err := svc.EditNextAction(ctx, u.ID, id, body); err != nil {
				t.Fatalf("primer guardado: %v", err)
			}
			v1 := readUpdatedAt(t, e, id)
			if v1.Equal(v0) || storedTitle() != strings.TrimSpace(body.Title) {
				t.Fatalf("el primer guardado no quedó: updated_at %v, título %q", v1, storedTitle())
			}
			if err := svc.EditNextAction(ctx, u.ID, id, body); err != nil {
				t.Fatalf("reintento con la versión vieja: %v, want nil", err)
			}
			if v := readUpdatedAt(t, e, id); !v.Equal(v1) {
				t.Fatalf("el reintento escribió: updated_at = %v, want %v", v, v1)
			}
			other := body
			other.Title = "Otro título"
			if err := svc.EditNextAction(ctx, u.ID, id, other); !errors.Is(err, kanban.ErrActionChanged) {
				t.Fatalf("título distinto: err = %v, want ErrActionChanged", err)
			}
			if v := readUpdatedAt(t, e, id); !v.Equal(v1) || storedTitle() != strings.TrimSpace(body.Title) {
				t.Fatalf("el conflicto cambió la acción: updated_at = %v, título %q", v, storedTitle())
			}
		})
	}
}

// MoveAction cambia el contexto de la acción. Lo ajeno y lo inexistente, la acción y el contexto, son kanban.ErrNotFound; una acción hecha, kanban.ErrAlreadyDone. Ningún error cambia la acción.
func TestKanbanMoveAction(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	u := e.newUser(identidad.RoleMember)
	other := e.newUser(identidad.RoleMember)
	repo, segs := seededKanban(t, e, u.ID)
	otherRepo, otherSegs := seededKanban(t, e, other.ID)
	computer := e.contextID(t, repo, u.ID, "computer")
	rock := e.contextID(t, repo, u.ID, "rock")
	otherComputer := e.contextID(t, otherRepo, other.ID, "computer")
	otherRock := e.contextID(t, otherRepo, other.ID, "rock")

	t.Run("feliz", func(t *testing.T) {
		a := newAction(t, e, u.ID, "Mover", computer, segs[0].ID, nil)
		if err := repo.MoveAction(ctx, u.ID, a, rock, nil); err != nil {
			t.Fatalf("MoveAction: %v", err)
		}
		if _, _, got := readAction(t, e, a); got != rock {
			t.Fatalf("contexto = %s, want %s", got, rock)
		}
	})
	t.Run("acción ajena", func(t *testing.T) {
		ajena := newAction(t, e, other.ID, "Ajena", otherComputer, otherSegs[0].ID, nil)
		if err := repo.MoveAction(ctx, u.ID, ajena, rock, nil); !errors.Is(err, kanban.ErrNotFound) {
			t.Fatalf("err = %v, want ErrNotFound", err)
		}
		if _, _, got := readAction(t, e, ajena); got != otherComputer {
			t.Fatalf("contexto ajeno = %s, want sin cambios (%s)", got, otherComputer)
		}
	})
	t.Run("acción inexistente", func(t *testing.T) {
		if err := repo.MoveAction(ctx, u.ID, e.newID(), rock, nil); !errors.Is(err, kanban.ErrNotFound) {
			t.Fatalf("err = %v, want ErrNotFound", err)
		}
	})
	t.Run("contexto ajeno", func(t *testing.T) {
		a := newAction(t, e, u.ID, "Contexto ajeno", computer, segs[0].ID, nil)
		if err := repo.MoveAction(ctx, u.ID, a, otherRock, nil); !errors.Is(err, kanban.ErrNotFound) {
			t.Fatalf("err = %v, want ErrNotFound", err)
		}
		if _, _, got := readAction(t, e, a); got != computer {
			t.Fatalf("contexto = %s, want sin cambios (%s)", got, computer)
		}
	})
	t.Run("contexto inexistente", func(t *testing.T) {
		a := newAction(t, e, u.ID, "Contexto inexistente", computer, segs[0].ID, nil)
		if err := repo.MoveAction(ctx, u.ID, a, e.newID(), nil); !errors.Is(err, kanban.ErrNotFound) {
			t.Fatalf("err = %v, want ErrNotFound", err)
		}
	})
	t.Run("acción hecha", func(t *testing.T) {
		a := newAction(t, e, u.ID, "Hecha", computer, segs[0].ID, nil)
		setDone(t, e, a)
		if err := repo.MoveAction(ctx, u.ID, a, rock, nil); !errors.Is(err, kanban.ErrAlreadyDone) {
			t.Fatalf("err = %v, want ErrAlreadyDone", err)
		}
		if done, _, got := readAction(t, e, a); !done || got != computer {
			t.Fatalf("hecha = %v, contexto = %s; want hecha y en %s", done, got, computer)
		}
	})
}

// setDelegation fija persona y fecha de Delegar directo en SQL, para armar el caso sin pasar por el repo que se prueba.
func setDelegation(t *testing.T, e *testEnv, actionID string, d inbox.Delegation) {
	t.Helper()
	if _, err := e.pool.Exec(context.Background(),
		`UPDATE next_actions SET delegated_to = $2, follow_up_date = $3 WHERE id = $1`, actionID, d.To, d.FollowUp); err != nil {
		t.Fatalf("fijar delegación: %v", err)
	}
}

// requireDelegation afirma la delegación de la acción en la base. want nil exige NULL en los dos campos (RN-37).
func requireDelegation(t *testing.T, e *testEnv, actionID string, want *inbox.Delegation) {
	t.Helper()
	var to *string
	var followUp *time.Time
	if err := e.pool.QueryRow(context.Background(),
		`SELECT delegated_to, follow_up_date FROM next_actions WHERE id = $1`, actionID).Scan(&to, &followUp); err != nil {
		t.Fatalf("leer delegación: %v", err)
	}
	got := "NULL, NULL"
	if to != nil && followUp != nil {
		got = *to + ", " + followUp.Format(time.DateOnly)
	}
	if want == nil {
		if got != "NULL, NULL" {
			t.Fatalf("delegación = %s; want NULL en los dos campos", got)
		}
		return
	}
	if to == nil || followUp == nil || *to != want.To || !followUp.Equal(want.FollowUp) {
		t.Fatalf("delegación = %s; want %s, %s", got, want.To, want.FollowUp.Format(time.DateOnly))
	}
}

// Mover a Delegar guarda persona y fecha; salir las borra y Delegar a Delegar las reemplaza (RN-37). Lo ajeno responde 404 sin escribir (RN-19). Un recordatorio no se delega (RN-37), y se prueba por el servicio: es el que lee is_reminder.
func TestKanbanMoveActionDelegation(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	u := e.newUser(identidad.RoleMember)
	other := e.newUser(identidad.RoleMember)
	repo, segs := seededKanban(t, e, u.ID)
	otherRepo, otherSegs := seededKanban(t, e, other.ID)
	computer := e.contextID(t, repo, u.ID, "computer")
	delegate := e.contextID(t, repo, u.ID, inbox.DelegateContextCode)
	otherDelegate := e.contextID(t, otherRepo, other.ID, inbox.DelegateContextCode)
	ana := &inbox.Delegation{To: "Ana", FollowUp: time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC)}
	luis := &inbox.Delegation{To: "Luis", FollowUp: time.Date(2027, 1, 5, 0, 0, 0, 0, time.UTC)}

	t.Run("a Delegar guarda persona y fecha", func(t *testing.T) {
		a := newAction(t, e, u.ID, "Pedir", computer, segs[0].ID, nil)
		if err := repo.MoveAction(ctx, u.ID, a, delegate, ana); err != nil {
			t.Fatalf("MoveAction: %v", err)
		}
		requireDelegation(t, e, a, ana)
		board, err := repo.OpenActions(ctx, u.ID, kanban.Filter{})
		if err != nil || len(board) != 1 {
			t.Fatalf("OpenActions: %v, %v", board, err)
		}
		if d := board[0].Delegation; d == nil || d.To != ana.To || !d.FollowUp.Equal(ana.FollowUp) {
			t.Fatalf("delegación en tablero: %v", d)
		}
	})
	t.Run("de Delegar a Delegar reemplaza las dos", func(t *testing.T) {
		a := newAction(t, e, u.ID, "Reemplazar", delegate, segs[0].ID, nil)
		setDelegation(t, e, a, *ana)
		if err := repo.MoveAction(ctx, u.ID, a, delegate, luis); err != nil {
			t.Fatalf("MoveAction: %v", err)
		}
		requireDelegation(t, e, a, luis)
	})
	t.Run("salir de Delegar borra las dos", func(t *testing.T) {
		a := newAction(t, e, u.ID, "Salir", delegate, segs[0].ID, nil)
		setDelegation(t, e, a, *ana)
		if err := repo.MoveAction(ctx, u.ID, a, computer, nil); err != nil {
			t.Fatalf("MoveAction: %v", err)
		}
		requireDelegation(t, e, a, nil)
	})
	t.Run("acción ajena responde no encontrado y no escribe (RN-19)", func(t *testing.T) {
		ajena := newAction(t, e, other.ID, "Ajena", otherDelegate, otherSegs[0].ID, nil)
		if err := repo.MoveAction(ctx, u.ID, ajena, delegate, ana); !errors.Is(err, kanban.ErrNotFound) {
			t.Fatalf("err = %v, want ErrNotFound", err)
		}
		requireDelegation(t, e, ajena, nil)
	})
	t.Run("recordatorio: en Delegar responde ErrReminderNotDelegable con o sin campos (RN-37)", func(t *testing.T) {
		at := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
		svc := kanbansvc.NewService(repo, ids.Generator{}, clock.Fake{T: at})
		rem := newReminder(t, e, u.ID, "Recordar", computer, segs[0].ID, nil, at.Add(48*time.Hour), 24)
		to, followUp := "Ana", "2026-12-20"
		in := inbound.UpdateInput{ContextID: &delegate, DelegatedTo: &to, FollowUpDate: &followUp}
		if err := svc.UpdateNextAction(ctx, u.ID, rem, in); !errors.Is(err, inbox.ErrReminderNotDelegable) {
			t.Fatalf("err = %v, want ErrReminderNotDelegable", err)
		}
		requireDelegation(t, e, rem, nil)
		if err := svc.UpdateNextAction(ctx, u.ID, rem, inbound.UpdateInput{ContextID: &delegate}); !errors.Is(err, inbox.ErrReminderNotDelegable) {
			t.Fatalf("UpdateNextAction sin campos err = %v, want ErrReminderNotDelegable", err)
		}
		requireDelegation(t, e, rem, nil)
	})
}

// BatchDone marca hechas las acciones del lote o ninguna: el repo corre CheckBatch dentro de una transacción.
func TestKanbanBatchDone(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	u := e.newUser(identidad.RoleMember)
	other := e.newUser(identidad.RoleMember)
	repo, segs := seededKanban(t, e, u.ID)
	otherRepo, otherSegs := seededKanban(t, e, other.ID)
	under := e.contextID(t, repo, u.ID, "under_10_min")
	computer := e.contextID(t, repo, u.ID, "computer")
	otherUnder := e.contextID(t, otherRepo, other.ID, "under_10_min")
	t.Run("feliz: dos de menos de 10 min", func(t *testing.T) {
		x := newAction(t, e, u.ID, "Rápida 1", under, segs[0].ID, nil)
		y := newAction(t, e, u.ID, "Rápida 2", under, segs[0].ID, nil)
		before := dbNow(t, e)
		if err := repo.BatchDone(ctx, u.ID, []string{x, y}); err != nil {
			t.Fatalf("BatchDone: %v", err)
		}
		after := dbNow(t, e)
		for _, id := range []string{x, y} {
			done, doneAt, _ := readAction(t, e, id)
			if !done || doneAt.Before(before) || doneAt.After(after) {
				t.Fatalf("acción %s: hecha = %v, done_at = %v; want hecha entre %v y %v", id, done, doneAt, before, after)
			}
			if updated := readUpdatedAt(t, e, id); !updated.Equal(doneAt) {
				t.Fatalf("acción %s: updated_at = %v, want %v (el mismo instante que done_at)", id, updated, doneAt)
			}
		}
	})
	t.Run("una no es de menos de 10 min: 422 y nada cambia", func(t *testing.T) {
		x := newAction(t, e, u.ID, "Rápida", under, segs[0].ID, nil)
		y := newAction(t, e, u.ID, "Compu", computer, segs[0].ID, nil)
		if err := repo.BatchDone(ctx, u.ID, []string{x, y}); !errors.Is(err, kanban.ErrBatchNotEligible) {
			t.Fatalf("err = %v, want ErrBatchNotEligible", err)
		}
		requireNotDone(t, e, x, y)
	})
	t.Run("una ya hecha: 422 y nada cambia", func(t *testing.T) {
		x := newAction(t, e, u.ID, "Rápida", under, segs[0].ID, nil)
		y := newAction(t, e, u.ID, "Ya hecha", under, segs[0].ID, nil)
		setDone(t, e, y)
		if err := repo.BatchDone(ctx, u.ID, []string{x, y}); !errors.Is(err, kanban.ErrBatchNotEligible) {
			t.Fatalf("err = %v, want ErrBatchNotEligible", err)
		}
		requireNotDone(t, e, x)
	})
	t.Run("una ajena: 404 aunque la otra no cumple", func(t *testing.T) {
		x := newAction(t, e, u.ID, "Compu", computer, segs[0].ID, nil)
		y := newAction(t, e, other.ID, "Ajena", otherUnder, otherSegs[0].ID, nil)
		if err := repo.BatchDone(ctx, u.ID, []string{x, y}); !errors.Is(err, kanban.ErrNotFound) {
			t.Fatalf("err = %v, want ErrNotFound", err)
		}
		requireNotDone(t, e, x, y)
	})
	t.Run("una inexistente: 404 y nada cambia", func(t *testing.T) {
		x := newAction(t, e, u.ID, "Rápida", under, segs[0].ID, nil)
		if err := repo.BatchDone(ctx, u.ID, []string{x, e.newID()}); !errors.Is(err, kanban.ErrNotFound) {
			t.Fatalf("err = %v, want ErrNotFound", err)
		}
		requireNotDone(t, e, x)
	})
}

// InsertContext pone el contexto propio al final: su sort_order supera al de los predefinidos y la lista lo muestra después de ellos.
func TestKanbanInsertContext(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	u := e.newUser(identidad.RoleMember)
	repo, _ := seededKanban(t, e, u.ID)

	var maxDefault int
	if err := e.pool.QueryRow(ctx, `SELECT max(sort_order) FROM contexts WHERE user_id = $1`, u.ID).Scan(&maxDefault); err != nil {
		t.Fatalf("max(sort_order): %v", err)
	}
	insert := func(name string) string {
		t.Helper()
		id := e.newID()
		if err := repo.InsertContext(ctx, u.ID, inbox.Context{ID: id, Code: kanban.CustomContextCode(id), Name: name, Color: inbox.ColorStone}); err != nil {
			t.Fatalf("InsertContext: %v", err)
		}
		return id
	}
	first := insert("Mi contexto")
	second := insert("Otro contexto")

	var s1, s2 int
	if err := e.pool.QueryRow(ctx, `SELECT sort_order FROM contexts WHERE id = $1`, first).Scan(&s1); err != nil {
		t.Fatalf("leer sort_order: %v", err)
	}
	if err := e.pool.QueryRow(ctx, `SELECT sort_order FROM contexts WHERE id = $1`, second).Scan(&s2); err != nil {
		t.Fatalf("leer sort_order: %v", err)
	}
	if s1 <= maxDefault || s2 <= s1 {
		t.Fatalf("sort_order = %d, %d; want mayores que %d y creciente", s1, s2, maxDefault)
	}

	cs, err := repo.ListContexts(ctx, u.ID)
	if err != nil {
		t.Fatalf("ListContexts: %v", err)
	}
	n := len(cs)
	if n != 9 || cs[n-2].ID != first || cs[n-1].ID != second || cs[n-2].IsSystem || cs[n-1].IsSystem {
		t.Fatalf("contextos = %+v; want 7 predefinidos y al final los dos propios, sin is_system", cs)
	}
}

// ListProjects devuelve solo los proyectos del usuario, ordenados por título, con su segmento (RN-19).
func TestKanbanListProjects(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	u := e.newUser(identidad.RoleMember)
	other := e.newUser(identidad.RoleMember)
	repo, segs := seededKanban(t, e, u.ID)
	_, otherSegs := seededKanban(t, e, other.ID)
	insert := func(userID, segmentID, title string) string {
		t.Helper()
		id := e.newID()
		if _, err := e.pool.Exec(ctx, `INSERT INTO projects (id, user_id, segment_id, title) VALUES ($1, $2, $3, $4)`, id, userID, segmentID, title); err != nil {
			t.Fatalf("insertar proyecto: %v", err)
		}
		return id
	}
	beta := insert(u.ID, segs[1].ID, "beta")
	alpha := insert(u.ID, segs[0].ID, "Alfa")
	gamma := insert(u.ID, segs[0].ID, "gamma")
	foreign := insert(other.ID, otherSegs[0].ID, "Del otro")

	got, err := repo.ListProjects(ctx, u.ID, nil)
	if err != nil {
		t.Fatalf("ListProjects: %v", err)
	}
	// Sin estado ni descripción ni fecha en el INSERT: active por defecto, sin descripción, sin fecha y sin acciones.
	want := []inbox.Project{
		{ID: alpha, SegmentID: segs[0].ID, Title: "Alfa", Status: inbox.ProjectActive, AreaIDs: []string{}, GoalIDs: []string{}},
		{ID: beta, SegmentID: segs[1].ID, Title: "beta", Status: inbox.ProjectActive, AreaIDs: []string{}, GoalIDs: []string{}},
		{ID: gamma, SegmentID: segs[0].ID, Title: "gamma", Status: inbox.ProjectActive, AreaIDs: []string{}, GoalIDs: []string{}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("proyectos = %+v, want %+v", got, want)
	}

	otherProjs, err := repo.ListProjects(ctx, other.ID, nil)
	if err != nil || len(otherProjs) != 1 || otherProjs[0].ID != foreign {
		t.Fatalf("proyectos del otro = %+v, %v; want solo %s", otherProjs, err, foreign)
	}

	none, err := repo.ListProjects(ctx, e.newUser(identidad.RoleMember).ID, nil)
	if err != nil || len(none) != 0 {
		t.Fatalf("proyectos de un usuario sin proyectos = %+v, %v; want vacío", none, err)
	}
}

// ListProjects filtra por estado, solo entre los proyectos del usuario. Un estado sin proyectos da una lista vacía.
func TestKanbanListProjectsByStatus(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	u := e.newUser(identidad.RoleMember)
	other := e.newUser(identidad.RoleMember)
	repo, segs := seededKanban(t, e, u.ID)
	_, otherSegs := seededKanban(t, e, other.ID)
	insert := func(userID, segmentID, title, status string) string {
		t.Helper()
		id := e.newID()
		if _, err := e.pool.Exec(ctx, `INSERT INTO projects (id, user_id, segment_id, title, status) VALUES ($1, $2, $3, $4, $5)`, id, userID, segmentID, title, status); err != nil {
			t.Fatalf("insertar proyecto: %v", err)
		}
		return id
	}
	active := insert(u.ID, segs[0].ID, "a activo", "active")
	future := insert(u.ID, segs[0].ID, "b futuro", "future")
	completed := insert(u.ID, segs[1].ID, "c completado", "completed")
	archived := insert(u.ID, segs[1].ID, "d archivado", "archived")
	insert(other.ID, otherSegs[0].ID, "ajeno activo", "active")

	cases := []struct {
		status inbox.ProjectStatus
		want   []string
	}{
		{inbox.ProjectActive, []string{active}},
		{inbox.ProjectFuture, []string{future}},
		{inbox.ProjectCompleted, []string{completed}},
		{inbox.ProjectArchived, []string{archived}},
	}
	for _, tt := range cases {
		t.Run(string(tt.status), func(t *testing.T) {
			got, err := repo.ListProjects(ctx, u.ID, &tt.status)
			if err != nil {
				t.Fatalf("ListProjects: %v", err)
			}
			ids := make([]string, 0, len(got))
			for _, p := range got {
				if p.Status != tt.status {
					t.Fatalf("estado = %q, want %q", p.Status, tt.status)
				}
				ids = append(ids, p.ID)
			}
			if !slices.Equal(ids, tt.want) {
				t.Fatalf("ids = %v, want %v", ids, tt.want)
			}
		})
	}
	t.Run("sin filtro trae todos los estados", func(t *testing.T) {
		got, err := repo.ListProjects(ctx, u.ID, nil)
		if err != nil || len(got) != 4 {
			t.Fatalf("proyectos = %+v, %v; want los 4 del usuario", got, err)
		}
	})
	// El otro usuario solo tiene un proyecto activo: los archivados del usuario no se le cuelan.
	t.Run("un estado sin proyectos propios da vacío", func(t *testing.T) {
		archivedStatus := inbox.ProjectArchived
		got, err := repo.ListProjects(ctx, other.ID, &archivedStatus)
		if err != nil || len(got) != 0 {
			t.Fatalf("proyectos = %+v, %v; want vacío", got, err)
		}
	})
}

// El progreso cuenta las acciones del proyecto: actions_total, hechas o no; actions_done, las hechas (RN-32). Un proyecto sin acciones da 0 y 0, y las acciones de otro proyecto o sin proyecto no suman.
func TestKanbanListProjectsProgress(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	u := e.newUser(identidad.RoleMember)
	repo, segs := seededKanban(t, e, u.ID)
	computer := e.contextID(t, repo, u.ID, "computer")
	work := segs[0].ID
	insert := func(title string) string {
		t.Helper()
		id := e.newID()
		if _, err := e.pool.Exec(ctx, `INSERT INTO projects (id, user_id, segment_id, title) VALUES ($1, $2, $3, $4)`, id, u.ID, work, title); err != nil {
			t.Fatalf("insertar proyecto: %v", err)
		}
		return id
	}
	mixed, allDone, empty, delegada := insert("a mixto"), insert("b todo hecho"), insert("c vacío"), insert("d delegada")
	newAction(t, e, u.ID, "abierta 1", computer, work, mixed)
	newAction(t, e, u.ID, "abierta 2", computer, work, mixed)
	setDone(t, e, newAction(t, e, u.ID, "hecha", computer, work, mixed))
	setDone(t, e, newAction(t, e, u.ID, "hecha 1", computer, work, allDone))
	setDone(t, e, newAction(t, e, u.ID, "hecha 2", computer, work, allDone))
	// Una delegada abierta es pendiente: suma al total y no a las hechas (RN-32, RN-43).
	delegate := e.contextID(t, repo, u.ID, inbox.DelegateContextCode)
	setDelegation(t, e, newAction(t, e, u.ID, "delegada abierta", delegate, work, delegada), inbox.Delegation{To: "Ana", FollowUp: time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC)})
	newAction(t, e, u.ID, "sin proyecto", computer, work, nil)

	got, err := repo.ListProjects(ctx, u.ID, nil)
	if err != nil {
		t.Fatalf("ListProjects: %v", err)
	}
	type progress struct {
		id          string
		total, done int
	}
	var counts []progress
	for _, p := range got {
		counts = append(counts, progress{p.ID, p.ActionsTotal, p.ActionsDone})
	}
	want := []progress{{mixed, 3, 1}, {allDone, 2, 2}, {empty, 0, 0}, {delegada, 1, 0}}
	if !slices.Equal(counts, want) {
		t.Fatalf("conteos = %+v, want %+v", counts, want)
	}
}

// FindProjectDetail devuelve el proyecto con el conteo de ListProjects y solo sus acciones: abiertas por id, luego hechas. Lo ajeno o inexistente es kanban.ErrNotFound (RN-19); un id que no es uuid también.
func TestKanbanFindProjectDetail(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	u := e.newUser(identidad.RoleMember)
	other := e.newUser(identidad.RoleMember)
	repo, segs := seededKanban(t, e, u.ID)
	work, personal := segs[0].ID, segs[1].ID
	computer := e.contextID(t, repo, u.ID, "computer")
	proj := newProject(t, e, u.ID, work)
	otherProj := newProject(t, e, u.ID, personal)
	open := []string{newAction(t, e, u.ID, "abierta 1", computer, work, proj), newAction(t, e, u.ID, "abierta 2", computer, personal, proj)}
	done := newAction(t, e, u.ID, "hecha", computer, work, proj)
	setDone(t, e, done)
	newAction(t, e, u.ID, "de otro proyecto", computer, work, otherProj)
	newAction(t, e, u.ID, "sin proyecto", computer, work, nil)
	slices.Sort(open)
	want := append(slices.Clone(open), done)

	got, err := repo.FindProjectDetail(ctx, u.ID, proj)
	if err != nil {
		t.Fatalf("FindProjectDetail: %v", err)
	}

	t.Run("proyecto con el conteo de ListProjects", func(t *testing.T) {
		wantProject := inbox.Project{ID: proj, SegmentID: work, Title: "Proyecto de prueba", Status: inbox.ProjectActive, AreaIDs: []string{}, GoalIDs: []string{}, ActionsTotal: 3, ActionsDone: 1}
		if !reflect.DeepEqual(got.Project, wantProject) {
			t.Fatalf("proyecto = %+v, want %+v", got.Project, wantProject)
		}
	})
	t.Run("acciones: abiertas por id con done false, luego la hecha con done true", func(t *testing.T) {
		if ids := actionIDs(got.Actions); !slices.Equal(ids, want) {
			t.Fatalf("acciones = %v, want %v (abiertas por id, luego hechas)", ids, want)
		}
		for _, a := range got.Actions {
			if a.UserID != u.ID || a.ProjectID == nil || *a.ProjectID != proj {
				t.Fatalf("acción = %+v, want del usuario y del proyecto", a)
			}
			if wantDone := a.ID == done; a.Done != wantDone {
				t.Fatalf("acción %s: done = %v, want %v", a.ID, a.Done, wantDone)
			}
		}
	})

	t.Run("proyecto ajeno: no encontrado", func(t *testing.T) {
		if _, err := repo.FindProjectDetail(ctx, other.ID, proj); !errors.Is(err, kanban.ErrNotFound) {
			t.Fatalf("err = %v, want kanban.ErrNotFound", err)
		}
	})
	t.Run("proyecto inexistente o id que no es uuid: no encontrado", func(t *testing.T) {
		for _, id := range []string{e.newID(), "no-es-un-uuid"} {
			if _, err := repo.FindProjectDetail(ctx, u.ID, id); !errors.Is(err, kanban.ErrNotFound) {
				t.Fatalf("id %q: err = %v, want kanban.ErrNotFound", id, err)
			}
		}
	})
}

// TestKanbanFindProjectDetailSnapshot afirma que el detalle sale de una misma foto (REPEATABLE READ): un UPDATE que commitea entre la consulta del proyecto y la de sus acciones no se ve. Con lecturas sueltas, la de las acciones vería el título nuevo.
func TestKanbanFindProjectDetailSnapshot(t *testing.T) {
	e := newTestEnv(t)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	u := e.newUser(identidad.RoleMember)
	repo, segs := seededKanban(t, e, u.ID)
	computer := e.contextID(t, repo, u.ID, "computer")
	proj := newProject(t, e, u.ID, segs[0].ID)
	action := newAction(t, e, u.ID, "título anterior", computer, segs[0].ID, proj)

	// La segunda consulta de FindProjectDetail hace JOIN con segments; la primera no la toca. Con segments bloqueada, la goroutine toma el snapshot con la primera y queda esperando la segunda.
	holder, err := e.pool.Begin(ctx)
	if err != nil {
		t.Fatalf("abrir transacción: %v", err)
	}
	t.Cleanup(func() { _ = holder.Rollback(context.Background()) }) // si el test corta antes, suelta el bloqueo: si no, el DELETE del usuario se colgaría
	var holderPID int32
	if err := holder.QueryRow(ctx, `SELECT pg_backend_pid()`).Scan(&holderPID); err != nil {
		t.Fatalf("leer pid: %v", err)
	}
	if _, err := holder.Exec(ctx, `LOCK TABLE segments IN ACCESS EXCLUSIVE MODE`); err != nil {
		t.Fatalf("bloquear segments: %v", err)
	}

	type detailRead struct {
		d   inbox.ProjectDetail
		err error
	}
	res := make(chan detailRead, 1)
	go func() {
		d, err := repo.FindProjectDetail(ctx, u.ID, proj)
		res <- detailRead{d, err}
	}()
	waitBlockedBy(t, e, holderPID, 1)

	// Desde otra conexión, en autocommit: cambia solo el título, así que no toma locks de FK sobre segments.
	tag, err := e.pool.Exec(ctx, `UPDATE next_actions SET title = $3 WHERE id = $1 AND user_id = $2`, action, u.ID, "título nuevo")
	if err != nil {
		t.Fatalf("UPDATE de la acción: %v", err)
	}
	if tag.RowsAffected() != 1 {
		t.Fatalf("UPDATE tocó %d filas, want 1", tag.RowsAffected())
	}
	if err := holder.Rollback(ctx); err != nil {
		t.Fatalf("soltar el bloqueo: %v", err)
	}

	var got detailRead
	select {
	case got = <-res:
	case <-ctx.Done():
		t.Fatalf("FindProjectDetail no terminó: %v", ctx.Err())
	}
	if got.err != nil {
		t.Fatalf("FindProjectDetail: %v", got.err)
	}
	if len(got.d.Actions) != 1 || got.d.Actions[0].Title != "título anterior" {
		t.Fatalf("acciones = %+v, want una con el título anterior (la foto de antes del UPDATE)", got.d.Actions)
	}
}

// projectStatus lee el estado guardado del proyecto, para afirmar que un cambio no se aplicó.
func projectStatus(t *testing.T, repo KanbanRepository, userID, projectID string) inbox.ProjectStatus {
	t.Helper()
	d, err := repo.FindProjectDetail(context.Background(), userID, projectID)
	if err != nil {
		t.Fatalf("FindProjectDetail: %v", err)
	}
	return d.Project.Status
}

// UpdateProjectStatus aplica la regla de cierre (RN-31) dentro de su transacción: sin confirmación, cerrar con acciones abiertas no cambia nada; con confirmación, cierra las abiertas con done_at y cambia el estado.
func TestKanbanUpdateProjectStatus(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	u := e.newUser(identidad.RoleMember)
	other := e.newUser(identidad.RoleMember)
	repo, segs := seededKanban(t, e, u.ID)
	work := segs[0].ID
	computer := e.contextID(t, repo, u.ID, "computer")

	t.Run("cierre sin confirmar con acciones abiertas: OpenActionsError y nada cambia", func(t *testing.T) {
		proj := newProject(t, e, u.ID, work)
		open := []string{newAction(t, e, u.ID, "abierta 1", computer, work, proj), newAction(t, e, u.ID, "abierta 2", computer, work, proj)}
		_, err := repo.UpdateProjectStatus(ctx, u.ID, proj, inbox.ProjectCompleted, false, nil)
		var oae kanban.OpenActionsError
		if !errors.As(err, &oae) || oae.Count != 2 {
			t.Fatalf("err = %v, want OpenActionsError{Count: 2}", err)
		}
		if s := projectStatus(t, repo, u.ID, proj); s != inbox.ProjectActive {
			t.Fatalf("estado = %q, want active (sin cambios)", s)
		}
		requireNotDone(t, e, open...)
	})

	t.Run("cierre confirmado: cierra las abiertas con done_at y cambia el estado", func(t *testing.T) {
		proj := newProject(t, e, u.ID, work)
		open := []string{newAction(t, e, u.ID, "abierta 1", computer, work, proj), newAction(t, e, u.ID, "abierta 2", computer, work, proj)}
		setDone(t, e, newAction(t, e, u.ID, "hecha", computer, work, proj))
		before := dbNow(t, e)
		got, err := repo.UpdateProjectStatus(ctx, u.ID, proj, inbox.ProjectArchived, true, nil)
		if err != nil {
			t.Fatalf("UpdateProjectStatus: %v", err)
		}
		after := dbNow(t, e)
		if got.Status != inbox.ProjectArchived || got.ActionsTotal != 3 || got.ActionsDone != 3 {
			t.Fatalf("proyecto = %+v, want archived con 3 de 3 hechas", got)
		}
		var closedAt time.Time
		for _, id := range open {
			done, doneAt, _ := readAction(t, e, id)
			if !done || doneAt.Before(before) || doneAt.After(after) {
				t.Fatalf("acción %s: done = %v, done_at = %v, want true y entre %v y %v", id, done, doneAt, before, after)
			}
			if updated := readUpdatedAt(t, e, id); !updated.Equal(doneAt) {
				t.Fatalf("acción %s: updated_at = %v, want %v (el mismo instante que done_at)", id, updated, doneAt)
			}
			closedAt = doneAt
		}
		if _, updatedAt, _ := projectState(t, e, repo, u.ID, proj); !updatedAt.Equal(closedAt) {
			t.Fatalf("proyecto: updated_at = %v, want %v (el cierre sella el proyecto con el mismo instante)", updatedAt, closedAt)
		}
	})

	t.Run("cierre sin acciones abiertas: cambia el estado sin confirmar", func(t *testing.T) {
		proj := newProject(t, e, u.ID, work)
		setDone(t, e, newAction(t, e, u.ID, "hecha", computer, work, proj))
		got, err := repo.UpdateProjectStatus(ctx, u.ID, proj, inbox.ProjectCompleted, false, nil)
		if err != nil || got.Status != inbox.ProjectCompleted {
			t.Fatalf("got %+v, %v; want completed sin error", got, err)
		}
	})

	t.Run("transiciones libres entre los cuatro estados; active y future no piden confirmación", func(t *testing.T) {
		proj := newProject(t, e, u.ID, work)
		open := newAction(t, e, u.ID, "abierta", computer, work, proj)
		for _, to := range []inbox.ProjectStatus{inbox.ProjectFuture, inbox.ProjectActive} {
			got, err := repo.UpdateProjectStatus(ctx, u.ID, proj, to, false, nil)
			if err != nil || got.Status != to {
				t.Fatalf("pasar a %s: got %+v, %v; want sin error", to, got, err)
			}
		}
		if _, err := repo.UpdateProjectStatus(ctx, u.ID, proj, inbox.ProjectArchived, false, nil); !errors.As(err, new(kanban.OpenActionsError)) {
			t.Fatalf("archivar sin confirmar: err = %v, want OpenActionsError", err)
		}
		if got, err := repo.UpdateProjectStatus(ctx, u.ID, proj, inbox.ProjectArchived, true, nil); err != nil || got.Status != inbox.ProjectArchived {
			t.Fatalf("archivar confirmado: got %+v, %v", got, err)
		}
		// Reabrir: completed y archived vuelven a active sin confirmación; la acción ya quedó hecha por el cierre.
		if got, err := repo.UpdateProjectStatus(ctx, u.ID, proj, inbox.ProjectActive, false, nil); err != nil || got.Status != inbox.ProjectActive {
			t.Fatalf("reabrir: got %+v, %v", got, err)
		}
		if got, err := repo.UpdateProjectStatus(ctx, u.ID, proj, inbox.ProjectCompleted, false, nil); err != nil || got.Status != inbox.ProjectCompleted {
			t.Fatalf("completar sin abiertas: got %+v, %v", got, err)
		}
		if done, _, _ := readAction(t, e, open); !done {
			t.Fatalf("acción %s quedó abierta, want hecha por el cierre confirmado", open)
		}
	})

	// RN-31: con un destino que no cierra, la confirmación se ignora y las acciones abiertas no cambian.
	t.Run("active y future con confirmación: no cierran acciones", func(t *testing.T) {
		for _, to := range []inbox.ProjectStatus{inbox.ProjectActive, inbox.ProjectFuture} {
			proj := newProject(t, e, u.ID, work)
			open := newAction(t, e, u.ID, "abierta", computer, work, proj)
			got, err := repo.UpdateProjectStatus(ctx, u.ID, proj, to, true, nil)
			if err != nil || got.Status != to || got.ActionsDone != 0 {
				t.Fatalf("pasar a %s con confirmación: got %+v, %v; want estado nuevo y sin hechas", to, got, err)
			}
			requireNotDone(t, e, open)
		}
	})

	// Cualquier par de estados distintos se puede pasar sin acciones abiertas (RN-30).
	states := []inbox.ProjectStatus{inbox.ProjectActive, inbox.ProjectFuture, inbox.ProjectCompleted, inbox.ProjectArchived}
	for _, from := range states {
		for _, to := range states {
			if from == to {
				continue
			}
			t.Run("sin acciones: "+string(from)+" a "+string(to), func(t *testing.T) {
				proj := newProject(t, e, u.ID, work)
				if from != inbox.ProjectActive {
					if _, err := repo.UpdateProjectStatus(ctx, u.ID, proj, from, false, nil); err != nil {
						t.Fatalf("preparar en %s: %v", from, err)
					}
				}
				got, err := repo.UpdateProjectStatus(ctx, u.ID, proj, to, false, nil)
				if err != nil || got.Status != to {
					t.Fatalf("pasar a %s: got %+v, %v; want sin error", to, got, err)
				}
			})
		}
	}

	t.Run("proyecto ajeno: no encontrado y no cambia nada", func(t *testing.T) {
		proj := newProject(t, e, u.ID, work)
		open := newAction(t, e, u.ID, "abierta", computer, work, proj)
		if _, err := repo.UpdateProjectStatus(ctx, other.ID, proj, inbox.ProjectArchived, true, nil); !errors.Is(err, kanban.ErrNotFound) {
			t.Fatalf("err = %v, want kanban.ErrNotFound", err)
		}
		if s := projectStatus(t, repo, u.ID, proj); s != inbox.ProjectActive {
			t.Fatalf("estado = %q, want active (sin cambios)", s)
		}
		requireNotDone(t, e, open)
	})

	t.Run("proyecto inexistente o id que no es uuid: no encontrado", func(t *testing.T) {
		for _, id := range []string{e.newID(), "no-es-un-uuid"} {
			if _, err := repo.UpdateProjectStatus(ctx, u.ID, id, inbox.ProjectArchived, true, nil); !errors.Is(err, kanban.ErrNotFound) {
				t.Fatalf("id %q: err = %v, want kanban.ErrNotFound", id, err)
			}
		}
	})
}

// InsertProject guarda estado, descripción y fecha objetivo, y el listado los devuelve. Un segmento ajeno o inexistente es kanban.ErrNotFound (RN-19) y no guarda nada.
func TestKanbanInsertProject(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	u := e.newUser(identidad.RoleMember)
	other := e.newUser(identidad.RoleMember)
	repo, segs := seededKanban(t, e, u.ID)
	_, otherSegs := seededKanban(t, e, other.ID)

	t.Run("feliz con todos los campos", func(t *testing.T) {
		desc, target := "Reservar en marzo", time.Date(2027, 3, 15, 0, 0, 0, 0, time.UTC)
		p := inbox.Project{ID: e.newID(), UserID: u.ID, SegmentID: segs[1].ID, Title: "Viaje", Status: inbox.ProjectFuture, Description: &desc, TargetDate: &target}
		if err := repo.InsertProject(ctx, p); err != nil {
			t.Fatalf("InsertProject: %v", err)
		}
		got, err := repo.ListProjects(ctx, u.ID, nil)
		if err != nil || len(got) != 1 {
			t.Fatalf("ListProjects = %+v, %v; want el proyecto", got, err)
		}
		g := got[0]
		if g.ID != p.ID || g.SegmentID != segs[1].ID || g.Title != "Viaje" || g.Status != inbox.ProjectFuture {
			t.Fatalf("proyecto = %+v, want %+v", g, p)
		}
		if g.Description == nil || *g.Description != desc || g.TargetDate == nil || !g.TargetDate.Equal(target) {
			t.Fatalf("descripción = %v, fecha = %v; want %q y %v", g.Description, g.TargetDate, desc, target)
		}
	})
	t.Run("sin descripción ni fecha queda en NULL", func(t *testing.T) {
		id := e.newID()
		if err := repo.InsertProject(ctx, inbox.Project{ID: id, UserID: u.ID, SegmentID: segs[0].ID, Title: "Mínimo", Status: inbox.ProjectActive}); err != nil {
			t.Fatalf("InsertProject: %v", err)
		}
		var desc, target *string
		if err := e.pool.QueryRow(ctx, `SELECT description, target_date::text FROM projects WHERE id = $1`, id).Scan(&desc, &target); err != nil {
			t.Fatalf("leer proyecto: %v", err)
		}
		if desc != nil || target != nil {
			t.Fatalf("descripción = %v, fecha = %v; want NULL y NULL", desc, target)
		}
	})
	for _, tt := range []struct{ name, segmentID string }{{"segmento ajeno", otherSegs[0].ID}, {"segmento inexistente", e.newID()}} {
		t.Run(tt.name, func(t *testing.T) {
			id := e.newID()
			err := repo.InsertProject(ctx, inbox.Project{ID: id, UserID: u.ID, SegmentID: tt.segmentID, Title: "No entra", Status: inbox.ProjectActive})
			if !errors.Is(err, kanban.ErrNotFound) {
				t.Fatalf("err = %v, want ErrNotFound", err)
			}
			var n int
			if err := e.pool.QueryRow(ctx, `SELECT count(*) FROM projects WHERE id = $1`, id).Scan(&n); err != nil || n != 0 {
				t.Fatalf("filas = %d, %v; want 0", n, err)
			}
		})
	}
}

// target_date es un instante (ADR-0014): el inicio del día local del usuario. La lectura lo devuelve igual aunque time.Local sea otra zona horaria, y el día se ve en la zona del usuario (issue #23).
func TestKanbanTargetDateKeepsCalendarDay(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	loc, err := time.LoadLocation("America/Argentina/Buenos_Aires")
	if err != nil {
		t.Fatalf("LoadLocation: %v", err)
	}
	orig := time.Local
	time.Local = loc
	t.Cleanup(func() { time.Local = orig })
	u := e.newUser(identidad.RoleMember)
	repo, segs := seededKanban(t, e, u.ID)
	target := dayStart(t, "2026-12-15")
	if err := repo.InsertProject(ctx, inbox.Project{ID: e.newID(), UserID: u.ID, SegmentID: segs[0].ID, Title: "Zona horaria", Status: inbox.ProjectActive, TargetDate: &target}); err != nil {
		t.Fatalf("InsertProject: %v", err)
	}
	got, err := repo.ListProjects(ctx, u.ID, nil)
	if err != nil || len(got) != 1 || got[0].TargetDate == nil {
		t.Fatalf("ListProjects = %+v, %v; want el proyecto con fecha", got, err)
	}
	if !got[0].TargetDate.Equal(target) {
		t.Fatalf("target_date = %v, want %v", got[0].TargetDate, target)
	}
	if d := got[0].TargetDate.In(loc).Format(time.DateOnly); d != "2026-12-15" {
		t.Fatalf("target_date en la zona del usuario = %q, want 2026-12-15", d)
	}
}

// CheckFilter pasa sin filtro y con lo propio; un segmento o proyecto inexistente o ajeno es kanban.ErrNotFound (RN-19).
func TestKanbanCheckFilter(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	u := e.newUser(identidad.RoleMember)
	other := e.newUser(identidad.RoleMember)
	repo, segs := seededKanban(t, e, u.ID)
	_, otherSegs := seededKanban(t, e, other.ID)
	work := segs[0].ID
	proj := newProject(t, e, u.ID, work)
	otherProj := newProject(t, e, other.ID, otherSegs[0].ID)
	missing := e.newID()

	cases := []struct {
		name    string
		filter  kanban.Filter
		wantErr error
	}{
		{"sin filtro", kanban.Filter{}, nil},
		{"segmento propio", kanban.Filter{SegmentID: &work}, nil},
		{"proyecto propio", kanban.Filter{ProjectID: &proj}, nil},
		{"segmento ajeno", kanban.Filter{SegmentID: &otherSegs[0].ID}, kanban.ErrNotFound},
		{"segmento inexistente", kanban.Filter{SegmentID: &missing}, kanban.ErrNotFound},
		{"proyecto ajeno", kanban.Filter{ProjectID: &otherProj}, kanban.ErrNotFound},
		{"segmento propio y proyecto ajeno", kanban.Filter{SegmentID: &work, ProjectID: &otherProj}, kanban.ErrNotFound},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			if err := repo.CheckFilter(ctx, u.ID, tt.filter); !errors.Is(err, tt.wantErr) {
				t.Fatalf("err = %v, want %v", err, tt.wantErr)
			}
		})
	}
}

// Los filtros del tablero se guardan por usuario en user_settings. Un segmento o proyecto ajeno es kanban.ErrNotFound (RN-19); borrar el segmento deja el filtro sin segmento.
func TestKanbanFilters(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	u := e.newUser(identidad.RoleMember)
	other := e.newUser(identidad.RoleMember)
	repo, segs := seededKanban(t, e, u.ID)
	_, otherSegs := seededKanban(t, e, other.ID)
	work, personal := segs[0].ID, segs[1].ID

	t.Run("sin fila: filtro vacío", func(t *testing.T) {
		f, err := repo.Filters(ctx, u.ID)
		if err != nil || f.SegmentID != nil || f.ProjectID != nil {
			t.Fatalf("Filters = %+v, %v; want vacío y nil", f, err)
		}
	})
	t.Run("guardar, leer y quitar", func(t *testing.T) {
		proj := newProject(t, e, u.ID, work)
		if err := repo.SaveFilters(ctx, u.ID, kanban.Filter{SegmentID: &work, ProjectID: &proj}); err != nil {
			t.Fatalf("SaveFilters: %v", err)
		}
		f, err := repo.Filters(ctx, u.ID)
		if err != nil || f.SegmentID == nil || *f.SegmentID != work || f.ProjectID == nil || *f.ProjectID != proj {
			t.Fatalf("Filters = %+v, %v; want %s y %s", f, err, work, proj)
		}
		if err := repo.SaveFilters(ctx, u.ID, kanban.Filter{}); err != nil {
			t.Fatalf("SaveFilters vacío: %v", err)
		}
		f, err = repo.Filters(ctx, u.ID)
		if err != nil || f.SegmentID != nil || f.ProjectID != nil {
			t.Fatalf("Filters tras quitar = %+v, %v; want vacío", f, err)
		}
	})
	t.Run("segmento o proyecto ajenos: 404 y el filtro no cambia", func(t *testing.T) {
		if err := repo.SaveFilters(ctx, u.ID, kanban.Filter{SegmentID: &otherSegs[0].ID}); !errors.Is(err, kanban.ErrNotFound) {
			t.Fatalf("segmento ajeno: err = %v, want ErrNotFound", err)
		}
		otherProj := newProject(t, e, other.ID, otherSegs[0].ID)
		if err := repo.SaveFilters(ctx, u.ID, kanban.Filter{ProjectID: &otherProj}); !errors.Is(err, kanban.ErrNotFound) {
			t.Fatalf("proyecto ajeno: err = %v, want ErrNotFound", err)
		}
		f, err := repo.Filters(ctx, u.ID)
		if err != nil || f.SegmentID != nil || f.ProjectID != nil {
			t.Fatalf("Filters tras intentos ajenos = %+v, %v; want vacío", f, err)
		}
	})
	t.Run("borrar el segmento deja el filtro sin segmento", func(t *testing.T) {
		if err := repo.SaveFilters(ctx, u.ID, kanban.Filter{SegmentID: &personal}); err != nil {
			t.Fatalf("SaveFilters: %v", err)
		}
		if _, err := e.pool.Exec(ctx, `DELETE FROM segments WHERE id = $1`, personal); err != nil {
			t.Fatalf("borrar segmento: %v", err)
		}
		f, err := repo.Filters(ctx, u.ID)
		if err != nil || f.SegmentID != nil {
			t.Fatalf("SegmentID = %v, err = %v; want nil", f.SegmentID, err)
		}
	})
}

// countNextActions cuenta las acciones del usuario, hechas o no: lo que un alta fallida no debe cambiar.
func countNextActions(t *testing.T, e *testEnv, userID string) int {
	t.Helper()
	var n int
	if err := e.pool.QueryRow(context.Background(), `SELECT count(*) FROM next_actions WHERE user_id = $1`, userID).Scan(&n); err != nil {
		t.Fatalf("contar acciones: %v", err)
	}
	return n
}

// CreateNextAction pasa por el servicio: normaliza el título, hereda el segmento del proyecto y, con proyecto o contexto ajenos o inexistentes, responde 404 sin guardar nada (RN-19). Un proyecto completed o archived también acepta acciones.
func TestKanbanCreateNextAction(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	at := time.Date(2026, 12, 9, 15, 0, 0, 0, time.UTC)
	u := e.newUser(identidad.RoleMember)
	other := e.newUser(identidad.RoleMember)
	repo, segs := seededKanban(t, e, u.ID)
	_, otherSegs := seededKanban(t, e, other.ID)
	svc := kanbansvc.NewService(repo, ids.Generator{}, clock.Fake{T: at})
	computer := e.contextID(t, repo, u.ID, "computer")
	otherComputer := e.contextID(t, repo, other.ID, "computer")

	t.Run("hereda el segmento del proyecto", func(t *testing.T) {
		proj := newProject(t, e, u.ID, segs[1].ID)
		got, err := svc.CreateNextAction(ctx, u.ID, inbound.CreateNextActionCommand{Title: "Llamar al banco", ContextID: computer, ProjectID: proj})
		if err != nil {
			t.Fatalf("CreateNextAction: %v", err)
		}
		var segmentID string
		if err := e.pool.QueryRow(ctx, `SELECT segment_id::text FROM next_actions WHERE id = $1`, got.ID).Scan(&segmentID); err != nil {
			t.Fatalf("leer acción: %v", err)
		}
		if segmentID != segs[1].ID || got.SegmentID != segs[1].ID || got.SegmentName != segs[1].Name {
			t.Fatalf("segmento guardado = %q, devuelto = %q (%q); want %q (%q)", segmentID, got.SegmentID, got.SegmentName, segs[1].ID, segs[1].Name)
		}
		if got.ProjectID == nil || *got.ProjectID != proj || got.Done {
			t.Fatalf("acción = %+v, want abierta en el proyecto", got)
		}
	})
	t.Run("normaliza el título", func(t *testing.T) {
		proj := newProject(t, e, u.ID, segs[0].ID)
		got, err := svc.CreateNextAction(ctx, u.ID, inbound.CreateNextActionCommand{Title: "  Llamar al banco  ", ContextID: computer, ProjectID: proj})
		if err != nil || got.Title != "Llamar al banco" {
			t.Fatalf("got %+v, %v; want título recortado", got, err)
		}
		var title string
		if err := e.pool.QueryRow(ctx, `SELECT title FROM next_actions WHERE id = $1`, got.ID).Scan(&title); err != nil || title != "Llamar al banco" {
			t.Fatalf("título guardado = %q (%v); want recortado", title, err)
		}
	})
	t.Run("proyecto ajeno o inexistente: 404 y no guarda nada", func(t *testing.T) {
		before := countNextActions(t, e, u.ID)
		for _, proj := range []string{newProject(t, e, other.ID, otherSegs[0].ID), e.newID()} {
			if _, err := svc.CreateNextAction(ctx, u.ID, inbound.CreateNextActionCommand{Title: "No entra", ContextID: computer, ProjectID: proj}); !errors.Is(err, inbox.ErrProjectNotFound) {
				t.Fatalf("proyecto %s: err = %v, want inbox.ErrProjectNotFound", proj, err)
			}
		}
		if n := countNextActions(t, e, u.ID); n != before {
			t.Fatalf("acciones = %d, want %d sin cambios", n, before)
		}
	})
	t.Run("contexto ajeno o inexistente: 404 y no guarda nada", func(t *testing.T) {
		proj := newProject(t, e, u.ID, segs[0].ID)
		before := countNextActions(t, e, u.ID)
		for _, c := range []string{otherComputer, e.newID()} {
			if _, err := svc.CreateNextAction(ctx, u.ID, inbound.CreateNextActionCommand{Title: "No entra", ContextID: c, ProjectID: proj}); !errors.Is(err, inbox.ErrContextNotFound) {
				t.Fatalf("contexto %s: err = %v, want inbox.ErrContextNotFound", c, err)
			}
		}
		if n := countNextActions(t, e, u.ID); n != before {
			t.Fatalf("acciones = %d, want %d sin cambios", n, before)
		}
	})
	for _, st := range []inbox.ProjectStatus{inbox.ProjectCompleted, inbox.ProjectArchived} {
		t.Run("proyecto "+string(st)+": 201 y el estado no cambia", func(t *testing.T) {
			proj := newProject(t, e, u.ID, segs[0].ID)
			if _, err := repo.UpdateProjectStatus(ctx, u.ID, proj, st, false, nil); err != nil {
				t.Fatalf("cerrar proyecto: %v", err)
			}
			got, err := svc.CreateNextAction(ctx, u.ID, inbound.CreateNextActionCommand{Title: "Acción tardía", ContextID: computer, ProjectID: proj})
			if err != nil || got.SegmentID != segs[0].ID {
				t.Fatalf("got %+v, %v; want acción creada en el proyecto", got, err)
			}
			if s := projectStatus(t, repo, u.ID, proj); s != st {
				t.Fatalf("estado = %q, want %q", s, st)
			}
		})
	}
}

// El alta con Delegar guarda persona y fecha; fuera de Delegar la base guarda NULL en los dos campos (RN-37). Un contexto Delegar ajeno responde 404 sin guardar nada (RN-19).
func TestKanbanCreateNextActionDelegation(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	at := time.Date(2026, 12, 9, 15, 0, 0, 0, time.UTC)
	u := e.newUser(identidad.RoleMember)
	other := e.newUser(identidad.RoleMember)
	repo, segs := seededKanban(t, e, u.ID)
	_, otherSegs := seededKanban(t, e, other.ID)
	svc := kanbansvc.NewService(repo, ids.Generator{}, clock.Fake{T: at})
	proj := newProject(t, e, u.ID, segs[0].ID)
	delegate := e.contextID(t, repo, u.ID, inbox.DelegateContextCode)
	computer := e.contextID(t, repo, u.ID, "computer")
	otherDelegate := e.contextID(t, repo, other.ID, inbox.DelegateContextCode)
	to, follow := "  Ana  ", "2026-12-20"

	t.Run("en Delegar guarda persona y fecha", func(t *testing.T) {
		got, err := svc.CreateNextAction(ctx, u.ID, inbound.CreateNextActionCommand{Title: "Pedir el informe", ContextID: delegate, ProjectID: proj, DelegatedTo: &to, FollowUpDate: &follow})
		if err != nil {
			t.Fatalf("CreateNextAction: %v", err)
		}
		// Inicio del día local del usuario, Buenos Aires (ADR-0014), no medianoche UTC.
		loc, err := time.LoadLocation("America/Argentina/Buenos_Aires")
		if err != nil {
			t.Fatalf("LoadLocation: %v", err)
		}
		requireDelegation(t, e, got.ID, &inbox.Delegation{To: "Ana", FollowUp: time.Date(2026, 12, 20, 0, 0, 0, 0, loc)})
	})
	t.Run("fuera de Delegar deja NULL en los dos campos", func(t *testing.T) {
		got, err := svc.CreateNextAction(ctx, u.ID, inbound.CreateNextActionCommand{Title: "Llamar al banco", ContextID: computer, ProjectID: proj})
		if err != nil {
			t.Fatalf("CreateNextAction: %v", err)
		}
		requireDelegation(t, e, got.ID, nil)
	})
	t.Run("en Delegar sin persona ni fecha: 422 y no guarda nada", func(t *testing.T) {
		before := countNextActions(t, e, u.ID)
		if _, err := svc.CreateNextAction(ctx, u.ID, inbound.CreateNextActionCommand{Title: "No entra", ContextID: delegate, ProjectID: proj}); !errors.Is(err, inbox.ErrDelegatedToRequired) {
			t.Fatalf("err = %v, want inbox.ErrDelegatedToRequired", err)
		}
		if n := countNextActions(t, e, u.ID); n != before {
			t.Fatalf("acciones = %d, want %d sin cambios", n, before)
		}
	})
	t.Run("proyecto ajeno con campos de Delegar inválidos: 404 antes que la validación y no guarda nada (RN-19)", func(t *testing.T) {
		before := countNextActions(t, e, u.ID)
		ajeno := newProject(t, e, other.ID, otherSegs[0].ID)
		if _, err := svc.CreateNextAction(ctx, u.ID, inbound.CreateNextActionCommand{Title: "No entra", ContextID: delegate, ProjectID: ajeno, DelegatedTo: &to}); !errors.Is(err, inbox.ErrProjectNotFound) {
			t.Fatalf("err = %v, want inbox.ErrProjectNotFound", err)
		}
		if n := countNextActions(t, e, u.ID); n != before {
			t.Fatalf("acciones = %d, want %d sin cambios", n, before)
		}
	})
	t.Run("contexto Delegar ajeno con campos: 404 y no guarda nada", func(t *testing.T) {
		before := countNextActions(t, e, u.ID)
		if _, err := svc.CreateNextAction(ctx, u.ID, inbound.CreateNextActionCommand{Title: "No entra", ContextID: otherDelegate, ProjectID: proj, DelegatedTo: &to, FollowUpDate: &follow}); !errors.Is(err, inbox.ErrContextNotFound) {
			t.Fatalf("err = %v, want inbox.ErrContextNotFound", err)
		}
		if n := countNextActions(t, e, u.ID); n != before {
			t.Fatalf("acciones = %d, want %d sin cambios", n, before)
		}
	})
}

// readUpdatedAt lee updated_at de la acción: las pruebas afirman que una segunda marca no lo reescribe.
func readUpdatedAt(t *testing.T, e *testEnv, actionID string) time.Time {
	t.Helper()
	var at time.Time
	if err := e.pool.QueryRow(context.Background(), `SELECT updated_at FROM next_actions WHERE id = $1`, actionID).Scan(&at); err != nil {
		t.Fatalf("leer updated_at: %v", err)
	}
	return at
}

// CompleteNextAction es idempotente: la primera vez marca hecha con done_at; la segunda responde la acción sin cambios y no reescribe done_at ni updated_at. Lo ajeno, lo inexistente y un id que no es uuid responden inbox.ErrNextActionNotFound y no cambian nada (RN-19).
func TestKanbanCompleteNextAction(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	u := e.newUser(identidad.RoleMember)
	other := e.newUser(identidad.RoleMember)
	repo, segs := seededKanban(t, e, u.ID)
	_, otherSegs := seededKanban(t, e, other.ID)
	computer := e.contextID(t, repo, u.ID, "computer")
	otherComputer := e.contextID(t, repo, other.ID, "computer")
	proj := newProject(t, e, u.ID, segs[0].ID)
	action := newAction(t, e, u.ID, "Llamar al banco", computer, segs[0].ID, proj)
	foreign := newAction(t, e, other.ID, "Del otro", otherComputer, otherSegs[0].ID, newProject(t, e, other.ID, otherSegs[0].ID))
	// El sello de done_at y updated_at lo pone la base, no el reloj del servicio: el fake no entra en las aserciones.
	svc := kanbansvc.NewService(repo, ids.Generator{}, clock.Fake{T: time.Date(2026, 12, 9, 15, 0, 0, 0, time.UTC)})

	t.Run("primera vez: queda hecha con done_at", func(t *testing.T) {
		before := dbNow(t, e)
		got, err := svc.CompleteNextAction(ctx, u.ID, action)
		after := dbNow(t, e)
		if err != nil || !got.Done || got.ID != action {
			t.Fatalf("got %+v, %v; want hecha", got, err)
		}
		done, doneAt, _ := readAction(t, e, action)
		if !done || doneAt.Before(before) || doneAt.After(after) {
			t.Fatalf("done = %v, done_at = %v; want true y entre %v y %v", done, doneAt, before, after)
		}
		if updated := readUpdatedAt(t, e, action); !updated.Equal(doneAt) {
			t.Fatalf("updated_at = %v, want %v (el mismo instante que done_at)", updated, doneAt)
		}
	})
	t.Run("segunda vez: 200 sin cambios; done_at y updated_at no se reescriben", func(t *testing.T) {
		_, wantDoneAt, _ := readAction(t, e, action)
		wantUpdated := readUpdatedAt(t, e, action)
		got, err := svc.CompleteNextAction(ctx, u.ID, action)
		if err != nil || !got.Done {
			t.Fatalf("got %+v, %v; want hecha sin error", got, err)
		}
		if done, doneAt, _ := readAction(t, e, action); !done || !doneAt.Equal(wantDoneAt) {
			t.Fatalf("done_at = %v, want %v sin cambios", doneAt, wantDoneAt)
		}
		if updated := readUpdatedAt(t, e, action); !updated.Equal(wantUpdated) {
			t.Fatalf("updated_at = %v, want %v sin cambios", updated, wantUpdated)
		}
	})
	t.Run("ajena, inexistente o id que no es uuid: no encontrada y no cambia nada", func(t *testing.T) {
		for _, id := range []string{foreign, e.newID(), "no-es-un-uuid"} {
			if _, err := svc.CompleteNextAction(ctx, u.ID, id); !errors.Is(err, inbox.ErrNextActionNotFound) {
				t.Fatalf("id %q: err = %v, want inbox.ErrNextActionNotFound", id, err)
			}
		}
		requireNotDone(t, e, foreign)
	})
}

// dayStart devuelve el inicio del día local day (AAAA-MM-DD) en Buenos Aires, el instante que guarda el app (ADR-0014). Lo usan las pruebas que pasan por el servicio, que calcula el día en esa zona.
func dayStart(t *testing.T, day string) time.Time {
	t.Helper()
	loc, err := time.LoadLocation("America/Argentina/Buenos_Aires")
	if err != nil {
		t.Fatalf("LoadLocation: %v", err)
	}
	start, err := kanban.StartOfDay(day, loc)
	if err != nil {
		t.Fatalf("StartOfDay: %v", err)
	}
	return start
}

// readActionDate lee action_date. Nil si la acción no tiene fecha.
func readActionDate(t *testing.T, e *testEnv, actionID string) *time.Time {
	t.Helper()
	var d *time.Time
	if err := e.pool.QueryRow(context.Background(), `SELECT action_date FROM next_actions WHERE id = $1`, actionID).Scan(&d); err != nil {
		t.Fatalf("leer fecha: %v", err)
	}
	return d
}

// setActionDate fija action_date directo en SQL, para armar el caso sin pasar por el repo que se prueba.
func setActionDate(t *testing.T, e *testEnv, actionID string, date time.Time) {
	t.Helper()
	if _, err := e.pool.Exec(context.Background(), `UPDATE next_actions SET action_date = $2 WHERE id = $1`, actionID, date); err != nil {
		t.Fatalf("fijar fecha: %v", err)
	}
}

// setReminder vuelve recordatorio la acción, directo en SQL. next_actions_reminder_coherence exige reminder_at.
func setReminder(t *testing.T, e *testEnv, actionID string) {
	t.Helper()
	if _, err := e.pool.Exec(context.Background(), `UPDATE next_actions SET is_reminder = true, reminder_at = now() WHERE id = $1`, actionID); err != nil {
		t.Fatalf("marcar recordatorio: %v", err)
	}
}

// SetActionDay fija o quita la fecha "para hoy" de una acción propia (sin planes: add y remove nil). Lo ajeno o inexistente es ErrNotFound, la hecha ErrAlreadyDone y un recordatorio con fecha ErrReminderNotTodayable; ninguno escribe. Quitar la fecha de un recordatorio sí se permite.
func TestKanbanSetActionDay(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	today := time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC)
	u := e.newUser(identidad.RoleMember)
	other := e.newUser(identidad.RoleMember)
	repo, segs := seededKanban(t, e, u.ID)
	_, otherSegs := seededKanban(t, e, other.ID)
	computer := e.contextID(t, repo, u.ID, "computer")
	otherComputer := e.contextID(t, repo, other.ID, "computer")

	t.Run("ajena o inexistente: ErrNotFound y no escribe", func(t *testing.T) {
		ajena := newAction(t, e, other.ID, "Ajena", otherComputer, otherSegs[0].ID, nil)
		// Un id que no es uuid no existe: ErrNotFound y no un error de la base (RN-19).
		for _, id := range []string{ajena, e.newID(), "no-es-uuid"} {
			if err := repo.SetActionDay(ctx, u.ID, id, &today, nil, nil, ""); !errors.Is(err, kanban.ErrNotFound) {
				t.Fatalf("id %s: err = %v, want ErrNotFound", id, err)
			}
		}
		if d := readActionDate(t, e, ajena); d != nil {
			t.Fatalf("fecha de la ajena = %s, want sin fecha", *d)
		}
	})
	t.Run("hecha: ErrAlreadyDone y no escribe", func(t *testing.T) {
		a := newAction(t, e, u.ID, "Hecha", computer, segs[0].ID, nil)
		setDone(t, e, a)
		if err := repo.SetActionDay(ctx, u.ID, a, &today, nil, nil, ""); !errors.Is(err, kanban.ErrAlreadyDone) {
			t.Fatalf("err = %v, want ErrAlreadyDone", err)
		}
		if d := readActionDate(t, e, a); d != nil {
			t.Fatalf("fecha = %s, want sin fecha", *d)
		}
	})
	t.Run("recordatorio: con fecha es ErrReminderNotTodayable; quitar la fecha sí", func(t *testing.T) {
		r := newAction(t, e, u.ID, "Recordatorio", computer, segs[0].ID, nil)
		setReminder(t, e, r)
		if err := repo.SetActionDay(ctx, u.ID, r, &today, nil, nil, ""); !errors.Is(err, kanban.ErrReminderNotTodayable) {
			t.Fatalf("err = %v, want ErrReminderNotTodayable", err)
		}
		if d := readActionDate(t, e, r); d != nil {
			t.Fatalf("fecha = %s, want sin fecha", *d)
		}
		if err := repo.SetActionDay(ctx, u.ID, r, nil, nil, nil, ""); err != nil {
			t.Fatalf("quitar la fecha de un recordatorio: %v", err)
		}
	})
	t.Run("marcar para hoy y quitar", func(t *testing.T) {
		a := newAction(t, e, u.ID, "Para hoy", computer, segs[0].ID, nil)
		if err := repo.SetActionDay(ctx, u.ID, a, &today, nil, nil, ""); err != nil {
			t.Fatalf("marcar para hoy: %v", err)
		}
		if d := readActionDate(t, e, a); d == nil || !d.Equal(today) {
			t.Fatalf("fecha = %v, want %s", d, today)
		}
		if err := repo.SetActionDay(ctx, u.ID, a, nil, nil, nil, ""); err != nil {
			t.Fatalf("quitar de hoy: %v", err)
		}
		if d := readActionDate(t, e, a); d != nil {
			t.Fatalf("fecha = %s, want sin fecha", *d)
		}
	})
}

// TestKanbanEditAction cubre EditAction (RN-60): título y descripción con updated_at; la fecha con sus planes; el recordatorio sin tocar planes; y los rechazos que no escriben (plan lleno, delegación o recordatorio que no coinciden con la acción, y ajena).
func TestKanbanEditAction(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	repo := NewKanbanRepository(e.pool, ids.Generator{})
	today := planDate
	todayStart, futureStart := dayStart(t, today), dayStart(t, "2026-12-20")
	// readText lee el título y la descripción de la acción, por id.
	readText := func(id string) (string, *string) {
		t.Helper()
		var title string
		var desc *string
		if err := e.pool.QueryRow(ctx, `SELECT title, description FROM next_actions WHERE id = $1`, id).Scan(&title, &desc); err != nil {
			t.Fatalf("leer título y descripción: %v", err)
		}
		return title, desc
	}

	t.Run("guarda título y descripción, y sella updated_at", func(t *testing.T) {
		q := newPlanEnv(t, e)
		a := q.action(t, "vieja")
		before := readUpdatedAt(t, e, a)
		desc := "nota"
		if err := repo.EditAction(ctx, q.user.ID, a, outbound.ActionEdit{UpdatedAt: readUpdatedAt(t, e, a), Title: "nueva", Description: &desc}); err != nil {
			t.Fatalf("EditAction: %v", err)
		}
		if title, got := readText(a); title != "nueva" || got == nil || *got != "nota" {
			t.Fatalf("título = %q, descripción = %v; want nueva y nota", title, got)
		}
		if !readUpdatedAt(t, e, a).After(before) {
			t.Fatalf("updated_at no avanzó")
		}
		if err := repo.EditAction(ctx, q.user.ID, a, outbound.ActionEdit{UpdatedAt: readUpdatedAt(t, e, a), Title: "nueva"}); err != nil {
			t.Fatalf("quitar la descripción: %v", err)
		}
		if _, got := readText(a); got != nil {
			t.Fatalf("descripción = %q, want NULL", *got)
		}
	})

	t.Run("fecha de hoy entra al plan de hoy y sale del de mañana", func(t *testing.T) {
		q := newPlanEnv(t, e)
		a := q.action(t, "para hoy")
		q.save(t, dailyplan.Plan{ID: e.newID(), Date: planDate2, SecondaryIDs: []string{a}})
		day := outbound.DayChange{Date: &todayStart, Add: &today, Remove: []string{planDate2}, NewPlanID: e.newID()}
		if err := repo.EditAction(ctx, q.user.ID, a, outbound.ActionEdit{UpdatedAt: readUpdatedAt(t, e, a), Title: "para hoy", Day: &day}); err != nil {
			t.Fatalf("EditAction: %v", err)
		}
		if d := readActionDate(t, e, a); d == nil || !d.Equal(todayStart) {
			t.Fatalf("action_date = %v, want %v", d, todayStart)
		}
		if plan := q.get(t, planDate); !slices.Contains(plan.ActionIDs(), a) {
			t.Fatalf("plan de hoy = %s, want la acción", describePlan(plan))
		}
		if plan := q.get(t, planDate2); slices.Contains(plan.ActionIDs(), a) {
			t.Fatalf("plan de mañana = %s, want sin la acción", describePlan(plan))
		}
	})

	t.Run("una versión anterior no cambia el título, la fecha ni sus planes", func(t *testing.T) {
		q := newPlanEnv(t, e)
		a := q.action(t, "vigente")
		stale := readUpdatedAt(t, e, a)
		if err := repo.SetActionDay(ctx, q.user.ID, a, &todayStart, &today, nil, e.newID()); err != nil {
			t.Fatalf("fijar para hoy: %v", err)
		}
		before := readUpdatedAt(t, e, a)
		removeDay := outbound.DayChange{Remove: []string{today, planDate2}}
		for _, day := range []*outbound.DayChange{nil, &removeDay} {
			err := repo.EditAction(ctx, q.user.ID, a, outbound.ActionEdit{
				Title: "vieja", UpdatedAt: stale, Day: day,
			})
			if !errors.Is(err, kanban.ErrActionChanged) {
				t.Fatalf("EditAction con Day %v: %v, want ErrActionChanged", day, err)
			}
		}
		if title, _ := readText(a); title != "vigente" {
			t.Fatalf("título = %q, want vigente", title)
		}
		if d := readActionDate(t, e, a); d == nil || !d.Equal(todayStart) {
			t.Fatalf("action_date = %v, want %v", d, todayStart)
		}
		if plan := q.get(t, today); !slices.Contains(plan.ActionIDs(), a) {
			t.Fatalf("plan de hoy = %s, want la acción", describePlan(plan))
		}
		if after := readUpdatedAt(t, e, a); !after.Equal(before) {
			t.Fatalf("updated_at cambió: %v → %v", before, after)
		}
	})

	t.Run("fecha futura sale de los dos planes", func(t *testing.T) {
		q := newPlanEnv(t, e)
		a := q.action(t, "futura")
		q.save(t, dailyplan.Plan{ID: e.newID(), Date: planDate, SecondaryIDs: []string{a}})
		q.save(t, dailyplan.Plan{ID: e.newID(), Date: planDate2, SecondaryIDs: []string{a}})
		day := outbound.DayChange{Date: &futureStart, Remove: []string{planDate, planDate2}, NewPlanID: e.newID()}
		if err := repo.EditAction(ctx, q.user.ID, a, outbound.ActionEdit{UpdatedAt: readUpdatedAt(t, e, a), Title: "futura", Day: &day}); err != nil {
			t.Fatalf("EditAction: %v", err)
		}
		if d := readActionDate(t, e, a); d == nil || !d.Equal(futureStart) {
			t.Fatalf("action_date = %v, want %v", d, futureStart)
		}
		for _, date := range []string{planDate, planDate2} {
			if plan := q.get(t, date); slices.Contains(plan.ActionIDs(), a) {
				t.Fatalf("plan %s = %s, want sin la acción", date, describePlan(plan))
			}
		}
	})

	t.Run("quitar la fecha: action_date queda NULL y la acción sale del plan de hoy", func(t *testing.T) {
		q := newPlanEnv(t, e)
		a := q.action(t, "con fecha")
		if err := repo.SetActionDay(ctx, q.user.ID, a, &todayStart, &today, nil, e.newID()); err != nil {
			t.Fatalf("fijar para hoy: %v", err)
		}
		if plan := q.get(t, today); !slices.Contains(plan.ActionIDs(), a) {
			t.Fatalf("plan de hoy = %s, want la acción antes de quitar la fecha", describePlan(plan))
		}
		day := outbound.DayChange{Date: nil, Remove: []string{today}}
		if err := repo.EditAction(ctx, q.user.ID, a, outbound.ActionEdit{UpdatedAt: readUpdatedAt(t, e, a), Title: "sin fecha", Day: &day}); err != nil {
			t.Fatalf("EditAction: %v", err)
		}
		if d := readActionDate(t, e, a); d != nil {
			t.Fatalf("action_date = %v, want nil", d)
		}
		if plan := q.get(t, today); slices.Contains(plan.ActionIDs(), a) {
			t.Fatalf("plan de hoy = %s, want sin la acción", describePlan(plan))
		}
	})

	t.Run("plan lleno: ErrPlanFull y el título no cambia", func(t *testing.T) {
		q := newPlanEnv(t, e)
		setMaxSecondaries(t, q, 0)
		a := q.action(t, "sin lugar")
		day := outbound.DayChange{Date: &todayStart, Add: &today, NewPlanID: e.newID()}
		if err := repo.EditAction(ctx, q.user.ID, a, outbound.ActionEdit{UpdatedAt: readUpdatedAt(t, e, a), Title: "con fecha", Day: &day}); !errors.Is(err, dailyplan.ErrPlanFull) {
			t.Fatalf("err = %v, want ErrPlanFull", err)
		}
		if title, _ := readText(a); title != "sin lugar" {
			t.Fatalf("título = %q, want sin lugar: el rechazo no escribe", title)
		}
		if d := readActionDate(t, e, a); d != nil {
			t.Fatalf("action_date = %v, want nil", d)
		}
		if n := q.count(t, "daily_plans"); n != 0 {
			t.Fatalf("el rechazo creó %d planes, want 0", n)
		}
	})

	t.Run("delegación o recordatorio que no coinciden con la acción: ErrInvalidUpdate sin escribir", func(t *testing.T) {
		q := newPlanEnv(t, e)
		common := q.action(t, "común")
		deleg := q.delegated(t)
		reminder := q.reminder(t)
		takeover := inbox.Delegation{To: "Luis", FollowUp: time.Date(2027, 1, 5, 0, 0, 0, 0, time.UTC)}
		at := time.Date(2026, 12, 15, 9, 0, 0, 0, time.UTC)
		tests := []struct {
			name   string
			id     string
			action outbound.ActionEdit
		}{
			{name: "Delegation sobre una acción que no es delegada", id: common, action: outbound.ActionEdit{UpdatedAt: readUpdatedAt(t, e, common), Title: "cambiada", Delegation: &takeover}},
			{name: "sin Delegation sobre una delegada", id: deleg, action: outbound.ActionEdit{UpdatedAt: readUpdatedAt(t, e, deleg), Title: "cambiada"}},
			{name: "Reminder sobre una acción que no es recordatorio", id: common, action: outbound.ActionEdit{UpdatedAt: readUpdatedAt(t, e, common), Title: "cambiada", Reminder: &outbound.ReminderEdit{At: at, WarnBeforeHours: 6}}},
			{name: "sin Reminder sobre un recordatorio", id: reminder, action: outbound.ActionEdit{UpdatedAt: readUpdatedAt(t, e, reminder), Title: "cambiada"}},
		}
		for _, tt := range tests {
			if err := repo.EditAction(ctx, q.user.ID, tt.id, tt.action); !errors.Is(err, kanban.ErrInvalidUpdate) {
				t.Fatalf("%s: err = %v, want ErrInvalidUpdate", tt.name, err)
			}
		}
		for id, want := range map[string]string{common: "común", deleg: "delegada", reminder: "recordatorio"} {
			if title, _ := readText(id); title != want {
				t.Fatalf("título = %q, want %q: el rechazo no escribe", title, want)
			}
		}
		var to *string
		if err := e.pool.QueryRow(ctx, `SELECT delegated_to FROM next_actions WHERE id = $1`, deleg).Scan(&to); err != nil || to == nil || *to != "Ana" {
			t.Fatalf("delegated_to = %v (%v), want Ana", to, err)
		}
	})

	t.Run("delegada: cambia persona y seguimiento sin planes", func(t *testing.T) {
		q := newPlanEnv(t, e)
		d := q.delegated(t)
		want := inbox.Delegation{To: "Luis", FollowUp: time.Date(2027, 1, 5, 0, 0, 0, 0, time.UTC)}
		if err := repo.EditAction(ctx, q.user.ID, d, outbound.ActionEdit{UpdatedAt: readUpdatedAt(t, e, d), Title: "delegada", Delegation: &want}); err != nil {
			t.Fatalf("EditAction: %v", err)
		}
		requireDelegation(t, e, d, &want)
		if n := q.count(t, "daily_plans"); n != 0 {
			t.Fatalf("la delegada creó %d planes, want 0", n)
		}
	})

	t.Run("recordatorio: título, hora y aviso, sin tocar planes", func(t *testing.T) {
		q := newPlanEnv(t, e)
		r := q.reminder(t)
		at := time.Date(2026, 12, 15, 9, 0, 0, 0, time.UTC)
		if err := repo.EditAction(ctx, q.user.ID, r, outbound.ActionEdit{UpdatedAt: readUpdatedAt(t, e, r), Title: "llamar", Reminder: &outbound.ReminderEdit{At: at, WarnBeforeHours: 6}}); err != nil {
			t.Fatalf("EditAction: %v", err)
		}
		if title, _ := readText(r); title != "llamar" {
			t.Fatalf("título = %q, want llamar", title)
		}
		if got, warn := readReminder(t, e, r); got == nil || !got.Equal(at) || warn != 6 {
			t.Fatalf("recordatorio = %v, %d; want %v, 6", got, warn, at)
		}
		if n := q.count(t, "daily_plans"); n != 0 {
			t.Fatalf("el recordatorio creó %d planes, want 0", n)
		}
	})

	t.Run("hecha: ErrAlreadyDone y no escribe, con o sin fecha", func(t *testing.T) {
		q := newPlanEnv(t, e)
		a := q.action(t, "hecha")
		setDone(t, e, a)
		before := readUpdatedAt(t, e, a)
		day := outbound.DayChange{Date: &todayStart, Add: &today, NewPlanID: e.newID()}
		for _, d := range []*outbound.DayChange{nil, &day} {
			if err := repo.EditAction(ctx, q.user.ID, a, outbound.ActionEdit{UpdatedAt: before, Title: "cambiada", Day: d}); !errors.Is(err, kanban.ErrAlreadyDone) {
				t.Fatalf("EditAction con Day %v: err = %v, want ErrAlreadyDone", d, err)
			}
		}
		if n := q.count(t, "daily_plans"); n != 0 {
			t.Fatalf("el rechazo creó %d planes, want 0", n)
		}
		if title, _ := readText(a); title != "hecha" {
			t.Fatalf("título = %q, want hecha: el rechazo no escribe", title)
		}
		if after := readUpdatedAt(t, e, a); !after.Equal(before) {
			t.Fatalf("updated_at cambió: %v → %v", before, after)
		}
		if d := readActionDate(t, e, a); d != nil {
			t.Fatalf("action_date = %v, want nil", d)
		}
	})

	t.Run("acción ajena o inexistente: ErrNotFound y no escribe", func(t *testing.T) {
		owner := newPlanEnv(t, e)
		other := newPlanEnv(t, e)
		ajena := owner.action(t, "ajena")
		day := outbound.DayChange{Date: &todayStart, Add: &today, NewPlanID: e.newID()}
		// Un id que no es uuid no existe: ErrNotFound y no un error de la base (RN-19).
		for _, id := range []string{ajena, e.newID(), "no-es-uuid"} {
			if err := repo.EditAction(ctx, other.user.ID, id, outbound.ActionEdit{Title: "robada", Day: &day}); !errors.Is(err, kanban.ErrNotFound) {
				t.Fatalf("id %s: err = %v, want ErrNotFound", id, err)
			}
		}
		if title, _ := readText(ajena); title != "ajena" {
			t.Fatalf("título de la ajena = %q, want ajena", title)
		}
		if d := readActionDate(t, e, ajena); d != nil {
			t.Fatalf("fecha de la ajena = %v, want nil", d)
		}
	})
}

// newReminder inserta un recordatorio abierto, directo en SQL, con la hora y las horas de aviso dadas.
func newReminder(t *testing.T, e *testEnv, userID, title, contextID, segmentID string, projectID any, at time.Time, warn int) string {
	t.Helper()
	id := e.newID()
	if _, err := e.pool.Exec(context.Background(),
		`INSERT INTO next_actions (id, user_id, title, context_id, segment_id, project_id, is_reminder, reminder_at, warn_before_hours) VALUES ($1, $2, $3, $4, $5, $6, true, $7, $8)`,
		id, userID, title, contextID, segmentID, projectID, at, warn); err != nil {
		t.Fatalf("insertar recordatorio: %v", err)
	}
	return id
}

// readReminder lee reminder_at (nil si la acción no es un recordatorio) y warn_before_hours.
func readReminder(t *testing.T, e *testEnv, actionID string) (at *time.Time, warn int) {
	t.Helper()
	if err := e.pool.QueryRow(context.Background(),
		`SELECT reminder_at, warn_before_hours FROM next_actions WHERE id = $1`, actionID).Scan(&at, &warn); err != nil {
		t.Fatalf("leer recordatorio: %v", err)
	}
	return at, warn
}

// OpenReminders trae solo los recordatorios abiertos del usuario, por reminder_at e id, con su hora y sus horas de aviso. No trae los hechos, las acciones normales ni lo ajeno (RN-19). El vencimiento lo pone el app.
func TestKanbanOpenReminders(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	u := e.newUser(identidad.RoleMember)
	other := e.newUser(identidad.RoleMember)
	repo, segs := seededKanban(t, e, u.ID)
	otherRepo, otherSegs := seededKanban(t, e, other.ID)
	computer := e.contextID(t, repo, u.ID, "computer")
	proj := newProject(t, e, u.ID, segs[0].ID)
	past := time.Date(2020, 1, 2, 3, 4, 5, 0, time.UTC)
	early := time.Date(2026, 12, 15, 9, 0, 0, 0, time.UTC)
	late := time.Date(2026, 12, 20, 13, 30, 0, 0, time.UTC)

	t.Run("sin recordatorios: lista vacía", func(t *testing.T) {
		got, err := repo.OpenReminders(ctx, u.ID)
		if err != nil || len(got) != 0 {
			t.Fatalf("got %+v, %v; want lista vacía", got, err)
		}
	})

	rLate := newReminder(t, e, u.ID, "Tardío", computer, segs[0].ID, proj, late, 6)
	rEarly := newReminder(t, e, u.ID, "Temprano", computer, segs[1].ID, nil, early, 0)
	rPast := newReminder(t, e, u.ID, "Pasado", computer, segs[0].ID, nil, past, 720)
	setDone(t, e, newReminder(t, e, u.ID, "Hecho", computer, segs[0].ID, nil, early, 24))
	newAction(t, e, u.ID, "Acción normal", computer, segs[0].ID, nil)
	newReminder(t, e, other.ID, "Ajeno", e.contextID(t, otherRepo, other.ID, "computer"), otherSegs[0].ID, nil, early, 24)

	t.Run("solo los propios abiertos, en orden y con sus campos", func(t *testing.T) {
		got, err := repo.OpenReminders(ctx, u.ID)
		if err != nil {
			t.Fatalf("OpenReminders: %v", err)
		}
		for i := range got {
			got[i].ReminderAt = got[i].ReminderAt.UTC()
		}
		want := []kanban.ReminderView{
			{ID: rPast, Title: "Pasado", ContextID: computer, SegmentID: segs[0].ID, ReminderAt: past, WarnBeforeHours: 720, UpdatedAt: readUpdatedAt(t, e, rPast)},
			{ID: rEarly, Title: "Temprano", ContextID: computer, SegmentID: segs[1].ID, ReminderAt: early, WarnBeforeHours: 0, UpdatedAt: readUpdatedAt(t, e, rEarly)},
			{ID: rLate, Title: "Tardío", ContextID: computer, SegmentID: segs[0].ID, ProjectID: &proj, ReminderAt: late, WarnBeforeHours: 6, UpdatedAt: readUpdatedAt(t, e, rLate)},
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("got %+v\nwant %+v", got, want)
		}
	})
}

// Los conteos del ícono de Recordatorios salen de la cuenta: solo los vencidos y próximos propios y abiertos. Lo hecho, lo de Algún día y lo ajeno no suman (RN-19, RN-62).
func TestKanbanReminderCountsIsolatedPerAccount(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	u := e.newUser(identidad.RoleMember)
	other := e.newUser(identidad.RoleMember)
	repo, segs := seededKanban(t, e, u.ID)
	otherRepo, otherSegs := seededKanban(t, e, other.ID)
	computer := e.contextID(t, repo, u.ID, "computer")
	otherComputer := e.contextID(t, otherRepo, other.ID, "computer")
	now := time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC)
	svc := kanbansvc.NewService(repo, ids.Generator{}, clock.Fake{T: now})
	otherSvc := kanbansvc.NewService(otherRepo, ids.Generator{}, clock.Fake{T: now})

	newReminder(t, e, u.ID, "Vencido", computer, segs[0].ID, nil, now.Add(-time.Hour), 24)
	newReminder(t, e, u.ID, "Próximo", computer, segs[0].ID, nil, now.Add(5*time.Hour), 24)
	newReminder(t, e, u.ID, "Lejos", computer, segs[0].ID, nil, now.Add(48*time.Hour), 24)
	setDone(t, e, newReminder(t, e, u.ID, "Hecho", computer, segs[0].ID, nil, now.Add(-time.Hour), 24))
	algunDia := newReminder(t, e, u.ID, "Algún día", computer, segs[0].ID, nil, now.Add(-time.Hour), 24)
	if _, err := e.pool.Exec(ctx, `UPDATE next_actions SET someday = true WHERE id = $1`, algunDia); err != nil {
		t.Fatalf("marcar Algún día: %v", err)
	}
	newReminder(t, e, other.ID, "Ajeno uno", otherComputer, otherSegs[0].ID, nil, now.Add(-time.Hour), 24)
	newReminder(t, e, other.ID, "Ajeno dos", otherComputer, otherSegs[0].ID, nil, now.Add(-2*time.Hour), 24)

	got, err := svc.ReminderCounts(ctx, u.ID)
	if err != nil || got != (kanban.ReminderCounts{Overdue: 1, Upcoming: 1}) {
		t.Fatalf("ReminderCounts(u) = %+v, %v; want {Overdue:1 Upcoming:1}", got, err)
	}
	gotOther, err := otherSvc.ReminderCounts(ctx, other.ID)
	if err != nil || gotOther != (kanban.ReminderCounts{Overdue: 2}) {
		t.Fatalf("ReminderCounts(other) = %+v, %v; want {Overdue:2}", gotOther, err)
	}
}

// La descripción sale en las lecturas que arman una Acción Siguiente o un recordatorio: el texto si lo tiene, nil si no.
func TestKanbanDescriptionRead(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	u := e.newUser(identidad.RoleMember)
	repo, segs := seededKanban(t, e, u.ID)
	computer := e.contextID(t, repo, u.ID, "computer")
	proj := newProject(t, e, u.ID, segs[0].ID)
	withDesc := newAction(t, e, u.ID, "con descripción", computer, segs[0].ID, proj)
	noDesc := newAction(t, e, u.ID, "sin descripción", computer, segs[0].ID, nil)
	at := time.Date(2026, 12, 15, 9, 0, 0, 0, time.UTC)
	reminderWithDesc := newReminder(t, e, u.ID, "recordatorio con descripción", computer, segs[0].ID, nil, at, 24)
	reminderNoDesc := newReminder(t, e, u.ID, "recordatorio sin descripción", computer, segs[0].ID, nil, at, 24)
	for _, id := range []string{withDesc, reminderWithDesc} {
		if _, err := e.pool.Exec(ctx, `UPDATE next_actions SET description = 'nota' WHERE id = $1`, id); err != nil {
			t.Fatalf("poner descripción: %v", err)
		}
	}

	// Se afirma la presencia antes que la descripción: un nil de una fila ausente no debe pasar.
	t.Run("OpenActions", func(t *testing.T) {
		got, err := repo.OpenActions(ctx, u.ID, kanban.Filter{})
		if err != nil {
			t.Fatalf("OpenActions: %v", err)
		}
		byID := map[string]inbox.NextAction{}
		for _, a := range got {
			byID[a.ID] = a
		}
		withAction, ok := byID[withDesc]
		if !ok || withAction.Description == nil || *withAction.Description != "nota" {
			t.Fatalf("OpenActions: %s presente %v, descripción %v; want presente con nota", withDesc, ok, withAction.Description)
		}
		noAction, ok := byID[noDesc]
		if !ok || noAction.Description != nil {
			t.Fatalf("OpenActions: %s presente %v, descripción %v; want presente sin descripción", noDesc, ok, noAction.Description)
		}
	})

	t.Run("OpenReminders", func(t *testing.T) {
		got, err := repo.OpenReminders(ctx, u.ID)
		if err != nil {
			t.Fatalf("OpenReminders: %v", err)
		}
		byID := map[string]kanban.ReminderView{}
		for _, r := range got {
			byID[r.ID] = r
		}
		withReminder, ok := byID[reminderWithDesc]
		if !ok || withReminder.Description == nil || *withReminder.Description != "nota" {
			t.Fatalf("OpenReminders: %s presente %v, descripción %v; want presente con nota", reminderWithDesc, ok, withReminder.Description)
		}
		noReminder, ok := byID[reminderNoDesc]
		if !ok || noReminder.Description != nil {
			t.Fatalf("OpenReminders: %s presente %v, descripción %v; want presente sin descripción", reminderNoDesc, ok, noReminder.Description)
		}
	})

	t.Run("FindProjectDetail", func(t *testing.T) {
		detail, err := repo.FindProjectDetail(ctx, u.ID, proj)
		if err != nil {
			t.Fatalf("FindProjectDetail: %v", err)
		}
		if len(detail.Actions) != 1 || detail.Actions[0].ID != withDesc {
			t.Fatalf("acciones del proyecto = %+v, want solo %s", detail.Actions, withDesc)
		}
		if d := detail.Actions[0].Description; d == nil || *d != "nota" {
			t.Fatalf("descripción = %v, want nota", d)
		}
	})

	// Va al final: CompleteNextAction marca hecha la acción. Su err nil ya afirma que la fila existe.
	t.Run("CompleteNextAction", func(t *testing.T) {
		completed, err := repo.CompleteNextAction(ctx, u.ID, withDesc)
		if err != nil {
			t.Fatalf("CompleteNextAction: %v", err)
		}
		if d := completed.Description; d == nil || *d != "nota" {
			t.Fatalf("descripción = %v, want nota", d)
		}
		completedNoDesc, err := repo.CompleteNextAction(ctx, u.ID, noDesc)
		if err != nil {
			t.Fatalf("CompleteNextAction sin descripción: %v", err)
		}
		if d := completedNoDesc.Description; d != nil {
			t.Fatalf("descripción = %q, want nil", *d)
		}
	})
}

// DelegatedDue trae las delegadas abiertas del usuario con follow_up_date antes del inicio del día siguiente: vencidas y de hoy, por fecha, con su persona y su contexto (RN-37). Quedan fuera las de otra fecha, las hechas, los recordatorios, las de otro contexto y lo ajeno (RN-19).
func TestKanbanDelegatedDue(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	u := e.newUser(identidad.RoleMember)
	other := e.newUser(identidad.RoleMember)
	repo, segs := seededKanban(t, e, u.ID)
	otherRepo, otherSegs := seededKanban(t, e, other.ID)
	delegate := e.contextID(t, repo, u.ID, inbox.DelegateContextCode)
	computer := e.contextID(t, repo, u.ID, "computer")
	day := func(d int) time.Time { return time.Date(2026, 12, d, 0, 0, 0, 0, time.UTC) }
	before := day(9) // inicio del día siguiente: la de mañana no entra

	vencida := newAction(t, e, u.ID, "Vencida", delegate, segs[0].ID, nil)
	setDelegation(t, e, vencida, inbox.Delegation{To: "Ana", FollowUp: day(5)})
	hoy := newAction(t, e, u.ID, "De hoy", delegate, segs[0].ID, nil)
	setDelegation(t, e, hoy, inbox.Delegation{To: "Luis", FollowUp: day(8)})
	futura := newAction(t, e, u.ID, "Futura", delegate, segs[0].ID, nil)
	setDelegation(t, e, futura, inbox.Delegation{To: "Eva", FollowUp: day(9)})
	hecha := newAction(t, e, u.ID, "Hecha", delegate, segs[0].ID, nil)
	setDelegation(t, e, hecha, inbox.Delegation{To: "Sol", FollowUp: day(5)})
	setDone(t, e, hecha)
	recordatorio := newReminder(t, e, u.ID, "Recordatorio", delegate, segs[0].ID, nil, time.Date(2026, 12, 5, 9, 0, 0, 0, time.UTC), 24)
	setDelegation(t, e, recordatorio, inbox.Delegation{To: "Mia", FollowUp: day(5)})
	otroContexto := newAction(t, e, u.ID, "Otro contexto", computer, segs[0].ID, nil)
	setDelegation(t, e, otroContexto, inbox.Delegation{To: "Rod", FollowUp: day(5)})
	ajena := newAction(t, e, other.ID, "Ajena", e.contextID(t, otherRepo, other.ID, inbox.DelegateContextCode), otherSegs[0].ID, nil)
	setDelegation(t, e, ajena, inbox.Delegation{To: "Otra", FollowUp: day(5)})

	type entry struct{ id, title, contextID, to, followUp string }
	t.Run("solo las vencidas y de hoy, por fecha, con su persona y su contexto", func(t *testing.T) {
		got, err := repo.DelegatedDue(ctx, u.ID, before)
		if err != nil {
			t.Fatalf("DelegatedDue: %v", err)
		}
		var entries []entry
		for _, a := range got {
			if a.Delegation == nil {
				t.Fatalf("acción %s sin delegación", a.ID)
			}
			entries = append(entries, entry{a.ID, a.Title, a.ContextID, a.Delegation.To, a.Delegation.FollowUp.UTC().Format(time.DateOnly)})
		}
		want := []entry{
			{vencida, "Vencida", delegate, "Ana", "2026-12-05"},
			{hoy, "De hoy", delegate, "Luis", "2026-12-08"},
		}
		if !slices.Equal(entries, want) {
			t.Fatalf("got %+v\nwant %+v", entries, want)
		}
	})
}

// TodayActions deja fuera las delegadas aunque tengan action_date hasta hoy: cada ítem aparece en un solo lugar, En Espera. Las demás acciones con fecha siguen entrando, y las de mañana (action_date igual al inicio del día siguiente) quedan fuera.
func TestKanbanTodayExcludesDelegate(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	today := time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC)
	before := today.AddDate(0, 0, 1) // inicio del día siguiente
	u := e.newUser(identidad.RoleMember)
	repo, segs := seededKanban(t, e, u.ID)
	computer := e.contextID(t, repo, u.ID, "computer")
	delegate := e.contextID(t, repo, u.ID, inbox.DelegateContextCode)

	delegada := newAction(t, e, u.ID, "Delegada con fecha", delegate, segs[0].ID, nil)
	setActionDate(t, e, delegada, time.Date(2026, 12, 5, 0, 0, 0, 0, time.UTC))
	setDelegation(t, e, delegada, inbox.Delegation{To: "Ana", FollowUp: time.Date(2026, 12, 9, 0, 0, 0, 0, time.UTC)})
	propia := newAction(t, e, u.ID, "Propia con fecha", computer, segs[0].ID, nil)
	setActionDate(t, e, propia, today)
	manana := newAction(t, e, u.ID, "Propia de mañana", computer, segs[0].ID, nil)
	setActionDate(t, e, manana, before)

	got, err := repo.TodayActions(ctx, u.ID, before)
	if err != nil {
		t.Fatalf("TodayActions: %v", err)
	}
	var ids []string
	for _, a := range got {
		ids = append(ids, a.ID)
	}
	// La pantalla edita la fecha con el updated_at leído (RN-60).
	if len(got) > 0 && got[0].UpdatedAt.IsZero() {
		t.Fatalf("TodayActions sin updated_at: %+v", got[0])
	}
	if want := []string{propia}; !slices.Equal(ids, want) {
		t.Fatalf("acciones = %v, want %v", ids, want)
	}
}

// RescheduleReminder cambia reminder_at y las horas de aviso de un recordatorio propio y abierto; una hora pasada se acepta (RN-36). Errores, por orden: lo ajeno, inexistente o con id mal formado es ErrNotFound (RN-19); lo hecho, ErrAlreadyDone; lo que no es recordatorio, ErrNotAReminder. Ningún error escribe.
func TestKanbanRescheduleReminder(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	u := e.newUser(identidad.RoleMember)
	other := e.newUser(identidad.RoleMember)
	repo, segs := seededKanban(t, e, u.ID)
	otherRepo, otherSegs := seededKanban(t, e, other.ID)
	computer := e.contextID(t, repo, u.ID, "computer")
	original := time.Date(2026, 12, 20, 13, 30, 0, 0, time.UTC)
	past := time.Date(2020, 1, 2, 3, 4, 5, 0, time.UTC)
	future := time.Date(2027, 3, 4, 5, 6, 7, 0, time.UTC)

	// requireUntouched afirma que el recordatorio sigue con la hora y el aviso originales.
	requireUntouched := func(t *testing.T, id string) {
		t.Helper()
		if at, warn := readReminder(t, e, id); at == nil || !at.Equal(original) || warn != 24 {
			t.Fatalf("recordatorio = %v, %d; want %v, 24 sin cambios", at, warn, original)
		}
	}

	t.Run("propio: acepta una hora pasada y guarda hora y aviso", func(t *testing.T) {
		r := newReminder(t, e, u.ID, "Propio", computer, segs[0].ID, nil, original, 24)
		if err := repo.RescheduleReminder(ctx, u.ID, r, past, 6); err != nil {
			t.Fatalf("RescheduleReminder: %v", err)
		}
		if at, warn := readReminder(t, e, r); at == nil || !at.Equal(past) || warn != 6 {
			t.Fatalf("recordatorio = %v, %d; want %v, 6", at, warn, past)
		}
	})
	t.Run("los extremos del aviso valen: 0 y 720", func(t *testing.T) {
		r := newReminder(t, e, u.ID, "Extremos", computer, segs[0].ID, nil, original, 24)
		for _, warn := range []int{0, 720} {
			if err := repo.RescheduleReminder(ctx, u.ID, r, future, warn); err != nil {
				t.Fatalf("aviso %d: %v", warn, err)
			}
			if at, got := readReminder(t, e, r); at == nil || !at.Equal(future) || got != warn {
				t.Fatalf("recordatorio = %v, %d; want %v, %d", at, got, future, warn)
			}
		}
	})
	t.Run("ajena, inexistente o id mal formado: ErrNotFound y no escribe", func(t *testing.T) {
		ajena := newReminder(t, e, other.ID, "Ajeno", e.contextID(t, otherRepo, other.ID, "computer"), otherSegs[0].ID, nil, original, 24)
		for _, id := range []string{ajena, e.newID(), "no-es-un-uuid"} {
			if err := repo.RescheduleReminder(ctx, u.ID, id, past, 6); !errors.Is(err, kanban.ErrNotFound) {
				t.Fatalf("id %q: err = %v, want ErrNotFound", id, err)
			}
		}
		requireUntouched(t, ajena)
	})
	t.Run("hecha: ErrAlreadyDone y no escribe", func(t *testing.T) {
		r := newReminder(t, e, u.ID, "Hecho", computer, segs[0].ID, nil, original, 24)
		setDone(t, e, r)
		if err := repo.RescheduleReminder(ctx, u.ID, r, past, 6); !errors.Is(err, kanban.ErrAlreadyDone) {
			t.Fatalf("err = %v, want ErrAlreadyDone", err)
		}
		requireUntouched(t, r)
	})
	t.Run("acción normal: ErrNotAReminder y no escribe", func(t *testing.T) {
		a := newAction(t, e, u.ID, "Normal", computer, segs[0].ID, nil)
		if err := repo.RescheduleReminder(ctx, u.ID, a, past, 6); !errors.Is(err, kanban.ErrNotAReminder) {
			t.Fatalf("err = %v, want ErrNotAReminder", err)
		}
		if at, warn := readReminder(t, e, a); at != nil || warn != 24 {
			t.Fatalf("acción = %v, %d; want sin reminder_at y aviso 24", at, warn)
		}
	})
	t.Run("acción normal hecha: ErrAlreadyDone antes que ErrNotAReminder", func(t *testing.T) {
		a := newAction(t, e, u.ID, "Normal hecha", computer, segs[0].ID, nil)
		setDone(t, e, a)
		if err := repo.RescheduleReminder(ctx, u.ID, a, past, 6); !errors.Is(err, kanban.ErrAlreadyDone) {
			t.Fatalf("err = %v, want ErrAlreadyDone", err)
		}
	})
}

// Un recordatorio se completa como cualquier acción: por CompleteNextAction y en lote (RN-36).
func TestKanbanCompletesReminders(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	at := time.Date(2026, 12, 9, 15, 0, 0, 0, time.UTC)
	u := e.newUser(identidad.RoleMember)
	repo, segs := seededKanban(t, e, u.ID)
	r1 := newReminder(t, e, u.ID, "Uno", e.contextID(t, repo, u.ID, "computer"), segs[0].ID, nil, at, 24)
	r2 := newReminder(t, e, u.ID, "Dos", e.contextID(t, repo, u.ID, "under_10_min"), segs[0].ID, nil, at, 24)

	start := dbNow(t, e)
	got, err := repo.CompleteNextAction(ctx, u.ID, r1)
	if err != nil || !got.Done || !got.IsReminder {
		t.Fatalf("CompleteNextAction = %+v, %v; want recordatorio hecho", got, err)
	}
	before := dbNow(t, e)
	if err := repo.BatchDone(ctx, u.ID, []string{r2}); err != nil {
		t.Fatalf("BatchDone: %v", err)
	}
	after := dbNow(t, e)
	if done, doneAt, _ := readAction(t, e, r1); !done || doneAt.Before(start) || doneAt.After(before) {
		t.Fatalf("recordatorio %s: hecho = %v, done_at = %v; want hecho entre %v y %v", r1, done, doneAt, start, before)
	}
	done, doneAt, _ := readAction(t, e, r2)
	if !done || doneAt.Before(before) || doneAt.After(after) {
		t.Fatalf("recordatorio %s: hecho = %v, done_at = %v; want hecho entre %v y %v", r2, done, doneAt, before, after)
	}
	if updated := readUpdatedAt(t, e, r2); !updated.Equal(doneAt) {
		t.Fatalf("recordatorio %s: updated_at = %v, want %v (el mismo instante que done_at)", r2, updated, doneAt)
	}
}

// Para hoy trae las abiertas, propias y no recordatorios con fecha hasta hoy, en orden de fecha. La vencida sale overdue. El día lo fija la zona del usuario: a las 02:00 UTC del 9 es el 8 en Buenos Aires y el 9 en Kiritimati (UTC+14).
func TestKanbanToday(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	at := time.Date(2026, 12, 9, 2, 0, 0, 0, time.UTC)
	u := e.newUser(identidad.RoleMember)
	other := e.newUser(identidad.RoleMember)
	repo, segs := seededKanban(t, e, u.ID)
	_, otherSegs := seededKanban(t, e, other.ID)
	computer := e.contextID(t, repo, u.ID, "computer")
	otherComputer := e.contextID(t, repo, other.ID, "computer")
	svc := kanbansvc.NewService(repo, ids.Generator{}, clock.Fake{T: at})

	// Se crea hoy antes que la vencida: el orden lo da action_date, no created_at.
	hoy := newAction(t, e, u.ID, "De hoy", computer, segs[0].ID, nil)
	setActionDate(t, e, hoy, dayStart(t, "2026-12-08"))
	vencida := newAction(t, e, u.ID, "Vencida", computer, segs[0].ID, nil)
	setActionDate(t, e, vencida, dayStart(t, "2026-12-05"))
	futura := newAction(t, e, u.ID, "Futura", computer, segs[0].ID, nil)
	setActionDate(t, e, futura, dayStart(t, "2026-12-09"))
	recordatorio := newAction(t, e, u.ID, "Recordatorio", computer, segs[0].ID, nil)
	setReminder(t, e, recordatorio)
	setActionDate(t, e, recordatorio, dayStart(t, "2026-12-05"))
	hecha := newAction(t, e, u.ID, "Hecha", computer, segs[0].ID, nil)
	setActionDate(t, e, hecha, dayStart(t, "2026-12-05"))
	setDone(t, e, hecha)
	ajena := newAction(t, e, other.ID, "Ajena", otherComputer, otherSegs[0].ID, nil)
	setActionDate(t, e, ajena, dayStart(t, "2026-12-05"))
	newAction(t, e, u.ID, "Sin fecha", computer, segs[0].ID, nil)

	type entry struct{ id, due string }
	list := func(t *testing.T, view kanban.TodayView) []entry {
		t.Helper()
		var out []entry
		for _, a := range view.Actions {
			out = append(out, entry{id: a.ID, due: a.DueStatus})
		}
		return out
	}

	t.Run("en Buenos Aires: hoy y la vencida, la vencida primero", func(t *testing.T) {
		view, err := svc.Today(ctx, u.ID)
		if err != nil {
			t.Fatalf("Today: %v", err)
		}
		if view.Date != "2026-12-08" {
			t.Fatalf("fecha = %q, want 2026-12-08", view.Date)
		}
		want := []entry{{id: vencida, due: kanban.DueOverdue}, {id: hoy, due: kanban.DueNone}}
		if got := list(t, view); !slices.Equal(got, want) {
			t.Fatalf("acciones = %+v, want %+v", got, want)
		}
	})
	t.Run("el recordatorio, la delegada y la acción de mañana van a waiting_tomorrow", func(t *testing.T) {
		manana := newAction(t, e, u.ID, "Aviso de mañana", computer, segs[0].ID, nil)
		if _, err := e.pool.Exec(ctx, `UPDATE next_actions SET is_reminder = true, reminder_at = '2026-12-09T15:00:00Z', warn_before_hours = 0 WHERE id = $1`, manana); err != nil {
			t.Fatalf("poner recordatorio: %v", err)
		}
		delegada := newAction(t, e, u.ID, "Delegada de mañana", e.contextID(t, repo, u.ID, inbox.DelegateContextCode), segs[0].ID, nil)
		if _, err := e.pool.Exec(ctx, `UPDATE next_actions SET delegated_to = 'Ana', follow_up_date = $2 WHERE id = $1`, delegada, dayStart(t, "2026-12-09")); err != nil {
			t.Fatalf("delegar: %v", err)
		}
		view, err := svc.Today(ctx, u.ID)
		if err != nil {
			t.Fatalf("Today: %v", err)
		}
		var got []string
		for _, w := range view.WaitingTomorrow {
			got = append(got, w.ID)
		}
		if want := []string{futura, delegada, manana}; !slices.Equal(got, want) {
			t.Fatalf("mañana = %v, want %v", got, want)
		}
		for _, w := range view.Waiting {
			if w.ID == manana || w.ID == delegada || w.ID == futura {
				t.Fatalf("lo de mañana no va en hoy: %+v", w)
			}
		}
		if _, err := e.pool.Exec(ctx, `UPDATE next_actions SET done = true, done_at = now() WHERE id = ANY($1::uuid[])`, []string{manana, delegada}); err != nil {
			t.Fatalf("cerrar: %v", err)
		}
	})
	t.Run("en Kiritimati el día cambia y la de mañana entra", func(t *testing.T) {
		if _, err := e.pool.Exec(ctx, `UPDATE users SET timezone = 'Pacific/Kiritimati' WHERE id = $1`, u.ID); err != nil {
			t.Fatalf("cambiar zona: %v", err)
		}
		view, err := svc.Today(ctx, u.ID)
		if err != nil {
			t.Fatalf("Today: %v", err)
		}
		if view.Date != "2026-12-09" {
			t.Fatalf("fecha = %q, want 2026-12-09", view.Date)
		}
		want := []entry{{id: vencida, due: kanban.DueOverdue}, {id: hoy, due: kanban.DueOverdue}, {id: futura, due: kanban.DueNone}}
		if got := list(t, view); !slices.Equal(got, want) {
			t.Fatalf("acciones = %+v, want %+v", got, want)
		}
	})
	t.Run("usuario sin fila: ErrNotFound", func(t *testing.T) {
		if _, err := svc.Today(ctx, e.newID()); !errors.Is(err, kanban.ErrNotFound) {
			t.Fatalf("err = %v, want ErrNotFound", err)
		}
	})
}

// La fecha vuelve igual sin importar el DateStyle de la conexión: action_date es timestamptz y el pool la lee y la escribe como instante, sin texto. El pool de prueba fuerza SQL, DMY en cada conexión.
func TestKanbanActionDateIgnoresDateStyle(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	cfg := testPool.Config().Copy()
	cfg.AfterConnect = func(ctx context.Context, conn *pgx.Conn) error {
		_, err := conn.Exec(ctx, `SET DateStyle = 'SQL, DMY'`)
		return err
	}
	dmy, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatalf("pool DMY: %v", err)
	}
	t.Cleanup(dmy.Close)
	var style string
	if err := dmy.QueryRow(ctx, `SELECT current_setting('DateStyle')`).Scan(&style); err != nil || style != "SQL, DMY" {
		t.Fatalf("DateStyle = %q (%v), want SQL, DMY", style, err)
	}

	day := time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC)
	before := day.AddDate(0, 0, 1)
	want := func(t *testing.T, where string, got *time.Time) {
		t.Helper()
		if got == nil {
			t.Fatalf("%s: action_date sin fecha, want %v", where, day)
		}
		if !got.Equal(day) {
			t.Fatalf("%s: action_date = %v, want %v", where, *got, day)
		}
	}
	u := e.newUser(identidad.RoleMember)
	repo, segs := seededKanban(t, e, u.ID)
	computer := e.contextID(t, repo, u.ID, "computer")
	proj := newProject(t, e, u.ID, segs[0].ID)
	abierta := newAction(t, e, u.ID, "Abierta", computer, segs[0].ID, nil)
	setActionDate(t, e, abierta, day)
	enProyecto := newAction(t, e, u.ID, "En proyecto", computer, segs[0].ID, proj)
	setActionDate(t, e, enProyecto, day)
	hecha := newAction(t, e, u.ID, "Se completa", computer, segs[0].ID, nil)
	setActionDate(t, e, hecha, day)

	dmyRepo := NewKanbanRepository(dmy, ids.Generator{})
	open, err := dmyRepo.OpenActions(ctx, u.ID, kanban.Filter{})
	if err != nil || len(open) != 3 {
		t.Fatalf("OpenActions: %d acciones, err %v, want 3", len(open), err)
	}
	for _, a := range open {
		want(t, "OpenActions", a.ActionDate)
	}
	today, err := dmyRepo.TodayActions(ctx, u.ID, before)
	if err != nil || len(today) != 3 {
		t.Fatalf("TodayActions: %d acciones, err %v, want 3", len(today), err)
	}
	for _, a := range today {
		want(t, "TodayActions", a.ActionDate)
	}
	detail, err := dmyRepo.FindProjectDetail(ctx, u.ID, proj)
	if err != nil || len(detail.Actions) != 1 {
		t.Fatalf("FindProjectDetail: %d acciones, err %v, want 1", len(detail.Actions), err)
	}
	want(t, "FindProjectDetail", detail.Actions[0].ActionDate)
	completed, err := dmyRepo.CompleteNextAction(ctx, u.ID, hecha)
	if err != nil {
		t.Fatalf("CompleteNextAction: %v", err)
	}
	want(t, "CompleteNextAction", completed.ActionDate)

	delegate := e.contextID(t, repo, u.ID, inbox.DelegateContextCode)
	delegada := newAction(t, e, u.ID, "Delegada", delegate, segs[0].ID, nil)
	setDelegation(t, e, delegada, inbox.Delegation{To: "Ana", FollowUp: time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC)})
	due, err := dmyRepo.DelegatedDue(ctx, u.ID, before)
	if err != nil || len(due) != 1 {
		t.Fatalf("DelegatedDue: %d acciones, err %v, want 1", len(due), err)
	}
	if got := due[0].Delegation.FollowUp; !got.Equal(day) {
		t.Fatalf("DelegatedDue: follow_up_date = %v, want %v", got, day)
	}
}

// lockActions toma el FOR UPDATE de las acciones dadas, por id, en una transacción que queda abierta hasta que el test la cierre. Devuelve la transacción y el pid de su sesión, como lockProject.
func lockActions(t *testing.T, e *testEnv, userID string, actionIDs []string) (pgx.Tx, int32) {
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
	if _, err := tx.Exec(ctx, `SELECT 1 FROM next_actions WHERE user_id = $1 AND id = ANY($2::uuid[]) ORDER BY id FOR UPDATE`, userID, actionIDs); err != nil {
		t.Fatalf("bloquear acciones: %v", err)
	}
	return tx, pid
}

// waitSettled espera a que done se cierre o a que n sesiones esperen detrás de holderPID, lo que pase primero. Sin sleep: cada vuelta es una consulta, y el deadline de ctx corta la espera.
func waitSettled(ctx context.Context, t *testing.T, e *testEnv, holderPID int32, n int, done <-chan struct{}) {
	t.Helper()
	for {
		select {
		case <-done:
			return
		default:
		}
		if queuedBehind(ctx, t, e, holderPID) >= n {
			return
		}
	}
}

// Cerrar un proyecto con acciones abiertas mientras un lote de Menos de 10 min toma esas mismas acciones (RN-31). Los dos las bloquean por id, así que no hay ciclo de locks (40P01). Un holder las toma todas antes; al soltarlo, ninguno sabe cuál recupera primero. El heap guarda en orden de inserción: con ids descendentes, el UPDATE de cierre (sin ORDER BY) recorre al revés que el lote, que va por id. Así el código viejo cae en 40P01 en la mayoría de las rondas, y el test afirma esa precondición física antes de bloquear. Sea cual sea el orden, ninguno da 40P01, el cierre sale bien y todas quedan hechas en un proyecto completed.
func TestKanbanCloseProjectVsBatchDoneNoDeadlock(t *testing.T) {
	e := newTestEnv(t)
	u := e.newUser(identidad.RoleMember)
	repo, segs := seededKanban(t, e, u.ID)
	under := e.contextID(t, repo, u.ID, "under_10_min")
	wctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	for range 5 {
		proj := newProject(t, e, u.ID, segs[0].ID)
		actions := make([]string, 6)
		for i := range actions {
			actions[i] = e.newID()
		}
		slices.Sort(actions)
		slices.Reverse(actions) // ids descendentes: se insertan en ese orden
		for _, id := range actions {
			if _, err := e.pool.Exec(wctx,
				`INSERT INTO next_actions (id, user_id, title, context_id, segment_id, project_id) VALUES ($1, $2, 'Rápida', $3, $4, $5)`,
				id, u.ID, under, segs[0].ID, proj); err != nil {
				t.Fatalf("insertar acción: %v", err)
			}
		}
		// Precondición física, solo para detectar el bug viejo (no afecta la correctitud del nuevo): el orden por ctid debería ser el de inserción, inverso al id. El heap no lo garantiza, así que si no se cumple se avisa con t.Logf y el invariante sigue; fallar acá sería un flake por placement, no un bug.
		rows, err := e.pool.Query(wctx, `SELECT id::text FROM next_actions WHERE user_id = $1 AND project_id = $2 ORDER BY ctid`, u.ID, proj)
		if err != nil {
			t.Fatalf("leer orden físico: %v", err)
		}
		physical, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			t.Fatalf("leer orden físico: %v", err)
		}
		if !slices.Equal(physical, actions) {
			t.Logf("aviso: orden físico (ctid) = %v, want %v: el de inserción, inverso al id; sin eso el UPDATE de cierre puede no cruzarse con el lote y el test no detecta el bug viejo", physical, actions)
		}

		holder, holderPID := lockActions(t, e, u.ID, actions)
		closeDone, batchDone := make(chan struct{}), make(chan struct{})
		var closeErr, batchErr error
		go func() {
			defer close(closeDone)
			_, closeErr = repo.UpdateProjectStatus(wctx, u.ID, proj, inbox.ProjectCompleted, true, nil)
		}()
		go func() {
			defer close(batchDone)
			batchErr = repo.BatchDone(wctx, u.ID, actions)
		}()
		waitBlockedBy(t, e, holderPID, 2) // los dos esperan las acciones del holder
		if err := holder.Rollback(wctx); err != nil {
			t.Fatalf("soltar el bloqueo: %v", err)
		}
		for _, done := range []chan struct{}{closeDone, batchDone} {
			select {
			case <-done:
			case <-wctx.Done():
				t.Fatalf("una llamada no terminó: %v", wctx.Err())
			}
		}
		if closeErr != nil {
			t.Fatalf("UpdateProjectStatus: %v", closeErr)
		}
		if batchErr != nil && !errors.Is(batchErr, kanban.ErrBatchNotEligible) {
			t.Fatalf("BatchDone err = %v, want nil o kanban.ErrBatchNotEligible (el cierre o el lote ya las hizo)", batchErr)
		}
		for _, id := range actions {
			if done, _, _ := readAction(t, e, id); !done {
				t.Fatalf("acción %s sin hacer, want hecha", id)
			}
		}
		if s := projectStatus(t, repo, u.ID, proj); s != inbox.ProjectCompleted {
			t.Fatalf("estado = %s, want completed", s)
		}
	}
}

// Cerrar sin confirmar mientras otra transacción marca hecha la última acción abierta (RN-31): el conteo sale de las filas bloqueadas, así que esa acción ya no cuenta y el cierre pasa. Un conteo sin lock la vería abierta y rechazaría.
func TestKanbanCloseProjectCountsLockedActions(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	wctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	u := e.newUser(identidad.RoleMember)
	repo, segs := seededKanban(t, e, u.ID)
	proj := newProject(t, e, u.ID, segs[0].ID)
	last := newAction(t, e, u.ID, "Última", e.contextID(t, repo, u.ID, "computer"), segs[0].ID, proj)

	// La otra transacción marca la acción hecha y todavía no confirma: tiene el lock de esa fila.
	doer, err := e.pool.Begin(ctx)
	if err != nil {
		t.Fatalf("abrir transacción: %v", err)
	}
	t.Cleanup(func() { _ = doer.Rollback(ctx) }) // si el test corta antes, suelta el lock
	var doerPID int32
	if err := doer.QueryRow(ctx, `SELECT pg_backend_pid()`).Scan(&doerPID); err != nil {
		t.Fatalf("leer pid: %v", err)
	}
	if _, err := doer.Exec(ctx, `UPDATE next_actions SET done = true, done_at = now(), updated_at = now() WHERE id = $1 AND user_id = $2`, last, u.ID); err != nil {
		t.Fatalf("marcar hecha: %v", err)
	}

	closeDone := make(chan struct{})
	var closeErr error
	go func() {
		defer close(closeDone)
		_, closeErr = repo.UpdateProjectStatus(wctx, u.ID, proj, inbox.ProjectCompleted, false, nil)
	}()
	waitSettled(wctx, t, e, doerPID, 1, closeDone) // el cierre espera a la otra transacción, o responde ya si no la necesita
	if err := doer.Commit(ctx); err != nil {
		t.Fatalf("confirmar la acción hecha: %v", err)
	}
	select {
	case <-closeDone:
	case <-wctx.Done():
		t.Fatalf("el cierre no terminó: %v", wctx.Err())
	}
	if closeErr != nil {
		t.Fatalf("UpdateProjectStatus sin abiertas: %v", closeErr)
	}
	if s := projectStatus(t, repo, u.ID, proj); s != inbox.ProjectCompleted {
		t.Fatalf("estado = %s, want completed", s)
	}
}

// Pausar no espera a una acción abierta que otra transacción tiene bloqueada: solo los cierres bloquean las acciones (RN-31). Con el deadline, un bloqueo que vuelva falla el test en vez de colgarlo.
func TestKanbanPauseDoesNotWaitForLockedAction(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	wctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	u := e.newUser(identidad.RoleMember)
	repo, segs := seededKanban(t, e, u.ID)
	proj := newProject(t, e, u.ID, segs[0].ID)
	act := newAction(t, e, u.ID, "Abierta", e.contextID(t, repo, u.ID, "computer"), segs[0].ID, proj)

	holder, _ := lockActions(t, e, u.ID, []string{act})
	pauseDone := make(chan struct{})
	var pauseErr error
	go func() {
		defer close(pauseDone)
		_, pauseErr = repo.UpdateProjectStatus(wctx, u.ID, proj, inbox.ProjectPaused, false, nil)
	}()
	select {
	case <-pauseDone:
	case <-wctx.Done():
		t.Fatalf("pausar esperó una acción bloqueada por otra transacción: %v", wctx.Err())
	}
	if pauseErr != nil {
		t.Fatalf("UpdateProjectStatus(paused): %v", pauseErr)
	}
	if s := projectStatus(t, repo, u.ID, proj); s != inbox.ProjectPaused {
		t.Fatalf("estado = %s, want paused", s)
	}
	if err := holder.Rollback(ctx); err != nil {
		t.Fatalf("soltar el bloqueo: %v", err)
	}
}

// Un DeleteContext entre el chequeo del contexto y el INSERT de la acción: la FK de contexto rechaza el INSERT y la respuesta es inbox.ErrContextNotFound (404), no un error crudo (500). El chequeo no toma lock, así que el DELETE sin confirmar no lo frena; el INSERT espera a la FK y, al confirmarse el DELETE, falla con 23503.
func TestKanbanInsertActionVsDeleteContextConcurrent(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	wctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	u := e.newUser(identidad.RoleMember)
	repo, segs := seededKanban(t, e, u.ID)
	proj := newProject(t, e, u.ID, segs[0].ID)
	custom := e.newID()
	if err := repo.InsertContext(ctx, u.ID, inbox.Context{ID: custom, Code: "propio", Name: "Propio", Color: inbox.ColorStone}); err != nil {
		t.Fatalf("InsertContext: %v", err)
	}

	// El DELETE de DeleteContext, sin confirmar: el contexto sigue visible para el chequeo, pero su fila está bloqueada.
	deleter, err := e.pool.Begin(ctx)
	if err != nil {
		t.Fatalf("abrir transacción: %v", err)
	}
	t.Cleanup(func() { _ = deleter.Rollback(ctx) }) // si el test corta antes, suelta el lock
	var deleterPID int32
	if err := deleter.QueryRow(ctx, `SELECT pg_backend_pid()`).Scan(&deleterPID); err != nil {
		t.Fatalf("leer pid: %v", err)
	}
	if _, err := deleter.Exec(ctx, `DELETE FROM contexts WHERE id = $1 AND user_id = $2 AND NOT is_system`, custom, u.ID); err != nil {
		t.Fatalf("borrar contexto: %v", err)
	}

	insertDone := make(chan struct{})
	var insertErr error
	go func() {
		defer close(insertDone)
		_, insertErr = repo.InsertNextAction(wctx, inbox.NextAction{ID: e.newID(), UserID: u.ID, Title: "Nueva", ContextID: custom, ProjectID: &proj})
	}()
	waitSettled(wctx, t, e, deleterPID, 1, insertDone) // el INSERT espera a la FK, o responde ya si no la necesita
	if err := deleter.Commit(ctx); err != nil {
		t.Fatalf("confirmar el borrado del contexto: %v", err)
	}
	select {
	case <-insertDone:
	case <-wctx.Done():
		t.Fatalf("el alta no terminó: %v", wctx.Err())
	}
	if !errors.Is(insertErr, inbox.ErrContextNotFound) {
		t.Fatalf("InsertNextAction err = %v, want inbox.ErrContextNotFound", insertErr)
	}
	if n := countNextActions(t, e, u.ID); n != 0 {
		t.Fatalf("acciones = %d, want 0", n)
	}
}
