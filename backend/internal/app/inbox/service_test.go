package inbox

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/inbox"
	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/kanban"
	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/reading"
	"github.com/cassa10/kaizen-gaucho/backend/internal/ports/inbound"
)

func TestCaptureValidatesTitleBeforeTouchingStore(t *testing.T) {
	t.Parallel()
	for _, title := range []string{"", "   ", "\t\n", "Pagar\x00luz", strings.Repeat("a", 201)} {
		f := fixture()
		svc, _ := newService(f)
		if _, err := svc.Capture(context.Background(), userA, title); !errors.Is(err, inbox.ErrInvalidTitle) {
			t.Fatalf("Capture(%q) err = %v, want ErrInvalidTitle", title, err)
		}
		if f.seeded != 0 || len(f.inserted) != 0 {
			t.Fatalf("título inválido tocó el repo: seeded=%d inserted=%d", f.seeded, len(f.inserted))
		}
	}
}

func TestCaptureStoresPendingItem(t *testing.T) {
	t.Parallel()
	f := fixture()
	svc, _ := newService(f)
	item, err := svc.Capture(context.Background(), userA, "  Pagar la luz  ")
	if err != nil {
		t.Fatalf("Capture: %v", err)
	}
	want := inbox.Item{ID: "new-1", UserID: userA, Title: "Pagar la luz", Status: inbox.StatusPending, CreatedAt: now}
	if item != want {
		t.Fatalf("item = %+v, want %+v", item, want)
	}
	if len(f.inserted) != 1 || f.inserted[0] != want {
		t.Fatalf("inserted = %+v", f.inserted)
	}
	if f.seeded != 1 {
		t.Fatalf("seeded = %d, want 1", f.seeded)
	}
}

func TestCaptureErrors(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		setup func(f *fakeRepo, ids *fakeIDs)
	}{
		{name: "sembrar falla", setup: func(f *fakeRepo, _ *fakeIDs) { f.fail["EnsureDefaults"] = errBoom }},
		{name: "generar id falla", setup: func(_ *fakeRepo, ids *fakeIDs) { ids.err = errBoom }},
		{name: "guardar falla", setup: func(f *fakeRepo, _ *fakeIDs) { f.fail["InsertItem"] = errBoom }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := fixture()
			svc, ids := newService(f)
			tt.setup(f, ids)
			if _, err := svc.Capture(context.Background(), userA, "Algo"); !errors.Is(err, errBoom) {
				t.Fatalf("err = %v, want errBoom", err)
			}
		})
	}
}

func TestListReturnsPendingOfUser(t *testing.T) {
	t.Parallel()
	f := fixture()
	svc, _ := newService(f)
	items, err := svc.List(context.Background(), userA)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(items) != 1 || items[0].ID != "item-1" {
		t.Fatalf("items = %+v, want solo item-1 (ni procesados ni ajenos)", items)
	}
}

// RN-19: cuenta solo los pendientes propios, y cero es una respuesta válida.
func TestCountPendingOfUser(t *testing.T) {
	t.Parallel()
	f := fixture()
	svc, _ := newService(f)
	if n, err := svc.Count(context.Background(), userA); err != nil || n != 1 {
		t.Fatalf("Count = %d, %v; want 1 (ni procesados ni ajenos)", n, err)
	}
	if n, err := svc.Count(context.Background(), "usuario-sin-items"); err != nil || n != 0 {
		t.Fatalf("Count sin ítems = %d, %v; want 0", n, err)
	}
	f.fail["CountPending"] = errBoom
	if _, err := svc.Count(context.Background(), userA); !errors.Is(err, errBoom) {
		t.Fatalf("contar: err = %v", err)
	}
}

func TestListErrors(t *testing.T) {
	t.Parallel()
	f := fixture()
	f.fail["EnsureDefaults"] = errBoom
	svc, _ := newService(f)
	if _, err := svc.List(context.Background(), userA); !errors.Is(err, errBoom) {
		t.Fatalf("sembrar: err = %v", err)
	}
	f = fixture()
	f.fail["ListPending"] = errBoom
	svc, _ = newService(f)
	if _, err := svc.List(context.Background(), userA); !errors.Is(err, errBoom) {
		t.Fatalf("listar: err = %v", err)
	}
}

func TestProcessOutcomesThatCreateNothing(t *testing.T) {
	t.Parallel()
	for _, outcome := range []string{"done_now", "discarded"} {
		t.Run(outcome, func(t *testing.T) {
			t.Parallel()
			f := fixture()
			svc, _ := newService(f)
			got, err := svc.Process(context.Background(), userA, "item-1", inbound.ProcessCommand{Outcome: outcome})
			if err != nil {
				t.Fatalf("Process: %v", err)
			}
			if got.Status != inbox.StatusProcessed || string(got.Outcome) != outcome || got.ProcessedAt == nil || !got.ProcessedAt.Equal(now) {
				t.Fatalf("item = %+v", got)
			}
			if len(f.nexts) != 1 || f.nexts[0] != nil || f.projs[0] != nil {
				t.Fatalf("no debe crear nada: nexts=%+v projs=%+v", f.nexts, f.projs)
			}
		})
	}
}

