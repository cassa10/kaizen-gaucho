import { useEffect, useRef, useState, type RefObject } from "react";
import { classifyError } from "../../shared/lib/classifyError";
import { strings } from "../../shared/lib/i18n";
import { useModalDialog } from "../../shared/lib/modal";
import { useErrorDialog } from "../../shared/ui/ErrorDialog";
import { Icon } from "../../shared/ui/Icon";
import { Notice } from "../../shared/ui/Notice";
import { PendingFieldset, SlowNotice, Spinner } from "../../shared/ui/Pending";
import { OPTIONAL } from "../../state/optionalQuery";
import { HttpError } from "../inbox/queries";
import { useAreas } from "../planning/areaQueries";
import { useProjectsByStatus } from "../projects/queries";
import { usePlaceNote, type Note } from "./noteQueries";
import { useResources } from "./resourceQueries";
import "./ResourcesPage.css";
import "./ReadingsPage.css";
import "./PlaceDialog.css";

const t = strings.notes.place;
type Type = Note["place"]["type"];
type Target = "project" | "area" | "resource";
const icons = {
  unfiled: "question",
  project: "projects",
  area: "planning",
  resource: "bookmark",
  archive: "archive",
} as const;

function placeText({ type, name }: Note["place"]) {
  if (type === "unfiled") return strings.notes.unfiled;
  if (type === "archive") return name ? t.archivedFrom(name) : t.names.archive;
  return `${t.names[type]} · ${name ?? ""}`;
}

export function placedMessage({ title, place }: Note) {
  if (place.type === "unfiled") return t.cleared(title);
  return t.moved(title, place.type === "archive" ? t.names.archive : placeText(place));
}

export function PlaceBadge({
  note: { place, pending },
}: {
  note: Pick<Note, "place" | "pending">;
}) {
  // Pendiente (RN-72): se ve como sin clasificar, sin perder de qué proyecto es.
  const unfiled = pending || place.type === "unfiled";
  return (
    <span className={unfiled ? "note-unfiled" : "note-place"}>
      <Icon name={unfiled ? icons.unfiled : icons[place.type]} />
      {pending ? t.closedProject(place.name ?? "") : placeText(place)}
    </span>
  );
}

export function PlaceButton({
  note,
  onClick,
}: {
  note: Note;
  onClick: (button: HTMLButtonElement) => void;
}) {
  const unfiled = note.place.type === "unfiled";
  return (
    <button
      type="button"
      className="reading-icon-button"
      data-tooltip={unfiled ? t.choose : t.change}
      aria-label={unfiled ? t.chooseFor(note.title) : t.changeFor(note.title)}
      aria-haspopup="dialog"
      onClick={(event) => {
        onClick(event.currentTarget);
      }}
    >
      <Icon name={unfiled ? "folderIn" : "swap"} />
    </button>
  );
}

/** Las opciones de cada tipo de lugar: proyectos sin cerrar, todas las áreas y recursos sin archivar. */
export function usePlaceLists() {
  const active = useProjectsByStatus("active", OPTIONAL);
  const paused = useProjectsByStatus("paused", OPTIONAL);
  const future = useProjectsByStatus("future", OPTIONAL);
  const areas = useAreas(OPTIONAL);
  const resources = useResources(OPTIONAL);
  return {
    project: {
      queries: [active, paused, future],
      options: [...(active.data ?? []), ...(paused.data ?? []), ...(future.data ?? [])].map(
        (p) => ({ id: p.id, name: p.title }),
      ),
    },
    area: {
      queries: [areas],
      options: (areas.data?.areas ?? []).map((a) => ({
        id: a.id,
        name: `${a.emoji} ${a.name}`.trim(),
      })),
    },
    resource: {
      queries: [resources],
      options: (resources.data?.resources ?? [])
        .filter((r) => !r.archived)
        .map((r) => ({ id: r.id, name: r.name })),
    },
  };
}

