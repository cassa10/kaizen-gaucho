//go:build integration

package postgres

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	appinbox "github.com/cassa10/kaizen-gaucho/backend/internal/app/inbox"
	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/identidad"
	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/inbox"
	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/reading"
	"github.com/cassa10/kaizen-gaucho/backend/internal/platform/clock"
	"github.com/cassa10/kaizen-gaucho/backend/internal/platform/ids"
	"github.com/cassa10/kaizen-gaucho/backend/internal/ports/inbound"
	"github.com/jackc/pgx/v5/pgconn"
)

// requireSQLState verifica que el error de la base tenga el SQLSTATE esperado (23514 CHECK, 23505 UNIQUE, 23502 NOT NULL).
func requireSQLState(t *testing.T, err error, code string) {
	t.Helper()
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != code {
		t.Fatalf("err = %v, want SQLSTATE %s", err, code)
	}
}

// newInboxItem inserta un ítem pendiente con un id nuevo, directo en SQL, para probar restricciones sin pasar por el dominio.
func newInboxItem(t *testing.T, e *testEnv, userID, title string) string {
	t.Helper()
	id := e.newID()
	if _, err := e.pool.Exec(context.Background(), `INSERT INTO inbox_items (id, user_id, title) VALUES ($1, $2, $3)`, id, userID, title); err != nil {
		t.Fatalf("insertar ítem: %v", err)
	}
	return id
}

// seededRepo devuelve el repo con los segmentos y contextos por defecto del usuario ya sembrados.
func seededRepo(t *testing.T, e *testEnv, userID string) InboxRepository {
	t.Helper()
	repo := NewInboxRepository(e.pool, ids.Generator{})
	if err := repo.EnsureDefaults(context.Background(), userID); err != nil {
		t.Fatalf("EnsureDefaults: %v", err)
	}
	return repo
}

// Las restricciones de la migración 00003 rechazan lo que el dominio no admite.
func TestInboxMigrationConstraints(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	u := e.newUser(identidad.RoleMember)
	repo := seededRepo(t, e, u.ID)

	t.Run("título vacío, solo espacios o de más de 200 caracteres", func(t *testing.T) {
		for _, title := range []string{"", "   ", strings.Repeat("a", 201)} {
			_, err := e.pool.Exec(ctx, `INSERT INTO inbox_items (id, user_id, title) VALUES ($1, $2, $3)`, e.newID(), u.ID, title)
			requireSQLState(t, err, "23514")
		}
	})

	t.Run("procesado sin outcome o sin processed_at", func(t *testing.T) {
		id := newInboxItem(t, e, u.ID, "Sin resultado")
		_, err := e.pool.Exec(ctx, `UPDATE inbox_items SET status = 'processed', processed_at = now() WHERE id = $1`, id)
		requireSQLState(t, err, "23514")
		_, err = e.pool.Exec(ctx, `UPDATE inbox_items SET status = 'processed', outcome = 'done_now' WHERE id = $1`, id)
		requireSQLState(t, err, "23514")
	})

	t.Run("pendiente con resultado", func(t *testing.T) {
		id := newInboxItem(t, e, u.ID, "Con resultado")
		_, err := e.pool.Exec(ctx, `UPDATE inbox_items SET outcome = 'done_now' WHERE id = $1`, id)
		requireSQLState(t, err, "23514")
	})

	t.Run("outcome desconocido no entra en la base", func(t *testing.T) {
		id := newInboxItem(t, e, u.ID, "Desconocido")
		_, err := e.pool.Exec(ctx, `UPDATE inbox_items SET status = 'processed', outcome = 'resource', processed_at = now() WHERE id = $1`, id)
		requireSQLState(t, err, "23514")
	})

	t.Run("acción siguiente sin contexto", func(t *testing.T) {
		_, err := e.pool.Exec(ctx, `INSERT INTO next_actions (id, user_id, title, context_id, segment_id) VALUES ($1, $2, 'Sin contexto', NULL, $3)`,
			e.newID(), u.ID, e.segmentID(t, repo, u.ID))
		requireSQLState(t, err, "23502")
	})

	t.Run("acción hecha sin done_at", func(t *testing.T) {
		_, err := e.pool.Exec(ctx, `INSERT INTO next_actions (id, user_id, title, context_id, segment_id, done) VALUES ($1, $2, 'Hecha', $3, $4, true)`,
			e.newID(), u.ID, e.contextByCode(t, repo, u.ID, "computer").ID, e.segmentID(t, repo, u.ID))
		requireSQLState(t, err, "23514")
	})

	t.Run("recordatorio sin reminder_at o reminder_at sin recordatorio", func(t *testing.T) {
		contextID := e.contextByCode(t, repo, u.ID, "computer").ID
		segID := e.segmentID(t, repo, u.ID)
		_, err := e.pool.Exec(ctx, `INSERT INTO next_actions (id, user_id, title, context_id, segment_id, is_reminder) VALUES ($1, $2, 'Recordatorio sin hora', $3, $4, true)`,
			e.newID(), u.ID, contextID, segID)
		requireSQLState(t, err, "23514")
		_, err = e.pool.Exec(ctx, `INSERT INTO next_actions (id, user_id, title, context_id, segment_id, reminder_at) VALUES ($1, $2, 'Hora sin recordatorio', $3, $4, now())`,
			e.newID(), u.ID, contextID, segID)
		requireSQLState(t, err, "23514")
	})
	t.Run("horas de aviso fuera de 0 a 720 o nulas", func(t *testing.T) {
		contextID := e.contextByCode(t, repo, u.ID, "computer").ID
		segID := e.segmentID(t, repo, u.ID)
		for _, w := range []any{-1, 721, nil} {
			_, err := e.pool.Exec(ctx, `INSERT INTO next_actions (id, user_id, title, context_id, segment_id, is_reminder, reminder_at, warn_before_hours) VALUES ($1, $2, 'Aviso', $3, $4, true, now(), $5)`,
				e.newID(), u.ID, contextID, segID, w)
			if w == nil {
				requireSQLState(t, err, "23502")
			} else {
				requireSQLState(t, err, "23514")
			}
		}
		for _, w := range []int{0, 720} {
			if _, err := e.pool.Exec(ctx, `INSERT INTO next_actions (id, user_id, title, context_id, segment_id, is_reminder, reminder_at, warn_before_hours) VALUES ($1, $2, 'Aviso', $3, $4, true, now(), $5)`,
				e.newID(), u.ID, contextID, segID, w); err != nil {
				t.Fatalf("aviso %d: %v", w, err)
			}
		}
	})
	t.Run("proyecto con estado desconocido", func(t *testing.T) {
		_, err := e.pool.Exec(ctx, `INSERT INTO projects (id, user_id, segment_id, title, status) VALUES ($1, $2, $3, 'Desconocido', 'otro')`,
			e.newID(), u.ID, e.segmentID(t, repo, u.ID))
		requireSQLState(t, err, "23514")
	})

	t.Run("código de contexto repetido por usuario", func(t *testing.T) {
		_, err := e.pool.Exec(ctx, `INSERT INTO contexts (id, user_id, code, name) VALUES ($1, $2, 'rock', 'Otra')`, e.newID(), u.ID)
		requireSQLState(t, err, "23505")
	})

	t.Run("nombre de segmento repetido sin distinguir mayúsculas", func(t *testing.T) {
		_, err := e.pool.Exec(ctx, `INSERT INTO segments (id, user_id, name) VALUES ($1, $2, 'trabajo')`, e.newID(), u.ID)
		requireSQLState(t, err, "23505")
	})
}

