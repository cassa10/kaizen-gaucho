import { SettingsGroup } from "./SettingsGroup";
import { useId, useRef, useState } from "react";
import { classifyError } from "../../shared/lib/classifyError";
import { strings } from "../../shared/lib/i18n";
import { useMe } from "../auth/queries";
import { keepFocus, urlError } from "../learning/fields";
import { HttpError } from "../inbox/queries";
import { useSegments } from "../kanban/queries";
import {
  useSettings,
  useUpdateSettings,
  useUpdateTimezone,
  type UserSettings,
  type UserSettingsInput,
} from "./queries";
import { ContextsSection } from "./ContextsSection";
import { SegmentsSection } from "./SegmentsSection";
import { useFocusInvalid } from "./useFocusInvalid";
import { useErrorDialog } from "../../shared/ui/ErrorDialog";
import { Icon } from "../../shared/ui/Icon";
import { Notice } from "../../shared/ui/Notice";
import { SlowNotice, Spinner } from "../../shared/ui/Pending";
import { Skeleton } from "../../shared/ui/Skeleton";
import { ThemePicker } from "../../shared/ui/ThemePicker";
import "./SettingsPage.css";

// Lunes primero. El valor es el día de time.Weekday: 0 domingo.
const WEEKDAY_ORDER = [1, 2, 3, 4, 5, 6, 0];
// Del 1 al 28 para que el día exista en todos los meses (RN-58).
const MONTH_DAYS = Array.from({ length: 28 }, (_, index) => index + 1);
// Algunos navegadores solo enumeran el alias America/Buenos_Aires.
const ZONES = [
  ...new Set([...Intl.supportedValuesOf("timeZone"), "America/Argentina/Buenos_Aires"]),
].sort();
// 404 cuando el segmento por defecto no existe o es de otro usuario (RN-19).
const SEGMENT_NOT_FOUND_CODE = "segment-not-found";
// 422 cuando el plan de hoy o el de mañana tiene más secundarias que el máximo pedido (no guarda nada).
const PLAN_EXCEEDS_CODE = "plan-exceeds-max-secondaries";

type MonthlyReview = NonNullable<UserSettings["monthly_review"]>;

/** Valor del select de la revisión mensual: "" sin definir, "day:N", "last_weekday:N" (N como time.Weekday) o "last_day". */
function monthlyValue(review: UserSettings["monthly_review"]): string {
  if (!review) return "";
  if (review.kind === "day") return `day:${String(review.day)}`;
  if (review.kind === "last_weekday") return `last_weekday:${String(review.weekday)}`;
  return "last_day";
}

/** Arma la revisión mensual del PUT con el valor del select y la hora; sin valor, null. */
function monthlyReviewOf(value: string, time: string): MonthlyReview | null {
  const [kind, number] = value.split(":");
  if (kind === "day") return { kind, day: Number(number), time };
  if (kind === "last_weekday") return { kind, weekday: Number(number), time };
  if (kind === "last_day") return { kind, time };
  return null;
}

/** RN-40: las reglas de urlError, pero acá el servidor solo acepta https. */
function notebooklmUrlError(value: string) {
  const error = urlError(value);
  const url = value.trim();
  const notHttps = !error && url !== "" && !/^https:/i.test(url);
  return notHttps || error === strings.readings.urlError
    ? strings.settings.preferences.notebooklmUrlHttps
    : error;
}

function accountDate(timeZone: string) {
  try {
    return new Intl.DateTimeFormat("es-AR", { dateStyle: "full", timeZone }).format();
  } catch {
    // Una zona desconocida para el navegador sigue disponible en el selector.
    return null;
  }
}

/** Zona horaria y preferencias de la cuenta. Cada formulario se monta con sus datos ya cargados. */
export function SettingsPage() {
  const me = useMe();
  const settings = useSettings();
  const loading = me.isPending || settings.isPending;

  return (
    <div className="settings">
      <header className="settings-header">
        <h1>{strings.settings.title}</h1>
        {me.data && <p>{accountDate(me.data.timezone)}</p>}
      </header>
      <div className="settings-banner" aria-hidden="true" />
      {loading && <Skeleton label={strings.settings.loading} rows={3} />}
      <div className="settings-columns">
        <div className="settings-left">
          <SettingsGroup title={strings.settings.preferences.title} initiallyOpen={false}>
            <ThemePicker />
            {me.data && settings.data && (
              <PreferencesForm timezone={me.data.timezone} settings={settings.data} />
            )}
          </SettingsGroup>
          {settings.data && <SegmentsSection />}
        </div>
        {settings.data && <ContextsSection />}
      </div>
    </div>
  );
}

