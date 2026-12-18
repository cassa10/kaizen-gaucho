import { useEffect, useRef, useState, type RefObject, type CSSProperties } from "react";
import { Link } from "react-router";
import { strings } from "../../shared/lib/i18n";
import { useModalDialog } from "../../shared/lib/modal";
import { ContextColorPicker } from "../../shared/ui/ContextColorPicker";
import { Icon } from "../../shared/ui/Icon";
import { HttpError } from "../inbox/queries";
import { useAreas, useChangeArea, type Area } from "./areaQueries";
import { EmojiPicker } from "./EmojiPicker";
import "./AreasPage.css";
import { AreaScores, ScoreSummary } from "./AreaScores";

const t = strings.areas;
const blank: Area = { id: "", name: "", color: "green", emoji: "" };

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
  const pending = change.isPending;
  const cancel = useRef<HTMLButtonElement>(null);
  useEffect(() => {
    if (confirm) cancel.current?.focus();
  }, [confirm]);
  const dialog = useModalDialog({ returnFocusTo, onClose, pending });
  const { name, color, emoji } = draft;
  const invalid = Array.from(name.trim()).length > 60;
  const error = change.error;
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
          change.mutate(
            confirm
              ? { id: area.id, remove: true }
              : { id: area.id, body: { name: name.trim(), color, emoji } },
            { onSuccess: onClose },
          );
        }}
      >
        {confirm ? (
          <p>{t.confirm(area.name)}</p>
        ) : (
          <>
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
          </>
        )}
        {error && (
          <p role="alert">
            {missing
              ? t.missing
              : error instanceof HttpError && error.reason
                ? error.reason
                : t.error}
          </p>
        )}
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
            {confirm ? t.remove : area.id ? strings.planning.update : t.create}
          </button>
        </div>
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
  const { data, isPending, refetch } = useAreas();
  const [scoring, setScoring] = useState<Area | null>(null);
  const [editing, setEditing] = useState<Area | null>(null);
  useEffect(() => {
    heading.current?.focus();
  }, []);
  function open(area: Area, button: HTMLButtonElement) {
    opener.current = button;
    setEditing(area);
  }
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
        <p role="status">{t.loading}</p>
      ) : !data ? (
        <>
          <p role="alert">{t.loadError}</p>
          <button type="button" onClick={() => void refetch()}>
            {strings.planning.retry}
          </button>
        </>
      ) : empty ? (
        <div className="areas-empty">
          <h2>{t.empty}</h2>
          <p>
            {strings.planning.areasPrompt} {t.example}
          </p>
          {add}
        </div>
      ) : (
        <ul className="areas-list">
          {data.areas.map((area) => (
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
              </button>
              <button
                type="button"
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
      )}
      {scoring && (
        <AreaScores
          area={scoring}
          returnFocusTo={opener}
          onClose={() => {
            setScoring(null);
            if (!opener.current?.isConnected) heading.current?.focus();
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
            if (!opener.current?.isConnected) heading.current?.focus();
          }}
        />
      )}
    </div>
  );
}