// segmentID y contextByCode devuelven filas sembradas, para armar datos válidos en los tests.
func (e *testEnv) segmentID(t *testing.T, repo InboxRepository, userID string) string {
	t.Helper()
	segs, err := repo.ListSegments(context.Background(), userID)
	if err != nil || len(segs) == 0 {
		t.Fatalf("ListSegments: %v (%d)", err, len(segs))
	}
	return segs[0].ID
}

func (e *testEnv) contextByCode(t *testing.T, repo InboxRepository, userID, code string) inbox.Context {
	t.Helper()
	cs, err := repo.ListContexts(context.Background(), userID)
	if err != nil {
		t.Fatalf("ListContexts: %v", err)
	}
	for _, c := range cs {
		if c.Code == code {
			return c
		}
	}
	t.Fatalf("no hay contexto %q", code)
	return inbox.Context{}
}

// La siembra es idempotente: llamarla de nuevo no duplica segmentos ni contextos.
func TestEnsureDefaultsIsIdempotent(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	u := e.newUser(identidad.RoleMember)
	repo := NewInboxRepository(e.pool, ids.Generator{})

	for range 2 {
		if err := repo.EnsureDefaults(ctx, u.ID); err != nil {
			t.Fatalf("EnsureDefaults: %v", err)
		}
	}

	segs, err := repo.ListSegments(ctx, u.ID)
	if err != nil {
		t.Fatalf("ListSegments: %v", err)
	}
	if len(segs) != 2 || segs[0].Name != "Trabajo" || segs[0].SortOrder != 1 || segs[1].Name != "Personal" {
		t.Fatalf("segmentos = %+v, want Trabajo y Personal", segs)
	}

	cs, err := repo.ListContexts(ctx, u.ID)
	if err != nil {
		t.Fatalf("ListContexts: %v", err)
	}
	if len(cs) != 7 {
		t.Fatalf("contextos = %d, want 7", len(cs))
	}
	for _, c := range cs {
		if !c.IsSystem {
			t.Fatalf("contexto %q sin is_system", c.Code)
		}
	}
	wantNames := []string{"Roca", "Menos de 10 min", "Fuera de Casa", "Delegar", "Compu", "Leer/Revisar", "Algún día/Tal vez"}
	for i, c := range cs {
		if c.Name != wantNames[i] {
			t.Fatalf("contexto %d (%q) = %q, want %q", i, c.Code, c.Name, wantNames[i])
		}
	}
}

// FindSegment devuelve el segmento propio y ErrNotFound para uno ajeno, inexistente o con id mal formado (RN-19).
func TestFindSegment(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	u := e.newUser(identidad.RoleMember)
	other := e.newUser(identidad.RoleMember)
	repo := seededRepo(t, e, u.ID)
	seededRepo(t, e, other.ID)

	segs, _ := repo.ListSegments(ctx, u.ID)
	got, err := repo.FindSegment(ctx, u.ID, segs[1].ID)
	if err != nil || got != segs[1] {
		t.Fatalf("propio: (%+v, %v), want (%+v, nil)", got, err, segs[1])
	}

	otherSegs, _ := repo.ListSegments(ctx, other.ID)
	for name, id := range map[string]string{"ajeno": otherSegs[0].ID, "inexistente": e.newID(), "mal formado": "no-es-uuid"} {
		if _, err := repo.FindSegment(ctx, u.ID, id); !errors.Is(err, inbox.ErrNotFound) {
			t.Fatalf("%s: err = %v, want ErrNotFound", name, err)
		}
	}
}

