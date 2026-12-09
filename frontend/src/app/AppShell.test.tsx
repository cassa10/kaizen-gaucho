import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { fireEvent, render, screen } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { MemoryRouter, Route, Routes } from "react-router";
import { api } from "../api/client";
import { InboxPage } from "../features/inbox/InboxPage";
import { strings } from "../shared/lib/i18n";
import { setSession } from "../state/session";
import { AppShell } from "./AppShell";
import { AppRoutes } from "./router";

// Se mockea el cliente y no fetch: openapi-fetch y Node no aceptan la ruta relativa de tests anteriores.
vi.mock("../api/client", () => ({ api: { GET: vi.fn(), POST: vi.fn() } }));

const get = vi.mocked(api.GET);

function renderShell() {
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
  });

  it("enlaza Inbox, con su contador, y deja las demás secciones como botones deshabilitados", async () => {
    renderShell();

    const inbox = await screen.findByRole("link", { name: "Inbox 1" });
    expect(inbox.getAttribute("href")).toBe("/");
    expect(screen.queryByRole("link", { name: strings.shell.today })).toBeNull();
    for (const label of [strings.shell.today, strings.shell.projects, strings.shell.guide]) {
      expect(screen.getByRole("button", { name: label })).toHaveProperty("disabled", true);
    }
  });

  it("el link Kanban lleva a /kanban", async () => {
    renderShell();
    await screen.findByRole("link", { name: "Inbox 1" });

    const kanban = screen.getByRole("link", { name: strings.shell.kanban });
    expect(kanban.getAttribute("href")).toBe("/kanban");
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
        <MemoryRouter initialEntries={["/kanban"]}>
          <AppRoutes />
        </MemoryRouter>
      </QueryClientProvider>,
    );

    expect(
      await screen.findByRole("heading", { level: 1, name: strings.kanban.title }),
    ).toBeTruthy();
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
});
