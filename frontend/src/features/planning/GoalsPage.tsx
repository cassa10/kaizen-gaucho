import {
  useEffect,
  useRef,
  useState,
  type CSSProperties,
  type KeyboardEvent,
  type RefObject,
} from "react";
import { Link } from "react-router";
import { classifyError } from "../../shared/lib/classifyError";
import { creationHeaders } from "../../api/creation";
import { strings } from "../../shared/lib/i18n";
import { useModalDialog } from "../../shared/lib/modal";
import { ActionError } from "../../shared/ui/ActionError";
import { useErrorDialog } from "../../shared/ui/ErrorDialog";
import { Icon } from "../../shared/ui/Icon";
import { Notice } from "../../shared/ui/Notice";
import { PendingFieldset, SlowNotice, Spinner } from "../../shared/ui/Pending";
import { Skeleton } from "../../shared/ui/Skeleton";
import { useMe } from "../auth/queries";
import { wallClock } from "../inbox/time";
import { HttpError } from "../inbox/queries";
import { useAreas, type Area } from "./areaQueries";
import { useDeleteGoal, useGoals, useSaveGoal, type Goal, type GoalHorizon } from "./goalQueries";
import "./AreasPage.css";
import "./GoalsPage.css";

const t = strings.goals;
const HORIZONS: GoalHorizon[] = ["quarter", "medium_term", "long_term"];
const QUARTERS = [1, 2, 3, 4];
const FIELDS = ["title", "area_id", "horizon", "quarter", "year"];
// Rango que acepta el servidor (openapi.yaml, GoalInput.year).
const MIN_YEAR = 2000;
const MAX_YEAR = 2100;

interface Period {
  year: number;
  quarter: number;
}

interface Draft extends Period {
  title: string;
  area_id: string;
  horizon: GoalHorizon;
}

interface Editing {
  id?: string;
  draft: Draft;
}

/** Trimestre de hoy en la zona de la cuenta, no en la del navegador. */
function currentPeriod(timeZone: string): Period {
  const { date } = wallClock(new Date().toISOString(), timeZone);
  return { year: Number(date.slice(0, 4)), quarter: Math.ceil(Number(date.slice(5, 7)) / 3) };
}

const quarterIndex = ({ year, quarter }: Period) => year * 4 + quarter - 1;

function fromIndex(index: number): Period {
  return { year: Math.floor(index / 4), quarter: (index % 4) + 1 };
}

const areaLabel = ({ emoji, name }: Area) => `${emoji} ${name}`.trim();

interface EditorProps {
  editing: Editing;
  areas: Area[];
  thisYear: number;
  returnFocusTo: RefObject<HTMLElement | null>;
  onSaved: (goal: Goal) => void;
  onClose: () => void;
}

