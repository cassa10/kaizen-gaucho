import { useQueryClient } from "@tanstack/react-query";
import { useEffect, useRef, useState, useSyncExternalStore, type KeyboardEvent } from "react";
import { flushSync } from "react-dom";
import { useMe } from "../auth/queries";
import {
  DELEGATE_CONTEXT_CODE,
  DelegationFields,
  isDelegationComplete,
  type Delegation,
} from "../delegation/DelegationFields";
import { SEGMENTS_KEY, useSegments } from "../kanban/queries";
import { REMINDERS_KEY } from "../reminders/queries";
import { DEFAULT_WARN_BEFORE_HOURS, parseWarnBeforeHours } from "../reminders/warn";
import { strings } from "../../shared/lib/i18n";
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

type Outcome = InboxBody["outcome"];
type ProjectStatus = NonNullable<InboxBody["project_status"]>;

const OUTCOMES: Outcome[] = ["done_now", "next_action", "project", "reminder", "discarded"];
const PROJECT_STATUSES: ProjectStatus[] = ["active", "future"];
const DESKTOP_QUERY = "(min-width: 48rem)";
const FOCUSABLE = "button:not(:disabled), input:not(:disabled), select:not(:disabled)";

interface Fields {
  segmentId: string;
  contextId: string;
  projectStatus?: ProjectStatus;
  date: string;
  time: string;
  warn: string;
  delegation: Delegation;
}

const EMPTY_FIELDS: Fields = {
  segmentId: "",
  contextId: "",
  date: "",
  time: "",
  warn: String(DEFAULT_WARN_BEFORE_HOURS),
  delegation: { delegatedTo: "", followUpDate: "" },
};

function subscribeDesktop(onChange: () => void): () => void {
  const media = window.matchMedia(DESKTOP_QUERY);
  media.addEventListener("change", onChange);
  return () => {
    media.removeEventListener("change", onChange);
  };
}

function useIsDesktop(): boolean {
  return useSyncExternalStore(subscribeDesktop, () => window.matchMedia(DESKTOP_QUERY).matches);
}

