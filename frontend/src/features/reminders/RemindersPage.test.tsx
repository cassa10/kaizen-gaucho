import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, type Mock, vi } from "vitest";
import { api } from "../../api/client";
import { strings } from "../../shared/lib/i18n";
import { ErrorDialogProvider } from "../../shared/ui/ErrorDialog";
import { renderLoadFailure } from "../../test/renderLoadFailure";
import { endSession, startSession } from "../../state/session";
import type { Reminder } from "./queries";
import { RemindersPage } from "./RemindersPage";

// Se mockea el cliente y no fetch: openapi-fetch y Node no aceptan la ruta relativa de tests anteriores.
vi.mock("../../api/client", () => ({
  api: { GET: vi.fn(), PATCH: vi.fn(), PUT: vi.fn(), POST: vi.fn() },
}));

// openapi-fetch tipa GET genérico: la forma de la llamada se tipa a mano.
const get = vi.mocked(api.GET) as unknown as Mock<
  (path: string, ...rest: unknown[]) => Promise<unknown>
>;
const patch = vi.mocked(api.PATCH);
const put = vi.mocked(api.PUT);
const post = vi.mocked(api.POST);

const ZONE = "America/Argentina/Buenos_Aires";
const SEGMENT_ID = "50000000-0000-4000-8000-000000000001";
const CONTEXT_ID = "c0000000-0000-4000-8000-000000000001";

function reminder(
  n: number,
  title: string,
  dueStatus: Reminder["due_status"] = "none",
  overrides: Partial<Reminder> = {},
): Reminder {
  return {
    id: `a0000000-0000-4000-8000-${String(n).padStart(12, "0")}`,
    title,
    updated_at: "2026-12-08T12:34:56.123456Z",
    context_id: CONTEXT_ID,
    segment_id: SEGMENT_ID,
    project_id: null,
    reminder_at: "2026-12-15T10:30:00-03:00",
    warn_before_hours: 24,
    due_status: dueStatus,
    ...overrides,
  };
}

// El orden de la lista es el del servidor: acá no sigue ni el estado ni la fecha, y la pantalla no lo toca.
const LATER = reminder(1, "Renovar el seguro", "none", {
  reminder_at: "2026-12-20T09:00:00-03:00",
});
const BILL = reminder(2, "Pagar expensas", "overdue", { reminder_at: "2026-12-07T08:00:00-03:00" });
const CALL = reminder(3, "Llamar al contador", "upcoming", {
  reminder_at: "2026-12-12T17:00:00-03:00",
  warn_before_hours: 0,
});

function ok(data: unknown) {
  // El mock no tipa el cuerpo de cada ruta: el tipo real lo fija el cliente generado.
  return { data: data as never, response: new Response() };
}

function problem(status: number, code: string, field?: string, message?: string) {
  return {
    type: `https://kaicho.jocasforge.com.ar/problems/${code}`,
    title: "Problem",
    status,
    code,
    ...(field && message ? { errors: [{ field, message }] } : {}),
  };
}

function failure(status: number, code = "internal-error", field?: string, message?: string) {
  return {
    error: problem(status, code, field, message),
    response: new Response(null, { status }),
  };
}

function remindersReply(items: Reminder[]) {
  return ok({ items });
}

/** Cada GET /reminders responde el siguiente turno; el último se repite. /me trae la zona de la cuenta. */
function mockApi(...replies: unknown[]) {
  let call = 0;
  get.mockImplementation((path) => {
    if (path === "/me") {
      return Promise.resolve(
        ok({
          id: "44444444-4444-4444-8444-444444444444",
          email: "ana@kaizen.test",
          display_name: "Ana",
          role: "member",
          timezone: ZONE,
        }),
      );
    }
    if (path !== "/reminders") throw new Error(`GET inesperado: ${path}`);
    const reply = replies[Math.min(call, replies.length - 1)];
    call += 1;
    return Promise.resolve(reply);
  });
}

