import { afterEach, describe, expect, it, vi } from "vitest";
import { HttpError } from "../../features/inbox/queries";
import { problemError } from "../../features/kanban/queries";
import { classifyError, type ErrorDisplay, type ErrorKind } from "./classifyError";
import { strings } from "./i18n";

describe("classifyError", () => {
  afterEach(() => {
    vi.restoreAllMocks();
  });

  it.each<[string, unknown, ErrorKind, ErrorDisplay, boolean]>([
    ["400", new HttpError(400), "validation", "form", false],
    ["422", new HttpError(422), "validation", "form", false],
    ["413 (el texto es demasiado largo)", new HttpError(413), "validation", "form", false],
    ["401", new HttpError(401), "unauthorized", "warning", false],
    ["403", new HttpError(403), "forbidden", "modal", false],
    ["404", new HttpError(404), "not-found", "form", false],
    ["409", new HttpError(409), "conflict", "form", false],
    ["429", new HttpError(429), "rate-limited", "warning", false],
    ["500", new HttpError(500), "server", "modal", true],
    ["503", new HttpError(503), "server", "modal", true],
    ["599", new HttpError(599), "server", "modal", true],
    ["un código que no mapeamos (418)", new HttpError(418), "unknown", "modal", true],
    ["un 3xx inesperado", new HttpError(302), "unknown", "modal", true],
    [
      "la red caída (fetch rechaza con TypeError)",
      new TypeError("Failed to fetch"),
      "network",
      "modal",
      true,
    ],
    ["un error cualquiera", new RangeError("inesperado"), "unknown", "modal", true],
    ["algo que no es un Error", "texto", "unknown", "modal", true],
    ["undefined", undefined, "unknown", "modal", true],
  ])("%s", (_, error, kind, display, retryable) => {
    expect(classifyError(error)).toMatchObject({ kind, display, retryable });
  });

  it("sin red en el navegador, cualquier error que no vino del servidor es de red", () => {
    vi.spyOn(navigator, "onLine", "get").mockReturnValue(false);

    expect(classifyError(new RangeError("inesperado")).kind).toBe("network");
    // Un HttpError sí llegó del servidor: manda su código.
    expect(classifyError(new HttpError(500)).kind).toBe("server");
  });

  it("reusa problemError: el estado del problem+json decide, no el cuerpo", () => {
    const error = problemError(422, {
      type: "https://kaicho.jocasforge.com.ar/problems/validation-error",
      title: "Problem",
      status: 422,
      code: "validation-error",
      errors: [{ field: "name", message: "Muy largo" }],
    });

    expect(classifyError(error)).toMatchObject({ kind: "validation", display: "form" });
    expect(classifyError(problemError(502, undefined)).kind).toBe("server");
  });

  it("cada tipo tiene un texto común, y el de sesión vencida es el de /login", () => {
    const kinds = [400, 401, 403, 404, 409, 429, 500].map((status) =>
      classifyError(new HttpError(status)),
    );

    for (const { message } of [...kinds, classifyError(new TypeError("x")), classifyError(null)]) {
      expect(message).not.toBe("");
    }
    expect(classifyError(new HttpError(401)).message).toBe(strings.session.expired);
  });
});