// UserTimezone del Inbox lee users.timezone de la fila del propio usuario: la zona por defecto, la que se cambie, y inbox.ErrNotFound si el usuario no existe.
func TestInboxUserTimezone(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	u := e.newUser(identidad.RoleMember)
	repo := seededRepo(t, e, u.ID)

	tz, err := repo.UserTimezone(ctx, u.ID)
	if err != nil || tz != "America/Argentina/Buenos_Aires" {
		t.Fatalf("UserTimezone = %q, %v; want la zona por defecto", tz, err)
	}
	if _, err := e.pool.Exec(ctx, `UPDATE users SET timezone = 'Pacific/Kiritimati' WHERE id = $1`, u.ID); err != nil {
		t.Fatalf("cambiar zona: %v", err)
	}
	if tz, err := repo.UserTimezone(ctx, u.ID); err != nil || tz != "Pacific/Kiritimati" {
		t.Fatalf("UserTimezone tras el cambio = %q, %v; want Pacific/Kiritimati", tz, err)
	}
	if _, err := repo.UserTimezone(ctx, e.newID()); !errors.Is(err, inbox.ErrNotFound) {
		t.Fatalf("UserTimezone de usuario inexistente = %v, want inbox.ErrNotFound", err)
	}
}

// Las FK compuestas de projects, next_actions y user_settings rechazan lo de otro usuario (23503). Las columnas nullable siguen aceptando NULL, y borrar el proyecto o el segmento solo las pone en NULL.
func TestCompositeFKsKeepUsersApart(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	u := e.newUser(identidad.RoleMember)
	other := e.newUser(identidad.RoleMember)
	repo := seededRepo(t, e, u.ID)
	seededRepo(t, e, other.ID)

	segs, _ := repo.ListSegments(ctx, u.ID)
	otherSegs, _ := repo.ListSegments(ctx, other.ID)
	ctxID := e.contextByCode(t, repo, u.ID, "computer").ID
	otherCtxID := e.contextByCode(t, repo, other.ID, "computer").ID
	projID, otherProjID := e.newID(), e.newID()
	if _, err := e.pool.Exec(ctx, `INSERT INTO projects (id, user_id, segment_id, title) VALUES ($1, $2, $3, 'Propio')`, projID, u.ID, segs[0].ID); err != nil {
		t.Fatalf("insertar proyecto: %v", err)
	}
	if _, err := e.pool.Exec(ctx, `INSERT INTO projects (id, user_id, segment_id, title) VALUES ($1, $2, $3, 'Ajeno')`, otherProjID, other.ID, otherSegs[0].ID); err != nil {
		t.Fatalf("insertar proyecto ajeno: %v", err)
	}
	insertNext := func(contextID, segmentID string, projectID any) (string, error) {
		id := e.newID()
		_, err := e.pool.Exec(ctx, `INSERT INTO next_actions (id, user_id, title, context_id, segment_id, project_id) VALUES ($1, $2, 'Prueba', $3, $4, $5)`, id, u.ID, contextID, segmentID, projectID)
		return id, err
	}

	t.Run("proyecto con segmento ajeno", func(t *testing.T) {
		_, err := e.pool.Exec(ctx, `INSERT INTO projects (id, user_id, segment_id, title) VALUES ($1, $2, $3, 'Segmento ajeno')`, e.newID(), u.ID, otherSegs[0].ID)
		requireSQLState(t, err, "23503")
	})
	t.Run("contexto ajeno", func(t *testing.T) {
		_, err := insertNext(otherCtxID, segs[0].ID, nil)
		requireSQLState(t, err, "23503")
	})
	t.Run("segmento ajeno", func(t *testing.T) {
		_, err := insertNext(ctxID, otherSegs[0].ID, nil)
		requireSQLState(t, err, "23503")
	})
	t.Run("proyecto ajeno", func(t *testing.T) {
		_, err := insertNext(ctxID, segs[0].ID, otherProjID)
		requireSQLState(t, err, "23503")
	})
	t.Run("project_id NULL se acepta", func(t *testing.T) {
		if _, err := insertNext(ctxID, segs[0].ID, nil); err != nil {
			t.Fatalf("insertar sin proyecto: %v", err)
		}
	})
	t.Run("borrar el proyecto deja project_id en NULL y la acción", func(t *testing.T) {
		id, err := insertNext(ctxID, segs[0].ID, projID)
		if err != nil {
			t.Fatalf("insertar con proyecto: %v", err)
		}
		if _, err := e.pool.Exec(ctx, `DELETE FROM projects WHERE id = $1`, projID); err != nil {
			t.Fatalf("borrar proyecto: %v", err)
		}
		var isNull bool
		if err := e.pool.QueryRow(ctx, `SELECT project_id IS NULL FROM next_actions WHERE id = $1`, id).Scan(&isNull); err != nil || !isNull {
			t.Fatalf("project_id tras borrar el proyecto: null = %v, err = %v; want null y la fila", isNull, err)
		}
	})
	t.Run("default_segment_id NULL se acepta y borrar el segmento lo deja en NULL", func(t *testing.T) {
		if _, err := e.pool.Exec(ctx, `INSERT INTO user_settings (user_id, default_segment_id) VALUES ($1, NULL)`, u.ID); err != nil {
			t.Fatalf("insertar user_settings con NULL: %v", err)
		}
		if _, err := e.pool.Exec(ctx, `UPDATE user_settings SET default_segment_id = $2 WHERE user_id = $1`, u.ID, segs[1].ID); err != nil {
			t.Fatalf("asignar default: %v", err)
		}
		if _, err := e.pool.Exec(ctx, `DELETE FROM segments WHERE id = $1`, segs[1].ID); err != nil {
			t.Fatalf("borrar segmento: %v", err)
		}
		var isNull bool
		if err := e.pool.QueryRow(ctx, `SELECT default_segment_id IS NULL FROM user_settings WHERE user_id = $1`, u.ID).Scan(&isNull); err != nil || !isNull {
			t.Fatalf("default_segment_id tras borrar el segmento: null = %v, err = %v; want null", isNull, err)
		}
	})
}

