import { useEffect, useId, useRef, useState } from "react";
import { strings } from "../../shared/lib/i18n";
import { keepTabInside } from "../../shared/lib/modal";
import { ActionError } from "../../shared/ui/ActionError";
import { useErrorDialog } from "../../shared/ui/ErrorDialog";
import { PendingFieldset, SlowNotice, Spinner } from "../../shared/ui/Pending";
import {
  DelegationFields,
  isDelegationComplete,
  type Delegation,
} from "../delegation/DelegationFields";
import type { MoveRequest } from "./dnd";
import { moveFailure, useMoveNextAction } from "./queries";

interface DelegateDialogProps {
  request: MoveRequest;
  onMoved: () => void;
  onCancel: () => void;
}

/** Pide persona y fecha antes de mandar una acción a Delegar (RN-37). Si el servidor la rechaza, sigue abierto con el aviso. */
export function DelegateDialog({ request, onMoved, onCancel }: DelegateDialogProps) {
  const dialogRef = useRef<HTMLDialogElement>(null);
  const id = useId();
  const [delegation, setDelegation] = useState<Delegation>({ delegatedTo: "", followUpDate: "" });
  const move = useMoveNextAction();
  const showError = useErrorDialog();
  const pending = move.isPending;
  const incomplete = !isDelegationComplete(delegation);

  useEffect(() => {
    const dialog = dialogRef.current;
    dialog?.showModal();
    // Foco en la persona: el navegador lo pone ahí al abrir, jsdom no.
    dialog?.querySelector("input")?.focus();
    return () => {
      dialog?.close();
    };
  }, []);

  function submit() {
    if (incomplete || pending) return;
    // mutateAsync y no mutate con onError: el diálogo de error tiene que abrirse aunque la persona ya haya salido de la pantalla.
    const run = () =>
      move
        .mutateAsync({
          id: request.actionId,
          contextId: request.toContextId,
          // Sin espacios de los extremos, como en el Inbox.
          delegatedTo: delegation.delegatedTo.trim(),
          followUpDate: delegation.followUpDate,
        })
        .then(onMoved);
    run().catch((error: unknown) => {
      showError(error, { title: strings.kanban.errors.moveTitle, retry: run });
    });
  }

  return (
    <dialog
      ref={dialogRef}
      className="kanban-move-dialog kanban-delegate"
      aria-labelledby={`${id}-heading`}
      onKeyDown={keepTabInside}
      onCancel={(event) => {
        // Esc llega como cancel: con el pedido en vuelo no se cierra, para no perder su resultado.
        event.preventDefault();
        if (!pending) onCancel();
      }}
    >
      <form
        onSubmit={(event) => {
          event.preventDefault();
          submit();
        }}
      >
        <h2 id={`${id}-heading`} className="kanban-move-title">
          {strings.kanban.delegateDialogTitle}
        </h2>
        <PendingFieldset pending={pending}>
          <DelegationFields value={delegation} onChange={setDelegation} />
        </PendingFieldset>
        <ActionError error={move.error} text={moveFailure} className="kanban-error" />
        <div className="kanban-delegate-actions">
          <button type="submit" className="kanban-primary" disabled={incomplete || pending}>
            {pending && <Spinner />}
            {pending ? strings.inbox.saving : strings.kanban.delegateConfirm}
          </button>
          <button type="button" className="kanban-secondary" disabled={pending} onClick={onCancel}>
            {strings.kanban.cancel}
          </button>
        </div>
        <SlowNotice pending={pending} />
      </form>
    </dialog>
  );
}