/** Nombres de los campos con mensaje, separados por coma. Vacío si ninguno lo tiene. */
function namesOf(entries: [string, string | undefined][]): string {
  return entries
    .filter(([, message]) => message !== undefined)
    .map(([name]) => name)
    .join(", ");
}

/** Aviso de un guardado fallido: nombra los campos inválidos; sin ninguno, el aviso genérico. */
function failureText(failed: boolean, names: string, generic: string): string {
  if (!failed) return "";
  return names === "" ? generic : strings.settings.errors.invalid(names);
}

function PreferencesForm({ settings, timezone }: { settings: UserSettings; timezone: string }) {
  const [zone, setZone] = useState(timezone);
  const zones = ZONES.includes(timezone) ? ZONES : [timezone, ...ZONES];
  const zoneSave = useUpdateTimezone();
  const zoneError =
    zoneSave.error instanceof HttpError ? zoneSave.error.fields.timezone : undefined;
  const id = useId();
  const formRef = useRef<HTMLFormElement>(null);
  const segments = useSegments();
  const save = useUpdateSettings();
  const showError = useErrorDialog();
  const [segmentId, setSegmentId] = useState(settings.default_segment_id ?? "");
  const [serverSegmentId, setServerSegmentId] = useState(settings.default_segment_id);
  // Si el servidor cambia el segmento por defecto (p. ej. al borrarlo, RN-41), el select lo sigue.
  if (settings.default_segment_id !== serverSegmentId) {
    setServerSegmentId(settings.default_segment_id);
    setSegmentId(settings.default_segment_id ?? "");
  }
  const [weekday, setWeekday] = useState(
    settings.weekly_review ? String(settings.weekly_review.weekday) : "",
  );
  const [time, setTime] = useState(settings.weekly_review?.time ?? "");
  const [monthly, setMonthly] = useState(monthlyValue(settings.monthly_review));
  const [monthlyTime, setMonthlyTime] = useState(settings.monthly_review?.time ?? "");
  const [notebooklmUrl, setNotebooklmUrl] = useState(settings.notebooklm_url ?? "");
  const [notebooklmTouched, setNotebooklmTouched] = useState(false);
  const notebooklmInput = useRef<HTMLInputElement>(null);
  const [maxSecondaries, setMaxSecondaries] = useState(String(settings.max_secondaries));
  const [history, setHistory] = useState(String(settings.review_history_weeks));
  useFocusInvalid(formRef, zoneSave.error ?? save.error);
  const pending = zoneSave.isPending || save.isPending;
  // Qué se muestra lo decide classifyError: "modal" va al diálogo, "form" al resumen en rojo y "warning" (401, 429) a un aviso amarillo.
  const saveInfo = save.error ? classifyError(save.error) : undefined;
  const zoneInfo = zoneSave.error ? classifyError(zoneSave.error) : undefined;
  const zoneFormFailed = zoneInfo?.display === "form";
  const warning = [saveInfo, zoneInfo].find((info) => info?.display === "warning");
  // Día y hora van juntos (RN-39): sin el que falta no se guarda, y el campo lo dice.
  const dayMissing = weekday === "" && time !== "";
  const hourMissing = weekday !== "" && time === "";
  // Lo mismo para la revisión mensual (RN-58).
  const monthlyDayMissing = monthly === "" && monthlyTime !== "";
  const monthlyHourMissing = monthly !== "" && monthlyTime === "";
  const weeks = Number(history);
  const invalidHistory = !Number.isInteger(weeks) || weeks < 1 || weeks > 20;
  const max = Number(maxSecondaries);
  const invalidMax = maxSecondaries === "" || !Number.isInteger(max) || max < 0 || max > 25;
  const incomplete =
    dayMissing ||
    hourMissing ||
    monthlyDayMissing ||
    monthlyHourMissing ||
    invalidMax ||
    invalidHistory;
  const fields: Partial<Record<string, string>> =
    save.error instanceof HttpError ? save.error.fields : {};
  const invalidNotebooklmUrl = notebooklmUrlError(notebooklmUrl);
  const shownNotebooklmError =
    (notebooklmTouched ? invalidNotebooklmUrl : undefined) ?? fields.notebooklm_url;
  const segmentGone =
    save.error instanceof HttpError && save.error.code === SEGMENT_NOT_FOUND_CODE
      ? strings.settings.errors.segmentGone
      : undefined;
  const segmentError = fields.default_segment_id ?? segmentGone;
  const planExceeds =
    save.error instanceof HttpError && save.error.code === PLAN_EXCEEDS_CODE
      ? strings.settings.errors.planExceedsMaxSecondaries
      : undefined;
  const maxSecondariesError = invalidMax
    ? strings.settings.preferences.maxError
    : (fields.max_secondaries ?? planExceeds);
  const historyError = invalidHistory
    ? strings.settings.preferences.historyError
    : fields.review_history_weeks;
  const weekdayError =
    fields["weekly_review.weekday"] ??
    (dayMissing ? strings.settings.preferences.dayRequired : undefined);
  const timeError =
    fields["weekly_review.time"] ??
    (hourMissing ? strings.settings.preferences.hourRequired : undefined);
  // El select del día elige el tipo y su día: los errores de kind, day y weekday caen ahí.
  const monthlyDayError =
    fields["monthly_review.kind"] ??
    fields["monthly_review.day"] ??
    fields["monthly_review.weekday"] ??
    (monthlyDayMissing ? strings.settings.preferences.monthlyDayRequired : undefined);
  const monthlyTimeError =
    fields["monthly_review.time"] ??
    (monthlyHourMissing ? strings.settings.preferences.monthlyHourRequired : undefined);
  const names = namesOf([
    [strings.settings.timezone.label, zoneError],
    [strings.settings.preferences.defaultSegment, segmentError],
    [strings.settings.preferences.maxSecondaries, maxSecondariesError],
    [strings.settings.preferences.weeklyReview, fields.weekly_review],
    [strings.settings.preferences.weekday, weekdayError],
    [strings.settings.preferences.time, timeError],
    [
      strings.settings.preferences.monthlyReview,
      fields.monthly_review ?? monthlyDayError ?? monthlyTimeError,
    ],
    [strings.settings.preferences.history, historyError],
    [strings.settings.preferences.notebooklmUrl, shownNotebooklmError],
  ]);

  // Con la zona guardada y las preferencias rechazadas, el resumen lo dice aunque el diálogo también esté abierto.
  const summary =
    zoneSave.isSuccess && save.isError
      ? strings.settings.preferences.partial
      : failureText(
          saveInfo?.display === "form" || zoneFormFailed,
          names,
          zoneFormFailed ? strings.settings.errors.timezone : strings.settings.errors.preferences,
        );

  function failed(error: unknown, retry: () => Promise<unknown>) {
    showError(error, { title: strings.settings.errors.saveTitle, retry });
  }

  // mutateAsync y no mutate con onError: los callbacks de mutate no corren si la persona ya se fue de la pantalla, y el diálogo tiene que abrirse igual.
  // Reintentar repite solo este PUT: una zona ya guardada no se vuelve a mandar.
  function putSettings(body: UserSettingsInput) {
    const run = () => save.mutateAsync(body);
    run().catch((error: unknown) => {
      failed(error, run);
    });
  }

  function submit() {
    if (incomplete || pending) return;
    if (invalidNotebooklmUrl) {
      setNotebooklmTouched(true);
      notebooklmInput.current?.focus();
      return;
    }
    const body = {
      default_segment_id: segmentId || null,
      weekly_review: weekday === "" ? null : { weekday: Number(weekday), time },
      monthly_review: monthlyReviewOf(monthly, monthlyTime),
      notebooklm_url: notebooklmUrl.trim() || null,
      max_secondaries: max,
      review_history_weeks: weeks,
    };
    if (zone === timezone) {
      putSettings(body);
      return;
    }
    // El máximo se valida contra hoy y mañana en la zona nueva.
    const changed =
      body.default_segment_id !== settings.default_segment_id ||
      body.weekly_review?.weekday !== settings.weekly_review?.weekday ||
      body.weekly_review?.time !== settings.weekly_review?.time ||
      monthly !== monthlyValue(settings.monthly_review) ||
      body.monthly_review?.time !== settings.monthly_review?.time ||
      body.notebooklm_url !== settings.notebooklm_url ||
      max !== settings.max_secondaries ||
      weeks !== settings.review_history_weeks;
    // Reintentar una zona fallida repite el flujo entero; con la zona guardada, un fallo del resto se reintenta aparte (putSettings).
    const run = () =>
      zoneSave.mutateAsync(zone).then(() => {
        if (changed) putSettings(body);
      });
    run().catch((error: unknown) => {
      failed(error, run);
    });
  }

  return (
    <>
      <form
        ref={formRef}
        className="settings-form"
        onSubmit={(event) => {
          event.preventDefault();
          submit();
        }}
        onChange={() => {
          if (!pending) {
            zoneSave.reset();
            save.reset();
          }
        }}
      >
        {/* aria-busy en el fieldset y no en el form: las regiones en vivo del formulario no pueden quedar bajo un aria-busy. */}
        <fieldset className="settings-inputs" disabled={pending} aria-busy={pending}>
          <div className="settings-field">
            <label htmlFor={`${id}-zone`}>{strings.settings.timezone.label}</label>
            <select
              id={`${id}-zone`}
              value={zone}
              aria-invalid={zoneError !== undefined}
              aria-describedby={`${id}-zone-error`}
              onChange={(event) => {
                setZone(event.target.value);
              }}
            >
              {zones.map((name) => (
                <option key={name} value={name}>
                  {name}
                </option>
              ))}
            </select>
            <p id={`${id}-zone-error`} className="settings-error">
              {zoneError}
            </p>
          </div>
          <div className="settings-field">
            <label htmlFor={`${id}-segment`}>{strings.settings.preferences.defaultSegment}</label>
            <select
              id={`${id}-segment`}
              value={segmentId}
              aria-invalid={segmentError !== undefined}
              aria-describedby={`${id}-segment-error`}
              onChange={(event) => {
                setSegmentId(event.target.value);
              }}
            >
              <option value="">{strings.settings.preferences.noDefaultSegment}</option>
              {segments.data?.map((segment) => (
                <option key={segment.id} value={segment.id}>
                  {segment.name}
                </option>
              ))}
            </select>
            <p id={`${id}-segment-error`} className="settings-error">
              {segmentError}
            </p>
          </div>
          <div className="settings-field">
            <label htmlFor={`${id}-max-secondaries`}>
              {strings.settings.preferences.maxSecondaries}
            </label>
            <input
              id={`${id}-max-secondaries`}
              type="number"
              required
              min={0}
              max={25}
              step={1}
              value={maxSecondaries}
              aria-invalid={maxSecondariesError !== undefined}
              aria-describedby={`${id}-max-secondaries-error`}
              onChange={(event) => {
                setMaxSecondaries(event.target.value);
              }}
            />
            <p id={`${id}-max-secondaries-error`} className="settings-error">
              {maxSecondariesError}
            </p>
          </div>
          <fieldset className="settings-group" aria-describedby={`${id}-review-error`}>
            <legend>{strings.settings.preferences.weeklyReview}</legend>
            <div className="settings-field">
              <label htmlFor={`${id}-weekday`}>{strings.settings.preferences.weekday}</label>
              <select
                id={`${id}-weekday`}
                value={weekday}
                aria-invalid={weekdayError !== undefined}
                aria-describedby={`${id}-weekday-error`}
                onChange={(event) => {
                  setWeekday(event.target.value);
                }}
              >
                <option value="">{strings.settings.preferences.noWeeklyReview}</option>
                {WEEKDAY_ORDER.map((day) => (
                  <option key={day} value={String(day)}>
                    {strings.settings.weekdays[day]}
                  </option>
                ))}
              </select>
              <p id={`${id}-weekday-error`} className="settings-error">
                {weekdayError}
              </p>
            </div>
            <div className="settings-field">
              <label htmlFor={`${id}-time`}>{strings.settings.preferences.time}</label>
              <input
                id={`${id}-time`}
                type="time"
                required={weekday !== ""}
                value={time}
                aria-invalid={timeError !== undefined}
                aria-describedby={`${id}-time-error`}
                onChange={(event) => {
                  setTime(event.target.value);
                }}
              />
              <p id={`${id}-time-error`} className="settings-error">
                {timeError}
              </p>
            </div>
            <div className="settings-field settings-history">
              <label htmlFor={`${id}-history`}>{strings.settings.preferences.history}</label>
              <input
                id={`${id}-history`}
                type="number"
                min={1}
                max={20}
                required
                step={1}
                value={history}
                aria-invalid={historyError !== undefined}
                aria-describedby={`${id}-history-error ${id}-history-help`}
                onChange={(event) => {
                  setHistory(event.target.value);
                }}
              />
              <p className="settings-error" id={`${id}-history-error`}>
                {historyError}
              </p>
              <p className="settings-help" id={`${id}-history-help`}>
                {strings.settings.preferences.historyHelp}
              </p>
            </div>
            <p id={`${id}-review-error`} className="settings-error">
              {fields.weekly_review}
            </p>
          </fieldset>
          <fieldset
            className="settings-group"
            aria-describedby={`${id}-monthly-error ${id}-monthly-help`}
          >
            <legend>{strings.settings.preferences.monthlyReview}</legend>
            <div className="settings-field">
              <label htmlFor={`${id}-monthly-day`}>
                {strings.settings.preferences.monthlyDayLabel}
              </label>
              <select
                id={`${id}-monthly-day`}
                value={monthly}
                aria-invalid={monthlyDayError !== undefined}
                aria-describedby={`${id}-monthly-day-error`}
                onChange={(event) => {
                  setMonthly(event.target.value);
                }}
              >
                <option value="">{strings.settings.preferences.noMonthlyReview}</option>
                <optgroup label={strings.settings.preferences.monthlyDayGroup}>
                  {MONTH_DAYS.map((day) => (
                    <option key={day} value={`day:${String(day)}`}>
                      {strings.settings.preferences.monthlyDay(day)}
                    </option>
                  ))}
                </optgroup>
                <optgroup label={strings.settings.preferences.monthEndGroup}>
                  <option value="last_day">{strings.settings.preferences.lastDay}</option>
                  {WEEKDAY_ORDER.map((day) => (
                    <option key={day} value={`last_weekday:${String(day)}`}>
                      {strings.settings.preferences.lastWeekday(strings.settings.weekdays[day])}
                    </option>
                  ))}
                </optgroup>
              </select>
              <p id={`${id}-monthly-day-error`} className="settings-error">
                {monthlyDayError}
              </p>
            </div>
            <div className="settings-field">
              <label htmlFor={`${id}-monthly-time`}>{strings.settings.preferences.time}</label>
              <input
                id={`${id}-monthly-time`}
                type="time"
                required={monthly !== ""}
                value={monthlyTime}
                aria-invalid={monthlyTimeError !== undefined}
                aria-describedby={`${id}-monthly-time-error`}
                onChange={(event) => {
                  setMonthlyTime(event.target.value);
                }}
              />
              <p id={`${id}-monthly-time-error`} className="settings-error">
                {monthlyTimeError}
              </p>
            </div>
            <p id={`${id}-monthly-help`} className="settings-help">
              {strings.settings.preferences.monthlyHelp}
            </p>
            <p id={`${id}-monthly-error`} className="settings-error">
              {fields.monthly_review}
            </p>
          </fieldset>
          <div className="settings-field">
            <label htmlFor={`${id}-notebooklm`}>{strings.settings.preferences.notebooklmUrl}</label>
            {/* type="text": con type="url" el globo nativo taparía nuestro mensaje. */}
            <input
              ref={notebooklmInput}
              id={`${id}-notebooklm`}
              type="text"
              inputMode="url"
              autoComplete="off"
              value={notebooklmUrl}
              aria-invalid={shownNotebooklmError !== undefined}
              aria-describedby={`${id}-notebooklm-error`}
              onChange={(event) => {
                setNotebooklmUrl(event.target.value);
              }}
              onBlur={() => {
                setNotebooklmTouched(true);
              }}
            />
            {/* aria-live: al guardar con Enter el foco ya está en el campo y el error no se anunciaría. */}
            <p id={`${id}-notebooklm-error`} className="settings-error" aria-live="polite">
              {shownNotebooklmError}
            </p>
          </div>
        </fieldset>
        {/* Contenedores siempre montados: los lectores de pantalla anuncian el texto que se agrega. */}
        <p role="alert" className="settings-error">
          {summary !== "" && (
            <>
              <Icon name="overdue" />
              {summary}
            </>
          )}
        </p>
        {warning && <Notice role="alert">{warning.message}</Notice>}
        <p role="status">
          {save.isSuccess
            ? strings.settings.preferences.saved
            : zoneSave.isSuccess && save.isIdle
              ? strings.settings.timezone.saved
              : ""}
        </p>
        <button
          type="submit"
          className="settings-primary"
          // Solo con el enlace inválido: el error del blur correría el botón y se perdería el clic. Si se envía, el foco tiene que quedar acá para volver al cerrar el diálogo de error.
          onMouseDown={invalidNotebooklmUrl ? keepFocus : undefined}
          disabled={incomplete || pending}
          aria-busy={pending}
          aria-describedby={`${id}-help`}
        >
          {pending && <Spinner />}
          {pending ? strings.inbox.saving : strings.inbox.save}
        </button>
        <p id={`${id}-help`} className="settings-help">
          {dayMissing || hourMissing || monthlyDayMissing || monthlyHourMissing
            ? strings.settings.preferences.incomplete
            : ""}
        </p>
      </form>
      <SlowNotice pending={pending} />
    </>
  );
}
