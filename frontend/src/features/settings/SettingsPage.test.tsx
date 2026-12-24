import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import type { ReactNode } from "react";
import { fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, type Mock, vi } from "vitest";
import { api } from "../../api/client";
import { strings } from "../../shared/lib/i18n";
import { ErrorDialogProvider } from "../../shared/ui/ErrorDialog";
import { renderLoadFailure } from "../../test/renderLoadFailure";
import { endSession, startSession } from "../../state/session";
import { WEEKLY_REVIEWS_KEY } from "../review/queries";
import type { UserSettings } from "./queries";
import { SettingsPage } from "./SettingsPage";
import { findStatusWith } from "../../test/status";

// Se mockea el cliente y no fetch: openapi-fetch y Node no aceptan la ruta relativa de tests anteriores.
vi.mock("../../api/client", () => ({
  api: { GET: vi.fn(), PATCH: vi.fn(), PUT: vi.fn(), DELETE: vi.fn() },
}));

// openapi-fetch tipa GET genérico: la forma de la llamada se tipa a mano.
const get = vi.mocked(api.GET) as unknown as Mock<(path: string) => Promise<unknown>>;
const patch = vi.mocked(api.PATCH);
const put = vi.mocked(api.PUT);
const del = vi.mocked(api.DELETE);

const ZONE = "America/Argentina/Buenos_Aires";
const SEGMENT = { id: "50000000-0000-4000-8000-000000000001", name: "Laboral" };
const CONTEXTS = [
  {
    id: "70000000-0000-4000-8000-000000000001",
    code: "rock",
    name: "Roca",
    color: "red",
    is_system: true,
  },
];
const NOTEBOOK = "https://notebooklm.google.com/notebook/abc";
const NONE: UserSettings = {
  default_segment_id: null,
  weekly_review: null,
  monthly_review: null,
  notebooklm_url: null,
  max_secondaries: 5,
  review_history_weeks: 6,
};

function ok(data: unknown) {
  // El mock no tipa el cuerpo de cada ruta: el tipo real lo fija el cliente generado.
  return { data: data as never, response: new Response() };
}

function fail(status: number, errors: { field: string; message: string }[]) {
  return {
    error: {
      type: "https://kaicho.jocasforge.com.ar/problems/validation-error",
      title: "Problem",
      status,
      code: "validation-error",
      errors,
    },
    response: new Response(null, { status }),
  };
}

/** 422 que manda el servidor cuando el plan de hoy o el de mañana tiene más secundarias que el máximo pedido. */
function planExceeds() {
  return {
    error: {
      type: "https://kaicho.jocasforge.com.ar/problems/plan-exceeds-max-secondaries",
      title: "Problem",
      status: 422,
      code: "plan-exceeds-max-secondaries",
    },
    response: new Response(null, { status: 422 }),
  };
}

/** 404 que manda el servidor cuando el segmento por defecto no existe o es de otro usuario (RN-19). */
function segmentGone() {
  return {
    error: {
      type: "https://kaicho.jocasforge.com.ar/problems/segment-not-found",
      title: "Problem",
      status: 404,
      code: "segment-not-found",
    },
    response: new Response(null, { status: 404 }),
  };
}

/** Un 5xx sin cuerpo, como lo deja un proxy o un servidor caído. */
function serverError() {
  return { error: undefined, response: new Response(null, { status: 500 }) } as never;
}

/** Responde por ruta: la cuenta (zona horaria), las preferencias guardadas y los segmentos. */
function mockApi(settings: UserSettings = NONE, timezone = ZONE, segments = [SEGMENT]) {
  get.mockImplementation((path) => {
    if (path === "/me") {
      return Promise.resolve(
        ok({
          id: "44444444-4444-4444-8444-444444444444",
          email: "ana@kaizen.test",
          display_name: "Ana",
          role: "member",
          timezone,
        }),
      );
    }
    if (path === "/settings") return Promise.resolve(ok(settings));
    if (path === "/segments") return Promise.resolve(ok({ segments }));
    if (path === "/contexts") return Promise.resolve(ok({ items: CONTEXTS }));
    throw new Error(`GET inesperado: ${path}`);
  });
}

function renderPage() {
  const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  render(
    <QueryClientProvider client={queryClient}>
      <ErrorDialogProvider>
        <SettingsPage />
      </ErrorDialogProvider>
    </QueryClientProvider>,
  );
  return queryClient;
}

const timezoneForm = () =>
  screen.getByLabelText(strings.settings.timezone.label).closest("form") as HTMLElement;
const preferencesForm = () =>
  screen.getByLabelText(strings.settings.preferences.defaultSegment).closest("form") as HTMLElement;
const saveIn = (form: HTMLElement) =>
  within(form).getByRole("button", { name: strings.inbox.save });

/** "Día" y "Hora" están en la Revisión semanal y en la mensual: cada control se busca dentro de su grupo. */
const weekly = () =>
  within(screen.getByRole("group", { name: strings.settings.preferences.weeklyReview }));
const monthly = () =>
  within(screen.getByRole("group", { name: strings.settings.preferences.monthlyReview }));

/** Cuántas veces se pidió una ruta GET. */
const calls = (path: string) => get.mock.calls.filter(([p]) => p === path).length;

/** Texto del mensaje que el control referencia con aria-describedby. */
function errorOf(control: HTMLElement): string {
  return document.getElementById(control.getAttribute("aria-describedby") ?? "")?.textContent ?? "";
}

/** Espera a que lleguen los segmentos: sin opciones, el select no toma el valor. */
async function segmentsLoaded() {
  // Acotado al select: sobre toda la pantalla cada intento recorre las ~420 zonas horarias y, con CPU escasa, pasa el timeout.
  const select = await screen.findByLabelText(strings.settings.preferences.defaultSegment);
  await within(select).findByRole("option", { name: SEGMENT.name });
}

