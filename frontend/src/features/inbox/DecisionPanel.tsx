import { useQueryClient } from "@tanstack/react-query";
import { useEffect, useRef, useState } from "react";
import { useIsDesktop } from "../../shared/lib/useIsDesktop";
import { flushSync } from "react-dom";
import { useMe } from "../auth/queries";
import {
  DELEGATE_CONTEXT_CODE,
  DelegationFields,
  isDelegationComplete,
  type Delegation,
} from "../delegation/DelegationFields";
import { NOTES_KEY, SEGMENTS_KEY, useSegments } from "../kanban/queries";
import { keepFocus, urlError } from "../learning/fields";
import { READINGS_KEY } from "../learning/readingQueries";
import { REMINDERS_KEY } from "../reminders/queries";
import { DEFAULT_WARN_BEFORE_HOURS, parseWarnBeforeHours } from "../reminders/warn";
import { useSettings } from "../settings/queries";
import { strings } from "../../shared/lib/i18n";
import { ActionError } from "../../shared/ui/ActionError";
import { ContextBadge } from "../../shared/ui/ContextBadge";
import { useErrorDialog } from "../../shared/ui/ErrorDialog";
import { Icon } from "../../shared/ui/Icon";
import { PendingFieldset, SlowNotice, Spinner } from "../../shared/ui/Pending";
import { LIST_TITLE_ID, type InboxItem } from "./InboxList";
import {
  isContextGone,
  isSegmentGone,
  processFailure,
  useContexts,
  useProcessInboxItem,
  type InboxBody,
} from "./queries";
import { toRfc3339, zoneOffset } from "./time";
import { urlFromTitle } from "./url";
import { OPTIONAL } from "../../state/optionalQuery";

type Outcome = InboxBody["outcome"];
type ProjectStatus = NonNullable<InboxBody["project_status"]>;

const OUTCOMES: Outcome[] = [
  "done_now",
  "next_action",
  "project",
  "reminder",
  "reading",
  "note",
  "discarded",
];
const outcomeIcons = {
  done_now: "review",
  next_action: "arrow",
  project: "projects",
  reminder: "reminders",
  reading: "learning",
  note: "note",
  discarded: "trash",
} as const;
const PROJECT_STATUSES: ProjectStatus[] = ["active", "future"];

interface Fields {
  // null: todavía no se eligió; rige el segmento por defecto (ver resolved en el panel).
  segmentId: string | null;
  contextId: string;
  projectStatus?: ProjectStatus;
  date: string;
  time: string;
  warn: string;
  delegation: Delegation;
  url: string;
}

// Los campos con el segmento ya resuelto: lo que se valida y se manda.
type ResolvedFields = Omit<Fields, "segmentId"> & { segmentId: string };

const EMPTY_FIELDS: Fields = {
  segmentId: null,
  contextId: "",
  date: "",
  time: "",
  warn: String(DEFAULT_WARN_BEFORE_HOURS),
  delegation: { delegatedTo: "", followUpDate: "" },
  url: "",
};

function isComplete(outcome: Outcome | null, fields: ResolvedFields, delegate: boolean): boolean {
  switch (outcome) {
    case null:
      return false;
    case "done_now":
    case "discarded":
    // El enlace es opcional; uno inválido se avisa al guardar.
    case "reading":
    case "note":
      return true;
    case "next_action":
      return (
        fields.segmentId !== "" &&
        fields.contextId !== "" &&
        (!delegate || isDelegationComplete(fields.delegation))
      );
    case "project":
      return fields.segmentId !== "" && fields.projectStatus !== undefined;
    case "reminder":
      return (
        fields.segmentId !== "" &&
        fields.contextId !== "" &&
        fields.date !== "" &&
        fields.time !== "" &&
        parseWarnBeforeHours(fields.warn) !== null
      );
  }
}

// Solo los campos del destino elegido: el API responde 422 si sobra o falta alguno (RN-01).
// Sin zona de la cuenta no hay recordatorio: no se usa la del navegador.
function buildBody(
  outcome: Outcome,
  fields: ResolvedFields,
  timeZone: string | undefined,
  delegate: boolean,
): InboxBody | null {
  switch (outcome) {
    case "done_now":
    case "discarded":
      return { outcome };
    case "reading":
    case "note": {
      const url = fields.url.trim();
      return url === "" ? { outcome } : { outcome, url };
    }
    case "next_action":
      if (!delegate) return { outcome, segment_id: fields.segmentId, context_id: fields.contextId };
      return {
        outcome,
        segment_id: fields.segmentId,
        context_id: fields.contextId,
        delegated_to: fields.delegation.delegatedTo.trim(),
        follow_up_date: fields.delegation.followUpDate,
      };
    case "project":
      return { outcome, segment_id: fields.segmentId, project_status: fields.projectStatus };
    case "reminder": {
      const warn = parseWarnBeforeHours(fields.warn);
      if (timeZone === undefined || warn === null) return null;
      return {
        outcome,
        segment_id: fields.segmentId,
        context_id: fields.contextId,
        reminder_at: toRfc3339(fields.date, fields.time, timeZone),
        warn_before_hours: warn,
      };
    }
  }
}

