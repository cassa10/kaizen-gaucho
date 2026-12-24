import { useEffect, useRef, useState, type RefObject, type CSSProperties } from "react";
import { Link } from "react-router";
import { creationHeaders } from "../../api/creation";
import { strings } from "../../shared/lib/i18n";
import { useModalDialog } from "../../shared/lib/modal";
import { classifyError } from "../../shared/lib/classifyError";
import { ActionError } from "../../shared/ui/ActionError";
import { ContextColorPicker } from "../../shared/ui/ContextColorPicker";
import { useErrorDialog } from "../../shared/ui/ErrorDialog";
import { Icon } from "../../shared/ui/Icon";
import { Notice } from "../../shared/ui/Notice";
import { PendingFieldset, SlowNotice, Spinner } from "../../shared/ui/Pending";
import { Skeleton } from "../../shared/ui/Skeleton";
import { OPTIONAL } from "../../state/optionalQuery";
import { HttpError } from "../inbox/queries";
import { useNotes } from "../learning/noteQueries";
import { useAreas, useChangeArea, type Area } from "./areaQueries";
import { EmojiPicker } from "./EmojiPicker";
import "./AreasPage.css";
import { AreaScores, ScoreSummary } from "./AreaScores";

const t = strings.areas;
const blank: Area = { id: "", name: "", color: "green", emoji: "", priority: false };

function Star({ active = false }: { active?: boolean }) {
  return (
    <svg
      aria-hidden="true"
      className="area-star"
      viewBox="0 0 24 24"
      stroke="currentColor"
      strokeWidth="1.8"
      strokeLinejoin="round"
      fill={active ? "currentColor" : "none"}
    >
      <path d="M12 2.4 15 8.7 22 9.6 16.9 14.5 18.2 21.6 12 18.2 5.8 21.6 7.1 14.5 2 9.6 9 8.7Z" />
    </svg>
  );
}

function Marker({ color, emoji }: Area) {
  return (
    <span
      className="area-marker"
      style={{ "--area-color": `var(--ctx-${color})` } as CSSProperties}
      aria-hidden="true"
    >
      {emoji}
    </span>
  );
}

interface EditorProps {
  area: Area;
  emojis: string[];
  returnFocusTo: RefObject<HTMLElement | null>;
  onClose: () => void;
}

