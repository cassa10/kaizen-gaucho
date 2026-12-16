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
const ZONES = Intl.supportedValuesOf("timeZone");
// 404 cuando el segmento por defecto no existe o es de otro usuario (RN-19).
const SEGMENT_NOT_FOUND_CODE = "segment-not-found";
// 422 cuando el plan de hoy o el de mañana tiene más secundarias que el máximo pedido (no guarda nada).
const PLAN_EXCEEDS_CODE = "plan-exceeds-max-secondaries";

/** Zona horaria y preferencias de la cuenta. Cada formulario se monta con sus datos ya cargados. */
export function SettingsPage() {
  const me = useMe();
  const settings = useSettings();
  const loading = me.isPending || settings.isPending;
  const loadFailed = me.isError || settings.isError;

  return (
    <div className="settings">
      <h1 className="settings-title">{strings.settings.title}</h1>
      <ThemePicker />
      {loading && !loadFailed && <p role="status">{strings.settings.loading}</p>}
      {loadFailed && (
        <p role="alert" className="settings-error">
          {strings.settings.loadError}
        </p>
      )}
      {me.data && <TimezoneForm timezone={me.data.timezone} />}
      {settings.data && <SegmentsSection />}
      {settings.data && <ContextsSection />}
      {settings.data && <PreferencesForm settings={settings.data} />}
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

function TimezoneForm({ timezone }: { timezone: string }) {
  const id = useId();
  const formRef = useRef<HTMLFormElement>(null);
  const [zone, setZone] = useState(timezone);
  const save = useUpdateTimezone();
  useFocusInvalid(formRef, save.error);
  // Si la zona de la cuenta no está en la lista del navegador, se suma para no mostrar otra en silencio.
  const zones = ZONES.includes(timezone) ? ZONES : [timezone, ...ZONES];
  const fields: Partial<Record<string, string>> =
    save.error instanceof HttpError ? save.error.fields : {};

  return (
    <form
      ref={formRef}
      className="settings-section"
      onSubmit={(event) => {
        event.preventDefault();
        if (!save.isPending) save.mutate(zone);
      }}
      onChange={() => {
        if (save.isError) save.reset();
      }}
    >
      <h2 className="settings-heading">{strings.settings.timezone.title}</h2>
      <div className="settings-field">
        <label htmlFor={`${id}-zone`}>{strings.settings.timezone.label}</label>
        <select
          id={`${id}-zone`}
          value={zone}
          aria-invalid={fields.timezone !== undefined}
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
          {fields.timezone}
        </p>
      </div>
      {/* Contenedores siempre montados: los lectores de pantalla anuncian el texto que se agrega. */}
      <p role="alert" className="settings-error">
        {failureText(
          save.isError,
          namesOf([[strings.settings.timezone.label, fields.timezone]]),
          strings.settings.errors.timezone,
        )}
      </p>
      <p role="status">{save.isSuccess ? strings.settings.timezone.saved : ""}</p>
      <button type="submit" className="settings-primary" disabled={save.isPending}>
        {save.isPending ? strings.inbox.saving : strings.inbox.save}
      </button>
    </form>
  );
}

function PreferencesForm({ settings }: { settings: UserSettings }) {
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
  useFocusInvalid(formRef, save.error);
  // Día y hora van juntos (RN-39): sin el que falta no se guarda, y el campo lo dice.
  const dayMissing = weekday === "" && time !== "";
  const hourMissing = weekday !== "" && time === "";
  // Un máximo vacío no es 0: sin número no se guarda.
  const maxMissing = maxSecondaries === "";
  const incomplete = dayMissing || hourMissing || maxMissing;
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
  const maxSecondariesError = fields.max_secondaries ?? planExceeds;
  const weekdayError =
    fields["weekly_review.weekday"] ??
    (dayMissing ? strings.settings.preferences.dayRequired : undefined);
  const timeError =
    fields["weekly_review.time"] ??
    (hourMissing ? strings.settings.preferences.hourRequired : undefined);
  const names = namesOf([
    [strings.settings.preferences.defaultSegment, segmentError],
    [strings.settings.preferences.maxSecondaries, maxSecondariesError],
    [strings.settings.preferences.weeklyReview, fields.weekly_review],
    [strings.settings.preferences.weekday, weekdayError],
    [strings.settings.preferences.time, timeError],
    [strings.settings.preferences.notebooklmUrl, fields.notebooklm_url],
  ]);

  function submit() {
    if (incomplete || save.isPending) return;
    // Siempre las cuatro: sin segmento, sin revisión o sin enlace van como null.
    save.mutate({
      default_segment_id: segmentId || null,
      weekly_review: weekday === "" ? null : { weekday: Number(weekday), time },
      notebooklm_url: notebooklmUrl || null,
      max_secondaries: Number(maxSecondaries),
    });
  }

  return (
    <form
      ref={formRef}
      className="settings-section"
      onSubmit={(event) => {
        event.preventDefault();
        submit();
      }}
      onChange={() => {
        if (save.isError) save.reset();
      }}
    >
      <h2 className="settings-heading">{strings.settings.preferences.title}</h2>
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
      {/* Contenedores siempre montados: los lectores de pantalla anuncian el texto que se agrega. */}
      <p role="alert" className="settings-error">
        {failureText(save.isError, names, strings.settings.errors.preferences)}
      </p>
      <p role="status">{save.isSuccess ? strings.settings.preferences.saved : ""}</p>
      <button
        type="submit"
        className="settings-primary"
        disabled={incomplete || save.isPending}
        aria-describedby={`${id}-help`}
      >
        {save.isPending ? strings.inbox.saving : strings.inbox.save}
      </button>
      <p id={`${id}-help`} className="settings-help">
        {incomplete ? strings.settings.preferences.incomplete : ""}
      </p>
    </form>
  );
}