func TestProcessCreatesNextActionWithChosenSegment(t *testing.T) {
	t.Parallel()
	f := fixture()
	svc, _ := newService(f)
	_, err := svc.Process(context.Background(), userA, "item-1", inbound.ProcessCommand{Outcome: "next_action", SegmentID: "seg-personal", ContextID: "ctx-compu"})
	if err != nil {
		t.Fatalf("Process: %v", err)
	}
	na := f.nexts[0]
	if na == nil {
		t.Fatal("falta la Acción Siguiente")
	}
	if na.ID != "new-1" || na.UserID != userA || na.Title != "Llamar al banco" || na.ContextID != "ctx-compu" || na.SegmentID != "seg-personal" {
		t.Fatalf("next action = %+v", na)
	}
	if na.IsReminder || na.ReminderAt != nil {
		t.Fatalf("next_action sin recordatorio: %+v", na)
	}
	if f.projs[0] != nil {
		t.Fatalf("next_action no crea proyecto: %+v", f.projs[0])
	}
}

// RN-01.a: el recordatorio guarda el instante con su offset; 10:30 en -03:00 es 13:30 UTC.
func TestProcessReminderKeepsInstant(t *testing.T) {
	t.Parallel()
	f := fixture()
	svc, _ := newService(f)
	_, err := svc.Process(context.Background(), userA, "item-1", inbound.ProcessCommand{Outcome: "reminder", SegmentID: "seg-trabajo", ContextID: "ctx-compu", ReminderAt: "2026-12-15T10:30:00-03:00"})
	if err != nil {
		t.Fatalf("Process: %v", err)
	}
	na := f.nexts[0]
	want := time.Date(2026, 12, 15, 13, 30, 0, 0, time.UTC)
	if !na.IsReminder || na.ReminderAt == nil || !na.ReminderAt.Equal(want) || na.ContextID != "ctx-compu" {
		t.Fatalf("reminder = %+v", na)
	}
	if f.projs[0] != nil {
		t.Fatalf("reminder no crea proyecto: %+v", f.projs[0])
	}
}

// Las horas de aviso del pedido llegan a la acción; omitidas valen 24 (RN-36).
func TestProcessReminderWarnBeforeHours(t *testing.T) {
	t.Parallel()
	six := 6
	tests := []struct {
		name string
		warn *int
		want int
	}{
		{name: "omitidas", warn: nil, want: 24},
		{name: "seis horas", warn: &six, want: 6},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := fixture()
			svc, _ := newService(f)
			cmd := inbound.ProcessCommand{Outcome: "reminder", SegmentID: "seg-trabajo", ContextID: "ctx-compu", ReminderAt: "2026-12-15T10:30:00-03:00", WarnBeforeHours: tt.warn}
			if _, err := svc.Process(context.Background(), userA, "item-1", cmd); err != nil {
				t.Fatalf("Process: %v", err)
			}
			if got := f.nexts[0].WarnBeforeHours; got != tt.want {
				t.Fatalf("horas de aviso = %d, want %d", got, tt.want)
			}
		})
	}
}

// RN-01 / CA-16: el outcome project crea un Proyecto con el título del ítem, el segmento elegido y el estado elegido. No crea Acción Siguiente.
func TestProcessProjectCreatesProject(t *testing.T) {
	t.Parallel()
	for _, status := range []string{"active", "future"} {
		t.Run(status, func(t *testing.T) {
			t.Parallel()
			f := fixture()
			svc, _ := newService(f)
			got, err := svc.Process(context.Background(), userA, "item-1", inbound.ProcessCommand{Outcome: "project", SegmentID: "seg-personal", ProjectStatus: status})
			if err != nil {
				t.Fatalf("Process: %v", err)
			}
			if got.Status != inbox.StatusProcessed || got.Outcome != inbox.OutcomeProject {
				t.Fatalf("item = %+v", got)
			}
			p := f.projs[0]
			if p == nil {
				t.Fatal("falta el Proyecto")
			}
			wantStatus := inbox.ProjectStatus(status)
			if p.ID != "new-1" || p.UserID != userA || p.Title != "Llamar al banco" || p.SegmentID != "seg-personal" || p.Status != wantStatus {
				t.Fatalf("project = %+v", p)
			}
			if f.nexts[0] != nil {
				t.Fatalf("project no crea Acción Siguiente: %+v", f.nexts[0])
			}
		})
	}
}

