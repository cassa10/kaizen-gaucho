package kanban

import (
	"testing"
	"time"
)

// ba es UTC-3 fijo para el test: la zona real llega como IANA y la carga app.
var ba = time.FixedZone("UTC-3", -3*60*60)

// La fecha de hoy depende de la zona del usuario: a las 02:00 UTC del 9 todavía es el 8 en UTC-3.
func TestLocalDateUsesTheGivenZone(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 9, 2, 0, 0, 0, time.UTC)
	if got := LocalDate(now, ba); got != "2026-12-08" {
		t.Fatalf("LocalDate en UTC-3 = %q, want 2026-12-08", got)
	}
	if got := LocalDate(now, time.UTC); got != "2026-12-09" {
		t.Fatalf("LocalDate en UTC = %q, want 2026-12-09", got)
	}
}

// Medianoche local en Buenos Aires: LocalDate la lee en esa zona y el día no se corre.
func TestLocalDateKeepsLocalMidnightDay(t *testing.T) {
	t.Parallel()
	loc := mustLoad(t, "America/Argentina/Buenos_Aires")
	midnight := time.Date(2026, 12, 8, 0, 0, 0, 0, loc)
	if got := LocalDate(midnight, loc); got != "2026-12-08" {
		t.Fatalf("LocalDate(medianoche) = %q, want 2026-12-08", got)
	}
	if got := LocalDate(midnight.Add(-time.Second), loc); got != "2026-12-07" {
		t.Fatalf("LocalDate(un segundo antes) = %q, want 2026-12-07", got)
	}
}

// Mañana suma sobre la fecha de calendario: en Santiago el 6/9/2026 el reloj salta de 00:00 a 01:00 y sumarle un día a la hora local (AddDate) da las 00:30 del 6, que no existe, y cae en el 5.
func TestTomorrow(t *testing.T) {
	t.Parallel()
	santiago := mustLoad(t, "America/Santiago")
	buenosAires := mustLoad(t, "America/Argentina/Buenos_Aires")
	tests := []struct {
		name string
		now  time.Time
		loc  *time.Location
		want string
	}{
		{name: "Santiago, 00:30 antes del salto", now: time.Date(2026, 9, 5, 0, 30, 0, 0, santiago), loc: santiago, want: "2026-09-06"},
		{name: "Santiago, 23:30 antes del salto", now: time.Date(2026, 9, 5, 23, 30, 0, 0, santiago), loc: santiago, want: "2026-09-06"},
		{name: "Buenos Aires cruza el año", now: time.Date(2026, 12, 31, 23, 0, 0, 0, buenosAires), loc: buenosAires, want: "2027-01-01"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := Tomorrow(tt.now, tt.loc); got != tt.want {
				t.Fatalf("Tomorrow = %q, want %q", got, tt.want)
			}
		})
	}
}

// Solo una fecha anterior a hoy está vencida. Sin fecha o con fecha de hoy o futura, none.
func TestDueStatus(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name       string
		actionDate *time.Time
		want       string
	}{
		{name: "sin fecha", actionDate: nil, want: DueNone},
		{name: "fecha de ayer: vencida", actionDate: datePtr(time.Date(2026, 12, 7, 0, 0, 0, 0, ba)), want: DueOverdue},
		{name: "fecha de hoy: no vencida", actionDate: datePtr(time.Date(2026, 12, 8, 0, 0, 0, 0, ba)), want: DueNone},
		{name: "fecha de mañana: no vencida", actionDate: datePtr(time.Date(2026, 12, 9, 0, 0, 0, 0, ba)), want: DueNone},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := DueStatus(tt.actionDate, "2026-12-08", ba); got != tt.want {
				t.Fatalf("DueStatus(%v) = %q, want %q", tt.actionDate, got, tt.want)
			}
		})
	}
}

func datePtr(d time.Time) *time.Time { return &d }

// Sin horario de verano (UTC-3 fijo o Buenos Aires), la medianoche de 2026-12-15 es 03:00 UTC.
func TestStartOfDayAtFixedOffset(t *testing.T) {
	t.Parallel()
	want := time.Date(2026, 12, 15, 3, 0, 0, 0, time.UTC)
	for _, loc := range []*time.Location{ba, mustLoad(t, "America/Argentina/Buenos_Aires")} {
		got, err := StartOfDay("2026-12-15", loc)
		if err != nil {
			t.Fatal(err)
		}
		if !got.Equal(want) {
			t.Fatalf("StartOfDay en %s = %s, want %s", loc, got, want)
		}
	}
}

