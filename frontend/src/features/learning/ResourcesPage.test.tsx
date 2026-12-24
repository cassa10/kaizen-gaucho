import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { createMemoryRouter, MemoryRouter, RouterProvider, Route, Routes } from "react-router";
import { beforeEach, expect, it, vi } from "vitest";
import { api } from "../../api/client";
import { strings } from "../../shared/lib/i18n";
import { ErrorDialogProvider } from "../../shared/ui/ErrorDialog";
import { throwOnLoadFailure } from "../../state/queryClient";
import { ResourceDetailPage } from "./ResourceDetailPage";
import { ResourcesPage } from "./ResourcesPage";
import type { Resource } from "./resourceQueries";

vi.mock("../../api/client", () => ({
  api: { GET: vi.fn(), POST: vi.fn(), PUT: vi.fn(), DELETE: vi.fn() },
}));
const t = strings.learning;
const cocina: Resource = { id: "1", name: "Cocina", description: "Recetas", archived: false };
const idiomas: Resource = { id: "2", name: "Idiomas", description: "", archived: true };
const list = "/aprendizaje/recursos";

beforeEach(() => vi.resetAllMocks());

function renderAt(path: string, resources: Resource[]) {
  vi.mocked(api.GET).mockResolvedValueOnce({ data: { resources }, response: new Response() });
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false, throwOnError: throwOnLoadFailure } },
  });
  render(
    <QueryClientProvider client={client}>
      <ErrorDialogProvider>
        <MemoryRouter initialEntries={[path]}>
          <Routes>
            <Route path={list} element={<ResourcesPage />} />
            <Route path={`${list}/:id`} element={<ResourceDetailPage />} />
          </Routes>
        </MemoryRouter>
      </ErrorDialogProvider>
    </QueryClientProvider>,
  );
  return client;
}

function button(name: string) {
  return screen.getByRole("button", { name });
}

it("sin recursos muestra el estado vacío y el alta reintenta con la misma clave", async () => {
  renderAt(list, []);
  await screen.findByText(t.empty);
  fireEvent.click(button(t.add));
  const dialog = screen.getByRole("dialog", { name: t.newTitle });
  fireEvent.change(within(dialog).getByLabelText(t.name), { target: { value: " Cocina " } });
  fireEvent.change(within(dialog).getByLabelText(t.description), {
    target: { value: "Recetas" },
  });
  vi.mocked(api.POST)
    .mockRejectedValueOnce(new Error("red"))
    .mockResolvedValueOnce({ data: cocina, response: new Response(null, { status: 201 }) });
  fireEvent.click(button(t.create));
  const failed = await screen.findByRole("alertdialog");
  fireEvent.click(within(failed).getByRole("button", { name: strings.errors.retry }));
  await screen.findByRole("link", { name: /Cocina/ });
  expect(screen.queryByRole("dialog")).toBeNull();
  expect(api.POST).toHaveBeenCalledTimes(2);
  expect(api.POST).toHaveBeenLastCalledWith("/resources", {
    headers: { "Idempotency-Key": expect.any(String) as unknown },
    body: { name: "Cocina", description: "Recetas" },
  });
  expect(vi.mocked(api.POST).mock.calls[1]).toEqual(vi.mocked(api.POST).mock.calls[0]);
});

it("valida el nombre y un error de formulario conserva lo tipeado en el diálogo", async () => {
  renderAt(list, []);
  fireEvent.click(await screen.findByRole("button", { name: t.add }));
  const dialog = screen.getByRole("dialog", { name: t.newTitle });
  const name = within(dialog).getByLabelText(t.name);
  fireEvent.change(name, { target: { value: "   " } });
  expect(button(t.create)).toHaveProperty("disabled", true);
  fireEvent.change(name, { target: { value: "á".repeat(61) } });
  expect(within(dialog).getByRole("alert").textContent).toBe(t.nameError);
  expect(button(t.create)).toHaveProperty("disabled", true);
  fireEvent.change(name, { target: { value: "Cocina" } });
  fireEvent.change(within(dialog).getByLabelText(t.description), {
    target: { value: "Recetas y técnicas" },
  });
  vi.mocked(api.POST).mockResolvedValueOnce({
    data: undefined,
    response: new Response(null, { status: 422 }),
  });
  fireEvent.click(button(t.create));
  expect((await within(dialog).findByRole("alert")).textContent).toBe(t.saveError);
  expect(screen.queryByRole("alertdialog")).toBeNull();
  expect(within(dialog).getByLabelText<HTMLInputElement>(t.name).value).toBe("Cocina");
  expect(within(dialog).getByLabelText<HTMLTextAreaElement>(t.description).value).toBe(
    "Recetas y técnicas",
  );
});