describe("SettingsPage", () => {
  beforeEach(() => {
    get.mockReset();
    patch.mockReset();
    put.mockReset();
    del.mockReset();
    startSession("test-token", 900);
  });

  afterEach(() => {
    endSession();
  });

  it("muestra la zona de la cuenta y las preferencias guardadas", async () => {
    mockApi({
      default_segment_id: SEGMENT.id,
      weekly_review: { weekday: 1, time: "08:30" },
      monthly_review: null,
      notebooklm_url: NOTEBOOK,
      max_secondaries: 5,
      review_history_weeks: 6,
    });
    renderPage();
    await segmentsLoaded();

    expect(screen.getByLabelText(strings.settings.timezone.label)).toHaveProperty("value", ZONE);
    expect(screen.getByLabelText(strings.settings.preferences.defaultSegment)).toHaveProperty(
      "value",
      SEGMENT.id,
    );
    expect(weekly().getByLabelText(strings.settings.preferences.weekday)).toHaveProperty(
      "value",
      "1",
    );
    expect(weekly().getByLabelText(strings.settings.preferences.time)).toHaveProperty(
      "value",
      "08:30",
    );
    expect(screen.getByLabelText(strings.settings.preferences.notebooklmUrl)).toHaveProperty(
      "value",
      NOTEBOOK,
    );
  });

  it("conserva el borrador al plegar las preferencias y volver a abrirlas", async () => {
    mockApi();
    renderPage();
    const history = await screen.findByLabelText(strings.settings.preferences.history);
    const button = screen.getByRole("button", { name: strings.settings.preferences.title });
    expect(button.getAttribute("aria-expanded")).toBe("false");
    fireEvent.click(button);
    fireEvent.change(history, { target: { value: "8" } });
    fireEvent.click(button);
    fireEvent.click(button);
    expect(button.getAttribute("aria-expanded")).toBe("true");
    expect(screen.getByLabelText(strings.settings.preferences.history)).toHaveProperty(
      "value",
      "8",
    );
  });

  it("permite volver a la zona inicial de la cuenta tras elegir otra", async () => {
    mockApi(NONE, "Europe/Madrid");
    renderPage();
    const select = await screen.findByLabelText(strings.settings.timezone.label);
    expect(within(select).getByText(ZONE)).toBeTruthy();
  });

  it("si la zona de la cuenta no está en la lista del navegador, la muestra igual", async () => {
    mockApi(NONE, "Zona/Inexistente");
    renderPage();

    expect(await screen.findByLabelText(strings.settings.timezone.label)).toHaveProperty(
      "value",
      "Zona/Inexistente",
    );
  });

  it("guarda la zona con PATCH /me, avisa y vuelve a pedir la cuenta, los segmentos y las preferencias", async () => {
    mockApi();
    patch.mockResolvedValueOnce(ok({ timezone: "Europe/Madrid" }));
    renderPage();
    await segmentsLoaded();
    const zone = screen.getByLabelText(strings.settings.timezone.label);

    fireEvent.change(zone, { target: { value: "Europe/Madrid" } });
    fireEvent.click(saveIn(timezoneForm()));

    await waitFor(() => {
      expect(within(timezoneForm()).getByRole("status").textContent).toBe(
        strings.settings.timezone.saved,
      );
    });
    expect(patch).toHaveBeenCalledWith("/me", { body: { timezone: "Europe/Madrid" } });
    // La zona cambia las fechas de toda la app: no solo /me, también lo que se pidió con la zona vieja.
    expect(calls("/me")).toBe(2);
    expect(calls("/settings")).toBe(2);
    expect(calls("/segments")).toBe(2);

    fireEvent.change(zone, { target: { value: "Europe/Paris" } });
    expect(within(timezoneForm()).getByRole("status").textContent).toBe("");
  });

  it.each([1, 6, 20])("guarda %i semanas aunque no haya horario de revisión", async (weeks) => {
    mockApi();
    const body = { ...NONE, review_history_weeks: weeks };
    put.mockResolvedValueOnce(ok(body));
    renderPage();
    const history = await screen.findByLabelText(strings.settings.preferences.history);
    expect(history).toHaveProperty("value", "6");
    fireEvent.change(history, { target: { value: String(weeks) } });
    fireEvent.click(saveIn(preferencesForm()));
    await waitFor(() => {
      expect(put).toHaveBeenCalledWith("/settings", { body });
    });
  });

  it.each(["", "0", "21", "2.5"])(
    "rechaza un historial inválido (%s) sin guardar",
    async (value) => {
      mockApi({ ...NONE, review_history_weeks: 12 });
      renderPage();
      const history = await screen.findByLabelText(strings.settings.preferences.history);
      expect(history).toHaveProperty("value", "12");
      fireEvent.change(history, { target: { value } });
      expect(history.getAttribute("aria-invalid")).toBe("true");
      expect(screen.getByText(strings.settings.preferences.historyError)).toBeTruthy();
      fireEvent.submit(preferencesForm());
      expect(put).not.toHaveBeenCalled();
    },
  );

  it("si se guarda la zona y falla el resto, avisa y reintenta solo las preferencias", async () => {
    mockApi();
    patch.mockImplementationOnce(() => {
      mockApi(NONE, "Europe/Madrid");
      return Promise.resolve(ok({ timezone: "Europe/Madrid" })) as never;
    });
    put
      .mockResolvedValueOnce(planExceeds())
      .mockResolvedValueOnce(ok({ ...NONE, max_secondaries: 1 }));
    renderPage();
    await segmentsLoaded();
    fireEvent.change(screen.getByLabelText(strings.settings.timezone.label), {
      target: { value: "Europe/Madrid" },
    });
    const max = screen.getByLabelText(strings.settings.preferences.maxSecondaries);
    fireEvent.change(max, { target: { value: "1" } });
    fireEvent.click(saveIn(preferencesForm()));
    await screen.findByText(strings.settings.preferences.partial);
    expect(max).toHaveProperty("value", "1");
    fireEvent.click(saveIn(preferencesForm()));
    await screen.findByText(strings.settings.preferences.saved);
    expect(patch).toHaveBeenCalledTimes(1);
    expect(put).toHaveBeenCalledTimes(2);
  });

  it("muestra el máximo de secundarias guardado y lo manda con las demás preferencias", async () => {
    mockApi({ ...NONE, max_secondaries: 3 });
    put.mockResolvedValueOnce(ok({ ...NONE, max_secondaries: 4 }));
    renderPage();
    await segmentsLoaded();
    const max = screen.getByLabelText(strings.settings.preferences.maxSecondaries);
    expect(max).toHaveProperty("value", "3");

    fireEvent.change(max, { target: { value: "4" } });
    fireEvent.click(saveIn(preferencesForm()));

    await waitFor(() => {
      expect(put).toHaveBeenCalledWith("/settings", {
        body: {
          default_segment_id: null,
          weekly_review: null,
          monthly_review: null,
          notebooklm_url: null,
          max_secondaries: 4,
          review_history_weeks: 6,
        },
      });
    });
  });

  const HTTPS = strings.settings.preferences.notebooklmUrlHttps;
  const LONG = (length: number) => "https://example.test/".padEnd(length, "a");
  const notebooklm = () => screen.getByLabelText(strings.settings.preferences.notebooklmUrl);

  it.each([
    ["http", "http://notebooklm.google.com/a", HTTPS],
    ["sin host", "https:///a", HTTPS],
    ["texto", "mi cuaderno", HTTPS],
    ["% suelto", "https://example.test/100%", strings.readings.urlPercent],
    ["2049 caracteres", LONG(2049), strings.readings.urlTooLong],
  ])("no manda un enlace de NotebookLM inválido (%s)", async (_caso, value, message) => {
    mockApi();
    renderPage();
    await segmentsLoaded();
    fireEvent.change(screen.getByLabelText(strings.settings.timezone.label), {
      target: { value: "Europe/Madrid" },
    });
    fireEvent.change(notebooklm(), { target: { value } });

    fireEvent.click(saveIn(preferencesForm()));

    expect(errorOf(notebooklm())).toBe(message);
    expect(notebooklm().getAttribute("aria-invalid")).toBe("true");
    expect(document.activeElement).toBe(notebooklm());
    expect(patch).not.toHaveBeenCalled();
    expect(put).not.toHaveBeenCalled();
  });

  it.each([
    ["vacío", "", null],
    ["https con espacios", `  ${NOTEBOOK}  `, NOTEBOOK],
    ["2048 caracteres", LONG(2048), LONG(2048)],
  ])("acepta el enlace de NotebookLM (%s)", async (_caso, value, sent) => {
    mockApi({ ...NONE, notebooklm_url: "https://example.test/viejo" });
    put.mockResolvedValueOnce(ok(NONE));
    renderPage();
    await segmentsLoaded();

    fireEvent.change(notebooklm(), { target: { value } });
    fireEvent.click(saveIn(preferencesForm()));

    await waitFor(() => {
      expect(put).toHaveBeenCalledWith("/settings", {
        body: { ...NONE, notebooklm_url: sent },
      });
    });
  });

  it("el error del enlace aparece al salir del campo y se borra al corregirlo", async () => {
    mockApi();
    renderPage();
    await segmentsLoaded();

    fireEvent.change(notebooklm(), { target: { value: "h" } });
    expect(errorOf(notebooklm())).toBe("");
    expect(notebooklm().getAttribute("aria-invalid")).toBe("false");

    fireEvent.blur(notebooklm());
    expect(errorOf(notebooklm())).toBe(HTTPS);
    expect(screen.getByText(HTTPS).getAttribute("aria-live")).toBe("polite");
    // Sin esto el error corre el botón en pleno clic y el envío se pierde.
    expect(fireEvent.mouseDown(saveIn(preferencesForm()))).toBe(false);

    fireEvent.change(notebooklm(), { target: { value: NOTEBOOK } });
    expect(errorOf(notebooklm())).toBe("");
    expect(notebooklm().getAttribute("aria-invalid")).toBe("false");
    // Con el enlace válido no se retiene el foco: el botón lo toma y lo recupera al cerrar el diálogo de error.
    expect(fireEvent.mouseDown(saveIn(preferencesForm()))).toBe(true);
  });

  it.each(["", "-1", "26", "2.5"])("no manda un máximo inválido (%s)", async (value) => {
    mockApi();
    renderPage();
    await segmentsLoaded();

    fireEvent.change(screen.getByLabelText(strings.settings.preferences.maxSecondaries), {
      target: { value },
    });
    expect(screen.getByText(strings.settings.preferences.maxError)).toBeTruthy();
    // submit directo: el navegador no bloquea por el required, así que la guarda es la de la página.
    fireEvent.submit(preferencesForm());

    expect(put).not.toHaveBeenCalled();
  });

  it("un máximo que el servidor rechaza se marca en su campo y el aviso lo nombra", async () => {
    mockApi();
    put.mockResolvedValueOnce(
      fail(422, [{ field: "max_secondaries", message: "El máximo va de 0 a 25." }]),
    );
    renderPage();
    await segmentsLoaded();

    fireEvent.click(saveIn(preferencesForm()));

    const max = screen.getByLabelText(strings.settings.preferences.maxSecondaries);
    await waitFor(() => {
      expect(errorOf(max)).toBe("El máximo va de 0 a 25.");
    });
    expect(max.getAttribute("aria-invalid")).toBe("true");
    expect(document.activeElement).toBe(max);
    expect(within(preferencesForm()).getByRole("alert").textContent).toBe(
      strings.settings.errors.invalid(strings.settings.preferences.maxSecondaries),
    );
  });

  it("si el plan de hoy o de mañana tiene más secundarias, el máximo avisa que hay que ajustarlo primero", async () => {
    mockApi();
    put.mockResolvedValueOnce(planExceeds());
    renderPage();
    await segmentsLoaded();

    fireEvent.click(saveIn(preferencesForm()));

    const max = screen.getByLabelText(strings.settings.preferences.maxSecondaries);
    await waitFor(() => {
      expect(errorOf(max)).toBe(strings.settings.errors.planExceedsMaxSecondaries);
    });
    expect(max.getAttribute("aria-invalid")).toBe("true");
    expect(within(preferencesForm()).getByRole("alert").textContent).toBe(
      strings.settings.errors.invalid(strings.settings.preferences.maxSecondaries),
    );
  });

  it("guarda las preferencias con todas sus claves y pasa el domingo como 0", async () => {
    mockApi();
    put.mockResolvedValueOnce(ok(NONE));
    renderPage();
    await segmentsLoaded();

    fireEvent.change(screen.getByLabelText(strings.settings.preferences.defaultSegment), {
      target: { value: SEGMENT.id },
    });
    fireEvent.change(weekly().getByLabelText(strings.settings.preferences.weekday), {
      target: { value: "0" },
    });
    fireEvent.change(weekly().getByLabelText(strings.settings.preferences.time), {
      target: { value: "19:00" },
    });
    fireEvent.change(screen.getByLabelText(strings.settings.preferences.notebooklmUrl), {
      target: { value: NOTEBOOK },
    });
    fireEvent.click(saveIn(preferencesForm()));

    await waitFor(() => {
      expect(put).toHaveBeenCalledWith("/settings", {
        body: {
          default_segment_id: SEGMENT.id,
          weekly_review: { weekday: 0, time: "19:00" },
          monthly_review: null,
          notebooklm_url: NOTEBOOK,
          max_secondaries: 5,
          review_history_weeks: 6,
        },
      });
    });
    await waitFor(() => {
      expect(within(preferencesForm()).getByRole("status").textContent).toBe(
        strings.settings.preferences.saved,
      );
    });

    fireEvent.change(weekly().getByLabelText(strings.settings.preferences.time), {
      target: { value: "20:00" },
    });
    expect(within(preferencesForm()).getByRole("status").textContent).toBe("");
  });

  it("al guardar las preferencias quita las revisiones en caché: el día de la revisión mueve las semanas", async () => {
    mockApi();
    put.mockResolvedValueOnce(ok(NONE));
    const queryClient = renderPage();
    await segmentsLoaded();
    queryClient.setQueryData(WEEKLY_REVIEWS_KEY, { reviews: [] });

    fireEvent.change(weekly().getByLabelText(strings.settings.preferences.weekday), {
      target: { value: "3" },
    });
    fireEvent.change(weekly().getByLabelText(strings.settings.preferences.time), {
      target: { value: "10:00" },
    });
    fireEvent.click(saveIn(preferencesForm()));

    await waitFor(() => {
      expect(within(preferencesForm()).getByRole("status").textContent).toBe(
        strings.settings.preferences.saved,
      );
    });
    expect(queryClient.getQueryData(WEEKLY_REVIEWS_KEY)).toBeUndefined();
  });

  it("sin segmento, sin revisión y sin enlace manda null en esas tres claves", async () => {
    mockApi({
      default_segment_id: SEGMENT.id,
      weekly_review: { weekday: 5, time: "07:00" },
      monthly_review: null,
      notebooklm_url: NOTEBOOK,
      max_secondaries: 5,
      review_history_weeks: 6,
    });
    put.mockResolvedValueOnce(ok(NONE));
    renderPage();
    await segmentsLoaded();

    fireEvent.change(screen.getByLabelText(strings.settings.preferences.defaultSegment), {
      target: { value: "" },
    });
    // Revisión sin definir: día y hora van juntos, así que se borran los dos.
    fireEvent.change(weekly().getByLabelText(strings.settings.preferences.weekday), {
      target: { value: "" },
    });
    fireEvent.change(weekly().getByLabelText(strings.settings.preferences.time), {
      target: { value: "" },
    });
    fireEvent.change(screen.getByLabelText(strings.settings.preferences.notebooklmUrl), {
      target: { value: "" },
    });
    fireEvent.click(saveIn(preferencesForm()));

    await waitFor(() => {
      expect(put).toHaveBeenCalledWith("/settings", {
        body: {
          default_segment_id: null,
          weekly_review: null,
          monthly_review: null,
          notebooklm_url: null,
          max_secondaries: 5,
          review_history_weeks: 6,
        },
      });
    });
  });

  it("con día elegido, la hora es obligatoria: Guardar espera y el campo lo dice", async () => {
    mockApi();
    renderPage();
    await segmentsLoaded();
    const time = weekly().getByLabelText(strings.settings.preferences.time);
    const save = saveIn(preferencesForm());

    expect(time).toHaveProperty("required", false);
    fireEvent.change(weekly().getByLabelText(strings.settings.preferences.weekday), {
      target: { value: "2" },
    });
    expect(time).toHaveProperty("required", true);
    expect(save).toHaveProperty("disabled", true);
    expect(errorOf(time)).toBe(strings.settings.preferences.hourRequired);
    expect(time.getAttribute("aria-invalid")).toBe("true");
    expect(errorOf(save)).toBe(strings.settings.preferences.incomplete);

    fireEvent.change(time, { target: { value: "10:00" } });
    expect(save).toHaveProperty("disabled", false);
    expect(errorOf(time)).toBe("");
    expect(errorOf(save)).toBe("");
  });

  it("con hora y sin día, Guardar espera el día: no manda la revisión en silencio", async () => {
    mockApi();
    renderPage();
    await segmentsLoaded();
    const weekday = weekly().getByLabelText(strings.settings.preferences.weekday);
    const save = saveIn(preferencesForm());

    fireEvent.change(weekly().getByLabelText(strings.settings.preferences.time), {
      target: { value: "10:00" },
    });

    expect(save).toHaveProperty("disabled", true);
    expect(errorOf(weekday)).toBe(strings.settings.preferences.dayRequired);
    expect(weekday.getAttribute("aria-invalid")).toBe("true");
    expect(errorOf(save)).toBe(strings.settings.preferences.incomplete);
    // Un envío igual (Enter en un campo) no llega a la API.
    fireEvent.submit(preferencesForm());
    expect(put).not.toHaveBeenCalled();
  });

  it("con 422 enfoca el primer campo inválido y el aviso lo nombra", async () => {
    mockApi({
      default_segment_id: null,
      weekly_review: { weekday: 1, time: "08:30" },
      monthly_review: null,
      notebooklm_url: null,
      max_secondaries: 5,
      review_history_weeks: 6,
    });
    put.mockResolvedValueOnce(
      fail(422, [
        { field: "weekly_review.time", message: "La hora tiene que ser HH:MM." },
        { field: "notebooklm_url", message: "El enlace tiene que ser una URL https." },
      ]),
    );
    renderPage();
    await segmentsLoaded();
    fireEvent.change(screen.getByLabelText(strings.settings.preferences.notebooklmUrl), {
      target: { value: "https://notebooklm.example.test/cuaderno" },
    });
    fireEvent.click(saveIn(preferencesForm()));

    const time = weekly().getByLabelText(strings.settings.preferences.time);
    const url = screen.getByLabelText(strings.settings.preferences.notebooklmUrl);
    await waitFor(() => {
      expect(errorOf(time)).toBe("La hora tiene que ser HH:MM.");
    });
    expect(time.getAttribute("aria-invalid")).toBe("true");
    expect(errorOf(url)).toBe("El enlace tiene que ser una URL https.");
    expect(url.getAttribute("aria-invalid")).toBe("true");
    const weekday = weekly().getByLabelText(strings.settings.preferences.weekday);
    expect(weekday.getAttribute("aria-invalid")).toBe("false");
    expect(errorOf(weekday)).toBe("");
    expect(document.activeElement).toBe(time);
    expect(within(preferencesForm()).getByRole("alert").textContent).toBe(
      strings.settings.errors.invalid(
        `${strings.settings.preferences.time}, ${strings.settings.preferences.notebooklmUrl}`,
      ),
    );
  });

  it("si el segmento por defecto ya no existe (404), lo marca, enfoca el select y el aviso lo nombra", async () => {
    mockApi({
      default_segment_id: SEGMENT.id,
      weekly_review: null,
      monthly_review: null,
      notebooklm_url: null,
      max_secondaries: 5,
      review_history_weeks: 6,
    });
    put.mockResolvedValueOnce(segmentGone());
    renderPage();
    await segmentsLoaded();

    fireEvent.click(saveIn(preferencesForm()));

    const segment = screen.getByLabelText(strings.settings.preferences.defaultSegment);
    await waitFor(() => {
      expect(errorOf(segment)).toBe(strings.settings.errors.segmentGone);
    });
    expect(segment.getAttribute("aria-invalid")).toBe("true");
    expect(document.activeElement).toBe(segment);
    expect(within(preferencesForm()).getByRole("alert").textContent).toBe(
      strings.settings.errors.invalid(strings.settings.preferences.defaultSegment),
    );
  });

  it("si se borra el segmento por defecto, el formulario lo suelta y guarda sin él", async () => {
    mockApi({
      default_segment_id: SEGMENT.id,
      weekly_review: null,
      monthly_review: null,
      notebooklm_url: null,
      max_secondaries: 5,
      review_history_weeks: 6,
    });
    del.mockImplementationOnce(() => {
      // El servidor deja el segmento por defecto en null al borrarlo (ON DELETE SET NULL).
      mockApi(NONE, ZONE, []);
      return Promise.resolve({ response: new Response(null, { status: 204 }) }) as never;
    });
    put.mockResolvedValueOnce(ok(NONE));
    renderPage();
    await segmentsLoaded();

    fireEvent.click(
      screen.getByRole("button", { name: strings.settings.segments.deleteLabel(SEGMENT.name) }),
    );
    fireEvent.click(screen.getByRole("button", { name: strings.settings.segments.confirmDelete }));

    // Tras el borrado el select queda en "" (sin el segmento): Guardar manda null, no el id borrado.
    await waitFor(() => {
      expect(screen.getByLabelText(strings.settings.preferences.defaultSegment)).toHaveProperty(
        "value",
        "",
      );
    });
    fireEvent.click(saveIn(preferencesForm()));
    await waitFor(() => {
      expect(put).toHaveBeenCalledWith("/settings", {
        body: {
          default_segment_id: null,
          weekly_review: null,
          monthly_review: null,
          notebooklm_url: null,
          max_secondaries: 5,
          review_history_weeks: 6,
        },
      });
    });
  });

  it("con 422 de zona horaria enfoca el select y el aviso nombra el campo", async () => {
    mockApi();
    patch.mockResolvedValueOnce(fail(422, [{ field: "timezone", message: "Zona no válida." }]));
    renderPage();
    const zone = await screen.findByLabelText(strings.settings.timezone.label);

    fireEvent.change(zone, { target: { value: "Europe/Madrid" } });
    fireEvent.click(saveIn(timezoneForm()));

    await waitFor(() => {
      expect(errorOf(zone)).toBe("Zona no válida.");
    });
    expect(zone.getAttribute("aria-invalid")).toBe("true");
    expect(document.activeElement).toBe(zone);
    expect(within(timezoneForm()).getByRole("alert").textContent).toBe(
      strings.settings.errors.invalid(strings.settings.timezone.label),
    );
  });

  it("ofrece la revisión mensual entre la semanal y NotebookLM, con las opciones agrupadas", async () => {
    mockApi();
    renderPage();
    await segmentsLoaded();

    const weeklyGroup = screen.getByRole("group", {
      name: strings.settings.preferences.weeklyReview,
    });
    const monthlyGroup = screen.getByRole("group", {
      name: strings.settings.preferences.monthlyReview,
    });
    const notebook = screen.getByLabelText(strings.settings.preferences.notebooklmUrl);
    expect(weeklyGroup.compareDocumentPosition(monthlyGroup)).toBe(
      Node.DOCUMENT_POSITION_FOLLOWING,
    );
    expect(monthlyGroup.compareDocumentPosition(notebook)).toBe(Node.DOCUMENT_POSITION_FOLLOWING);
    expect(within(monthlyGroup).getByText(strings.settings.preferences.monthlyHelp)).toBeTruthy();

    const day = monthly().getByLabelText(strings.settings.preferences.monthlyDayLabel);
    expect(day).toHaveProperty("value", "");
    expect(monthly().getByLabelText(strings.settings.preferences.time)).toHaveProperty("value", "");
    const names = (element: Element) =>
      [...element.querySelectorAll("option")].map((option) => option.textContent);
    expect(day.querySelector(":scope > option")?.textContent).toBe(
      strings.settings.preferences.noMonthlyReview,
    );
    const groups = [...day.querySelectorAll("optgroup")];
    expect(groups.map((group) => group.label)).toEqual([
      strings.settings.preferences.monthlyDayGroup,
      strings.settings.preferences.monthEndGroup,
    ]);
    expect(groups.map(names)).toEqual([
      Array.from({ length: 28 }, (_, i) => `Día ${String(i + 1)}`),
      [
        "Último día del mes",
        "Último lunes",
        "Último martes",
        "Último miércoles",
        "Último jueves",
        "Último viernes",
        "Último sábado",
        "Último domingo",
      ],
    ]);
  });

  it.each([
    ["day:1", "09:00", { kind: "day", day: 1, time: "09:00" }],
    ["day:28", "23:59", { kind: "day", day: 28, time: "23:59" }],
    ["last_weekday:6", "10:00", { kind: "last_weekday", weekday: 6, time: "10:00" }],
    ["last_weekday:0", "10:00", { kind: "last_weekday", weekday: 0, time: "10:00" }],
    ["last_day", "18:30", { kind: "last_day", time: "18:30" }],
  ])("guarda la revisión mensual %s a las %s con su cuerpo", async (value, at, expected) => {
    mockApi({ ...NONE, weekly_review: { weekday: 1, time: "08:30" } });
    put.mockResolvedValueOnce(ok(NONE));
    renderPage();
    await segmentsLoaded();

    fireEvent.change(monthly().getByLabelText(strings.settings.preferences.monthlyDayLabel), {
      target: { value },
    });
    fireEvent.change(monthly().getByLabelText(strings.settings.preferences.time), {
      target: { value: at },
    });
    fireEvent.click(saveIn(preferencesForm()));

    // La semanal viaja intacta y la mensual con exactamente los campos de su tipo.
    await waitFor(() => {
      expect(put).toHaveBeenCalledWith("/settings", {
        body: {
          default_segment_id: null,
          weekly_review: { weekday: 1, time: "08:30" },
          monthly_review: expected,
          notebooklm_url: null,
          max_secondaries: 5,
          review_history_weeks: 6,
        },
      });
    });
  });

  it.each([
    [{ kind: "day", day: 15, time: "09:05" }, "day:15", "09:05"],
    [{ kind: "last_weekday", weekday: 6, time: "10:00" }, "last_weekday:6", "10:00"],
    [{ kind: "last_weekday", weekday: 0, time: "10:00" }, "last_weekday:0", "10:00"],
    [{ kind: "last_day", time: "23:59" }, "last_day", "23:59"],
  ] as const)(
    "al recargar con la revisión mensual guardada %j la muestra",
    async (saved, value, at) => {
      mockApi({ ...NONE, monthly_review: saved });
      renderPage();
      await segmentsLoaded();

      const day = monthly().getByLabelText(strings.settings.preferences.monthlyDayLabel);
      expect(day).toHaveProperty("value", value);
      expect(monthly().getByLabelText(strings.settings.preferences.time)).toHaveProperty(
        "value",
        at,
      );
      // La semanal sigue sin definir.
      expect(weekly().getByLabelText(strings.settings.preferences.weekday)).toHaveProperty(
        "value",
        "",
      );
    },
  );

  it("con 'Sin definir' manda null en la revisión mensual y deja la semanal como estaba", async () => {
    mockApi({
      ...NONE,
      weekly_review: { weekday: 2, time: "07:00" },
      monthly_review: { kind: "last_day", time: "23:59" },
    });
    put.mockResolvedValueOnce(ok(NONE));
    renderPage();
    await segmentsLoaded();

    fireEvent.change(monthly().getByLabelText(strings.settings.preferences.monthlyDayLabel), {
      target: { value: "" },
    });
    fireEvent.change(monthly().getByLabelText(strings.settings.preferences.time), {
      target: { value: "" },
    });
    fireEvent.click(saveIn(preferencesForm()));

    await waitFor(() => {
      expect(put).toHaveBeenCalledWith("/settings", {
        body: {
          default_segment_id: null,
          weekly_review: { weekday: 2, time: "07:00" },
          monthly_review: null,
          notebooklm_url: null,
          max_secondaries: 5,
          review_history_weeks: 6,
        },
      });
    });
  });

  it("con día mensual elegido, la hora es obligatoria: Guardar espera y el campo lo dice", async () => {
    mockApi();
    renderPage();
    await segmentsLoaded();
    const time = monthly().getByLabelText(strings.settings.preferences.time);
    const save = saveIn(preferencesForm());

    expect(time).toHaveProperty("required", false);
    fireEvent.change(monthly().getByLabelText(strings.settings.preferences.monthlyDayLabel), {
      target: { value: "last_weekday:6" },
    });
    expect(time).toHaveProperty("required", true);
    expect(save).toHaveProperty("disabled", true);
    expect(errorOf(time)).toBe(strings.settings.preferences.monthlyHourRequired);
    expect(time.getAttribute("aria-invalid")).toBe("true");
    expect(errorOf(save)).toBe(strings.settings.preferences.incomplete);
    // La semanal no se marca: el error es solo de la mensual.
    expect(
      weekly().getByLabelText(strings.settings.preferences.time).getAttribute("aria-invalid"),
    ).toBe("false");

    fireEvent.change(time, { target: { value: "10:00" } });
    expect(save).toHaveProperty("disabled", false);
    expect(errorOf(time)).toBe("");
    expect(errorOf(save)).toBe("");
  });

  it("con hora mensual y sin día, Guardar espera el día: no manda la revisión en silencio", async () => {
    mockApi();
    renderPage();
    await segmentsLoaded();
    const day = monthly().getByLabelText(strings.settings.preferences.monthlyDayLabel);
    const save = saveIn(preferencesForm());

    fireEvent.change(monthly().getByLabelText(strings.settings.preferences.time), {
      target: { value: "10:00" },
    });

    expect(save).toHaveProperty("disabled", true);
    expect(errorOf(day)).toBe(strings.settings.preferences.monthlyDayRequired);
    expect(day.getAttribute("aria-invalid")).toBe("true");
    expect(errorOf(save)).toBe(strings.settings.preferences.incomplete);
    fireEvent.submit(preferencesForm());
    expect(put).not.toHaveBeenCalled();
  });

  it("con 422 en la revisión mensual marca el día y la hora, enfoca el primero y el aviso la nombra", async () => {
    mockApi({ ...NONE, monthly_review: { kind: "day", day: 15, time: "09:00" } });
    put.mockResolvedValueOnce(
      fail(422, [
        { field: "monthly_review.day", message: "El día del mes tiene que ser de 1 a 28." },
        { field: "monthly_review.time", message: "La hora tiene que ser HH:MM." },
        { field: "monthly_review", message: "Mandá solo los campos del tipo." },
      ]),
    );
    renderPage();
    await segmentsLoaded();
    fireEvent.click(saveIn(preferencesForm()));

    const day = monthly().getByLabelText(strings.settings.preferences.monthlyDayLabel);
    const time = monthly().getByLabelText(strings.settings.preferences.time);
    await waitFor(() => {
      expect(errorOf(day)).toBe("El día del mes tiene que ser de 1 a 28.");
    });
    expect(day.getAttribute("aria-invalid")).toBe("true");
    expect(errorOf(time)).toBe("La hora tiene que ser HH:MM.");
    expect(time.getAttribute("aria-invalid")).toBe("true");
    expect(screen.getByText("Mandá solo los campos del tipo.")).toBeTruthy();
    expect(document.activeElement).toBe(day);
    expect(within(preferencesForm()).getByRole("alert").textContent).toBe(
      strings.settings.errors.invalid(strings.settings.preferences.monthlyReview),
    );
    // La semanal no se marca.
    expect(
      weekly().getByLabelText(strings.settings.preferences.weekday).getAttribute("aria-invalid"),
    ).toBe("false");
  });

  it.each(["monthly_review.kind", "monthly_review.weekday"])(
    "un 422 en %s cae en el select del día mensual",
    async (field) => {
      mockApi({ ...NONE, monthly_review: { kind: "last_day", time: "09:00" } });
      put.mockResolvedValueOnce(fail(422, [{ field, message: "Revisá este campo." }]));
      renderPage();
      await segmentsLoaded();
      fireEvent.click(saveIn(preferencesForm()));

      const day = monthly().getByLabelText(strings.settings.preferences.monthlyDayLabel);
      await waitFor(() => {
        expect(errorOf(day)).toBe("Revisá este campo.");
      });
      expect(day.getAttribute("aria-invalid")).toBe("true");
    },
  );

  it("al cambiar la zona y solo la revisión mensual, guarda la zona y después las preferencias", async () => {
    mockApi();
    patch.mockResolvedValueOnce(ok({ timezone: "Europe/Madrid" }));
    put.mockResolvedValueOnce(ok(NONE));
    renderPage();
    await segmentsLoaded();

    fireEvent.change(screen.getByLabelText(strings.settings.timezone.label), {
      target: { value: "Europe/Madrid" },
    });
    fireEvent.change(monthly().getByLabelText(strings.settings.preferences.monthlyDayLabel), {
      target: { value: "day:10" },
    });
    fireEvent.change(monthly().getByLabelText(strings.settings.preferences.time), {
      target: { value: "09:00" },
    });
    fireEvent.click(saveIn(preferencesForm()));

    await waitFor(() => {
      expect(put).toHaveBeenCalledWith("/settings", {
        body: expect.objectContaining({
          monthly_review: { kind: "day", day: 10, time: "09:00" },
        }) as unknown,
      });
    });
    expect(patch).toHaveBeenCalledWith("/me", { body: { timezone: "Europe/Madrid" } });
  });

  it("al cambiar solo la zona con una revisión mensual guardada, guarda la zona y no manda las preferencias", async () => {
    const saved = { kind: "last_weekday", weekday: 6, time: "10:00" } as const;
    mockApi({ ...NONE, monthly_review: saved });
    patch.mockResolvedValueOnce(ok({ timezone: "Europe/Madrid" }));
    renderPage();
    await segmentsLoaded();

    fireEvent.change(screen.getByLabelText(strings.settings.timezone.label), {
      target: { value: "Europe/Madrid" },
    });
    fireEvent.click(saveIn(preferencesForm()));

    await waitFor(() => {
      expect(within(preferencesForm()).getByRole("status").textContent).toBe(
        strings.settings.timezone.saved,
      );
    });
    expect(patch).toHaveBeenCalledWith("/me", { body: { timezone: "Europe/Madrid" } });
    // Las preferencias no cambiaron: el PUT no sale y la mensual sigue como estaba.
    expect(put).not.toHaveBeenCalled();
    expect(monthly().getByLabelText(strings.settings.preferences.monthlyDayLabel)).toHaveProperty(
      "value",
      "last_weekday:6",
    );
    expect(monthly().getByLabelText(strings.settings.preferences.time)).toHaveProperty(
      "value",
      "10:00",
    );
  });

  describe("cuando guardar falla", () => {
    async function saveWith(failure: unknown) {
      mockApi();
      put.mockImplementationOnce(() =>
        failure instanceof Error ? Promise.reject(failure) : Promise.resolve(failure as never),
      );
      renderPage();
      await segmentsLoaded();
      fireEvent.change(screen.getByLabelText(strings.settings.preferences.maxSecondaries), {
        target: { value: "3" },
      });
      fireEvent.click(saveIn(preferencesForm()));
      return screen.findByRole("alertdialog");
    }

    it.each([
      ["un 5xx", serverError(), strings.errors.server],
      ["la red caída", new TypeError("Failed to fetch"), strings.errors.network],
      ["un error desconocido", new RangeError("inesperado"), strings.errors.unknown],
    ])(
      "con %s abre el diálogo con Reintentar y no repite el aviso en el formulario",
      async (_, failure, message) => {
        const dialog = await saveWith(failure);

        expect(within(dialog).getByRole("heading").textContent).toBe(
          strings.settings.errors.saveTitle,
        );
        expect(dialog.textContent).toContain(message);
        expect(within(dialog).getByRole("button", { name: strings.errors.retry })).toBeTruthy();
        expect(within(preferencesForm()).getByRole("alert").textContent).toBe("");
      },
    );

    it("Reintentar cierra el diálogo y vuelve a mandar lo mismo", async () => {
      const dialog = await saveWith(serverError());
      put.mockResolvedValueOnce(ok({ ...NONE, max_secondaries: 3 }));

      fireEvent.click(within(dialog).getByRole("button", { name: strings.errors.retry }));

      await screen.findByText(strings.settings.preferences.saved);
      expect(screen.queryByRole("alertdialog")).toBeNull();
      expect(put).toHaveBeenCalledTimes(2);
      expect(put.mock.calls[1]).toEqual(put.mock.calls[0]);
    });

    it("si la persona se va de la pantalla mientras guarda, un 5xx igual abre el diálogo", async () => {
      mockApi();
      let finish: (response: never) => void = () => undefined;
      put.mockReturnValueOnce(
        new Promise<never>((resolve) => {
          finish = resolve;
        }),
      );
      const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false } } });
      // El provider vive arriba del outlet del router: sigue montado cuando la pantalla se desmonta.
      const tree = (page: ReactNode) => (
        <QueryClientProvider client={queryClient}>
          <ErrorDialogProvider>{page}</ErrorDialogProvider>
        </QueryClientProvider>
      );
      const view = render(tree(<SettingsPage />));
      await segmentsLoaded();
      fireEvent.click(saveIn(preferencesForm()));
      await within(preferencesForm()).findByRole("button", { name: strings.inbox.saving });

      view.rerender(tree(null));
      expect(screen.queryByRole("alertdialog")).toBeNull();
      finish(serverError());

      const dialog = await screen.findByRole("alertdialog");
      expect(dialog.textContent).toContain(strings.errors.server);
    });

    it("con la zona guardada y un 5xx en las preferencias avisa lo parcial y Reintentar manda solo las preferencias", async () => {
      mockApi();
      patch.mockImplementationOnce(() => {
        mockApi(NONE, "Europe/Madrid");
        return Promise.resolve(ok({ timezone: "Europe/Madrid" })) as never;
      });
      put
        .mockResolvedValueOnce(serverError())
        .mockResolvedValueOnce(ok({ ...NONE, max_secondaries: 1 }));
      renderPage();
      await segmentsLoaded();
      fireEvent.change(screen.getByLabelText(strings.settings.timezone.label), {
        target: { value: "Europe/Madrid" },
      });
      fireEvent.change(screen.getByLabelText(strings.settings.preferences.maxSecondaries), {
        target: { value: "1" },
      });
      fireEvent.click(saveIn(preferencesForm()));

      const dialog = await screen.findByRole("alertdialog");
      // El resumen del formulario dice que la zona sí se guardó, aunque el diálogo ya cuente el 5xx.
      expect(within(preferencesForm()).getByRole("alert").textContent).toBe(
        strings.settings.preferences.partial,
      );
      fireEvent.click(within(dialog).getByRole("button", { name: strings.errors.retry }));

      await screen.findByText(strings.settings.preferences.saved);
      expect(patch).toHaveBeenCalledTimes(1);
      expect(put).toHaveBeenCalledTimes(2);
      expect(put.mock.calls[1]).toEqual(put.mock.calls[0]);
    });

    it.each([
      [429, strings.errors.rateLimited],
      [401, strings.session.expired],
    ])("un %i se avisa en amarillo: sin diálogo ni resumen rojo", async (status, message) => {
      mockApi();
      put.mockResolvedValueOnce({ error: undefined, response: new Response(null, { status }) });
      renderPage();
      await segmentsLoaded();

      fireEvent.click(saveIn(preferencesForm()));

      const notice = await within(preferencesForm()).findByText(message);
      expect(notice.closest(".notice")).not.toBeNull();
      expect(screen.queryByRole("alertdialog")).toBeNull();
      expect(preferencesForm().querySelector("p.settings-error:not(:empty)")).toBeNull();
    });

    it("Cerrar deja el formulario con lo que había escrito y sin aviso", async () => {
      const dialog = await saveWith(serverError());

      fireEvent.click(within(dialog).getByRole("button", { name: strings.errors.close }));

      expect(screen.queryByRole("alertdialog")).toBeNull();
      expect(screen.getByLabelText(strings.settings.preferences.maxSecondaries)).toHaveProperty(
        "value",
        "3",
      );
      expect(within(preferencesForm()).getByRole("alert").textContent).toBe("");
      expect(put).toHaveBeenCalledTimes(1);
    });

    it("con un 422 no abre el diálogo: el error queda junto al campo y en el resumen", async () => {
      mockApi();
      put.mockResolvedValueOnce(
        fail(422, [{ field: "max_secondaries", message: "El máximo va de 0 a 25." }]),
      );
      renderPage();
      await segmentsLoaded();

      fireEvent.click(saveIn(preferencesForm()));

      await waitFor(() => {
        expect(within(preferencesForm()).getByRole("alert").textContent).not.toBe("");
      });
      expect(screen.queryByRole("alertdialog")).toBeNull();
    });
  });

  it("mientras guarda bloquea solo el formulario y no deja mandar dos veces", async () => {
    mockApi();
    put.mockReturnValueOnce(new Promise<never>(() => undefined));
    renderPage();
    await segmentsLoaded();

    fireEvent.click(saveIn(preferencesForm()));
    const saving = await within(preferencesForm()).findByRole("button", {
      name: strings.inbox.saving,
    });

    const inputs = preferencesForm().querySelector("fieldset.settings-inputs");
    expect(inputs?.getAttribute("aria-busy")).toBe("true");
    expect(inputs).toHaveProperty("disabled", true);
    // Ninguna región en vivo queda bajo un aria-busy: no se anunciarían.
    for (const live of document.querySelectorAll("[role='status'], [role='alert']")) {
      expect(live.closest("[aria-busy='true']")).toBeNull();
    }
    expect(saving).toHaveProperty("disabled", true);
    expect(saving.getAttribute("aria-busy")).toBe("true");
    fireEvent.submit(preferencesForm());
    expect(put).toHaveBeenCalledTimes(1);
    // El resto de la app sigue a mano: solo el formulario está bloqueado.
    expect(screen.getByRole("button", { name: strings.settings.preferences.title })).toHaveProperty(
      "disabled",
      false,
    );
  });

  it("si falla la carga cae en ErrorView, y Reintentar vuelve a pedir la configuración", async () => {
    vi.spyOn(console, "error").mockImplementation(() => undefined);
    get.mockResolvedValue({ error: undefined, response: new Response(null, { status: 500 }) });
    renderLoadFailure(<SettingsPage />);

    expect(await screen.findByRole("heading", { name: strings.errors.view.title })).toBeTruthy();

    mockApi();
    fireEvent.click(screen.getByRole("button", { name: strings.errors.retry }));

    expect(await screen.findByRole("heading", { name: strings.settings.title })).toBeTruthy();
  });

  it("si falla la lista de segmentos, la sección de Segmentos la lanza y la pantalla cae en ErrorView", async () => {
    vi.spyOn(console, "error").mockImplementation(() => undefined);
    mockApi();
    const withSegments = get.getMockImplementation();
    get.mockImplementation((path, ...rest) =>
      path === "/segments"
        ? Promise.resolve({ error: undefined, response: new Response(null, { status: 500 }) })
        : (withSegments?.(path, ...rest) ?? Promise.reject(new Error("sin mock"))),
    );
    renderLoadFailure(<SettingsPage />);

    expect(await screen.findByRole("heading", { name: strings.errors.view.title })).toBeTruthy();
  });

  it("mientras llega la configuración muestra el esqueleto", async () => {
    get.mockImplementation(() => new Promise<never>(() => undefined));
    renderPage();

    expect(await findStatusWith(strings.settings.loading)).toBeTruthy();
  });
});