function GoalEditor({ editing, areas, thisYear, returnFocusTo, onSaved, onClose }: EditorProps) {
  const [draft, setDraft] = useState(editing.draft);
  const save = useSaveGoal();
  const showError = useErrorDialog();
  const pending = save.isPending;
  const dialog = useModalDialog({ returnFocusTo, onClose, pending });
  const { title, area_id, horizon, quarter, year } = draft;
  const tooLong = Array.from(title).length > 200;
  const error = save.error;
  const info = error ? classifyError(error) : undefined;
  const fields: Partial<Record<string, string>> = error instanceof HttpError ? error.fields : {};
  const missing = error instanceof HttpError && error.status === 404;
  const blocked = pending || missing || tooLong || !title.trim();
  // Ventana alrededor de hoy, dentro de lo que acepta el servidor; el año del objetivo se conserva aunque quede afuera.
  const nearby = Array.from({ length: 7 }, (_, i) => thisYear - 1 + i).filter(
    (value) => value >= MIN_YEAR && value <= MAX_YEAR,
  );
  const years = [...new Set([...nearby, year])].sort((a, b) => a - b);
  const quarterly = horizon === "quarter";

  return (
    <dialog {...dialog} aria-labelledby="goal-editor-title" className="area-editor goal-editor">
      <h2 id="goal-editor-title">{editing.id ? t.edit : t.add}</h2>
      <form
        onSubmit={(event) => {
          event.preventDefault();
          if (blocked) return;
          // mutateAsync y no mutate con onError: el diálogo de error tiene que abrirse aunque la persona ya haya salido de la pantalla.
          const headers = editing.id ? undefined : creationHeaders();
          const run = () =>
            save
              .mutateAsync({
                id: editing.id,
                headers,
                body: {
                  title: title.trim(),
                  area_id,
                  horizon,
                  quarter: quarterly ? quarter : null,
                  year: quarterly ? year : null,
                },
              })
              .then((saved) => {
                onSaved(saved);
                onClose();
              });
          run().catch((failure: unknown) => {
            showError(failure, { title: t.errorTitle, retry: run });
          });
        }}
      >
        <PendingFieldset pending={pending} hasLiveRegions>
          <label className="area-name">
            {t.goal}
            <input
              required
              value={title}
              disabled={pending}
              aria-invalid={tooLong || fields.title !== undefined}
              onChange={(event) => {
                setDraft({ ...draft, title: event.target.value });
              }}
            />
          </label>
          {(tooLong || fields.title) && <p role="alert">{tooLong ? t.titleError : fields.title}</p>}
          <label className="area-name">
            {t.area}
            <select
              value={area_id}
              disabled={pending}
              aria-invalid={fields.area_id !== undefined}
              onChange={(event) => {
                setDraft({ ...draft, area_id: event.target.value });
              }}
            >
              {areas.map((area) => (
                <option key={area.id} value={area.id}>
                  {areaLabel(area)}
                </option>
              ))}
            </select>
          </label>
          {fields.area_id && <p role="alert">{fields.area_id}</p>}
          <label className="area-name">
            {t.horizon}
            <select
              value={horizon}
              disabled={pending}
              aria-invalid={fields.horizon !== undefined}
              onChange={(event) => {
                setDraft({ ...draft, horizon: event.target.value as GoalHorizon });
              }}
            >
              {HORIZONS.map((value) => (
                <option key={value} value={value}>
                  {t.horizons[value]}
                </option>
              ))}
            </select>
          </label>
          {fields.horizon && <p role="alert">{fields.horizon}</p>}
          {quarterly && (
            <div className="goal-quarter-fields">
              <label className="area-name">
                {t.quarter}
                <select
                  value={quarter}
                  disabled={pending}
                  aria-invalid={fields.quarter !== undefined}
                  onChange={(event) => {
                    setDraft({ ...draft, quarter: Number(event.target.value) });
                  }}
                >
                  {QUARTERS.map((value) => (
                    <option key={value} value={value}>
                      {t.quarterOption(value)}
                    </option>
                  ))}
                </select>
              </label>
              <label className="area-name">
                {t.year}
                <select
                  value={year}
                  disabled={pending}
                  aria-invalid={fields.year !== undefined}
                  onChange={(event) => {
                    setDraft({ ...draft, year: Number(event.target.value) });
                  }}
                >
                  {years.map((value) => (
                    <option key={value} value={value}>
                      {value}
                    </option>
                  ))}
                </select>
              </label>
              {(fields.quarter ?? fields.year) && (
                <p role="alert">{fields.quarter ?? fields.year}</p>
              )}
            </div>
          )}
        </PendingFieldset>
        {info?.display === "warning" && <Notice role="alert">{info.message}</Notice>}
        {info?.display === "form" && !FIELDS.some((field) => fields[field]) && (
          <p role="alert">
            {missing
              ? t.missing
              : error instanceof HttpError && error.reason
                ? error.reason
                : t.error}
          </p>
        )}
        <div className="area-actions">
          <button type="button" className="area-cancel" disabled={pending} onClick={onClose}>
            {strings.planning.cancel}
          </button>
          <button type="submit" disabled={blocked} aria-busy={pending}>
            {pending && <Spinner />}
            {editing.id ? strings.planning.update : t.create}
          </button>
        </div>
        <SlowNotice pending={pending} />
      </form>
    </dialog>
  );
}

interface RemoverProps {
  goal: Goal;
  returnFocusTo: RefObject<HTMLElement | null>;
  onDeleted: () => void;
  onClose: () => void;
}

function GoalRemover({ goal, returnFocusTo, onDeleted, onClose }: RemoverProps) {
  const remove = useDeleteGoal();
  const showError = useErrorDialog();
  const pending = remove.isPending;
  const dialog = useModalDialog({ returnFocusTo, onClose, pending });
  const cancel = useRef<HTMLButtonElement>(null);
  useEffect(() => {
    cancel.current?.focus();
  }, []);
  const error = remove.error;
  const missing = error instanceof HttpError && error.status === 404;

  return (
    <dialog
      {...dialog}
      aria-labelledby="goal-remove-title"
      aria-describedby="goal-remove-body"
      className="area-editor goal-editor"
    >
      <h2 id="goal-remove-title">{t.remove}</h2>
      <p id="goal-remove-body">{t.confirm(goal.title)}</p>
      <ActionError error={error} text={() => (missing ? t.missing : t.removeError)} />
      <div className="area-actions">
        <button
          type="button"
          className="area-cancel"
          ref={cancel}
          disabled={pending}
          onClick={onClose}
        >
          {strings.planning.cancel}
        </button>
        <button
          type="button"
          className="area-danger"
          disabled={pending || missing}
          aria-busy={pending}
          onClick={() => {
            // mutateAsync y no mutate con onError: el diálogo de error tiene que abrirse aunque la persona ya haya salido de la pantalla.
            const run = () =>
              remove.mutateAsync(goal.id).then(() => {
                onDeleted();
                onClose();
              });
            run().catch((failure: unknown) => {
              showError(failure, { title: t.removeErrorTitle, retry: run });
            });
          }}
        >
          {pending && <Spinner />}
          {t.remove}
        </button>
      </div>
      <SlowNotice pending={pending} />
    </dialog>
  );
}

