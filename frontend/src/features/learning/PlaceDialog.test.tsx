import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { MemoryRouter, Route, Routes } from "react-router";
import { beforeEach, expect, it, vi } from "vitest";
import { api } from "../../api/client";
import type { components } from "../../api/generated/schema";
import { strings } from "../../shared/lib/i18n";
import { ErrorDialogProvider } from "../../shared/ui/ErrorDialog";
import { throwOnLoadFailure } from "../../state/queryClient";
import { DeleteProjectDialog } from "../projects/DeleteProjectDialog";
import { useChangeArea } from "../planning/areaQueries";
import { useDeleteProject, useEditProject } from "../projects/queries";
import type { Note } from "./noteQueries";
import { NotesPage } from "./NotesPage";
import { ResourceDetailPage } from "./ResourceDetailPage";
import { ResourcesPage } from "./ResourcesPage";
import { useRemoveResource, useSaveResource } from "./resourceQueries";

vi.mock("../../api/client", () => ({
  api: { GET: vi.fn(), POST: vi.fn(), PUT: vi.fn(), DELETE: vi.fn() },
}));

const t = strings.notes;
const p = t.place;
type Place = Note["place"];

function note(id: string, title: string, place: Partial<Place> = {}): Note {
  return {
    id,
    title,
    url: "",
    author: "",
    comment: "",
    rating: null,
    place: { type: "unfiled", id: null, name: null, ...place },
    pending: false,
  };
}

const suelta = note("1", "Suelta");
const enProyecto = note("2", "Lista", { type: "project", id: "cerrado", name: "Mudanza" });
const enArea = note("3", "Rutina", { type: "area", id: "a1", name: "Salud" });
const enRecurso = note("4", "Tiempos", { type: "resource", id: "r1", name: "Cocina" });
const archivada = note("5", "Vieja", { type: "archive", id: "p1", name: "Huerta" });
const archivadaSuelta = note("6", "Otra", { type: "archive" });
const all = [suelta, enProyecto, enArea, enRecurso, archivada, archivadaSuelta];

const cocina = { id: "r1", name: "Cocina", description: "", archived: false };
const archivado = { id: "r2", name: "Idiomas", description: "", archived: true };

let server: {
  notes: Note[];
  projects: Record<string, { id: string; title: string }[]>;
  areas: { id: string; name: string; emoji: string }[] | undefined;
  resources: (typeof cocina)[];
};

beforeEach(() => {
  vi.resetAllMocks();
  server = {
    notes: all,
    projects: { active: [{ id: "p1", title: "Huerta" }], paused: [], future: [] },
    areas: [{ id: "a1", name: "Salud", emoji: "" }],
    resources: [cocina, archivado],
  };
  vi.mocked(api.GET).mockImplementation(((
    path: string,
    init?: { params?: { query?: { status?: string } } },
  ) => {
    const data =
      path === "/notes"
        ? { notes: server.notes }
        : path === "/projects"
          ? { projects: server.projects[init?.params?.query?.status ?? ""] }
          : path === "/areas"
            ? server.areas && { areas: server.areas, emojis: [] }
            : { resources: server.resources };
    return Promise.resolve({ data, response: new Response(null, { status: data ? 200 : 500 }) });
  }) as never);
});

function newClient() {
  return new QueryClient({
    defaultOptions: { queries: { retry: false, throwOnError: throwOnLoadFailure } },
  });
}

function show(path = "/", client = newClient()) {
  render(
    <QueryClientProvider client={client}>
      <ErrorDialogProvider>
        <MemoryRouter initialEntries={[path]}>
          <Routes>
            <Route path="/" element={<NotesPage />} />
            <Route path="/recursos" element={<ResourcesPage />} />
            <Route path="/recursos/:id" element={<ResourceDetailPage />} />
          </Routes>
        </MemoryRouter>
      </ErrorDialogProvider>
    </QueryClientProvider>,
  );
  return client;
}

const reply = (data: unknown, status = 200) =>
  ({ data, response: new Response(null, { status }) }) as never;
const button = (name: string) => screen.getByRole("button", { name });
const radio = (name: string) => screen.getByRole<HTMLInputElement>("radio", { name });
const select = (name: string) => screen.findByRole<HTMLSelectElement>("combobox", { name });
const options = (element: HTMLSelectElement) => [...element.options].map((o) => o.textContent);
const save = () => {
  fireEvent.click(button(p.save));
};
const closed = () =>
  waitFor(() => {
    expect(screen.queryByRole("dialog")).toBeNull();
  });
const heading = () => screen.getByRole("heading", { level: 1 });

