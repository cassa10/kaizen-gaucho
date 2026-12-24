import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, type Mock, vi } from "vitest";
import { api } from "../../api/client";
import { strings } from "../../shared/lib/i18n";
import { ErrorDialogProvider } from "../../shared/ui/ErrorDialog";
import { endSession, startSession } from "../../state/session";
import { NOTES_KEY } from "../kanban/queries";
import { READINGS_KEY } from "../learning/readingQueries";
import { REMINDERS_KEY } from "../reminders/queries";
import type { InboxItem } from "./InboxList";
import { DecisionPanel } from "./DecisionPanel";
import { throwOnLoadFailure } from "../../state/queryClient";

// Se mockea el cliente y no fetch: openapi-fetch y Node no aceptan la ruta relativa de tests anteriores.
vi.mock("../../api/client", () => ({ api: { GET: vi.fn(), POST: vi.fn() } }));

// openapi-fetch tipa GET genérico: con /projects/{id} en el spec, mock.calls quedaba never. La forma de la llamada se tipa a mano.
const get = vi.mocked(api.GET) as unknown as Mock<
  (path: string, ...rest: unknown[]) => Promise<unknown>
>;
const post = vi.mocked(api.POST);

const ITEM_ID = "11111111-1111-4111-8111-111111111111";
const CONTEXT_ID = "33333333-3333-4333-8333-333333333333";
const DELEGATE_CONTEXT_ID = "66666666-6666-4666-8666-666666666666";
const SEGMENT_ID = "55555555-5555-4555-8555-555555555555";
const ZONE = "America/Argentina/Buenos_Aires";
const item: InboxItem = {
  id: ITEM_ID,
  title: "Llamar al contador",
  created_at: "2026-12-08T10:00:00-03:00",
};

const processed = {
  id: ITEM_ID,
  outcome: "done_now" as const,
  processed_at: "2026-12-08T12:00:00-03:00",
};

const problem = (status: number, code: string) => ({
  type: `https://kaicho.jocasforge.com.ar/problems/${code}`,
  title: "Problem",
  status,
  code,
});

const failed = () =>
  Promise.resolve({
    error: problem(500, "internal"),
    response: new Response(null, { status: 500 }),
  });

// Responde por ruta: el panel pide la cuenta (zona horaria), las preferencias, los contextos y los segmentos.
function mockAccount({
  me = true,
  contexts = true,
  segments = true,
  defaultSegment = null,
}: { me?: boolean; contexts?: boolean; segments?: boolean; defaultSegment?: string | null } = {}) {
  get.mockImplementation((path) => {
    if (path === "/segments") {
      return segments
        ? Promise.resolve({
            data: { segments: [{ id: SEGMENT_ID, name: "Trabajo" }] },
            response: new Response(),
          })
        : failed();
    }
    if (path === "/me") {
      return Promise.resolve(
        me
          ? {
              data: {
                id: "44444444-4444-4444-8444-444444444444",
                email: "ana@kaizen.test",
                display_name: "Ana",
                role: "member",
                timezone: ZONE,
              },
              response: new Response(),
            }
          : { error: problem(500, "internal"), response: new Response(null, { status: 500 }) },
      );
    }
    if (path === "/settings") {
      return Promise.resolve({
        data: { default_segment_id: defaultSegment, weekly_review: null, notebooklm_url: null },
        response: new Response(),
      });
    }
    if (path === "/contexts") {
      return contexts
        ? Promise.resolve({
            data: {
              items: [
                { id: CONTEXT_ID, code: "casa", name: "Casa", color: "yellow", is_system: true },
                {
                  id: DELEGATE_CONTEXT_ID,
                  code: "delegate",
                  name: "Delegar",
                  color: "violet",
                  is_system: true,
                },
              ],
            },
            response: new Response(),
          })
        : failed();
    }
    throw new Error(`GET inesperado: ${path}`);
  });
}

const contextCalls = () => get.mock.calls.filter(([path]) => path === "/contexts").length;

function renderPanel(selected: InboxItem | null = item, onClose = vi.fn()) {
  const queryClient = new QueryClient({
    defaultOptions: { queries: { retry: false, throwOnError: throwOnLoadFailure } },
  });
  render(
    <QueryClientProvider client={queryClient}>
      <ErrorDialogProvider>
        <DecisionPanel item={selected} onClose={onClose} />
      </ErrorDialogProvider>
    </QueryClientProvider>,
  );
  return { onClose, queryClient };
}