// Cada caso devuelve el error de dominio y no deja nada escrito.
func TestProcessRejectsWithoutWriting(t *testing.T) {
	t.Parallel()
	tooMany := 721
	tests := []struct {
		name    string
		itemID  string
		cmd     inbound.ProcessCommand
		wantErr error
	}{
		{name: "outcome desconocido", itemID: "item-1", cmd: inbound.ProcessCommand{Outcome: "otro"}, wantErr: inbox.ErrInvalidOutcome},
		{name: "resource no es un destino", itemID: "item-1", cmd: inbound.ProcessCommand{Outcome: "resource"}, wantErr: inbox.ErrInvalidOutcome},
		{name: "enlace con otro destino", itemID: "nope", cmd: inbound.ProcessCommand{Outcome: "done_now", URL: "https://example.com"}, wantErr: inbox.ErrURLNotAllowed},
		{name: "enlace inválido", itemID: "item-1", cmd: inbound.ProcessCommand{Outcome: "reading", URL: "ftp://example.com"}, wantErr: reading.ErrURL},
		{name: "enlace inválido en ítem ajeno responde no encontrado (RN-19)", itemID: "item-ajeno", cmd: inbound.ProcessCommand{Outcome: "note", URL: "nada"}, wantErr: inbox.ErrNotFound},
		{name: "lectura sobre ítem ya procesado (409)", itemID: "item-2", cmd: inbound.ProcessCommand{Outcome: "reading"}, wantErr: inbox.ErrAlreadyProcessed},
		{name: "lectura con persona", itemID: "item-1", cmd: inbound.ProcessCommand{Outcome: "reading", DelegatedTo: new(string)}, wantErr: inbox.ErrDelegationNotAllowed},
		{name: "next_action sin segmento", itemID: "item-1", cmd: inbound.ProcessCommand{Outcome: "next_action", ContextID: "ctx-compu"}, wantErr: inbox.ErrSegmentRequired},
		{name: "done_now con segmento", itemID: "item-1", cmd: inbound.ProcessCommand{Outcome: "done_now", SegmentID: "seg-trabajo"}, wantErr: inbox.ErrSegmentNotAllowed},
		{name: "next_action sin contexto", itemID: "item-1", cmd: inbound.ProcessCommand{Outcome: "next_action", SegmentID: "seg-trabajo"}, wantErr: inbox.ErrContextRequired},
		{name: "done_now con contexto", itemID: "item-1", cmd: inbound.ProcessCommand{Outcome: "done_now", ContextID: "ctx-compu"}, wantErr: inbox.ErrContextNotAllowed},
		{name: "project sin estado", itemID: "item-1", cmd: inbound.ProcessCommand{Outcome: "project", SegmentID: "seg-trabajo"}, wantErr: inbox.ErrProjectStatusRequired},
		{name: "project con estado completado", itemID: "item-1", cmd: inbound.ProcessCommand{Outcome: "project", SegmentID: "seg-trabajo", ProjectStatus: "completed"}, wantErr: inbox.ErrInvalidProjectStatus},
		{name: "project con contexto", itemID: "item-1", cmd: inbound.ProcessCommand{Outcome: "project", SegmentID: "seg-trabajo", ProjectStatus: "active", ContextID: "ctx-compu"}, wantErr: inbox.ErrContextNotAllowed},
		{name: "estado de proyecto en next_action", itemID: "item-1", cmd: inbound.ProcessCommand{Outcome: "next_action", SegmentID: "seg-trabajo", ContextID: "ctx-compu", ProjectStatus: "active"}, wantErr: inbox.ErrProjectStatusNotAllowed},
		{name: "reminder sin fecha", itemID: "item-1", cmd: inbound.ProcessCommand{Outcome: "reminder", SegmentID: "seg-trabajo", ContextID: "ctx-compu"}, wantErr: inbox.ErrReminderRequired},
		{name: "reminder con fecha sin offset", itemID: "item-1", cmd: inbound.ProcessCommand{Outcome: "reminder", SegmentID: "seg-trabajo", ContextID: "ctx-compu", ReminderAt: "2026-12-15T10:30:00"}, wantErr: inbox.ErrInvalidReminder},
		{name: "fecha en un outcome que no la lleva", itemID: "item-1", cmd: inbound.ProcessCommand{Outcome: "discarded", ReminderAt: "2026-12-15T10:30:00-03:00"}, wantErr: inbox.ErrReminderNotAllowed},
		{name: "reminder con aviso fuera de rango", itemID: "item-1", cmd: inbound.ProcessCommand{Outcome: "reminder", SegmentID: "seg-trabajo", ContextID: "ctx-compu", ReminderAt: "2026-12-15T10:30:00-03:00", WarnBeforeHours: &tooMany}, wantErr: inbox.ErrInvalidWarnBeforeHours},
		{name: "ítem de otro usuario responde no encontrado (RN-19)", itemID: "item-ajeno", cmd: inbound.ProcessCommand{Outcome: "done_now"}, wantErr: inbox.ErrNotFound},
		{name: "ítem inexistente", itemID: "nope", cmd: inbound.ProcessCommand{Outcome: "done_now"}, wantErr: inbox.ErrNotFound},
		{name: "ítem ya procesado (409)", itemID: "item-2", cmd: inbound.ProcessCommand{Outcome: "done_now"}, wantErr: inbox.ErrAlreadyProcessed},
		{name: "contexto de otro usuario", itemID: "item-1", cmd: inbound.ProcessCommand{Outcome: "next_action", SegmentID: "seg-trabajo", ContextID: "ctx-ajeno"}, wantErr: inbox.ErrContextNotFound},
		{name: "contexto inexistente", itemID: "item-1", cmd: inbound.ProcessCommand{Outcome: "next_action", SegmentID: "seg-trabajo", ContextID: "nope"}, wantErr: inbox.ErrContextNotFound},
		{name: "segmento de otro usuario (RN-19)", itemID: "item-1", cmd: inbound.ProcessCommand{Outcome: "next_action", SegmentID: "seg-ajeno", ContextID: "ctx-compu"}, wantErr: inbox.ErrSegmentNotFound},
		{name: "segmento inexistente en project", itemID: "item-1", cmd: inbound.ProcessCommand{Outcome: "project", SegmentID: "nope", ProjectStatus: "active"}, wantErr: inbox.ErrSegmentNotFound},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := fixture()
			svc, _ := newService(f)
			_, err := svc.Process(context.Background(), userA, tt.itemID, tt.cmd)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("err = %v, want %v", err, tt.wantErr)
			}
			if len(f.processed) != 0 || len(f.inserted) != 0 {
				t.Fatalf("escribió aunque falló: processed=%d", len(f.processed))
			}
		})
	}
}