// Santiago pasa de 00:00 a 01:00 el primer domingo de septiembre de 2026: el 6 no tiene medianoche.
func TestStartOfDayMidnightGapSantiago(t *testing.T) {
	t.Parallel()
	loc := mustLoad(t, "America/Santiago")
	got, err := StartOfDay("2026-09-06", loc)
	if err != nil {
		t.Fatal(err)
	}
	if local := got.In(loc).Format(time.DateTime); local != "2026-09-06 01:00:00" {
		t.Fatalf("hora local = %q, want 2026-09-06 01:00:00", local)
	}
	if before := got.Add(-time.Second).In(loc).Format(time.DateOnly); before != "2026-09-05" {
		t.Fatalf("un segundo antes cae en %q, want 2026-09-05", before)
	}
}

// Cada día de 2026 vuelve a su fecha local y es posterior al día anterior. Arranca el 31/12/2025 para cubrir el 1 de enero.
func TestStartOfDayRoundTrip2026(t *testing.T) {
	t.Parallel()
	for _, name := range []string{"America/Santiago", "America/Asuncion", "America/Argentina/Buenos_Aires", "UTC"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			loc := mustLoad(t, name)
			var prev time.Time
			for d := time.Date(2025, 12, 31, 0, 0, 0, 0, time.UTC); d.Year() <= 2026; d = d.AddDate(0, 0, 1) {
				day := d.Format(time.DateOnly)
				start, err := StartOfDay(day, loc)
				if err != nil {
					t.Fatal(err)
				}
				if got := LocalDate(start, loc); got != day {
					t.Fatalf("LocalDate(StartOfDay(%s)) = %q", day, got)
				}
				if !start.After(prev) {
					t.Fatalf("StartOfDay(%s) = %s no es posterior al día anterior %s", day, start, prev)
				}
				prev = start
			}
		})
	}
}

func TestStartOfDayInvalidDay(t *testing.T) {
	t.Parallel()
	for _, day := range []string{"2026-13-01", ""} {
		if _, err := StartOfDay(day, ba); err == nil {
			t.Fatalf("StartOfDay(%q) sin error", day)
		}
	}
}

// Solo un FixedZone con offset fuera de ±36 h deja el día fuera de la ventana de búsqueda: ninguna zona IANA llega ahí.
func TestStartOfDayZoneWithoutTheDay(t *testing.T) {
	t.Parallel()
	for _, offset := range []int{40 * 3600, -40 * 3600} {
		loc := time.FixedZone("fuera de rango", offset)
		if _, err := StartOfDay("2026-12-15", loc); err == nil {
			t.Fatalf("StartOfDay con offset %d s sin error", offset)
		}
	}
}

// El año 9999 ubica su día y vuelve a él, en UTC y en Buenos Aires: el texto no lo ordenaba bien frente al año 10000 de la ventana.
func TestStartOfDayRoundTripYear9999(t *testing.T) {
	t.Parallel()
	tests := []struct {
		zone string
		want time.Time
	}{
		{zone: "UTC", want: time.Date(9999, 12, 31, 0, 0, 0, 0, time.UTC)},
		{zone: "America/Argentina/Buenos_Aires", want: time.Date(9999, 12, 31, 3, 0, 0, 0, time.UTC)},
	}
	for _, tt := range tests {
		loc := mustLoad(t, tt.zone)
		got, err := StartOfDay("9999-12-31", loc)
		if err != nil {
			t.Fatal(err)
		}
		if !got.Equal(tt.want) {
			t.Fatalf("StartOfDay en %s = %s, want %s", tt.zone, got, tt.want)
		}
		if day := LocalDate(got, loc); day != "9999-12-31" {
			t.Fatalf("LocalDate(StartOfDay) en %s = %q, want 9999-12-31", tt.zone, day)
		}
	}
}

// Havana repite la medianoche del 1/11/2026: a las 05:00 UTC el reloj pasa de 01:00 CDT a 00:00 CST. StartOfDay elige la primera, 00:00 CDT = 04:00 UTC.
func TestStartOfDayRepeatedMidnightHavana(t *testing.T) {
	t.Parallel()
	got, err := StartOfDay("2026-11-01", mustLoad(t, "America/Havana"))
	if err != nil {
		t.Fatal(err)
	}
	if want := time.Date(2026, 11, 1, 4, 0, 0, 0, time.UTC); !got.Equal(want) {
		t.Fatalf("StartOfDay = %s, want %s (la primera medianoche)", got, want)
	}
}

