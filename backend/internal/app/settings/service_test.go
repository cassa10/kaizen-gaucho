package settings

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/settings"
	"github.com/cassa10/kaizen-gaucho/backend/internal/platform/clock"
	"github.com/cassa10/kaizen-gaucho/backend/internal/ports/inbound"
)

// now es 2026-12-08 a las 12:00 en Buenos Aires: hoy es el 8 y mañana el 9.
var now = time.Date(2026, 12, 8, 15, 0, 0, 0, time.UTC)

func newService(repo *fakeRepo) *Service {
	return NewService(repo, clock.Fake{T: now})
}

// Sin fila guardada, Get devuelve todo en nil y el máximo de secundarias por defecto (5).
func TestGetWithoutRowIsDefault(t *testing.T) {
	t.Parallel()
	svc := newService(newFakeRepo())
	got, err := svc.Get(context.Background(), userA)
	if err != nil || !reflect.DeepEqual(got, settings.Settings{MaxSecondaries: 5, ReviewHistoryWeeks: 6}) {
		t.Fatalf("Get = %+v, %v; want todo en nil y máximo 5", got, err)
	}
}

func TestGetReturnsSavedSettings(t *testing.T) {
	t.Parallel()
	want := settings.Settings{DefaultSegmentID: ptr("seg-1"), WeeklyReview: &settings.WeeklyReview{Weekday: time.Monday, Time: "18:30"}, NotebookLMURL: ptr("https://notebooklm.google.com/x"), MaxSecondaries: 3}
	repo := newFakeRepo()
	repo.rows[userA] = want
	svc := newService(repo)
	got, err := svc.Get(context.Background(), userA)
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("Get = %+v, %v; want %+v", got, err, want)
	}
	if got, _ := svc.Get(context.Background(), userB); !reflect.DeepEqual(got, settings.Settings{MaxSecondaries: 5, ReviewHistoryWeeks: 6}) {
		t.Fatalf("Get(userB) = %+v; las preferencias de otro usuario no se leen", got)
	}
}

func TestGetRepoError(t *testing.T) {
	t.Parallel()
	repo := newFakeRepo()
	repo.getErr = errBoom
	if _, err := newService(repo).Get(context.Background(), userA); !errors.Is(err, errBoom) {
		t.Fatalf("Get err = %v, want errBoom", err)
	}
}

// Save guarda lo validado: el enlace sale recortado, la Revisión semanal tal cual y, sin max_secondaries, el máximo por defecto.
func TestSaveStoresValidatedSettings(t *testing.T) {
	t.Parallel()
	repo := newFakeRepo()
	in := inbound.SettingsInput{
		DefaultSegmentID: ptr("seg-1"),
		WeeklyReview:     &settings.WeeklyReview{Weekday: time.Sunday, Time: "09:05"},
		NotebookLMURL:    "  https://notebooklm.google.com/x  ",
	}
	got, err := newService(repo).Save(context.Background(), userA, in)
	want := settings.Settings{DefaultSegmentID: ptr("seg-1"), WeeklyReview: &settings.WeeklyReview{Weekday: time.Sunday, Time: "09:05"}, NotebookLMURL: ptr("https://notebooklm.google.com/x"), MaxSecondaries: 5, ReviewHistoryWeeks: 6}
	if err != nil || !reflect.DeepEqual(got, want) || !reflect.DeepEqual(repo.rows[userA], want) {
		t.Fatalf("Save = %+v, %v; guardado %+v; want %+v", got, err, repo.rows[userA], want)
	}
	if _, ok := repo.rows[userB]; ok {
		t.Fatalf("Save de userA tocó a userB")
	}
}