// Si otro pedido procesó el ítem entre la lectura y la escritura, el repo lo informa y el caso de uso responde 409.
func TestProcessRaceReturnsAlreadyProcessed(t *testing.T) {
	t.Parallel()
	f := fixture()
	svc, _ := newService(f)
	// El ítem está pendiente al leerlo, pero ya no al escribir.
	f.fail["Process"] = inbox.ErrAlreadyProcessed
	_, err := svc.Process(context.Background(), userA, "item-1", inbound.ProcessCommand{Outcome: "done_now"})
	if !errors.Is(err, inbox.ErrAlreadyProcessed) {
		t.Fatalf("err = %v, want ErrAlreadyProcessed", err)
	}
}

func TestProcessDependencyErrors(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		itemID string
		cmd    inbound.ProcessCommand
		setup  func(f *fakeRepo, ids *fakeIDs)
	}{
		{name: "sembrar falla", itemID: "item-1", cmd: inbound.ProcessCommand{Outcome: "done_now"}, setup: func(f *fakeRepo, _ *fakeIDs) { f.fail["EnsureDefaults"] = errBoom }},
		{name: "buscar ítem falla", itemID: "item-1", cmd: inbound.ProcessCommand{Outcome: "done_now"}, setup: func(f *fakeRepo, _ *fakeIDs) { f.fail["FindItem"] = errBoom }},
		{name: "buscar contexto falla", itemID: "item-1", cmd: inbound.ProcessCommand{Outcome: "next_action", SegmentID: "seg-trabajo", ContextID: "ctx-compu"}, setup: func(f *fakeRepo, _ *fakeIDs) { f.fail["FindContext"] = errBoom }},
		{name: "buscar segmento falla en next_action", itemID: "item-1", cmd: inbound.ProcessCommand{Outcome: "next_action", SegmentID: "seg-trabajo", ContextID: "ctx-compu"}, setup: func(f *fakeRepo, _ *fakeIDs) { f.fail["FindSegment"] = errBoom }},
		{name: "buscar segmento falla en project", itemID: "item-1", cmd: inbound.ProcessCommand{Outcome: "project", SegmentID: "seg-trabajo", ProjectStatus: "active"}, setup: func(f *fakeRepo, _ *fakeIDs) { f.fail["FindSegment"] = errBoom }},
		{name: "generar id falla en next_action", itemID: "item-1", cmd: inbound.ProcessCommand{Outcome: "next_action", SegmentID: "seg-trabajo", ContextID: "ctx-compu"}, setup: func(_ *fakeRepo, ids *fakeIDs) { ids.err = errBoom }},
		{name: "generar id falla en project", itemID: "item-1", cmd: inbound.ProcessCommand{Outcome: "project", SegmentID: "seg-trabajo", ProjectStatus: "active"}, setup: func(_ *fakeRepo, ids *fakeIDs) { ids.err = errBoom }},
		{name: "guardar falla", itemID: "item-1", cmd: inbound.ProcessCommand{Outcome: "done_now"}, setup: func(f *fakeRepo, _ *fakeIDs) { f.fail["Process"] = errBoom }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := fixture()
			svc, ids := newService(f)
			tt.setup(f, ids)
			if _, err := svc.Process(context.Background(), userA, tt.itemID, tt.cmd); !errors.Is(err, errBoom) {
				t.Fatalf("err = %v, want errBoom", err)
			}
		})
	}
}