function isComplete(outcome: Outcome | null, fields: Fields, delegate: boolean): boolean {
  switch (outcome) {
    case null:
      return false;
    case "done_now":
    case "discarded":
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
  fields: Fields,
  timeZone: string | undefined,
  delegate: boolean,
): InboxBody | null {
  switch (outcome) {
    case "done_now":
    case "discarded":
      return { outcome };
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

/** showModal deja inerte el resto de la app, pero Tab sale de la hoja después del último control: se da la vuelta acá. */
function keepTabInside(event: KeyboardEvent<HTMLElement>, sheet: HTMLElement) {
  const controls = sheet.querySelectorAll<HTMLElement>(FOCUSABLE);
  if (controls.length === 0) return;
  const first = controls[0];
  const last = controls[controls.length - 1];
  const active = document.activeElement;
  if (event.shiftKey && active === first) {
    event.preventDefault();
    last.focus();
  } else if (!event.shiftKey && active === last) {
    event.preventDefault();
    first.focus();
  }
}

interface DecisionPanelProps {
  item: InboxItem | null;
  onClose: () => void;
}

/** Panel de decisión: columna en escritorio y hoja modal (dialog) en móvil. El padre lo remonta por ítem. */
export function DecisionPanel({ item, onClose }: DecisionPanelProps) {
  const desktop = useIsDesktop();
  const me = useMe();
  const contexts = useContexts();
  const segments = useSegments();
  const queryClient = useQueryClient();
  const decision = useProcessInboxItem();
  const [outcome, setOutcome] = useState<Outcome | null>(null);
  const [fields, setFields] = useState<Fields>(EMPTY_FIELDS);
  const [confirming, setConfirming] = useState(false);
  const sheetRef = useRef<HTMLDialogElement>(null);
  const saveRef = useRef<HTMLButtonElement>(null);
  // Ítem procesado: su fila sale de la lista y el foco no vuelve a ella.
  const processedRef = useRef(false);
  const pending = decision.isPending;
  const timeZone = me.data?.timezone;
  const needsContext = outcome === "next_action" || outcome === "reminder";
  const needsSegment = needsContext || outcome === "project";
  // Delegar (RN-37) se reconoce por el código del contexto elegido. Un recordatorio no pide persona ni fecha.
  const delegate =
    contexts.data?.find((context) => context.id === fields.contextId)?.code ===
    DELEGATE_CONTEXT_CODE;
  const needsDelegation = outcome === "next_action" && delegate;
  // Sin segmentos o contextos, o sin zona de la cuenta para el recordatorio, Guardar no tiene cómo mandar el destino.
  const blocked =
    (needsSegment && segments.isError) ||
    (needsContext && contexts.isError) ||
    (outcome === "reminder" && timeZone === undefined);
  const failure = decision.isError ? processFailure(decision.error, decision.variables.body) : null;

  // En móvil, showModal deja inerte el resto de la app y Esc va al navegador. Al cerrar, el foco vuelve a la fila que abrió la hoja, o al título de la lista si el ítem se procesó.
  useEffect(() => {
    if (desktop || !item) return;
    const sheet = sheetRef.current;
    const opener = document.activeElement;
    sheet?.showModal();
    return () => {
      sheet?.close();
      const back = processedRef.current ? null : opener;
      const target =
        back instanceof HTMLElement && back.isConnected
          ? back
          : document.getElementById(LIST_TITLE_ID);
      target?.focus();
    };
  }, [desktop, item]);

  function chooseOutcome(next: Outcome) {
    setOutcome(next);
    setConfirming(false);
    decision.reset();
    // Un recordatorio no va a Delegar (la API responde 422): si estaba elegido, se quita.
    if (next === "reminder" && delegate) setFields((prev) => ({ ...prev, contextId: "" }));
  }

  // En escritorio no hay hoja que devuelva el foco: el botón que lo tenía sale del DOM, así que va al título de la lista.
  function closeItem() {
    if (desktop) document.getElementById(LIST_TITLE_ID)?.focus();
    onClose();
  }

  function send() {
    if (!item || outcome === null) return;
    const body = buildBody(outcome, fields, timeZone, delegate);
    if (body === null) return;
    decision.mutate(
      { id: item.id, body },
      {
        onSuccess: () => {
          processedRef.current = true;
          // Un recordatorio nuevo entra en la lista de Recordatorios.
          void queryClient.invalidateQueries({ queryKey: REMINDERS_KEY });
          closeItem();
        },
        onError: (error) => {
          // El contexto o el segmento ya no existe: se borra la elección para que Guardar exija otro.
          if (isContextGone(error, body)) setFields((prev) => ({ ...prev, contextId: "" }));
          if (isSegmentGone(error, body)) {
            setFields((prev) => ({ ...prev, segmentId: "" }));
            void queryClient.invalidateQueries({ queryKey: SEGMENTS_KEY });
          }
        },
      },
    );
  }

  function save() {
    if (outcome === "discarded") {
      setConfirming(true);
      return;
    }
    send();
  }

  if (!desktop && !item) return null;

  const content = (
    <>
      <div className="decision-head">
        <h2 id="decision-title">{strings.inbox.decisionTitle}</h2>
        {item && (
          <button type="button" className="decision-close" onClick={closeItem}>
            {strings.inbox.close}
          </button>
        )}
      </div>
      {item ? (
        <>
          <p className="decision-item">{item.title}</p>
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
                {strings.inbox.outcomes[value]}
              </button>
            ))}
          </div>
          {needsSegment && (
            <div className="field">
              <label htmlFor="inbox-segment">{strings.inbox.segmentLabel}</label>
              <select
                id="inbox-segment"
                value={fields.segmentId}
                onChange={(event) => {
                  const segmentId = event.target.value;
                  setFields((prev) => ({ ...prev, segmentId }));
                }}
              >
                <option value="" disabled>
                  {strings.inbox.segmentPlaceholder}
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
                onChange={(event) => {
                  const contextId = event.target.value;
                  setFields((prev) => ({ ...prev, contextId }));
                }}
              >
                <option value="" disabled>
                  {strings.inbox.contextPlaceholder}
                </option>
                {contexts.data?.map((context) => (
                  <option
                    key={context.id}
                    value={context.id}
                    disabled={outcome === "reminder" && context.code === DELEGATE_CONTEXT_CODE}
                  >
                    {context.name}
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
          {confirming ? (
            <div role="group" aria-labelledby="discard-question" className="discard">
              <p id="discard-question">{strings.inbox.discardQuestion}</p>
              <div className="discard-actions">
                <button type="button" className="discard-confirm" disabled={pending} onClick={send}>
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
              disabled={!isComplete(outcome, fields, delegate) || blocked || pending}
              onClick={save}
            >
              {pending ? strings.inbox.saving : strings.inbox.save}
            </button>
          )}
          {failure && (
            <p role="alert" className="inbox-error">
              {failure}
            </p>
          )}
        </>
      ) : (
        <p>{strings.inbox.decisionEmpty}</p>
      )}
    </>
  );

  if (desktop) {
    return (
      <section className="decision" aria-labelledby="decision-title">
        {content}
      </section>
    );
  }
  return (
    <dialog
      ref={sheetRef}
      className="decision"
      aria-labelledby="decision-title"
      onKeyDown={(event) => {
        if (event.key === "Tab") keepTabInside(event, event.currentTarget);
      }}
      onCancel={(event) => {
        // Esc llega como cancel: la hoja la cierra el padre, que es quien tiene el ítem elegido.
        event.preventDefault();
        onClose();
      }}
    >
      {content}
    </dialog>
  );
}