function AreaEditor({ area, emojis, returnFocusTo, onClose }: EditorProps) {
  const [draft, setDraft] = useState(area);
  const [picking, setPicking] = useState(false);
  const more = useRef<HTMLButtonElement>(null);
  const [confirm, setConfirm] = useState(false);
  const change = useChangeArea();
  const showError = useErrorDialog();
  const pending = change.isPending;
  const cancel = useRef<HTMLButtonElement>(null);
  useEffect(() => {
    if (confirm) cancel.current?.focus();
  }, [confirm]);
  const dialog = useModalDialog({ returnFocusTo, onClose, pending });
  const { name, color, emoji } = draft;
  const invalid = Array.from(name.trim()).length > 60;
  const error = change.error;
  const info = error ? classifyError(error) : undefined;
  const missing = error instanceof HttpError && error.status === 404;
  const blocked = pending || missing || (!confirm && (invalid || !name.trim()));
  const title = confirm ? t.remove : area.id ? t.edit : t.add;

  return (
    <dialog {...dialog} aria-labelledby="area-title" className="area-editor">
      <h2 id="area-title">
        <Marker {...draft} />
        {title}
      </h2>
      <form
        onSubmit={(event) => {
          event.preventDefault();
          if (blocked) return;
          // mutateAsync y no mutate con onError: el diálogo de error tiene que abrirse aunque la persona ya haya salido de la pantalla.
          const headers = area.id ? undefined : creationHeaders();
          const run = () =>
            change
              .mutateAsync(
                confirm
                  ? { id: area.id, remove: true }
                  : {
                      id: area.id,
                      headers,
                      body: { name: name.trim(), color, emoji, priority: draft.priority },
                    },
              )
              .then(onClose);
          run().catch((failure: unknown) => {
            showError(failure, { title: t.errorTitle, retry: run });
          });
        }}
      >
        {confirm ? (
          <p>{t.confirm(area.name)}</p>
        ) : (
          <PendingFieldset pending={pending}>
            <label className="area-name">
              {t.name}
              <input
                required
                value={name}
                disabled={pending}
                aria-invalid={invalid}
                onChange={(event) => {
                  setDraft({ ...draft, name: event.target.value });
                }}
              />
            </label>
            {invalid && <p role="alert">{t.nameError}</p>}
            <fieldset className="area-emojis" disabled={pending}>
              <legend>{t.emoji}</legend>
              <div>
                {["", ...emojis, ...(emoji && !emojis.includes(emoji) ? [emoji] : [])].map(
                  (value) => (
                    <label key={value}>
                      <input
                        type="radio"
                        name="emoji"
                        value={value}
                        checked={value === emoji}
                        onChange={() => {
                          setDraft({ ...draft, emoji: value });
                        }}
                      />
                      {value || t.none}
                    </label>
                  ),
                )}
                <button
                  className="area-more"
                  type="button"
                  aria-haspopup="dialog"
                  ref={more}
                  onClick={() => {
                    setPicking(true);
                  }}
                >
                  {t.more}
                </button>
              </div>
            </fieldset>
            <fieldset className="area-colors" disabled={pending}>
              <ContextColorPicker
                name={name}
                color={color}
                preview={false}
                onChange={(value) => {
                  setDraft({ ...draft, color: value });
                }}
              />
            </fieldset>
            <label className="area-toggle">
              <Star active={draft.priority} />
              <span>
                <strong>{t.priority}</strong>
                <small>{t.priorityDetail}</small>
              </span>
              <input
                type="checkbox"
                role="switch"
                aria-label={t.priority}
                checked={draft.priority}
                disabled={pending}
                onChange={(event) => {
                  setDraft({ ...draft, priority: event.target.checked });
                }}
              />
            </label>
          </PendingFieldset>
        )}
        {info?.display === "form" && (
          <p role="alert">
            {missing
              ? t.missing
              : error instanceof HttpError && error.reason
                ? error.reason
                : t.error}
          </p>
        )}
        {info?.display === "warning" && <Notice role="alert">{info.message}</Notice>}
        <div className="area-actions">
          {area.id && !confirm && (
            <button
              type="button"
              className="area-remove"
              disabled={pending}
              onClick={() => {
                change.reset();
                setConfirm(true);
              }}
            >
              {t.remove}
            </button>
          )}
          <button
            type="button"
            className="area-cancel"
            ref={cancel}
            disabled={pending}
            onClick={() => {
              if (confirm) {
                setConfirm(false);
                change.reset();
              } else onClose();
            }}
          >
            {strings.planning.cancel}
          </button>
          <button type="submit" className={confirm ? "area-danger" : ""} disabled={blocked}>
            {pending && <Spinner />}
            {confirm ? t.remove : area.id ? strings.planning.update : t.create}
          </button>
        </div>
        <SlowNotice pending={pending} />
      </form>
      {picking && (
        <EmojiPicker
          returnFocusTo={more}
          onClose={() => {
            setPicking(false);
          }}
          onChoose={(value) => {
            setDraft({ ...draft, emoji: value });
            setPicking(false);
          }}
        />
      )}
    </dialog>
  );
}

