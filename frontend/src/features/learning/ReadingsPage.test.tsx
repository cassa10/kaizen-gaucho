import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { MemoryRouter } from "react-router";
import { beforeEach, expect, it, vi } from "vitest";
import { api } from "../../api/client";
import { strings } from "../../shared/lib/i18n";
import { ErrorDialogProvider } from "../../shared/ui/ErrorDialog";
import { throwOnLoadFailure } from "../../state/queryClient";
import { ReadingsPage } from "./ReadingsPage";
import type { Reading } from "./readingQueries";

vi.mock("../../api/client", () => ({
  api: { GET: vi.fn(), POST: vi.fn(), PUT: vi.fn(), DELETE: vi.fn() },
}));
const t = strings.readings;
const common = strings.learning;
const nota: Reading = {
  id: "1",
  title: "Hábitos",
  url: "https://www.example.com/a",
  author: "Ana",
  status: "unread",
  rating: null,
};
const video: Reading = {
  id: "2",
  title: "Video",
  url: "javascript:alert(1)",
  author: "",
  status: "read",
  rating: 5,
};

beforeEach(() => vi.resetAllMocks());

function renderPage(readings: Reading[]) {
  vi.mocked(api.GET).mockResolvedValueOnce({ data: { readings }, response: new Response() });
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false, throwOnError: throwOnLoadFailure } },
  });
  render(
    <QueryClientProvider client={client}>
      <ErrorDialogProvider>
        <MemoryRouter>
          <ReadingsPage />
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
const noContent = (status: number) => reply(undefined, status);
const cached = (client: QueryClient) =>
  client.getQueryData<{ readings: Reading[] }>(["readings"])?.readings;

async function openDelete(title: string) {
  const opener = await screen.findByRole("button", { name: t.deleteFor(title) });
  opener.focus();
  fireEvent.click(opener);
}

async function openEditor(title: string) {
  const opener = await screen.findByRole("button", { name: t.editFor(title) });
  opener.focus();
  fireEvent.click(opener);
  return dialogNamed(t.editTitle);
}

it("lista con autor, sitio y puntaje; una URL que no es http(s) no se enlaza", async () => {
  renderPage([nota, video]);
  const link = await screen.findByRole("link", { name: t.openSite("example.com") });
  expect(link.getAttribute("href")).toBe(nota.url);
  expect(link.getAttribute("target")).toBe("_blank");
  expect(link.getAttribute("rel")).toBe("noopener noreferrer");
  // Los tres enlaces de las pestañas y el de la única URL segura.
  expect(screen.getAllByRole("link")).toHaveLength(4);
  expect(screen.getByText(t.noRating)).toBeTruthy();
  expect(screen.getByText(t.rating(5))).toBeTruthy();
  expect(document.activeElement).toBe(heading());
});

it("filtra por estado, cuenta sobre la lista completa y avisa si no hay resultados", async () => {
  renderPage([nota, video]);
  const group = within(await screen.findByRole("group", { name: t.filterLabel }));
  expect(group.getAllByRole("button").map((b) => b.textContent)).toEqual([
    "Todas 2",
    "Sin empezar 1",
    "En curso 0",
    "Leídas 1",
  ]);
  fireEvent.click(button("Leídas 1"));
  expect(button("Leídas 1").getAttribute("aria-pressed")).toBe("true");
  expect(screen.queryByRole("button", { name: t.editFor("Hábitos") })).toBeNull();
  expect(button(t.editFor("Video"))).toBeTruthy();
  fireEvent.click(button("En curso 0"));
  expect(screen.getByText(t.noResults.reading)).toBeTruthy();
});

it("alta desde el estado vacío: recorta, reintenta con la misma clave y el foco va al título", async () => {
  renderPage([]);
  await screen.findByText(t.empty);
  button(t.add).focus();
  fireEvent.click(button(t.add));
  type(t.title, " Hábitos ");
  type(t.url, " https://example.com ");
  type(t.author, " Ana ");
  vi.mocked(api.POST)
    .mockRejectedValueOnce(new Error("red"))
    .mockResolvedValueOnce(reply(nota, 201));
  fireEvent.click(button(t.create));
  const failed = await screen.findByRole("alertdialog");
  fireEvent.click(within(failed).getByRole("button", { name: strings.errors.retry }));
  await screen.findByRole("button", { name: t.editFor("Hábitos") });
  expect(api.POST).toHaveBeenLastCalledWith("/readings", {
    headers: { "Idempotency-Key": expect.any(String) as unknown },
    body: { title: "Hábitos", url: "https://example.com", author: "Ana" },
  });
  expect(vi.mocked(api.POST).mock.calls[1]).toEqual(vi.mocked(api.POST).mock.calls[0]);
  await waitFor(() => {
    expect(document.activeElement).toBe(heading());
  });
});

it("una lectura nueva va primera en la lista", async () => {
  const client = renderPage([video]);
  fireEvent.click(await screen.findByRole("button", { name: t.add }));
  type(t.title, "Hábitos");
  vi.mocked(api.POST).mockResolvedValueOnce(reply(nota, 201));
  fireEvent.click(button(t.create));
  await waitFor(() => {
    expect(screen.queryByRole("dialog")).toBeNull();
  });
  expect(cached(client)?.map((r) => r.id)).toEqual(["1", "2"]);
});

it("valida el enlace al salir o al enviar, no mientras se tipea, y no completa el esquema", async () => {
  renderPage([]);
  fireEvent.click(await screen.findByRole("button", { name: t.add }));
  type(t.title, "Hábitos");
  type(t.url, "example.com");
  expect(screen.queryByRole("alert")).toBeNull();
  fireEvent.click(button(t.create));
  const url = screen.getByLabelText(t.url);
  expect(screen.getByRole("alert").textContent).toBe(t.urlError);
  expect(url.getAttribute("aria-invalid")).toBe("true");
  expect(url.getAttribute("aria-describedby")).toBe(screen.getByRole("alert").id);
  expect(document.activeElement).toBe(url);
  for (const bad of ["https:foo", "http:///foo", "ftp://a.com", "https://a b"]) {
    type(t.url, bad);
    expect(screen.getByRole("alert").textContent).toBe(t.urlError);
  }
  type(t.url, `https://a.com/${"a".repeat(2048)}`);
  expect(screen.getByRole("alert").textContent).toBe(t.urlTooLong);
  type(t.url, "https://a.com/50%off");
  expect(screen.getByRole("alert").textContent).toBe(t.urlPercent);
  type(t.url, "https://a.com/50%25?q=50%off");
  expect(screen.queryByRole("alert")).toBeNull();
  type(t.url, "HTTP://a.com");
  expect(screen.queryByRole("alert")).toBeNull();
  expect(api.POST).not.toHaveBeenCalled();
  type(t.url, "");
  type(t.url, "x");
  fireEvent.blur(url);
  expect(screen.getByRole("alert").textContent).toBe(t.urlError);
});

it("valida los largos de título y autor contando puntos de código", async () => {
  renderPage([]);
  fireEvent.click(await screen.findByRole("button", { name: t.add }));
  expect(button(t.create)).toHaveProperty("disabled", true);
  type(t.title, "🙂".repeat(200));
  expect(screen.queryByRole("alert")).toBeNull();
  type(t.title, "a".repeat(201));
  expect(screen.getByRole("alert").textContent).toBe(t.titleError);
  type(t.title, "a");
  type(t.author, "a".repeat(101));
  expect(screen.getByRole("alert").textContent).toBe(t.authorError);
  expect(button(t.create)).toHaveProperty("disabled", true);
});

it("edita estado y puntaje con PUT y, si la fila sale del filtro, el foco va al título", async () => {
  renderPage([nota]);
  fireEvent.click(await screen.findByRole("button", { name: "Sin empezar 1" }));
  await openEditor("Hábitos");
  fireEvent.click(screen.getByRole("radio", { name: "Leída" }));
  fireEvent.click(screen.getByRole("radio", { name: t.rating(4) }));
  vi.mocked(api.PUT).mockResolvedValueOnce(reply({ ...nota, status: "read", rating: 4 }));
  fireEvent.click(button(common.save));
  await screen.findByText(t.noResults.unread);
  expect(api.PUT).toHaveBeenCalledWith("/readings/{id}", {
    params: { path: { id: "1" } },
    body: { title: "Hábitos", url: nota.url, author: "Ana", status: "read", rating: 4 },
  });
  await waitFor(() => {
    expect(document.activeElement).toBe(heading());
  });
});

it("Quitar puntaje envía null, mueve el foco y al cerrar vuelve a la fila", async () => {
  renderPage([{ ...nota, rating: 3 }]);
  const dialog = await openEditor("Hábitos");
  fireEvent.click(button(t.clearRating));
  expect(within(dialog).getByText(t.noRating)).toBeTruthy();
  expect(screen.queryByRole("button", { name: t.clearRating })).toBeNull();
  expect(document.activeElement).toBe(screen.getByRole("radio", { name: t.rating(1) }));
  vi.mocked(api.PUT).mockResolvedValueOnce(reply(nota));
  fireEvent.click(button(common.save));
  await waitFor(() => {
    expect(screen.queryByRole("dialog")).toBeNull();
  });
  expect(api.PUT).toHaveBeenCalledWith("/readings/{id}", {
    params: { path: { id: "1" } },
    body: expect.objectContaining({ rating: null }) as unknown,
  });
  expect(document.activeElement).toBe(button(t.editFor("Hábitos")));
});

it("elimina con confirmación: Cancelar no borra y después de borrar el foco va al título", async () => {
  renderPage([nota, video]);
  await openDelete("Hábitos");
  let dialog = dialogNamed(common.removeTitle("Hábitos"));
  expect(screen.getAllByRole("dialog")).toHaveLength(1);
  expect(within(dialog).getByText(t.removeConsequence)).toBeTruthy();
  fireEvent.click(within(dialog).getByRole("button", { name: common.cancel }));
  expect(screen.queryByRole("dialog")).toBeNull();
  expect(api.DELETE).not.toHaveBeenCalled();
  expect(document.activeElement).toBe(button(t.deleteFor("Hábitos")));
  await openDelete("Hábitos");
  dialog = dialogNamed(common.removeTitle("Hábitos"));
  vi.mocked(api.DELETE).mockResolvedValueOnce(noContent(204));
  fireEvent.click(within(dialog).getByRole("button", { name: t.remove }));
  await waitFor(() => {
    expect(screen.queryByRole("button", { name: t.editFor("Hábitos") })).toBeNull();
  });
  expect(api.DELETE).toHaveBeenCalledWith("/readings/{id}", { params: { path: { id: "1" } } });
  await waitFor(() => {
    expect(document.activeElement).toBe(heading());
  });
});

it("cada fila tiene editar y eliminar con ícono y tooltip; el título es texto y el editor no elimina", async () => {
  renderPage([nota]);
  const edit = await screen.findByRole("button", { name: t.editFor("Hábitos") });
  const remove = button(t.deleteFor("Hábitos"));
  expect(edit.getAttribute("title")).toBe(t.editFor("Hábitos"));
  expect(remove.getAttribute("title")).toBe(t.deleteFor("Hábitos"));
  expect(edit.querySelector('svg[aria-hidden="true"]')).toBeTruthy();
  expect(screen.getByText("Hábitos").closest("button")).toBeNull();
  const dialog = await openEditor("Hábitos");
  expect(within(dialog).queryByRole("button", { name: /Eliminar/ })).toBeNull();
});

it("un 404 al eliminar es éxito", async () => {
  renderPage([nota]);
  await openDelete("Hábitos");
  vi.mocked(api.DELETE).mockResolvedValueOnce(noContent(404));
  fireEvent.click(button(t.remove));
  await screen.findByText(t.empty);
  expect(screen.queryByRole("alertdialog")).toBeNull();
});

it("un 404 al guardar lo avisa, saca la fila y no vuelve a enviar", async () => {
  renderPage([nota]);
  const dialog = await openEditor("Hábitos");
  vi.mocked(api.PUT).mockResolvedValueOnce(noContent(404));
  vi.mocked(api.GET).mockResolvedValueOnce(reply({ readings: [] }));
  fireEvent.click(button(common.save));
  expect((await within(dialog).findByRole("alert")).textContent).toBe(t.missing);
  expect(button(common.save)).toHaveProperty("disabled", true);
  await screen.findByText(t.empty);
  fireEvent.click(button(common.cancel));
  await waitFor(() => {
    expect(document.activeElement).toBe(heading());
  });
});

it("un 422 queda en el formulario y conserva lo tipeado; un 500 abre el diálogo de error", async () => {
  renderPage([nota]);
  const dialog = await openEditor("Hábitos");
  type(t.title, "Otro");
  vi.mocked(api.PUT).mockResolvedValueOnce(noContent(422));
  fireEvent.click(button(common.save));
  expect((await within(dialog).findByRole("alert")).textContent).toBe(t.saveError);
  expect(screen.getByLabelText<HTMLInputElement>(t.title).value).toBe("Otro");
  expect(screen.queryByRole("alertdialog")).toBeNull();
  vi.mocked(api.PUT).mockResolvedValueOnce(noContent(500));
  fireEvent.click(button(common.save));
  expect(await screen.findByRole("alertdialog")).toBeTruthy();
});

it("un error al eliminar queda en el diálogo de confirmación", async () => {
  renderPage([nota]);
  await openDelete("Hábitos");
  vi.mocked(api.DELETE).mockResolvedValueOnce(noContent(409));
  fireEvent.click(button(t.remove));
  expect((await screen.findByRole("alert")).textContent).toBe(t.removeError);
  expect(dialogNamed(common.removeTitle("Hábitos"))).toBeTruthy();
});

const converted = {
  id: "2",
  title: "Video",
  url: "",
  author: "",
  comment: "Bueno",
  rating: 5,
};
const convertName = strings.notes.convertFor("Video");

async function openConvert() {
  const opener = await screen.findByRole("button", { name: convertName });
  opener.focus();
  fireEvent.click(opener);
  return dialogNamed(strings.notes.convert);
}

it("solo las leídas ofrecen Guardar como nota; Cancelar no convierte y devuelve el foco", async () => {
  renderPage([nota, video]);
  const dialog = await openConvert();
  expect(screen.queryByRole("button", { name: strings.notes.convertFor("Hábitos") })).toBeNull();
  expect(within(dialog).getByText(t.rating(5))).toBeTruthy();
  expect(within(dialog).getByText(strings.notes.convertDetail)).toBeTruthy();
  expect(document.activeElement).toBe(screen.getByLabelText(strings.notes.comment));
  fireEvent.click(within(dialog).getByRole("button", { name: common.cancel }));
  expect(screen.queryByRole("dialog")).toBeNull();
  expect(api.POST).not.toHaveBeenCalled();
  expect(document.activeElement).toBe(button(convertName));
});

it("convertir la única lectura: la saca, va primera en Notas, avisa y el foco va al título", async () => {
  const client = renderPage([video]);
  client.setQueryData(["notes"], { notes: [{ ...converted, id: "9" }] });
  await openConvert();
  type(strings.notes.comment, "a".repeat(501));
  expect(screen.getByRole("alert").textContent).toBe(strings.notes.commentError);
  type(strings.notes.comment, " Bueno ");
  expect(screen.getByText("5 / 500")).toBeTruthy();
  vi.mocked(api.POST).mockResolvedValueOnce(reply(converted));
  fireEvent.click(button(strings.notes.convert));
  await screen.findByText(t.empty);
  expect(api.POST).toHaveBeenCalledWith("/readings/{id}/note", {
    params: { path: { id: "2" } },
    body: { comment: "Bueno" },
  });
  const notice = await screen.findByText(strings.notes.converted("Video"), { exact: false });
  expect(notice.closest('[role="status"]')).toBeTruthy();
  expect(screen.getByRole("link", { name: strings.notes.goToNotes }).getAttribute("href")).toBe(
    "/aprendizaje/notas",
  );
  expect(
    client.getQueryData<{ notes: { id: string }[] }>(["notes"])?.notes.map((n) => n.id),
  ).toEqual(["2", "9"]);
  await waitFor(() => {
    expect(document.activeElement).toBe(heading());
  });
});

it("un 404 al convertir lo avisa, refresca la lista y no vuelve a enviar", async () => {
  const client = renderPage([video]);
  client.setQueryData(["notes"], { notes: [] });
  const dialog = await openConvert();
  vi.mocked(api.POST).mockResolvedValueOnce(noContent(404));
  vi.mocked(api.GET).mockResolvedValueOnce(reply({ readings: [] }));
  fireEvent.click(within(dialog).getByRole("button", { name: strings.notes.convert }));
  expect((await within(dialog).findByRole("alert")).textContent).toBe(strings.notes.convertMissing);
  expect(within(dialog).getByRole("button", { name: strings.notes.convert })).toHaveProperty(
    "disabled",
    true,
  );
  await screen.findByText(t.empty);
  expect(client.getQueryState(["notes"])?.isInvalidated).toBe(true);
});

it("Shift+Tab desde el comentario da la vuelta al último botón", async () => {
  renderPage([{ ...video, url: "" }]);
  const dialog = await openConvert();
  fireEvent.keyDown(screen.getByLabelText(strings.notes.comment), { key: "Tab", shiftKey: true });
  expect(document.activeElement).toBe(
    within(dialog).getByRole("button", { name: strings.notes.convert }),
  );
});

it("abrir otra conversión quita el aviso de la anterior", async () => {
  renderPage([video, { ...video, id: "3" }]);
  fireEvent.click((await screen.findAllByRole("button", { name: convertName }))[0]);
  vi.mocked(api.POST).mockResolvedValueOnce(reply(converted));
  fireEvent.click(button(strings.notes.convert));
  await screen.findByRole("link", { name: strings.notes.goToNotes });
  fireEvent.click(button(convertName));
  expect(screen.queryByText(strings.notes.converted("Video"), { exact: false })).toBeNull();
});
