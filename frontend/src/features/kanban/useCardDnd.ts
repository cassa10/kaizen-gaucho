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
  onMove: (request: MoveRequest) => void,
) {
  const move = useEffectEvent(onMove);
  const notify = useEffectEvent(onDragging);
  useEffect(() => {
    const element = cardRef.current;
    const dragHandle = handleRef.current;
    if (!element || !dragHandle || disabled) return;
    const stopTouch = touchDrag(
      dragHandle,
      { actionId, contextId },
      (active) => {
        notify(active);
      },
      (request) => {
        move(request);
      },
    );
    const stopMouse = draggable({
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
    return () => {
      stopTouch();
      stopMouse();
    };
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
    element.dataset.dropContext = contextId;
    const unregister = dropTargetForElements({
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
    return () => {
      delete element.dataset.dropContext;
      unregister();
    };
  }, [columnRef, contextId]);
}

// En pantallas táctiles el navegador puede desplazar la página sin iniciar el arrastre nativo.
// Solo el asa captura el dedo. El resto de la tarjeta conserva el scroll normal.
function touchDrag(
  handle: HTMLElement,
  source: { actionId: string; contextId: string },
  notify: (active: boolean) => void,
  move: (request: MoveRequest) => void,
) {
  let active: PointerEvent | null = null;
  let preview: HTMLElement | null = null;
  let target: HTMLElement | null = null;
  let timer = 0;
  let nextSlide = 0;

  function hit(x: number, y: number) {
    return document.elementFromPoint(x, y)?.closest<HTMLElement>("[data-drop-context]") ?? null;
  }

  function reset() {
    active = null;
    window.clearInterval(timer);
    target?.removeAttribute("data-touch-over");
    target = null;
    if (preview) {
      preview.remove();
      preview = null;
      notify(false);
    }
  }

  function start(event: PointerEvent) {
    if (event.pointerType !== "touch" || !event.isPrimary || active) return;
    event.preventDefault();
    handle.setPointerCapture(event.pointerId);
    active = event;
  }

  function highlight(x: number, y: number) {
    const next = hit(x, y);
    if (next === target) return;
    target?.removeAttribute("data-touch-over");
    target = next;
    if (target && target.dataset.dropContext !== source.contextId) {
      target.setAttribute("data-touch-over", "");
    }
  }

  // Mantener el dedo cerca del borde permite alcanzar grupos y columnas fuera de vista.
  function scrollAtEdge() {
    if (!active) return;
    const { clientX: x, clientY: y } = active;
    const dy = y < 48 ? -16 : y > window.innerHeight - 96 ? 16 : 0;
    if (dy) window.scrollBy(0, dy);
    const board = target?.closest(".kanban-board");
    if (board && board.scrollWidth > board.clientWidth && performance.now() >= nextSlide) {
      const bounds = board.getBoundingClientRect();
      const direction = x < bounds.left + 28 ? -1 : x > bounds.right - 28 ? 1 : 0;
      if (direction && target) {
        board.scrollBy({ left: direction * target.offsetWidth });
        nextSlide = performance.now() + 450;
      }
    }
    highlight(x, y);
  }

  function track(event: PointerEvent) {
    if (active?.pointerId !== event.pointerId) return;
    const { clientX: x, clientY: y } = event;
    if (!preview) {
      if (Math.hypot(x - active.clientX, y - active.clientY) < 6) return;
      notify(true);
      preview = document.createElement("div");
      preview.className = "kanban-touch-preview";
      preview.setAttribute("aria-hidden", "true");
      preview.textContent =
        handle.parentElement?.querySelector(".kanban-card-title")?.textContent ?? "";
      document.body.append(preview);
      nextSlide = performance.now() + 350;
      timer = window.setInterval(scrollAtEdge, 32);
    }
    preview.style.left = `${String(Math.max(8, Math.min(x - 48, window.innerWidth - preview.offsetWidth - 8)))}px`;
    preview.style.top = `${String(y < 90 ? y + 32 : y - preview.offsetHeight - 24)}px`;
    active = event;
    highlight(x, y);
  }

  function finish(event: PointerEvent) {
    if (active?.pointerId !== event.pointerId) return;
    const contextId =
      event.type === "pointerup" && preview
        ? hit(event.clientX, event.clientY)?.dataset.dropContext
        : undefined;
    reset();
    const request = decideDrop(source, { contextId });
    if (request) move(request);
  }

  function preventNative(event: Event) {
    if (active) event.preventDefault();
  }

  const listeners = new AbortController();
  const options = { signal: listeners.signal };
  handle.addEventListener("pointerdown", start, options);
  handle.addEventListener("pointermove", track, options);
  handle.addEventListener("pointerup", finish, options);
  handle.addEventListener("pointercancel", finish, options);
  handle.addEventListener("lostpointercapture", finish, options);
  handle.addEventListener("contextmenu", preventNative, options);
  handle.parentElement?.addEventListener("dragstart", preventNative, options);
  return () => {
    listeners.abort();
    reset();
  };
}