// fixtureDelegar suma el contexto Delegar del usuario y el de un usuario ajeno (RN-19).
func fixtureDelegar() *fakeRepo {
	f := fixture()
	f.addContext(userA, inbox.Context{ID: "ctx-delegar", Code: inbox.DelegateContextCode, Name: "Delegar", IsSystem: true})
	f.addContext(userB, inbox.Context{ID: "ctx-delegar-ajeno", Code: inbox.DelegateContextCode, Name: "Delegar", IsSystem: true})
	return f
}

// RN-37: la Acción Siguiente en Delegar guarda la persona recortada y la fecha de seguimiento, que es el inicio del día en la zona del usuario (ADR-0014): 03:00 UTC en Buenos Aires.
func TestProcessDelegatesNextAction(t *testing.T) {
	t.Parallel()
	f := fixtureDelegar()
	svc, _ := newService(f)
	to, fu := "  Ana Pérez  ", "2026-12-20"
	if _, err := svc.Process(context.Background(), userA, "item-1", inbound.ProcessCommand{Outcome: "next_action", SegmentID: "seg-trabajo", ContextID: "ctx-delegar", DelegatedTo: &to, FollowUpDate: &fu}); err != nil {
		t.Fatalf("Process: %v", err)
	}
	d := f.nexts[0].Delegation
	if d == nil || d.To != "Ana Pérez" || !d.FollowUp.Equal(time.Date(2026, 12, 20, 3, 0, 0, 0, time.UTC)) {
		t.Fatalf("delegación = %+v", d)
	}
}

// ADR-0014: el día de seguimiento se guarda como inicio del día en la zona del usuario y vuelve a leerse como ese mismo día. Santiago no tiene medianoche el 6/9/2026: el día empieza a la 01:00 (04:00 UTC).
func TestProcessDelegationFollowUpIsStartOfUserDay(t *testing.T) {
	t.Parallel()
	to := "Ana"
	tests := []struct {
		name string
		zone string
		day  string
		want time.Time
	}{
		{name: "Buenos Aires (UTC-3)", zone: "America/Argentina/Buenos_Aires", day: "2026-12-20", want: time.Date(2026, 12, 20, 3, 0, 0, 0, time.UTC)},
		{name: "Kiritimati (UTC+14) empieza el día anterior en UTC", zone: "Pacific/Kiritimati", day: "2026-12-20", want: time.Date(2026, 12, 19, 10, 0, 0, 0, time.UTC)},
		{name: "UTC", zone: "UTC", day: "2026-12-20", want: time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC)},
		{name: "Santiago sin medianoche", zone: "America/Santiago", day: "2026-09-06", want: time.Date(2026, 9, 6, 4, 0, 0, 0, time.UTC)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := fixtureDelegar()
			f.timezones[userA] = tt.zone
			svc, _ := newService(f)
			fu := tt.day
			if _, err := svc.Process(context.Background(), userA, "item-1", inbound.ProcessCommand{Outcome: "next_action", SegmentID: "seg-trabajo", ContextID: "ctx-delegar", DelegatedTo: &to, FollowUpDate: &fu}); err != nil {
				t.Fatalf("Process: %v", err)
			}
			loc, err := time.LoadLocation(tt.zone)
			if err != nil {
				t.Fatal(err)
			}
			d := f.nexts[0].Delegation
			if d == nil || !d.FollowUp.Equal(tt.want) || kanban.LocalDate(d.FollowUp, loc) != tt.day {
				t.Fatalf("FollowUp = %+v, want %s (día local %s)", d, tt.want, tt.day)
			}
		})
	}
}

