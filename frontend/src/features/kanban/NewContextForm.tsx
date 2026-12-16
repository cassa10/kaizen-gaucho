import { useState } from "react";
import { announce } from "@atlaskit/pragmatic-drag-and-drop-live-region";
import { ContextColorPicker } from "../../shared/ui/ContextColorPicker";
import type { ContextColor } from "../../shared/lib/contextColors";
import { strings } from "../../shared/lib/i18n";
import { contextFailure, useCreateContext } from "./queries";

// Mismo criterio que el servidor: tras recortar, de 1 a 60 caracteres.
const NAME_MAX = 60;
const NAME_INPUT_ID = "kanban-context-name";
const NAME_HINT_ID = "kanban-context-name-hint";

interface NewContextFormProps {
  onClose: () => void;
}

/** Formulario inline para crear un contexto. Se cierra al crearlo o al cancelar. */
export function NewContextForm({ onClose }: NewContextFormProps) {
  const [name, setName] = useState("");
  // Sin elegir, el contexto nuevo queda en piedra (RN-51).
  const [color, setColor] = useState<ContextColor>("stone");
  const [error, setError] = useState<string | null>(null);
  const create = useCreateContext();
  const trimmed = name.trim();
  // El servidor cuenta runas: Array.from recorre code points, no unidades UTF-16 como .length.
  const length = Array.from(trimmed).length;
  const tooLong = length > NAME_MAX;
  const invalid = length === 0 || tooLong;

  function submit() {
    if (invalid || create.isPending) return;
    setError(null);
    create.mutate(
      { name: trimmed, color },
      {
        onSuccess: (context) => {
          announce(strings.kanban.contextCreated(context.name));
          onClose();
        },
        onError: (failure) => {
          setError(contextFailure(failure));
        },
      },
    );
  }

  return (
    <form
      className="kanban-new-context"
      aria-label={strings.kanban.newContextForm}
      onSubmit={(event) => {
        event.preventDefault();
        submit();
      }}
    >
      <label htmlFor={NAME_INPUT_ID}>{strings.kanban.contextNameLabel}</label>
      <input
        id={NAME_INPUT_ID}
        type="text"
        className="kanban-input"
        autoComplete="off"
        autoFocus
        aria-invalid={tooLong}
        aria-describedby={tooLong ? NAME_HINT_ID : undefined}
        value={name}
        onChange={(event) => {
          setName(event.target.value);
        }}
      />
      {tooLong && (
        <p id={NAME_HINT_ID} className="kanban-hint">
          {strings.kanban.contextNameTooLong}
        </p>
      )}
      <ContextColorPicker name={name} color={color} onChange={setColor} />
      {error && (
        <p role="alert" className="kanban-error">
          {error}
        </p>
      )}
      <div className="kanban-actions">
        <button type="submit" className="kanban-primary" disabled={invalid || create.isPending}>
          {strings.kanban.createContext}
        </button>
        <button
          type="button"
          className="kanban-secondary"
          onClick={() => {
            onClose();
          }}
        >
          {strings.kanban.cancel}
        </button>
      </div>
    </form>
  );
}
