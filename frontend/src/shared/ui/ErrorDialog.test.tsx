import { act, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { useRef, useState, type RefObject } from "react";
import { QueryClient, QueryClientProvider, useMutation } from "@tanstack/react-query";
import { afterEach, describe, expect, it, vi } from "vitest";
import { endSession, startSession } from "../../state/session";
import { HttpError } from "../../features/inbox/queries";
import { strings } from "../lib/i18n";
import { useModalDialog } from "../lib/modal";
import { ErrorDialog, ErrorDialogProvider, useErrorDialog } from "./ErrorDialog";

function Harness({
  onClose,
  onRetry,
  retrying,
}: {
  onClose: () => void;
  onRetry?: () => void;
  retrying?: boolean;
}) {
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
        retrying={retrying}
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

  it("Reintentar avisa y no cierra: el diálogo decide cuándo", () => {
    const onClose = vi.fn();
    const onRetry = vi.fn();
    render(<Harness onClose={onClose} onRetry={onRetry} />);

    fireEvent.click(screen.getByRole("button", { name: strings.errors.retry }));

    expect(onRetry).toHaveBeenCalledTimes(1);
    expect(onClose).not.toHaveBeenCalled();
  });

  it("anuncia el reintento en una región estable y la vacía al volver a pedir una decisión", () => {
    const props = { onClose: vi.fn(), onRetry: vi.fn() };
    const { rerender } = render(<Harness {...props} />);
    const status = within(screen.getByRole("alertdialog")).getByRole("status");
    expect(status.textContent).toBe("");

    rerender(<Harness {...props} retrying />);
    expect(screen.getByRole("status")).toBe(status);
    expect(status.closest("[aria-busy='true']")).toBeNull();
    expect(status.textContent).toBe(strings.errors.retrying);

    rerender(<Harness {...props} />);
    expect(screen.getByRole("status")).toBe(status);
    expect(status.textContent).toBe("");
  });

  it("reintentando bloquea los dos botones y lo dice, para que un segundo toque no caiga atrás", () => {
    const onClose = vi.fn();
    const onRetry = vi.fn();
    render(<Harness onClose={onClose} onRetry={onRetry} retrying />);

    const retry = screen.getByRole("button", { name: strings.errors.retrying });
    expect(retry).toHaveProperty("disabled", true);
    expect(retry.getAttribute("aria-busy")).toBe("true");
    expect(screen.getByRole("button", { name: strings.errors.close })).toHaveProperty(
      "disabled",
      true,
    );
    // Esc tampoco lo cierra: el resultado se perdería de vista.
    fireEvent(screen.getByRole("alertdialog"), new Event("cancel", { cancelable: true }));
    expect(onClose).not.toHaveBeenCalled();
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

function Opener({ error, retry }: { error: unknown; retry: () => Promise<unknown> }) {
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

  function open(error: unknown, retry = vi.fn(() => Promise.resolve())) {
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

  it("mantiene el diálogo al renovar el token y lo descarta al salir", () => {
    startSession("original", 900);
    const { retry } = open(new HttpError(500));
    act(() => {
      startSession("renovado", 900, "refresh");
    });
    expect(screen.getByRole("alertdialog")).toBeTruthy();
    act(() => {
      endSession();
    });
    expect(screen.queryByRole("alertdialog")).toBeNull();
    expect(retry).not.toHaveBeenCalled();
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

  it("Reintentar repite la acción y, si sale bien, cierra", async () => {
    const { retry } = open(new HttpError(500));

    fireEvent.click(screen.getByRole("button", { name: strings.errors.retry }));

    expect(retry).toHaveBeenCalledTimes(1);
    await waitFor(() => {
      expect(screen.queryByRole("alertdialog")).toBeNull();
    });
  });

  it("mientras reintenta sigue abierto y bloqueado hasta que la acción termina", async () => {
    let finish: () => void = () => undefined;
    const retry = vi.fn(
      () =>
        new Promise<void>((resolve) => {
          finish = resolve;
        }),
    );
    open(new HttpError(500), retry);

    fireEvent.click(screen.getByRole("button", { name: strings.errors.retry }));

    const dialog = screen.getByRole("alertdialog");
    const retrying = within(dialog).getByRole("button", { name: strings.errors.retrying });
    expect(retrying).toHaveProperty("disabled", true);
    expect(within(dialog).getByRole("button", { name: strings.errors.close })).toHaveProperty(
      "disabled",
      true,
    );
    // Un segundo toque no repite la acción ni cierra el diálogo.
    fireEvent.click(retrying);
    fireEvent(dialog, new Event("cancel", { cancelable: true }));
    expect(retry).toHaveBeenCalledTimes(1);
    expect(screen.getByRole("alertdialog")).toBe(dialog);

    await act(async () => {
      finish();
      await Promise.resolve();
    });
    expect(screen.queryByRole("alertdialog")).toBeNull();
  });

  it("si el reintento vuelve a fallar con un 5xx, el diálogo sigue abierto con el error nuevo y Reintentar a mano", async () => {
    const retry = vi.fn(() => Promise.reject(new TypeError("Failed to fetch")));
    open(new HttpError(500), retry);

    fireEvent.click(screen.getByRole("button", { name: strings.errors.retry }));

    const dialog = await screen.findByRole("alertdialog");
    await waitFor(() => {
      expect(dialog.textContent).toContain(strings.errors.network);
    });
    const again = screen.getByRole("button", { name: strings.errors.retry });
    expect(again).toHaveProperty("disabled", false);
    // El botón deshabilitado perdió el foco y el efecto lo devuelve un turno después del texto nuevo: se espera, no se asume.
    await waitFor(() => {
      expect(document.activeElement).toBe(again);
    });
    fireEvent.click(again);
    expect(retry).toHaveBeenCalledTimes(2);
  });

  it("si el reintento falla con un error de formulario, el diálogo se va: lo muestra la pantalla", async () => {
    open(
      new HttpError(500),
      vi.fn(() => Promise.reject(new HttpError(422))),
    );

    fireEvent.click(screen.getByRole("button", { name: strings.errors.retry }));

    await waitFor(() => {
      expect(screen.queryByRole("alertdialog")).toBeNull();
    });
  });

  it("si el reintento falla con un 403, queda abierto sin Reintentar", async () => {
    open(
      new HttpError(500),
      vi.fn(() => Promise.reject(new HttpError(403))),
    );

    fireEvent.click(screen.getByRole("button", { name: strings.errors.retry }));

    await waitFor(() => {
      expect(screen.getByRole("alertdialog").textContent).toContain(strings.errors.forbidden);
    });
    expect(screen.queryByRole("button", { name: strings.errors.retry })).toBeNull();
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

  it("tras un Reintentar que salió bien, el foco vuelve al botón si sigue usable", async () => {
    const { button } = open(new HttpError(500));

    fireEvent.click(screen.getByRole("button", { name: strings.errors.retry }));

    await waitFor(() => {
      expect(screen.queryByRole("alertdialog")).toBeNull();
    });
    await waitFor(() => {
      expect(document.activeElement).toBe(button);
    });
  });

  it("tras un Reintentar que salió bien, si el botón ya no existe el foco va al título de la pantalla", async () => {
    function Screen() {
      const showError = useErrorDialog();
      const [sent, setSent] = useState(false);
      return (
        <main>
          <h1 tabIndex={-1}>Inbox</h1>
          {!sent && (
            <button
              type="button"
              onClick={() => {
                showError(new HttpError(500), {
                  title: "No pudimos guardar",
                  // Al salir bien la acción, el botón que la disparó desaparece (como Capturar al cerrar el diálogo).
                  retry: () => {
                    setSent(true);
                    return Promise.resolve();
                  },
                });
              }}
            >
              Guardar
            </button>
          )}
        </main>
      );
    }
    render(
      <ErrorDialogProvider>
        <Screen />
      </ErrorDialogProvider>,
    );
    const button = screen.getByRole("button", { name: "Guardar" });
    button.focus();
    fireEvent.click(button);

    fireEvent.click(screen.getByRole("button", { name: strings.errors.retry }));

    await waitFor(() => {
      expect(document.activeElement).toBe(screen.getByRole("heading", { name: "Inbox" }));
    });
    expect(screen.queryByRole("button", { name: "Guardar" })).toBeNull();
  });

  it("tras un Reintentar que salió bien, el foco va al título aunque el panel que abrió el error vuelva a su botón", async () => {
    // Fuerza el orden que perdía el foco: la vuelta del diálogo de error corre antes de que React confirme el cierre del panel.
    vi.useFakeTimers({ toFake: ["setTimeout", "clearTimeout"] });
    try {
      let attempts = 0;
      function Panel({
        returnFocusTo,
        onClose,
      }: {
        returnFocusTo: RefObject<HTMLElement | null>;
        onClose: () => void;
      }) {
        const modal = useModalDialog({ returnFocusTo, onClose, pending: false });
        const showError = useErrorDialog();
        // Como EditActionDialog: el guardado cierra el panel en el mismo turno en que sale bien.
        const run = (): Promise<void> => {
          attempts += 1;
          const attempt = attempts === 1 ? Promise.reject(new HttpError(500)) : Promise.resolve();
          return attempt.then(onClose);
        };
        return (
          <dialog {...modal} aria-label="Editar">
            <button
              type="button"
              onClick={() => {
                run().catch((error: unknown) => {
                  showError(error, { title: "No pudimos guardar", retry: run });
                });
              }}
            >
              Guardar
            </button>
          </dialog>
        );
      }
      function Screen() {
        const [editing, setEditing] = useState(false);
        const opener = useRef<HTMLButtonElement>(null);
        return (
          <main>
            <h1 tabIndex={-1}>Kanban</h1>
            <button
              ref={opener}
              type="button"
              onClick={() => {
                setEditing(true);
              }}
            >
              Acciones
            </button>
            {editing && (
              <Panel
                returnFocusTo={opener}
                onClose={() => {
                  setEditing(false);
                }}
              />
            )}
          </main>
        );
      }
      render(
        <ErrorDialogProvider>
          <Screen />
        </ErrorDialogProvider>,
      );
      const acciones = screen.getByRole("button", { name: "Acciones" });
      acciones.focus();
      fireEvent.click(acciones);
      const guardar = screen.getByRole("button", { name: "Guardar" });
      guardar.focus();
      await act(async () => {
        fireEvent.click(guardar);
        await vi.advanceTimersByTimeAsync(0);
      });

      const reintentar = screen.getByRole("button", { name: strings.errors.retry });
      await act(async () => {
        fireEvent.click(reintentar);
        await vi.advanceTimersByTimeAsync(0);
      });

      // El turno del foco corre después del commit, cuando el panel ya devolvió el suyo.
      await act(async () => {
        await vi.advanceTimersByTimeAsync(0);
      });
      expect(screen.queryByRole("alertdialog")).toBeNull();
      expect(document.activeElement).toBe(screen.getByRole("heading", { name: "Kanban" }));
    } finally {
      vi.useRealTimers();
    }
  });

  it("tras un Reintentar que salió bien, un botón deshabilitado por su mutación recibe el foco al volver a habilitarse", async () => {
    let attempts = 0;
    function Screen() {
      const showError = useErrorDialog();
      // Como KanbanCard: el botón se deshabilita mientras la mutación está en vuelo. Sin onSettled, React Query lo habilita con su propio aviso, que va antes que el foco.
      const move = useMutation({
        mutationFn: () => {
          attempts += 1;
          return attempts === 1 ? Promise.reject(new HttpError(500)) : Promise.resolve();
        },
      });
      const run = () => move.mutateAsync();
      return (
        <main>
          <h1 tabIndex={-1}>Kanban</h1>
          <button
            type="button"
            disabled={move.isPending}
            onClick={() => {
              run().catch((error: unknown) => {
                showError(error, { title: "No pudimos mover", retry: run });
              });
            }}
          >
            Mover
          </button>
        </main>
      );
    }
    render(
      <QueryClientProvider
        client={new QueryClient({ defaultOptions: { mutations: { retry: false } } })}
      >
        <ErrorDialogProvider>
          <Screen />
        </ErrorDialogProvider>
      </QueryClientProvider>,
    );
    const mover = screen.getByRole("button", { name: "Mover" });
    mover.focus();
    fireEvent.click(mover);

    const failed = await screen.findByRole("alertdialog");
    fireEvent.click(within(failed).getByRole("button", { name: strings.errors.retry }));

    await waitFor(() => {
      expect(screen.queryByRole("alertdialog")).toBeNull();
    });
    await waitFor(() => {
      expect(document.activeElement).toBe(mover);
    });
  });

  it("si otra acción falla con un diálogo abierto, su error espera y sale al cerrar el primero", async () => {
    function Two() {
      const showError = useErrorDialog();
      return (
        <>
          <button
            type="button"
            onClick={() => {
              showError(new HttpError(500), { title: "Primero", retry: () => Promise.resolve() });
              showError(new HttpError(503), { title: "Segundo", retry: () => Promise.resolve() });
            }}
          >
            Fallar
          </button>
        </>
      );
    }
    render(
      <ErrorDialogProvider>
        <Two />
      </ErrorDialogProvider>,
    );

    fireEvent.click(screen.getByRole("button", { name: "Fallar" }));

    expect(screen.getAllByRole("alertdialog")).toHaveLength(1);
    expect(screen.getByRole("alertdialog", { name: "Primero" })).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: strings.errors.close }));
    expect(await screen.findByRole("alertdialog", { name: "Segundo" })).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: strings.errors.close }));
    expect(screen.queryByRole("alertdialog")).toBeNull();
  });

  it("si otra acción falla mientras el primero reintenta, la respuesta tardía no pisa a la segunda", async () => {
    let finish: () => void = () => undefined;
    const first = vi.fn(
      () =>
        new Promise<void>((resolve) => {
          finish = resolve;
        }),
    );
    function Two() {
      const showError = useErrorDialog();
      return (
        <>
          <button
            type="button"
            onClick={() => {
              showError(new HttpError(500), { title: "Primero", retry: first });
            }}
          >
            Fallar uno
          </button>
          <button
            type="button"
            onClick={() => {
              showError(new HttpError(503), { title: "Segundo", retry: () => Promise.resolve() });
            }}
          >
            Fallar dos
          </button>
        </>
      );
    }
    render(
      <ErrorDialogProvider>
        <Two />
      </ErrorDialogProvider>,
    );
    fireEvent.click(screen.getByRole("button", { name: "Fallar uno" }));
    fireEvent.click(screen.getByRole("button", { name: strings.errors.retry }));
    // El resto de la app está inerte detrás del modal en el navegador; acá el segundo error llega igual, como el de una acción que ya estaba en vuelo.
    fireEvent.click(screen.getByRole("button", { name: "Fallar dos", hidden: true }));
    expect(screen.getByRole("alertdialog", { name: "Primero" })).toBeTruthy();

    await act(async () => {
      finish();
      await Promise.resolve();
    });

    const second = await screen.findByRole("alertdialog", { name: "Segundo" });
    // El foco diferido del primer reintento no debe pasar al título del segundo diálogo.
    await waitFor(() => {
      expect(document.activeElement).toBe(
        within(second).getByRole("button", { name: strings.errors.retry }),
      );
    });
    expect(within(second).getByRole("button", { name: strings.errors.retry })).toHaveProperty(
      "disabled",
      false,
    );
    expect(first).toHaveBeenCalledTimes(1);
  });

  it("si la pantalla se desmonta con el reintento en vuelo, la respuesta tardía no rompe nada", async () => {
    const consoleError = vi.spyOn(console, "error").mockImplementation(() => undefined);
    let finish: () => void = () => undefined;
    const slow = vi.fn(
      () =>
        new Promise<void>((resolve) => {
          finish = resolve;
        }),
    );
    const { unmount } = render(
      <ErrorDialogProvider>
        <Opener error={new HttpError(500)} retry={slow} />
      </ErrorDialogProvider>,
    );
    fireEvent.click(screen.getByRole("button", { name: "Guardar" }));
    fireEvent.click(screen.getByRole("button", { name: strings.errors.retry }));
    unmount();

    await act(async () => {
      finish();
      await Promise.resolve();
    });

    expect(consoleError).not.toHaveBeenCalled();
    expect(screen.queryByRole("alertdialog")).toBeNull();
  });

  it("un Reintentar que no responde se corta a los 8 s y avisa que el resultado es incierto", async () => {
    vi.useFakeTimers();
    try {
      const retry = vi.fn(() => new Promise<void>(() => undefined));
      open(new HttpError(500), retry);

      fireEvent.click(screen.getByRole("button", { name: strings.errors.retry }));
      expect(screen.getByRole("button", { name: strings.errors.retrying })).toBeTruthy();
      await act(async () => {
        await vi.advanceTimersByTimeAsync(7_999);
      });
      expect(screen.getByRole("button", { name: strings.errors.retrying })).toBeTruthy();

      await act(async () => {
        await vi.advanceTimersByTimeAsync(1);
      });

      const dialog = screen.getByRole("alertdialog");
      expect(
        within(dialog).getByRole("heading", { name: strings.errors.timeoutTitle }),
      ).toBeTruthy();
      expect(dialog.textContent).toContain(strings.errors.timeout);
      expect(within(dialog).getByRole("button", { name: strings.errors.retry })).toHaveProperty(
        "disabled",
        false,
      );
      expect(within(dialog).getByRole("button", { name: strings.errors.close })).toHaveProperty(
        "disabled",
        false,
      );
    } finally {
      vi.useRealTimers();
    }
  });

  it("si el diálogo se cierra por fuera de React (close() nativo), el provider lo da por cerrado y el siguiente error se ve", async () => {
    open(new HttpError(500));
    const dialog = screen.getByRole("alertdialog");

    // Algo llama a close() sin pasar por Cerrar ni por Esc.
    dialog.removeAttribute("open");
    fireEvent(dialog, new Event("close"));

    expect(screen.queryByRole("alertdialog")).toBeNull();
    fireEvent.click(screen.getByRole("button", { name: "Guardar", hidden: true }));
    expect(await screen.findByRole("alertdialog")).toBeTruthy();
  });

  it("un close que llega con el diálogo ya abierto de nuevo (StrictMode cierra y reabre al montar) no lo cierra", () => {
    open(new HttpError(500));
    const dialog = screen.getByRole("alertdialog");

    fireEvent(dialog, new Event("close"));

    expect(screen.getByRole("alertdialog")).toBe(dialog);
  });

  it("sin el provider, el hook avisa en vez de callar el error", () => {
    vi.spyOn(console, "error").mockImplementation(() => undefined);

    expect(() => render(<Opener error={new HttpError(500)} retry={vi.fn()} />)).toThrow(
      /ErrorDialogProvider/,
    );
  });
});
