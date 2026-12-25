package weeklyreview

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/kanban"
	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/weeklyreview"
	"github.com/cassa10/kaizen-gaucho/backend/internal/platform/clock"
	"github.com/cassa10/kaizen-gaucho/backend/internal/ports/inbound"
)

// El martes 2026-12-08, sin día configurado la semana empieza el lunes: la actual el 7 y la próxima el 14.
func TestListWeeksDefaultToMonday(t *testing.T) {
	t.Parallel()
	svc, _ := newService(fixture())
	got, err := svc.List(context.Background(), userA, false)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if got.CurrentWeekStart != "2026-12-07" || got.NextWeekStart != "2026-12-14" || len(got.Reviews) != 0 {
		t.Fatalf("List = %+v, want semanas 2026-12-07 y 2026-12-14 y sin revisiones", got)
	}
}

// Con el día de la Revisión semanal configurado, la semana empieza ese día (RN-48). Hoy es martes: un miércoles queda en la semana anterior, un martes es hoy.
func TestListWeeksUseReviewWeekday(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name          string
		weekday       time.Weekday
		current, next string
	}{
		{name: "miércoles", weekday: time.Wednesday, current: "2026-12-02", next: "2026-12-09"},
		{name: "martes (hoy)", weekday: time.Tuesday, current: "2026-12-08", next: "2026-12-15"},
		{name: "domingo", weekday: time.Sunday, current: "2026-12-06", next: "2026-12-13"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := fixture()
			f.weekdays[userA] = weekdayPtr(tt.weekday)
			svc, _ := newService(f)
			got, err := svc.List(context.Background(), userA, false)
			if err != nil {
				t.Fatalf("List: %v", err)
			}
			if got.CurrentWeekStart != tt.current || got.NextWeekStart != tt.next {
				t.Fatalf("List = %q y %q, want %q y %q", got.CurrentWeekStart, got.NextWeekStart, tt.current, tt.next)
			}
		})
	}
}

// Hoy es el día local del usuario, no el de UTC: a las 02:00 UTC del lunes 14 todavía es el domingo 13 en Buenos Aires, que cierra la semana del 7. La próxima cruza el fin de año: 2026-12-28 + 7 es 2027-01-04.
// En Nueva York el horario de verano termina el domingo 2026-11-01 a las 02:00: desde ahí la zona es UTC-5. Las 04:30 UTC del lunes 2 son las 23:30 del domingo (con UTC-4 serían las 00:30 del lunes) y las 05:30 UTC ya son el lunes.
func TestListWeeksUseUserTimezone(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name          string
		tz            string // vacío: la zona del fixture, Buenos Aires
		at            time.Time
		current, next string
	}{
		{name: "domingo en Buenos Aires, lunes en UTC", at: time.Date(2026, 12, 14, 2, 0, 0, 0, time.UTC), current: "2026-12-07", next: "2026-12-14"},
		{name: "cruza el fin de año", at: time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC), current: "2026-12-28", next: "2027-01-04"},
		{name: "domingo del fin del horario de verano en Nueva York", tz: "America/New_York", at: time.Date(2026, 11, 2, 4, 30, 0, 0, time.UTC), current: "2026-10-26", next: "2026-11-02"},
		{name: "lunes después del fin del horario de verano en Nueva York", tz: "America/New_York", at: time.Date(2026, 11, 2, 5, 30, 0, 0, time.UTC), current: "2026-11-02", next: "2026-11-09"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := fixture()
			if tt.tz != "" {
				f.timezones[userA] = tt.tz
			}
			svc := NewService(f, &fakeIDs{}, clock.Fake{T: tt.at})
			got, err := svc.List(context.Background(), userA, false)
			if err != nil {
				t.Fatalf("List: %v", err)
			}
			if got.CurrentWeekStart != tt.current || got.NextWeekStart != tt.next {
				t.Fatalf("List = %q y %q, want %q y %q", got.CurrentWeekStart, got.NextWeekStart, tt.current, tt.next)
			}
		})
	}
}

// List devuelve las revisiones del usuario tal como las da el repo y no las de otro (RN-19).
func TestListReturnsOnlyOwnReviews(t *testing.T) {
	t.Parallel()
	f := fixture()
	f.timezones[userB] = "UTC"
	own := []weeklyreview.Review{
		{ID: "r2", WeekStart: "2026-12-07", Goals: []weeklyreview.Goal{{Title: "Meta", Progress: 40}}},
		{ID: "r1", WeekStart: "2026-11-30"},
	}
	f.reviews[userA] = own
	f.reviews[userB] = []weeklyreview.Review{{ID: "r3", WeekStart: "2026-12-07"}}
	svc, _ := newService(f)
	got, err := svc.List(context.Background(), userA, false)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if !reflect.DeepEqual(got.Reviews, own) {
		t.Fatalf("Reviews = %+v, want %+v", got.Reviews, own)
	}
}

