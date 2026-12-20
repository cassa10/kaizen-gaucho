import { useId, useState } from "react";
import type { components } from "../../api/generated/schema";
import { classifyError } from "../../shared/lib/classifyError";
import { useErrorDialog } from "../../shared/ui/ErrorDialog";
import { Icon } from "../../shared/ui/Icon";
import { Notice } from "../../shared/ui/Notice";
import { PendingFieldset, SlowNotice, Spinner } from "../../shared/ui/Pending";
import { strings } from "../../shared/lib/i18n";
import { useMe } from "../auth/queries";
import { HttpError } from "../inbox/queries";
import { formatInstantDay } from "../inbox/time";
import { postponeFailure, usePostponeProject } from "./queries";
import { OPTIONAL } from "../../state/optionalQuery";

type ProjectDetail = components["schemas"]["ProjectDetail"];

// Desde la 3.ª postergación hay un aviso amable (RN-47). Se calcula al leer el historial: no se guarda un contador.
const NOTICE_FROM = 3;
const copy = strings.projectDetail.postpone;

/** Fecha objetivo del proyecto: postergarla con un motivo (RN-47) y ver el historial de postergaciones. */
export function PostponeSection({ detail }: { detail: ProjectDetail }) {
  const id = useId();
  const me = useMe(OPTIONAL);
  const postpone = usePostponeProject(detail.id);
  const showError = useErrorDialog();
  const [newDate, setNewDate] = useState("");
  const [reason, setReason] = useState("");
  const { target_date: targetDate, postponements } = detail;
  // Sin la zona de la cuenta no se muestra ninguna fecha: no se usa la del navegador.
  const timeZone = me.data?.timezone;
  const trimmed = reason.trim();
  const blocked = newDate === "" || trimmed === "" || postpone.isPending;
  const fields: Partial<Record<string, string>> =
    postpone.error instanceof HttpError ? postpone.error.fields : {};
  const info = postpone.isError ? classifyError(postpone.error) : undefined;
  // El 422 con motivo por campo se ve junto al campo; cualquier otro error de formulario, en el aviso general. Un 5xx va al diálogo.
  const failure =
    info?.display === "form" && fields.new_date === undefined && fields.reason === undefined
      ? postponeFailure(postpone.error)
      : "";

  // Tocar cualquier campo da por leído el resultado del intento anterior.
  function edited() {
    if (postpone.isError || postpone.isSuccess) postpone.reset();
  }

  function submit() {
    if (blocked) return;
    // mutateAsync y no mutate con onError: el diálogo de error tiene que abrirse aunque la persona ya haya salido de la pantalla.
    const run = () =>
      postpone.mutateAsync({ new_date: newDate, reason: trimmed }).then(() => {
        setNewDate("");
        setReason("");
      });
    run().catch((error: unknown) => {
      showError(error, { title: copy.errorTitle, retry: run });
    });
  }

  return (
    <>
      <section className="project-section">
        <h2 className="project-section-title">
          <Icon name="today" />
          {copy.title}
        </h2>
        {targetDate === null ? (
          <p className="projects-empty">{copy.noTargetDate}</p>
        ) : (
          <>
            {timeZone !== undefined && <p>{formatInstantDay(targetDate, timeZone)}</p>}
            <details>
              <summary className="project-cancel">{copy.submit}</summary>
              <form
                className="project-action-form"
                onSubmit={(event) => {
                  event.preventDefault();
                  submit();
                }}
              >
                <PendingFieldset pending={postpone.isPending} hasLiveRegions>
                  <div className="project-field">
                    <label htmlFor={`${id}-date`}>{copy.newDateLabel}</label>
                    <input
                      id={`${id}-date`}
                      type="date"
                      required
                      aria-invalid={fields.new_date !== undefined}
                      aria-describedby={`${id}-date-error`}
                      value={newDate}
                      onChange={(event) => {
                        setNewDate(event.target.value);
                        edited();
                      }}
                    />
                    {/* Contenedor siempre montado: los lectores de pantalla anuncian el texto que se agrega. */}
                    <p id={`${id}-date-error`} role="alert" className="project-action-error">
                      {fields.new_date}
                    </p>
                  </div>
                  <div className="project-field">
                    <label htmlFor={`${id}-reason`}>{copy.reasonLabel}</label>
                    <textarea
                      id={`${id}-reason`}
                      rows={2}
                      required
                      aria-invalid={fields.reason !== undefined}
                      aria-describedby={`${id}-reason-error`}
                      value={reason}
                      onChange={(event) => {
                        setReason(event.target.value);
                        edited();
                      }}
                    />
                    <p id={`${id}-reason-error`} role="alert" className="project-action-error">
                      {fields.reason}
                    </p>
                  </div>
                </PendingFieldset>
                <p role="alert" className="project-action-error">
                  {failure}
                </p>
                {info?.display === "warning" && <Notice role="alert">{info.message}</Notice>}
                <p role="status">{postpone.isSuccess ? copy.saved : ""}</p>
                <div className="project-dialog-actions">
                  <button
                    type="submit"
                    className="project-save"
                    disabled={blocked}
                    aria-busy={postpone.isPending}
                  >
                    {postpone.isPending && <Spinner />}
                    {copy.submit}
                  </button>
                </div>
                <SlowNotice pending={postpone.isPending} />
              </form>
            </details>
            {postponements.length >= NOTICE_FROM && (
              <p role="status" className="projects-note">
                {copy.notice(postponements.length)}
              </p>
            )}
          </>
        )}
      </section>
      {timeZone !== undefined && postponements.length > 0 && (
        <section className="project-section">
          <details>
            <summary className="project-section-title">{copy.historyTitle}</summary>
            <ul className="projects-list">
              {postponements.map((entry) => (
                <li key={entry.id} className="projects-row">
                  <span>
                    {copy.entry(
                      formatInstantDay(entry.previous_date, timeZone),
                      formatInstantDay(entry.new_date, timeZone),
                    )}
                  </span>
                  <span className="projects-row-title">{entry.reason}</span>
                  <span className="projects-row-meta">
                    {copy.postponedOn(formatInstantDay(entry.postponed_at, timeZone))}
                  </span>
                </li>
              ))}
            </ul>
          </details>
        </section>
      )}
    </>
  );
}