it("las tarjetas enlazan al detalle y los archivados se pliegan y se vuelven a activar", async () => {
  renderAt(list, [cocina, idiomas]);
  expect(await screen.findByRole("link", { name: /Cocina/ })).toBeTruthy();
  const toggle = button(t.archived(1));
  expect(toggle.getAttribute("aria-expanded")).toBe("true");
  fireEvent.click(toggle);
  expect(toggle.getAttribute("aria-expanded")).toBe("false");
  fireEvent.click(toggle);
  vi.mocked(api.DELETE).mockResolvedValueOnce({
    data: undefined,
    response: new Response(null, { status: 204 }),
  });
  fireEvent.click(button(t.reactivate));
  await waitFor(() => {
    expect(screen.queryByRole("button", { name: t.reactivate })).toBeNull();
  });
  expect(api.DELETE).toHaveBeenCalledWith("/resources/{id}/archive", {
    params: { path: { id: "2" } },
  });
  expect(screen.getByRole("link", { name: "Idiomas" })).toBeTruthy();
  expect(screen.queryByRole("button", { name: /Archivados/ })).toBeNull();
});

it("si todos los recursos están archivados, sigue mostrando el bloque de archivados sin estado vacío", async () => {
  renderAt(list, [idiomas]);
  await screen.findByRole("button", { name: t.archived(1) });
  expect(screen.queryByText(t.empty)).toBeNull();
  expect(button(t.add)).toBeTruthy();
});

it("un id que no existe muestra que el recurso no se encontró", async () => {
  renderAt(`${list}/nope`, [cocina]);
  expect(await screen.findByRole("heading", { level: 1, name: t.notFound })).toBeTruthy();
});

it("edita con PUT y cierra el diálogo al guardar", async () => {
  renderAt(`${list}/1`, [cocina]);
  fireEvent.click(await screen.findByRole("button", { name: t.edit }));
  const dialog = screen.getByRole("dialog", { name: t.editTitle });
  fireEvent.change(within(dialog).getByLabelText(t.name), { target: { value: "Cocina nueva" } });
  vi.mocked(api.PUT).mockResolvedValueOnce({
    data: { ...cocina, name: "Cocina nueva" },
    response: new Response(),
  });
  fireEvent.click(button(t.save));
  await waitFor(() => {
    expect(screen.queryByRole("dialog")).toBeNull();
  });
  expect(screen.getByRole("heading", { level: 1, name: "Cocina nueva" })).toBeTruthy();
  expect(api.PUT).toHaveBeenCalledWith("/resources/{id}", {
    params: { path: { id: "1" } },
    body: { name: "Cocina nueva", description: "Recetas" },
  });
});

it("si el recurso ya no existe al guardar, el formulario lo avisa y no vuelve a enviar", async () => {
  renderAt(`${list}/1`, [cocina]);
  fireEvent.click(await screen.findByRole("button", { name: t.edit }));
  const dialog = screen.getByRole("dialog", { name: t.editTitle });
  vi.mocked(api.PUT).mockResolvedValueOnce({
    data: undefined,
    response: new Response(null, { status: 404 }),
  });
  vi.mocked(api.GET).mockResolvedValueOnce({ data: { resources: [] }, response: new Response() });
  fireEvent.click(button(t.save));
  expect((await within(dialog).findByRole("alert")).textContent).toBe(t.missing);
  expect(button(t.save)).toHaveProperty("disabled", true);
});

it("archiva desde el menú, Esc lo cierra devolviendo el foco y el ítem pasa a volver a activar", async () => {
  const client = renderAt(`${list}/1`, [cocina]);
  const more = await screen.findByRole("button", { name: t.options });
  fireEvent.click(more);
  expect(more.getAttribute("aria-expanded")).toBe("true");
  fireEvent.keyDown(button(t.archive), { key: "Escape" });
  expect(screen.queryByRole("button", { name: t.archive })).toBeNull();
  expect(document.activeElement).toBe(more);
  fireEvent.click(more);
  vi.mocked(api.PUT).mockResolvedValueOnce({
    data: undefined,
    response: new Response(null, { status: 204 }),
  });
  fireEvent.click(button(t.archive));
  await waitFor(() => {
    expect(api.PUT).toHaveBeenCalledWith("/resources/{id}/archive", {
      params: { path: { id: "1" } },
    });
  });
  await waitFor(() => {
    expect(
      client.getQueryData<{ resources: Resource[] }>(["resources"])?.resources[0].archived,
    ).toBe(true);
  });
  fireEvent.click(more);
  vi.mocked(api.DELETE).mockResolvedValueOnce({
    data: undefined,
    response: new Response(null, { status: 204 }),
  });
  fireEvent.click(button(t.reactivate));
  await waitFor(() => {
    expect(
      client.getQueryData<{ resources: Resource[] }>(["resources"])?.resources[0].archived,
    ).toBe(false);
  });
  expect(api.DELETE).toHaveBeenCalledWith("/resources/{id}/archive", {
    params: { path: { id: "1" } },
  });
});

