// En pantallas táctiles el navegador puede desplazar la página sin iniciar el arrastre nativo.
// Solo el asa captura el dedo. El resto de la tarjeta conserva el scroll normal.
export function touchDrag(
  handle: HTMLElement,
  targetSelector: string,
  titleSelector: string,
  isSource: (target: HTMLElement) => boolean,
  notify: (active: boolean) => void,
  drop: (target: HTMLElement, y: number) => void,
  scrollContainer?: string,
) {
  let active: PointerEvent | null = null;
  let preview: HTMLElement | null = null;
  let target: HTMLElement | null = null;
  let timer = 0;
  let nextSlide = 0;

  function hit(x: number, y: number) {
    return document.elementFromPoint(x, y)?.closest<HTMLElement>(targetSelector) ?? null;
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
    if (target && !isSource(target)) {
      target.setAttribute("data-touch-over", "");
    }
  }

  // Mantener el dedo cerca del borde permite alcanzar grupos y columnas fuera de vista.
  function scrollAtEdge() {
    if (!active) return;
    const { clientX: x, clientY: y } = active;
    const dy = y < 48 ? -16 : y > window.innerHeight - 96 ? 16 : 0;
    if (dy) window.scrollBy(0, dy);
    const board = scrollContainer && target?.closest(scrollContainer);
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
      preview.className = "touch-drag-preview";
      preview.setAttribute("aria-hidden", "true");
      preview.textContent = handle.parentElement?.querySelector(titleSelector)?.textContent ?? "";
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
    const destination =
      event.type === "pointerup" && preview ? hit(event.clientX, event.clientY) : null;
    reset();
    if (destination && !isSource(destination)) drop(destination, event.clientY);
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