// Pacific/Apia saltó el 30/12/2011 entero (pasó del 29 al 31): ningún instante cae en ese día, así que es error.
func TestStartOfDaySkippedWholeDay(t *testing.T) {
	t.Parallel()
	if _, err := StartOfDay("2011-12-30", mustLoad(t, "Pacific/Apia")); err == nil {
		t.Fatal("StartOfDay sin error para un día que la zona salteó")
	}
}

func mustLoad(t *testing.T, name string) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation(name)
	if err != nil {
		t.Fatal(err)
	}
	return loc
}

// La semana va de lunes a domingo: el domingo pertenece a la semana que termina, no a la que empieza.
func TestWeekStartAndNextWeekStart(t *testing.T) {
	t.Parallel()
	tests := []struct {
		day, start, next string
	}{
		{day: "2026-12-07", start: "2026-12-07", next: "2026-12-14"}, // lunes
		{day: "2026-12-08", start: "2026-12-07", next: "2026-12-14"}, // martes
		{day: "2026-12-13", start: "2026-12-07", next: "2026-12-14"}, // domingo
		{day: "2026-12-14", start: "2026-12-14", next: "2026-12-21"}, // el lunes siguiente abre otra semana
		{day: "2026-12-31", start: "2026-12-28", next: "2027-01-04"}, // cruza el año
	}
	for _, tt := range tests {
		t.Run(tt.day, func(t *testing.T) {
			t.Parallel()
			if got := WeekStart(tt.day); got != tt.start {
				t.Fatalf("WeekStart = %q, want %q", got, tt.start)
			}
			if got := NextWeekStart(tt.day); got != tt.next {
				t.Fatalf("NextWeekStart = %q, want %q", got, tt.next)
			}
		})
	}
}

// DaysBetween cuenta días de calendario: el cambio de horario (Santiago, 6/9/2026, y Madrid, 25/10/2026) no suma ni resta, y cruzar un año o un febrero bisiesto tampoco.
func TestDaysBetween(t *testing.T) {
	t.Parallel()
	tests := []struct {
		from, to string
		want     int
	}{
		{from: "2026-12-08", to: "2026-12-08", want: 0},
		{from: "2026-12-05", to: "2026-12-08", want: 3},
		{from: "2026-09-05", to: "2026-09-06", want: 1}, // Santiago salta de 00:00 a 01:00
		{from: "2026-10-24", to: "2026-10-26", want: 2}, // Madrid atrasa una hora el 25
		{from: "2026-12-30", to: "2027-01-02", want: 3},
		{from: "2028-02-28", to: "2028-03-01", want: 2}, // bisiesto
	}
	for _, tt := range tests {
		t.Run(tt.from+"→"+tt.to, func(t *testing.T) {
			t.Parallel()
			if got := DaysBetween(tt.from, tt.to); got != tt.want {
				t.Fatalf("DaysBetween = %d, want %d", got, tt.want)
			}
		})
	}
}

// Madrid adelanta una hora el 29/3/2026: entre el inicio del 27 y el del 30 pasan 71 horas, no 72. Los días se cuentan sobre la fecha local, así que siguen siendo 3 (stale) y no 2.
func TestDaysBetweenSpringForwardMadrid(t *testing.T) {
	t.Parallel()
	loc := mustLoad(t, "Europe/Madrid")
	from, to := time.Date(2026, 3, 27, 0, 0, 0, 0, loc), time.Date(2026, 3, 30, 0, 0, 0, 0, loc)
	if got := to.Sub(from); got != 71*time.Hour {
		t.Fatalf("entre los dos inicios de día hay %v, want 71h (el cambio de horario del 29/3)", got)
	}
	actionDay, today := LocalDate(from, loc), LocalDate(to, loc)
	if got := DaysBetween(actionDay, today); got != 3 {
		t.Fatalf("DaysBetween(%s, %s) = %d, want 3", actionDay, today, got)
	}
	if kind, days := ScheduledKind(actionDay, today); kind != WaitingStale || days != 3 {
		t.Fatalf("ScheduledKind = %q, %d; want %q, 3", kind, days, WaitingStale)
	}
}

