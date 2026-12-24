import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { MemoryRouter } from "react-router";
import { beforeEach, expect, it, vi } from "vitest";
import { api } from "../../api/client";
import { strings } from "../../shared/lib/i18n";
import { ErrorDialogProvider } from "../../shared/ui/ErrorDialog";
import { throwOnLoadFailure } from "../../state/queryClient";
import type { Note } from "./noteQueries";
import { NotesPage } from "./NotesPage";

vi.mock("../../api/client", () => ({
  api: { GET: vi.fn(), POST: vi.fn(), PUT: vi.fn(), DELETE: vi.fn() },
}));
const t = strings.notes;
const fields = strings.readings;
const common = strings.learning;
const nota: Note = {
  id: "1",
  title: "Hábitos",
  url: "https://www.example.com/a",
  author: "Ana",
  comment: "Uno\nDos",
  rating: 4,
  place: { type: "unfiled", id: null, name: null },
  pending: false,
};
const manual: Note = {
  id: "2",
  title: "Manual",
  url: "javascript:alert(1)",
  author: "",
  comment: "",
  rating: null,
  place: { type: "unfiled", id: null, name: null },
  pending: false,
};

beforeEach(() => vi.resetAllMocks());

function renderPage(notes: Note[], url = "/") {
  vi.mocked(api.GET).mockResolvedValueOnce({ data: { notes }, response: new Response() });
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false, throwOnError: throwOnLoadFailure } },
  });
  render(
    <QueryClientProvider client={client}>
      <ErrorDialogProvider>
        <MemoryRouter initialEntries={[url]}>
          <NotesPage />
        </MemoryRouter>
      </ErrorDialogProvider>
    </QueryClientProvider>,
  );
  return client;
}

const button = (name: string) => screen.getByRole("button", { name });
const dialogNamed = (name: string) => screen.getByRole("dialog", { name });
const heading = () => screen.getByRole("heading", { level: 1, name: common.title });
const type = (label: string, value: string) => {
  fireEvent.change(screen.getByLabelText(label), { target: { value } });
};
const reply = (data: unknown, status = 200) =>
  ({ data, response: new Response(null, { status }) }) as never;

async function openDelete(title: string) {
  const opener = await screen.findByRole("button", { name: fields.deleteFor(title) });
  opener.focus();
  fireEvent.click(opener);
}

async function openEditor(title: string) {
  const opener = await screen.findByRole("button", { name: fields.editFor(title) });
  opener.focus();
  fireEvent.click(opener);
  return dialogNamed(t.editTitle);
}

it("lista en el orden del servidor, con comentario, puntaje si hay y Sin clasificar", async () => {
  renderPage([nota, manual]);
  const rows = await screen.findAllByRole("listitem");
  expect(rows).toHaveLength(2);
  expect(rows[0].querySelector(".note-comment")?.textContent).toBe("Uno\nDos");
  expect(within(rows[0]).getByText(fields.rating(4))).toBeTruthy();
  expect(within(rows[1]).queryByText(fields.noRating)).toBeNull();
  expect(document.querySelectorAll(".note-unfiled")).toHaveLength(2);
  const link = screen.getByRole("link", { name: fields.openSite("example.com") });
  expect(link.dataset.tooltip).toBe("https://www.example.com/a");
  expect(link.textContent).toBe("");
  expect(link.getAttribute("rel")).toBe("noopener noreferrer");
  expect(link.getAttribute("target")).toBe("_blank");
  // Las tres pestañas y la única URL segura.
  expect(screen.getAllByRole("link")).toHaveLength(4);
  expect(document.activeElement).toBe(heading());
});

it("alta desde el estado vacío con cuerpo recortado e Idempotency-Key", async () => {
  renderPage([]);
  await screen.findByText(t.empty);
  button(t.add).focus();
  fireEvent.click(button(t.add));
  expect(screen.getByText(t.unfiledHint)).toBeTruthy();
  type(fields.title, " Hábitos ");
  type(fields.url, " https://example.com ");
  type(t.author, " Ana ");
  type(t.comment, " Uno\nDos ");
  vi.mocked(api.POST).mockResolvedValueOnce(reply(nota, 201));
  fireEvent.click(button(t.create));
  await screen.findByRole("button", { name: fields.editFor("Hábitos") });
  expect(api.POST).toHaveBeenCalledWith("/notes", {
    headers: { "Idempotency-Key": expect.any(String) as unknown },
    body: { title: "Hábitos", url: "https://example.com", author: "Ana", comment: "Uno\nDos" },
  });
  await waitFor(() => {
    expect(document.activeElement).toBe(heading());
  });
});

