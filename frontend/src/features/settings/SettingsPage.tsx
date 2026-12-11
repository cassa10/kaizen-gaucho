import { useId, useState } from "react";
import { strings } from "../../shared/lib/i18n";
import { useMe } from "../auth/queries";
import { HttpError } from "../inbox/queries";
import { useSegments } from "../kanban/queries";
import { useSettings, useUpdateSettings, useUpdateTimezone, type UserSettings } from "./queries";
import "./SettingsPage.css";

// Lunes primero. El valor es el día de time.Weekday: 0 domingo.
const WEEKDAY_ORDER = [1, 2, 3, 4, 5, 6, 0];
const ZONES = Intl.supportedValuesOf("timeZone");

/** Zona horaria y preferencias de la cuenta. Cada formulario se monta con sus datos ya cargados. */
export function SettingsPage() {
  const me = useMe();
  const settings = useSettings();
  const loading = me.isPending || settings.isPending;
  const loadFailed = me.isError || settings.isError;

  return (
    <div className="settings">
      <h1 className="settings-title">{strings.settings.title}</h1>
      {loading && !loadFailed && <p role="status">{strings.settings.loading}</p>}
      {loadFailed && (
        <p role="alert" className="settings-error">
          {strings.settings.loadError}
        </p>
      )}
      {me.data && <TimezoneForm timezone={me.data.timezone} />}
      {settings.data && <PreferencesForm settings={settings.data} />}
    </div>
  );
}

function TimezoneForm({ timezone }: { timezone: string }) {
  const id = useId();
  const [zone, setZone] = useState(timezone);
  const save = useUpdateTimezone();
  // Si la zona de la cuenta no está en la lista del navegador, se suma para no mostrar otra en silencio.
  const zones = ZONES.includes(timezone) ? ZONES : [timezone, ...ZONES];
  const fields: Partial<Record<string, string>> =
    save.error instanceof HttpError ? save.error.fields : {};

  return (
    <form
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
        {save.isError ? strings.settings.errors.timezone : ""}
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
  const segments = useSegments();
  const save = useUpdateSettings();
  const [segmentId, setSegmentId] = useState(settings.default_segment_id ?? "");
  const [weekday, setWeekday] = useState(
    settings.weekly_review ? String(settings.weekly_review.weekday) : "",
  );
  const [time, setTime] = useState(settings.weekly_review?.time ?? "");
  const [notebooklmUrl, setNotebooklmUrl] = useState(settings.notebooklm_url ?? "");
  // Día y hora van juntos (RN-39): con día elegido, la hora es obligatoria.
  const incomplete = weekday !== "" && time === "";
  const fields: Partial<Record<string, string>> =
    save.error instanceof HttpError ? save.error.fields : {};

  function submit() {
    if (incomplete || save.isPending) return;
    // Siempre las tres: sin segmento, sin revisión o sin enlace van como null.
    save.mutate({
      default_segment_id: segmentId || null,
      weekly_review: weekday === "" ? null : { weekday: Number(weekday), time },
      notebooklm_url: notebooklmUrl || null,
    });
  }

  return (
    <form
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
          aria-invalid={fields.default_segment_id !== undefined}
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
          {fields.default_segment_id}
        </p>
      </div>
      <fieldset className="settings-group" aria-describedby={`${id}-review-error`}>
        <legend>{strings.settings.preferences.weeklyReview}</legend>
        <div className="settings-field">
          <label htmlFor={`${id}-weekday`}>{strings.settings.preferences.weekday}</label>
          <select
            id={`${id}-weekday`}
            value={weekday}
            aria-invalid={fields["weekly_review.weekday"] !== undefined}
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
            {fields["weekly_review.weekday"]}
          </p>
        </div>
        <div className="settings-field">
          <label htmlFor={`${id}-time`}>{strings.settings.preferences.time}</label>
          <input
            id={`${id}-time`}
            type="time"
            required={weekday !== ""}
            value={time}
            aria-invalid={fields["weekly_review.time"] !== undefined}
            aria-describedby={`${id}-time-error`}
            onChange={(event) => {
              setTime(event.target.value);
            }}
          />
          <p id={`${id}-time-error`} className="settings-error">
            {fields["weekly_review.time"]}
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
        {save.isError ? strings.settings.errors.preferences : ""}
      </p>
      <p role="status">{save.isSuccess ? strings.settings.preferences.saved : ""}</p>
      <button type="submit" className="settings-primary" disabled={incomplete || save.isPending}>
        {save.isPending ? strings.inbox.saving : strings.inbox.save}
      </button>
    </form>
  );
}
