const UNITS: [Intl.RelativeTimeFormatUnit, number][] = [
  ["day", 86_400],
  ["hour", 3_600],
  ["minute", 60],
];

const relative = new Intl.RelativeTimeFormat("es-AR", { numeric: "auto", style: "short" });

/** Antigüedad del ítem, como "Hace 2 h", "Ayer" o "Ahora". */
export function formatAge(createdAt: string, now: number = Date.now()): string {
  const seconds = (Date.parse(createdAt) - now) / 1000;
  const unit = UNITS.find(([, size]) => Math.abs(seconds) >= size);
  const text = unit
    ? relative.format(Math.round(seconds / unit[1]), unit[0])
    : relative.format(0, "second");
  return text.charAt(0).toUpperCase() + text.slice(1);
}

/** La fecha cambia a medianoche en la cuenta, aunque hayan pasado pocos minutos. */
export function formatCaptureTime(
  createdAt: string,
  timeZone: string | undefined,
  now = Date.now(),
): string {
  if (!timeZone) return formatAge(createdAt, now);
  const today = wallClock(new Date(now).toISOString(), timeZone).date;
  const { date, time } = wallClock(createdAt, timeZone);
  if (date === today) return time;
  if (date === addDays(today, -1)) return "Ayer";
  const shortDate = new Intl.DateTimeFormat("es-AR", {
    timeZone,
    day: "numeric",
    month: "short",
  }).format(Date.parse(createdAt));
  const year = date.slice(0, 4);
  return year === today.slice(0, 4) ? shortDate : `${shortDate} ${year}`;
}

/** Minutos que la zona está por delante de UTC en ese instante. Intl no da el offset: se compara su hora de pared con UTC. */
function offsetMinutes(timeZone: string, instant: number): number {
  const parts = new Intl.DateTimeFormat("en-US", {
    timeZone,
    hourCycle: "h23",
    year: "numeric",
    month: "numeric",
    day: "numeric",
    hour: "numeric",
    minute: "numeric",
    second: "numeric",
  }).formatToParts(instant);
  const field = (type: Intl.DateTimeFormatPartTypes) =>
    Number(parts.find((part) => part.type === type)?.value);
  const wall = Date.UTC(
    field("year"),
    field("month") - 1,
    field("day"),
    field("hour"),
    field("minute"),
    field("second"),
  );
  return Math.round((wall - instant) / 60_000);
}

/** Offset RFC 3339 de la zona para esa fecha y hora de pared: "-03:00", "+05:30". */
export function zoneOffset(timeZone: string, date: string, time: string): string {
  const wall = Date.parse(`${date}T${time}:00Z`);
  // Dos pasadas: si la hora cae cerca de un cambio de horario, el instante real puede tener otro offset.
  const first = offsetMinutes(timeZone, wall);
  const minutes = offsetMinutes(timeZone, wall - first * 60_000);
  const sign = minutes < 0 ? "-" : "+";
  const abs = Math.abs(minutes);
  return `${sign}${String(Math.floor(abs / 60)).padStart(2, "0")}:${String(abs % 60).padStart(2, "0")}`;
}

/** Fecha y hora en la zona de la cuenta, RFC 3339 con offset (RN-01): "2026-12-15T10:30:00-03:00". */
export function toRfc3339(date: string, time: string, timeZone: string): string {
  return `${date}T${time}:00${zoneOffset(timeZone, date, time)}`;
}

/** Inversa de toRfc3339: fecha y hora de pared del instante en esa zona, como las muestran un input date y uno time. */
export function wallClock(instant: string, timeZone: string): { date: string; time: string } {
  const ms = Date.parse(instant);
  const wall = new Date(ms + offsetMinutes(timeZone, ms) * 60_000).toISOString();
  return { date: wall.slice(0, 10), time: wall.slice(11, 16) };
}

// h23: la hora se ve en 24 h, igual que en los campos de hora.
/** Fecha y hora absolutas de un recordatorio, en la zona de la cuenta. */
export function formatWhen(reminderAt: string, timeZone: string): string {
  return new Intl.DateTimeFormat("es-AR", {
    timeZone,
    dateStyle: "medium",
    timeStyle: "short",
    hourCycle: "h23",
  }).format(Date.parse(reminderAt));
}

/** Día de calendario de un instante RFC 3339, en la zona de la cuenta. Zona o instante inválidos lanzan RangeError: no se usa UTC en su lugar. */
export function formatInstantDay(instant: string, timeZone: string): string {
  return new Intl.DateTimeFormat("es-AR", { timeZone, dateStyle: "medium" }).format(
    Date.parse(instant),
  );
}

/** Día de calendario (AAAA-MM-DD) sin hora. Va en UTC: es un día, no un instante, y ninguna zona lo debe correr. Un instante va con formatInstantDay. */
export function formatDay(day: string): string {
  return new Intl.DateTimeFormat("es-AR", { timeZone: "UTC", dateStyle: "medium" }).format(
    Date.parse(`${day}T00:00:00Z`),
  );
}

/** Suma días a una fecha AAAA-MM-DD en UTC: sin zona local ni horario de verano de por medio. */
export function addDays(date: string, days: number): string {
  const result = new Date(`${date}T00:00:00Z`);
  result.setUTCDate(result.getUTCDate() + days);
  return result.toISOString().slice(0, 10);
}
