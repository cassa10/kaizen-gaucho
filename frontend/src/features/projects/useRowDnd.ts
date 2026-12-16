import { touchDrag } from "../../shared/lib/touchDrag";
import { useEffect, useEffectEvent, type RefObject } from "react";
import {
  draggable,
  dropTargetForElements,
} from "@atlaskit/pragmatic-drag-and-drop/adapter/element-adapter";
import { combine } from "@atlaskit/pragmatic-drag-and-drop/combine";

// Todo el contacto con pdnd vive acá: la página solo recibe callbacks.

/** Orden nuevo al poner sourceId junto a targetId: antes, o después si after. Sin movimiento posible, el mismo orden. */
export function reorderIds(
  ids: string[],
  sourceId: string,
  targetId: string,
  after: boolean,
): string[] {
  if (sourceId === targetId || !ids.includes(sourceId) || !ids.includes(targetId)) return ids;
  const rest = ids.filter((id) => id !== sourceId);
  const at = rest.indexOf(targetId) + (after ? 1 : 0);
  return [...rest.slice(0, at), sourceId, ...rest.slice(at)];
}

// pdnd entrega los datos como unknown: la forma se valida antes de usarlos.
function projectIdOf(data: unknown): string | null {
  return typeof data === "object" &&
    data !== null &&
    "projectId" in data &&
    typeof data.projectId === "string"
    ? data.projectId
    : null;
}

/**
 * La fila se arrastra desde su asa y recibe otras filas. onDragging avisa al empezar y al terminar.
 * onDropOn recibe la fila soltada y si cayó en la mitad de abajo (after). Con disabled no se registra.
 */
export function useSortableRow(
  rowRef: RefObject<HTMLElement | null>,
  handleRef: RefObject<HTMLElement | null>,
  projectId: string,
  onDragging: (dragging: boolean) => void,
  onDropOn: (sourceId: string, targetId: string, after: boolean) => void,
  disabled: boolean,
) {
  const notify = useEffectEvent(onDragging);
  const dropOn = useEffectEvent(onDropOn);
  useEffect(() => {
    const element = rowRef.current;
    const dragHandle = handleRef.current;
    if (!element || !dragHandle || disabled) return;
    return combine(
      touchDrag(
        dragHandle,
        "[data-project-id]",
        ".projects-row-title",
        (target) => target === element,
        (active) => {
          notify(active);
        },
        (target, y) => {
          const id = target.dataset.projectId;
          const { top, height } = target.getBoundingClientRect();
          if (id) dropOn(projectId, id, y > top + height / 2);
        },
      ),
      draggable({
        element,
        dragHandle,
        getInitialData: () => ({ projectId }),
        onDragStart: () => {
          notify(true);
        },
        onDrop: () => {
          notify(false);
        },
      }),
      dropTargetForElements({
        element,
        onDrop: ({ source, self, location }) => {
          const sourceId = projectIdOf(source.data);
          if (sourceId === null) return;
          // Sin hitbox: la mitad se saca de la posición del puntero contra la fila.
          const { top, height } = self.element.getBoundingClientRect();
          dropOn(sourceId, projectId, location.current.input.clientY > top + height / 2);
        },
      }),
    );
  }, [rowRef, handleRef, projectId, disabled]);
}
