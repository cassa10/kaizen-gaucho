import { useEffect, useRef, useState } from "react";
import { Link } from "react-router";
import { strings } from "../../shared/lib/i18n";
import { ActionError } from "../../shared/ui/ActionError";
import { useErrorDialog } from "../../shared/ui/ErrorDialog";
import { Icon } from "../../shared/ui/Icon";
import { Notice } from "../../shared/ui/Notice";
import { PendingFieldset, SlowNotice, Spinner } from "../../shared/ui/Pending";
import { Skeleton } from "../../shared/ui/Skeleton";
import { HttpError } from "../inbox/queries";
import { useAnnualVision, useSaveVision, useVisionHistory } from "./queries";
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

function VisionHistory() {
  const { data, isPending, isFetching, refetch } = useVisionHistory();

  return (
    <section className="vision-history" aria-labelledby="vision-history-title">
      <h2 id="vision-history-title">{t.history.title}</h2>
      {isPending ? (
        <Skeleton label={t.history.loading} rows={2} />
      ) : !data ? (
        <>
          <p role="alert">{t.history.error}</p>
          <button type="button" disabled={isFetching} onClick={() => void refetch()}>
            {t.retry}
          </button>
        </>
      ) : data.length === 0 ? (
        <p>{t.history.empty}</p>
      ) : (
        <ul>
          {data.map(({ year, text }) => (
            <li key={year}>
              <details>
                <summary>{year}</summary>
                <p className="vision-entry">{text}</p>
              </details>
            </li>
          ))}
        </ul>
      )}
    </section>
  );
}

export function AnnualVisionPage() {
  const heading = useRef<HTMLHeadingElement>(null);
  const { data, isPending } = useAnnualVision();
  const save = useSaveVision();
  const showError = useErrorDialog();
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

  // mutateAsync y no mutate con onError: el diálogo de error tiene que abrirse aunque la persona ya haya salido de la pantalla.
  function submit(body: { year: number; text: string }) {
    const run = () => save.mutateAsync(body).then(closeEditor);
    run().catch((error: unknown) => {
      showError(error, { title: t.saveErrorTitle, retry: run });
    });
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
      {data?.renewal_due && (
        <Notice role="status">
          <span>
            {t.renewalDue} <a href="#vision-text">{t.renew}</a>
          </span>
        </Notice>
      )}
      <div className="vision-road" aria-hidden="true" />
      {isPending ? (
        <Skeleton label={t.loading} rows={2} />
      ) : !data ? null : editing ? (
        <form
          onSubmit={(event) => {
            event.preventDefault();
            if (draft?.text.trim() && !save.isPending) submit(draft);
          }}
        >
          <PendingFieldset pending={save.isPending}>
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
          </PendingFieldset>
          <ActionError error={save.error} text={failure} />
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
              {save.isPending && <Spinner />}
              {save.isPending ? t.saving : data.text ? t.update : t.save}
            </button>
          </div>
          <SlowNotice pending={save.isPending} />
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
      <VisionHistory />
    </div>
  );
}