func TestReviewHistoryWeeks(t *testing.T) {
	repo := newFakeRepo()
	svc := newService(repo)
	ctx := context.Background()
	for _, n := range []int{1, 20} {
		got, err := svc.Save(ctx, userA, inbound.SettingsInput{ReviewHistoryWeeks: &n})
		if err != nil || got.ReviewHistoryWeeks != n {
			t.Fatalf("guardar %d: %+v %v", n, got, err)
		}
		got, err = svc.Save(ctx, userA, inbound.SettingsInput{})
		if err != nil || got.ReviewHistoryWeeks != n {
			t.Fatalf("omitir límite: %+v %v", got, err)
		}
	}
	for _, n := range []int{0, 21} {
		if _, err := svc.Save(ctx, userA, inbound.SettingsInput{ReviewHistoryWeeks: &n}); !errors.Is(err, settings.ErrInvalidReviewHistoryWeeks) {
			t.Fatalf("límite %d: %v", n, err)
		}
	}
	if repo.saves != 4 {
		t.Fatal("se guardó un límite inválido")
	}
}

// Un enlace vacío y una Revisión semanal nula se guardan como null; el máximo guardado se conserva porque el PUT no lo mandó.
func TestSaveNullClearsSettings(t *testing.T) {
	t.Parallel()
	repo := newFakeRepo()
	repo.rows[userA] = settings.Settings{DefaultSegmentID: ptr("seg-1"), WeeklyReview: &settings.WeeklyReview{Time: "09:00"}, NotebookLMURL: ptr("https://notebooklm.google.com/x"), MaxSecondaries: 4}
	got, err := newService(repo).Save(context.Background(), userA, inbound.SettingsInput{NotebookLMURL: " "})
	if err != nil || !reflect.DeepEqual(got, settings.Settings{MaxSecondaries: 4}) || !reflect.DeepEqual(repo.rows[userA], settings.Settings{MaxSecondaries: 4}) {
		t.Fatalf("Save = %+v, %v; want todo en nil y máximo 4 conservado", got, err)
	}
}

// Sin max_secondaries se conserva el guardado; con uno, se guarda ese.
func TestSaveMaxSecondaries(t *testing.T) {
	t.Parallel()
	repo := newFakeRepo()
	repo.rows[userA] = settings.Settings{MaxSecondaries: 4}
	svc := newService(repo)
	if _, err := svc.Save(context.Background(), userA, inbound.SettingsInput{}); err != nil || repo.rows[userA].MaxSecondaries != 4 {
		t.Fatalf("sin el campo, guardado = %+v, %v; want máximo 4", repo.rows[userA], err)
	}
	three := 3
	if _, err := svc.Save(context.Background(), userA, inbound.SettingsInput{MaxSecondaries: &three}); err != nil || repo.rows[userA].MaxSecondaries != 3 {
		t.Fatalf("con 3, guardado = %+v, %v; want máximo 3", repo.rows[userA], err)
	}
}

// Sin max_secondaries, o con uno igual o mayor al guardado, no se lee la zona ni se cuentan los planes: ni siquiera fallan si la base falla.
func TestSaveMaxSecondariesSkipsPlanCheck(t *testing.T) {
	t.Parallel()
	four, six := 4, 6
	tests := []struct {
		name string
		in   inbound.SettingsInput
	}{
		{name: "sin el campo", in: inbound.SettingsInput{}},
		{name: "igual al guardado", in: inbound.SettingsInput{MaxSecondaries: &four}},
		{name: "subirlo", in: inbound.SettingsInput{MaxSecondaries: &six}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			repo := newFakeRepo()
			repo.rows[userA] = settings.Settings{MaxSecondaries: four}
			repo.tzErr = errBoom
			repo.countErr = errBoom
			if _, err := newService(repo).Save(context.Background(), userA, tt.in); err != nil {
				t.Fatalf("Save = %v, want sin revisar los planes", err)
			}
		})
	}
}