async function open(name: string) {
  const opener = await screen.findByRole("button", { name });
  opener.focus();
  fireEvent.click(opener);
  return screen.getByRole("dialog", { name: p.title });
}

it("muestra el lugar de cada nota y filtra con cuentas y aviso de vacío", async () => {
  show();
  const group = within(await screen.findByRole("group", { name: t.filterLabel }));
  expect(group.getAllByRole("button").map((b) => b.textContent)).toEqual([
    "Todas 6",
    "Sin clasificar 1",
    "Proyectos 1",
    "Áreas 1",
    "Recursos 1",
    "Archivo 2",
  ]);
  for (const text of [
    "Proyecto · Mudanza",
    "Área · Salud",
    "Recurso · Cocina",
    "Archivo · antes en Huerta",
  ])
    expect(screen.getByText(text).querySelector("svg")).toBeTruthy();
  expect(document.querySelectorAll(".note-place")).toHaveLength(5);
  expect(button(p.chooseFor("Suelta")).textContent).toBe("");
  expect(button(p.changeFor("Lista")).textContent).toBe("");
  expect(button(p.changeFor("Lista")).dataset.tooltip).toBe(p.change);
  expect(button(p.chooseFor("Suelta")).dataset.tooltip).toBe(p.choose);
  fireEvent.click(button("Áreas 1"));
  expect(screen.getAllByRole("listitem")).toHaveLength(1);
});

it("cada filtro sin resultados tiene su texto", async () => {
  server.notes = [suelta];
  show();
  for (const [name, type] of [
    ["Proyectos 0", "project"],
    ["Áreas 0", "area"],
    ["Recursos 0", "resource"],
    ["Archivo 0", "archive"],
  ] as const) {
    fireEvent.click(await screen.findByRole("button", { name }));
    expect(screen.getByText(t.noResults[type])).toBeTruthy();
  }
});

it("ofrece los lugares en orden, sin ninguno marcado en una nota sin clasificar", async () => {
  show();
  await open(p.chooseFor("Suelta"));
  const radios = screen.getAllByRole<HTMLInputElement>("radio");
  expect(radios.map((r) => r.value)).toEqual(["project", "area", "resource", "archive", "unfiled"]);
  expect(radios.some((r) => r.checked)).toBe(false);
  expect(screen.queryByRole("combobox")).toBeNull();
  expect(screen.queryByText(p.current)).toBeNull();
  expect(button(p.save)).toHaveProperty("disabled", true);
  expect(document.activeElement).toBe(radios[0]);
  for (const question of Object.values(p.questions))
    expect(screen.getByText(question)).toBeTruthy();
});

it("sin elegir del select avisa, lo asocia y le da el foco", async () => {
  show();
  await open(p.chooseFor("Suelta"));
  fireEvent.click(radio(p.names.resource));
  const list = await select(p.names.resource);
  expect(options(list)).toEqual([p.pick.resource, "Cocina"]);
  save();
  expect(screen.getByRole("alert").textContent).toBe(p.required.resource);
  expect(list.getAttribute("aria-describedby")).toBe(screen.getByRole("alert").id);
  expect(list.getAttribute("aria-invalid")).toBe("true");
  expect(document.activeElement).toBe(list);
  expect(api.PUT).not.toHaveBeenCalled();
});

it("elige un recurso, actualiza la lista, lo anuncia y devuelve el foco al botón", async () => {
  show();
  await open(p.chooseFor("Suelta"));
  fireEvent.click(radio(p.names.resource));
  fireEvent.change(await select(p.names.resource), { target: { value: "r1" } });
  const saved = { ...suelta, place: { type: "resource", id: "r1", name: "Cocina" } };
  vi.mocked(api.PUT).mockResolvedValueOnce(reply(saved));
  save();
  await closed();
  expect(api.PUT).toHaveBeenCalledWith("/notes/{id}/place", {
    params: { path: { id: "1" } },
    body: { type: "resource", id: "r1" },
  });
  expect(
    screen.getByText(p.moved("Suelta", "Recurso · Cocina")).closest('[role="status"]'),
  ).toBeTruthy();
  await screen.findByRole("button", { name: p.changeFor("Suelta") });
  expect(document.activeElement).toBe(button(p.changeFor("Suelta")));
});

