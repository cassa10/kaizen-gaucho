import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryRouter, MemoryRouter, Route, RouterProvider, Routes } from "react-router";
import { api } from "../api/client";
import { InboxPage } from "../features/inbox/InboxPage";
import { strings } from "../shared/lib/i18n";
import { setSession } from "../state/session";
import { AppShell } from "./AppShell";
import { appRoutes } from "./router";

// Se mockea el cliente y no fetch: openapi-fetch y Node no aceptan la ruta relativa de tests anteriores.
vi.mock("../api/client", () => ({ api: { GET: vi.fn(), POST: vi.fn() } }));

const get = vi.mocked(api.GET);
const post = vi.mocked(api.POST);

const routerAt = (path: string) => createMemoryRouter(appRoutes, { initialEntries: [path] });

function renderShell(notebooklmUrl: string | null = null) {
  get.mockImplementation((path) => {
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

  const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  render(
    <QueryClientProvider client={queryClient}>
      <MemoryRouter initialEntries={["/"]}>
        <Routes>
          <Route element={<AppShell />}>
            <Route path="/" element={<InboxPage />} />
          </Route>
        </Routes>
      </MemoryRouter>
    </QueryClientProvider>,
  );
}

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
      fireEvent.click(more);
      const heading = screen.getByRole("heading", { name: strings.shell.more });
      expect(document.activeElement).toBe(heading);
      const nav = within(screen.getByRole("navigation", { name: strings.shell.more }));
      expect(nav.getAllByRole("link").map((link) => link.getAttribute("href"))).toEqual([
        "/proyectos",
        "/planificacion",
        "/recordatorios",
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
        <RouterProvider router={routerAt("/configuracion")} />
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
        <RouterProvider router={routerAt("/")} />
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
          data: { date: "2026-12-09", actions: [], waiting: [] },
          response: new Response(),
        });
      }
      return Promise.resolve({ data: { items: [] }, response: new Response() });
    });
    const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    render(
      <QueryClientProvider client={queryClient}>
        <RouterProvider router={routerAt("/revision")} />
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
        <RouterProvider router={routerAt("/recordatorios")} />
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
        <RouterProvider router={routerAt("/proyectos")} />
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
      return Promise.resolve({ data: { items: [] }, response: new Response() });
    });
    const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    render(
      <QueryClientProvider client={queryClient}>
        <RouterProvider router={routerAt("/kanban")} />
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
          data: { date: "2026-12-09", actions: [], waiting: [] },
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
        <RouterProvider router={routerAt("/hoy")} />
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
        "/today": { date: "2026-12-09", actions: [], waiting: [] },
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
          <RouterProvider router={routerAt("/kanban")} />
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
        expect(within(screen.getByRole("dialog")).getByRole("status").textContent).toBe(
          strings.shell.captureDialogAdded,
        );
      });
      expect(post).toHaveBeenCalledWith("/inbox-items", { body: { title: "Comprar yerba" } });
      expect(input).toHaveProperty("value", "");
      expect(document.activeElement).toBe(input);
    });

    it("si falla, muestra la alerta y conserva el texto", async () => {
      post.mockResolvedValue({
        data: undefined,
        response: new Response(null, { status: 500 }),
      });
      await renderKanban();

      fireEvent.click(screen.getByRole("button", { name: strings.shell.capture }));
      const input = screen.getByLabelText(strings.shell.captureDialogLabel);
      fireEvent.change(input, { target: { value: "Comprar yerba" } });
      fireEvent.click(screen.getByRole("button", { name: strings.shell.captureDialogSave }));

      await waitFor(() => {
        expect(screen.getByRole("alert").textContent).toBe(strings.inbox.errors.save);
      });
      expect(input).toHaveProperty("value", "Comprar yerba");

      fireEvent.change(input, { target: { value: "Comprar yerba y azúcar" } });
      expect(screen.getByRole("alert").textContent).toBe("");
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
