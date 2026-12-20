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
const put = vi.mocked(api.PUT);
const t = strings.planning;
const empty = { year: 2026, text: "", renewal_due: false };
const saved = { ...empty, text: "Más tiempo en familia", updated_on: "2026-12-17" };
beforeEach(() => {
  vi.resetAllMocks();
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
  get.mockResolvedValueOnce({ data: empty, response: new Response() });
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
  get.mockResolvedValueOnce({ data: { ...empty, renewal_due: true }, response: new Response() });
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
  get.mockResolvedValueOnce({ data: saved, response: new Response() });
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
  get
    .mockRejectedValueOnce(new Error("red"))
    .mockResolvedValueOnce({ data: saved, response: new Response() });
  renderLoadFailure(<AnnualVisionPage />);
  await screen.findByRole("heading", { name: strings.errors.view.title });
  expect(screen.queryByRole("textbox")).toBeNull();
  click(strings.errors.retry);
  await screen.findByText(saved.text);
});

it("mientras llega la visión muestra el esqueleto", async () => {
  get.mockReturnValueOnce(new Promise<never>(() => undefined));
  show();
  expect(await findStatusWith(t.loading)).toBeTruthy();
  expect(screen.queryByRole("textbox")).toBeNull();
});
