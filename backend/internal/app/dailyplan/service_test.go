package dailyplan

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/dailyplan"
	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/inbox"
	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/kanban"
	"github.com/cassa10/kaizen-gaucho/backend/internal/platform/clock"
	"github.com/cassa10/kaizen-gaucho/backend/internal/ports/inbound"
)

// Una fecha sin plan guardado devuelve el plan vacío: sin Roca, secundarias [] y ritual en falso.
func TestGetWithoutSavedPlanReturnsEmptyPlan(t *testing.T) {
	t.Parallel()
	svc, _ := newService(fixture())
	view, err := svc.Get(context.Background(), userA, "2026-12-20")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if view.Date != "2026-12-20" || view.Rock != nil || view.Secondary == nil || len(view.Secondary) != 0 || view.Ritual != (dailyplan.Ritual{}) {
		t.Fatalf("Get = %+v, want plan vacío del 2026-12-20", view)
	}
}

// Get trae cada acción con título, estado y vencimiento respecto de hoy (ADR-0011). La Roca hecha se ve hecha y no vencida.
func TestGetEnrichesSavedPlan(t *testing.T) {
	t.Parallel()
	f := fixture()
	f.putPlan(userA, dailyplan.Plan{
		Date:         "2026-12-09",
		RockID:       ptr("act-hecha"),
		SecondaryIDs: []string{"act-vencida", "act-hoy"},
		Ritual:       dailyplan.Ritual{Calendar: true, FreeTime: true},
	})
	svc, _ := newService(f)
	view, err := svc.Get(context.Background(), userA, "2026-12-09")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	wantRock := dailyplan.Item{ID: "act-hecha", Title: "Hecha", Done: true, DueStatus: kanban.DueNone}
	wantSecondary := []dailyplan.Item{
		{ID: "act-vencida", Title: "Vencida", DueStatus: kanban.DueOverdue},
		{ID: "act-hoy", Title: "De hoy", DueStatus: kanban.DueNone},
	}
	if view.Rock == nil || *view.Rock != wantRock || !slices.Equal(view.Secondary, wantSecondary) || view.Ritual != (dailyplan.Ritual{Calendar: true, FreeTime: true}) {
		t.Fatalf("Get = %+v (Rock %+v), want Roca %+v, secundarias %+v y ritual calendar+free_time", view, view.Rock, wantRock, wantSecondary)
	}
}

// El vencimiento se mide contra hoy del usuario, no contra la fecha del plan ni contra UTC: a las 02:00 UTC del 9 todavía es el 8 en Buenos Aires, así que act-hoy (del 8) no vence. Con el plan del 10 la fecha del plan y hoy difieren: medir contra el plan o contra UTC la daría vencida.
func TestGetDueStatusUsesUserToday(t *testing.T) {
	t.Parallel()
	for _, planDate := range []string{"2026-12-08", "2026-12-10"} {
		t.Run(planDate, func(t *testing.T) {
			t.Parallel()
			f := fixture()
			f.putPlan(userA, dailyplan.Plan{Date: planDate, SecondaryIDs: []string{"act-hoy"}})
			svc := NewService(f, &fakeIDs{}, clock.Fake{T: time.Date(2026, 12, 9, 2, 0, 0, 0, time.UTC)})
			view, err := svc.Get(context.Background(), userA, planDate)
			if err != nil {
				t.Fatalf("Get: %v", err)
			}
			if len(view.Secondary) != 1 || view.Secondary[0].DueStatus != kanban.DueNone {
				t.Fatalf("secundarias = %+v, want act-hoy sin vencer", view.Secondary)
			}
		})
	}
}

// El plan de otro usuario no se ve: la base filtra por usuario (RN-19).
func TestGetDoesNotShowOtherUsersPlan(t *testing.T) {
	t.Parallel()
	f := fixture()
	f.timezones[userB] = "UTC"
	f.putPlan(userB, dailyplan.Plan{Date: "2026-12-08", RockID: ptr("act-ajena")})
	svc, _ := newService(f)
	view, err := svc.Get(context.Background(), userA, "2026-12-08")
	if err != nil || view.Rock != nil {
		t.Fatalf("Get = %+v, %v; want plan vacío", view, err)
	}
}