export function GoalsPage() {
  const heading = useRef<HTMLHeadingElement>(null);
  const opener = useRef<HTMLElement | null>(null);
  const me = useMe();
  const areas = useAreas();
  const goals = useGoals();
  const [horizon, setHorizon] = useState<GoalHorizon>("quarter");
  const [moved, setMoved] = useState<Period | null>(null);
  const [areaFilter, setAreaFilter] = useState("");
  const [editing, setEditing] = useState<Editing | null>(null);
  const [removing, setRemoving] = useState<Goal | null>(null);
  const [notice, setNotice] = useState("");
  useEffect(() => {
    heading.current?.focus();
  }, []);
  // El aviso solo sale tras eliminar, y eso saca de la vista el botón que abrió el diálogo. Con el diálogo ya cerrado, el foco va al título sin esperar a que la lista saque la tarjeta.
  useEffect(() => {
    if (notice && !removing) heading.current?.focus();
  }, [notice, removing]);

  // Sin la zona de la cuenta no se sabe qué trimestre es el actual: no se usa la del navegador.
  const timeZone = me.data?.timezone;
  const today = timeZone ? currentPeriod(timeZone) : null;
  const period = moved ?? today;
  const view =
    areas.data && goals.data && period && today
      ? { areas: areas.data.areas, goals: goals.data.goals, period, today }
      : null;
  const filter = view?.areas.some((area) => area.id === areaFilter) ? areaFilter : "";
  const byId = new Map(view?.areas.map((area) => [area.id, area]));
  const visible: { goal: Goal; area: Area }[] = [];
  for (const goal of view?.goals ?? []) {
    const area = byId.get(goal.area_id);
    if (
      area &&
      goal.horizon === horizon &&
      (horizon !== "quarter" ||
        (goal.year === view?.period.year && goal.quarter === view.period.quarter)) &&
      (!filter || goal.area_id === filter)
    )
      visible.push({ goal, area });
  }

  function open(next: Editing, button: HTMLButtonElement) {
    opener.current = button;
    setNotice("");
    setEditing(next);
  }
  // Tras guardar o eliminar, el botón que abrió el diálogo puede haber salido de la vista.
  function refocus() {
    requestAnimationFrame(() => {
      if (!opener.current?.isConnected) heading.current?.focus();
    });
  }
  function onTabKey(event: KeyboardEvent) {
    const step = event.key === "ArrowRight" ? 1 : event.key === "ArrowLeft" ? -1 : 0;
    if (!step) return;
    const next = HORIZONS[(HORIZONS.indexOf(horizon) + step + HORIZONS.length) % HORIZONS.length];
    setHorizon(next);
    document.getElementById(`goals-tab-${next}`)?.focus();
  }
  // La vista sigue al objetivo guardado: si no, podría desaparecer de la pantalla.
  function follow(saved: Goal) {
    setHorizon(saved.horizon);
    if (saved.horizon === "quarter" && saved.year !== null && saved.quarter !== null)
      setMoved({ year: saved.year, quarter: saved.quarter });
    if (areaFilter && areaFilter !== saved.area_id) setAreaFilter("");
  }
  const add = view && (
    <button
      type="button"
      aria-haspopup="dialog"
      onClick={(event) => {
        open(
          {
            draft: {
              title: "",
              area_id: filter || view.areas[0].id,
              horizon,
              ...view.period,
            },
          },
          event.currentTarget,
        );
      }}
    >
      <span aria-hidden="true">＋</span>
      {visible.length ? t.add : t.first}
    </button>
  );

  return (
    <div className="areas-page goals-page">
      <Link className="areas-back" to="/planificacion">
        <Icon name="next" />
        {strings.shell.planning}
      </Link>
      <div className="areas-title">
        <h1 tabIndex={-1} ref={heading}>
          {t.title}
        </h1>
        {visible.length > 0 && add}
      </div>
      {!view ? (
        me.isPending || areas.isPending || goals.isPending ? (
          <Skeleton label={t.loading} rows={3} />
        ) : null
      ) : view.areas.length === 0 ? (
        <>
          <div className="areas-field is-empty" aria-hidden="true" />
          <div className="areas-empty">
            <h2>{t.noAreas}</h2>
            <p>{t.noAreasDetail}</p>
            <Link className="goal-cta" to="/planificacion/areas">
              <span aria-hidden="true">＋</span>
              {t.createArea}
            </Link>
          </div>
        </>
      ) : (
        <>
          <div role="tablist" aria-label={t.horizon} className="goal-tabs">
            {HORIZONS.map((value) => (
              <button
                key={value}
                type="button"
                role="tab"
                id={`goals-tab-${value}`}
                aria-selected={value === horizon}
                aria-controls="goals-panel"
                tabIndex={value === horizon ? 0 : -1}
                onClick={() => {
                  setHorizon(value);
                }}
                onKeyDown={onTabKey}
              >
                {t.horizons[value]}
              </button>
            ))}
          </div>
          <div role="tabpanel" id="goals-panel" aria-labelledby={`goals-tab-${horizon}`}>
            <div className="goal-filters">
              {horizon === "quarter" && (
                <div role="group" aria-label={t.quarter} className="goal-period">
                  <button
                    type="button"
                    aria-label={t.previous}
                    disabled={quarterIndex(view.period) <= MIN_YEAR * 4}
                    onClick={() => {
                      setMoved(fromIndex(quarterIndex(view.period) - 1));
                    }}
                  >
                    <Icon name="next" />
                  </button>
                  <span aria-live="polite">
                    {t.quarterLabel(view.period.quarter, view.period.year)}
                  </span>
                  <button
                    type="button"
                    aria-label={t.next}
                    disabled={quarterIndex(view.period) >= MAX_YEAR * 4 + 3}
                    onClick={() => {
                      setMoved(fromIndex(quarterIndex(view.period) + 1));
                    }}
                  >
                    <Icon name="next" />
                  </button>
                </div>
              )}
              <select
                aria-label={t.filter}
                value={filter}
                onChange={(event) => {
                  setAreaFilter(event.target.value);
                }}
              >
                <option value="">{t.allAreas}</option>
                {view.areas.map((area) => (
                  <option key={area.id} value={area.id}>
                    {areaLabel(area)}
                  </option>
                ))}
              </select>
            </div>
            {notice && (
              <p role="status" className="goal-notice">
                {notice}
              </p>
            )}
            {visible.length > 0 ? (
              <>
                <ul className="goals-list">
                  {visible.map(({ goal, area }) => (
                    <li key={goal.id} className="goal-card">
                      <div className="goal-area">
                        <span
                          className="goal-dot"
                          style={{ "--area-color": `var(--ctx-${area.color})` } as CSSProperties}
                          aria-hidden="true"
                        />
                        {area.emoji && (
                          <span className="goal-emoji" aria-hidden="true">
                            {area.emoji}
                          </span>
                        )}
                        <span>{area.name}</span>
                        {area.priority && (
                          <span className="goal-star" role="img" aria-label={t.priority}>
                            ★
                          </span>
                        )}
                      </div>
                      <h2>{goal.title}</h2>
                      <button
                        type="button"
                        className="goal-remove"
                        aria-label={t.removeFor(goal.title)}
                        aria-haspopup="dialog"
                        onClick={(event) => {
                          opener.current = event.currentTarget;
                          setNotice("");
                          setRemoving(goal);
                        }}
                      >
                        <Icon name="trash" />
                      </button>
                      <button
                        type="button"
                        className="goal-edit"
                        aria-label={t.editFor(goal.title)}
                        aria-haspopup="dialog"
                        onClick={(event) => {
                          open(
                            {
                              id: goal.id,
                              draft: {
                                title: goal.title,
                                area_id: goal.area_id,
                                horizon: goal.horizon,
                                year: goal.year ?? view.period.year,
                                quarter: goal.quarter ?? view.period.quarter,
                              },
                            },
                            event.currentTarget,
                          );
                        }}
                      >
                        <Icon name="pencil" />
                      </button>
                    </li>
                  ))}
                </ul>
                <div className="areas-field goal-strip" aria-hidden="true" />
              </>
            ) : (
              <>
                <div className="areas-field is-empty" aria-hidden="true" />
                <div className="areas-empty">
                  <h2>{t.empty[horizon]}</h2>
                  <p>{t.emptyDetail}</p>
                  {add}
                </div>
              </>
            )}
          </div>
        </>
      )}
      {editing && view && (
        <GoalEditor
          editing={editing}
          areas={view.areas}
          thisYear={view.today.year}
          returnFocusTo={opener}
          onSaved={follow}
          onClose={() => {
            setEditing(null);
            refocus();
          }}
        />
      )}
      {removing && (
        <GoalRemover
          goal={removing}
          returnFocusTo={opener}
          onDeleted={() => {
            setNotice(t.removed);
          }}
          onClose={() => {
            setRemoving(null);
            refocus();
          }}
        />
      )}
    </div>
  );
}
