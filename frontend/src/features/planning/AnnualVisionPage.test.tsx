import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, fireEvent, within } from "@testing-library/react";
import { MemoryRouter } from "react-router";
import { beforeEach, expect, it, vi } from "vitest";
import { api } from "../../api/client";
import { strings } from "../../shared/lib/i18n";
import { ErrorDialogProvider } from "../../shared/ui/ErrorDialog";
import { renderLoadFailure } from "../../test/renderLoadFailure";
import { AnnualVisionPage } from "./AnnualVisionPage";
import { findStatusWith } from "../../test/status";

vi.mock("../../api/client", () => ({ api: { GET: vi.fn(), PUT: vi.fn() } }));
const get = vi.mocked(api.GET);
const getCurrent = vi.fn<typeof api.GET>();
const getHistory = vi.fn<typeof api.GET>();
const put = vi.mocked(api.PUT);
const t = strings.planning;
const empty = { year: 2026, text: "", renewal_due: false };
const saved = { ...empty, text: "Más tiempo en familia", updated_on: "2026-12-17" };
beforeEach(() => {
  vi.resetAllMocks();
  getHistory.mockResolvedValue({ data: [], response: new Response() });
  get.mockImplementation((...args) =>
    args[0] === "/annual-vision/history" ? getHistory(...args) : getCurrent(...args),
  );
});
function show() {
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  render(
    <QueryClientProvider client={client}>
      <ErrorDialogProvider>
        <MemoryRouter>
          <AnnualVisionPage />
        </MemoryRouter>
      </ErrorDialogProvider>
    </QueryClientProvider>,
  );
}
function click(name: string) {
  fireEvent.click(screen.getByRole("button", { name }));
}

it("guarda el año de la cuenta y conserva el borrador ante un error", async () => {
  getCurrent.mockResolvedValueOnce({ data: empty, response: new Response() });
  put
    .mockRejectedValueOnce(new Error("red"))
    .mockResolvedValueOnce({ data: saved, response: new Response() });
  show();
  const input = await screen.findByRole("textbox");
  expect(screen.queryByText(t.renewalDue)).toBeNull();
  fireEvent.change(input, { target: { value: "   " } });
  expect(screen.getByRole("button", { name: t.save })).toHaveProperty("disabled", true);
  fireEvent.change(input, { target: { value: saved.text } });
  click(t.save);
  const dialog = await screen.findByRole("alertdialog");
  expect(within(dialog).getByText(t.saveErrorTitle)).toBeTruthy();
  expect(screen.getByDisplayValue(saved.text)).toBe(input);
  // Reintentar manda el mismo texto y, al guardarse, cierra el diálogo.
  fireEvent.click(within(dialog).getByRole("button", { name: strings.errors.retry }));
  await screen.findByText(saved.text);
  expect(screen.queryByRole("alertdialog")).toBeNull();
  expect(put).toHaveBeenCalledTimes(2);
  expect(put).toHaveBeenLastCalledWith("/annual-vision", {
    body: { year: 2026, text: saved.text },
  });
  expect(screen.getByText("Actualizada el 17 de diciembre")).toBeTruthy();
});

it("avisa cuando corresponde renovar y oculta el aviso al guardar", async () => {
  getCurrent.mockResolvedValueOnce({
    data: { ...empty, renewal_due: true },
    response: new Response(),
  });
  put.mockResolvedValueOnce({ data: saved, response: new Response() });
  show();

  const notice = await findStatusWith(`${t.renewalDue} ${t.renew}`);
  const link = within(notice).getByRole("link", { name: t.renew });
  const editor = screen.getByRole("textbox");
  expect(link.getAttribute("href")).toBe(`#${editor.id}`);
  fireEvent.change(editor, { target: { value: saved.text } });
  expect(screen.getByText(t.renewalDue)).toBeTruthy();
  click(t.save);

  await screen.findByText(saved.text);
  expect(screen.queryByText(t.renewalDue)).toBeNull();
  expect(screen.queryByRole("link", { name: t.renew })).toBeNull();
});