// Un error al leer, o una zona que no carga, sube. "" y "Local" no son IANA: no pasan a UTC ni al reloj del servidor.
func TestListAndPutFailWhenUserContextFails(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		setup   func(f *fakeRepo)
		wantErr error // nil: cualquier error
	}{
		{name: "leer zona falla", setup: func(f *fakeRepo) { f.fail["UserTimezone"] = errBoom }, wantErr: errBoom},
		{name: "usuario sin zona: ErrNotFound se propaga", setup: func(f *fakeRepo) { delete(f.timezones, userA) }, wantErr: kanban.ErrNotFound},
		{name: "zona inválida", setup: func(f *fakeRepo) { f.timezones[userA] = "Mars/Olympus" }},
		{name: "zona vacía no es UTC", setup: func(f *fakeRepo) { f.timezones[userA] = "" }},
		{name: "zona Local no es el reloj del servidor", setup: func(f *fakeRepo) { f.timezones[userA] = "Local" }},
		{name: "leer el día de la revisión falla", setup: func(f *fakeRepo) { f.fail["ReviewWeekday"] = errBoom }, wantErr: errBoom},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := fixture()
			tt.setup(f)
			svc, _ := newService(f)
			_, listErr := svc.List(context.Background(), userA, false)
			_, putErr := svc.Put(context.Background(), userA, "2026-12-07", inbound.WeeklyReviewInput{})
			for op, err := range map[string]error{"List": listErr, "Put": putErr} {
				if err == nil || (tt.wantErr != nil && !errors.Is(err, tt.wantErr)) {
					t.Errorf("%s: err = %v, want error %v", op, err, tt.wantErr)
				}
			}
			if len(f.saved) != 0 {
				t.Fatalf("se guardó %+v, want nada", f.saved)
			}
		})
	}
}

func TestListFailsWhenListingFails(t *testing.T) {
	t.Parallel()
	f := fixture()
	f.fail["ListReviews"] = errBoom
	svc, _ := newService(f)
	if _, err := svc.List(context.Background(), userA, false); !errors.Is(err, errBoom) {
		t.Fatalf("List: err = %v, want errBoom", err)
	}
}

// Put guarda la semana actual y la próxima, con los siete pasos, las metas con el título recortado y sus vínculos, y devuelve lo que se relee del repo, con los ids de meta persistidos.
func TestPutSavesEditableWeeks(t *testing.T) {
	t.Parallel()
	for _, week := range []string{"2026-12-07", "2026-12-14"} {
		t.Run(week, func(t *testing.T) {
			t.Parallel()
			f := fixture()
			svc, _ := newService(f)
			in := inbound.WeeklyReviewInput{
				Checklist: weeklyreview.Checklist{InboxEmpty: true, GoalsReviewed: true},
				Goals:     []weeklyreview.Goal{{Title: "  Cerrar el informe  ", Progress: 30, Actions: []weeklyreview.GoalAction{{ID: "x"}}, AreaIDs: []string{"a1"}, GoalIDs: []string{"o1"}}, {ID: "kept", Title: "Correr", Progress: 100}},
			}
			got, err := svc.Put(context.Background(), userA, week, in)
			if err != nil {
				t.Fatalf("Put: %v", err)
			}
			want := weeklyreview.Review{
				ID:        "new-1",
				WeekStart: week,
				Checklist: in.Checklist,
				Goals:     []weeklyreview.Goal{{ID: "goal-1", Title: "Cerrar el informe", Progress: 30, Actions: []weeklyreview.GoalAction{{ID: "x"}}, AreaIDs: []string{"a1"}, GoalIDs: []string{"o1"}}, {ID: "kept", Title: "Correr", Progress: 100}},
			}
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("Put = %+v, want %+v", got, want)
			}
			// Al repo le llega la meta nueva sin id.
			saved := want
			saved.Goals = slices.Clone(want.Goals)
			saved.Goals[0].ID = ""
			if len(f.saved) != 1 || f.saved[0].userID != userA || !reflect.DeepEqual(f.saved[0].review, saved) {
				t.Fatalf("guardado = %+v, want una llamada de %s con %+v", f.saved, userA, saved)
			}
		})
	}
}