function choose(label: string) {
  fireEvent.click(screen.getByRole("button", { name: label }));
}

function chooseContext(name: string) {
  const option = screen.getByRole<HTMLOptionElement>("option", { name });
  fireEvent.change(screen.getByLabelText(strings.inbox.contextLabel), {
    target: { value: option.value },
  });
}

// Las opciones llegan con la consulta de segmentos: sin esperarlas, el cambio no encuentra valor.
async function chooseSegment() {
  await screen.findByRole("option", { name: "Trabajo" });
  fireEvent.change(screen.getByLabelText(strings.inbox.segmentLabel), {
    target: { value: SEGMENT_ID },
  });
}

function save() {
  fireEvent.click(screen.getByRole("button", { name: strings.inbox.saveDecision }));
}

function processPath(id: string) {
  return { params: { path: { id } } };
}

describe("DecisionPanel", () => {
  beforeEach(() => {
    get.mockReset();
    post.mockReset();
    mockAccount();
    startSession("test-token", 900);
  });

  afterEach(() => {
    endSession();
  });

  it("sin ítem elegido muestra la invitación y ningún destino", () => {
    renderPanel(null);

    expect(screen.getByText(strings.inbox.decisionEmpty)).toBeTruthy();
    expect(screen.queryByRole("button", { name: strings.inbox.outcomes.done_now })).toBeNull();
  });

  it("Hecho ahora envía solo el destino y cierra el panel al guardar", async () => {
    post.mockResolvedValueOnce({ data: processed, response: new Response(null, { status: 200 }) });
    const { onClose } = renderPanel();

    choose(strings.inbox.outcomes.done_now);
    expect(
      screen
        .getByRole("button", { name: strings.inbox.outcomes.done_now })
        .getAttribute("aria-pressed"),
    ).toBe("true");
    save();

    await waitFor(() => {
      expect(onClose).toHaveBeenCalled();
    });
    expect(post).toHaveBeenCalledWith("/inbox-items/{id}/process", {
      ...processPath(ITEM_ID),
      body: { outcome: "done_now" },
    });
  });

  it("Descartar pide confirmación: Cancelar no envía y Descartar sí", async () => {
    post.mockResolvedValueOnce({
      data: { ...processed, outcome: "discarded" },
      response: new Response(null, { status: 200 }),
    });
    renderPanel();

    choose(strings.inbox.outcomes.discarded);
    save();

    const question = screen.getByRole("group", { name: strings.inbox.discardQuestion });
    expect(post).not.toHaveBeenCalled();
    fireEvent.click(within(question).getByRole("button", { name: strings.inbox.cancel }));
    expect(screen.queryByRole("group", { name: strings.inbox.discardQuestion })).toBeNull();
    expect(post).not.toHaveBeenCalled();

    save();
    fireEvent.click(
      within(screen.getByRole("group", { name: strings.inbox.discardQuestion })).getByRole(
        "button",
        { name: strings.inbox.discard },
      ),
    );

    await waitFor(() => {
      expect(post).toHaveBeenCalledWith("/inbox-items/{id}/process", {
        ...processPath(ITEM_ID),
        body: { outcome: "discarded" },
      });
    });
  });

  it("al cancelar el descarte, el foco vuelve a Guardar", () => {
    renderPanel();
    choose(strings.inbox.outcomes.discarded);
    save();

    const question = screen.getByRole("group", { name: strings.inbox.discardQuestion });
    const cancel = within(question).getByRole("button", { name: strings.inbox.cancel });
    // Como en el navegador, Cancelar tiene el foco al pulsarlo y al desmontarse lo pierde.
    cancel.focus();
    fireEvent.click(cancel);

    expect(document.activeElement).toBe(
      screen.getByRole("button", { name: strings.inbox.saveDecision }),
    );
  });

  it("Próxima acción exige segmento y contexto, y envía segment_id y context_id", async () => {
    post.mockResolvedValueOnce({
      data: { ...processed, outcome: "next_action" },
      response: new Response(null, { status: 200 }),
    });
    renderPanel();
    choose(strings.inbox.outcomes.next_action);
    expect(screen.getByRole("button", { name: strings.inbox.saveDecision })).toHaveProperty(
      "disabled",
      true,
    );

    // Sin segmento Guardar sigue deshabilitado, aunque haya contexto, y no hay segmento preseleccionado.
    await screen.findByRole("option", { name: "Casa" });
    expect(screen.getByLabelText(strings.inbox.segmentLabel)).toHaveProperty("value", "");
    chooseContext("Casa");
    expect(screen.getByRole("button", { name: strings.inbox.saveDecision })).toHaveProperty(
      "disabled",
      true,
    );
    await chooseSegment();
    expect(screen.getByRole("button", { name: strings.inbox.saveDecision })).toHaveProperty(
      "disabled",
      false,
    );
    save();

    await waitFor(() => {
      expect(post).toHaveBeenCalledWith("/inbox-items/{id}/process", {
        ...processPath(ITEM_ID),
        body: { outcome: "next_action", segment_id: SEGMENT_ID, context_id: CONTEXT_ID },
      });
    });
  });

  it("cada contexto va con su color y el elegido es el que se envía", async () => {
    post.mockResolvedValueOnce({
      data: { ...processed, outcome: "next_action" },
      response: new Response(null, { status: 200 }),
    });
    renderPanel();
    choose(strings.inbox.outcomes.next_action);
    await chooseSegment();
    await screen.findByRole("option", { name: "Casa" });

    const select = screen.getByRole("combobox", { name: strings.inbox.contextLabel });
    const badgeColor = (element: HTMLElement) =>
      element.querySelector<HTMLElement>(".context-badge")?.style.getPropertyValue("--ctx");
    expect(badgeColor(screen.getByRole("option", { name: "Casa" }))).toBe("var(--ctx-yellow)");
    expect(badgeColor(screen.getByRole("option", { name: "Delegar" }))).toBe("var(--ctx-violet)");
    chooseContext("Casa");
    expect(
      screen
        .getByText("Casa", { selector: "button .context-badge" })
        .style.getPropertyValue("--ctx"),
    ).toBe("var(--ctx-yellow)");
    expect(select).toHaveProperty("value", CONTEXT_ID);
    save();

    await waitFor(() => {
      expect(post).toHaveBeenCalledWith("/inbox-items/{id}/process", {
        ...processPath(ITEM_ID),
        body: { outcome: "next_action", segment_id: SEGMENT_ID, context_id: CONTEXT_ID },
      });
    });
  });

  it("con segmento por defecto en la lista, lo preselecciona al elegir Próxima acción", async () => {
    mockAccount({ defaultSegment: SEGMENT_ID });
    renderPanel();
    choose(strings.inbox.outcomes.next_action);

    await waitFor(() => {
      expect(screen.getByLabelText(strings.inbox.segmentLabel)).toHaveProperty("value", SEGMENT_ID);
    });
  });

  it("si el segmento por defecto ya no está en la lista, no se preselecciona", async () => {
    mockAccount({ defaultSegment: "99999999-9999-4999-8999-999999999999" });
    renderPanel();
    choose(strings.inbox.outcomes.next_action);
    await screen.findByRole("option", { name: "Casa" });

    expect(screen.getByLabelText(strings.inbox.segmentLabel)).toHaveProperty("value", "");
  });

  it("Crear proyecto exige segmento y estado, y envía segment_id y project_status", async () => {
    post.mockResolvedValueOnce({
      data: { ...processed, outcome: "project" },
      response: new Response(null, { status: 200 }),
    });
    renderPanel();
    choose(strings.inbox.outcomes.project);
    expect(screen.getByRole("button", { name: strings.inbox.saveDecision })).toHaveProperty(
      "disabled",
      true,
    );

    fireEvent.click(screen.getByLabelText(strings.inbox.projectStatus.future));
    expect(screen.getByRole("button", { name: strings.inbox.saveDecision })).toHaveProperty(
      "disabled",
      true,
    );
    await chooseSegment();
    save();

    await waitFor(() => {
      expect(post).toHaveBeenCalledWith("/inbox-items/{id}/process", {
        ...processPath(ITEM_ID),
        body: { outcome: "project", segment_id: SEGMENT_ID, project_status: "future" },
      });
    });
  });

  it("Recordatorio exige segmento, contexto, fecha y hora, y envía reminder_at con el offset de la zona de la cuenta", async () => {
    post.mockResolvedValueOnce({
      data: { ...processed, outcome: "reminder" },
      response: new Response(null, { status: 200 }),
    });
    renderPanel();
    choose(strings.inbox.outcomes.reminder);
    await chooseSegment();
    // Las opciones llegan con la consulta de contextos: sin esperarlas, el cambio no encuentra valor.
    await screen.findByRole("option", { name: "Casa" });
    chooseContext("Casa");
    fireEvent.change(screen.getByLabelText(strings.inbox.dateLabel), {
      target: { value: "2026-12-15" },
    });
    // Sin hora todavía, el panel nombra la zona pero no calcula offset.
    expect(await screen.findByText(`Hora de ${ZONE}`)).toBeTruthy();
    expect(screen.getByRole("button", { name: strings.inbox.saveDecision })).toHaveProperty(
      "disabled",
      true,
    );
    fireEvent.change(screen.getByLabelText(strings.inbox.timeLabel), {
      target: { value: "10:30" },
    });
    expect(screen.getByText(`Hora de ${ZONE} (UTC-03:00)`)).toBeTruthy();
    save();

    await waitFor(() => {
      expect(post).toHaveBeenCalledWith("/inbox-items/{id}/process", {
        ...processPath(ITEM_ID),
        body: {
          outcome: "reminder",
          segment_id: SEGMENT_ID,
          context_id: CONTEXT_ID,
          reminder_at: "2026-12-15T10:30:00-03:00",
          warn_before_hours: 24,
        },
      });
    });
  });

  describe("Delegar (RN-37)", () => {
    const delegatedTo = () =>
      screen.getByLabelText<HTMLInputElement>(strings.delegation.delegatedToLabel);
    const followUp = () =>
      screen.getByLabelText<HTMLInputElement>(strings.delegation.followUpLabel);
    const saveButton = () => screen.getByRole("button", { name: strings.inbox.saveDecision });

    // Próxima acción con segmento elegido y el contexto que se pasa (Casa o Delegar).
    async function chooseNextAction(contextName: string) {
      choose(strings.inbox.outcomes.next_action);
      await chooseSegment();
      await screen.findByRole("option", { name: "Delegar" });
      chooseContext(contextName);
    }

    it("con Delegar pide persona y fecha, y Guardar exige las dos", async () => {
      renderPanel();
      await chooseNextAction("Delegar");
      expect(delegatedTo()).toHaveProperty("required", true);
      expect(followUp()).toHaveProperty("required", true);
      expect(saveButton()).toHaveProperty("disabled", true);

      fireEvent.change(delegatedTo(), { target: { value: "Ana" } });
      expect(saveButton()).toHaveProperty("disabled", true);

      fireEvent.change(followUp(), { target: { value: "2026-12-20" } });
      expect(saveButton()).toHaveProperty("disabled", false);

      // Solo espacios no cuentan como persona.
      fireEvent.change(delegatedTo(), { target: { value: "   " } });
      expect(saveButton()).toHaveProperty("disabled", true);
    });

    it("envía delegated_to recortada y follow_up_date solo con Delegar", async () => {
      post.mockResolvedValueOnce({
        data: { ...processed, outcome: "next_action" },
        response: new Response(null, { status: 200 }),
      });
      renderPanel();
      await chooseNextAction("Delegar");
      fireEvent.change(delegatedTo(), { target: { value: "  Ana  " } });
      fireEvent.change(followUp(), { target: { value: "2026-12-20" } });
      save();

      await waitFor(() => {
        expect(post).toHaveBeenCalledWith("/inbox-items/{id}/process", {
          ...processPath(ITEM_ID),
          body: {
            outcome: "next_action",
            segment_id: SEGMENT_ID,
            context_id: DELEGATE_CONTEXT_ID,
            delegated_to: "Ana",
            follow_up_date: "2026-12-20",
          },
        });
      });
    });

    it("con otro contexto no muestra los campos de Delegar ni los envía", async () => {
      post.mockResolvedValueOnce({
        data: { ...processed, outcome: "next_action" },
        response: new Response(null, { status: 200 }),
      });
      renderPanel();
      await chooseNextAction("Delegar");
      expect(delegatedTo()).toBeTruthy();

      chooseContext("Casa");
      expect(screen.queryByLabelText(strings.delegation.delegatedToLabel)).toBeNull();
      expect(screen.queryByLabelText(strings.delegation.followUpLabel)).toBeNull();
      save();

      await waitFor(() => {
        expect(post).toHaveBeenCalledWith("/inbox-items/{id}/process", {
          ...processPath(ITEM_ID),
          body: { outcome: "next_action", segment_id: SEGMENT_ID, context_id: CONTEXT_ID },
        });
      });
      const [, init] = post.mock.calls[0] as unknown as [string, { body: object }];
      expect(init.body).not.toHaveProperty("delegated_to");
      expect(init.body).not.toHaveProperty("follow_up_date");
    });

    it("con recordatorio, la opción Delegar queda deshabilitada y Casa no", async () => {
      renderPanel();
      choose(strings.inbox.outcomes.reminder);
      await chooseSegment();

      expect(await screen.findByRole("option", { name: "Delegar" })).toHaveProperty(
        "disabled",
        true,
      );
      expect(screen.getByRole("option", { name: "Casa" })).toHaveProperty("disabled", false);
    });

    it("al pasar a recordatorio con Delegar elegido, el contexto se limpia y Guardar no habilita", async () => {
      renderPanel();
      await chooseNextAction("Delegar");
      choose(strings.inbox.outcomes.reminder);
      fireEvent.change(screen.getByLabelText(strings.inbox.dateLabel), {
        target: { value: "2026-12-15" },
      });
      fireEvent.change(screen.getByLabelText(strings.inbox.timeLabel), {
        target: { value: "10:30" },
      });

      expect(screen.getByLabelText(strings.inbox.contextLabel)).toHaveProperty("value", "");
      expect(saveButton()).toHaveProperty("disabled", true);
    });
  });

  describe("aviso previo del recordatorio", () => {
    // Deja el recordatorio listo para guardar, con el aviso en su valor por defecto.
    async function fillReminder() {
      choose(strings.inbox.outcomes.reminder);
      await chooseSegment();
      await screen.findByRole("option", { name: "Casa" });
      chooseContext("Casa");
      fireEvent.change(screen.getByLabelText(strings.inbox.dateLabel), {
        target: { value: "2026-12-15" },
      });
      fireEvent.change(screen.getByLabelText(strings.inbox.timeLabel), {
        target: { value: "10:30" },
      });
      await screen.findByText(`Hora de ${ZONE} (UTC-03:00)`);
    }

    const warnInput = () => screen.getByLabelText<HTMLInputElement>(strings.reminders.warnLabel);
    const saveButton = () => screen.getByRole("button", { name: strings.inbox.saveDecision });

    it("arranca en 24 horas y solo aparece con Recordatorio", () => {
      renderPanel();
      expect(screen.queryByLabelText(strings.reminders.warnLabel)).toBeNull();

      choose(strings.inbox.outcomes.next_action);
      expect(screen.queryByLabelText(strings.reminders.warnLabel)).toBeNull();

      choose(strings.inbox.outcomes.reminder);
      expect(warnInput().value).toBe("24");
      expect(warnInput().type).toBe("number");
    });

    it.each([
      ["48", 48],
      ["0", 0],
      ["720", 720],
    ])("envía el valor elegido (%s horas)", async (typed, expected) => {
      post.mockResolvedValueOnce({
        data: { ...processed, outcome: "reminder" },
        response: new Response(null, { status: 200 }),
      });
      renderPanel();
      await fillReminder();
      fireEvent.change(warnInput(), { target: { value: typed } });
      save();

      await waitFor(() => {
        expect(post).toHaveBeenCalledWith("/inbox-items/{id}/process", {
          ...processPath(ITEM_ID),
          body: {
            outcome: "reminder",
            segment_id: SEGMENT_ID,
            context_id: CONTEXT_ID,
            reminder_at: "2026-12-15T10:30:00-03:00",
            warn_before_hours: expected,
          },
        });
      });
    });

    it.each(["", "-1", "721", "1.5"])("con %j deshabilita Guardar", async (typed) => {
      renderPanel();
      await fillReminder();
      expect(saveButton()).toHaveProperty("disabled", false);

      fireEvent.change(warnInput(), { target: { value: typed } });

      expect(saveButton()).toHaveProperty("disabled", true);
      expect(post).not.toHaveBeenCalled();
    });

    it("con 422 en warn_before_hours muestra el motivo del servidor", async () => {
      post.mockResolvedValueOnce({
        error: {
          ...problem(422, "validation-error"),
          errors: [{ field: "warn_before_hours", message: "El aviso va de 0 a 720 horas." }],
        },
        response: new Response(null, { status: 422 }),
      });
      renderPanel();
      await fillReminder();
      save();

      expect(await screen.findByRole("alert")).toHaveProperty(
        "textContent",
        "No se pudo procesar el ítem: El aviso va de 0 a 720 horas.",
      );
    });

    it("al guardar con éxito vuelve a pedir los recordatorios", async () => {
      post.mockResolvedValueOnce({
        data: { ...processed, outcome: "reminder" },
        response: new Response(null, { status: 200 }),
      });
      const { queryClient } = renderPanel();
      const invalidate = vi.spyOn(queryClient, "invalidateQueries");
      await fillReminder();
      save();

      await waitFor(() => {
        expect(invalidate).toHaveBeenCalledWith({ queryKey: REMINDERS_KEY });
      });
    });
  });

  describe.each([
    { outcome: "reading", label: strings.inbox.outcomes.reading, key: READINGS_KEY },
    { outcome: "note", label: strings.inbox.outcomes.note, key: NOTES_KEY },
  ] as const)("destino $outcome", ({ outcome, label, key }) => {
    const linked = { ...item, title: "Leer esto https://example.com/a." };
    const field = () => screen.getByLabelText<HTMLInputElement>(strings.readings.url);
    const type = (value: string) => fireEvent.change(field(), { target: { value } });

    it.each([
      { name: "precargado", edit: undefined, url: "https://example.com/a" },
      { name: "editado", edit: "  https://example.com/b  ", url: "https://example.com/b" },
      { name: "borrado", edit: "", url: undefined },
    ])("manda el enlace $name y vuelve a pedir su lista", async ({ edit, url }) => {
      post.mockResolvedValueOnce({
        data: { ...processed, outcome },
        response: new Response(null, { status: 200 }),
      });
      const { onClose, queryClient } = renderPanel(linked);
      const invalidate = vi.spyOn(queryClient, "invalidateQueries");
      choose(label);
      if (edit !== undefined) type(edit);
      save();

      await waitFor(() => {
        expect(onClose).toHaveBeenCalled();
      });
      expect(post.mock.calls[0]?.[1]).toStrictEqual({
        ...processPath(ITEM_ID),
        body: url === undefined ? { outcome } : { outcome, url },
      });
      expect(invalidate).toHaveBeenCalledWith({ queryKey: key });
    });

    it("sin enlace en el texto, el campo queda vacío y no se manda url", async () => {
      post.mockResolvedValueOnce({
        data: { ...processed, outcome },
        response: new Response(null, { status: 200 }),
      });
      renderPanel();
      choose(label);
      expect(field().value).toBe("");
      save();

      await waitFor(() => {
        expect(post).toHaveBeenCalled();
      });
      expect(post.mock.calls[0]?.[1]).toStrictEqual({
        ...processPath(ITEM_ID),
        body: { outcome },
      });
    });

    it("con un enlace inválido muestra el error, lo enfoca y no manda nada", () => {
      renderPanel();
      choose(label);
      type("example.com");
      expect(screen.queryByRole("alert")).toBeNull();
      save();

      expect(screen.getByRole("alert").textContent).toBe(strings.readings.urlError);
      expect(field().getAttribute("aria-invalid")).toBe("true");
      expect(field().getAttribute("aria-describedby")).toBe(screen.getByRole("alert").id);
      expect(document.activeElement).toBe(field());
      expect(post).not.toHaveBeenCalled();
    });
  });

  it("el enlace se conserva al cambiar de destino y los demás no lo mandan", async () => {
    post.mockResolvedValueOnce({ data: processed, response: new Response(null, { status: 200 }) });
    renderPanel();
    choose(strings.inbox.outcomes.reading);
    fireEvent.change(screen.getByLabelText(strings.readings.url), {
      target: { value: "mal" },
    });
    choose(strings.inbox.outcomes.note);
    expect(screen.getByLabelText(strings.readings.url)).toHaveProperty("value", "mal");
    choose(strings.inbox.outcomes.done_now);
    expect(screen.queryByLabelText(strings.readings.url)).toBeNull();
    save();

    await waitFor(() => {
      expect(post).toHaveBeenCalled();
    });
    expect(post.mock.calls[0]?.[1]).toStrictEqual({
      ...processPath(ITEM_ID),
      body: { outcome: "done_now" },
    });
  });

  it("sin zona de la cuenta no guarda el recordatorio y avisa", async () => {
    mockAccount({ me: false });
    renderPanel();
    choose(strings.inbox.outcomes.reminder);
    await chooseSegment();
    await screen.findByRole("option", { name: "Casa" });
    chooseContext("Casa");
    fireEvent.change(screen.getByLabelText(strings.inbox.dateLabel), {
      target: { value: "2026-12-15" },
    });
    fireEvent.change(screen.getByLabelText(strings.inbox.timeLabel), {
      target: { value: "10:30" },
    });

    expect(await screen.findByRole("alert")).toHaveProperty(
      "textContent",
      strings.inbox.errors.timezone,
    );
    expect(screen.getByRole("button", { name: strings.inbox.saveDecision })).toHaveProperty(
      "disabled",
      true,
    );
    expect(post).not.toHaveBeenCalled();
  });

  it("si /contexts falla avisa y deshabilita Guardar en los destinos con contexto", async () => {
    mockAccount({ contexts: false });
    renderPanel();
    choose(strings.inbox.outcomes.next_action);

    expect(await screen.findByRole("alert")).toHaveProperty(
      "textContent",
      strings.inbox.errors.contexts,
    );
    expect(screen.getByRole("alert").closest("[aria-busy]")).toBeNull();
    expect(screen.getByRole("button", { name: strings.inbox.saveDecision })).toHaveProperty(
      "disabled",
      true,
    );

    // Hecho ahora no usa contextos: sigue disponible.
    choose(strings.inbox.outcomes.done_now);
    expect(screen.getByRole("button", { name: strings.inbox.saveDecision })).toHaveProperty(
      "disabled",
      false,
    );
  });

  it("si /segments falla avisa y deshabilita Guardar en los destinos con segmento", async () => {
    mockAccount({ segments: false });
    renderPanel();
    choose(strings.inbox.outcomes.project);

    expect(await screen.findByRole("alert")).toHaveProperty(
      "textContent",
      strings.inbox.errors.segments,
    );
    fireEvent.click(screen.getByLabelText(strings.inbox.projectStatus.future));
    expect(screen.getByRole("button", { name: strings.inbox.saveDecision })).toHaveProperty(
      "disabled",
      true,
    );
  });

  it("Hecho ahora y Descartar no muestran el segmento", () => {
    renderPanel();
    for (const outcome of [strings.inbox.outcomes.done_now, strings.inbox.outcomes.discarded]) {
      choose(outcome);
      expect(screen.queryByLabelText(strings.inbox.segmentLabel)).toBeNull();
    }
  });

  it("si el segmento ya no existe avisa, vuelve a pedir los segmentos y limpia la elección", async () => {
    post.mockResolvedValueOnce({
      error: problem(404, "segment-not-found"),
      response: new Response(null, { status: 404 }),
    });
    renderPanel();
    choose(strings.inbox.outcomes.project);
    await chooseSegment();
    fireEvent.click(screen.getByLabelText(strings.inbox.projectStatus.active));
    const before = get.mock.calls.filter(([path]) => path === "/segments").length;

    save();

    expect(await screen.findByRole("alert")).toHaveProperty(
      "textContent",
      strings.inbox.errors.segmentGone,
    );
    await waitFor(() => {
      expect(get.mock.calls.filter(([path]) => path === "/segments").length).toBeGreaterThan(
        before,
      );
    });
    expect(screen.getByLabelText(strings.inbox.segmentLabel)).toHaveProperty("value", "");
    expect(screen.getByRole("button", { name: strings.inbox.saveDecision })).toHaveProperty(
      "disabled",
      true,
    );
  });

  it("si el contexto ya no existe avisa, vuelve a pedir los contextos y limpia la elección", async () => {
    post.mockResolvedValueOnce({
      error: problem(404, "context-not-found"),
      response: new Response(null, { status: 404 }),
    });
    renderPanel();
    choose(strings.inbox.outcomes.next_action);
    await chooseSegment();
    await screen.findByRole("option", { name: "Casa" });
    const context = screen.getByRole("option", { name: "Casa" });
    chooseContext("Casa");
    const before = contextCalls();

    save();

    expect(await screen.findByRole("alert")).toHaveProperty(
      "textContent",
      strings.inbox.errors.contextGone,
    );
    await waitFor(() => {
      expect(contextCalls()).toBeGreaterThan(before);
    });
    expect(context).toHaveProperty("selected", false);
    expect(screen.getByRole("button", { name: strings.inbox.saveDecision })).toHaveProperty(
      "disabled",
      true,
    );
  });

  it("un 404 not-found del ítem muestra el aviso genérico y no limpia el contexto", async () => {
    post.mockResolvedValueOnce({
      error: problem(404, "not-found"),
      response: new Response(null, { status: 404 }),
    });
    renderPanel();
    choose(strings.inbox.outcomes.next_action);
    await chooseSegment();
    await screen.findByRole("option", { name: "Casa" });
    const context = screen.getByRole("option", { name: "Casa" });
    chooseContext("Casa");

    save();

    expect(await screen.findByRole("alert")).toHaveProperty(
      "textContent",
      strings.inbox.errors.save,
    );
    expect(context).toHaveProperty("selected", true);
  });

  it("mientras guarda, los destinos quedan deshabilitados", async () => {
    post.mockReturnValueOnce(new Promise<never>(() => undefined));
    renderPanel();
    choose(strings.inbox.outcomes.done_now);
    save();

    expect(await screen.findByRole("button", { name: strings.inbox.saving })).toHaveProperty(
      "disabled",
      true,
    );
    for (const label of Object.values(strings.inbox.outcomes)) {
      expect(screen.getByRole("button", { name: label })).toHaveProperty("disabled", true);
    }
  });

  it("con 409 muestra que ya se procesó y deja el panel abierto", async () => {
    post.mockResolvedValueOnce({
      error: problem(409, "already-processed"),
      response: new Response(null, { status: 409 }),
    });
    const { onClose } = renderPanel();
    choose(strings.inbox.outcomes.done_now);
    save();

    expect(await screen.findByRole("alert")).toHaveProperty(
      "textContent",
      strings.inbox.errors.processed,
    );
    expect(onClose).not.toHaveBeenCalled();
    expect(screen.getByText("Llamar al contador")).toBeTruthy();
  });

  it("con 422 muestra el motivo que manda el servidor", async () => {
    post.mockResolvedValueOnce({
      error: {
        ...problem(422, "validation-error"),
        errors: [{ field: "segment_id", message: "Elegí un segmento." }],
      },
      response: new Response(null, { status: 422 }),
    });
    renderPanel();
    choose(strings.inbox.outcomes.done_now);
    save();

    expect(await screen.findByRole("alert")).toHaveProperty(
      "textContent",
      "No se pudo procesar el ítem: Elegí un segmento.",
    );
  });

  it("con 422 sin motivo muestra el aviso genérico", async () => {
    post.mockResolvedValueOnce({
      error: problem(422, "invalid"),
      response: new Response(null, { status: 422 }),
    });
    renderPanel();
    choose(strings.inbox.outcomes.done_now);
    save();

    expect(await screen.findByRole("alert")).toHaveProperty(
      "textContent",
      strings.inbox.errors.invalid,
    );
  });

  it("si falla la red abre el diálogo de error y Reintentar manda el mismo proceso", async () => {
    post.mockRejectedValueOnce(new TypeError("Failed to fetch")).mockResolvedValueOnce({
      data: { id: item.id, outcome: "done_now", processed_at: item.created_at },
      response: new Response(null, { status: 200 }),
    });
    const { onClose } = renderPanel();
    choose(strings.inbox.outcomes.done_now);
    save();

    const dialog = await screen.findByRole("alertdialog");
    expect(within(dialog).getByText(strings.inbox.errors.processTitle)).toBeTruthy();
    expect(within(dialog).getByText(strings.errors.network)).toBeTruthy();
    expect(screen.queryByRole("alert")).toBeNull();
    expect(onClose).not.toHaveBeenCalled();

    fireEvent.click(within(dialog).getByRole("button", { name: strings.errors.retry }));

    await waitFor(() => {
      expect(post).toHaveBeenCalledTimes(2);
    });
    expect(post.mock.calls[1]).toEqual(post.mock.calls[0]);
    await waitFor(() => {
      expect(screen.queryByRole("alertdialog")).toBeNull();
    });
  });

  describe("en móvil", () => {
    beforeEach(() => {
      vi.spyOn(window, "matchMedia").mockImplementation(
        (query: string) =>
          ({
            matches: false,
            media: query,
            addEventListener: () => undefined,
            removeEventListener: () => undefined,
          }) as unknown as MediaQueryList,
      );
    });

    afterEach(() => {
      vi.restoreAllMocks();
    });

    it("sin selección no muestra la decisión", () => {
      renderPanel(null);
      expect(screen.queryByRole("region", { name: strings.inbox.decisionTitle })).toBeNull();
    });

    it("enfoca la pregunta y permite volver sin enviar la decisión", () => {
      const { onClose } = renderPanel();
      expect(document.activeElement).toBe(
        screen.getByRole("heading", { name: strings.inbox.decisionTitle }),
      );
      choose(strings.inbox.outcomes.done_now);
      fireEvent.click(screen.getByRole("button", { name: strings.inbox.backToList }));
      expect(onClose).toHaveBeenCalledTimes(1);
      expect(post).not.toHaveBeenCalled();
    });
  });
});