// Una fecha mal escrita responde ErrInvalidDate sin tocar el repo.
func TestGetRejectsInvalidDate(t *testing.T) {
	t.Parallel()
	f := fixture()
	f.fail["UserTimezone"] = errBoom // si llegara al repo, el error sería otro
	svc, _ := newService(f)
	if _, err := svc.Get(context.Background(), userA, "mañana"); !errors.Is(err, dailyplan.ErrInvalidDate) {
		t.Fatalf("err = %v, want ErrInvalidDate", err)
	}
}

// Un error al leer, o una zona que no carga, sube. "" y "Local" no son IANA: no pasan a UTC ni al reloj del servidor.
func TestGetErrors(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		setup   func(f *fakeRepo)
		wantErr error // nil: basta con que haya error
	}{
		{name: "leer zona falla", setup: func(f *fakeRepo) { f.fail["UserTimezone"] = errBoom }, wantErr: errBoom},
		{name: "usuario sin zona: ErrNotFound se propaga", setup: func(f *fakeRepo) { delete(f.timezones, userA) }, wantErr: kanban.ErrNotFound},
		{name: "leer plan falla", setup: func(f *fakeRepo) { f.fail["GetPlan"] = errBoom }, wantErr: errBoom},
		{name: "leer acciones falla", setup: func(f *fakeRepo) { f.fail["PlanActions"] = errBoom }, wantErr: errBoom},
		{name: "zona inválida", setup: func(f *fakeRepo) { f.timezones[userA] = "Mars/Olympus" }},
		{name: "zona vacía no es UTC", setup: func(f *fakeRepo) { f.timezones[userA] = "" }},
		{name: "zona Local no es el reloj del servidor", setup: func(f *fakeRepo) { f.timezones[userA] = "Local" }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := fixture()
			tt.setup(f)
			svc, _ := newService(f)
			_, err := svc.Get(context.Background(), userA, "2026-12-08")
			if err == nil || (tt.wantErr != nil && !errors.Is(err, tt.wantErr)) {
				t.Fatalf("err = %v, want %v", err, tt.wantErr)
			}
		})
	}
}

// Put guarda el plan completo con un id nuevo y devuelve la vista con las acciones enriquecidas.
func TestPutSavesPlanAndReturnsView(t *testing.T) {
	t.Parallel()
	f := fixture()
	svc, _ := newService(f)
	ritual := dailyplan.Ritual{Calendar: true, Inbox: true, NextActions: true}
	view, err := svc.Put(context.Background(), userA, "2026-12-09", inbound.DailyPlanInput{
		RockID:       ptr("act-hoy"),
		SecondaryIDs: []string{"act-vencida", "act-libre"},
		Ritual:       ritual,
	})
	if err != nil {
		t.Fatalf("Put: %v", err)
	}
	want := savedCall{userID: userA, plan: dailyplan.Plan{ID: "new-1", Date: "2026-12-09", RockID: ptr("act-hoy"), SecondaryIDs: []string{"act-vencida", "act-libre"}, Ritual: ritual}}
	if len(f.saved) != 1 || f.saved[0].userID != want.userID || f.saved[0].plan.ID != want.plan.ID || f.saved[0].plan.Date != want.plan.Date ||
		*f.saved[0].plan.RockID != *want.plan.RockID || !slices.Equal(f.saved[0].plan.SecondaryIDs, want.plan.SecondaryIDs) || f.saved[0].plan.Ritual != ritual {
		t.Fatalf("guardado = %+v, want %+v", f.saved, want)
	}
	if view.Date != "2026-12-09" || view.Rock == nil || view.Rock.ID != "act-hoy" || view.Rock.Title != "De hoy" ||
		len(view.Secondary) != 2 || view.Secondary[0].DueStatus != kanban.DueNone || view.Ritual != ritual {
		t.Fatalf("vista = %+v (Roca %+v), want la Roca act-hoy, 2 secundarias (la vencida ya no lo está: entra con la fecha del plan) y el ritual", view, view.Rock)
	}
}

