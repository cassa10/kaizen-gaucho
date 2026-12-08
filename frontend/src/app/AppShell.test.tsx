import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { fireEvent, render, screen } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { MemoryRouter, Route, Routes } from "react-router";
import { api } from "../api/client";
import { InboxPage } from "../features/inbox/InboxPage";
import { strings } from "../shared/lib/i18n";
import { AppShell } from "./AppShell";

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

  it("enlaza solo el Inbox, con su contador, y deja las demás secciones como botones deshabilitados", async () => {
    renderShell();

    const inbox = await screen.findByRole("link", { name: "Inbox 1" });
    expect(inbox.getAttribute("href")).toBe("/");
    expect(screen.queryByRole("link", { name: strings.shell.today })).toBeNull();
    for (const label of [
      strings.shell.today,
      strings.shell.kanban,
      strings.shell.projects,
      strings.shell.guide,
    ]) {
      expect(screen.getByRole("button", { name: label })).toHaveProperty("disabled", true);
    }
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