// ADR-0014 regla 4: la zona del usuario es obligatoria. Lo que no carga, "" y "Local" son error y no se escribe nada.
func TestProcessDelegationZoneErrors(t *testing.T) {
	t.Parallel()
	to, fu := "Ana", "2026-12-20"
	tests := []struct {
		name    string
		setup   func(f *fakeRepo)
		wantErr error // nil: basta con que haya error
	}{
		{name: "leer zona falla", setup: func(f *fakeRepo) { f.fail["UserTimezone"] = errBoom }, wantErr: errBoom},
		{name: "usuario sin zona: ErrNotFound se propaga", setup: func(f *fakeRepo) { delete(f.timezones, userA) }, wantErr: inbox.ErrNotFound},
		{name: "zona inválida", setup: func(f *fakeRepo) { f.timezones[userA] = "Mars/Olympus" }},
		{name: "zona vacía no es UTC", setup: func(f *fakeRepo) { f.timezones[userA] = "" }},
		{name: "zona Local no es el reloj del servidor", setup: func(f *fakeRepo) { f.timezones[userA] = "Local" }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := fixtureDelegar()
			tt.setup(f)
			svc, _ := newService(f)
			_, err := svc.Process(context.Background(), userA, "item-1", inbound.ProcessCommand{Outcome: "next_action", SegmentID: "seg-trabajo", ContextID: "ctx-delegar", DelegatedTo: &to, FollowUpDate: &fu})
			if err == nil || (tt.wantErr != nil && !errors.Is(err, tt.wantErr)) {
				t.Fatalf("err = %v, want %v", err, tt.wantErr)
			}
			if len(f.processed) != 0 || len(f.nexts) != 0 {
				t.Fatalf("escribió aunque falló: processed=%d nexts=%d", len(f.processed), len(f.nexts))
			}
		})
	}
}

// ADR-0014: el 31/12/9999 se ubica en Buenos Aires a las 03:00 UTC. Su ventana llega al año 10000, que no ordena igual como texto.
func TestProcessDelegationFollowUpStartOfDay9999(t *testing.T) {
	t.Parallel()
	f := fixtureDelegar()
	svc, _ := newService(f)
	to, fu := "Ana", "9999-12-31"
	if _, err := svc.Process(context.Background(), userA, "item-1", inbound.ProcessCommand{Outcome: "next_action", SegmentID: "seg-trabajo", ContextID: "ctx-delegar", DelegatedTo: &to, FollowUpDate: &fu}); err != nil {
		t.Fatalf("Process: %v", err)
	}
	want := time.Date(9999, 12, 31, 3, 0, 0, 0, time.UTC)
	if d := f.nexts[0].Delegation; d == nil || !d.FollowUp.Equal(want) {
		t.Fatalf("FollowUp = %+v, want %s", d, want)
	}
}

// ADR-0014 regla 3: si la zona del usuario salteó el día de seguimiento entero (Pacific/Apia, 30/12/2011), no hay inicio del día: error y no se escribe nada.
func TestProcessDelegationFollowUpDaySkippedByZone(t *testing.T) {
	t.Parallel()
	f := fixtureDelegar()
	f.timezones[userA] = "Pacific/Apia"
	svc, _ := newService(f)
	to, fu := "Ana", "2011-12-30"
	if _, err := svc.Process(context.Background(), userA, "item-1", inbound.ProcessCommand{Outcome: "next_action", SegmentID: "seg-trabajo", ContextID: "ctx-delegar", DelegatedTo: &to, FollowUpDate: &fu}); err == nil {
		t.Fatal("Process sin error")
	}
	if len(f.processed) != 0 || len(f.nexts) != 0 {
		t.Fatalf("escribió aunque falló: processed=%d nexts=%d", len(f.processed), len(f.nexts))
	}
}