// Put le pide al repo fijar la fecha de las acciones nuevas en el inicio del día del plan en la zona del usuario (RN-53, ADR-0014): el 9 a las 00:00 en Buenos Aires, no a las 00:00 UTC.
func TestPutAsksRepoForStartOfPlanDay(t *testing.T) {
	t.Parallel()
	for date, want := range map[string]time.Time{
		"2026-12-08": time.Date(2026, 12, 8, 3, 0, 0, 0, time.UTC),
		"2026-12-09": time.Date(2026, 12, 9, 3, 0, 0, 0, time.UTC),
	} {
		f := fixture()
		svc, _ := newService(f)
		if _, err := svc.Put(context.Background(), userA, date, inbound.DailyPlanInput{RockID: ptr("act-libre")}); err != nil {
			t.Fatalf("Put %s: %v", date, err)
		}
		if len(f.saved) != 1 || !f.saved[0].actionDate.Equal(want) {
			t.Fatalf("Put %s: actionDate = %v, want %v", date, f.saved, want)
		}
	}
}

// La respuesta ya refleja la fecha nueva: una vencida que entra al plan de hoy sale sin vencer. La que ya estaba en el plan guardado conserva su fecha y su vencimiento.
func TestPutViewShowsNewActionDate(t *testing.T) {
	t.Parallel()
	f := fixture()
	f.putPlan(userA, dailyplan.Plan{Date: "2026-12-08", SecondaryIDs: []string{"act-vencida"}})
	f.actions = append(f.actions, inbox.NextAction{ID: "act-vencida-2", UserID: userA, Title: "Otra vencida", ActionDate: datePtr("2026-12-01")})
	svc, _ := newService(f)
	view, err := svc.Put(context.Background(), userA, "2026-12-08", inbound.DailyPlanInput{RockID: ptr("act-vencida-2"), SecondaryIDs: []string{"act-vencida"}})
	if err != nil {
		t.Fatalf("Put: %v", err)
	}
	if view.Rock == nil || view.Rock.DueStatus != kanban.DueNone || len(view.Secondary) != 1 || view.Secondary[0].DueStatus != kanban.DueOverdue {
		t.Fatalf("vista = %+v (Roca %+v), want la Roca nueva sin vencer y la secundaria que ya estaba vencida", view, view.Rock)
	}
}

// Una zona que se saltea el día del plan no tiene inicio de ese día: error y no guarda. Pacific/Apia no tuvo el 30 de diciembre de 2011.
func TestPutZoneWithoutPlanDay(t *testing.T) {
	t.Parallel()
	f := fixture()
	f.timezones[userA] = "Pacific/Apia"
	svc := NewService(f, &fakeIDs{}, clock.Fake{T: time.Date(2011, 12, 29, 22, 0, 0, 0, time.UTC)})
	if _, err := svc.Put(context.Background(), userA, "2011-12-30", inbound.DailyPlanInput{RockID: ptr("act-libre")}); err == nil {
		t.Fatalf("Put sin día local = nil, want error")
	}
	if len(f.saved) != 0 {
		t.Fatalf("guardados = %+v, want ninguno", f.saved)
	}
}

// Solo hoy y mañana en la zona del usuario: a las 09:00 del 8 en Buenos Aires, el 8 y el 9 se editan; el 7 y el 10 no.
func TestPutEditsOnlyTodayAndTomorrow(t *testing.T) {
	t.Parallel()
	tests := []struct {
		date string
		want error
	}{
		{date: "2026-12-07", want: dailyplan.ErrDateNotEditable},
		{date: "2026-12-08"},
		{date: "2026-12-09"},
		{date: "2026-12-10", want: dailyplan.ErrDateNotEditable},
	}
	for _, tt := range tests {
		t.Run(tt.date, func(t *testing.T) {
			t.Parallel()
			f := fixture()
			svc, _ := newService(f)
			_, err := svc.Put(context.Background(), userA, tt.date, inbound.DailyPlanInput{})
			if !errors.Is(err, tt.want) {
				t.Fatalf("err = %v, want %v", err, tt.want)
			}
			if wantSaved := tt.want == nil; (len(f.saved) == 1) != wantSaved {
				t.Fatalf("guardados = %d, want guardado=%v", len(f.saved), wantSaved)
			}
		})
	}
}

