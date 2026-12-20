import { useEffect, useId, useRef, useState, type RefObject } from "react";
import { classifyError } from "../../shared/lib/classifyError";
import { creation } from "../../api/creation";
import { strings } from "../../shared/lib/i18n";
import { useErrorDialog } from "../../shared/ui/ErrorDialog";
import { Notice } from "../../shared/ui/Notice";
import { PendingFieldset, SlowNotice, Spinner } from "../../shared/ui/Pending";
import {
  DELEGATE_CONTEXT_CODE,
  DelegationFields,
  isDelegationComplete,
  type Delegation,
} from "../delegation/DelegationFields";
import { useContexts } from "../inbox/queries";
import { actionFailure, useCreateNextAction } from "./queries";
import { OPTIONAL } from "../../state/optionalQuery";

interface NewActionFormProps {
  projectId: string;
  returnFocusTo: RefObject<HTMLElement | null>;
  onClose: () => void;
}

const NO_DELEGATION: Delegation = { delegatedTo: "", followUpDate: "" };

/** Alta de una acción en el proyecto. Al cerrarse devuelve el foco al botón que lo abrió. */
export function NewActionForm({ projectId, returnFocusTo, onClose }: NewActionFormProps) {
  const id = useId();
  const [title, setTitle] = useState("");
  const [contextId, setContextId] = useState("");
  const [delegation, setDelegation] = useState<Delegation>(NO_DELEGATION);
  const titleRef = useRef<HTMLInputElement>(null);
  const contexts = useContexts(OPTIONAL);
  const create = useCreateNextAction();
  const showError = useErrorDialog();
  const trimmed = title.trim();
  // Delegar (RN-37) se reconoce por el código del contexto elegido: pide persona y fecha.
  const delegate =
    contexts.data?.find((context) => context.id === contextId)?.code === DELEGATE_CONTEXT_CODE;
  const blocked =
    trimmed === "" ||
    contextId === "" ||
    (delegate && !isDelegationComplete(delegation)) ||
    create.isPending;
  const info = create.isError ? classifyError(create.error) : undefined;

  useEffect(() => {
    const opener = returnFocusTo.current;
    return () => {
      opener?.focus();
    };
  }, [returnFocusTo]);

  // Tocar cualquier campo da por leído el error del intento anterior.
  function edited() {
    if (create.isError) create.reset();
  }

  // Queda listo para la acción siguiente: el foco vuelve al título. El campo está bajo el fieldset que se deshabilita mientras se envía: el foco vuelve cuando la mutación terminó y el campo ya está habilitado.
  useEffect(() => {
    if (create.isSuccess) titleRef.current?.focus();
  }, [create.isSuccess]);

  function submit() {
    if (blocked) return;
    // mutateAsync y no mutate con onError: el diálogo de error tiene que abrirse aunque la persona ya haya salido de la pantalla.
    const request = creation({
      title: trimmed,
      context_id: contextId,
      project_id: projectId,
      ...(delegate
        ? {
            delegated_to: delegation.delegatedTo.trim(),
            follow_up_date: delegation.followUpDate,
          }
        : {}),
    });
    const run = () =>
      create.mutateAsync(request).then(() => {
        setTitle("");
        setContextId("");
        setDelegation(NO_DELEGATION);
      });
    run().catch((error: unknown) => {
      showError(error, { title: strings.projectDetail.errors.createActionTitle, retry: run });
    });
  }

  return (
    <form
      className="project-action-form"
      onSubmit={(event) => {
        event.preventDefault();
        submit();
      }}
    >
      <PendingFieldset pending={create.isPending} hasLiveRegions>
        <div className="project-field">
          <label htmlFor={`${id}-title`}>{strings.projectDetail.actionTitleLabel}</label>
          <input
            ref={titleRef}
            id={`${id}-title`}
            type="text"
            autoComplete="off"
            autoFocus
            required
            value={title}
            onChange={(event) => {
              setTitle(event.target.value);
              edited();
            }}
          />
          {/* Contenedor siempre montado: los lectores de pantalla anuncian el texto que se agrega. */}
          <p role="alert" className="project-action-error">
            {info?.display === "form" ? actionFailure(create.error) : ""}
          </p>
          {info?.display === "warning" && <Notice role="alert">{info.message}</Notice>}
        </div>
        <div className="project-field">
          <label htmlFor={`${id}-context`}>{strings.projectDetail.actionContextLabel}</label>
          <select
            id={`${id}-context`}
            required
            value={contextId}
            onChange={(event) => {
              setContextId(event.target.value);
              edited();
            }}
          >
            <option value="" disabled>
              {strings.inbox.contextPlaceholder}
            </option>
            {contexts.data?.map((context) => (
              <option key={context.id} value={context.id}>
                {context.name}
              </option>
            ))}
          </select>
          {contexts.isError && (
            <p role="alert" className="projects-error">
              {strings.inbox.errors.contexts}
            </p>
          )}
        </div>
        {delegate && (
          <DelegationFields
            value={delegation}
            onChange={(next) => {
              setDelegation(next);
              edited();
            }}
          />
        )}
      </PendingFieldset>
      <div className="project-dialog-actions">
        <button
          type="submit"
          className="project-save"
          disabled={blocked}
          aria-busy={create.isPending}
        >
          {create.isPending && <Spinner />}
          {strings.projectDetail.actionSave}
        </button>
        <button
          type="button"
          className="project-cancel"
          disabled={create.isPending}
          onClick={onClose}
        >
          {strings.projects.cancel}
        </button>
      </div>
      <SlowNotice pending={create.isPending} />
    </form>
  );
}