// RN-37: Delegar exige persona y fecha; fuera de Delegar la acción no lleva campos y un recordatorio no se delega. Un contexto ajeno responde 404 antes que la validación (RN-19).
func TestProcessDelegationRejections(t *testing.T) {
	t.Parallel()
	to, fu, bad := "Ana", "2026-12-20", "20/12/2026"
	long := strings.Repeat("a", 201)
	tests := []struct {
		name    string
		cmd     inbound.ProcessCommand
		wantErr error
	}{
		{name: "Delegar sin campos", cmd: inbound.ProcessCommand{Outcome: "next_action", SegmentID: "seg-trabajo", ContextID: "ctx-delegar"}, wantErr: inbox.ErrDelegatedToRequired},
		{name: "Delegar sin fecha", cmd: inbound.ProcessCommand{Outcome: "next_action", SegmentID: "seg-trabajo", ContextID: "ctx-delegar", DelegatedTo: &to}, wantErr: inbox.ErrFollowUpDateRequired},
		{name: "Delegar con persona de 201 caracteres", cmd: inbound.ProcessCommand{Outcome: "next_action", SegmentID: "seg-trabajo", ContextID: "ctx-delegar", DelegatedTo: &long, FollowUpDate: &fu}, wantErr: inbox.ErrInvalidDelegatedTo},
		{name: "Delegar con fecha en otro formato", cmd: inbound.ProcessCommand{Outcome: "next_action", SegmentID: "seg-trabajo", ContextID: "ctx-delegar", DelegatedTo: &to, FollowUpDate: &bad}, wantErr: inbox.ErrInvalidFollowUpDate},
		{name: "contexto Compu con persona y fecha", cmd: inbound.ProcessCommand{Outcome: "next_action", SegmentID: "seg-trabajo", ContextID: "ctx-compu", DelegatedTo: &to, FollowUpDate: &fu}, wantErr: inbox.ErrDelegationNotAllowed},
		{name: "recordatorio en Delegar con persona y fecha", cmd: inbound.ProcessCommand{Outcome: "reminder", SegmentID: "seg-trabajo", ContextID: "ctx-delegar", ReminderAt: "2026-12-15T10:30:00-03:00", DelegatedTo: &to, FollowUpDate: &fu}, wantErr: inbox.ErrReminderNotDelegable},
		{name: "recordatorio en Delegar sin campos", cmd: inbound.ProcessCommand{Outcome: "reminder", SegmentID: "seg-trabajo", ContextID: "ctx-delegar", ReminderAt: "2026-12-15T10:30:00-03:00"}, wantErr: inbox.ErrReminderNotDelegable},
		{name: "done_now con persona", cmd: inbound.ProcessCommand{Outcome: "done_now", DelegatedTo: &to, FollowUpDate: &fu}, wantErr: inbox.ErrDelegationNotAllowed},
		{name: "project con fecha", cmd: inbound.ProcessCommand{Outcome: "project", SegmentID: "seg-trabajo", ProjectStatus: "active", FollowUpDate: &fu}, wantErr: inbox.ErrDelegationNotAllowed},
		{name: "contexto Delegar ajeno responde no encontrado antes que la validación (RN-19)", cmd: inbound.ProcessCommand{Outcome: "next_action", SegmentID: "seg-trabajo", ContextID: "ctx-delegar-ajeno"}, wantErr: inbox.ErrContextNotFound},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := fixtureDelegar()
			svc, _ := newService(f)
			_, err := svc.Process(context.Background(), userA, "item-1", tt.cmd)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("err = %v, want %v", err, tt.wantErr)
			}
			if len(f.processed) != 0 || len(f.inserted) != 0 || len(f.nexts) != 0 {
				t.Fatalf("escribió aunque falló: processed=%d nexts=%d", len(f.processed), len(f.nexts))
			}
		})
	}
}