it("permite cancelar y editar desde la visión guardada", async () => {
  getCurrent.mockResolvedValueOnce({ data: saved, response: new Response() });
  const text = "Volver a correr";
  put.mockResolvedValueOnce({ data: { ...saved, text }, response: new Response() });
  show();
  await screen.findByText(saved.text);
  click(t.edit);
  fireEvent.change(screen.getByRole("textbox"), { target: { value: text } });
  click(t.cancel);
  expect(put).not.toHaveBeenCalled();
  click(t.edit);
  fireEvent.change(screen.getByDisplayValue(saved.text), { target: { value: text } });
  click(t.update);
  await screen.findByText(text);
  expect(put).toHaveBeenCalledWith("/annual-vision", { body: { year: 2026, text } });
});

it("no confunde una carga fallida con una visión vacía: cae en ErrorView y Reintentar la recupera", async () => {
  vi.spyOn(console, "error").mockImplementation(() => undefined);
  getCurrent
    .mockRejectedValueOnce(new Error("red"))
    .mockResolvedValueOnce({ data: saved, response: new Response() });
  renderLoadFailure(<AnnualVisionPage />);
  await screen.findByRole("heading", { name: strings.errors.view.title });
  expect(screen.queryByRole("textbox")).toBeNull();
  click(strings.errors.retry);
  await screen.findByText(saved.text);
});

it("lista los años guardados y permite leerlos durante la edición de la visión vigente", async () => {
  getCurrent.mockResolvedValueOnce({ data: saved, response: new Response() });
  getHistory.mockResolvedValueOnce({
    data: [
      { year: 2025, text: "Visión reciente\nSegunda línea" },
      { year: 2022, text: "Visión anterior" },
    ],
    response: new Response(),
  });
  show();

  await screen.findByText(saved.text);
  const history = screen.getByRole("region", { name: t.history.title });
  const recent = await within(history).findByText("2025");
  const older = within(history).getByText("2022");
  expect(
    within(history)
      .getAllByRole("listitem")
      .map((item) => item.querySelector("summary")),
  ).toEqual([recent, older]);
  expect(recent.closest("details")).toHaveProperty("open", false);
  click(t.edit);
  const draft = screen.getByRole("textbox");
  fireEvent.change(draft, { target: { value: "Mi borrador" } });

  fireEvent.click(recent);
  expect(recent.closest("details")).toHaveProperty("open", true);
  expect(recent.closest("details")?.querySelector("p")?.textContent).toBe(
    "Visión reciente\nSegunda línea",
  );
  fireEvent.click(older);
  expect(older.closest("details")).toHaveProperty("open", true);
  expect(within(history).getByText("Visión anterior")).toBeTruthy();
  expect(within(history).queryByRole("textbox")).toBeNull();
  expect(within(history).queryByRole("button", { name: t.edit })).toBeNull();
  expect(screen.getByDisplayValue("Mi borrador")).toBe(draft);
  expect(put).not.toHaveBeenCalled();
});

it("muestra el historial vacío aunque ya haya una visión vigente", async () => {
  getCurrent.mockResolvedValueOnce({ data: saved, response: new Response() });
  show();
  await screen.findByText(saved.text);
  const history = screen.getByRole("region", { name: t.history.title });
  expect(await within(history).findByText(t.history.empty)).toBeTruthy();
  expect(within(history).queryByRole("list")).toBeNull();
});

it("reintenta un historial fallido sin salir del editor vigente", async () => {
  getCurrent.mockResolvedValueOnce({ data: empty, response: new Response() });
  getHistory.mockRejectedValueOnce(new Error("red"));
  renderLoadFailure(<AnnualVisionPage />);

  const history = screen.getByRole("region", { name: t.history.title });
  await within(history).findByRole("alert");
  const draft = await screen.findByRole("textbox");
  fireEvent.change(draft, { target: { value: "Una visión nueva" } });
  fireEvent.click(within(history).getByRole("button", { name: t.retry }));
  await within(history).findByText(t.history.empty);
  expect(screen.getByDisplayValue("Una visión nueva")).toBe(draft);
  expect(getCurrent).toHaveBeenCalledTimes(1);
  expect(getHistory).toHaveBeenCalledTimes(2);
});

it("mientras llega la visión muestra el esqueleto", async () => {
  getCurrent.mockReturnValueOnce(new Promise<never>(() => undefined));
  show();
  expect(await findStatusWith(t.loading)).toBeTruthy();
  expect(screen.queryByRole("textbox")).toBeNull();
});