export function AreasPage() {
  const heading = useRef<HTMLHeadingElement>(null);
  const opener = useRef<HTMLElement | null>(null);
  const { data, isPending } = useAreas();
  const notes = useNotes(OPTIONAL).data?.notes ?? [];
  const notesIn = (id: string) =>
    notes.filter(({ place }) => place.type === "area" && place.id === id).length;
  const [scoring, setScoring] = useState<Area | null>(null);
  const [editing, setEditing] = useState<Area | null>(null);
  const priority = useChangeArea();
  // Estrella a la que vuelve el foco cuando termina un cambio de prioridad hecho con el teclado.
  const starToRestore = useRef<string | null>(null);
  useEffect(() => {
    heading.current?.focus();
  }, []);
  // Eliminar un área, crear la primera o cambiarla de grupo saca de la vista el botón que abrió el diálogo en el mismo render en que este se cierra. Ese render ya trae la lista nueva porque onSuccess espera a setQueryData antes de que mutateAsync resuelva. El foco va al título en este efecto: chequear el botón dentro de onClose, antes del render, lo encuentra todavía en el DOM, y esperar a requestAnimationFrame deja el foco en el body hasta el próximo cuadro.
  useEffect(() => {
    if (!editing && !scoring && opener.current?.isConnected === false) heading.current?.focus();
  }, [editing, scoring]);
  // Con el pedido en vuelo la estrella se deshabilita y, al pasar el área de grupo, se reemplaza: el foco vuelve a la nueva en el render en que llega la lista, sin esperar a un cuadro. Con data como dependencia, el efecto corre aunque ese render no haya mostrado el pedido en vuelo.
  useEffect(() => {
    const id = starToRestore.current;
    if (priority.isPending || !id) return;
    starToRestore.current = null;
    if (document.activeElement === document.body)
      document.getElementById(`priority-${id}`)?.focus();
  }, [priority.isPending, data]);
  function open(area: Area, button: HTMLButtonElement) {
    opener.current = button;
    setEditing(area);
  }
  const showError = useErrorDialog();
  function togglePriority({ id, name, color, emoji, priority: active }: Area, keyboard: boolean) {
    const run = () => {
      starToRestore.current = keyboard ? id : null;
      return priority
        .mutateAsync({ id, body: { name, color, emoji, priority: !active } })
        .catch((error: unknown) => {
          // Un pedido fallido no restaura el foco después: del error se ocupa el diálogo de error.
          starToRestore.current = null;
          throw error;
        });
    };
    run().catch((error: unknown) => {
      showError(error, { title: t.errorTitle, retry: run });
    });
  }
  const priorities = data?.areas.filter((a) => a.priority) ?? [];
  const others = data?.areas.filter((a) => !a.priority) ?? [];
  const empty = data?.areas.length === 0;
  const add = (
    <button
      type="button"
      onClick={(event) => {
        open(blank, event.currentTarget);
      }}
    >
      <span aria-hidden="true">＋</span>
      {empty ? t.first : t.add}
    </button>
  );
  return (
    <div className="areas-page">
      <Link className="areas-back" to="/planificacion">
        <Icon name="next" />
        {strings.shell.planning}
      </Link>
      <div className="areas-title">
        <h1 tabIndex={-1} ref={heading}>
          {t.title}
        </h1>
        {data && !empty && add}
      </div>
      <div className={empty ? "areas-field is-empty" : "areas-field"} aria-hidden="true" />
      {isPending ? (
        <Skeleton label={t.loading} rows={3} />
      ) : !data ? null : empty ? (
        <div className="areas-empty">
          <h2>{t.empty}</h2>
          <p>
            {strings.planning.areasPrompt} {t.example}
          </p>
          {add}
        </div>
      ) : (
        <div className="area-groups">
          <ActionError error={priority.error} text={() => t.error} />
          {!priorities.length && (
            <p className="area-help">
              <Star />
              {t.priorityHelp}
            </p>
          )}
          {[priorities, others].map(
            (group, index) =>
              group.length > 0 && (
                <div key={index} className={index === 0 ? "area-priorities" : undefined}>
                  {priorities.length > 0 && (
                    <h2 className="area-group-title">
                      {index === 0 && <Star active />}
                      {index === 0 ? t.priorities : t.others} <span>{group.length}</span>
                    </h2>
                  )}
                  {index === 0 && priorities.length > 2 && (
                    <div role="status" className="area-note">
                      <svg
                        aria-hidden="true"
                        viewBox="0 0 24 24"
                        width="23"
                        height="23"
                        fill="none"
                        stroke="currentColor"
                        strokeWidth="1.7"
                        strokeLinecap="round"
                      >
                        <path d="M9 17c0-3-4-3-4-9a7 7 0 0 1 14 0c0 6-4 6-4 9ZM9 20h6M11 23h2" />
                      </svg>
                      <div>
                        <strong>{t.less}</strong>
                        {t.advice}
                      </div>
                    </div>
                  )}
                  <ul className="areas-list">
                    {group.map((area) => (
                      <li key={area.id}>
                        <button
                          type="button"
                          className="area-card"
                          aria-haspopup="dialog"
                          onClick={(event) => {
                            opener.current = event.currentTarget;
                            setScoring(area);
                          }}
                        >
                          <span className="area-card-title">
                            <Marker {...area} />
                            <span>{area.name}</span>
                          </span>
                          <ScoreSummary scores={area.recent} color={area.color} />
                          {notesIn(area.id) > 0 && (
                            <span className="area-notes">
                              {strings.notes.count(notesIn(area.id))}
                            </span>
                          )}
                        </button>
                        <button
                          type="button"
                          className="area-pin"
                          aria-label={t.priorityFor(area.name)}
                          aria-pressed={area.priority}
                          disabled={priority.isPending}
                          id={`priority-${area.id}`}
                          onClick={(event) => {
                            togglePriority(area, event.detail === 0);
                          }}
                        >
                          <Star active={area.priority} />
                        </button>
                        <button
                          type="button"
                          disabled={priority.isPending}
                          className="area-options"
                          aria-label={t.options(area.name)}
                          aria-haspopup="dialog"
                          onClick={(event) => {
                            open(area, event.currentTarget);
                          }}
                        >
                          <Icon name="more" />
                        </button>
                      </li>
                    ))}
                  </ul>
                </div>
              ),
          )}
        </div>
      )}
      {scoring && (
        <AreaScores
          area={scoring}
          returnFocusTo={opener}
          onClose={() => {
            setScoring(null);
          }}
        >
          <Marker {...scoring} />
        </AreaScores>
      )}
      {editing && data && (
        <AreaEditor
          area={editing}
          emojis={data.emojis}
          returnFocusTo={opener}
          onClose={() => {
            setEditing(null);
          }}
        />
      )}
    </div>
  );
}