func TestListPendingNewestFirstAndOnlyPending(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	u := e.newUser(identidad.RoleMember)
	repo := seededRepo(t, e, u.ID)

	base := time.Date(2026, 12, 8, 9, 0, 0, 0, time.UTC)
	mk := func(title string, at time.Time) inbox.Item {
		id := e.newID()
		it := inbox.Item{ID: id, UserID: u.ID, Title: title, Status: inbox.StatusPending, CreatedAt: at}
		if err := repo.InsertItem(ctx, it); err != nil {
			t.Fatalf("InsertItem: %v", err)
		}
		return it
	}
	older := mk("Viejo", base)
	newer := mk("Nuevo", base.Add(time.Hour))
	done := mk("Hecho", base.Add(2*time.Hour))

	d, err := inbox.NewDecision("done_now", "", "", "", "", nil, "")
	if err != nil {
		t.Fatalf("NewDecision: %v", err)
	}
	processed, err := done.Process(d, base.Add(3*time.Hour))
	if err != nil {
		t.Fatalf("Process dominio: %v", err)
	}
	if err := repo.Process(ctx, processed, nil, nil, nil); err != nil {
		t.Fatalf("Process repo: %v", err)
	}

	items, err := repo.ListPending(ctx, u.ID)
	if err != nil {
		t.Fatalf("ListPending: %v", err)
	}
	if len(items) != 2 || items[0].ID != newer.ID || items[1].ID != older.ID {
		t.Fatalf("pendientes = %+v, want nuevo y viejo, sin el procesado", items)
	}

	if n, err := repo.CountPending(ctx, u.ID); err != nil || n != 2 {
		t.Fatalf("CountPending = %d, %v; want 2", n, err)
	}
	// RN-19: otro usuario no ve los pendientes ajenos.
	other := e.newUser(identidad.RoleMember)
	if n, err := repo.CountPending(ctx, other.ID); err != nil || n != 0 {
		t.Fatalf("CountPending ajeno = %d, %v; want 0", n, err)
	}
}

// El destino con recordatorio deja la Acción Siguiente con el instante exacto (timestamptz).
func TestProcessWritesReminderNextAction(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	u := e.newUser(identidad.RoleMember)
	repo := seededRepo(t, e, u.ID)

	itemID := newInboxItem(t, e, u.ID, "Renovar el seguro")
	item, err := repo.FindItem(ctx, u.ID, itemID)
	if err != nil {
		t.Fatalf("FindItem: %v", err)
	}
	ctxRow := e.contextByCode(t, repo, u.ID, "computer")
	segs, _ := repo.ListSegments(ctx, u.ID)
	d, err := inbox.NewDecision("reminder", segs[1].ID, ctxRow.ID, "", "2026-12-15T10:30:00-03:00", nil, "")
	if err != nil {
		t.Fatalf("NewDecision: %v", err)
	}
	at := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	processed, err := item.Process(d, at)
	if err != nil {
		t.Fatalf("Process dominio: %v", err)
	}
	chosen, err := repo.FindSegment(ctx, u.ID, d.SegmentID)
	if err != nil {
		t.Fatalf("FindSegment: %v", err)
	}
	na := d.NextAction(e.newID(), item, chosen, ctxRow)
	if err := repo.Process(ctx, processed, &na, nil, nil); err != nil {
		t.Fatalf("Process repo: %v", err)
	}

	got, err := repo.FindItem(ctx, u.ID, itemID)
	if err != nil {
		t.Fatalf("FindItem tras procesar: %v", err)
	}
	if got.Status != inbox.StatusProcessed || got.Outcome != inbox.OutcomeReminder || got.ProcessedAt == nil || !got.ProcessedAt.Equal(at) {
		t.Fatalf("ítem = %+v", got)
	}

	var title string
	var isReminder bool
	var reminderAt time.Time
	if err := e.pool.QueryRow(ctx,
		`SELECT title, is_reminder, reminder_at FROM next_actions WHERE id = $1 AND user_id = $2`,
		na.ID, u.ID).Scan(&title, &isReminder, &reminderAt); err != nil {
		t.Fatalf("leer acción siguiente: %v", err)
	}
	wantAt := time.Date(2026, 12, 15, 13, 30, 0, 0, time.UTC) // 10:30 en -03:00
	if title != "Renovar el seguro" || !isReminder || !reminderAt.Equal(wantAt) {
		t.Fatalf("acción = %q is_reminder=%v reminder_at=%v", title, isReminder, reminderAt)
	}
	var segmentID string
	if err := e.pool.QueryRow(ctx, `SELECT segment_id::text FROM next_actions WHERE id = $1`, na.ID).Scan(&segmentID); err != nil || segmentID != segs[1].ID {
		t.Fatalf("segmento = %q (%v), want el elegido %q", segmentID, err, segs[1].ID)
	}
}

// El recordatorio guarda sus horas de aviso: omitidas valen 24 (RN-36) y los extremos 0 y 720 se respetan.
func TestProcessPersistsWarnBeforeHours(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	u := e.newUser(identidad.RoleMember)
	repo := seededRepo(t, e, u.ID)
	ctxRow := e.contextByCode(t, repo, u.ID, "computer")
	segs, _ := repo.ListSegments(ctx, u.ID)
	six, zero, limit := 6, 0, 720

	cases := []struct {
		name string
		warn *int
		want int
	}{
		{"omitidas valen 24", nil, 24},
		{"6", &six, 6},
		{"0 explícito vale 0", &zero, 0},
		{"720", &limit, 720},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			item, err := repo.FindItem(ctx, u.ID, newInboxItem(t, e, u.ID, "Recordatorio"))
			if err != nil {
				t.Fatalf("FindItem: %v", err)
			}
			d, err := inbox.NewDecision("reminder", segs[1].ID, ctxRow.ID, "", "2026-12-15T10:30:00-03:00", tt.warn, "")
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
			na := d.NextAction(e.newID(), item, chosen, ctxRow)
			if err := repo.Process(ctx, processed, &na, nil, nil); err != nil {
				t.Fatalf("Process repo: %v", err)
			}
			var got int
			if err := e.pool.QueryRow(ctx, `SELECT warn_before_hours FROM next_actions WHERE id = $1 AND user_id = $2`, na.ID, u.ID).Scan(&got); err != nil {
				t.Fatalf("leer warn_before_hours: %v", err)
			}
			if got != tt.want {
				t.Fatalf("warn_before_hours = %d, want %d", got, tt.want)
			}
		})
	}
}