// ScheduledKind con hoy martes 2026-12-08 (semana del 7 al 13): 3 días de atraso es stale; 2 días, del domingo anterior, no es de esta semana ni stale; de lunes a domingo es week; el lunes siguiente queda fuera. Estancada gana aunque sea de esta semana (hoy domingo, con acción del lunes: 6 días).
func TestScheduledKind(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, day, today string
		wantKind         string
		wantDays         int
	}{
		{name: "3 días es stale", day: "2026-12-05", today: "2026-12-08", wantKind: WaitingStale, wantDays: 3},
		{name: "muy vieja es stale", day: "2026-11-01", today: "2026-12-08", wantKind: WaitingStale, wantDays: 37},
		{name: "2 días del domingo anterior no entra", day: "2026-12-06", today: "2026-12-08", wantKind: ""},
		{name: "lunes de esta semana, vencida, es week", day: "2026-12-07", today: "2026-12-08", wantKind: WaitingWeek},
		{name: "hoy es week", day: "2026-12-08", today: "2026-12-08", wantKind: WaitingWeek},
		{name: "domingo de esta semana es week", day: "2026-12-13", today: "2026-12-08", wantKind: WaitingWeek},
		{name: "lunes siguiente no entra", day: "2026-12-14", today: "2026-12-08", wantKind: ""},
		{name: "hoy domingo, el lunes anterior de la misma semana es stale", day: "2026-12-07", today: "2026-12-13", wantKind: WaitingStale, wantDays: 6},
		{name: "hoy domingo, el sábado es week", day: "2026-12-12", today: "2026-12-13", wantKind: WaitingWeek},
		{name: "hoy lunes, el domingo anterior (1 día) no entra", day: "2026-12-06", today: "2026-12-07", wantKind: ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			kind, days := ScheduledKind(tt.day, tt.today)
			if kind != tt.wantKind || days != tt.wantDays {
				t.Fatalf("ScheduledKind = %q, %d; want %q, %d", kind, days, tt.wantKind, tt.wantDays)
			}
		})
	}
}

// Los días se cuentan sobre la fecha local, no sobre el instante UTC. En Buenos Aires la medianoche local del 5 es el 5 a las 03:00 UTC y el 8 a las 23:00 locales ya es el 9 en UTC: contar con UTC daría 4 días, no 3. En Santiago (horario de verano desde el 6/9) y en Madrid (cambio de horario el 25/10) la cuenta tampoco se mueve.
func TestScheduledKindUsesLocalDates(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name       string
		zone       string
		actionDate time.Time // instante guardado: inicio del día local (ADR-0014)
		now        time.Time
		wantKind   string
		wantDays   int
	}{
		{name: "Buenos Aires, 23:00 local ya es el día siguiente en UTC", zone: "America/Argentina/Buenos_Aires", actionDate: time.Date(2026, 12, 5, 3, 0, 0, 0, time.UTC), now: time.Date(2026, 12, 9, 2, 0, 0, 0, time.UTC), wantKind: WaitingStale, wantDays: 3},
		{name: "Buenos Aires, un día menos: 2 días no es stale ni de la semana", zone: "America/Argentina/Buenos_Aires", actionDate: time.Date(2026, 12, 6, 3, 0, 0, 0, time.UTC), now: time.Date(2026, 12, 9, 2, 0, 0, 0, time.UTC), wantKind: ""},
		{name: "Santiago, cruza el salto del 6/9", zone: "America/Santiago", actionDate: time.Date(2026, 9, 4, 4, 0, 0, 0, time.UTC), now: time.Date(2026, 9, 7, 12, 0, 0, 0, time.UTC), wantKind: WaitingStale, wantDays: 3},
		{name: "Madrid, cruza el atraso de hora del 25/10", zone: "Europe/Madrid", actionDate: time.Date(2026, 10, 22, 22, 0, 0, 0, time.UTC), now: time.Date(2026, 10, 26, 10, 0, 0, 0, time.UTC), wantKind: WaitingStale, wantDays: 3},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			loc := mustLoad(t, tt.zone)
			kind, days := ScheduledKind(LocalDate(tt.actionDate, loc), LocalDate(tt.now, loc))
			if kind != tt.wantKind || days != tt.wantDays {
				t.Fatalf("ScheduledKind = %q, %d; want %q, %d (acción %s, hoy %s)", kind, days, tt.wantKind, tt.wantDays, LocalDate(tt.actionDate, loc), LocalDate(tt.now, loc))
			}
		})
	}
}