// "Hoy" es el del usuario, no el de UTC: a las 02:00 UTC del 9 son las 23:00 del 8 en Buenos Aires. Con esa zona el 8 es hoy (en UTC sería ayer) y pasa; el 10 es hoy+2 (en UTC sería mañana) y se rechaza.
func TestPutUsesUserTimezoneNotUTC(t *testing.T) {
	t.Parallel()
	tests := []struct {
		date string
		want error
	}{
		{date: "2026-12-07", want: dailyplan.ErrDateNotEditable},
		{date: "2026-12-08"},
		{date: "2026-12-09"},
		{date: "2026-12-10", want: dailyplan.ErrDateNotEditable},
	}
	for _, tt := range tests {
		t.Run(tt.date, func(t *testing.T) {
			t.Parallel()
			svc := NewService(fixture(), &fakeIDs{}, clock.Fake{T: time.Date(2026, 12, 9, 2, 0, 0, 0, time.UTC)})
			if _, err := svc.Put(context.Background(), userA, tt.date, inbound.DailyPlanInput{}); !errors.Is(err, tt.want) {
				t.Fatalf("err = %v, want %v", err, tt.want)
			}
		})
	}
}

// Una fecha mal escrita responde ErrInvalidDate sin escribir.
func TestPutRejectsInvalidDate(t *testing.T) {
	t.Parallel()
	f := fixture()
	svc, _ := newService(f)
	if _, err := svc.Put(context.Background(), userA, "2026-02-30", inbound.DailyPlanInput{}); !errors.Is(err, dailyplan.ErrInvalidDate) {
		t.Fatalf("err = %v, want ErrInvalidDate", err)
	}
	if len(f.saved) != 0 {
		t.Fatalf("guardó: %+v", f.saved)
	}
}

// Un plan vacío es válido y se guarda; PUT es idempotente: repetirlo reemplaza el plan, no lo duplica.
func TestPutEmptyPlanIsSavedAndReplaces(t *testing.T) {
	t.Parallel()
	f := fixture()
	f.putPlan(userA, dailyplan.Plan{Date: "2026-12-08", RockID: ptr("act-hoy")})
	svc, _ := newService(f)
	view, err := svc.Put(context.Background(), userA, "2026-12-08", inbound.DailyPlanInput{})
	if err != nil {
		t.Fatalf("Put: %v", err)
	}
	if len(f.saved) != 1 || f.saved[0].plan.RockID != nil || len(f.saved[0].plan.SecondaryIDs) != 0 || len(f.plans) != 1 {
		t.Fatalf("guardado = %+v (planes %d), want un único plan vacío", f.saved, len(f.plans))
	}
	if view.Rock != nil || len(view.Secondary) != 0 {
		t.Fatalf("vista = %+v, want vacía", view)
	}
}

// Las reglas del plan se rechazan sin leer acciones ni escribir.
func TestPutRejectsInvalidPlanWithoutWriting(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		input inbound.DailyPlanInput
		want  error
	}{
		{name: "tres secundarias", input: inbound.DailyPlanInput{SecondaryIDs: []string{"act-hoy", "act-vencida", "act-libre"}}, want: dailyplan.ErrTooManySecondaries},
		{name: "secundaria repetida", input: inbound.DailyPlanInput{SecondaryIDs: []string{"act-hoy", "act-hoy"}}, want: dailyplan.ErrDuplicateSecondary},
		{name: "Roca entre las secundarias", input: inbound.DailyPlanInput{RockID: ptr("act-hoy"), SecondaryIDs: []string{"act-hoy"}}, want: dailyplan.ErrRockAsSecondary},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := fixture()
			f.fail["PlanActions"] = errBoom // si llegara a leer acciones, el error sería otro
			svc, _ := newService(f)
			if _, err := svc.Put(context.Background(), userA, "2026-12-08", tt.input); !errors.Is(err, tt.want) {
				t.Fatalf("err = %v, want %v", err, tt.want)
			}
			if len(f.saved) != 0 {
				t.Fatalf("guardó: %+v", f.saved)
			}
		})
	}
}