// RN-19 y RN-37: lo ajeno o inexistente responde 404 antes que la validación de Delegar; la validación responde 422 antes que el 409 de ya procesado; los campos de Delegar con otro outcome responden 422 después de buscar el ítem.
func TestProcessChecksDelegationAfterFindingItem(t *testing.T) {
	t.Parallel()
	to, fu := "Ana", "2026-12-20"
	long := strings.Repeat("a", 201)
	tests := []struct {
		name    string
		itemID  string
		cmd     inbound.ProcessCommand
		wantErr error
	}{
		{name: "done_now con persona y fecha en ítem ajeno responde no encontrado (RN-19)", itemID: "item-ajeno", cmd: inbound.ProcessCommand{Outcome: "done_now", DelegatedTo: &to, FollowUpDate: &fu}, wantErr: inbox.ErrNotFound},
		{name: "Delegar con persona de 201 caracteres en ítem ajeno responde no encontrado (RN-19)", itemID: "item-ajeno", cmd: inbound.ProcessCommand{Outcome: "next_action", SegmentID: "seg-trabajo", ContextID: "ctx-delegar", DelegatedTo: &long, FollowUpDate: &fu}, wantErr: inbox.ErrNotFound},
		{name: "segmento ajeno en Delegar sin persona responde no encontrado (RN-19)", itemID: "item-1", cmd: inbound.ProcessCommand{Outcome: "next_action", SegmentID: "seg-ajeno", ContextID: "ctx-delegar", FollowUpDate: &fu}, wantErr: inbox.ErrSegmentNotFound},
		{name: "segmento ajeno en Delegar con persona de 201 caracteres responde no encontrado (RN-19)", itemID: "item-1", cmd: inbound.ProcessCommand{Outcome: "next_action", SegmentID: "seg-ajeno", ContextID: "ctx-delegar", DelegatedTo: &long, FollowUpDate: &fu}, wantErr: inbox.ErrSegmentNotFound},
		{name: "contexto Delegar ajeno con persona de 201 caracteres responde no encontrado (RN-19)", itemID: "item-1", cmd: inbound.ProcessCommand{Outcome: "next_action", SegmentID: "seg-trabajo", ContextID: "ctx-delegar-ajeno", DelegatedTo: &long, FollowUpDate: &fu}, wantErr: inbox.ErrContextNotFound},
		{name: "contexto Delegar ajeno sin persona responde no encontrado (RN-19)", itemID: "item-1", cmd: inbound.ProcessCommand{Outcome: "next_action", SegmentID: "seg-trabajo", ContextID: "ctx-delegar-ajeno", FollowUpDate: &fu}, wantErr: inbox.ErrContextNotFound},
		{name: "done_now con persona y fecha en ítem procesado responde 422 antes que 409", itemID: "item-2", cmd: inbound.ProcessCommand{Outcome: "done_now", DelegatedTo: &to, FollowUpDate: &fu}, wantErr: inbox.ErrDelegationNotAllowed},
		{name: "project con fecha en ítem procesado responde 422 antes que 409", itemID: "item-2", cmd: inbound.ProcessCommand{Outcome: "project", SegmentID: "seg-trabajo", ProjectStatus: "active", FollowUpDate: &fu}, wantErr: inbox.ErrDelegationNotAllowed},
		{name: "Delegar sin fecha en ítem procesado responde 422 antes que 409", itemID: "item-2", cmd: inbound.ProcessCommand{Outcome: "next_action", SegmentID: "seg-trabajo", ContextID: "ctx-delegar", DelegatedTo: &to}, wantErr: inbox.ErrFollowUpDateRequired},
		{name: "Delegar sin persona en ítem procesado responde 422 antes que 409", itemID: "item-2", cmd: inbound.ProcessCommand{Outcome: "next_action", SegmentID: "seg-trabajo", ContextID: "ctx-delegar", FollowUpDate: &fu}, wantErr: inbox.ErrDelegatedToRequired},
		{name: "Delegar válido en ítem procesado responde 409", itemID: "item-2", cmd: inbound.ProcessCommand{Outcome: "next_action", SegmentID: "seg-trabajo", ContextID: "ctx-delegar", DelegatedTo: &to, FollowUpDate: &fu}, wantErr: inbox.ErrAlreadyProcessed},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := fixtureDelegar()
			svc, _ := newService(f)
			if _, err := svc.Process(context.Background(), userA, tt.itemID, tt.cmd); !errors.Is(err, tt.wantErr) {
				t.Fatalf("err = %v, want %v", err, tt.wantErr)
			}
			if len(f.processed) != 0 || len(f.inserted) != 0 || len(f.nexts) != 0 {
				t.Fatalf("escribió aunque falló: processed=%d nexts=%d", len(f.processed), len(f.nexts))
			}
		})
	}
}

func TestContexts(t *testing.T) {
	t.Parallel()
	f := fixture()
	svc, _ := newService(f)

	cs, err := svc.Contexts(context.Background(), userA)
	if err != nil || len(cs) != 1 || cs[0].ID != "ctx-compu" {
		t.Fatalf("Contexts = %+v, %v", cs, err)
	}
	if f.seeded != 1 {
		t.Fatalf("seeded = %d, want 1 (una vez por lectura)", f.seeded)
	}
}

func TestContextsErrors(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		op   string
		call func(svc *Service) error
	}{
		{name: "contextos: sembrar", op: "EnsureDefaults", call: func(s *Service) error { _, err := s.Contexts(context.Background(), userA); return err }},
		{name: "contextos: listar", op: "ListContexts", call: func(s *Service) error { _, err := s.Contexts(context.Background(), userA); return err }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := fixture()
			f.fail[tt.op] = errBoom
			svc, _ := newService(f)
			if err := tt.call(svc); !errors.Is(err, errBoom) {
				t.Fatalf("err = %v, want errBoom", err)
			}
		})
	}
}

// RN-01: reading y note arman la referencia con el título del ítem y el enlace opcional.
func TestProcessCreatesSavedItem(t *testing.T) {
	t.Parallel()
	for _, outcome := range []string{"reading", "note"} {
		for _, link := range []string{"", "https://example.com/a"} {
			f := fixture()
			svc, _ := newService(f)
			got, err := svc.Process(context.Background(), userA, "item-1", inbound.ProcessCommand{Outcome: outcome, URL: link})
			if err != nil || string(got.Outcome) != outcome {
				t.Fatalf("%s: %+v, %v", outcome, got, err)
			}
			s := f.saved[0]
			if s == nil || s.Title != "Llamar al banco" || s.URL != link || f.nexts[0] != nil || f.projs[0] != nil {
				t.Fatalf("%s: saved = %+v, nexts = %+v, projs = %+v", outcome, s, f.nexts, f.projs)
			}
		}
	}
}