interface DecisionPanelProps {
  item: InboxItem | null;
  onClose: () => void;
}

/** Panel de decisión: columna en escritorio y vista propia en móvil. El padre lo remonta por ítem. */
export function DecisionPanel({ item, onClose }: DecisionPanelProps) {
  const desktop = useIsDesktop();
  // Las cuatro son opciones del formulario: si una falla, su aviso en línea lo dice y Guardar queda a la espera.
  const me = useMe(OPTIONAL);
  // El marco del panel se monta sin un ítem. Los catálogos se piden al abrir una decisión.
  const contexts = useContexts({ ...OPTIONAL, enabled: item !== null });
  const segments = useSegments({ ...OPTIONAL, enabled: item !== null });
  const settings = useSettings(OPTIONAL);
  const queryClient = useQueryClient();
  const decision = useProcessInboxItem();
  const showError = useErrorDialog();
  const [outcome, setOutcome] = useState<Outcome | null>(null);
  const [fields, setFields] = useState<Fields>(() => ({
    ...EMPTY_FIELDS,
    url: urlFromTitle(item?.title ?? ""),
  }));
  const [urlTouched, setUrlTouched] = useState(false);
  const [confirming, setConfirming] = useState(false);
  const headingRef = useRef<HTMLHeadingElement>(null);
  const saveRef = useRef<HTMLButtonElement>(null);
  const urlInput = useRef<HTMLInputElement>(null);
  const pending = decision.isPending;
  const timeZone = me.data?.timezone;
  const needsContext = outcome === "next_action" || outcome === "reminder";
  const needsSegment = needsContext || outcome === "project";
  const takesUrl = outcome === "reading" || outcome === "note";
  const invalidUrl = takesUrl ? urlError(fields.url) : undefined;
  const shownUrlError = urlTouched ? invalidUrl : undefined;
  const contextPlaceholder = contexts.isPending
    ? strings.settings.contexts.loading
    : strings.inbox.contextPlaceholder;
  // Delegar (RN-37) se reconoce por el código del contexto elegido. Un recordatorio no pide persona ni fecha.
  const selectedContext = contexts.data?.find((context) => context.id === fields.contextId);
  const delegate = selectedContext?.code === DELEGATE_CONTEXT_CODE;
  const needsDelegation = outcome === "next_action" && delegate;
  // Sin segmentos o contextos, o sin zona de la cuenta para el recordatorio, Guardar no tiene cómo mandar el destino.
  const blocked =
    (needsSegment && segments.isError) ||
    (needsContext && contexts.isError) ||
    (outcome === "reminder" && timeZone === undefined);
  // Sin elección rige el segmento por defecto si sigue en la lista; si el elegido ya no está, queda vacío.
  const picked = fields.segmentId ?? settings.data?.default_segment_id ?? "";
  const resolved: ResolvedFields = {
    ...fields,
    segmentId: segments.data?.some((segment) => segment.id === picked) ? picked : "",
  };

  useEffect(() => {
    if (item) headingRef.current?.focus();
  }, [item]);

  function chooseOutcome(next: Outcome) {
    setOutcome(next);
    setConfirming(false);
    decision.reset();
    // Un recordatorio no va a Delegar (la API responde 422): si estaba elegido, se quita.
    if (next === "reminder" && delegate) setFields((prev) => ({ ...prev, contextId: "" }));
  }

  function closeItem(processed = false) {
    // En móvil la fila vuelve a estar visible después de desmontar la decisión.
    flushSync(onClose);
    const row =
      !desktop && !processed && item ? document.getElementById(`inbox-row-${item.id}`) : null;
    (row ?? document.getElementById(LIST_TITLE_ID))?.focus();
  }

  function send() {
    if (!item || outcome === null) return;
    const body = buildBody(outcome, resolved, timeZone, delegate);
    if (body === null) return;
    // mutateAsync y no mutate con onError: el diálogo de error tiene que abrirse aunque la persona ya haya salido del panel.
    const run = () =>
      decision.mutateAsync({ id: item.id, body }).then(
        () => {
          // Un recordatorio nuevo entra en la lista de Recordatorios.
          void queryClient.invalidateQueries({ queryKey: REMINDERS_KEY });
          if (body.outcome === "reading")
            void queryClient.invalidateQueries({ queryKey: READINGS_KEY });
          if (body.outcome === "note") void queryClient.invalidateQueries({ queryKey: NOTES_KEY });
          closeItem(true);
        },
        (error: unknown) => {
          // El contexto o el segmento ya no existe: se borra la elección para que Guardar exija otro.
          if (isContextGone(error, body)) setFields((prev) => ({ ...prev, contextId: "" }));
          if (isSegmentGone(error, body)) {
            setFields((prev) => ({ ...prev, segmentId: "" }));
            void queryClient.invalidateQueries({ queryKey: SEGMENTS_KEY });
          }
          throw error;
        },
      );
    run().catch((error: unknown) => {
      showError(error, { title: strings.inbox.errors.processTitle, retry: run });
    });
  }

  function save() {
    if (outcome === "discarded") {
      setConfirming(true);
      return;
    }
    if (invalidUrl) {
      setUrlTouched(true);
      urlInput.current?.focus();
      return;
    }
    send();
  }

  if (!desktop && !item) return null;

  return (
    <section
      className="decision"
      aria-labelledby="decision-title"
      onKeyDown={(event) => {
        if (desktop || event.key !== "Escape" || pending) return;
        // El primer Escape le corresponde al selector abierto.
        if (event.currentTarget.querySelector("select:is(:open)")) return;
        closeItem();
      }}
    >
      {!desktop && (
        <button
          className="decision-back"
          type="button"
          disabled={pending}
          onClick={() => {
            closeItem();
          }}
        >
          <Icon name="arrow" />
          {strings.inbox.backToList}
        </button>
      )}
      <div className="decision-head">
        <h2 ref={headingRef} tabIndex={-1} id="decision-title">
          {strings.inbox.decisionTitle}
        </h2>
        {desktop && item && (
          <button
            type="button"
            className="decision-close"
            disabled={pending}
            onClick={() => {
              closeItem();
            }}
          >
            {strings.inbox.close}
          </button>
        )}
      </div>
      {item ? (
        <>
          <p className="decision-item">{item.title}</p>
          <PendingFieldset pending={pending} hasLiveRegions>
            <div className="outcomes">
              {OUTCOMES.map((value) => (
                <button
                  key={value}
                  type="button"
                  className="outcome"
                  aria-pressed={outcome === value}
                  disabled={pending}
                  onClick={() => {
                    chooseOutcome(value);
                  }}
                >
                  <Icon name={outcomeIcons[value]} />
                  {strings.inbox.outcomes[value]}
                </button>
              ))}
            </div>
            {needsSegment && (
              <div className="field">
                <label htmlFor="inbox-segment">{strings.inbox.segmentLabel}</label>
                <select
                  id="inbox-segment"
                  value={resolved.segmentId}
                  disabled={segments.isPending}
                  onChange={(event) => {
                    const segmentId = event.target.value;
                    setFields((prev) => ({ ...prev, segmentId }));
                  }}
                >
                  <option value="" disabled>
                    {segments.isPending
                      ? strings.settings.segments.loading
                      : strings.inbox.segmentPlaceholder}
                  </option>
                  {segments.data?.map((segment) => (
                    <option key={segment.id} value={segment.id}>
                      {segment.name}
                    </option>
                  ))}
                </select>
                {segments.isError && (
                  <p role="alert" className="inbox-error">
                    {strings.inbox.errors.segments}
                  </p>
                )}
              </div>
            )}
            {needsContext && (
              <div className="field">
                <label htmlFor="inbox-context">{strings.inbox.contextLabel}</label>
                <select
                  id="inbox-context"
                  value={fields.contextId}
                  disabled={contexts.isPending}
                  onChange={(event) => {
                    const contextId = event.target.value;
                    setFields((prev) => ({ ...prev, contextId }));
                  }}
                >
                  <button type="button" aria-hidden="true">
                    {selectedContext ? (
                      <ContextBadge name={selectedContext.name} color={selectedContext.color} />
                    ) : (
                      contextPlaceholder
                    )}
                  </button>
                  <option value="" disabled>
                    {contextPlaceholder}
                  </option>
                  {contexts.data?.map((context) => (
                    <option
                      key={context.id}
                      value={context.id}
                      disabled={outcome === "reminder" && context.code === DELEGATE_CONTEXT_CODE}
                    >
                      <ContextBadge name={context.name} color={context.color} />
                    </option>
                  ))}
                </select>
                {contexts.isError && (
                  <p role="alert" className="inbox-error">
                    {strings.inbox.errors.contexts}
                  </p>
                )}
              </div>
            )}
            {needsDelegation && (
              <DelegationFields
                value={fields.delegation}
                onChange={(delegation) => {
                  setFields((prev) => ({ ...prev, delegation }));
                }}
              />
            )}
            {outcome === "project" && (
              <fieldset className="field">
                <legend>{strings.inbox.projectStatusLabel}</legend>
                {PROJECT_STATUSES.map((value) => (
                  <label key={value} className="choice">
                    <input
                      type="radio"
                      name="project-status"
                      value={value}
                      checked={fields.projectStatus === value}
                      onChange={() => {
                        setFields((prev) => ({ ...prev, projectStatus: value }));
                      }}
                    />
                    {strings.inbox.projectStatus[value]}
                  </label>
                ))}
              </fieldset>
            )}
            {outcome === "reminder" && (
              <>
                <div className="field">
                  <label htmlFor="inbox-date">{strings.inbox.dateLabel}</label>
                  <input
                    id="inbox-date"
                    type="date"
                    value={fields.date}
                    onChange={(event) => {
                      const date = event.target.value;
                      setFields((prev) => ({ ...prev, date }));
                    }}
                  />
                </div>
                <div className="field">
                  <label htmlFor="inbox-time">{strings.inbox.timeLabel}</label>
                  <input
                    id="inbox-time"
                    type="time"
                    value={fields.time}
                    onChange={(event) => {
                      const time = event.target.value;
                      setFields((prev) => ({ ...prev, time }));
                    }}
                  />
                </div>
                <div className="field">
                  <label htmlFor="inbox-warn">{strings.reminders.warnLabel}</label>
                  <input
                    id="inbox-warn"
                    type="number"
                    min={0}
                    max={720}
                    step={1}
                    aria-describedby="inbox-warn-hint"
                    value={fields.warn}
                    onChange={(event) => {
                      const warn = event.target.value;
                      setFields((prev) => ({ ...prev, warn }));
                    }}
                  />
                  <p id="inbox-warn-hint" className="decision-zone">
                    {strings.reminders.warnHint}
                  </p>
                </div>
                {me.isError && (
                  <p role="alert" className="inbox-error">
                    {strings.inbox.errors.timezone}
                  </p>
                )}
                {timeZone !== undefined && (
                  <p className="decision-zone">
                    {strings.inbox.timezoneHint(
                      timeZone,
                      fields.date && fields.time
                        ? zoneOffset(timeZone, fields.date, fields.time)
                        : undefined,
                    )}
                  </p>
                )}
              </>
            )}
            {takesUrl && (
              <div className="field">
                <label htmlFor="inbox-url">{strings.readings.url}</label>
                {/* type="text": con type="url" el globo nativo taparía nuestro mensaje. */}
                <input
                  ref={urlInput}
                  id="inbox-url"
                  type="text"
                  inputMode="url"
                  autoComplete="off"
                  value={fields.url}
                  aria-invalid={shownUrlError !== undefined}
                  aria-describedby={shownUrlError ? "inbox-url-error" : undefined}
                  onChange={(event) => {
                    const url = event.target.value;
                    setFields((prev) => ({ ...prev, url }));
                  }}
                  onBlur={() => {
                    setUrlTouched(true);
                  }}
                />
                {shownUrlError && (
                  <p id="inbox-url-error" role="alert" className="inbox-error">
                    {shownUrlError}
                  </p>
                )}
              </div>
            )}
            {confirming ? (
              <div role="group" aria-labelledby="discard-question" className="discard">
                <p id="discard-question">{strings.inbox.discardQuestion}</p>
                <div className="discard-actions">
                  <button
                    type="button"
                    className="discard-confirm"
                    aria-busy={pending}
                    disabled={pending}
                    onClick={send}
                  >
                    {strings.inbox.discard}
                  </button>
                  <button
                    type="button"
                    onClick={() => {
                      // Cancelar desmonta el botón enfocado: Guardar vuelve al DOM antes de recibir el foco.
                      flushSync(() => {
                        setConfirming(false);
                      });
                      saveRef.current?.focus();
                    }}
                  >
                    {strings.inbox.cancel}
                  </button>
                </div>
              </div>
            ) : (
              <button
                ref={saveRef}
                type="button"
                className="decision-save"
                aria-busy={pending}
                disabled={!isComplete(outcome, resolved, delegate) || blocked || pending}
                onMouseDown={keepFocus}
                onClick={save}
              >
                {pending && <Spinner />}
                {pending ? strings.inbox.saving : strings.inbox.saveDecision}
              </button>
            )}
          </PendingFieldset>
          <SlowNotice pending={pending} />
          <ActionError
            error={decision.error}
            text={(error) => processFailure(error, decision.variables?.body)}
            className="inbox-error"
          />
        </>
      ) : (
        <p>{strings.inbox.decisionEmpty}</p>
      )}
    </section>
  );
}