// RN-01 / CA-16: el outcome project crea un Proyecto con el título del ítem, el segmento elegido y el estado elegido, sin Acción Siguiente.
// Una acción siguiente que no es recordatorio guarda warn_before_hours = 24, el defecto de la columna, no 0.
func TestProcessNextActionStoresDefaultWarnBeforeHours(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	u := e.newUser(identidad.RoleMember)
	repo := seededRepo(t, e, u.ID)
	ctxRow := e.contextByCode(t, repo, u.ID, "computer")
	segs, _ := repo.ListSegments(ctx, u.ID)

	item, err := repo.FindItem(ctx, u.ID, newInboxItem(t, e, u.ID, "Llamar al banco"))
	if err != nil {
		t.Fatalf("FindItem: %v", err)
	}
	d, err := inbox.NewDecision("next_action", segs[1].ID, ctxRow.ID, "", "", nil, "")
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
	na := d.NextAction(e.newID(), item, chosen, ctxRow)
	if err := repo.Process(ctx, processed, &na, nil, nil); err != nil {
		t.Fatalf("Process repo: %v", err)
	}
	var got int
	if err := e.pool.QueryRow(ctx, `SELECT warn_before_hours FROM next_actions WHERE id = $1 AND user_id = $2`, na.ID, u.ID).Scan(&got); err != nil {
		t.Fatalf("leer warn_before_hours: %v", err)
	}
	if got != 24 {
		t.Fatalf("warn_before_hours = %d, want 24", got)
	}
}

// RN-37: la Acción Siguiente en Delegar guarda la persona y la fecha de seguimiento en sus columnas.
func TestProcessNextActionStoresDelegation(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	u := e.newUser(identidad.RoleMember)
	repo := seededRepo(t, e, u.ID)
	delegar := e.contextByCode(t, repo, u.ID, inbox.DelegateContextCode)
	segs, _ := repo.ListSegments(ctx, u.ID)
	svc := appinbox.NewService(repo, ids.Generator{}, clock.System{})

	to, fu := "Ana Pérez", "2026-12-20"
	if _, err := svc.Process(ctx, u.ID, newInboxItem(t, e, u.ID, "Pedir el presupuesto"), inbound.ProcessCommand{Outcome: "next_action", SegmentID: segs[0].ID, ContextID: delegar.ID, DelegatedTo: &to, FollowUpDate: &fu}); err != nil {
		t.Fatalf("Process: %v", err)
	}
	var gotTo *string
	var gotFollowUp *time.Time
	if err := e.pool.QueryRow(ctx, `SELECT delegated_to, follow_up_date FROM next_actions WHERE user_id = $1 AND title = 'Pedir el presupuesto'`, u.ID).Scan(&gotTo, &gotFollowUp); err != nil {
		t.Fatalf("leer delegación: %v", err)
	}
	// Inicio del día local del usuario, Buenos Aires (ADR-0014), no medianoche UTC.
	loc, err := time.LoadLocation("America/Argentina/Buenos_Aires")
	if err != nil {
		t.Fatalf("LoadLocation: %v", err)
	}
	if gotTo == nil || *gotTo != to || gotFollowUp == nil || !gotFollowUp.Equal(time.Date(2026, 12, 20, 0, 0, 0, 0, loc)) {
		t.Fatalf("delegated_to = %v, follow_up_date = %v", gotTo, gotFollowUp)
	}
}

// RN-19: un contexto Delegar de otro usuario responde no encontrado y el ítem queda pendiente.
func TestProcessDelegationRejectsOtherUserContext(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	u := e.newUser(identidad.RoleMember)
	otro := e.newUser(identidad.RoleMember)
	repo := seededRepo(t, e, u.ID)
	seededRepo(t, e, otro.ID)
	ajeno := e.contextByCode(t, repo, otro.ID, inbox.DelegateContextCode)
	segs, _ := repo.ListSegments(ctx, u.ID)
	itemID := newInboxItem(t, e, u.ID, "Pedir el presupuesto")
	svc := appinbox.NewService(repo, ids.Generator{}, clock.System{})

	to, fu := "Ana Pérez", "2026-12-20"
	_, err := svc.Process(ctx, u.ID, itemID, inbound.ProcessCommand{Outcome: "next_action", SegmentID: segs[0].ID, ContextID: ajeno.ID, DelegatedTo: &to, FollowUpDate: &fu})
	if !errors.Is(err, inbox.ErrContextNotFound) {
		t.Fatalf("err = %v, want ErrContextNotFound", err)
	}
	got, err := repo.FindItem(ctx, u.ID, itemID)
	if err != nil || got.Status != inbox.StatusPending {
		t.Fatalf("ítem = %+v, err = %v; want pendiente", got, err)
	}
}

