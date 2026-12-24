import { focusManager, QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import {
  createMemoryRouter,
  createRoutesFromElements,
  MemoryRouter,
  Route,
  RouterProvider,
  Routes,
} from "react-router";
import { api } from "../api/client";
import { InboxPage } from "../features/inbox/InboxPage";
import { REMINDERS_KEY, type ReminderCounts } from "../features/reminders/queries";
import { strings } from "../shared/lib/i18n";
import { ErrorDialogProvider } from "../shared/ui/ErrorDialog";
import { queryClient as appQueryClient } from "../state/queryClient";
import { setSession } from "../state/session";
import { AppShell } from "./AppShell";
import { ErrorView } from "./ErrorView";
import { appRoutes } from "./router";
import { findStatusWith, statusWith } from "../test/status";

// Se mockea el cliente y no fetch: openapi-fetch y Node no aceptan la ruta relativa de tests anteriores.
vi.mock("../api/client", () => ({ api: { GET: vi.fn(), POST: vi.fn() } }));

const get = vi.mocked(api.GET);
const post = vi.mocked(api.POST);

const routerAt = (path: string) => createMemoryRouter(appRoutes, { initialEntries: [path] });

interface ShellOptions {
  /** Respuesta de GET /reminders/counts; sin ella, todo en cero. */
  counts?: () => Promise<{ data: ReminderCounts; response: Response }>;
  client?: QueryClient;
  path?: string;
  /** Respuesta de GET /inbox-items/count; sin ella, 1. */
  inboxCount?: () => number;
}

function renderShell(
  notebooklmUrl: string | null = null,
  { counts, client, path: entry = "/", inboxCount = () => 1 }: ShellOptions = {},
) {
  get.mockImplementation((path) => {
    if (path === "/reminders/counts") {
      return counts
        ? counts()
        : Promise.resolve({ data: { overdue: 0, upcoming: 0 }, response: new Response() });
    }
    if (path === "/inbox-items/count") {
      return Promise.resolve({ data: { count: inboxCount() }, response: new Response() });
    }
    if (path === "/inbox-items") {
      const item = {
        id: "11111111-1111-4111-8111-111111111111",
        title: "Llamar al contador",
        created_at: new Date().toISOString(),
      };
      return Promise.resolve({ data: { items: [item], count: 1 }, response: new Response() });
    }
    if (path === "/segments") {
      return Promise.resolve({ data: { segments: [] }, response: new Response() });
    }
    if (path === "/settings") {
      return Promise.resolve({
        data: {
          default_segment_id: null,
          weekly_review: null,
          monthly_review: null,
          notebooklm_url: notebooklmUrl,
          max_secondaries: 5,
          review_history_weeks: 6,
        },
        response: new Response(),
      });
    }
    return Promise.resolve({ data: { items: [] }, response: new Response() });
  });

  const queryClient = client ?? new QueryClient({ defaultOptions: { queries: { retry: false } } });
  render(
    <QueryClientProvider client={queryClient}>
      <ErrorDialogProvider>
        <MemoryRouter initialEntries={[entry]}>
          <Routes>
            <Route element={<AppShell />}>
              <Route path="/" element={<InboxPage />} />
              <Route path="/hoy" element={<h1>{strings.shell.today}</h1>} />
            </Route>
          </Routes>
        </MemoryRouter>
      </ErrorDialogProvider>
    </QueryClientProvider>,
  );
}

const countsKey = [...REMINDERS_KEY, "counts"];
const newClient = () => new QueryClient({ defaultOptions: { queries: { retry: false } } });
const resolvedCounts = (overdue: number, upcoming: number) => () =>
  Promise.resolve({ data: { overdue, upcoming }, response: new Response() });

describe("AppShell", () => {
  beforeEach(() => {
    get.mockReset();
    post.mockReset();
  });

  afterEach(() => {
    vi.restoreAllMocks();
  });

  it("enlaza Inbox, con su contador, y Hoy", async () => {
    renderShell();

    const inbox = await screen.findByRole("link", { name: "Inbox 1" });
    expect(inbox.getAttribute("href")).toBe("/");
    const today = screen.getByRole("link", { name: strings.shell.today });
    expect(today.getAttribute("href")).toBe("/hoy");
  });

  it("reusa las consultas compartidas al navegar y recuperar el foco mientras están vigentes", async () => {
    const now = Date.now();
    const clock = vi.spyOn(Date, "now").mockReturnValue(now);
    const sharedPaths = ["/inbox-items", "/settings", "/contexts", "/segments"];
    const reads = (path: string) => {
      const calls: readonly (readonly [string, unknown])[] = get.mock.calls;
      return calls.filter(([requested]) => requested === path).length;
    };
    async function refocus() {
      await act(() => {
        focusManager.setFocused(false);
        focusManager.setFocused(true);
        return Promise.resolve();
      });
    }

    try {
      renderShell();
      const inbox = await screen.findByRole("link", { name: "Inbox 1" });
      const row = await screen.findByRole("button", { name: /Llamar al contador/ });
      await act(() => Promise.resolve());
      expect(sharedPaths.map(reads)).toEqual([1, 1, 0, 0]);
      // En el Inbox la cantidad sale de la lista: no hay un contador aparte.
      expect(reads("/inbox-items/count")).toBe(0);

      fireEvent.click(row);
      await waitFor(() => {
        expect(sharedPaths.map(reads)).toEqual([1, 1, 1, 1]);
      });

      fireEvent.click(screen.getByRole("link", { name: strings.shell.today }));
      await screen.findByRole("heading", { name: strings.shell.today });
      fireEvent.click(inbox);
      await screen.findByRole("button", { name: /Llamar al contador/ });
      await refocus();
      expect(sharedPaths.map(reads)).toEqual([1, 1, 1, 1]);
      expect(reads("/reminders/counts")).toBe(2);

      clock.mockReturnValue(now + 30_000);
      await refocus();
      expect(sharedPaths.map(reads)).toEqual([2, 2, 1, 1]);
      fireEvent.click(screen.getByRole("button", { name: /Llamar al contador/ }));
      await waitFor(() => {
        expect(sharedPaths.map(reads)).toEqual([2, 2, 2, 2]);
      });
    } finally {
      focusManager.setFocused(undefined);
    }
  });

  describe("contador del Inbox", () => {
    const reads = (path: string) =>
      (get.mock.calls as unknown as [string][]).filter(([requested]) => requested === path).length;

    it("fuera del Inbox pide solo la cantidad; al volver reusa la de la lista", async () => {
      renderShell(null, { path: "/hoy", inboxCount: () => 5 });

      const inbox = await screen.findByRole("link", { name: "Inbox 5" });
      expect([reads("/inbox-items"), reads("/inbox-items/count")]).toEqual([0, 1]);

      fireEvent.click(inbox);
      // Mientras llega la lista, el menú no se queda sin número.
      expect(screen.getByRole("link", { name: "Inbox 5" })).toBeTruthy();
      expect(await screen.findByRole("link", { name: "Inbox 1" })).toBeTruthy();

      fireEvent.click(screen.getByRole("link", { name: strings.shell.today }));
      await screen.findByRole("heading", { name: strings.shell.today });
      expect(screen.getByRole("link", { name: "Inbox 1" })).toBeTruthy();
      expect([reads("/inbox-items"), reads("/inbox-items/count")]).toEqual([1, 1]);
    });

    it("muestra cero y lo actualiza al capturar desde «+» fuera del Inbox", async () => {
      let pending = 0;
      post.mockImplementation(() => {
        pending += 1;
        return Promise.resolve({ data: { id: "1" }, response: new Response() });
      });
      renderShell(null, { path: "/hoy", inboxCount: () => pending });
      await screen.findByRole("link", { name: "Inbox 0" });

      fireEvent.click(screen.getByRole("button", { name: strings.shell.capture }));
      fireEvent.change(screen.getByLabelText(strings.shell.captureDialogLabel), {
        target: { value: "Comprar yerba" },
      });
      fireEvent.click(screen.getByRole("button", { name: strings.shell.captureDialogSave }));

      // Con el diálogo abierto, el resto de la pantalla queda fuera del árbol accesible.
      await waitFor(() => {
        expect(document.querySelector(".app-nav-count")?.textContent).toBe("1");
      });
      expect(reads("/inbox-items")).toBe(0);
    });
  });

  describe("badges de Recordatorios (RN-62)", () => {
    it("en el escritorio, el badge suma vencidos y próximos, es rojo si hay vencidos y el nombre desglosa; no pide la lista", async () => {
      renderShell(null, { counts: resolvedCounts(2, 3) });
      const link = await screen.findByRole("link", {
        name: "Recordatorios: 2 vencidos, 3 próximos",
      });
      const badge = link.querySelector(".app-reminders-badge");
      expect(badge?.textContent).toBe("5");
      expect(badge?.classList.contains("app-reminders-badge-overdue")).toBe(true);
      // En el escritorio la pastilla va después del texto, no en las esquinas del ícono.
      expect(link.querySelector(".app-reminders-icon")).toBeNull();
      expect(get).not.toHaveBeenCalledWith("/reminders", expect.anything());
    });

    it("en el escritorio, el tope es 99+ y el nombre dice el número exacto", async () => {
      renderShell(null, { counts: resolvedCounts(100, 100) });
      const link = await screen.findByRole("link", {
        name: "Recordatorios: 100 vencidos, 100 próximos",
      });
      expect(link.querySelector(".app-reminders-badge")?.textContent).toBe("99+");
    });

    it.each([
      ["Recordatorios: 1 vencido", 1, 0],
      ["Recordatorios: 1 próximo", 0, 1],
      ["Recordatorios: 1 vencido, 1 próximo", 1, 1],
    ])("en singular el nombre dice %s", async (name, overdue, upcoming) => {
      renderShell(null, { counts: resolvedCounts(overdue, upcoming) });
      await screen.findByRole("link", { name });
    });

    it("sin vencidos, el badge es amarillo con el total de próximos; un cero no se nombra", async () => {
      renderShell(null, { counts: resolvedCounts(0, 4) });
      const link = await screen.findByRole("link", { name: "Recordatorios: 4 próximos" });
      const badge = link.querySelector(".app-reminders-badge");
      expect(badge?.textContent).toBe("4");
      expect(badge?.classList.contains("app-reminders-badge-upcoming")).toBe(true);
      expect(badge?.classList.contains("app-reminders-badge-overdue")).toBe(false);
    });

    it("con los dos en cero no hay badges y el enlace no lleva aria-label", async () => {
      const client = newClient();
      renderShell(null, { client, counts: resolvedCounts(0, 0) });
      await waitFor(() => {
        expect(client.getQueryData(countsKey)).toEqual({ overdue: 0, upcoming: 0 });
      });
      const link = screen.getByRole("link", { name: strings.shell.reminders });
      expect(link.querySelector(".app-reminders-badge")).toBeNull();
      expect(link.hasAttribute("aria-label")).toBe(false);
    });

    it("si falla el conteo, no muestra badges ni totales y el marco sigue con el Inbox", async () => {
      const client = newClient();
      renderShell(null, { client, counts: () => Promise.reject(new Error("sin red")) });
      await screen.findByRole("link", { name: "Inbox 1" });
      await waitFor(() => {
        expect(client.getQueryState(countsKey)?.status).toBe("error");
      });
      const link = screen.getByRole("link", { name: strings.shell.reminders });
      expect(link.querySelector(".app-reminders-badge")).toBeNull();
      expect(link.hasAttribute("aria-label")).toBe(false);
    });

    it("una mutación de recordatorios (invalidar REMINDERS_KEY) vuelve a pedir los conteos", async () => {
      let overdue = 1;
      const client = newClient();
      renderShell(null, {
        client,
        counts: () => Promise.resolve({ data: { overdue, upcoming: 0 }, response: new Response() }),
      });
      await screen.findByRole("link", { name: "Recordatorios: 1 vencido" });
      overdue = 2;
      await act(async () => {
        await client.invalidateQueries({ queryKey: REMINDERS_KEY });
      });
      await screen.findByRole("link", { name: "Recordatorios: 2 vencidos" });
    });

    describe("móvil", () => {
      beforeEach(() => {
        const media = window.matchMedia("(min-width: 48rem)");
        Object.defineProperty(media, "matches", { value: false });
        vi.spyOn(window, "matchMedia").mockReturnValue(media);
      });

      it("el badge va en la esquina superior derecha del ícono, en la barra, y suma vencidos y próximos", async () => {
        renderShell(null, { counts: resolvedCounts(2, 3) });
        const bar = screen.getByRole("navigation", { name: strings.shell.nav });
        // En la barra el nombre incluye "avisos", el texto visible en los anchos angostos (WCAG 2.5.3).
        const link = await within(bar).findByRole("link", {
          name: "Recordatorios (avisos): 2 vencidos, 3 próximos",
        });
        const badge = link.querySelector(".app-reminders-icon .app-reminders-badge");
        expect(badge?.textContent).toBe("5");
        expect(badge?.classList.contains("app-reminders-badge-overdue")).toBe(true);
      });

      it("sin vencidos, el badge del móvil es amarillo", async () => {
        renderShell(null, { counts: resolvedCounts(0, 3) });
        const link = await screen.findByRole("link", {
          name: "Recordatorios (avisos): 3 próximos",
        });
        const badge = link.querySelector(".app-reminders-icon .app-reminders-badge");
        expect(badge?.textContent).toBe("3");
        expect(badge?.classList.contains("app-reminders-badge-upcoming")).toBe(true);
      });

      it("con 100 y 100 el badge topa en 99+ y el nombre dice el número exacto", async () => {
        renderShell(null, { counts: resolvedCounts(100, 100) });
        const link = await screen.findByRole("link", {
          name: "Recordatorios (avisos): 100 vencidos, 100 próximos",
        });
        expect(link.querySelector(".app-reminders-badge")?.textContent).toBe("99+");
      });
    });
  });

  describe("navegación móvil", () => {
    beforeEach(() => {
      const media = window.matchMedia("(min-width: 48rem)");
      Object.defineProperty(media, "matches", { value: false });
      vi.spyOn(window, "matchMedia").mockReturnValue(media);
    });

    afterEach(() => {
      vi.restoreAllMocks();
    });

    it("Más conserva el borrador, muestra las secciones y devuelve el foco con Escape", async () => {
      renderShell("https://example.test/guia");
      await screen.findByRole("link", { name: "Inbox 1" });
      const input = screen.getByPlaceholderText(strings.inbox.capturePlaceholder);
      fireEvent.change(input, { target: { value: "Pendiente" } });
      const more = screen.getByRole("button", { name: strings.shell.more });
      expect(screen.queryByRole("link", { name: strings.shell.projects })).toBeNull();
      const primary = within(screen.getByRole("navigation", { name: strings.shell.nav }));
      expect(primary.getAllByRole("link").map((link) => link.getAttribute("href"))).toEqual([
        "/",
        "/hoy",
        "/recordatorios",
        "/kanban",
        "/habitos",
      ]);
      expect(
        primary.getByRole("button", { name: strings.shell.captureFab }).previousElementSibling,
      ).toBe(primary.getByRole("link", { name: /Recordatorios/ }));
      fireEvent.click(more);
      const heading = screen.getByRole("heading", { name: strings.shell.more });
      expect(document.activeElement).toBe(heading);
      const nav = within(screen.getByRole("navigation", { name: strings.shell.more }));
      expect(nav.getAllByRole("link").map((link) => link.getAttribute("href"))).toEqual([
        "/proyectos",
        "/planificacion",
        "/aprendizaje",
        "/revision",
        "/configuracion",
        "https://example.test/guia",
      ]);
      expect(nav.getByRole("button", { name: strings.session.logout })).toBeTruthy();
      fireEvent.keyDown(heading, { key: "Escape" });
      expect(document.activeElement).toBe(more);
      expect(more.getAttribute("aria-expanded")).toBe("false");
      expect(screen.getByDisplayValue("Pendiente")).toBe(input);
    });

    it("la captura desde Más vuelve al campo del Inbox y la guía sin URL queda deshabilitada", async () => {
      vi.stubEnv("VITE_GUIDE_URL", "");
      try {
        renderShell();
        await screen.findByRole("link", { name: "Inbox 1" });
        fireEvent.click(screen.getByRole("button", { name: strings.shell.more }));
        expect(screen.getByRole("button", { name: strings.shell.guide })).toHaveProperty(
          "disabled",
          true,
        );
        fireEvent.click(screen.getByRole("button", { name: strings.shell.captureFab }));
        expect(document.activeElement).toBe(
          screen.getByPlaceholderText(strings.inbox.capturePlaceholder),
        );
      } finally {
        vi.unstubAllEnvs();
      }
    });
  });

  describe("Guía Kaizen (VITE_GUIDE_URL)", () => {
    afterEach(() => {
      vi.unstubAllEnvs();
    });

    it.each([
      ["ausente", undefined],
      ["vacía", ""],
      ["solo espacios", "   "],
    ])("con la variable %s queda como botón deshabilitado", async (_caso, value) => {
      vi.stubEnv("VITE_GUIDE_URL", value);
      renderShell();
      await screen.findByRole("link", { name: "Inbox 1" });

      expect(screen.getByRole("button", { name: strings.shell.guide })).toHaveProperty(
        "disabled",
        true,
      );
      expect(screen.queryByRole("link", { name: strings.shell.guide })).toBeNull();
    });

    it("con la variable definida es un link que abre en pestaña nueva", async () => {
      vi.stubEnv("VITE_GUIDE_URL", "https://example.test/guia");
      renderShell();
      await screen.findByRole("link", { name: "Inbox 1" });

      const guide = screen.getByRole("link", { name: strings.shell.guide });
      expect(guide.getAttribute("href")).toBe("https://example.test/guia");
      expect(guide.getAttribute("target")).toBe("_blank");
      expect(guide.getAttribute("rel")).toBe("noopener noreferrer");
      expect(screen.queryByRole("button", { name: strings.shell.guide })).toBeNull();
    });

    it("con enlace propio en la cuenta, la guía usa ese enlace antes que la variable", async () => {
      vi.stubEnv("VITE_GUIDE_URL", "https://example.test/guia");
      renderShell("https://notebooklm.example.test/cuaderno");
      await screen.findByRole("link", { name: "Inbox 1" });

      await waitFor(() => {
        expect(screen.getByRole("link", { name: strings.shell.guide }).getAttribute("href")).toBe(
          "https://notebooklm.example.test/cuaderno",
        );
      });
    });

    it("sin variable, el enlace propio de la cuenta habilita la guía", async () => {
      vi.stubEnv("VITE_GUIDE_URL", "");
      renderShell("https://notebooklm.example.test/cuaderno");
      await screen.findByRole("link", { name: "Inbox 1" });

      await waitFor(() => {
        expect(screen.getByRole("link", { name: strings.shell.guide }).getAttribute("href")).toBe(
          "https://notebooklm.example.test/cuaderno",
        );
      });
    });

    it.each([
      ["nulo", null],
      ["vacío", ""],
      ["http, no https", "http://notebooklm.example.test/cuaderno"],
      ["texto que no es URL", "no es una URL"],
      ["javascript:", "javascript:alert(1)"],
    ])("con enlace propio no válido (%s), la guía cae a la variable", async (_caso, url) => {
      vi.stubEnv("VITE_GUIDE_URL", "https://example.test/guia");
      renderShell(url);
      await screen.findByRole("link", { name: "Inbox 1" });

      expect(screen.getByRole("link", { name: strings.shell.guide }).getAttribute("href")).toBe(
        "https://example.test/guia",
      );
    });
  });

  it("el link Configuración lleva a /configuracion", async () => {
    renderShell();
    await screen.findByRole("link", { name: "Inbox 1" });

    const settings = screen.getByRole("link", { name: strings.shell.settings });
    expect(settings.getAttribute("href")).toBe("/configuracion");
  });

  it("/configuracion, con sesión, monta la pantalla bajo el shell", async () => {
    setSession({ status: "authenticated", accessToken: "t", expiresAt: Date.now() + 900_000 });
    get.mockImplementation((path) => {
      if (path === "/me") {
        return Promise.resolve({
          data: { timezone: "America/Argentina/Buenos_Aires" } as never,
          response: new Response(),
        });
      }
      if (path === "/settings") {
        return Promise.resolve({
          data: {
            default_segment_id: null,
            weekly_review: null,
            monthly_review: null,
            notebooklm_url: null,
            max_secondaries: 5,
            review_history_weeks: 6,
          },
          response: new Response(),
        });
      }
      return Promise.resolve({ data: { items: [] }, response: new Response() });
    });
    const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    render(
      <QueryClientProvider client={queryClient}>
        <ErrorDialogProvider>
          <RouterProvider router={routerAt("/configuracion")} />
        </ErrorDialogProvider>
      </QueryClientProvider>,
    );

    expect(
      await screen.findByRole("heading", { level: 1, name: strings.settings.title }),
    ).toBeTruthy();
    expect(
      screen.getByRole("link", { name: strings.shell.settings }).getAttribute("aria-current"),
    ).toBe("page");
  });

  it("si una pantalla se rompe al renderizar, muestra el error dentro del marco y se puede seguir navegando", async () => {
    setSession({ status: "authenticated", accessToken: "t", expiresAt: Date.now() + 900_000 });
    vi.spyOn(console, "error").mockImplementation(() => undefined);
    get.mockImplementation((path) => {
      // Sin items, la lista del Inbox se rompe al renderizar; el marco solo usa count.
      const data = path === "/inbox-items" ? { count: 1 } : { items: [] };
      return Promise.resolve({ data: data as never, response: new Response() });
    });
    const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    render(
      <QueryClientProvider client={queryClient}>
        <ErrorDialogProvider>
          <RouterProvider router={routerAt("/")} />
        </ErrorDialogProvider>
      </QueryClientProvider>,
    );

    expect(
      await screen.findByRole("heading", { level: 1, name: strings.errors.view.title }),
    ).toBeTruthy();
    expect(screen.getByRole("link", { name: strings.shell.today })).toBeTruthy();
    fireEvent.click(screen.getByRole("link", { name: strings.shell.today }));
    await waitFor(() => {
      expect(screen.queryByRole("heading", { name: strings.errors.view.title })).toBeNull();
    });
  });

  it("el link Revisión lleva a /revision", async () => {
    renderShell();
    await screen.findByRole("link", { name: "Inbox 1" });

    const review = screen.getByRole("link", { name: strings.shell.review });
    expect(review.getAttribute("href")).toBe("/revision");
  });

  it("/revision, con sesión, monta la revisión semanal bajo el shell", async () => {
    setSession({ status: "authenticated", accessToken: "t", expiresAt: Date.now() + 900_000 });
    get.mockImplementation((path) => {
      if (path === "/weekly-reviews") {
        return Promise.resolve({
          data: { current_week_start: "2026-12-07", next_week_start: "2026-12-14", reviews: [] },
          response: new Response(),
        });
      }
      if (path === "/inbox-items") {
        return Promise.resolve({ data: { items: [], count: 0 }, response: new Response() });
      }
      if (path === "/projects") {
        return Promise.resolve({ data: { projects: [] }, response: new Response() });
      }
      if (path === "/today") {
        return Promise.resolve({
          data: { date: "2026-12-09", actions: [], waiting: [], waiting_tomorrow: [] },
          response: new Response(),
        });
      }
      if (path === "/notes") {
        return Promise.resolve({ data: { notes: [] }, response: new Response() });
      }
      return Promise.resolve({ data: { items: [] }, response: new Response() });
    });
    const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    render(
      <QueryClientProvider client={queryClient}>
        <ErrorDialogProvider>
          <RouterProvider router={routerAt("/revision")} />
        </ErrorDialogProvider>
      </QueryClientProvider>,
    );

    expect(
      await screen.findByRole("heading", { level: 1, name: strings.review.title }),
    ).toBeTruthy();
    expect(
      screen.getByRole("link", { name: strings.shell.review }).getAttribute("aria-current"),
    ).toBe("page");
  });

  it("el link Kanban lleva a /kanban", async () => {
    renderShell();
    await screen.findByRole("link", { name: "Inbox 1" });

    const kanban = screen.getByRole("link", { name: strings.shell.kanban });
    expect(kanban.getAttribute("href")).toBe("/kanban");
  });

  it("el link Proyectos está habilitado y lleva a /proyectos", async () => {
    renderShell();
    await screen.findByRole("link", { name: "Inbox 1" });

    const projects = screen.getByRole("link", { name: strings.shell.projects });
    expect(projects.getAttribute("href")).toBe("/proyectos");
    expect(screen.queryByRole("button", { name: strings.shell.projects })).toBeNull();
  });

  it("el link Recordatorios está habilitado y lleva a /recordatorios", async () => {
    renderShell();
    await screen.findByRole("link", { name: "Inbox 1" });

    const reminders = screen.getByRole("link", { name: strings.shell.reminders });
    expect(reminders.getAttribute("href")).toBe("/recordatorios");
    expect(screen.queryByRole("button", { name: strings.shell.reminders })).toBeNull();
  });

  it("el link Aprendizaje lleva a /aprendizaje y su ícono es decorativo", async () => {
    renderShell();
    await screen.findByRole("link", { name: "Inbox 1" });

    const learning = screen.getByRole("link", { name: strings.shell.learning });
    expect(learning.getAttribute("href")).toBe("/aprendizaje");
    expect(learning.querySelector('svg[aria-hidden="true"]')).toBeTruthy();
  });

  it("/aprendizaje, con sesión, redirige a Para leer y monta la lista bajo el shell", async () => {
    setSession({ status: "authenticated", accessToken: "t", expiresAt: Date.now() + 900_000 });
    get.mockImplementation((path) => {
      if (path === "/readings") {
        return Promise.resolve({ data: { readings: [] }, response: new Response() });
      }
      if (path === "/me") {
        return Promise.resolve({
          data: { timezone: "America/Argentina/Buenos_Aires" } as never,
          response: new Response(),
        });
      }
      return Promise.resolve({ data: { items: [] }, response: new Response() });
    });
    const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    const router = routerAt("/aprendizaje");
    render(
      <QueryClientProvider client={queryClient}>
        <ErrorDialogProvider>
          <RouterProvider router={router} />
        </ErrorDialogProvider>
      </QueryClientProvider>,
    );

    expect(
      await screen.findByRole("heading", { level: 1, name: strings.learning.title }),
    ).toBeTruthy();
    expect(await screen.findByText(strings.readings.empty)).toBeTruthy();
    expect(router.state.location.pathname).toBe("/aprendizaje/para-leer");
    // El enlace no es `end`: sigue activo en las rutas hijas, como el detalle de un recurso.
    expect(
      screen.getByRole("link", { name: strings.shell.learning }).getAttribute("aria-current"),
    ).toBe("page");
  });

  it("/recordatorios, con sesión, monta la lista bajo el shell", async () => {
    setSession({ status: "authenticated", accessToken: "t", expiresAt: Date.now() + 900_000 });
    get.mockImplementation((path) => {
      if (path === "/reminders") {
        return Promise.resolve({ data: { items: [] }, response: new Response() });
      }
      if (path === "/me") {
        return Promise.resolve({
          data: { timezone: "America/Argentina/Buenos_Aires" } as never,
          response: new Response(),
        });
      }
      return Promise.resolve({ data: { items: [] }, response: new Response() });
    });
    const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    render(
      <QueryClientProvider client={queryClient}>
        <ErrorDialogProvider>
          <RouterProvider router={routerAt("/recordatorios")} />
        </ErrorDialogProvider>
      </QueryClientProvider>,
    );

    expect(
      await screen.findByRole("heading", { level: 1, name: strings.reminders.title }),
    ).toBeTruthy();
    expect(await screen.findByText(strings.reminders.empty)).toBeTruthy();
    expect(
      screen.getByRole("link", { name: strings.shell.reminders }).getAttribute("aria-current"),
    ).toBe("page");
  });

  it("/proyectos, con sesión, monta el listado bajo el shell", async () => {
    setSession({ status: "authenticated", accessToken: "t", expiresAt: Date.now() + 900_000 });
    get.mockImplementation((path) => {
      if (path === "/projects") {
        return Promise.resolve({ data: { projects: [] }, response: new Response() });
      }
      if (path === "/segments") {
        return Promise.resolve({ data: { segments: [] }, response: new Response() });
      }
      return Promise.resolve({ data: { items: [] }, response: new Response() });
    });
    const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    render(
      <QueryClientProvider client={queryClient}>
        <ErrorDialogProvider>
          <RouterProvider router={routerAt("/proyectos")} />
        </ErrorDialogProvider>
      </QueryClientProvider>,
    );

    expect(
      await screen.findByRole("heading", { level: 1, name: strings.shell.projects }),
    ).toBeTruthy();
    expect(
      screen.getByRole("link", { name: strings.shell.projects }).getAttribute("aria-current"),
    ).toBe("page");
  });

  it("/kanban, con sesión, monta el tablero bajo el shell", async () => {
    setSession({ status: "authenticated", accessToken: "t", expiresAt: Date.now() + 900_000 });
    get.mockImplementation((path) => {
      if (path === "/kanban") {
        return Promise.resolve({ data: { groups: [] }, response: new Response() });
      }
      if (path === "/segments") {
        return Promise.resolve({ data: { segments: [] }, response: new Response() });
      }
      if (path === "/projects") {
        return Promise.resolve({ data: { projects: [] }, response: new Response() });
      }
      return Promise.resolve({ data: { items: [] }, response: new Response() });
    });
    const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    render(
      <QueryClientProvider client={queryClient}>
        <ErrorDialogProvider>
          <RouterProvider router={routerAt("/kanban")} />
        </ErrorDialogProvider>
      </QueryClientProvider>,
    );

    expect(
      await screen.findByRole("heading", { level: 1, name: strings.kanban.title }),
    ).toBeTruthy();
  });

  it("/hoy, con sesión, monta Para hoy bajo el shell", async () => {
    setSession({ status: "authenticated", accessToken: "t", expiresAt: Date.now() + 900_000 });
    get.mockImplementation((path) => {
      if (path === "/today") {
        return Promise.resolve({
          data: { date: "2026-12-09", actions: [], waiting: [], waiting_tomorrow: [] },
          response: new Response(),
        });
      }
      if (path === "/weekly-reviews") {
        return Promise.resolve({
          data: { current_week_start: "2026-12-07", next_week_start: "2026-12-14", reviews: [] },
          response: new Response(),
        });
      }
      if (path === "/daily-plans/{date}") {
        const ritual = {
          calendar: false,
          free_time: false,
          inbox: false,
          waiting: false,
          weekly_priorities: false,
          next_actions: false,
        };
        return Promise.resolve({
          data: { date: "2026-12-09", rock: null, secondary: [], ritual },
          response: new Response(),
        });
      }
      return Promise.resolve({ data: { items: [] }, response: new Response() });
    });
    const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    render(
      <QueryClientProvider client={queryClient}>
        <ErrorDialogProvider>
          <RouterProvider router={routerAt("/hoy")} />
        </ErrorDialogProvider>
      </QueryClientProvider>,
    );

    expect(
      await screen.findByRole("heading", { level: 1, name: strings.today.title }),
    ).toBeTruthy();
    expect(
      screen.getByRole("link", { name: strings.shell.today }).getAttribute("aria-current"),
    ).toBe("page");
  });

  it("+ Capturar enfoca el campo de captura", async () => {
    renderShell();
    await screen.findByRole("link", { name: "Inbox 1" });

    fireEvent.click(screen.getByRole("button", { name: strings.shell.capture }));

    expect(document.activeElement).toBe(
      screen.getByPlaceholderText(strings.inbox.capturePlaceholder),
    );
  });

  it("el botón flotante del móvil enfoca el mismo campo", async () => {
    renderShell();
    await screen.findByRole("link", { name: "Inbox 1" });

    fireEvent.click(screen.getByRole("button", { name: strings.shell.captureFab }));

    expect(document.activeElement).toBe(
      screen.getByPlaceholderText(strings.inbox.capturePlaceholder),
    );
  });

  it("en el Inbox + Capturar no abre diálogo: enfoca y pulsa el campo", async () => {
    renderShell();
    await screen.findByRole("link", { name: "Inbox 1" });

    fireEvent.click(screen.getByRole("button", { name: strings.shell.capture }));

    expect(screen.queryByRole("dialog")).toBeNull();
    const input = screen.getByPlaceholderText(strings.inbox.capturePlaceholder);
    expect(document.activeElement).toBe(input);
    expect(input.classList.contains("is-pulsing")).toBe(true);
  });

  it("dos clicks repiten el pulso y animationend lo quita", async () => {
    renderShell();
    await screen.findByRole("link", { name: "Inbox 1" });
    const input = screen.getByPlaceholderText(strings.inbox.capturePlaceholder);
    const capture = screen.getByRole("button", { name: strings.shell.capture });

    fireEvent.click(capture);
    // jsdom no tiene AnimationEvent: React escucha la variante con prefijo.
    fireEvent(input, new Event("webkitAnimationEnd", { bubbles: true }));
    expect(input.classList.contains("is-pulsing")).toBe(false);

    fireEvent.click(capture);
    expect(input.classList.contains("is-pulsing")).toBe(true);
    fireEvent.click(capture);
    expect(input.classList.contains("is-pulsing")).toBe(true);
  });

  it("el botón flotante en el Inbox también enfoca y pulsa el campo", async () => {
    renderShell();
    await screen.findByRole("link", { name: "Inbox 1" });

    fireEvent.click(screen.getByRole("button", { name: strings.shell.captureFab }));

    const input = screen.getByPlaceholderText(strings.inbox.capturePlaceholder);
    expect(document.activeElement).toBe(input);
    expect(input.classList.contains("is-pulsing")).toBe(true);
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  describe("captura desde otra pantalla", () => {
    async function renderKanban() {
      setSession({ status: "authenticated", accessToken: "t", expiresAt: Date.now() + 900_000 });
      const bodies: Record<string, unknown> = {
        "/kanban": { groups: [] },
        "/today": { date: "2026-12-09", actions: [], waiting: [], waiting_tomorrow: [] },
        "/kanban/filters": { segment_id: null, project_id: null, show_paused: false },
        "/segments": { segments: [] },
        "/projects": { projects: [] },
        "/inbox-items": { items: [], count: 0 },
        "/contexts": { items: [] },
      };
      get.mockImplementation((path) =>
        Promise.resolve({
          data: (bodies[path] ?? { items: [] }) as never,
          response: new Response(),
        }),
      );
      const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false } } });
      render(
        <QueryClientProvider client={queryClient}>
          <ErrorDialogProvider>
            <RouterProvider router={routerAt("/kanban")} />
          </ErrorDialogProvider>
        </QueryClientProvider>,
      );
      await screen.findByRole("heading", { level: 1, name: strings.kanban.title });
    }

    it("+ Capturar abre el diálogo, captura y confirma", async () => {
      post.mockResolvedValue({ data: { id: "1" }, response: new Response() });
      await renderKanban();

      fireEvent.click(screen.getByRole("button", { name: strings.shell.capture }));
      const input = screen.getByLabelText(strings.shell.captureDialogLabel);
      expect(screen.getByRole("dialog")).toBeTruthy();
      fireEvent.change(input, { target: { value: "Comprar yerba" } });
      fireEvent.click(screen.getByRole("button", { name: strings.shell.captureDialogSave }));

      await waitFor(() => {
        expect(
          statusWith(strings.shell.captureDialogAdded, screen.getByRole("dialog")),
        ).toBeTruthy();
      });
      expect(post).toHaveBeenCalledWith("/inbox-items", {
        headers: { "Idempotency-Key": expect.any(String) as unknown },
        body: { title: "Comprar yerba" },
      });
      expect(input).toHaveProperty("value", "");
      expect(document.activeElement).toBe(input);
    });

    it("si falla con un 5xx, abre el diálogo de error, conserva el texto y Reintentar lo vuelve a mandar", async () => {
      post
        .mockResolvedValueOnce({ data: undefined, response: new Response(null, { status: 500 }) })
        .mockResolvedValueOnce({ data: { id: "1" }, response: new Response() });
      await renderKanban();

      fireEvent.click(screen.getByRole("button", { name: strings.shell.capture }));
      const input = screen.getByLabelText(strings.shell.captureDialogLabel);
      fireEvent.change(input, { target: { value: "Comprar yerba" } });
      fireEvent.click(screen.getByRole("button", { name: strings.shell.captureDialogSave }));

      const alert = await screen.findByRole("alertdialog");
      expect(within(alert).getByText(strings.inbox.errors.captureTitle)).toBeTruthy();
      expect(input).toHaveProperty("value", "Comprar yerba");

      fireEvent.click(within(alert).getByRole("button", { name: strings.errors.retry }));

      await waitFor(() => {
        expect(screen.queryByRole("alertdialog")).toBeNull();
      });
      expect(post).toHaveBeenCalledTimes(2);
      expect(post.mock.calls[1]).toEqual(post.mock.calls[0]);
      expect(post).toHaveBeenLastCalledWith("/inbox-items", {
        headers: { "Idempotency-Key": expect.any(String) as unknown },
        body: { title: "Comprar yerba" },
      });
      expect(statusWith(strings.shell.captureDialogAdded, screen.getByRole("dialog"))).toBeTruthy();
    });

    it("con un 422 el motivo queda en el diálogo de captura, sin diálogo de error", async () => {
      post.mockResolvedValue({ data: undefined, response: new Response(null, { status: 422 }) });
      await renderKanban();

      fireEvent.click(screen.getByRole("button", { name: strings.shell.capture }));
      const input = screen.getByLabelText(strings.shell.captureDialogLabel);
      fireEvent.change(input, { target: { value: "Comprar yerba" } });
      fireEvent.click(screen.getByRole("button", { name: strings.shell.captureDialogSave }));

      await waitFor(() => {
        expect(within(screen.getByRole("dialog")).getByRole("alert").textContent).not.toBe("");
      });
      expect(screen.queryByRole("alertdialog")).toBeNull();

      fireEvent.change(input, { target: { value: "Comprar yerba y azúcar" } });
      expect(within(screen.getByRole("dialog")).getByRole("alert").textContent).toBe("");
    });

    it("cierra el diálogo al cambiar de ruta", async () => {
      await renderKanban();
      fireEvent.click(screen.getByRole("button", { name: strings.shell.capture }));
      expect(screen.getByRole("dialog")).toBeTruthy();

      fireEvent.click(await screen.findByRole("link", { name: /^Inbox/ }));

      await waitFor(() => {
        expect(screen.queryByRole("dialog")).toBeNull();
      });
    });

    it("Esc cierra el diálogo y devuelve el foco al botón", async () => {
      await renderKanban();
      const opener = screen.getByRole("button", { name: strings.shell.capture });

      fireEvent.click(opener);
      fireEvent(screen.getByRole("dialog"), new Event("cancel", { cancelable: true }));

      await waitFor(() => {
        expect(screen.queryByRole("dialog")).toBeNull();
      });
      expect(document.activeElement).toBe(opener);
    });

    it("el botón flotante también abre el diálogo", async () => {
      await renderKanban();

      fireEvent.click(screen.getByRole("button", { name: strings.shell.captureFab }));

      expect(screen.getByRole("dialog")).toBeTruthy();
    });
  });
});