function renderPage() {
  const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  render(
    <QueryClientProvider client={queryClient}>
      <ErrorDialogProvider>
        <RemindersPage />
      </ErrorDialogProvider>
    </QueryClientProvider>,
  );
}

function rowOf(title: string): HTMLElement {
  const row = screen.getByText(title).closest("li");
  if (!row) throw new Error(`sin fila para "${title}"`);
  return row;
}

async function openReschedule(target: Reminder = LATER) {
  fireEvent.click(
    await screen.findByRole("button", { name: strings.reminders.rescheduleFor(target.title) }),
  );
  return screen.getByRole("dialog");
}

function fill(dialog: HTMLElement, label: string, value: string) {
  fireEvent.change(within(dialog).getByLabelText(label), { target: { value } });
}

const saveIn = (dialog: HTMLElement) =>
  within(dialog).getByRole("button", { name: strings.inbox.save });

describe("RemindersPage", () => {
  beforeEach(() => {
    get.mockReset();
    patch.mockReset();
    put.mockReset();
    post.mockReset();
    startSession("test-token", 900);
  });

  afterEach(() => {
    endSession();
  });

  it("mientras llega la lista muestra que está cargando", async () => {
    get.mockImplementation(() => new Promise<never>(() => undefined));
    renderPage();

    // La región se monta vacía y recibe el anuncio en el turno siguiente.
    expect(await screen.findByText(strings.reminders.loading)).toBe(screen.getByRole("status"));
  });

  it("sin recordatorios abiertos muestra el estado vacío", async () => {
    mockApi(remindersReply([]));
    renderPage();

    expect(await screen.findByText(strings.reminders.empty)).toBeTruthy();
    expect(screen.queryByRole("list")).toBeNull();
  });

  it("si falla la carga cae en ErrorView, y Reintentar la vuelve a pedir", async () => {
    vi.spyOn(console, "error").mockImplementation(() => undefined);
    mockApi(failure(500), remindersReply([BILL]));
    renderLoadFailure(<RemindersPage />);

    expect(await screen.findByRole("heading", { name: strings.errors.view.title })).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: strings.errors.retry }));

    expect(await screen.findByText(BILL.title)).toBeTruthy();
  });

  it("lista los recordatorios en el orden del servidor, con fecha y hora en la zona de la cuenta", async () => {
    mockApi(remindersReply([LATER, BILL, CALL]));
    renderPage();

    await screen.findByText(LATER.title);
    const rows = screen.getAllByRole("listitem");
    expect(rows).toHaveLength(3);
    [LATER, BILL, CALL].forEach((item, index) => {
      expect(rows[index].textContent).toContain(item.title);
    });
    // Las 09:00 de Buenos Aires: se ven en la zona de la cuenta, con día y hora absolutos.
    const later = within(rowOf(LATER.title));
    expect(later.getByText("20 dic")).toBeTruthy();
    expect(later.getByText("2026")).toBeTruthy();
    expect(later.getByText("09:00")).toBeTruthy();
    expect(within(rowOf(BILL.title)).getByText(strings.reminders.warnBefore(24))).toBeTruthy();
    expect(later.getByText(strings.reminders.warnBefore(24))).toBeTruthy();
    expect(within(rowOf(CALL.title)).getByText(strings.reminders.warnBefore(0))).toBeTruthy();
  });

  it("el badge sale del due_status que manda el servidor", async () => {
    mockApi(remindersReply([LATER, BILL, CALL]));
    renderPage();

    await screen.findByText(LATER.title);
    expect(within(rowOf(BILL.title)).getByText(strings.reminders.overdue)).toBeTruthy();
    expect(within(rowOf(CALL.title)).getByText(strings.reminders.upcoming)).toBeTruthy();
    const later = within(rowOf(LATER.title));
    expect(later.queryByText(strings.reminders.overdue)).toBeNull();
    expect(later.queryByText(strings.reminders.upcoming)).toBeNull();
  });

  it("cada botón de información apunta a la ayuda de su fila con las dos acciones", async () => {
    mockApi(remindersReply([LATER, BILL]));
    renderPage();
    await screen.findByText(LATER.title);
    for (const { title } of [LATER, BILL]) {
      const row = rowOf(title);
      const button = within(row).getByRole("button", { name: strings.reminders.helpFor(title) });
      const help = document.getElementById(button.getAttribute("popovertarget") ?? "");
      expect(row.contains(help)).toBe(true);
      expect(help?.textContent).toContain(strings.reminders.editHelp);
      expect(help?.textContent).toContain(strings.reminders.rescheduleHelp);
      expect(help?.textContent).toContain(strings.reminders.completeHelp);
    }
  });

  describe("Completar", () => {
    it("manda POST /done y el recordatorio sale de la lista", async () => {
      mockApi(remindersReply([LATER, BILL]), remindersReply([LATER]));
      post.mockResolvedValueOnce({ data: {} as never, response: new Response() });
      renderPage();

      fireEvent.click(
        await screen.findByRole("button", { name: strings.reminders.completeFor(BILL.title) }),
      );

      await waitFor(() => {
        expect(screen.queryByText(BILL.title)).toBeNull();
      });
      expect(post).toHaveBeenCalledWith("/next-actions/{id}/done", {
        params: { path: { id: BILL.id } },
      });
      expect(screen.getByText(LATER.title)).toBeTruthy();
    });

    it("si falla abre el diálogo de error, el recordatorio sigue en la lista y Reintentar lo completa", async () => {
      mockApi(remindersReply([BILL]));
      post
        .mockResolvedValueOnce(failure(500))
        .mockResolvedValueOnce({ data: {} as never, response: new Response() });
      renderPage();

      fireEvent.click(
        await screen.findByRole("button", { name: strings.reminders.completeFor(BILL.title) }),
      );

      const failed = await screen.findByRole("alertdialog");
      expect(within(failed).getByText(strings.reminders.errors.completeTitle)).toBeTruthy();
      expect(screen.getByText(BILL.title)).toBeTruthy();

      fireEvent.click(within(failed).getByRole("button", { name: strings.errors.retry }));

      await waitFor(() => {
        expect(post).toHaveBeenCalledTimes(2);
      });
      expect(post.mock.calls[1]).toEqual(post.mock.calls[0]);
      await waitFor(() => {
        expect(screen.queryByRole("alertdialog")).toBeNull();
      });
    });

    it("con 409 avisa que ya no está pendiente y vuelve a pedir la lista", async () => {
      mockApi(remindersReply([BILL]), remindersReply([]));
      post.mockResolvedValueOnce(failure(409, "already-done"));
      renderPage();

      fireEvent.click(
        await screen.findByRole("button", { name: strings.reminders.completeFor(BILL.title) }),
      );

      expect(await screen.findByRole("alert")).toHaveProperty(
        "textContent",
        strings.reminders.errors.gone,
      );
      expect(await screen.findByText(strings.reminders.empty)).toBeTruthy();
    });
  });

  describe("Reprogramar", () => {
    it("abre un diálogo con la fecha, la hora y el aviso actuales", async () => {
      mockApi(remindersReply([LATER, CALL]));
      renderPage();

      const dialog = await openReschedule(CALL);

      expect(
        within(dialog).getByRole("heading", { name: strings.reminders.dialogTitle }),
      ).toBeTruthy();
      expect(within(dialog).getByLabelText(strings.inbox.dateLabel)).toHaveProperty(
        "value",
        "2026-12-12",
      );
      expect(within(dialog).getByLabelText(strings.inbox.timeLabel)).toHaveProperty(
        "value",
        "17:00",
      );
      expect(within(dialog).getByLabelText(strings.reminders.warnLabel)).toHaveProperty(
        "value",
        "0",
      );
      expect(within(dialog).getByText(`Hora de ${ZONE} (UTC-03:00)`)).toBeTruthy();
    });

    it("manda PATCH con reminder_at y warn_before_hours, y refresca la lista", async () => {
      const moved = reminder(1, LATER.title, "none", { reminder_at: "2026-12-22T18:45:00-03:00" });
      mockApi(remindersReply([LATER]), remindersReply([moved]));
      patch.mockResolvedValueOnce({
        data: undefined,
        response: new Response(null, { status: 204 }),
      });
      renderPage();

      const dialog = await openReschedule();
      fill(dialog, strings.inbox.dateLabel, "2026-12-22");
      fill(dialog, strings.inbox.timeLabel, "18:45");
      fill(dialog, strings.reminders.warnLabel, "48");
      fireEvent.click(saveIn(dialog));

      await waitFor(() => {
        expect(screen.queryByRole("dialog")).toBeNull();
      });
      expect(patch).toHaveBeenCalledWith("/next-actions/{id}", {
        params: { path: { id: LATER.id } },
        body: { reminder: { reminder_at: "2026-12-22T18:45:00-03:00", warn_before_hours: 48 } },
      });
      expect(await screen.findByText("18:45")).toBeTruthy();
      expect(screen.getByText("22 dic")).toBeTruthy();
    });

    it("al reabrir cerca de medianoche conserva el día, la hora y el aviso de la cuenta", async () => {
      const moved = { ...LATER, reminder_at: "2027-01-01T02:55:00Z", warn_before_hours: 12 };
      mockApi(remindersReply([LATER]), remindersReply([moved]));
      patch.mockResolvedValueOnce({
        data: undefined,
        response: new Response(null, { status: 204 }),
      });
      renderPage();

      const dialog = await openReschedule();
      fill(dialog, strings.inbox.dateLabel, "2026-12-31");
      fill(dialog, strings.inbox.timeLabel, "23:55");
      fill(dialog, strings.reminders.warnLabel, "12");
      fireEvent.click(saveIn(dialog));

      await screen.findByText(strings.reminders.warnBefore(12));
      expect(screen.getByText("31 dic")).toBeTruthy();
      expect(screen.getByText("2026")).toBeTruthy();
      expect(screen.getByText("23:55")).toBeTruthy();
      expect(patch).toHaveBeenCalledWith("/next-actions/{id}", {
        params: { path: { id: LATER.id } },
        body: { reminder: { reminder_at: "2026-12-31T23:55:00-03:00", warn_before_hours: 12 } },
      });
      const reopened = within(await openReschedule());
      expect(reopened.getByLabelText(strings.inbox.dateLabel)).toHaveProperty(
        "value",
        "2026-12-31",
      );
      expect(reopened.getByLabelText(strings.inbox.timeLabel)).toHaveProperty("value", "23:55");
      expect(reopened.getByLabelText(strings.reminders.warnLabel)).toHaveProperty("value", "12");
    });

    it("manda siempre los dos campos, aunque solo cambie la hora", async () => {
      mockApi(remindersReply([LATER]));
      patch.mockResolvedValueOnce({
        data: undefined,
        response: new Response(null, { status: 204 }),
      });
      renderPage();

      const dialog = await openReschedule();
      fill(dialog, strings.inbox.timeLabel, "11:00");
      fireEvent.click(saveIn(dialog));

      await waitFor(() => {
        expect(patch).toHaveBeenCalledWith("/next-actions/{id}", {
          params: { path: { id: LATER.id } },
          body: { reminder: { reminder_at: "2026-12-20T11:00:00-03:00", warn_before_hours: 24 } },
        });
      });
    });

    it("reprogramar solo el aviso conserva los segundos de reminder_at", async () => {
      const timed = reminder(4, "Firmar el poder", "none", {
        reminder_at: "2026-12-20T10:30:45-03:00",
      });
      mockApi(remindersReply([timed]));
      patch.mockResolvedValueOnce({
        data: undefined,
        response: new Response(null, { status: 204 }),
      });
      renderPage();

      const dialog = await openReschedule(timed);
      fill(dialog, strings.reminders.warnLabel, "48");
      fireEvent.click(saveIn(dialog));

      await waitFor(() => {
        expect(patch).toHaveBeenCalledWith("/next-actions/{id}", {
          params: { path: { id: timed.id } },
          body: { reminder: { reminder_at: "2026-12-20T10:30:45-03:00", warn_before_hours: 48 } },
        });
      });
    });

    it("acepta una fecha pasada: el recordatorio queda vencido", async () => {
      mockApi(remindersReply([LATER]));
      patch.mockResolvedValueOnce({
        data: undefined,
        response: new Response(null, { status: 204 }),
      });
      renderPage();

      const dialog = await openReschedule();
      fill(dialog, strings.inbox.dateLabel, "2020-01-02");
      expect(saveIn(dialog)).toHaveProperty("disabled", false);
      fireEvent.click(saveIn(dialog));

      await waitFor(() => {
        expect(patch).toHaveBeenCalledWith("/next-actions/{id}", {
          params: { path: { id: LATER.id } },
          body: { reminder: { reminder_at: "2020-01-02T09:00:00-03:00", warn_before_hours: 24 } },
        });
      });
    });

    it.each([
      [strings.inbox.dateLabel, ""],
      [strings.inbox.timeLabel, ""],
      [strings.reminders.warnLabel, ""],
      [strings.reminders.warnLabel, "721"],
      [strings.reminders.warnLabel, "-1"],
      [strings.reminders.warnLabel, "1.5"],
    ])("con %s en %j deshabilita Guardar", async (label, value) => {
      mockApi(remindersReply([LATER]));
      renderPage();

      const dialog = await openReschedule();
      expect(saveIn(dialog)).toHaveProperty("disabled", false);
      fill(dialog, label, value);

      expect(saveIn(dialog)).toHaveProperty("disabled", true);
      expect(patch).not.toHaveBeenCalled();
    });

    it("Cancelar cierra el diálogo sin mandar nada", async () => {
      mockApi(remindersReply([LATER]));
      renderPage();

      const dialog = await openReschedule();
      fireEvent.click(within(dialog).getByRole("button", { name: strings.inbox.cancel }));

      expect(screen.queryByRole("dialog")).toBeNull();
      expect(patch).not.toHaveBeenCalled();
    });

    it("Esc (el cancel nativo del dialog) lo cierra", async () => {
      mockApi(remindersReply([LATER]));
      renderPage();

      const dialog = await openReschedule();
      fireEvent(dialog, new Event("cancel", { cancelable: true }));

      expect(screen.queryByRole("dialog")).toBeNull();
    });

    it("con 422 muestra el motivo del servidor y deja el diálogo abierto", async () => {
      mockApi(remindersReply([LATER]));
      patch.mockResolvedValueOnce(
        failure(
          422,
          "validation-error",
          "reminder.warn_before_hours",
          "El aviso va de 0 a 720 horas.",
        ),
      );
      renderPage();

      const dialog = await openReschedule();
      fireEvent.click(saveIn(dialog));

      expect(await within(dialog).findByText(/El aviso va de 0 a 720 horas\./)).toHaveProperty(
        "textContent",
        strings.reminders.errors.unprocessable("El aviso va de 0 a 720 horas."),
      );
      expect(screen.getByRole("dialog")).toBeTruthy();
    });

    it.each([
      [409, "already-done"],
      [404, "not-found"],
    ])("con %i avisa que ya no está pendiente y vuelve a pedir la lista", async (status, code) => {
      mockApi(remindersReply([LATER]), remindersReply([]));
      patch.mockResolvedValueOnce(failure(status, code));
      renderPage();

      const dialog = await openReschedule();
      fireEvent.click(saveIn(dialog));

      expect(await within(dialog).findByText(strings.reminders.errors.gone)).toBeTruthy();
      expect(await screen.findByText(strings.reminders.empty)).toBeTruthy();
    });

    it("con otro error abre el diálogo de error y deja abierto el de reprogramar", async () => {
      mockApi(remindersReply([LATER]));
      patch.mockResolvedValueOnce(failure(500));
      renderPage();

      const dialog = await openReschedule();
      fireEvent.click(saveIn(dialog));

      const failed = await screen.findByRole("alertdialog");
      expect(within(failed).getByText(strings.reminders.errors.rescheduleTitle)).toBeTruthy();
      expect(dialog.isConnected).toBe(true);
    });
  });

  describe("Editar", () => {
    const WITH_NOTE = reminder(5, "Renovar el seguro", "none", {
      reminder_at: "2026-12-20T10:30:45-03:00",
      description: "Llevar el DNI",
    });

    async function openEdit(target: Reminder = WITH_NOTE) {
      fireEvent.click(
        await screen.findByRole("button", { name: strings.actions.edit.openFor(target.title) }),
      );
      return screen.findByRole("dialog", { name: strings.actions.edit.reminderTitle });
    }

    const saveEdit = (dialog: HTMLElement) =>
      within(dialog).getByRole("button", { name: strings.actions.edit.save });

    it("el panel muestra título, descripción, fecha, hora y aviso del recordatorio", async () => {
      mockApi(remindersReply([WITH_NOTE]));
      renderPage();

      const dialog = await openEdit();

      expect(within(dialog).getByLabelText(strings.actions.edit.titleLabel)).toHaveProperty(
        "value",
        WITH_NOTE.title,
      );
      expect(within(dialog).getByLabelText(strings.actions.edit.descriptionLabel)).toHaveProperty(
        "value",
        "Llevar el DNI",
      );
      expect(within(dialog).getByLabelText(strings.actions.edit.dateLabel)).toHaveProperty(
        "value",
        "2026-12-20",
      );
      expect(within(dialog).getByLabelText(strings.inbox.timeLabel)).toHaveProperty(
        "value",
        "10:30",
      );
      expect(within(dialog).getByLabelText(strings.reminders.warnLabel)).toHaveProperty(
        "value",
        "24",
      );
    });

    it("guardar solo el título manda el reminder_at original con sus segundos", async () => {
      mockApi(remindersReply([WITH_NOTE]), remindersReply([WITH_NOTE]));
      put.mockResolvedValueOnce({ data: undefined, response: new Response(null, { status: 204 }) });
      renderPage();

      const dialog = await openEdit();
      fill(dialog, strings.actions.edit.titleLabel, "Renovar el seguro del auto");
      fireEvent.click(saveEdit(dialog));

      await waitFor(() => {
        expect(screen.queryByRole("dialog")).toBeNull();
      });
      expect(put).toHaveBeenCalledWith("/next-actions/{id}", {
        params: { path: { id: WITH_NOTE.id } },
        body: {
          title: "Renovar el seguro del auto",
          description: "Llevar el DNI",
          updated_at: WITH_NOTE.updated_at,
          reminder_at: "2026-12-20T10:30:45-03:00",
          warn_before_hours: 24,
        },
      });
    });

    it("una descripción vaciada manda description vacía, que la API borra", async () => {
      mockApi(remindersReply([WITH_NOTE]), remindersReply([WITH_NOTE]));
      put.mockResolvedValueOnce({ data: undefined, response: new Response(null, { status: 204 }) });
      renderPage();

      const dialog = await openEdit();
      fill(dialog, strings.actions.edit.descriptionLabel, "");
      fireEvent.click(saveEdit(dialog));

      await waitFor(() => {
        expect(put).toHaveBeenCalledTimes(1);
      });
      expect(put).toHaveBeenCalledWith("/next-actions/{id}", {
        params: { path: { id: WITH_NOTE.id } },
        body: {
          title: WITH_NOTE.title,
          description: "",
          updated_at: WITH_NOTE.updated_at,
          reminder_at: "2026-12-20T10:30:45-03:00",
          warn_before_hours: 24,
        },
      });
    });

    it("cambiar la hora manda el instante nuevo en la zona de la cuenta", async () => {
      mockApi(remindersReply([WITH_NOTE]), remindersReply([WITH_NOTE]));
      put.mockResolvedValueOnce({ data: undefined, response: new Response(null, { status: 204 }) });
      renderPage();

      const dialog = await openEdit();
      fill(dialog, strings.inbox.timeLabel, "11:15");
      fireEvent.click(saveEdit(dialog));

      await waitFor(() => {
        expect(put).toHaveBeenCalledTimes(1);
      });
      expect(put).toHaveBeenCalledWith("/next-actions/{id}", {
        params: { path: { id: WITH_NOTE.id } },
        body: {
          title: WITH_NOTE.title,
          description: "Llevar el DNI",
          updated_at: WITH_NOTE.updated_at,
          reminder_at: "2026-12-20T11:15:00-03:00",
          warn_before_hours: 24,
        },
      });
    });

    it("un aviso de 721 horas no deja guardar", async () => {
      mockApi(remindersReply([WITH_NOTE]));
      renderPage();

      const dialog = await openEdit();
      fill(dialog, strings.reminders.warnLabel, "721");

      expect(saveEdit(dialog)).toHaveProperty("disabled", true);
      expect(put).not.toHaveBeenCalled();
    });

    // 0 y 720 son los extremos del aviso (RN-60): el mismo rango que valida el servidor.
    it.each([0, 720])("un aviso de %i horas se guarda", async (hours) => {
      mockApi(remindersReply([WITH_NOTE]), remindersReply([WITH_NOTE]));
      put.mockResolvedValueOnce({ data: undefined, response: new Response(null, { status: 204 }) });
      renderPage();

      const dialog = await openEdit();
      fill(dialog, strings.reminders.warnLabel, String(hours));
      expect(saveEdit(dialog)).toHaveProperty("disabled", false);
      fireEvent.click(saveEdit(dialog));

      await waitFor(() => {
        expect(put).toHaveBeenCalledTimes(1);
      });
      expect(put).toHaveBeenCalledWith("/next-actions/{id}", {
        params: { path: { id: WITH_NOTE.id } },
        body: {
          title: WITH_NOTE.title,
          description: "Llevar el DNI",
          updated_at: WITH_NOTE.updated_at,
          reminder_at: "2026-12-20T10:30:45-03:00",
          warn_before_hours: hours,
        },
      });
    });

    it.each([strings.actions.edit.dateLabel, strings.inbox.timeLabel])(
      "si %s queda a medio escribir, pide completar la fecha y la hora",
      async (label) => {
        mockApi(remindersReply([WITH_NOTE]));
        renderPage();
        const dialog = await openEdit();
        const input = within(dialog).getByLabelText(label);
        // jsdom no marca badInput para entradas parciales de fecha u hora.
        Object.defineProperty(input, "validity", { value: { badInput: true } });
        fireEvent.input(input);
        fireEvent.click(saveEdit(dialog));

        expect(within(dialog).getByRole("alert")).toHaveProperty(
          "textContent",
          "Completá la fecha y la hora del recordatorio antes de guardar.",
        );
        expect(put).not.toHaveBeenCalled();
      },
    );

    it("Cancelar devuelve el foco al botón Editar de la fila", async () => {
      mockApi(remindersReply([WITH_NOTE]));
      renderPage();
      const opener = await screen.findByRole("button", {
        name: strings.actions.edit.openFor(WITH_NOTE.title),
      });

      fireEvent.click(opener);
      const dialog = await screen.findByRole("dialog", {
        name: strings.actions.edit.reminderTitle,
      });
      fireEvent.click(within(dialog).getByRole("button", { name: strings.actions.edit.cancel }));

      expect(screen.queryByRole("dialog")).toBeNull();
      expect(put).not.toHaveBeenCalled();
      expect(document.activeElement).toBe(opener);
    });

    it("guardar cierra el panel y devuelve el foco al botón Editar de la fila", async () => {
      mockApi(remindersReply([WITH_NOTE]), remindersReply([WITH_NOTE]));
      put.mockResolvedValueOnce({ data: undefined, response: new Response(null, { status: 204 }) });
      renderPage();
      const opener = await screen.findByRole("button", {
        name: strings.actions.edit.openFor(WITH_NOTE.title),
      });

      fireEvent.click(opener);
      const dialog = await screen.findByRole("dialog", {
        name: strings.actions.edit.reminderTitle,
      });
      fireEvent.click(saveEdit(dialog));

      await waitFor(() => {
        expect(screen.queryByRole("dialog")).toBeNull();
      });
      // El foco lo devuelve la limpieza del efecto, que puede correr después de quitar el diálogo del DOM.
      await waitFor(() => {
        expect(document.activeElement).toBe(opener);
      });
    });

    it.each([
      [404, "not-found", strings.actions.edit.errors.notFound],
      [409, "action-changed", strings.actions.edit.errors.changed],
      [400, "bad-request", strings.actions.edit.errors.generic],
    ])(
      "con %i (%s) el aviso sale en el panel, que sigue abierto con lo escrito",
      async (status, code, message) => {
        mockApi(remindersReply([WITH_NOTE]));
        put.mockResolvedValueOnce(failure(status, code));
        renderPage();

        const dialog = await openEdit();
        fill(dialog, strings.actions.edit.titleLabel, "Renovar el seguro del auto");
        fireEvent.click(saveEdit(dialog));

        expect(await within(dialog).findByRole("alert")).toHaveProperty("textContent", message);
        expect(screen.getByRole("dialog", { name: strings.actions.edit.reminderTitle })).toBe(
          dialog,
        );
        expect(within(dialog).getByLabelText(strings.actions.edit.titleLabel)).toHaveProperty(
          "value",
          "Renovar el seguro del auto",
        );
      },
    );

    // ADR-0020: tras un Reintentar que sale bien el foco va al botón que abrió el diálogo de error si sigue usable; si no, al título.
    it("con 500, Reintentar guarda, cierra el panel y el foco queda en la pantalla (ADR-0020)", async () => {
      mockApi(remindersReply([WITH_NOTE]), remindersReply([WITH_NOTE]));
      put
        .mockResolvedValueOnce(failure(500))
        .mockResolvedValueOnce({ data: undefined, response: new Response(null, { status: 204 }) });
      renderPage();
      await screen.findByRole("button", {
        name: strings.actions.edit.openFor(WITH_NOTE.title),
      });

      const dialog = await openEdit();
      // En el navegador el botón tocado tiene el foco: es el que abre el diálogo de error y se desmonta con el panel.
      const saveButton = saveEdit(dialog);
      saveButton.focus();
      fireEvent.click(saveButton);

      const failed = await screen.findByRole("alertdialog");
      fireEvent.click(within(failed).getByRole("button", { name: strings.errors.retry }));

      await waitFor(() => {
        expect(screen.queryByRole("dialog")).toBeNull();
      });
      // El botón de Guardar ya no existe: el foco va al título, aunque el panel devuelva el foco a Editar.
      const heading = screen.getByRole("heading", { level: 1, name: strings.reminders.title });
      await waitFor(() => {
        expect(document.activeElement).toBe(heading);
      });
      expect(put).toHaveBeenCalledTimes(2);
    });

    it("con la fila ya fuera de la lista, el panel sigue abierto y Cancelar devuelve el foco al encabezado", async () => {
      mockApi(remindersReply([WITH_NOTE]), remindersReply([]));
      put.mockResolvedValueOnce(failure(409, "already-done"));
      renderPage();

      const dialog = await openEdit();
      fireEvent.click(saveEdit(dialog));

      expect(await within(dialog).findByRole("alert")).toHaveProperty(
        "textContent",
        strings.actions.edit.errors.done,
      );
      expect(await screen.findByText(strings.reminders.empty)).toBeTruthy();
      expect(screen.getByRole("dialog", { name: strings.actions.edit.reminderTitle })).toBe(dialog);

      fireEvent.click(within(dialog).getByRole("button", { name: strings.actions.edit.cancel }));

      expect(screen.queryByRole("dialog")).toBeNull();
      expect(document.activeElement).toBe(
        screen.getByRole("heading", { level: 1, name: strings.reminders.title }),
      );
    });
  });
});