/** Elegir el único lugar de una nota. La app no sugiere ninguno: una nota sin clasificar abre sin nada marcado. */
export function PlaceDialog({
  note,
  returnFocusTo,
  onClose,
  onPlaced,
}: {
  note: Note;
  returnFocusTo: RefObject<HTMLElement | null>;
  onClose: () => void;
  onPlaced: (note: Note) => void;
}) {
  const current = note.place;
  const [type, setType] = useState<Type | null>(current.type === "unfiled" ? null : current.type);
  const [ids, setIds] = useState<Partial<Record<Type, string>>>({
    [current.type]: current.id ?? "",
  });
  const [tried, setTried] = useState(false);
  const form = useRef<HTMLFormElement>(null);
  const select = useRef<HTMLSelectElement>(null);
  const save = usePlaceNote();
  const showError = useErrorDialog();
  const pending = save.isPending;
  const dialog = useModalDialog({ returnFocusTo, onClose, pending });
  const lists = usePlaceLists();
  useEffect(() => {
    const radios = form.current;
    (
      radios?.querySelector<HTMLElement>("input:checked") ?? radios?.querySelector("input")
    )?.focus();
  }, []);

  const error = save.error;
  const info = error ? classifyError(error) : undefined;
  const missing = error instanceof HttpError && error.status === 404;
  const goneId = error instanceof HttpError && error.fields.id ? save.variables?.body.id : null;

  // El servidor avisó que el lugar actual ya no existe: tampoco se nombra.
  const currentGone = current.id !== null && current.id === goneId;

  const target: Target | null =
    type === "project" || type === "area" || type === "resource" ? type : null;
  let options: { id: string; name: string }[] = [];
  let loading = false;
  let failed = false;
  if (target) {
    const list = lists[target];
    loading = list.queries.some((query) => query.isPending);
    failed = !loading && list.queries.some((query) => query.data === undefined);
    options = list.options;
    // El lugar actual se ofrece aunque esté cerrado o archivado.
    if (
      current.type === target &&
      current.id !== null &&
      !currentGone &&
      !options.some((option) => option.id === current.id)
    )
      options = [...options, { id: current.id, name: current.name ?? "" }];
  }
  const ready = !loading && !failed && options.length > 0;
  // Un id que la lista ya no trae queda sin elegir.
  const id = target && options.some((option) => option.id === ids[target]) ? ids[target] : "";
  const required = tried && target !== null && ready && !id;
  const blocked = pending || missing || type === null || (target !== null && !ready);

  function option(value: Type) {
    const checked = type === value;
    return (
      <div key={value} className={checked ? "place-option is-checked" : "place-option"}>
        <label>
          <input
            type="radio"
            name="note-place"
            value={value}
            checked={checked}
            aria-labelledby={`note-place-${value}`}
            aria-describedby={value === "unfiled" ? undefined : `note-place-${value}-question`}
            onChange={() => {
              setType(value);
              setTried(false);
            }}
          />
          {value !== "unfiled" && (
            <span className="place-option-icon">
              <Icon name={icons[value]} />
            </span>
          )}
          <span>
            <strong id={`note-place-${value}`}>
              {value === "unfiled" ? t.unfiled : t.names[value]}
            </strong>
            {value !== "unfiled" && (
              <span id={`note-place-${value}-question`}>{t.questions[value]}</span>
            )}
          </span>
        </label>
        {checked && target && targetField(target)}
        {checked &&
          value === "archive" &&
          current.type !== "archive" &&
          current.name &&
          !currentGone && <p className="place-option-extra">{t.leaves(current.name)}</p>}
      </div>
    );
  }

  function targetField(value: Target) {
    if (loading)
      return (
        <p role="status" className="place-option-extra">
          {t.loading[value]}
        </p>
      );
    if (failed)
      return (
        <div className="place-option-extra">
          <p role="alert">{t.loadError[value]}</p>
          <button
            type="button"
            className="resource-button is-outline"
            onClick={() => {
              // El botón se va mientras carga: el foco pasa a la opción elegida.
              form.current?.querySelector<HTMLElement>("input:checked")?.focus();
              for (const query of lists[value].queries) void query.refetch();
            }}
          >
            {strings.errors.retry}
          </button>
        </div>
      );
    if (options.length === 0) return <p className="place-option-extra">{t.none[value]}</p>;
    return (
      <div className="place-option-extra">
        <label className="resource-field">
          {t.names[value]}
          <select
            ref={select}
            value={id}
            aria-invalid={required}
            aria-describedby={required ? "note-place-required" : undefined}
            onChange={(event) => {
              setIds({ ...ids, [value]: event.target.value });
            }}
          >
            <option value="">{t.pick[value]}</option>
            {options.map((item) => (
              <option key={item.id} value={item.id}>
                {item.name}
              </option>
            ))}
          </select>
        </label>
        {required && (
          <p id="note-place-required" role="alert">
            {t.required[value]}
          </p>
        )}
      </div>
    );
  }

  return (
    <dialog
      {...dialog}
      aria-labelledby="note-place-title"
      className="resource-dialog resource-editor place-dialog"
    >
      <h2 id="note-place-title">{t.title}</h2>
      <p className="place-note">{note.title}</p>
      {current.type !== "unfiled" && !currentGone && (
        <p className="place-current">
          {t.current} <PlaceBadge note={note} />
        </p>
      )}
      <form
        ref={form}
        onSubmit={(event) => {
          event.preventDefault();
          if (blocked) return;
          if (target && !id) {
            setTried(true);
            select.current?.focus();
            return;
          }
          const input = { id: note.id, body: target ? { type, id } : { type } };
          // mutateAsync y no mutate con onError: el diálogo de error tiene que abrirse aunque la persona ya haya salido de la pantalla.
          const run = () => save.mutateAsync(input).then(onPlaced);
          run().catch((failure: unknown) => {
            showError(failure, { title: t.saveError, retry: run });
          });
        }}
      >
        <PendingFieldset pending={pending}>
          <fieldset className="place-options" aria-labelledby="note-place-title">
            {(["project", "area", "resource", "archive"] as const).map(option)}
            <hr />
            {option("unfiled")}
          </fieldset>
        </PendingFieldset>
        {info?.display === "form" && (
          <p role="alert">
            {missing
              ? strings.notes.missing
              : error instanceof HttpError && error.reason
                ? error.reason
                : t.saveError}
          </p>
        )}
        {info?.display === "warning" && <Notice role="alert">{info.message}</Notice>}
        <div className="resource-editor-actions">
          <button
            type="button"
            className="resource-button is-outline"
            disabled={pending}
            onClick={onClose}
          >
            {strings.learning.cancel}
          </button>
          <button type="submit" className="resource-button" disabled={blocked}>
            {pending && <Spinner />}
            {t.save}
          </button>
        </div>
        <SlowNotice pending={pending} />
      </form>
    </dialog>
  );
}