// Las acciones nuevas tienen que ser propias (404, RN-19), abiertas, sin ser recordatorio ni delegada (422). Nada se guarda.
func TestPutRejectsIneligibleActionsWithoutWriting(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		input inbound.DailyPlanInput
		want  error
	}{
		{name: "Roca ajena", input: inbound.DailyPlanInput{RockID: ptr("act-ajena")}, want: kanban.ErrNotFound},
		{name: "Roca inexistente", input: inbound.DailyPlanInput{RockID: ptr("no-existe")}, want: kanban.ErrNotFound},
		{name: "secundaria ajena", input: inbound.DailyPlanInput{RockID: ptr("act-hoy"), SecondaryIDs: []string{"act-ajena"}}, want: kanban.ErrNotFound},
		{name: "Roca hecha", input: inbound.DailyPlanInput{RockID: ptr("act-hecha")}, want: dailyplan.ErrActionNotPlannable},
		{name: "secundaria recordatorio", input: inbound.DailyPlanInput{SecondaryIDs: []string{"act-recordatorio"}}, want: dailyplan.ErrActionNotPlannable},
		{name: "secundaria delegada", input: inbound.DailyPlanInput{SecondaryIDs: []string{"act-delegada"}}, want: dailyplan.ErrActionNotPlannable},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := fixture()
			svc, _ := newService(f)
			if _, err := svc.Put(context.Background(), userA, "2026-12-08", tt.input); !errors.Is(err, tt.want) {
				t.Fatalf("err = %v, want %v", err, tt.want)
			}
			if len(f.saved) != 0 {
				t.Fatalf("guardó: %+v", f.saved)
			}
		})
	}
}

// Una acción que ya estaba en el plan guardado se acepta aunque ahora esté hecha: así se puede tildar el ritual después de cerrar la Roca.
func TestPutKeepsAlreadyPlannedDoneAction(t *testing.T) {
	t.Parallel()
	f := fixture()
	f.putPlan(userA, dailyplan.Plan{Date: "2026-12-08", RockID: ptr("act-hecha")})
	svc, _ := newService(f)
	view, err := svc.Put(context.Background(), userA, "2026-12-08", inbound.DailyPlanInput{RockID: ptr("act-hecha"), Ritual: dailyplan.Ritual{Inbox: true}})
	if err != nil {
		t.Fatalf("Put: %v", err)
	}
	if len(f.saved) != 1 || view.Rock == nil || !view.Rock.Done || !view.Ritual.Inbox {
		t.Fatalf("guardados = %+v, vista = %+v; want Roca hecha conservada con el ritual tildado", f.saved, view)
	}
}

