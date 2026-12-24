import { ActionError } from "../../shared/ui/ActionError";
import { useErrorDialog } from "../../shared/ui/ErrorDialog";
import { Icon } from "../../shared/ui/Icon";
import { SlowNotice, Spinner } from "../../shared/ui/Pending";
import { Skeleton } from "../../shared/ui/Skeleton";
import { useEffect, useRef, useState, type RefObject, type ReactNode } from "react";
import { creation } from "../../api/creation";
import { strings } from "../../shared/lib/i18n";
import { useModalDialog } from "../../shared/lib/modal";
import { HttpError } from "../inbox/queries";
import { PlacedNotes } from "../learning/PlacedNotes";
import { useScores, useChangeScore, type Area, type Score } from "./areaQueries";
import "./AreaScores.css";
import { OPTIONAL } from "../../state/optionalQuery";

const t = strings.areas;
const date = new Intl.DateTimeFormat("es-AR", { dateStyle: "medium" });
const hour = new Intl.DateTimeFormat("es-AR", { timeStyle: "short" });

function relativeDate(timestamp: string) {
  const day = new Date(timestamp);
  const today = new Date();
  const days =
    (Date.UTC(today.getFullYear(), today.getMonth(), today.getDate()) -
      Date.UTC(day.getFullYear(), day.getMonth(), day.getDate())) /
    86400000;
  if (days < 0 || days > 30) return date.format(day);
  const label = new Intl.RelativeTimeFormat("es-AR", { numeric: "auto" }).format(-days, "day");
  return label.charAt(0).toUpperCase() + label.slice(1);
}

function Delta({ current, previous }: { current: Score; previous?: Score }) {
  if (!previous) return null;
  const diff = current.score - previous.score;
  return (
    <small>
      {diff > 0 ? "↑" : diff < 0 ? "↓" : "→"} {Math.abs(diff)}
    </small>
  );
}

function Current({ scores }: { scores: Score[] }) {
  const last = scores.at(-1);
  return last ? (
    <span className="area-current">
      <strong>{last.score}</strong>/10 <Delta current={last} previous={scores.at(-2)} />
    </span>
  ) : (
    <span>{t.unscored}</span>
  );
}

type TrendProps = { scores: Score[]; color: Area["color"] };
function Trend({ scores, color, compact = false }: TrendProps & { compact?: boolean }) {
  const width = compact ? 96 : 400;
  const height = compact ? 40 : 112;
  const start = new Date(scores[0].scored_at).getTime();
  const span = new Date(scores[scores.length - 1].scored_at).getTime() - start;
  const points = scores.map(({ score, scored_at }, index) => ({
    x: span
      ? (width * (new Date(scored_at).getTime() - start)) / span
      : width * (scores.length === 1 ? 0.5 : index / (scores.length - 1)),
    y: (height * (10 - score)) / 9,
  }));
  const line = points.map(({ x, y }) => String(x) + "," + String(y)).join(" ");
  return (
    <svg
      className="area-trend"
      aria-hidden="true"
      viewBox={`-6 -6 ${String(width + 12)} ${String(height + 12)}`}
      style={{
        color: `light-dark(var(--ctx-${color}),color-mix(in srgb,var(--ctx-${color}) 64%,white))`,
      }}
    >
      {!compact &&
        [0, 1, 2, 3].map((n) => (
          <line
            key={n}
            x1="0"
            x2={width}
            y1={(height * n) / 3}
            y2={(height * n) / 3}
            stroke="var(--color-divider)"
            strokeDasharray="3 3"
          />
        ))}
      {scores.length > 1 && (
        <>
          <polygon
            points={`0,${String(height)} ${line} ${String(width)},${String(height)}`}
            fill="currentColor"
            opacity=".1"
          />
          <polyline
            points={line}
            fill="none"
            stroke="currentColor"
            strokeWidth="2.5"
            strokeLinejoin="round"
          />
        </>
      )}
      {points.map(({ x, y }, index) => {
        const last = index === points.length - 1;
        return !last && (compact || points.length > 40) ? null : (
          <circle
            key={index}
            cx={x}
            cy={y}
            r={compact ? 2.4 : 4}
            stroke="currentColor"
            strokeWidth="2"
            fill={last ? "currentColor" : "var(--color-bg)"}
          />
        );
      })}
    </svg>
  );
}