// Una Revisión semanal, un enlace o un máximo fuera de rango responden su error y no tocan la base.
func TestSaveRejectsInvalidInputWithoutWriting(t *testing.T) {
	t.Parallel()
	tooMany, negative := 26, -1
	tests := []struct {
		name    string
		in      inbound.SettingsInput
		wantErr error
	}{
		{name: "día fuera de rango", in: inbound.SettingsInput{WeeklyReview: &settings.WeeklyReview{Weekday: 7, Time: "09:00"}}, wantErr: settings.ErrInvalidWeekday},
		{name: "hora inválida", in: inbound.SettingsInput{WeeklyReview: &settings.WeeklyReview{Weekday: time.Monday, Time: "24:00"}}, wantErr: settings.ErrInvalidReviewTime},
		{name: "enlace http", in: inbound.SettingsInput{NotebookLMURL: "http://notebooklm.google.com"}, wantErr: settings.ErrInvalidNotebookLMURL},
		{name: "máximo 26", in: inbound.SettingsInput{MaxSecondaries: &tooMany}, wantErr: settings.ErrInvalidMaxSecondaries},
		{name: "máximo negativo", in: inbound.SettingsInput{MaxSecondaries: &negative}, wantErr: settings.ErrInvalidMaxSecondaries},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			repo := newFakeRepo()
			_, err := newService(repo).Save(context.Background(), userA, tt.in)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("err = %v, want %v", err, tt.wantErr)
			}
			if repo.saves != 0 {
				t.Fatalf("se guardó %d veces con entrada inválida", repo.saves)
			}
		})
	}
}

// Bajar el máximo por debajo de las secundarias del plan de hoy o de mañana no guarda nada; igualarlo sí. Los planes pasados no se miran.
func TestSaveMaxBelowPlanCountFails(t *testing.T) {
	t.Parallel()
	two, one, zero := 2, 1, 0
	tests := []struct {
		name    string
		counts  map[string]int
		max     *int
		wantErr error
	}{
		{name: "hoy tiene más que el máximo", counts: map[string]int{"2026-12-08": 2}, max: &one, wantErr: settings.ErrPlanExceedsMaxSecondaries},
		{name: "mañana tiene más que el máximo", counts: map[string]int{"2026-12-09": 1}, max: &zero, wantErr: settings.ErrPlanExceedsMaxSecondaries},
		{name: "igual al máximo entra", counts: map[string]int{"2026-12-08": 2, "2026-12-09": 2}, max: &two},
		{name: "el plan pasado no cuenta", counts: map[string]int{"2026-12-07": 5}, max: &zero},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			repo := newFakeRepo()
			repo.secondaries = tt.counts
			_, err := newService(repo).Save(context.Background(), userA, inbound.SettingsInput{MaxSecondaries: tt.max})
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("err = %v, want %v", err, tt.wantErr)
			}
			if tt.wantErr != nil && repo.saves != 0 {
				t.Fatalf("rechazado pero guardó")
			}
		})
	}
}

// Un segmento ajeno llega desde la base como settings.ErrSegmentNotFound; el servicio lo devuelve sin cambiarlo.
func TestSaveSegmentNotFound(t *testing.T) {
	t.Parallel()
	repo := newFakeRepo()
	repo.saveErr = settings.ErrSegmentNotFound
	_, err := newService(repo).Save(context.Background(), userA, inbound.SettingsInput{DefaultSegmentID: ptr("seg-ajeno")})
	if !errors.Is(err, settings.ErrSegmentNotFound) {
		t.Fatalf("err = %v, want ErrSegmentNotFound", err)
	}
}

func TestSaveRepoError(t *testing.T) {
	t.Parallel()
	repo := newFakeRepo()
	repo.saveErr = errBoom
	if _, err := newService(repo).Save(context.Background(), userA, inbound.SettingsInput{}); !errors.Is(err, errBoom) {
		t.Fatalf("err = %v, want errBoom", err)
	}

	// Leer lo guardado antes de revisar los planes también puede fallar: no guarda nada.
	repo = newFakeRepo()
	repo.getErr = errBoom
	if _, err := newService(repo).Save(context.Background(), userA, inbound.SettingsInput{}); !errors.Is(err, errBoom) {
		t.Fatalf("leer guardado: err = %v, want errBoom", err)
	}
	if repo.saves != 0 {
		t.Fatalf("falló al leer pero guardó")
	}
}