func TestProcessCreatesProject(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	u := e.newUser(identidad.RoleMember)
	repo := seededRepo(t, e, u.ID)

	itemID := newInboxItem(t, e, u.ID, "Armar la oficina")
	item, err := repo.FindItem(ctx, u.ID, itemID)
	if err != nil {
		t.Fatalf("FindItem: %v", err)
	}
	segs, _ := repo.ListSegments(ctx, u.ID)
	d, err := inbox.NewDecision("project", segs[1].ID, "", "future", "", nil, "")
	if err != nil {
		t.Fatalf("NewDecision: %v", err)
	}
	at := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	processed, err := item.Process(d, at)
	if err != nil {
		t.Fatalf("Process dominio: %v", err)
	}
	chosen, err := repo.FindSegment(ctx, u.ID, d.SegmentID)
	if err != nil {
		t.Fatalf("FindSegment: %v", err)
	}
	proj := d.Project(e.newID(), item, chosen)
	if err := repo.Process(ctx, processed, nil, &proj, nil); err != nil {
		t.Fatalf("Process repo: %v", err)
	}

	var title, status, segmentID string
	if err := e.pool.QueryRow(ctx,
		`SELECT title, status, segment_id::text FROM projects WHERE id = $1 AND user_id = $2`,
		proj.ID, u.ID).Scan(&title, &status, &segmentID); err != nil {
		t.Fatalf("leer proyecto: %v", err)
	}
	if title != "Armar la oficina" || status != "future" || segmentID != segs[1].ID {
		t.Fatalf("proyecto = %q %q segmento=%q", title, status, segmentID)
	}

	var nexts int
	if err := e.pool.QueryRow(ctx, `SELECT count(*) FROM next_actions WHERE user_id = $1`, u.ID).Scan(&nexts); err != nil {
		t.Fatalf("contar acciones: %v", err)
	}
	if nexts != 0 {
		t.Fatalf("acciones siguientes = %d, want 0", nexts)
	}

	got, err := repo.FindItem(ctx, u.ID, itemID)
	if err != nil {
		t.Fatalf("FindItem tras procesar: %v", err)
	}
	if got.Status != inbox.StatusProcessed || got.Outcome != inbox.OutcomeProject {
		t.Fatalf("ítem = %+v", got)
	}
}

// Si el INSERT de la Acción Siguiente o del Proyecto falla, el UPDATE del ítem se deshace: sigue pendiente y no queda ninguna fila nueva (RN-01).
// Un segmento o contexto que no existe (borrado entre el chequeo del servicio y la transacción) hace fallar la FK del INSERT (SQLSTATE 23503), después de que el UPDATE ya corrió: el repo lo traduce a not found, no a un 500.
func TestProcessRollsBackOnFailedInsert(t *testing.T) {
	at := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)

	t.Run("acción siguiente", func(t *testing.T) {
		e := newTestEnv(t)
		ctx := context.Background()
		u := e.newUser(identidad.RoleMember)
		repo := seededRepo(t, e, u.ID)

		itemID := newInboxItem(t, e, u.ID, "Sin segmento")
		item, err := repo.FindItem(ctx, u.ID, itemID)
		if err != nil {
			t.Fatalf("FindItem: %v", err)
		}
		ctxRow := e.contextByCode(t, repo, u.ID, "computer")
		d, err := inbox.NewDecision("next_action", "seg-inexistente", ctxRow.ID, "", "", nil, "")
		if err != nil {
			t.Fatalf("NewDecision: %v", err)
		}
		processed, err := item.Process(d, at)
		if err != nil {
			t.Fatalf("Process dominio: %v", err)
		}
		na := d.NextAction(e.newID(), item, inbox.Segment{ID: e.newID()}, ctxRow)
		if err := repo.Process(ctx, processed, &na, nil, nil); !errors.Is(err, inbox.ErrSegmentNotFound) {
			t.Fatalf("Process = %v, want ErrSegmentNotFound", err)
		}
		requirePending(t, e, u.ID, itemID)
	})

	t.Run("acción siguiente con contexto borrado", func(t *testing.T) {
		e := newTestEnv(t)
		ctx := context.Background()
		u := e.newUser(identidad.RoleMember)
		repo := seededRepo(t, e, u.ID)

		itemID := newInboxItem(t, e, u.ID, "Sin contexto")
		item, err := repo.FindItem(ctx, u.ID, itemID)
		if err != nil {
			t.Fatalf("FindItem: %v", err)
		}
		// Propio: la base no deja borrar uno del sistema.
		ctxRow := newCustomContext(t, e, NewKanbanRepository(e.pool, ids.Generator{}), u.ID, "Taller")
		d, err := inbox.NewDecision("next_action", e.segmentID(t, repo, u.ID), ctxRow.ID, "", "", nil, "")
		if err != nil {
			t.Fatalf("NewDecision: %v", err)
		}
		processed, err := item.Process(d, at)
		if err != nil {
			t.Fatalf("Process dominio: %v", err)
		}
		chosen, err := repo.FindSegment(ctx, u.ID, d.SegmentID)
		if err != nil {
			t.Fatalf("FindSegment: %v", err)
		}
		if _, err := e.pool.Exec(ctx, `DELETE FROM contexts WHERE id = $1`, ctxRow.ID); err != nil {
			t.Fatalf("borrar contexto: %v", err)
		}
		na := d.NextAction(e.newID(), item, chosen, ctxRow)
		if err := repo.Process(ctx, processed, &na, nil, nil); !errors.Is(err, inbox.ErrContextNotFound) {
			t.Fatalf("Process = %v, want ErrContextNotFound", err)
		}
		requirePending(t, e, u.ID, itemID)
	})

	t.Run("lectura o nota", func(t *testing.T) {
		e := newTestEnv(t)
		ctx := context.Background()
		u := e.newUser(identidad.RoleMember)
		repo := seededRepo(t, e, u.ID)

		itemID := newInboxItem(t, e, u.ID, "Sin título")
		item, err := repo.FindItem(ctx, u.ID, itemID)
		if err != nil {
			t.Fatalf("FindItem: %v", err)
		}
		d, err := inbox.NewDecision("note", "", "", "", "", nil, "")
		if err != nil {
			t.Fatalf("NewDecision: %v", err)
		}
		processed, err := item.Process(d, at)
		if err != nil {
			t.Fatalf("Process dominio: %v", err)
		}
		// Un título vacío viola la CHECK de saved_items: el INSERT falla después del UPDATE.
		requireSQLState(t, repo.Process(ctx, processed, nil, nil, &reading.Reading{}), "23514")
		requirePending(t, e, u.ID, itemID)
	})

	t.Run("proyecto", func(t *testing.T) {
		e := newTestEnv(t)
		ctx := context.Background()
		u := e.newUser(identidad.RoleMember)
		repo := seededRepo(t, e, u.ID)

		itemID := newInboxItem(t, e, u.ID, "Sin segmento")
		item, err := repo.FindItem(ctx, u.ID, itemID)
		if err != nil {
			t.Fatalf("FindItem: %v", err)
		}
		d, err := inbox.NewDecision("project", "seg-inexistente", "", "active", "", nil, "")
		if err != nil {
			t.Fatalf("NewDecision: %v", err)
		}
		processed, err := item.Process(d, at)
		if err != nil {
			t.Fatalf("Process dominio: %v", err)
		}
		proj := d.Project(e.newID(), item, inbox.Segment{ID: e.newID()})
		if err := repo.Process(ctx, processed, nil, &proj, nil); !errors.Is(err, inbox.ErrSegmentNotFound) {
			t.Fatalf("Process = %v, want ErrSegmentNotFound", err)
		}
		requirePending(t, e, u.ID, itemID)
	})
}

