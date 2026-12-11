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