// Un error al leer, generar el id o guardar sube y no guarda. Una zona que no carga también es error.
func TestPutErrors(t *testing.T) {
	t.Parallel()
	in := inbound.DailyPlanInput{RockID: ptr("act-hoy")}
	tests := []struct {
		name    string
		setup   func(f *fakeRepo, ids *fakeIDs)
		wantErr error // nil: basta con que haya error
	}{
		{name: "leer zona falla", setup: func(f *fakeRepo, _ *fakeIDs) { f.fail["UserTimezone"] = errBoom }, wantErr: errBoom},
		{name: "usuario sin zona: ErrNotFound se propaga", setup: func(f *fakeRepo, _ *fakeIDs) { delete(f.timezones, userA) }, wantErr: kanban.ErrNotFound},
		{name: "leer plan falla", setup: func(f *fakeRepo, _ *fakeIDs) { f.fail["GetPlan"] = errBoom }, wantErr: errBoom},
		{name: "leer acciones falla", setup: func(f *fakeRepo, _ *fakeIDs) { f.fail["PlanActions"] = errBoom }, wantErr: errBoom},
		{name: "generar id falla", setup: func(_ *fakeRepo, ids *fakeIDs) { ids.err = errBoom }, wantErr: errBoom},
		{name: "guardar falla", setup: func(f *fakeRepo, _ *fakeIDs) { f.fail["SavePlan"] = errBoom }, wantErr: errBoom},
		{name: "zona inválida", setup: func(f *fakeRepo, _ *fakeIDs) { f.timezones[userA] = "Mars/Olympus" }},
		{name: "zona vacía no es UTC", setup: func(f *fakeRepo, _ *fakeIDs) { f.timezones[userA] = "" }},
		{name: "zona Local no es el reloj del servidor", setup: func(f *fakeRepo, _ *fakeIDs) { f.timezones[userA] = "Local" }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := fixture()
			svc, ids := newService(f)
			tt.setup(f, ids)
			_, err := svc.Put(context.Background(), userA, "2026-12-08", in)
			if err == nil || (tt.wantErr != nil && !errors.Is(err, tt.wantErr)) {
				t.Fatalf("err = %v, want %v", err, tt.wantErr)
			}
			if len(f.saved) != 0 {
				t.Fatalf("guardó: %+v", f.saved)
			}
		})
	}
}

// El tope de secundarias es el del usuario (max_secondaries): con cinco entran tres; con cero, ninguna. Un error al leerlo sube sin guardar.
func TestPutUsesUserMaxSecondaries(t *testing.T) {
	t.Parallel()
	three := inbound.DailyPlanInput{SecondaryIDs: []string{"act-hoy", "act-vencida", "act-libre"}}
	tests := []struct {
		name    string
		setup   func(f *fakeRepo)
		wantErr error
	}{
		{name: "con cinco entran tres", setup: func(f *fakeRepo) { f.maxSecondaries = 5 }},
		{name: "con cero no entra ninguna", setup: func(f *fakeRepo) { f.maxSecondaries = 0 }, wantErr: dailyplan.ErrTooManySecondaries},
		{name: "leer el máximo falla", setup: func(f *fakeRepo) { f.fail["MaxSecondaries"] = errBoom }, wantErr: errBoom},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := fixture()
			tt.setup(f)
			svc, _ := newService(f)
			_, err := svc.Put(context.Background(), userA, "2026-12-09", three)
			if tt.wantErr == nil && err != nil {
				t.Fatalf("Put: %v", err)
			}
			if tt.wantErr != nil && !errors.Is(err, tt.wantErr) {
				t.Fatalf("Put err = %v, want %v", err, tt.wantErr)
			}
			if tt.wantErr != nil && len(f.saved) != 0 {
				t.Fatalf("rechazado pero guardó: %+v", f.saved)
			}
		})
	}
}

// La respuesta del PUT trae el contexto guardado: la Roca nueva ya pasó a rock (RN-52); la secundaria conserva el suyo.
func TestPutViewShowsSavedContext(t *testing.T) {
	t.Parallel()
	f := fixture()
	for i := range f.actions {
		f.actions[i].ContextID = "ctx-next"
	}
	svc, _ := newService(f)
	view, err := svc.Put(context.Background(), userA, "2026-12-08", inbound.DailyPlanInput{RockID: ptr("act-libre"), SecondaryIDs: []string{"act-hoy"}})
	if err != nil {
		t.Fatalf("Put: %v", err)
	}
	if view.Rock == nil || view.Rock.ContextID != rockContext || view.Secondary[0].ContextID != "ctx-next" {
		t.Fatalf("Put = %+v (Rock %+v), want Roca en rock y secundaria en ctx-next", view, view.Rock)
	}
}

// Si la relectura posterior al guardado falla, el error sube.
func TestPutRereadError(t *testing.T) {
	t.Parallel()
	f := fixture()
	f.failReread = errBoom
	svc, _ := newService(f)
	if _, err := svc.Put(context.Background(), userA, "2026-12-08", inbound.DailyPlanInput{RockID: ptr("act-hoy")}); !errors.Is(err, errBoom) {
		t.Fatalf("err = %v, want %v", err, errBoom)
	}
}