// requirePending afirma que el ítem sigue pendiente y que el usuario no tiene Acciones Siguientes, Proyectos, lecturas ni notas nuevas.
func requirePending(t *testing.T, e *testEnv, userID, itemID string) {
	t.Helper()
	ctx := context.Background()
	var status string
	if err := e.pool.QueryRow(ctx, `SELECT status FROM inbox_items WHERE id = $1`, itemID).Scan(&status); err != nil {
		t.Fatalf("leer ítem: %v", err)
	}
	if status != "pending" {
		t.Fatalf("inbox_items.status = %q, want pending", status)
	}
	var nexts, projects int
	if err := e.pool.QueryRow(ctx,
		`SELECT (SELECT count(*) FROM next_actions WHERE user_id = $1), (SELECT count(*) FROM projects WHERE user_id = $1) + (SELECT count(*) FROM saved_items WHERE user_id = $1)`,
		userID).Scan(&nexts, &projects); err != nil {
		t.Fatalf("contar filas: %v", err)
	}
	if nexts != 0 || projects != 0 {
		t.Fatalf("filas nuevas: acciones siguientes = %d, proyectos, lecturas y notas = %d; want 0 y 0", nexts, projects)
	}
}

// Dos pedidos procesan el mismo ítem a la vez: uno gana, el otro recibe ErrAlreadyProcessed y se crea una sola fila (RN-01).
func TestConcurrentProcessCreatesOnce(t *testing.T) {
	cases := []struct {
		name          string
		outcome       string
		projectStatus string
		countQuery    string
	}{
		{name: "acción siguiente", outcome: "next_action", countQuery: `SELECT count(*) FROM next_actions WHERE user_id = $1 AND title = $2`},
		{name: "proyecto", outcome: "project", projectStatus: "active", countQuery: `SELECT count(*) FROM projects WHERE user_id = $1 AND title = $2`},
		{name: "lectura", outcome: "reading", countQuery: `SELECT count(*) FROM saved_items WHERE user_id = $1 AND title = $2 AND noted_at IS NULL`},
		{name: "nota", outcome: "note", countQuery: `SELECT count(*) FROM saved_items WHERE user_id = $1 AND title = $2 AND noted_at IS NOT NULL`},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			e := newTestEnv(t)
			ctx := context.Background()
			u := e.newUser(identidad.RoleMember)
			repo := seededRepo(t, e, u.ID)

			title := "Carrera " + tt.outcome
			item, err := repo.FindItem(ctx, u.ID, newInboxItem(t, e, u.ID, title))
			if err != nil {
				t.Fatalf("FindItem: %v", err)
			}
			ctxRow := e.contextByCode(t, repo, u.ID, "computer")
			contextID := ""
			if tt.outcome == "next_action" {
				contextID = ctxRow.ID
			}
			segID := ""
			if tt.outcome == "next_action" || tt.outcome == "project" {
				segID = "seg"
			}
			d, err := inbox.NewDecision(tt.outcome, segID, contextID, tt.projectStatus, "", nil, "")
			if err != nil {
				t.Fatalf("NewDecision: %v", err)
			}
			segs, _ := repo.ListSegments(ctx, u.ID)

			// Cada goroutine arma su propio resultado con su id; la barrera hace que arranquen juntas.
			newIDs := []string{e.newID(), e.newID()}
			start := make(chan struct{})
			errs := make([]error, 2)
			var wg sync.WaitGroup
			for i := range errs {
				wg.Add(1)
				go func() {
					defer wg.Done()
					<-start
					processed, err := item.Process(d, time.Now().UTC())
					if err != nil {
						errs[i] = err
						return
					}
					var na *inbox.NextAction
					var proj *inbox.Project
					var saved *reading.Reading
					if d.CreatesSavedItem() {
						saved = &reading.Reading{Title: item.Title}
					} else if d.CreatesProject() {
						p := d.Project(newIDs[i], item, segs[0])
						proj = &p
					} else {
						n := d.NextAction(newIDs[i], item, segs[0], ctxRow)
						na = &n
					}
					errs[i] = repo.Process(ctx, processed, na, proj, saved)
				}()
			}
			close(start)
			wg.Wait()

			won, lost := 0, 0
			for _, err := range errs {
				switch {
				case err == nil:
					won++
				case errors.Is(err, inbox.ErrAlreadyProcessed):
					lost++
				default:
					t.Fatalf("Process: %v", err)
				}
			}
			if won != 1 || lost != 1 {
				t.Fatalf("ganadores = %d, perdedores = %d, want 1 y 1", won, lost)
			}

			var rows int
			if err := e.pool.QueryRow(ctx, tt.countQuery, u.ID, title).Scan(&rows); err != nil {
				t.Fatalf("contar filas: %v", err)
			}
			if rows != 1 {
				t.Fatalf("filas creadas = %d, want 1", rows)
			}
		})
	}
}

