import { useEffect, useEffectEvent, type RefObject } from "react";
import {
  draggable,
  dropTargetForElements,
} from "@atlaskit/pragmatic-drag-and-drop/adapter/element-adapter";
import { decideDrop, type MoveRequest } from "./dnd";

// Todo el contacto con pdnd vive acá: los componentes solo reciben callbacks.

/** La tarjeta se arrastra desde su asa. onDragging avisa al empezar y al terminar. Con disabled no se registra. */
export function useDraggableCard(
  cardRef: RefObject<HTMLElement | null>,
  handleRef: RefObject<HTMLElement | null>,
  actionId: string,
  contextId: string,
  onDragging: (dragging: boolean) => void,
  disabled: boolean,
) {
  const notify = useEffectEvent(onDragging);
  useEffect(() => {
    const element = cardRef.current;
    const dragHandle = handleRef.current;
    if (!element || !dragHandle || disabled) return;
    return draggable({
      element,
      dragHandle,
      getInitialData: () => ({ actionId, contextId }),
      onDragStart: () => {
        notify(true);
      },
      onDrop: () => {
        notify(false);
      },
    });
  }, [cardRef, handleRef, actionId, contextId, disabled]);
}

/** Columna que recibe tarjetas. onOver avisa cuando una entra o sale; onMove recibe el movimiento al soltar. */
export function useDropColumn(
  columnRef: RefObject<HTMLElement | null>,
  contextId: string,
  onOver: (over: boolean) => void,
  onMove: (request: MoveRequest) => void,
) {
  const over = useEffectEvent(onOver);
  const move = useEffectEvent(onMove);
  useEffect(() => {
    const element = columnRef.current;
    if (!element) return;
    return dropTargetForElements({
      element,
      getData: () => ({ contextId }),
      onDragEnter: () => {
        over(true);
      },
      onDragLeave: () => {
        over(false);
      },
      onDrop: ({ source, self }) => {
        over(false);
        const request = decideDrop(source.data, self.data);
        if (request) move(request);
      },
    });
  }, [columnRef, contextId]);
}