export function ScoreSummary({ scores, color }: TrendProps) {
  const last = scores.at(-1);
  return (
    <span className="area-summary">
      {last ? (
        <>
          <span>
            <Current scores={scores} />
            <time dateTime={last.scored_at}>{relativeDate(last.scored_at)}</time>
          </span>
          <Trend compact scores={scores} color={color} />
        </>
      ) : (
        <>
          <span>{t.unscored}</span>
          <b>＋ {t.rate}</b>
        </>
      )}
    </span>
  );
}

function scoreDetail(s: Score) {
  const when = new Date(s.scored_at);
  return `${date.format(when)} · ${hour.format(when)} · ${String(s.score)}/10`;
}

function Evolution({
  scores,
  color,
  disabled,
  onRemove,
}: TrendProps & { disabled: boolean; onRemove: (s: Score, button: HTMLButtonElement) => void }) {
  const [period, setPeriod] = useState(3);
  const from = new Date();
  if (period === 2) from.setFullYear(from.getFullYear() - 1);
  else from.setDate(from.getDate() - (period === 0 ? 30 : 90));
  const visible = period === 3 ? scores : scores.filter((s) => new Date(s.scored_at) >= from);
  const first = visible[0],
    last = visible.at(-1);
  return (
    <>
      <div className="area-period">
        <h3>{t.evolution}</h3>
        <div>
          {t.periods.map((name, i) => (
            <button
              type="button"
              key={name}
              aria-pressed={period === i}
              onClick={() => {
                setPeriod(i);
              }}
            >
              {name}
            </button>
          ))}
        </div>
      </div>
      {!last ? (
        <p>{t.noScores}</p>
      ) : (
        <>
          <div className="area-chart">
            <div aria-hidden="true">
              <span>10</span>
              <span>7</span>
              <span>4</span>
              <span>1</span>
            </div>
            <Trend scores={visible} color={color} />
          </div>
          <div className="area-scale">
            {date.format(new Date(first.scored_at)) !== date.format(new Date(last.scored_at)) && (
              <span>{date.format(new Date(first.scored_at))}</span>
            )}
            <span>{date.format(new Date(last.scored_at))}</span>
          </div>
          <h3 id="area-history">{t.history}</h3>
          <table aria-labelledby="area-history">
            <tbody>
              {[...visible].reverse().map((s, i) => (
                <tr key={s.id}>
                  <td>
                    <time dateTime={s.scored_at}>
                      {date.format(new Date(s.scored_at))} · {hour.format(new Date(s.scored_at))}
                    </time>
                  </td>
                  <td>{s.score}/10</td>
                  <td>
                    <Delta current={s} previous={scores.at(-i - 2)} />
                  </td>
                  <td>
                    <button
                      type="button"
                      className="area-score-remove"
                      disabled={disabled}
                      aria-haspopup="dialog"
                      aria-label={t.removeScore + " · " + scoreDetail(s)}
                      onClick={(event) => {
                        onRemove(s, event.currentTarget);
                      }}
                    >
                      <Icon name="trash" />
                    </button>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </>
      )}
    </>
  );
}

interface Props {
  area: Area;
  returnFocusTo: RefObject<HTMLElement | null>;
  onClose: () => void;
  children: ReactNode;
}
export function AreaScores({ area, returnFocusTo, onClose, children }: Props) {
  const history = useScores(area.id, OPTIONAL);
  const change = useChangeScore(area.id);
  const showError = useErrorDialog();
  const [removing, setRemoving] = useState<Score>();
  const opener = useRef<HTMLButtonElement>(null);
  const close = useRef<HTMLButtonElement>(null);
  const [draft, setDraft] = useState<number>();
  const dialog = useModalDialog({ returnFocusTo, onClose, pending: change.isPending });
  const scores = history.data;
  const last = scores?.at(-1);
  const deleting = change.variables !== undefined && "remove" in change.variables;
  useEffect(() => {
    if (deleting && change.isSuccess && !removing) close.current?.focus();
  }, [deleting, change.isSuccess, removing]);
  const error = deleting ? history.error : (change.error ?? history.error);
  const missing = error instanceof HttpError && error.status === 404;

  // mutateAsync y no mutate con onError: el diálogo de error tiene que abrirse aunque la persona ya haya salido de la pantalla.
  function send(variables: Parameters<typeof change.mutate>[0], done: () => void) {
    const run = () => change.mutateAsync(variables).then(done);
    run().catch((failure: unknown) => {
      showError(failure, { title: t.errorTitle, retry: run });
    });
  }

  return (
    <>
      <dialog {...dialog} className="area-scores" aria-labelledby="score-title">
        <div className="area-score-head">
          {t.title}
          <button
            type="button"
            disabled={change.isPending}
            ref={close}
            aria-label={t.closeScores}
            onClick={onClose}
          >
            ×
          </button>
        </div>
        <h2 id="score-title">
          {children}
          {area.name}
        </h2>
        {history.isPending ? (
          <Skeleton label={t.loadingScores} rows={2} />
        ) : missing ? (
          <p role="alert">{t.missing}</p>
        ) : !scores ? (
          <>
            <p role="alert">{t.loadScoresError}</p>
            <button type="button" onClick={() => void history.refetch()}>
              {strings.planning.retry}
            </button>
          </>
        ) : (
          <>
            <div className="area-summary">
              <Current scores={scores} />
              {last && (
                <time dateTime={last.scored_at}>{date.format(new Date(last.scored_at))}</time>
              )}
            </div>
            <fieldset disabled={change.isPending} aria-busy={change.isPending}>
              <legend>{t.question}</legend>
              <div className="area-values">
                {Array.from({ length: 10 }, (_, i) => i + 1).map((value) => (
                  <button
                    type="button"
                    key={value}
                    aria-pressed={draft === value}
                    onClick={() => {
                      change.reset();
                      setDraft(value);
                    }}
                  >
                    {value}
                  </button>
                ))}
              </div>
              <div className="area-scale">
                <span>{t.low}</span>
                <span>{t.high}</span>
              </div>
            </fieldset>
            <button
              type="button"
              disabled={!draft || change.isPending}
              className="area-score-save"
              onClick={() => {
                if (draft)
                  send(creation({ score: draft }), () => {
                    setDraft(undefined);
                  });
              }}
            >
              {change.isPending && <Spinner />}
              {t.saveScore}
              {draft && ` · ${String(draft)}/10`}
            </button>
            <SlowNotice pending={change.isPending} />
            {change.isSuccess && <p role="status">{deleting ? t.removedScore : t.savedScore}</p>}
            <ActionError error={deleting ? null : change.error} text={() => t.error} />
          </>
        )}
        {!missing && <PlacedNotes type="area" id={area.id} heading={close} />}
        {scores && !missing && (
          <>
            <hr />
            {last ? (
              <Evolution
                scores={scores}
                color={area.color}
                disabled={change.isPending}
                onRemove={(s, button) => {
                  opener.current = button;
                  change.reset();
                  setRemoving(s);
                }}
              />
            ) : (
              <div className="areas-empty">
                <div className="areas-field" aria-hidden="true" />
                <h3>{t.firstScore}</h3>
                <p>{t.firstHint}</p>
              </div>
            )}
          </>
        )}
      </dialog>
      {removing && (
        <RemoveScore
          area={area}
          score={removing}
          returnFocusTo={opener}
          pending={change.isPending}
          error={change.error}
          onClose={() => {
            change.reset();
            setRemoving(undefined);
          }}
          onConfirm={() => {
            send({ remove: removing.id }, () => {
              setRemoving(undefined);
            });
          }}
        />
      )}
    </>
  );
}

function RemoveScore({
  area,
  score,
  returnFocusTo,
  pending,
  error,
  onClose,
  onConfirm,
}: Omit<Props, "children"> & {
  score: Score;
  pending: boolean;
  error: Error | null;
  onConfirm: () => void;
}) {
  const dialog = useModalDialog({ returnFocusTo, pending, onClose });
  const missing = error instanceof HttpError && error.status === 404;
  return (
    <dialog
      {...dialog}
      className="area-editor"
      aria-labelledby="score-remove-title"
      aria-describedby="score-remove-body"
    >
      <h2 id="score-remove-title">{t.removeScore}</h2>
      <p id="score-remove-body">{t.confirmScore(area.name, scoreDetail(score))}</p>
      <ActionError error={error} text={() => (missing ? t.missingScore : t.error)} />
      <div className="area-actions">
        <button type="button" className="area-cancel" disabled={pending} onClick={onClose}>
          {strings.planning.cancel}
        </button>
        <button
          type="button"
          className="area-danger"
          disabled={pending || missing}
          onClick={onConfirm}
        >
          {pending && <Spinner />}
          {t.removeScore}
        </button>
      </div>
    </dialog>
  );
}