it("vuelve a sin clasificar y, si la fila sale del filtro, el foco va al título", async () => {
  show();
  fireEvent.click(await screen.findByRole("button", { name: "Áreas 1" }));
  await open(p.changeFor("Rutina"));
  expect(radio(p.names.area).checked).toBe(true);
  expect((await select(p.names.area)).value).toBe("a1");
  fireEvent.click(radio(p.unfiled));
  vi.mocked(api.PUT).mockResolvedValueOnce(
    reply({ ...enArea, place: { type: "unfiled", id: null, name: null } }),
  );
  save();
  await screen.findByText(t.noResults.area);
  expect(api.PUT).toHaveBeenCalledWith("/notes/{id}/place", {
    params: { path: { id: "3" } },
    body: { type: "unfiled" },
  });
  expect(screen.getByText(p.cleared("Rutina"))).toBeTruthy();
  await waitFor(() => {
    expect(document.activeElement).toBe(heading());
  });
});

it("archivar avisa de dónde sale y deja la marca de Archivo", async () => {
  show();
  await open(p.changeFor("Lista"));
  expect(screen.getByText(p.current).textContent).toContain("Proyecto · Mudanza");
  fireEvent.click(radio(p.names.archive));
  expect(screen.getByText(p.leaves("Mudanza"))).toBeTruthy();
  vi.mocked(api.PUT).mockResolvedValueOnce(
    reply({ ...enProyecto, place: { ...enProyecto.place, type: "archive" } }),
  );
  save();
  await closed();
  expect(await screen.findByText(p.archivedFrom("Mudanza"))).toBeTruthy();
});

it("no ofrece proyectos cerrados, salvo el actual de la nota", async () => {
  show();
  await open(p.changeFor("Lista"));
  const list = await select(p.names.project);
  await waitFor(() => {
    expect(list.value).toBe("cerrado");
  });
  expect(options(list)).toEqual([p.pick.project, "Huerta", "Mudanza"]);
  expect(
    vi.mocked(api.GET).mock.calls.filter((call) => String(call[0]) === "/projects"),
  ).toHaveLength(3);
});

it("sin lugares de un tipo lo dice, sin select; si la lista falla ofrece reintentar", async () => {
  server.resources = [archivado];
  server.areas = undefined;
  show();
  await open(p.chooseFor("Suelta"));
  fireEvent.click(radio(p.names.resource));
  expect(await screen.findByText(p.none.resource)).toBeTruthy();
  expect(screen.queryByRole("combobox")).toBeNull();
  fireEvent.click(radio(p.names.area));
  expect((await screen.findByRole("alert")).textContent).toBe(p.loadError.area);
  server.areas = [{ id: "a1", name: "Salud", emoji: "" }];
  fireEvent.click(button(strings.errors.retry));
  expect(document.activeElement).toBe(radio(p.names.area));
  expect(await select(p.names.area)).toBeTruthy();
});

it("si el lugar actual ya no existe, deja de nombrarlo", async () => {
  show();
  const dialog = await open(p.changeFor("Tiempos"));
  await select(p.names.resource);
  server.resources = [];
  vi.mocked(api.PUT).mockResolvedValueOnce({
    error: { errors: [{ field: "id", message: "Ese lugar no está disponible." }] },
    response: new Response(null, { status: 422 }),
  });
  save();
  await within(dialog).findByRole("alert");
  fireEvent.click(radio(p.names.archive));
  expect(within(dialog).queryByText(/Cocina/)).toBeNull();
});

it("crear una nota con otro filtro vuelve a Todas, donde se la va a ver", async () => {
  show();
  fireEvent.click(await screen.findByRole("button", { name: "Archivo 2" }));
  fireEvent.click(button(t.add));
  expect(screen.getByText("Suelta")).toBeTruthy();
});

it("un 404 lo avisa y no deja volver a enviar", async () => {
  show();
  const dialog = await open(p.chooseFor("Suelta"));
  fireEvent.click(radio(p.names.archive));
  vi.mocked(api.PUT).mockResolvedValueOnce(reply(undefined, 404));
  save();
  expect((await within(dialog).findByRole("alert")).textContent).toBe(t.missing);
  expect(button(p.save)).toHaveProperty("disabled", true);
});

it("un 422 en id muestra el motivo y vuelve a pedir la lista", async () => {
  show();
  const dialog = await open(p.chooseFor("Suelta"));
  fireEvent.click(radio(p.names.resource));
  fireEvent.change(await select(p.names.resource), { target: { value: "r1" } });
  server.resources = [{ ...cocina, id: "r3", name: "Huerta" }];
  vi.mocked(api.PUT).mockResolvedValueOnce({
    error: { errors: [{ field: "id", message: "Ese recurso no existe." }] },
    response: new Response(null, { status: 422 }),
  });
  save();
  expect((await within(dialog).findByRole("alert")).textContent).toBe("Ese recurso no existe.");
  const list = await select(p.names.resource);
  await waitFor(() => {
    expect(options(list)).toEqual([p.pick.resource, "Huerta"]);
  });
  expect(list.value).toBe("");
});