it("elimina con confirmación: Cancelar no borra y Eliminar vuelve a la lista", async () => {
  renderAt(`${list}/1`, [cocina]);
  fireEvent.click(await screen.findByRole("button", { name: t.options }));
  fireEvent.click(button(t.remove));
  const dialog = screen.getByRole("dialog", { name: t.removeTitle("Cocina") });
  expect(within(dialog).getByText(t.removeConsequence)).toBeTruthy();
  expect(within(dialog).getByText(t.removeArchive)).toBeTruthy();
  fireEvent.click(within(dialog).getByRole("button", { name: t.cancel }));
  expect(screen.queryByRole("dialog")).toBeNull();
  expect(api.DELETE).not.toHaveBeenCalled();
  fireEvent.click(button(t.options));
  fireEvent.click(button(t.remove));
  vi.mocked(api.DELETE).mockResolvedValueOnce({
    data: undefined,
    response: new Response(null, { status: 204 }),
  });
  // Al volver a la lista se pide de nuevo: la respuesta ya no trae el recurso.
  vi.mocked(api.GET).mockResolvedValueOnce({ data: { resources: [] }, response: new Response() });
  fireEvent.click(within(screen.getByRole("dialog")).getByRole("button", { name: t.remove }));
  await screen.findByText(t.empty);
  expect(api.DELETE).toHaveBeenCalledWith("/resources/{id}", { params: { path: { id: "1" } } });
});

it("un recurso archivado no ofrece conservarlo al eliminarlo", async () => {
  renderAt(`${list}/2`, [idiomas]);
  fireEvent.click(await screen.findByRole("button", { name: t.options }));
  fireEvent.click(button(t.remove));
  const dialog = screen.getByRole("dialog", { name: t.removeTitle("Idiomas") });
  expect(within(dialog).queryByText(t.removeArchive)).toBeNull();
});

it("después de eliminar, Atrás no vuelve al detalle del recurso borrado", async () => {
  const router = createMemoryRouter(
    [
      { path: list, element: <ResourcesPage /> },
      { path: `${list}/:id`, element: <ResourceDetailPage /> },
    ],
    { initialEntries: [list, `${list}/1`], initialIndex: 1 },
  );
  vi.mocked(api.GET)
    .mockResolvedValueOnce({ data: { resources: [cocina] }, response: new Response() })
    .mockResolvedValue({ data: { resources: [] }, response: new Response() });
  vi.mocked(api.DELETE).mockResolvedValueOnce({
    data: undefined,
    response: new Response(null, { status: 204 }),
  });
  render(
    <QueryClientProvider
      client={
        new QueryClient({
          defaultOptions: { queries: { retry: false, throwOnError: throwOnLoadFailure } },
        })
      }
    >
      <ErrorDialogProvider>
        <RouterProvider router={router} />
      </ErrorDialogProvider>
    </QueryClientProvider>,
  );
  fireEvent.click(await screen.findByRole("button", { name: t.options }));
  fireEvent.click(button(t.remove));
  fireEvent.click(within(screen.getByRole("dialog")).getByRole("button", { name: t.remove }));
  await waitFor(() => {
    expect(router.state.location.pathname).toBe(list);
  });
  await router.navigate(-1);
  expect(router.state.location.pathname).toBe(list);
});

it("con el diálogo de baja abierto, sacar el recurso de la lista no muestra el aviso de no encontrado", async () => {
  const client = renderAt(`${list}/1`, [cocina]);
  fireEvent.click(await screen.findByRole("button", { name: t.options }));
  fireEvent.click(button(t.remove));
  // Es el hueco entre que la mutación saca la fila del caché y que la página navega. TanStack notifica con un setTimeout: hay que esperarlo.
  await act(async () => {
    client.setQueryData(["resources"], { resources: [] });
    await new Promise((resolve) => setTimeout(resolve, 0));
  });
  expect(screen.queryByRole("heading", { name: t.notFound })).toBeNull();
  expect(screen.getByRole("dialog", { name: t.removeTitle("Cocina") })).toBeTruthy();
});

