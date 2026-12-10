import { useEffect, useId, useRef, useState } from "react";
import { strings } from "../../shared/lib/i18n";
import { keepTabInside } from "../../shared/lib/modal";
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
    move.mutate(
      {
        id: request.actionId,
        contextId: request.toContextId,
        // Sin espacios de los extremos, como en el Inbox.
        delegatedTo: delegation.delegatedTo.trim(),
        followUpDate: delegation.followUpDate,
      },
      { onSuccess: onMoved },
    );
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
        <DelegationFields value={delegation} onChange={setDelegation} />
        {move.isError && (
          <p role="alert" className="kanban-error">
            {moveFailure(move.error)}
          </p>
        )}
        <div className="kanban-delegate-actions">
          <button type="submit" className="kanban-primary" disabled={incomplete || pending}>
            {pending ? strings.inbox.saving : strings.kanban.delegateConfirm}
          </button>
          <button type="button" className="kanban-secondary" disabled={pending} onClick={onCancel}>
            {strings.kanban.cancel}
          </button>
        </div>
      </form>
    </dialog>
  );
}