// Sin metas, Goals sale como lista vacía y no como nil.
func TestPutWithoutGoalsReturnsEmptyGoals(t *testing.T) {
	t.Parallel()
	svc, _ := newService(fixture())
	got, err := svc.Put(context.Background(), userA, "2026-12-07", inbound.WeeklyReviewInput{})
	if err != nil {
		t.Fatalf("Put: %v", err)
	}
	if got.Goals == nil || len(got.Goals) != 0 {
		t.Fatalf("Goals = %#v, want lista vacía", got.Goals)
	}
}

// Guardar de nuevo la misma semana la reemplaza: el repo queda con una sola revisión y las metas nuevas.
func TestPutReplacesTheWeek(t *testing.T) {
	t.Parallel()
	f := fixture()
	svc, _ := newService(f)
	ctx := context.Background()
	if _, err := svc.Put(ctx, userA, "2026-12-07", inbound.WeeklyReviewInput{Goals: []weeklyreview.Goal{{Title: "Una"}, {Title: "Dos"}}}); err != nil {
		t.Fatalf("primer Put: %v", err)
	}
	second := inbound.WeeklyReviewInput{Checklist: weeklyreview.Checklist{PausedReviewed: true}, Goals: []weeklyreview.Goal{{Title: "Tres", Progress: 10}}}
	if _, err := svc.Put(ctx, userA, "2026-12-07", second); err != nil {
		t.Fatalf("segundo Put: %v", err)
	}
	list, err := svc.List(ctx, userA, false)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	want := []weeklyreview.Goal{{ID: "goal-3", Title: "Tres", Progress: 10}}
	if len(list.Reviews) != 1 || list.Reviews[0].Checklist != second.Checklist || !reflect.DeepEqual(list.Reviews[0].Goals, want) {
		t.Fatalf("Reviews = %+v, want una sola con %+v", list.Reviews, second)
	}
}

// Las semanas editables siguen el día de la Revisión semanal: con miércoles, la actual es la del 2 y la próxima la del 9; el lunes 7 ya es pasado.
func TestPutUsesReviewWeekday(t *testing.T) {
	t.Parallel()
	tests := []struct {
		week    string
		wantErr error
	}{
		{week: "2026-12-02"},
		{week: "2026-12-09"},
		{week: "2026-12-07", wantErr: weeklyreview.ErrWeekNotEditable},
	}
	for _, tt := range tests {
		t.Run(tt.week, func(t *testing.T) {
			t.Parallel()
			f := fixture()
			f.weekdays[userA] = weekdayPtr(time.Wednesday)
			svc, _ := newService(f)
			if _, err := svc.Put(context.Background(), userA, tt.week, inbound.WeeklyReviewInput{}); !errors.Is(err, tt.wantErr) {
				t.Fatalf("Put(%s): err = %v, want %v", tt.week, err, tt.wantErr)
			}
		})
	}
}

// Una semana pasada, dos adelante o un día que no es el inicio de la semana no se guardan (RN-49).
func TestPutRejectsNotEditableWeeks(t *testing.T) {
	t.Parallel()
	for _, week := range []string{"2026-11-30", "2026-12-21", "2026-12-08", "2026-12-13"} {
		t.Run(week, func(t *testing.T) {
			t.Parallel()
			f := fixture()
			svc, _ := newService(f)
			if _, err := svc.Put(context.Background(), userA, week, inbound.WeeklyReviewInput{}); !errors.Is(err, weeklyreview.ErrWeekNotEditable) {
				t.Fatalf("Put(%s): err = %v, want ErrWeekNotEditable", week, err)
			}
			if len(f.saved) != 0 {
				t.Fatalf("se guardó %+v, want nada", f.saved)
			}
		})
	}
}

// Una fecha mal escrita se rechaza antes de tocar el repo: el error del repo no se alcanza.
func TestPutRejectsInvalidWeekStart(t *testing.T) {
	t.Parallel()
	for _, week := range []string{"", "hoy", "2026-12-7", "2026-13-01", "2026-12-07T00:00:00Z"} {
		t.Run(week, func(t *testing.T) {
			t.Parallel()
			f := fixture()
			f.fail["UserTimezone"] = errBoom
			svc, _ := newService(f)
			if _, err := svc.Put(context.Background(), userA, week, inbound.WeeklyReviewInput{}); !errors.Is(err, weeklyreview.ErrInvalidWeekStart) {
				t.Fatalf("Put(%q): err = %v, want ErrInvalidWeekStart", week, err)
			}
		})
	}
}