it("un alta cuyo id ya está en la lista reemplaza el recurso en vez de duplicarlo", async () => {
  const client = renderAt(list, [cocina]);
  fireEvent.click(await screen.findByRole("button", { name: t.add }));
  const dialog = screen.getByRole("dialog", { name: t.newTitle });
  fireEvent.change(within(dialog).getByLabelText(t.name), { target: { value: "Cocina" } });
  vi.mocked(api.POST).mockResolvedValueOnce({
    data: { ...cocina, description: "Nueva" },
    response: new Response(null, { status: 201 }),
  });
  fireEvent.click(button(t.create));
  await waitFor(() => {
    expect(screen.queryByRole("dialog")).toBeNull();
  });
  expect(client.getQueryData<{ resources: Resource[] }>(["resources"])?.resources).toEqual([
    { ...cocina, description: "Nueva" },
  ]);
});

it("un 404 al eliminar significa que el recurso ya no existe: vuelve a la lista sin error", async () => {
  renderAt(`${list}/1`, [cocina]);
  fireEvent.click(await screen.findByRole("button", { name: t.options }));
  fireEvent.click(button(t.remove));
  vi.mocked(api.DELETE).mockResolvedValueOnce({
    data: undefined,
    response: new Response(null, { status: 404 }),
  });
  vi.mocked(api.GET).mockResolvedValueOnce({ data: { resources: [] }, response: new Response() });
  fireEvent.click(within(screen.getByRole("dialog")).getByRole("button", { name: t.remove }));
  await screen.findByText(t.empty);
  expect(screen.queryByRole("alertdialog")).toBeNull();
});

it("los mensajes de validación quedan asociados a su campo", async () => {
  renderAt(list, []);
  fireEvent.click(await screen.findByRole("button", { name: t.add }));
  const dialog = screen.getByRole("dialog", { name: t.newTitle });
  const name = within(dialog).getByLabelText(t.name);
  fireEvent.change(name, { target: { value: "á".repeat(61) } });
  expect(document.getElementById(name.getAttribute("aria-describedby") ?? "")?.textContent).toBe(
    t.nameError,
  );
  const description = within(dialog).getByLabelText(t.description);
  fireEvent.change(description, { target: { value: "á".repeat(501) } });
  expect(
    document.getElementById(description.getAttribute("aria-describedby") ?? "")?.textContent,
  ).toBe(t.descriptionError);
});

it("el menú de opciones declara aria-controls solo mientras está abierto", async () => {
  renderAt(`${list}/1`, [cocina]);
  const more = await screen.findByRole("button", { name: t.options });
  expect(more.getAttribute("aria-controls")).toBeNull();
  fireEvent.click(more);
  expect(more.getAttribute("aria-controls")).toBe("resource-menu");
  fireEvent.click(more);
  expect(more.getAttribute("aria-controls")).toBeNull();
});

it("un 409 al crear muestra el error en el formulario y conserva lo tipeado", async () => {
  renderAt(list, []);
  fireEvent.click(await screen.findByRole("button", { name: t.add }));
  const dialog = screen.getByRole("dialog", { name: t.newTitle });
  fireEvent.change(within(dialog).getByLabelText(t.name), { target: { value: "Cocina" } });
  fireEvent.change(within(dialog).getByLabelText(t.description), {
    target: { value: "Recetas" },
  });
  vi.mocked(api.POST).mockResolvedValueOnce({
    data: undefined,
    response: new Response(null, { status: 409 }),
  });
  fireEvent.click(button(t.create));
  expect((await within(dialog).findByRole("alert")).textContent).toBe(t.saveError);
  expect(screen.queryByRole("alertdialog")).toBeNull();
  expect(within(dialog).getByLabelText<HTMLInputElement>(t.name).value).toBe("Cocina");
  expect(within(dialog).getByLabelText<HTMLTextAreaElement>(t.description).value).toBe("Recetas");
});

it("si archivar falla por un error de formulario, el detalle lo muestra en línea", async () => {
  renderAt(`${list}/1`, [cocina]);
  fireEvent.click(await screen.findByRole("button", { name: t.options }));
  vi.mocked(api.PUT).mockResolvedValueOnce({
    data: undefined,
    response: new Response(null, { status: 409 }),
  });
  fireEvent.click(button(t.archive));
  expect((await screen.findByRole("alert")).textContent).toBe(t.archiveError);
  expect(screen.queryByRole("alertdialog")).toBeNull();
});

it("si reactivar falla por un error de formulario, la lista lo muestra en línea", async () => {
  renderAt(list, [idiomas]);
  await screen.findByRole("button", { name: t.reactivate });
  vi.mocked(api.DELETE).mockResolvedValueOnce({
    data: undefined,
    response: new Response(null, { status: 409 }),
  });
  fireEvent.click(button(t.reactivate));
  expect((await screen.findByRole("alert")).textContent).toBe(t.reactivateError);
  expect(screen.queryByRole("alertdialog")).toBeNull();
});