// Ningún lookup deja ver lo de otro usuario: ni ítems, ni contextos, ni segmentos (RN-19).
func TestInboxIsolatedByUser(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	owner := e.newUser(identidad.RoleMember)
	other := e.newUser(identidad.RoleMember)
	repo := seededRepo(t, e, owner.ID)
	seededRepo(t, e, other.ID)

	itemID := newInboxItem(t, e, owner.ID, "Privado")
	ctxID := e.contextByCode(t, repo, owner.ID, "rock").ID

	if _, err := repo.FindItem(ctx, other.ID, itemID); !errors.Is(err, inbox.ErrNotFound) {
		t.Fatalf("FindItem ajeno: err = %v, want ErrNotFound", err)
	}
	if _, err := repo.FindContext(ctx, other.ID, ctxID); !errors.Is(err, inbox.ErrNotFound) {
		t.Fatalf("FindContext ajeno: err = %v, want ErrNotFound", err)
	}
	pending, err := repo.ListPending(ctx, other.ID)
	if err != nil || len(pending) != 0 {
		t.Fatalf("ListPending ajeno = %+v, %v", pending, err)
	}
	ownSegs, _ := repo.ListSegments(ctx, owner.ID)
	otherSegs, err := repo.ListSegments(ctx, other.ID)
	if err != nil || len(otherSegs) != 2 || otherSegs[0].ID == ownSegs[0].ID {
		t.Fatalf("ListSegments ajeno = %+v, %v; want sus propios dos segmentos", otherSegs, err)
	}
	if _, err := repo.FindItem(ctx, owner.ID, itemID); err != nil {
		t.Fatalf("FindItem propio: %v", err)
	}
}

// Un id que no es UUID no existe: responde ErrNotFound sin llegar a la base. Un UUID en mayúsculas encuentra igual la fila.
func TestFindWithMalformedAndUpperCaseID(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	u := e.newUser(identidad.RoleMember)
	repo := seededRepo(t, e, u.ID)
	itemID := newInboxItem(t, e, u.ID, "Mayúsculas")

	for _, bad := range []string{"no-es-uuid", ""} {
		if _, err := repo.FindItem(ctx, u.ID, bad); !errors.Is(err, inbox.ErrNotFound) {
			t.Fatalf("FindItem(%q): err = %v, want ErrNotFound", bad, err)
		}
		if _, err := repo.FindContext(ctx, u.ID, bad); !errors.Is(err, inbox.ErrNotFound) {
			t.Fatalf("FindContext(%q): err = %v, want ErrNotFound", bad, err)
		}
	}
	if _, err := repo.FindItem(ctx, u.ID, strings.ToUpper(itemID)); err != nil {
		t.Fatalf("FindItem en mayúsculas: %v", err)
	}
}

// RN-01: reading y note crean una sola fila en saved_items, del dueño del ítem; reintentar da 409 y no duplica (RN-19).
func TestProcessCreatesReadingOrNote(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	for _, outcome := range []string{"reading", "note"} {
		t.Run(outcome, func(t *testing.T) {
			u := e.newUser(identidad.RoleMember)
			other := e.newUser(identidad.RoleMember)
			repo := seededRepo(t, e, u.ID)
			svc := appinbox.NewService(repo, ids.Generator{}, clock.System{})
			readings := NewReadingRepository(e.pool)
			itemID := newInboxItem(t, e, u.ID, "Leer el paper")
			cmd := inbound.ProcessCommand{Outcome: outcome, URL: "https://example.com/a"}

			if _, err := svc.Process(ctx, other.ID, itemID, cmd); !errors.Is(err, inbox.ErrNotFound) {
				t.Fatalf("ítem ajeno: err = %v, want ErrNotFound", err)
			}
			requirePending(t, e, u.ID, itemID)
			if _, err := svc.Process(ctx, u.ID, itemID, cmd); err != nil {
				t.Fatalf("Process: %v", err)
			}
			if _, err := svc.Process(ctx, u.ID, itemID, cmd); !errors.Is(err, inbox.ErrAlreadyProcessed) {
				t.Fatalf("reintento: err = %v, want ErrAlreadyProcessed", err)
			}

			list, err := readings.List(ctx, u.ID)
			if err != nil {
				t.Fatalf("List: %v", err)
			}
			notes, err := readings.ListNotes(ctx, u.ID)
			if err != nil {
				t.Fatalf("ListNotes: %v", err)
			}
			if outcome == "reading" {
				if len(list) != 1 || len(notes) != 0 || list[0].Title != "Leer el paper" || list[0].URL != cmd.URL || list[0].Status != reading.StatusUnread {
					t.Fatalf("lecturas = %+v, notas = %+v", list, notes)
				}
			} else if len(notes) != 1 || len(list) != 0 || notes[0].Title != "Leer el paper" || notes[0].URL != cmd.URL || notes[0].Comment != "" || notes[0].Place.Type != reading.PlaceUnfiled {
				t.Fatalf("lecturas = %+v, notas = %+v", list, notes)
			}
			otherList, _ := readings.List(ctx, other.ID)
			otherNotes, _ := readings.ListNotes(ctx, other.ID)
			if len(otherList) != 0 || len(otherNotes) != 0 {
				t.Fatalf("otra cuenta ve %+v %+v", otherList, otherNotes)
			}
		})
	}
}