describe("AppShell: sus consultas con las reglas reales de queryClient", () => {
  // Las reglas de la app (sube toda carga fallida, con dos reintentos), sin la espera entre reintentos.
  const defaults = appQueryClient.getDefaultOptions();
  const client = () =>
    new QueryClient({
      defaultOptions: { ...defaults, queries: { ...defaults.queries, retryDelay: 0 } },
    });

  const callsTo = (path: string) =>
    (get.mock.calls as unknown as [string][]).filter(([requested]) => requested === path);

  function renderApp(failing: string, path = "/otra") {
    setSession({ status: "authenticated", accessToken: "t", expiresAt: Date.now() + 900_000 });
    vi.spyOn(console, "error").mockImplementation(() => undefined);
    get.mockImplementation((requested) => {
      if (requested === failing) {
        return Promise.resolve({
          data: undefined,
          error: undefined,
          response: new Response(null, { status: 500 }),
        } as never);
      }
      if (requested === "/inbox-items/count") {
        return Promise.resolve({ data: { count: 3 }, response: new Response() });
      }
      if (requested === "/inbox-items") {
        return Promise.resolve({ data: { items: [], count: 3 }, response: new Response() });
      }
      if (requested === "/me") {
        return Promise.resolve({
          data: { display_name: "Ana Pérez", timezone: "America/Argentina/Buenos_Aires" } as never,
          response: new Response(),
        });
      }
      if (requested === "/settings") {
        return Promise.resolve({
          data: { notebooklm_url: null, max_secondaries: 5 } as never,
          response: new Response(),
        });
      }
      return Promise.resolve({ data: { items: [] }, response: new Response() });
    });
    const router = createMemoryRouter(
      createRoutesFromElements(
        <Route element={<AppShell />}>
          <Route errorElement={<ErrorView />}>
            <Route path="/" element={<InboxPage />} />
            <Route path="/otra" element={<p>otra pantalla</p>} />
          </Route>
        </Route>,
      ),
      { initialEntries: [path] },
    );
    render(
      <QueryClientProvider client={client()}>
        <ErrorDialogProvider>
          <RouterProvider router={router} />
        </ErrorDialogProvider>
      </QueryClientProvider>,
    );
  }

  beforeEach(() => {
    get.mockReset();
    post.mockReset();
  });

  afterEach(() => {
    vi.restoreAllMocks();
  });

  it("si falla el conteo del Inbox, el menú queda sin número y la pantalla sigue", async () => {
    renderApp("/inbox-items/count");

    expect(await screen.findByText("otra pantalla")).toBeTruthy();
    expect(await screen.findByText(/Hola, Ana Pérez/)).toBeTruthy();
    // Las tres consultas del marco ya terminaron de fallar o de cargar: el menú sigue entero.
    await waitFor(() => {
      expect(callsTo("/inbox-items/count")).toHaveLength(3);
    });
    expect(screen.getByRole("link", { name: strings.shell.inbox })).toBeTruthy();
    expect(screen.getByRole("link", { name: strings.shell.today })).toBeTruthy();
    expect(screen.queryByRole("heading", { name: strings.errors.view.title })).toBeNull();
  });

  it("si falla la configuración, el menú sigue y la guía queda sin enlace propio", async () => {
    vi.stubEnv("VITE_GUIDE_URL", "");
    try {
      renderApp("/settings");

      expect(await screen.findByText("otra pantalla")).toBeTruthy();
      await waitFor(() => {
        expect(callsTo("/settings")).toHaveLength(3);
      });
      expect(screen.getByRole("link", { name: "Inbox 3" })).toBeTruthy();
      expect(screen.queryByRole("heading", { name: strings.errors.view.title })).toBeNull();
      expect(screen.getByRole("button", { name: strings.shell.guide })).toHaveProperty(
        "disabled",
        true,
      );
    } finally {
      vi.unstubAllEnvs();
    }
  });

  it("si falla el saludo, el marco dice que no pudo saludar y el menú sigue", async () => {
    renderApp("/me");

    expect(await screen.findByText("otra pantalla")).toBeTruthy();
    await waitFor(() => {
      expect(callsTo("/me")).toHaveLength(3);
    });
    expect(await findStatusWith(strings.home.greetingError)).toBeTruthy();
    expect(screen.getByRole("link", { name: "Inbox 3" })).toBeTruthy();
    expect(screen.queryByRole("heading", { name: strings.errors.view.title })).toBeNull();
  });

  it("el Inbox comparte la consulta del conteo y, si falla de entrada, sí cae en ErrorView con el menú en pie", async () => {
    renderApp("/inbox-items", "/");

    expect(await screen.findByRole("heading", { name: strings.errors.view.title })).toBeTruthy();
    expect(screen.getByRole("link", { name: strings.shell.today })).toBeTruthy();
    expect(screen.queryByRole("link", { name: /^Inbox \d/ })).toBeNull();
  });
});
