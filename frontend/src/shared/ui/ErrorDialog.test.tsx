import { act, fireEvent, render, screen } from "@testing-library/react";
import { useRef } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { HttpError } from "../../features/inbox/queries";
import { strings } from "../lib/i18n";
import { ErrorDialog, ErrorDialogProvider, useErrorDialog } from "./ErrorDialog";

function Harness({ onClose, onRetry }: { onClose: () => void; onRetry?: () => void }) {
  const opener = useRef<HTMLButtonElement>(null);
  return (
    <>
      <button ref={opener} type="button">
        Guardar
      </button>
      <ErrorDialog
        title="No pudimos guardar los cambios"
        message="El servidor no respondió."
        onRetry={onRetry}
        onClose={onClose}
        returnFocusTo={opener}
      />
    </>
  );
}

describe("ErrorDialog", () => {
  it("es un alertdialog con título, texto y las dos salidas", () => {
    render(<Harness onClose={vi.fn()} onRetry={vi.fn()} />);

    const dialog = screen.getByRole("alertdialog", { name: "No pudimos guardar los cambios" });
    expect(dialog.getAttribute("aria-describedby")).toBeTruthy();
    expect(dialog.textContent).toContain("El servidor no respondió.");
    expect(screen.getByRole("button", { name: strings.errors.retry })).toBeTruthy();
    expect(screen.getByRole("button", { name: strings.errors.close })).toBeTruthy();
  });

  it("Reintentar cierra y repite la acción", () => {
    const onClose = vi.fn();
    const onRetry = vi.fn();
    render(<Harness onClose={onClose} onRetry={onRetry} />);

    fireEvent.click(screen.getByRole("button", { name: strings.errors.retry }));

    expect(onClose).toHaveBeenCalledTimes(1);
    expect(onRetry).toHaveBeenCalledTimes(1);
  });

  it("Cerrar solo cierra", () => {
    const onClose = vi.fn();
    const onRetry = vi.fn();
    render(<Harness onClose={onClose} onRetry={onRetry} />);

    fireEvent.click(screen.getByRole("button", { name: strings.errors.close }));

    expect(onClose).toHaveBeenCalledTimes(1);
    expect(onRetry).not.toHaveBeenCalled();
  });

  it("Escape cierra sin reintentar", () => {
    const onClose = vi.fn();
    const onRetry = vi.fn();
    render(<Harness onClose={onClose} onRetry={onRetry} />);

    fireEvent(screen.getByRole("alertdialog"), new Event("cancel", { cancelable: true }));

    expect(onClose).toHaveBeenCalledTimes(1);
    expect(onRetry).not.toHaveBeenCalled();
  });

  it("sin acción para repetir ofrece solo Cerrar", () => {
    render(<Harness onClose={vi.fn()} />);

    expect(screen.queryByRole("button", { name: strings.errors.retry })).toBeNull();
    expect(screen.getByRole("button", { name: strings.errors.close })).toBeTruthy();
  });

  it("atrapa Tab: del último control vuelve al primero y con Shift+Tab, al revés", () => {
    render(<Harness onClose={vi.fn()} onRetry={vi.fn()} />);
    const dialog = screen.getByRole("alertdialog");
    const retry = screen.getByRole("button", { name: strings.errors.retry });
    const close = screen.getByRole("button", { name: strings.errors.close });

    close.focus();
    fireEvent.keyDown(dialog, { key: "Tab" });
    expect(document.activeElement).toBe(retry);

    fireEvent.keyDown(dialog, { key: "Tab", shiftKey: true });
    expect(document.activeElement).toBe(close);
  });
});

function Opener({ error, retry }: { error: unknown; retry: () => void }) {
  const showError = useErrorDialog();
  return (
    <button
      type="button"
      onClick={() => {
        showError(error, { title: "No pudimos guardar", retry });
      }}
    >
      Guardar
    </button>
  );
}

describe("ErrorDialogProvider", () => {
  afterEach(() => {
    vi.restoreAllMocks();
  });

  function open(error: unknown, retry = vi.fn()) {
    render(
      <ErrorDialogProvider>
        <Opener error={error} retry={retry} />
      </ErrorDialogProvider>,
    );
    const button = screen.getByRole("button", { name: "Guardar" });
    button.focus();
    fireEvent.click(button);
    return { button, retry };
  }

  it.each([
    ["un 5xx", new HttpError(503), strings.errors.server],
    ["la red caída", new TypeError("Failed to fetch"), strings.errors.network],
    ["un error desconocido", new RangeError("inesperado"), strings.errors.unknown],
  ])("con %s abre el diálogo con Reintentar", (_, error, message) => {
    open(error);

    const dialog = screen.getByRole("alertdialog", { name: "No pudimos guardar" });
    expect(dialog.textContent).toContain(message);
    expect(screen.getByRole("button", { name: strings.errors.retry })).toBeTruthy();
  });

  it("un 403 abre el diálogo sin Reintentar: repetir no cambia nada", () => {
    open(new HttpError(403));

    expect(screen.getByRole("alertdialog").textContent).toContain(strings.errors.forbidden);
    expect(screen.queryByRole("button", { name: strings.errors.retry })).toBeNull();
  });

  it.each([400, 401, 404, 409, 422, 429])(
    "un %i no abre el diálogo: lo muestra el formulario o el aviso",
    (status) => {
      open(new HttpError(status));

      expect(screen.queryByRole("alertdialog")).toBeNull();
    },
  );

  it("Reintentar repite la acción y cierra", () => {
    const { retry } = open(new HttpError(500));

    fireEvent.click(screen.getByRole("button", { name: strings.errors.retry }));

    expect(retry).toHaveBeenCalledTimes(1);
    expect(screen.queryByRole("alertdialog")).toBeNull();
  });

  it("Cerrar devuelve el foco al botón que disparó la acción", () => {
    const { button, retry } = open(new HttpError(500));

    act(() => {
      screen.getByRole("button", { name: strings.errors.close }).focus();
    });
    fireEvent.click(screen.getByRole("button", { name: strings.errors.close }));

    expect(screen.queryByRole("alertdialog")).toBeNull();
    expect(document.activeElement).toBe(button);
    expect(retry).not.toHaveBeenCalled();
  });

  it("sin el provider, el hook avisa en vez de callar el error", () => {
    vi.spyOn(console, "error").mockImplementation(() => undefined);

    expect(() => render(<Opener error={new HttpError(500)} retry={vi.fn()} />)).toThrow(
      /ErrorDialogProvider/,
    );
  });
});
