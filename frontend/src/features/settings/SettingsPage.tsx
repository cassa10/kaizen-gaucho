import { SettingsGroup } from "./SettingsGroup";
import { useId, useRef, useState } from "react";
import { strings } from "../../shared/lib/i18n";
import { useMe } from "../auth/queries";
import { HttpError } from "../inbox/queries";
import { useSegments } from "../kanban/queries";
import { useSettings, useUpdateSettings, useUpdateTimezone, type UserSettings } from "./queries";
import { ContextsSection } from "./ContextsSection";
import { SegmentsSection } from "./SegmentsSection";
import { useFocusInvalid } from "./useFocusInvalid";
import { ThemePicker } from "../../shared/ui/ThemePicker";
import "./SettingsPage.css";

// Lunes primero. El valor es el día de time.Weekday: 0 domingo.
const WEEKDAY_ORDER = [1, 2, 3, 4, 5, 6, 0];
// Algunos navegadores solo enumeran el alias America/Buenos_Aires.
const ZONES = [
  ...new Set([...Intl.supportedValuesOf("timeZone"), "America/Argentina/Buenos_Aires"]),
].sort();
// 404 cuando el segmento por defecto no existe o es de otro usuario (RN-19).
const SEGMENT_NOT_FOUND_CODE = "segment-not-found";
// 422 cuando el plan de hoy o el de mañana tiene más secundarias que el máximo pedido (no guarda nada).
const PLAN_EXCEEDS_CODE = "plan-exceeds-max-secondaries";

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
  const loadFailed = me.isError || settings.isError;

  return (
    <div className="settings">
      <header className="settings-header">
        <h1>{strings.settings.title}</h1>
        {me.data && <p>{accountDate(me.data.timezone)}</p>}
      </header>
      {loading && !loadFailed && <p role="status">{strings.settings.loading}</p>}
      {loadFailed && (
        <p role="alert" className="settings-error">
          {strings.settings.loadError}
        </p>
      )}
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
        <div className="settings-landscape" aria-hidden="true" />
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
  const [notebooklmUrl, setNotebooklmUrl] = useState(settings.notebooklm_url ?? "");
  const [maxSecondaries, setMaxSecondaries] = useState(String(settings.max_secondaries));
  const [history, setHistory] = useState(String(settings.review_history_weeks));
  useFocusInvalid(formRef, zoneSave.error ?? save.error);
  const pending = zoneSave.isPending || save.isPending;
  // Día y hora van juntos (RN-39): sin el que falta no se guarda, y el campo lo dice.
  const dayMissing = weekday === "" && time !== "";
  const hourMissing = weekday !== "" && time === "";
  const weeks = Number(history);
  const invalidHistory = !Number.isInteger(weeks) || weeks < 1 || weeks > 20;
  const max = Number(maxSecondaries);
  const invalidMax = maxSecondaries === "" || !Number.isInteger(max) || max < 0 || max > 25;
  const incomplete = dayMissing || hourMissing || invalidMax || invalidHistory;
  const fields: Partial<Record<string, string>> =
    save.error instanceof HttpError ? save.error.fields : {};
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
  const names = namesOf([
    [strings.settings.timezone.label, zoneError],
    [strings.settings.preferences.defaultSegment, segmentError],
    [strings.settings.preferences.maxSecondaries, maxSecondariesError],
    [strings.settings.preferences.weeklyReview, fields.weekly_review],
    [strings.settings.preferences.weekday, weekdayError],
    [strings.settings.preferences.time, timeError],
    [strings.settings.preferences.history, historyError],
    [strings.settings.preferences.notebooklmUrl, fields.notebooklm_url],
  ]);

  function submit() {
    if (incomplete || pending) return;
    const body = {
      default_segment_id: segmentId || null,
      weekly_review: weekday === "" ? null : { weekday: Number(weekday), time },
      notebooklm_url: notebooklmUrl || null,
      max_secondaries: max,
      review_history_weeks: weeks,
    };
    if (zone === timezone) {
      save.mutate(body);
      return;
    }
    // El máximo se valida contra hoy y mañana en la zona nueva.
    const changed =
      body.default_segment_id !== settings.default_segment_id ||
      body.weekly_review?.weekday !== settings.weekly_review?.weekday ||
      body.weekly_review?.time !== settings.weekly_review?.time ||
      body.notebooklm_url !== settings.notebooklm_url ||
      max !== settings.max_secondaries ||
      weeks !== settings.review_history_weeks;
    zoneSave.mutate(zone, {
      onSuccess: () => {
        if (changed) save.mutate(body);
      },
    });
  }

  return (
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
      <fieldset className="settings-inputs" disabled={pending}>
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
          {segments.isError && (
            <p role="alert" className="settings-error">
              {strings.inbox.errors.segments}
            </p>
          )}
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
        <div className="settings-field">
          <label htmlFor={`${id}-notebooklm`}>{strings.settings.preferences.notebooklmUrl}</label>
          <input
            id={`${id}-notebooklm`}
            type="url"
            value={notebooklmUrl}
            aria-invalid={fields.notebooklm_url !== undefined}
            aria-describedby={`${id}-notebooklm-error`}
            onChange={(event) => {
              setNotebooklmUrl(event.target.value);
            }}
          />
          <p id={`${id}-notebooklm-error`} className="settings-error">
            {fields.notebooklm_url}
          </p>
        </div>
      </fieldset>
      {/* Contenedores siempre montados: los lectores de pantalla anuncian el texto que se agrega. */}
      <p role="alert" className="settings-error">
        {zoneSave.isSuccess && save.isError
          ? strings.settings.preferences.partial
          : failureText(
              save.isError || zoneSave.isError,
              names,
              zoneSave.isError
                ? strings.settings.errors.timezone
                : strings.settings.errors.preferences,
            )}
      </p>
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
        disabled={incomplete || pending}
        aria-describedby={`${id}-help`}
      >
        {pending ? strings.inbox.saving : strings.inbox.save}
      </button>
      <p id={`${id}-help`} className="settings-help">
        {dayMissing || hourMissing ? strings.settings.preferences.incomplete : ""}
      </p>
    </form>
  );
}
