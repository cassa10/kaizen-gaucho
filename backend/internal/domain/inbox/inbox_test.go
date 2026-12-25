package inbox

import (
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"
)

var testNow = time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)

func TestNormalizeTitle(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		in      string
		want    string
		wantErr error
	}{
		{name: "recorta espacios", in: "  Pagar la luz  ", want: "Pagar la luz"},
		{name: "vacío", in: "", wantErr: ErrInvalidTitle},
		{name: "solo espacios", in: " \t ", wantErr: ErrInvalidTitle},
		{name: "solo saltos de línea", in: "\n\r\n", wantErr: ErrInvalidTitle},
		{name: "NUL solo", in: "\x00", wantErr: ErrInvalidTitle},
		{name: "NUL en el medio", in: "Pagar\x00la luz", wantErr: ErrInvalidTitle},
		{name: "200 puntos de código se aceptan", in: strings.Repeat("ñ", 200), want: strings.Repeat("ñ", 200)},
		{name: "201 puntos de código se rechazan", in: strings.Repeat("ñ", 201), wantErr: ErrInvalidTitle},
		{name: "los espacios cuentan para el largo", in: " " + strings.Repeat("a", 200) + " ", wantErr: ErrInvalidTitle},
		{name: "espacios que no pasan de 200 se aceptan", in: " " + strings.Repeat("a", 198) + " ", want: strings.Repeat("a", 198)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := NormalizeTitle(tt.in)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("err = %v, want %v", err, tt.wantErr)
			}
			if got != tt.want {
				t.Fatalf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestParseOutcome(t *testing.T) {
	t.Parallel()
	tests := []struct {
		in      string
		want    Outcome
		wantErr error
	}{
		{in: "done_now", want: OutcomeDoneNow},
		{in: "next_action", want: OutcomeNextAction},
		{in: "project", want: OutcomeProject},
		{in: "reminder", want: OutcomeReminder},
		{in: "discarded", want: OutcomeDiscarded},
		// RN-01.a: los destinos de V1 existen en el modelo pero en MVP se rechazan.
		{in: "reading", want: OutcomeReading},
		{in: "note", want: OutcomeNote},
		{in: "resource", wantErr: ErrInvalidOutcome},
		{in: "", wantErr: ErrInvalidOutcome},
		{in: "otro", wantErr: ErrInvalidOutcome},
	}
	for _, tt := range tests {
		t.Run(tt.in, func(t *testing.T) {
			t.Parallel()
			got, err := ParseOutcome(tt.in)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("err = %v, want %v", err, tt.wantErr)
			}
			if got != tt.want {
				t.Fatalf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestParseProjectStatus(t *testing.T) {
	t.Parallel()
	tests := []struct {
		in      string
		want    ProjectStatus
		wantErr error
	}{
		{in: "active", want: ProjectActive},
		{in: "future", want: ProjectFuture},
		// Un proyecto nace activo o futuro: completed y archived no entran por el Inbox.
		{in: "completed", wantErr: ErrInvalidProjectStatus},
		{in: "archived", wantErr: ErrInvalidProjectStatus},
		{in: "paused", wantErr: ErrInvalidProjectStatus},
		{in: "", wantErr: ErrInvalidProjectStatus},
	}
	for _, tt := range tests {
		t.Run(tt.in, func(t *testing.T) {
			t.Parallel()
			got, err := ParseProjectStatus(tt.in)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("err = %v, want %v", err, tt.wantErr)
			}
			if got != tt.want {
				t.Fatalf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestNewDecisionFieldsByOutcome(t *testing.T) {
	t.Parallel()
	const segID, ctxID, status, reminder = "seg-1", "ctx-1", "active", "2026-12-15T10:00:00-03:00"
	tests := []struct {
		name          string
		outcome       string
		segmentID     string
		contextID     string
		projectStatus string
		reminderAt    string
		warn          *int
		wantErr       error
	}{
		// done_now y discarded no admiten campos.
		{name: "done_now sin campos", outcome: "done_now"},
		{name: "done_now con segmento", outcome: "done_now", segmentID: segID, wantErr: ErrSegmentNotAllowed},
		{name: "done_now con contexto", outcome: "done_now", contextID: ctxID, wantErr: ErrContextNotAllowed},
		{name: "done_now con estado de proyecto", outcome: "done_now", projectStatus: status, wantErr: ErrProjectStatusNotAllowed},
		{name: "done_now con recordatorio", outcome: "done_now", reminderAt: reminder, wantErr: ErrReminderNotAllowed},
		{name: "discarded sin campos", outcome: "discarded"},
		{name: "discarded con segmento", outcome: "discarded", segmentID: segID, wantErr: ErrSegmentNotAllowed},
		{name: "discarded con contexto", outcome: "discarded", contextID: ctxID, wantErr: ErrContextNotAllowed},
		// next_action exige segmento y contexto y no admite estado de proyecto ni recordatorio.
		{name: "next_action completo", outcome: "next_action", segmentID: segID, contextID: ctxID},
		{name: "next_action sin segmento", outcome: "next_action", contextID: ctxID, wantErr: ErrSegmentRequired},
		{name: "next_action sin contexto", outcome: "next_action", segmentID: segID, wantErr: ErrContextRequired},
		{name: "next_action con estado de proyecto", outcome: "next_action", segmentID: segID, contextID: ctxID, projectStatus: status, wantErr: ErrProjectStatusNotAllowed},
		{name: "next_action con recordatorio", outcome: "next_action", segmentID: segID, contextID: ctxID, reminderAt: reminder, wantErr: ErrReminderNotAllowed},
		// project exige segmento y estado de proyecto; no admite contexto ni recordatorio.
		{name: "project con estado activo", outcome: "project", segmentID: segID, projectStatus: status},
		{name: "project con estado futuro", outcome: "project", segmentID: segID, projectStatus: "future"},
		{name: "project sin segmento", outcome: "project", projectStatus: status, wantErr: ErrSegmentRequired},
		{name: "project sin estado", outcome: "project", segmentID: segID, wantErr: ErrProjectStatusRequired},
		{name: "project con estado inválido", outcome: "project", segmentID: segID, projectStatus: "completed", wantErr: ErrInvalidProjectStatus},
		{name: "project con contexto", outcome: "project", segmentID: segID, contextID: ctxID, projectStatus: status, wantErr: ErrContextNotAllowed},
		{name: "project con recordatorio", outcome: "project", segmentID: segID, projectStatus: status, reminderAt: reminder, wantErr: ErrReminderNotAllowed},
		// reminder exige segmento, contexto y fecha y hora; no admite estado de proyecto.
		{name: "reminder completo", outcome: "reminder", segmentID: segID, contextID: ctxID, reminderAt: reminder},
		{name: "reminder sin segmento", outcome: "reminder", contextID: ctxID, reminderAt: reminder, wantErr: ErrSegmentRequired},
		{name: "reminder sin fecha", outcome: "reminder", segmentID: segID, contextID: ctxID, wantErr: ErrReminderRequired},
		{name: "reminder sin contexto", outcome: "reminder", segmentID: segID, reminderAt: reminder, wantErr: ErrContextRequired},
		{name: "reminder con estado de proyecto", outcome: "reminder", segmentID: segID, contextID: ctxID, projectStatus: status, reminderAt: reminder, wantErr: ErrProjectStatusNotAllowed},
		{name: "reminder solo con fecha (sin offset)", outcome: "reminder", segmentID: segID, contextID: ctxID, reminderAt: "2026-12-15T10:00:00", wantErr: ErrInvalidReminder},
		{name: "reminder con fecha sin hora", outcome: "reminder", segmentID: segID, contextID: ctxID, reminderAt: "2026-12-15", wantErr: ErrInvalidReminder},
		{name: "reminder con formato argentino", outcome: "reminder", segmentID: segID, contextID: ctxID, reminderAt: "15/12/2026 10:00", wantErr: ErrInvalidReminder},
		// Las horas de aviso son opcionales y solo en reminder; van de 0 a 720.
		{name: "reminder con aviso 0", outcome: "reminder", segmentID: segID, contextID: ctxID, reminderAt: reminder, warn: intPtr(0)},
		{name: "reminder con aviso 720", outcome: "reminder", segmentID: segID, contextID: ctxID, reminderAt: reminder, warn: intPtr(720)},
		{name: "reminder con aviso negativo", outcome: "reminder", segmentID: segID, contextID: ctxID, reminderAt: reminder, warn: intPtr(-1), wantErr: ErrInvalidWarnBeforeHours},
		{name: "reminder con aviso 721", outcome: "reminder", segmentID: segID, contextID: ctxID, reminderAt: reminder, warn: intPtr(721), wantErr: ErrInvalidWarnBeforeHours},
		{name: "done_now con aviso", outcome: "done_now", warn: intPtr(24), wantErr: ErrWarnBeforeHoursNotAllowed},
		{name: "next_action con aviso", outcome: "next_action", segmentID: segID, contextID: ctxID, warn: intPtr(24), wantErr: ErrWarnBeforeHoursNotAllowed},
		{name: "project con aviso", outcome: "project", segmentID: segID, projectStatus: status, warn: intPtr(24), wantErr: ErrWarnBeforeHoursNotAllowed},
		// RN-36: un recordatorio en el pasado se acepta y nace vencido.
		{name: "reminder en el pasado", outcome: "reminder", segmentID: segID, contextID: ctxID, reminderAt: "2020-01-01T10:00:00-03:00"},
		{name: "resource no es un destino", outcome: "resource", wantErr: ErrInvalidOutcome},
		{name: "reading sin campos", outcome: "reading"},
		{name: "note sin campos", outcome: "note"},
		{name: "reading con segmento", outcome: "reading", segmentID: segID, wantErr: ErrSegmentNotAllowed},
		{name: "note con contexto", outcome: "note", contextID: ctxID, wantErr: ErrContextNotAllowed},
		{name: "reading con estado de proyecto", outcome: "reading", projectStatus: status, wantErr: ErrProjectStatusNotAllowed},
		{name: "note con recordatorio", outcome: "note", reminderAt: reminder, wantErr: ErrReminderNotAllowed},
		{name: "reading con aviso", outcome: "reading", warn: intPtr(24), wantErr: ErrWarnBeforeHoursNotAllowed},
		{name: "outcome inválido", outcome: "otro", wantErr: ErrInvalidOutcome},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			d, err := NewDecision(tt.outcome, tt.segmentID, tt.contextID, tt.projectStatus, tt.reminderAt, tt.warn, "")
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("err = %v, want %v", err, tt.wantErr)
			}
			if err == nil && string(d.Outcome) != tt.outcome {
				t.Fatalf("outcome = %q, want %q", d.Outcome, tt.outcome)
			}
		})
	}
}

func TestNewDecisionValues(t *testing.T) {
	t.Parallel()
	d, err := NewDecision("reminder", "seg-1", "ctx-1", "", "2026-12-15T10:30:00-03:00", nil, "")
	if err != nil {
		t.Fatalf("NewDecision: %v", err)
	}
	if d.SegmentID != "seg-1" || d.ContextID != "ctx-1" || d.WarnBeforeHours != DefaultWarnBeforeHours {
		t.Fatalf("reminder = %+v; want aviso por defecto %d", d, DefaultWarnBeforeHours)
	}
	want := time.Date(2026, 12, 15, 13, 30, 0, 0, time.UTC)
	if !d.ReminderAt.Equal(want) {
		t.Fatalf("ReminderAt = %v, want %v (mismo instante en UTC)", d.ReminderAt, want)
	}

	// Aviso 0 explícito no es omitido: queda 0, no 24.
	z, err := NewDecision("reminder", "seg-1", "ctx-1", "", "2026-12-15T10:30:00-03:00", intPtr(0), "")
	if err != nil || z.WarnBeforeHours != 0 {
		t.Fatalf("reminder con aviso 0 = %+v, %v; want aviso 0", z, err)
	}

	p, err := NewDecision("project", "seg-1", "", "future", "", nil, "")
	if err != nil {
		t.Fatalf("NewDecision project: %v", err)
	}
	if p.ProjectStatus != ProjectFuture || p.ContextID != "" || p.WarnBeforeHours != 0 {
		t.Fatalf("project = %+v", p)
	}
}

func TestItemProcess(t *testing.T) {
	t.Parallel()
	pending := Item{ID: "item-1", UserID: "user-1", Title: "Llamar al banco", Status: StatusPending}

	d, err := NewDecision("done_now", "", "", "", "", nil, "")
	if err != nil {
		t.Fatalf("NewDecision: %v", err)
	}
	got, err := pending.Process(d, testNow)
	if err != nil {
		t.Fatalf("Process pendiente: %v", err)
	}
	if got.Status != StatusProcessed || got.Outcome != OutcomeDoneNow {
		t.Fatalf("estado = %q, outcome = %q; want processed y done_now", got.Status, got.Outcome)
	}
	if got.ProcessedAt == nil || !got.ProcessedAt.Equal(testNow) {
		t.Fatalf("ProcessedAt = %v, want %v", got.ProcessedAt, testNow)
	}
	// El ítem original no cambia: Process devuelve el nuevo estado.
	if pending.Status != StatusPending {
		t.Fatalf("el ítem original cambió: %q", pending.Status)
	}

	if _, err := got.Process(d, testNow); !errors.Is(err, ErrAlreadyProcessed) {
		t.Fatalf("Process procesado: err = %v, want ErrAlreadyProcessed", err)
	}
}

func TestCreatesNextActionAndProject(t *testing.T) {
	t.Parallel()
	tests := []struct {
		outcome     Outcome
		wantNext    bool
		wantProject bool
	}{
		{outcome: OutcomeDoneNow},
		{outcome: OutcomeDiscarded},
		{outcome: OutcomeNextAction, wantNext: true},
		{outcome: OutcomeReminder, wantNext: true},
		{outcome: OutcomeProject, wantProject: true},
	}
	for _, tt := range tests {
		t.Run(string(tt.outcome), func(t *testing.T) {
			t.Parallel()
			d := Decision{Outcome: tt.outcome}
			if got := d.CreatesNextAction(); got != tt.wantNext {
				t.Fatalf("CreatesNextAction = %v, want %v", got, tt.wantNext)
			}
			if got := d.CreatesProject(); got != tt.wantProject {
				t.Fatalf("CreatesProject = %v, want %v", got, tt.wantProject)
			}
		})
	}
}

func TestDecisionNextAction(t *testing.T) {
	t.Parallel()
	item := Item{ID: "item-1", UserID: "user-1", Title: "Revisar contrato"}
	seg := Segment{ID: "seg-trabajo", Name: "Trabajo", SortOrder: 1}
	ctx := Context{ID: "ctx-compu", Code: "computer", Name: "Compu"}
	at := time.Date(2026, 12, 15, 13, 30, 0, 0, time.UTC)

	t.Run("next_action sin recordatorio", func(t *testing.T) {
		t.Parallel()
		d := Decision{Outcome: OutcomeNextAction, ContextID: ctx.ID}
		na := d.NextAction("na-1", item, seg, ctx)
		if na.ID != "na-1" || na.UserID != "user-1" || na.Title != item.Title || na.ContextID != ctx.ID || na.SegmentID != seg.ID {
			t.Fatalf("next action = %+v", na)
		}
		if na.IsReminder || na.ReminderAt != nil || na.WarnBeforeHours != DefaultWarnBeforeHours {
			t.Fatalf("next_action no es recordatorio y lleva el aviso por defecto: %+v", na)
		}
	})

	t.Run("reminder marca is_reminder y el instante", func(t *testing.T) {
		t.Parallel()
		d := Decision{Outcome: OutcomeReminder, ContextID: ctx.ID, ReminderAt: at, WarnBeforeHours: 48}
		na := d.NextAction("na-3", item, seg, ctx)
		if !na.IsReminder || na.ReminderAt == nil || !na.ReminderAt.Equal(at) || na.WarnBeforeHours != 48 {
			t.Fatalf("reminder = %+v", na)
		}
	})
}

func TestDecisionProject(t *testing.T) {
	t.Parallel()
	item := Item{ID: "item-1", UserID: "user-1", Title: "Migrar la base"}
	seg := Segment{ID: "seg-trabajo", Name: "Trabajo", SortOrder: 1}
	d := Decision{Outcome: OutcomeProject, ProjectStatus: ProjectFuture}

	got := d.Project("proj-1", item, seg)
	want := Project{ID: "proj-1", UserID: "user-1", SegmentID: "seg-trabajo", Title: "Migrar la base", Status: ProjectFuture}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Project = %+v, want %+v", got, want)
	}
}

// Las semillas son el glosario: siete contextos con código estable y dos segmentos.
func TestDefaultSeeds(t *testing.T) {
	t.Parallel()
	if len(DefaultContexts) != 7 {
		t.Fatalf("contextos predefinidos = %d, want 7", len(DefaultContexts))
	}
	if len(DefaultSegments) != 2 {
		t.Fatalf("segmentos = %d, want 2", len(DefaultSegments))
	}
}

func intPtr(n int) *int { return &n }

func TestNewDecisionURL(t *testing.T) {
	t.Parallel()
	for _, outcome := range []string{"reading", "note"} {
		d, err := NewDecision(outcome, "", "", "", "", nil, " https://example.com ")
		if err != nil || d.URL != "https://example.com" || !d.CreatesSavedItem() {
			t.Fatalf("%s con enlace = %+v, %v", outcome, d, err)
		}
	}
	if _, err := NewDecision("done_now", "", "", "", "", nil, "https://example.com"); !errors.Is(err, ErrURLNotAllowed) {
		t.Fatalf("done_now con enlace: err = %v", err)
	}
	if d, err := NewDecision("done_now", "", "", "", "", nil, "  "); err != nil || d.URL != "" || d.CreatesSavedItem() {
		t.Fatalf("done_now con enlace en blanco = %+v, %v", d, err)
	}
}
