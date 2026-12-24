import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor } from "@testing-library/react";
import { MemoryRouter } from "react-router";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { api } from "../../api/client";
import { strings } from "../../shared/lib/i18n";
import { throwOnLoadFailure } from "../../state/queryClient";
import { GuidePage } from "./GuidePage";

vi.mock("../../api/client", () => ({ api: { GET: vi.fn() } }));

const t = strings.guide;
const get = vi.mocked(api.GET);
const OWN = "https://notebooklm.example.test/cuaderno";
const BUILD = "https://example.test/guia";

const serve = (notebooklmUrl: string | null) => {
  get.mockResolvedValue({
    data: { notebooklm_url: notebooklmUrl } as never,
    response: new Response(),
  });
};

function show() {
  // Como en la app: sin OPTIONAL, un fallo de la configuración tiraría toda la página.
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false, throwOnError: throwOnLoadFailure } },
  });
  render(
    <QueryClientProvider client={client}>
      <MemoryRouter>
        <GuidePage />
      </MemoryRouter>
    </QueryClientProvider>,
  );
  return client;
}

const link = (name: string) => screen.findByRole("link", { name: `${name} ${t.newTab}` });

describe("GuidePage", () => {
  beforeEach(() => {
    get.mockReset();
    vi.stubEnv("VITE_GUIDE_URL", "");
  });

  afterEach(() => {
    vi.unstubAllEnvs();
  });

  it("explica la app y P.A.R.A., con el foco en el título", () => {
    serve(null);
    show();

    const title = screen.getByRole("heading", { level: 1, name: "Guía Kaizen Gaucho" });
    expect(document.activeElement).toBe(title);
    expect(title.querySelector(".brand-mark")?.getAttribute("aria-hidden")).toBe("true");
    expect(screen.getByText(t.tagline)).toBeTruthy();
    expect(screen.getByText(t.idea)).toBeTruthy();
    expect(screen.getByText(t.kaizenKanji).getAttribute("lang")).toBe("ja");
    expect(screen.getByText(t.kaizenDetail)).toBeTruthy();
    expect(screen.getByText(t.gauchoDetail)).toBeTruthy();
    expect(
      screen.getByRole("heading", { level: 2, name: strings.learning.guide.title }),
    ).toBeTruthy();
    expect(screen.getAllByRole("heading", { level: 3 })).toHaveLength(4);
    expect(screen.getByText(strings.learning.guide.helpLead)).toBeTruthy();
  });

  it.each([
    ["", "sin guía del build"],
    [BUILD, "antes que la del build"],
  ])("el enlace propio gana (%s: %s) y abre en otra pestaña", async (build) => {
    vi.stubEnv("VITE_GUIDE_URL", build);
    serve(OWN);
    show();

    const own = await link(t.openOwn);
    expect(own.getAttribute("href")).toBe(OWN);
    expect(own.getAttribute("target")).toBe("_blank");
    expect(own.getAttribute("rel")).toBe("noopener noreferrer");
    expect(screen.getByText(t.ownIntro)).toBeTruthy();
  });

  it.each([
    ["nulo", null],
    ["vacío", ""],
    ["http, no https", "http://notebooklm.example.test/cuaderno"],
    ["texto que no es URL", "no es una URL"],
    ["javascript:", "javascript:alert(1)"],
  ])("sin enlace propio válido (%s) usa la guía del build", async (_caso, url) => {
    vi.stubEnv("VITE_GUIDE_URL", BUILD);
    serve(url);
    show();

    expect((await link(t.openDefault)).getAttribute("href")).toBe(BUILD);
    expect(screen.queryByText(t.ownIntro)).toBeNull();
  });

  it.each([
    ["ausente", undefined],
    ["solo espacios", "   "],
  ])("sin ningún enlace (variable %s) invita a cargarlo", async (_caso, value) => {
    vi.stubEnv("VITE_GUIDE_URL", value);
    serve(null);
    show();

    const settings = await screen.findByRole("link", { name: strings.shell.settings });
    expect(settings.getAttribute("href")).toBe("/configuracion");
    expect(settings.parentElement?.textContent).toBe(`${t.noLink} ${strings.shell.settings}.`);
  });

  it("mientras carga no dice nada sobre el enlace", () => {
    vi.stubEnv("VITE_GUIDE_URL", BUILD);
    get.mockReturnValue(new Promise(() => undefined));
    show();

    expect(screen.queryByRole("heading", { name: t.linkTitle })).toBeNull();
    expect(screen.queryByRole("link", { name: new RegExp(t.openDefault) })).toBeNull();
  });

  it("muestra los cinco pasos en orden, cada sección enlazada", () => {
    serve(null);
    show();

    const heading = screen.getByRole("heading", { level: 2, name: "Cómo usar la app" });
    const steps = [...(heading.parentElement?.querySelectorAll("ol > li") ?? [])];
    expect(steps.map((step) => step.textContent)).toEqual([
      "Capturá en el Inbox todo lo que tengas en la cabeza.",
      "Decidí qué es cada cosa: una acción, un proyecto, un recordatorio, una lectura o una nota.",
      "Elegí en Hoy lo más importante del día.",
      "Avanzá desde el Kanban, según el contexto en el que estés.",
      "Revisá cada semana qué quedó pendiente y ajustá el rumbo.",
    ]);
    expect(
      steps.map((step) => {
        const anchor = step.querySelector("a");
        return anchor && [anchor.textContent, anchor.getAttribute("href")];
      }),
    ).toEqual([
      ["Inbox", "/"],
      null,
      ["Hoy", "/hoy"],
      ["Kanban", "/kanban"],
      ["cada semana", "/revision"],
    ]);
  });

  it.each([
    ["sin guía del build", ""],
    ["con guía del build", BUILD],
  ])(
    "si falla la configuración (%s) queda la página, sin la sección del enlace",
    async (_caso, build) => {
      vi.stubEnv("VITE_GUIDE_URL", build);
      get.mockResolvedValue({
        data: undefined,
        error: undefined,
        response: new Response(null, { status: 500 }),
      } as never);
      const client = show();

      await waitFor(() => {
        expect(client.getQueryState(["settings"])?.status).toBe("error");
      });
      expect(screen.getByText(t.idea)).toBeTruthy();
      expect(screen.queryByRole("heading", { name: t.linkTitle })).toBeNull();
    },
  );
});
