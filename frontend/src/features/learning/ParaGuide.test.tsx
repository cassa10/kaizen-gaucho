import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { fireEvent, render, screen, within } from "@testing-library/react";
import type { ReactNode } from "react";
import { MemoryRouter } from "react-router";
import { beforeEach, expect, it, vi } from "vitest";
import { api } from "../../api/client";
import { strings } from "../../shared/lib/i18n";
import { ErrorDialogProvider } from "../../shared/ui/ErrorDialog";
import { NotesPage } from "./NotesPage";
import { ReadingsPage } from "./ReadingsPage";
import { ResourcesPage } from "./ResourcesPage";

vi.mock("../../api/client", () => ({
  api: { GET: vi.fn(), POST: vi.fn(), PUT: vi.fn(), DELETE: vi.fn() },
}));

const t = strings.learning.guide;
const p = strings.notes.place;
const nota = {
  id: "1",
  title: "Hábitos",
  url: "",
  author: "",
  comment: "",
  rating: null,
  place: { type: "unfiled", id: null, name: null },
  pending: false,
};
let notes: (typeof nota)[];

beforeEach(() => {
  vi.resetAllMocks();
  notes = [];
  const data: Record<string, () => unknown> = {
    "/notes": () => ({ notes }),
    "/readings": () => ({ readings: [] }),
    "/projects": () => ({ projects: [] }),
    "/areas": () => ({ areas: [], emojis: [] }),
    "/resources": () => ({
      resources: [{ id: "r1", name: "Cocina", description: "", archived: false }],
    }),
  };
  vi.mocked(api.GET).mockImplementation(((path: string) =>
    Promise.resolve({ data: data[path](), response: new Response() })) as never);
});

function show(page: ReactNode) {
  render(
    <QueryClientProvider client={new QueryClient()}>
      <ErrorDialogProvider>
        <MemoryRouter>{page}</MemoryRouter>
      </ErrorDialogProvider>
    </QueryClientProvider>,
  );
}

const button = (name: string) => screen.getByRole("button", { name });
const guide = () => screen.getByRole("dialog", { name: t.title });
const pressEscape = () => {
  fireEvent(guide(), new Event("cancel", { cancelable: true }));
};
function openFrom(name: string) {
  const opener = button(name);
  opener.focus();
  fireEvent.click(opener);
  return opener;
}

it.each([
  ["Para leer", <ReadingsPage />, strings.readings.empty],
  ["Notas", <NotesPage />, strings.notes.empty],
  ["Recursos", <ResourcesPage />, "Cocina"],
])("%s abre la guía, mientras carga también tiene el botón", async (_, page, loaded) => {
  show(page);
  expect(button(t.open).getAttribute("aria-haspopup")).toBe("dialog");
  await screen.findByText(loaded);
  const opener = openFrom(t.open);

  expect(document.activeElement).toBe(within(guide()).getByRole("heading", { level: 2 }));
  const items = within(guide()).getAllByRole("listitem");
  expect(items.map((item) => within(item).getByRole("heading", { level: 3 }).textContent)).toEqual([
    p.names.project,
    p.names.area,
    p.names.resource,
    p.names.archive,
  ]);
  for (const item of items) expect(within(item).getByText(t.example)).toBeTruthy();

  // Shift+Tab desde el título no saca el foco del diálogo.
  fireEvent.keyDown(within(guide()).getByRole("heading", { level: 2 }), {
    key: "Tab",
    shiftKey: true,
  });
  expect(document.activeElement).toBe(button(t.close));

  fireEvent.click(button(t.close));
  expect(screen.queryByRole("dialog")).toBeNull();
  expect(document.activeElement).toBe(opener);

  openFrom(t.open);
  pressEscape();
  expect(screen.queryByRole("dialog")).toBeNull();
  expect(document.activeElement).toBe(opener);
});

it("desde el diálogo de lugar no pierde lo elegido ni manda nada", async () => {
  notes = [nota];
  show(<NotesPage />);
  fireEvent.click(await screen.findByRole("button", { name: p.chooseFor(nota.title) }));
  fireEvent.click(screen.getByRole("radio", { name: p.names.resource }));
  const select = await screen.findByRole<HTMLSelectElement>("combobox", {
    name: p.names.resource,
  });
  fireEvent.change(select, { target: { value: "r1" } });

  const link = openFrom(t.link);
  pressEscape();

  expect(screen.queryByRole("dialog", { name: t.title })).toBeNull();
  expect(screen.getByRole("dialog", { name: p.title })).toBeTruthy();
  expect(screen.getByRole<HTMLInputElement>("radio", { name: p.names.resource }).checked).toBe(
    true,
  );
  expect(select.value).toBe("r1");
  expect(document.activeElement).toBe(link);
  expect(api.PUT).not.toHaveBeenCalled();
});
