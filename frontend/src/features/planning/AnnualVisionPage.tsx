import { useEffect, useRef, useState } from "react";
import { Link } from "react-router";
import { strings } from "../../shared/lib/i18n";
import { Icon } from "../../shared/ui/Icon";
import { HttpError } from "../inbox/queries";
import { useAnnualVision, useSaveVision } from "./queries";
import "./AnnualVisionPage.css";

const t = strings.planning;
const dateFormat = new Intl.DateTimeFormat("es-AR", {
  day: "numeric",
  month: "long",
  timeZone: "UTC",
});

function failure(error: unknown) {
  if (error instanceof HttpError) {
    if (error.status === 413) return t.tooLong;
    if (error.fields.year) return t.yearChanged;
    if (error.reason) return error.reason;
  }
  return t.saveError;
}

export function AnnualVisionPage() {
  const heading = useRef<HTMLHeadingElement>(null);
  const { data, isPending, refetch } = useAnnualVision();
  const save = useSaveVision();
  // El borrador conserva su año aunque una recarga de fondo ya traiga el siguiente.
  const [draft, setDraft] = useState<{ year: number; text: string } | null>(null);
  const year = draft?.year ?? data?.year;
  const editing = draft !== null || !data?.text;
  useEffect(() => {
    heading.current?.focus();
  }, []);
  function closeEditor() {
    setDraft(null);
    save.reset();
    heading.current?.focus();
  }

  return (
    <div className="annual-vision">
      <Link className="vision-back" to="/planificacion">
        <Icon name="next" />
        {strings.shell.planning}
      </Link>
      <div className="vision-title">
        <h1 ref={heading} tabIndex={-1}>
          {t.vision}
        </h1>
        <span>{year}</span>
      </div>
      <div className="vision-road" aria-hidden="true" />
      {isPending ? (
        <p role="status">{t.loading}</p>
      ) : !data ? (
        <div>
          <p role="alert">{t.loadError}</p>
          <button type="button" onClick={() => void refetch()}>
            {t.retry}
          </button>
        </div>
      ) : editing ? (
        <form
          onSubmit={(event) => {
            event.preventDefault();
            if (draft?.text.trim() && !save.isPending)
              save.mutate(draft, { onSuccess: closeEditor });
          }}
        >
          <label htmlFor="vision-text">{t.visionPrompt}</label>
          <textarea
            id="vision-text"
            value={draft?.text ?? ""}
            placeholder={t.placeholder}
            readOnly={save.isPending}
            onChange={(event) => {
              setDraft({ year: draft?.year ?? data.year, text: event.target.value });
            }}
          />
          {save.isError && <p role="alert">{failure(save.error)}</p>}
          <div className="vision-actions">
            {data.text && (
              <button
                type="button"
                className="vision-cancel"
                disabled={save.isPending}
                onClick={closeEditor}
              >
                {t.cancel}
              </button>
            )}
            <button disabled={!draft?.text.trim() || save.isPending} type="submit">
              {save.isPending ? t.saving : data.text ? t.update : t.save}
            </button>
          </div>
        </form>
      ) : (
        <>
          <p className="vision-entry">{data.text}</p>
          <div className="vision-actions">
            {data.updated_on && (
              <time dateTime={data.updated_on}>
                {t.updated(dateFormat.format(new Date(data.updated_on)))}
              </time>
            )}
            <button
              type="button"
              onClick={() => {
                setDraft({ year: data.year, text: data.text });
              }}
            >
              <Icon name="pencil" />
              {t.edit}
            </button>
          </div>
        </>
      )}
    </div>
  );
}