it("un 500 abre el diálogo de error y conserva lo elegido para reintentar", async () => {
  show();
  await open(p.chooseFor("Suelta"));
  fireEvent.click(radio(p.names.project));
  const list = await select(p.names.project);
  fireEvent.change(list, { target: { value: "p1" } });
  vi.mocked(api.PUT).mockResolvedValueOnce(reply(undefined, 500));
  save();
  const failed = await screen.findByRole("alertdialog");
  expect(within(failed).getByText(p.saveError)).toBeTruthy();
  expect(radio(p.names.project).checked).toBe(true);
  expect(list.value).toBe("p1");
});

it("las tarjetas de recursos cuentan sus notas", async () => {
  server.resources = [cocina, { ...cocina, id: "r3", name: "Fotografía" }];
  show("/recursos");
  expect(await screen.findByRole("link", { name: /Cocina.*1 nota/ })).toBeTruthy();
  expect(screen.getByRole("link", { name: /Fotografía.*Sin notas/ })).toBeTruthy();
});

it("el detalle del recurso lista sus notas y, al sacar la última, el foco va al título", async () => {
  show("/recursos/r1");
  expect(await screen.findByRole("heading", { level: 2, name: t.heading(1) })).toBeTruthy();
  expect(screen.getByText("Tiempos")).toBeTruthy();
  await open(p.changeFor("Tiempos"));
  fireEvent.click(radio(p.unfiled));
  vi.mocked(api.PUT).mockResolvedValueOnce(
    reply({ ...enRecurso, place: { type: "unfiled", id: null, name: null } }),
  );
  save();
  await waitFor(() => {
    expect(screen.queryByRole("heading", { level: 2 })).toBeNull();
  });
  expect(screen.getByText(p.cleared("Tiempos"))).toBeTruthy();
  await waitFor(() => {
    expect(document.activeElement).toBe(heading());
  });
});

it("eliminar un recurso con notas avisa cuántas vuelven a Sin clasificar", async () => {
  server.notes = [enRecurso, { ...enRecurso, id: "7" }];
  show("/recursos/r1");
  await screen.findByRole("heading", { level: 2, name: t.heading(2) });
  fireEvent.click(button(strings.learning.options));
  fireEvent.click(button(strings.learning.remove));
  expect(screen.getByRole("dialog").textContent).toContain(
    `${t.kept(2)} ${strings.learning.removeConsequence}`,
  );
});

it("eliminar un proyecto con notas avisa cuántas vuelven a Sin clasificar", async () => {
  server.notes = [enProyecto, archivada];
  render(
    <QueryClientProvider client={newClient()}>
      <ErrorDialogProvider>
        <DeleteProjectDialog
          project={{ id: "cerrado", title: "Mudanza" } as components["schemas"]["ProjectDetail"]}
          returnFocusTo={{ current: null }}
          onDeleted={vi.fn()}
          onClose={vi.fn()}
        />
      </ErrorDialogProvider>
    </QueryClientProvider>,
  );
  expect(await screen.findByText(t.kept(1), { exact: false })).toBeTruthy();
});

it.each([
  ["eliminar un proyecto", () => useDeleteProject("p1"), undefined],
  ["renombrar un proyecto", () => useEditProject("p1"), { title: "a", description: null }],
  ["eliminar un área", () => useChangeArea(), { id: "a1", remove: true }],
  ["renombrar un área", () => useChangeArea(), { id: "a1", body: {} }],
  ["eliminar un recurso", () => useRemoveResource(), "r1"],
  ["renombrar un recurso", () => useSaveResource(), { id: "r1", body: {} }],
])("%s deja viejas las notas", async (_, useAction, variables) => {
  const done = { data: {}, response: new Response() } as never;
  vi.mocked(api.PUT).mockResolvedValue(done);
  vi.mocked(api.DELETE).mockResolvedValue(done);
  const client = newClient();
  client.setQueryData(["notes"], { notes: [] });
  function Run() {
    const action = useAction() as { mutate: (input: unknown) => void };
    return (
      <button
        type="button"
        onClick={() => {
          action.mutate(variables);
        }}
      >
        go
      </button>
    );
  }
  render(
    <QueryClientProvider client={client}>
      <Run />
    </QueryClientProvider>,
  );
  fireEvent.click(button("go"));
  await waitFor(() => {
    expect(client.getQueryState(["notes"])?.isInvalidated).toBe(true);
  });
});
