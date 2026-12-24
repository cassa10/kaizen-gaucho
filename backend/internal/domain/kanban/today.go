package kanban

import (
	"fmt"
	"sort"
	"time"

	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/inbox"
)

// Estados de vencimiento de una acción de "Para hoy" (ADR-0011). La vista solo trae fechas <= hoy, así que "upcoming" no aparece aquí.
const (
	DueNone    = "none"
	DueOverdue = "overdue"
)

// TodayAction es una Acción Siguiente de "Para hoy": la del Kanban (inbox.NextAction, con su ActionDate) más su vencimiento. DueStatus lo pone el app.
type TodayAction struct {
	inbox.NextAction
	DueStatus string
}

// TodayView es la vista "Para hoy": la fecha local del usuario, sus acciones y Recordatorios / En Espera de hoy y de mañana (RN-38), ya ordenadas.
type TodayView struct {
	Date    string // AAAA-MM-DD
	Actions []TodayAction
	Waiting []WaitingItem
	// WaitingTomorrow son los recordatorios y delegadas con fecha de mañana.
	WaitingTomorrow []WaitingItem
}

// LocalDate devuelve la fecha de calendario AAAA-MM-DD de now en la zona loc. Ese formato se compara en orden cronológico como string.
func LocalDate(now time.Time, loc *time.Location) string {
	return now.In(loc).Format(time.DateOnly)
}

// Tomorrow devuelve el día siguiente al de now en loc. Suma sobre la fecha de calendario en UTC, no sobre el instante: el cambio horario no mueve el día.
func Tomorrow(now time.Time, loc *time.Location) string {
	y, m, d := now.In(loc).Date()
	return time.Date(y, m, d+1, 0, 0, 0, 0, time.UTC).Format(time.DateOnly)
}

// DueStatus dice si una acción con fecha actionDate (nil si no tiene) está vencida respecto de today, la fecha local en loc. Una fecha de hoy o futura no está vencida: none.
func DueStatus(actionDate *time.Time, today string, loc *time.Location) string {
	if actionDate != nil && LocalDate(*actionDate, loc) < today {
		return DueOverdue
	}
	return DueNone
}

// StartOfDay devuelve el instante más temprano cuya fecha local en loc es day (AAAA-MM-DD), o error si loc no tiene ese día. No usa time.Date: si la medianoche no existe o se repite por el horario de verano, time.Date no define cuál instante elegir.
func StartOfDay(day string, loc *time.Location) (time.Time, error) {
	midnight, err := time.Parse(time.DateOnly, day)
	if err != nil {
		return time.Time{}, err
	}
	want := dayKey(midnight.Date())
	// Ventana de ±36 h: cubre cualquier offset real, así el día local queda adentro.
	lo, hi := midnight.Add(-36*time.Hour), midnight.Add(36*time.Hour)
	onOrAfter := func(t time.Time) bool { return dayKey(t.In(loc).Date()) >= want }
	noDay := fmt.Errorf("kanban: la zona %s no incluye el día %s", loc, day)
	if onOrAfter(lo) || !onOrAfter(hi) {
		return time.Time{}, noDay
	}
	secs := sort.Search(int(hi.Sub(lo)/time.Second), func(i int) bool {
		return onOrAfter(lo.Add(time.Duration(i) * time.Second))
	})
	start := lo.Add(time.Duration(secs) * time.Second)
	// Si la zona salteó el día entero, el primer instante de después cae en otro día.
	if dayKey(start.In(loc).Date()) != want {
		return time.Time{}, noDay
	}
	return start, nil
}

// dayKey codifica una fecha de calendario como AAAAMMDD. Ordena bien cualquier año; el texto no (10000-01-01 sortea antes que 9999-12-31).
func dayKey(y int, m time.Month, d int) int {
	return y*10000 + int(m)*100 + d
}

// StaleDays es desde cuántos días de atraso una acción con fecha pasa a "estancada" en En Espera (RN-38).
const StaleDays = 3

// weekDay parsea una fecha AAAA-MM-DD en UTC. Las fechas salen de LocalDate, siempre válidas, así que no hay error que manejar.
func weekDay(day string) time.Time {
	t, _ := time.Parse(time.DateOnly, day)
	return t
}

// WeekStart devuelve el lunes de la semana de day (AAAA-MM-DD). La semana va de lunes a domingo (RN-38).
func WeekStart(day string) string {
	t := weekDay(day)
	sinceMonday := (int(t.Weekday()) + 6) % 7 // domingo (0) es el 6
	return t.AddDate(0, 0, -sinceMonday).Format(time.DateOnly)
}

// NextWeekStart devuelve el lunes siguiente al de la semana de day: el corte, exclusivo, de la semana en curso.
func NextWeekStart(day string) string {
	return weekDay(WeekStart(day)).AddDate(0, 0, 7).Format(time.DateOnly)
}

// DaysBetween cuenta los días de calendario de from a to (AAAA-MM-DD). Se calcula sobre fechas en UTC, no sobre instantes: el cambio horario no mueve la cuenta.
func DaysBetween(from, to string) int {
	return int(weekDay(to).Sub(weekDay(from)) / (24 * time.Hour))
}

// ScheduledKind clasifica una acción con fecha local actionDay en En Espera respecto de today: WaitingStale con 3 días o más de atraso (y los días pendientes), WaitingWeek si cae en la semana en curso y no está estancada; si no, "". Estancada gana.
func ScheduledKind(actionDay, today string) (kind string, daysPending int) {
	days := DaysBetween(actionDay, today)
	if days >= StaleDays {
		return WaitingStale, days
	}
	if actionDay >= WeekStart(today) && actionDay < NextWeekStart(today) {
		return WaitingWeek, 0
	}
	return "", 0
}