// Las metas inválidas responden el error del dominio y no se guarda nada (RN-50).
func TestPutRejectsInvalidGoals(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		goals   []weeklyreview.Goal
		wantErr error
	}{
		{name: "cuatro metas", goals: []weeklyreview.Goal{{Title: "a"}, {Title: "b"}, {Title: "c"}, {Title: "d"}}, wantErr: weeklyreview.ErrTooManyGoals},
		{name: "título solo espacios", goals: []weeklyreview.Goal{{Title: "   "}}, wantErr: weeklyreview.ErrInvalidGoalTitle},
		{name: "título largo", goals: []weeklyreview.Goal{{Title: strings.Repeat("a", 201)}}, wantErr: weeklyreview.ErrInvalidGoalTitle},
		{name: "avance mayor a 100", goals: []weeklyreview.Goal{{Title: "a", Progress: 101}}, wantErr: weeklyreview.ErrInvalidProgress},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := fixture()
			svc, ids := newService(f)
			if _, err := svc.Put(context.Background(), userA, "2026-12-07", inbound.WeeklyReviewInput{Goals: tt.goals}); !errors.Is(err, tt.wantErr) {
				t.Fatalf("Put: err = %v, want %v", err, tt.wantErr)
			}
			if len(f.saved) != 0 || ids.n != 0 {
				t.Fatalf("se guardó %+v o se generó un id (%d), want nada", f.saved, ids.n)
			}
		})
	}
}

// Un error al generar el id o al guardar sube y no deja nada guardado.
func TestPutFailsWhenIDOrSaveFails(t *testing.T) {
	t.Parallel()
	t.Run("id", func(t *testing.T) {
		t.Parallel()
		f := fixture()
		svc, ids := newService(f)
		ids.err = errBoom
		if _, err := svc.Put(context.Background(), userA, "2026-12-07", inbound.WeeklyReviewInput{}); !errors.Is(err, errBoom) {
			t.Fatalf("Put: err = %v, want errBoom", err)
		}
		if len(f.saved) != 0 {
			t.Fatalf("se guardó %+v, want nada", f.saved)
		}
	})
	t.Run("guardar", func(t *testing.T) {
		t.Parallel()
		f := fixture()
		f.fail["Upsert"] = errBoom
		svc, _ := newService(f)
		if _, err := svc.Put(context.Background(), userA, "2026-12-07", inbound.WeeklyReviewInput{}); !errors.Is(err, errBoom) {
			t.Fatalf("Put: err = %v, want errBoom", err)
		}
	})
}

// La relectura después de guardar: su error sube, y si la semana no aparece es ErrNotFound.
func TestPutFailsWhenReadingBackFails(t *testing.T) {
	t.Parallel()
	for name, tt := range map[string]struct {
		setup func(f *fakeRepo)
		want  error
	}{
		"error al releer": {setup: func(f *fakeRepo) { f.fail["ListReviews"] = errBoom }, want: errBoom},
		"no aparece":      {setup: func(f *fakeRepo) { f.lose = true }, want: kanban.ErrNotFound},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := fixture()
			tt.setup(f)
			svc, _ := newService(f)
			if _, err := svc.Put(context.Background(), userA, "2026-12-07", inbound.WeeklyReviewInput{}); !errors.Is(err, tt.want) {
				t.Fatalf("Put: err = %v, want %v", err, tt.want)
			}
		})
	}
}

// La revisión de un usuario no pisa la de otro en la misma semana (RN-19).
func TestPutDoesNotTouchOtherUsersReview(t *testing.T) {
	t.Parallel()
	f := fixture()
	f.timezones[userB] = "UTC"
	svc, _ := newService(f)
	ctx := context.Background()
	if _, err := svc.Put(ctx, userB, "2026-12-07", inbound.WeeklyReviewInput{Goals: []weeklyreview.Goal{{Title: "Del otro"}}}); err != nil {
		t.Fatalf("Put de B: %v", err)
	}
	if _, err := svc.Put(ctx, userA, "2026-12-07", inbound.WeeklyReviewInput{}); err != nil {
		t.Fatalf("Put de A: %v", err)
	}
	if got := f.reviews[userB]; len(got) != 1 || len(got[0].Goals) != 1 || got[0].Goals[0].Title != "Del otro" {
		t.Fatalf("revisión de B = %+v, want intacta", got)
	}
}