it("valida el comentario en 500 puntos de código y el enlace", async () => {
  renderPage([]);
  fireEvent.click(await screen.findByRole("button", { name: t.add }));
  type(fields.title, "a");
  type(t.comment, "🙂".repeat(500));
  expect(screen.getByText("500 / 500")).toBeTruthy();
  expect(screen.queryByRole("alert")).toBeNull();
  type(t.comment, "a".repeat(501));
  expect(screen.getByRole("alert").textContent).toBe(t.commentError);
  expect(button(t.create)).toHaveProperty("disabled", true);
  type(t.comment, "");
  type(fields.url, "example.com");
  fireEvent.click(button(t.create));
  expect(screen.getByRole("alert").textContent).toBe(fields.urlError);
  expect(api.POST).not.toHaveBeenCalled();
});

it("edita con PUT sin mandar el puntaje y devuelve el foco a la fila", async () => {
  renderPage([nota]);
  await openEditor("Hábitos");
  type(t.comment, "Otro");
  vi.mocked(api.PUT).mockResolvedValueOnce(reply({ ...nota, comment: "Otro" }));
  fireEvent.click(button(common.save));
  await waitFor(() => {
    expect(screen.queryByRole("dialog")).toBeNull();
  });
  expect(api.PUT).toHaveBeenCalledWith("/notes/{id}", {
    params: { path: { id: "1" } },
    body: { title: "Hábitos", url: nota.url, author: "Ana", comment: "Otro" },
  });
  expect(screen.getByText("Otro")).toBeTruthy();
  expect(document.activeElement).toBe(button(fields.editFor("Hábitos")));
});

it("un 404 al guardar lo avisa, saca la nota y conserva lo tipeado", async () => {
  renderPage([nota]);
  const dialog = await openEditor("Hábitos");
  type(fields.title, "Otro");
  vi.mocked(api.PUT).mockResolvedValueOnce(reply(undefined, 404));
  vi.mocked(api.GET).mockResolvedValueOnce(reply({ notes: [] }));
  fireEvent.click(button(common.save));
  expect((await within(dialog).findByRole("alert")).textContent).toBe(t.missing);
  await screen.findByText(t.empty);
  expect(screen.getByLabelText<HTMLInputElement>(fields.title).value).toBe("Otro");
});

it("elimina con confirmación y el foco va al título", async () => {
  renderPage([nota]);
  await openDelete("Hábitos");
  const dialog = dialogNamed(common.removeTitle("Hábitos"));
  expect(within(dialog).getByText(t.removeConsequence)).toBeTruthy();
  expect(api.DELETE).not.toHaveBeenCalled();
  vi.mocked(api.DELETE).mockResolvedValueOnce(reply(undefined, 204));
  fireEvent.click(within(dialog).getByRole("button", { name: t.remove }));
  await screen.findByText(t.empty);
  expect(api.DELETE).toHaveBeenCalledWith("/notes/{id}", { params: { path: { id: "1" } } });
  await waitFor(() => {
    expect(document.activeElement).toBe(heading());
  });
});

it("un 404 al eliminar es éxito", async () => {
  renderPage([nota]);
  await openDelete("Hábitos");
  vi.mocked(api.DELETE).mockResolvedValueOnce(reply(undefined, 404));
  fireEvent.click(button(t.remove));
  await screen.findByText(t.empty);
});

it("una nota pendiente entra en Sin clasificar, en su contador y en Proyectos, con su aviso", async () => {
  const pendiente: Note = {
    ...nota,
    id: "3",
    title: "Riego",
    place: { type: "project", id: "p1", name: "Huerto" },
    pending: true,
  };
  renderPage([pendiente, manual]);
  const badge = await screen.findByText(t.place.closedProject("Huerto"));
  expect(badge.className).toBe("note-unfiled");
  fireEvent.click(button(`${t.filters.unfiled} 2`));
  expect(screen.getAllByRole("listitem")).toHaveLength(2);
  fireEvent.click(button(`${t.filters.project} 1`));
  expect(screen.getByText("Riego")).toBeTruthy();
});

it.each([
  ["unfiled", "unfiled", ["Sin lugar", "Pendiente"]],
  ["desconocido", "all", ["Sin lugar", "Pendiente", "Ubicada"]],
] as const)("con ?filtro=%s arranca en el filtro %s", async (param, filter, titles) => {
  const project = { type: "project", id: "p", name: "Huerta" } as const;
  renderPage(
    [
      { ...manual, id: "1", title: "Sin lugar" },
      { ...manual, id: "2", title: "Pendiente", place: project, pending: true },
      { ...manual, id: "3", title: "Ubicada", place: project },
    ],
    `/aprendizaje/notas?filtro=${param}`,
  );

  const rows = await screen.findAllByRole("listitem");
  expect(rows.map((row) => row.querySelector(".reading-title")?.textContent)).toEqual(titles);
  const pressed = screen.getByRole("button", { pressed: true });
  expect(pressed.textContent).toContain(t.filters[filter]);
});
