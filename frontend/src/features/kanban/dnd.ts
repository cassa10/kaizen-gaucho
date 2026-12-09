/** Una acción que cambia de contexto. Lo usan el arrastre y el menú "Mover a columna…". */
export interface MoveRequest {
  actionId: string;
  fromContextId: string;
  toContextId: string;
}

// pdnd entrega los datos como unknown: la forma se valida antes de decidir.
function isCardDrag(data: unknown): data is { actionId: string; contextId: string } {
  return (
    typeof data === "object" &&
    data !== null &&
    "actionId" in data &&
    typeof data.actionId === "string" &&
    "contextId" in data &&
    typeof data.contextId === "string"
  );
}

function isColumnDrop(data: unknown): data is { contextId: string } {
  return (
    typeof data === "object" &&
    data !== null &&
    "contextId" in data &&
    typeof data.contextId === "string"
  );
}

/** Al soltar una tarjeta en una columna: mueve solo si el contexto destino es otro. */
export function decideDrop(source: unknown, target: unknown): MoveRequest | null {
  if (!isCardDrag(source) || !isColumnDrop(target)) return null;
  if (source.contextId === target.contextId) return null;
  return {
    actionId: source.actionId,
    fromContextId: source.contextId,
    toContextId: target.contextId,
  };
}