// Fallos de lectura al revisar los planes suben sin guardar; una zona que no es IANA también. Bajar el máximo (de 5 por defecto a 0) es lo que dispara la revisión.
func TestSaveCheckPlansErrors(t *testing.T) {
	t.Parallel()
	zero := 0
	tests := []struct {
		name    string
		setup   func(f *fakeRepo)
		wantErr error // nil: basta con que haya error
	}{
		{name: "leer zona falla", setup: func(f *fakeRepo) { f.tzErr = errBoom }, wantErr: errBoom},
		{name: "zona vacía no es IANA", setup: func(f *fakeRepo) { f.timezone = "" }},
		{name: "zona inexistente", setup: func(f *fakeRepo) { f.timezone = "Mars/Olympus" }},
		{name: "contar secundarias falla", setup: func(f *fakeRepo) { f.countErr = errBoom }, wantErr: errBoom},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			repo := newFakeRepo()
			tt.setup(repo)
			_, err := newService(repo).Save(context.Background(), userA, inbound.SettingsInput{MaxSecondaries: &zero})
			if err == nil || (tt.wantErr != nil && !errors.Is(err, tt.wantErr)) {
				t.Fatalf("err = %v, want %v", err, tt.wantErr)
			}
			if repo.saves != 0 {
				t.Fatalf("falló pero guardó")
			}
		})
	}
}

// Sin el campo (SetMonthlyReview en false) se conserva la Revisión mensual guardada; con el campo se reemplaza y nil la borra. La semanal no se toca: viaja siempre en el PUT.
func TestSaveMonthlyReview(t *testing.T) {
	t.Parallel()
	day, saturday := 15, time.Saturday
	stored := &settings.MonthlyReview{Kind: settings.MonthlyKindDay, Day: &day, Time: "09:00"}
	next := &settings.MonthlyReview{Kind: settings.MonthlyKindLastWeekday, Weekday: &saturday, Time: "10:00"}
	weekly := &settings.WeeklyReview{Weekday: time.Monday, Time: "18:30"}
	tests := []struct {
		name string
		in   inbound.SettingsInput
		want *settings.MonthlyReview
	}{
		{name: "omitida conserva", in: inbound.SettingsInput{WeeklyReview: weekly}, want: stored},
		{name: "con valor reemplaza", in: inbound.SettingsInput{WeeklyReview: weekly, MonthlyReview: next, SetMonthlyReview: true}, want: next},
		{name: "null la borra", in: inbound.SettingsInput{WeeklyReview: weekly, SetMonthlyReview: true}, want: nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			repo := newFakeRepo()
			repo.rows[userA] = settings.Settings{MonthlyReview: stored, MaxSecondaries: 5, ReviewHistoryWeeks: 6}
			got, err := newService(repo).Save(context.Background(), userA, tt.in)
			if err != nil || !reflect.DeepEqual(got.MonthlyReview, tt.want) || !reflect.DeepEqual(repo.rows[userA].MonthlyReview, tt.want) {
				t.Fatalf("Save = %+v, %v; guardado %+v; want mensual %+v", got, err, repo.rows[userA], tt.want)
			}
			if !reflect.DeepEqual(got.WeeklyReview, weekly) {
				t.Fatalf("semanal = %+v, want %+v", got.WeeklyReview, weekly)
			}
		})
	}
}

// Una Revisión mensual inválida responde el error de su campo y no toca la base, aunque el resto del pedido sea válido.
func TestSaveRejectsInvalidMonthlyReviewWithoutWriting(t *testing.T) {
	t.Parallel()
	day := 29
	repo := newFakeRepo()
	in := inbound.SettingsInput{MonthlyReview: &settings.MonthlyReview{Kind: settings.MonthlyKindDay, Day: &day, Time: "09:00"}, SetMonthlyReview: true}
	if _, err := newService(repo).Save(context.Background(), userA, in); !errors.Is(err, settings.ErrInvalidMonthlyDay) {
		t.Fatalf("err = %v, want ErrInvalidMonthlyDay", err)
	}
	if repo.saves != 0 {
		t.Fatalf("se guardó %d veces con una Revisión mensual inválida", repo.saves)
	}
}
