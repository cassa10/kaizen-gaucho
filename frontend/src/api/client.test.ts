import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { api, authFetch, refreshAccessToken } from "./client";
import { endSession, getSession, setSession, startSession } from "../state/session";
import { queryClient } from "../state/queryClient";

const ORIGIN = globalThis.location.origin;
const REFRESH_URL = `${ORIGIN}/api/v1/auth/refresh`;
const ME_URL = `${ORIGIN}/api/v1/me`;

const tokens = { access_token: "token-1", token_type: "Bearer", expires_in: 900 } as const;
const problem = {
  type: "https://kaicho.jocasforge.com.ar/problems/invalid-token",
  title: "Unauthorized",
  status: 401,
  code: "invalid-token",
};
const me = {
  id: "0195f6a0-0000-7000-8000-000000000001",
  email: "usuario@example.com",
  display_name: "Usuaria de prueba",
  role: "member",
  timezone: "America/Argentina/Buenos_Aires",
} as const;

const fetchMock = vi.fn<(request: Request) => Promise<Response>>();

function jsonResponse(status: number, body: unknown): Response {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json" },
  });
}

function signedIn(accessToken: string, expiresAt = Date.now() + 900_000): void {
  setSession({ status: "authenticated", accessToken, expiresAt });
}

beforeEach(() => {
  fetchMock.mockReset();
  vi.stubGlobal("fetch", fetchMock);
  setSession({ status: "loading" });
});

afterEach(() => {
  vi.unstubAllGlobals();
});

describe("plazo de un envío", () => {
  afterEach(() => {
    vi.restoreAllMocks();
  });

  it("corta la escritura inicial sin repetirla y descarta un 401 tardío", async () => {
    signedIn("actual");
    const timer = new AbortController();
    vi.spyOn(AbortSignal, "timeout").mockReturnValueOnce(timer.signal);
    let finish!: (response: Response) => void;
    fetchMock.mockReturnValueOnce(
      new Promise<Response>((resolve) => {
        finish = resolve;
      }),
    );
    const pending = api.POST("/inbox-items", { body: { title: "Borrador" } });
    await vi.waitFor(() => {
      expect(fetchMock).toHaveBeenCalledTimes(1);
    });
    timer.abort(new DOMException("", "TimeoutError"));
    await expect(pending).rejects.toMatchObject({ name: "TimeoutError" });
    expect(fetchMock.mock.calls[0][0].signal.aborted).toBe(true);
    finish(jsonResponse(401, problem));
    await new Promise((resolve) => setTimeout(resolve, 0));
    expect(fetchMock).toHaveBeenCalledTimes(1);
  });

  it("deja de esperar el refresh compartido sin cancelarlo ni enviar el POST al volver", async () => {
    signedIn("anterior", Date.now() + 3000);
    const timer = new AbortController();
    vi.spyOn(AbortSignal, "timeout").mockReturnValueOnce(timer.signal);
    let finish!: (response: Response) => void;
    fetchMock.mockReturnValueOnce(
      new Promise<Response>((resolve) => {
        finish = resolve;
      }),
    );
    const pending = api.POST("/inbox-items", { body: { title: "Borrador" } });
    await vi.waitFor(() => {
      expect(fetchMock).toHaveBeenCalledTimes(1);
    });
    const refresh = refreshAccessToken();
    expect(fetchMock.mock.calls[0][0].url).toBe(REFRESH_URL);
    timer.abort(new DOMException("", "TimeoutError"));
    await expect(pending).rejects.toMatchObject({ name: "TimeoutError" });
    expect(fetchMock.mock.calls[0][0].signal.aborted).toBe(false);
    finish(jsonResponse(200, tokens));
    expect(await refresh).toBe(true);
    expect(fetchMock).toHaveBeenCalledTimes(1);
  });
});

describe("refreshAccessToken", () => {
  it("hace un solo POST aunque lo pidan varias llamadas a la vez", async () => {
    fetchMock.mockResolvedValue(jsonResponse(200, tokens));

    const results = await Promise.all([
      refreshAccessToken(),
      refreshAccessToken(),
      refreshAccessToken(),
    ]);

    expect(results).toEqual([true, true, true]);
    expect(fetchMock).toHaveBeenCalledTimes(1);
    expect(getSession()).toMatchObject({ status: "authenticated", accessToken: "token-1" });
  });

  it("manda Content-Type application/json y cuerpo {} para rotar la cookie", async () => {
    fetchMock.mockResolvedValue(jsonResponse(200, tokens));

    await refreshAccessToken();

    const request = fetchMock.mock.calls[0][0];
    expect(request.url).toBe(REFRESH_URL);
    expect(request.method).toBe("POST");
    expect(request.headers.get("Content-Type")).toBe("application/json");
    expect(request.credentials).toBe("same-origin");
    expect(await request.text()).toBe("{}");
  });

  it("si el refresh responde 401, cierra la sesión sin marcarla como vencida", async () => {
    fetchMock.mockResolvedValue(jsonResponse(401, problem));

    expect(await refreshAccessToken()).toBe(false);
    expect(getSession()).toEqual({ status: "anonymous" });
  });

  it("si el refresh responde 401 con una sesión abierta, la marca como vencida", async () => {
    signedIn("token-viejo");
    fetchMock.mockResolvedValue(jsonResponse(401, problem));

    expect(await refreshAccessToken()).toBe(false);
    expect(getSession()).toEqual({ status: "anonymous", expired: true });
  });

  it("un segundo 401 con la sesión ya vencida no borra el aviso de vencida", async () => {
    setSession({ status: "anonymous", expired: true });
    fetchMock.mockResolvedValue(jsonResponse(401, problem));

    await refreshAccessToken();

    expect(getSession()).toEqual({ status: "anonymous", expired: true });
  });

  it("si el refresh responde 401, vacía la caché del usuario anterior", async () => {
    signedIn("token-viejo");
    queryClient.setQueryData(["me"], { display_name: "Usuaria anterior" });
    fetchMock.mockResolvedValue(jsonResponse(401, problem));

    await refreshAccessToken();

    expect(queryClient.getQueryData(["me"])).toBeUndefined();
  });

  it("serializa el refresh con navigator.locks entre pestañas", async () => {
    const request = vi.fn((_name: string, task: () => Promise<boolean>) => task());
    vi.stubGlobal("navigator", { locks: { request } });
    fetchMock.mockResolvedValue(jsonResponse(200, tokens));

    expect(await refreshAccessToken()).toBe(true);
    expect(request.mock.calls[0][0]).toBe("kaizen-refresh");
    expect(fetchMock).toHaveBeenCalledTimes(1);
  });

  it("un corte de red no cierra la sesión", async () => {
    signedIn("token-viejo");
    fetchMock.mockRejectedValueOnce(new TypeError("Failed to fetch"));

    expect(await refreshAccessToken()).toBe(false);
    expect(getSession()).toMatchObject({ status: "authenticated", accessToken: "token-viejo" });
  });

  it.each([429, 500, 503])("si el refresh responde %i, la sesión sigue activa", async (status) => {
    signedIn("token-viejo");
    fetchMock.mockResolvedValueOnce(jsonResponse(status, problem));

    expect(await refreshAccessToken()).toBe(false);
    expect(getSession()).toMatchObject({ status: "authenticated", accessToken: "token-viejo" });
  });

  it("al arrancar, un fallo que no es 401 ofrece reintentar en vez de mandar al login", async () => {
    fetchMock.mockResolvedValueOnce(jsonResponse(503, problem));

    expect(await refreshAccessToken()).toBe(false);
    expect(getSession()).toEqual({ status: "unavailable" });
  });

  it("al arrancar, un corte de red ofrece reintentar en vez de quedar cargando o ir al login", async () => {
    fetchMock.mockRejectedValueOnce(new TypeError("Failed to fetch"));

    expect(await refreshAccessToken()).toBe(false);
    expect(getSession()).toEqual({ status: "unavailable" });
  });

  it("corta un refresh colgado y conserva la sesión", async () => {
    signedIn("token-viejo");
    const controller = new AbortController();
    const timeout = vi.spyOn(AbortSignal, "timeout").mockReturnValueOnce(controller.signal);
    fetchMock.mockImplementationOnce(
      (request) =>
        new Promise<Response>((_resolve, reject) => {
          request.signal.addEventListener("abort", () => {
            reject(new DOMException("Aborted", "AbortError"));
          });
        }),
    );

    const pending = refreshAccessToken();
    await vi.waitFor(() => {
      expect(fetchMock).toHaveBeenCalledTimes(1);
    });
    controller.abort();

    expect(await pending).toBe(false);
    expect(timeout).toHaveBeenCalledWith(20_000);
    expect(getSession()).toMatchObject({ status: "authenticated", accessToken: "token-viejo" });
    timeout.mockRestore();
  });

  it("un refresh que arrancó antes de cerrar sesión no vuelve a autenticar", async () => {
    signedIn("token-viejo");
    let answer: (response: Response) => void = () => undefined;
    fetchMock.mockReturnValueOnce(
      new Promise<Response>((resolve) => {
        answer = resolve;
      }),
    );

    const pending = refreshAccessToken();
    await vi.waitFor(() => {
      expect(fetchMock).toHaveBeenCalledTimes(1);
    });
    endSession();
    answer(jsonResponse(200, tokens));

    expect(await pending).toBe(false);
    expect(getSession()).toEqual({ status: "anonymous" });
  });

  it("un refresh que arrancó antes de un login nuevo no pisa la sesión nueva", async () => {
    signedIn("token-viejo");
    let answer: (response: Response) => void = () => undefined;
    fetchMock.mockReturnValueOnce(
      new Promise<Response>((resolve) => {
        answer = resolve;
      }),
    );

    const pending = refreshAccessToken();
    await vi.waitFor(() => {
      expect(fetchMock).toHaveBeenCalledTimes(1);
    });
    startSession("token-nuevo", 900);
    answer(jsonResponse(401, problem));

    expect(await pending).toBe(false);
    expect(getSession()).toMatchObject({ status: "authenticated", accessToken: "token-nuevo" });
  });

  it("un refresh iniciado antes de cerrar sesión no se reutiliza después de un login", async () => {
    signedIn("token-viejo");
    let answerOld: (response: Response) => void = () => undefined;
    fetchMock.mockReturnValueOnce(
      new Promise<Response>((resolve) => {
        answerOld = resolve;
      }),
    );
    fetchMock.mockResolvedValueOnce(jsonResponse(200, { ...tokens, access_token: "token-nuevo" }));

    const old = refreshAccessToken();
    await vi.waitFor(() => {
      expect(fetchMock).toHaveBeenCalledTimes(1);
    });
    endSession();
    startSession("token-login", 900);

    const current = refreshAccessToken();
    await vi.waitFor(() => {
      expect(fetchMock).toHaveBeenCalledTimes(2);
    });
    answerOld(jsonResponse(200, { ...tokens, access_token: "token-tardio" }));

    expect(await old).toBe(false);
    expect(await current).toBe(true);
    expect(getSession()).toMatchObject({ status: "authenticated", accessToken: "token-nuevo" });
  });

  it("un refresh que esperaba el lock cuando se cerró la sesión no vuelve a autenticar", async () => {
    signedIn("token-viejo");
    let grant: () => void = () => undefined;
    const request = vi.fn(
      (_name: string, task: () => Promise<boolean>) =>
        new Promise<boolean>((resolve) => {
          grant = () => {
            resolve(task());
          };
        }),
    );
    vi.stubGlobal("navigator", { locks: { request } });
    fetchMock.mockResolvedValue(jsonResponse(200, tokens));

    const pending = refreshAccessToken();
    endSession();
    grant();

    expect(await pending).toBe(false);
    expect(getSession()).toEqual({ status: "anonymous" });
  });

  it.each([
    ["rechaza", () => Promise.reject(new TypeError("locks"))],
    [
      "lanza",
      () => {
        throw new TypeError("locks");
      },
    ],
  ])(
    "si navigator.locks %s, la sesión pasa a unavailable en vez de quedar en loading",
    async (_verb, lock) => {
      vi.stubGlobal("navigator", { locks: { request: lock } });

      expect(await refreshAccessToken()).toBe(false);
      expect(getSession()).toEqual({ status: "unavailable" });
    },
  );
});

describe("authFetch", () => {
  it("no reenvía un pedido que recibe 401 después de cambiar de cuenta", async () => {
    signedIn("anterior");
    fetchMock.mockImplementationOnce(() => {
      endSession();
      startSession("otra", 900);
      return Promise.resolve(jsonResponse(401, problem));
    });
    const response = await authFetch(new Request(ME_URL));
    expect(response.status).toBe(401);
    expect(fetchMock).toHaveBeenCalledTimes(1);
  });

  it("no envía el pedido si cambia la sesión durante la renovación preventiva", async () => {
    signedIn("anterior", Date.now() + 5000);
    fetchMock.mockImplementationOnce(() => {
      endSession();
      startSession("otra", 900);
      return Promise.resolve(jsonResponse(200, tokens));
    });
    const response = await authFetch(new Request(ME_URL));
    expect(response.status).toBe(401);
    expect(fetchMock).toHaveBeenCalledTimes(1);
  });

  it("manda el Bearer y, ante un 401, renueva una vez y reintenta con el token nuevo", async () => {
    signedIn("token-viejo");
    fetchMock
      .mockResolvedValueOnce(jsonResponse(401, problem))
      .mockResolvedValueOnce(jsonResponse(200, tokens))
      .mockResolvedValueOnce(jsonResponse(200, me));

    const { data } = await api.GET("/me");

    expect(data).toEqual(me);
    const sent = fetchMock.mock.calls.map(([request]) => request);
    expect(sent.map((request) => request.url)).toEqual([ME_URL, REFRESH_URL, ME_URL]);
    expect(sent[0].headers.get("Authorization")).toBe("Bearer token-viejo");
    expect(sent[2].headers.get("Authorization")).toBe("Bearer token-1");
  });

  it("varios pedidos que reciben 401 a la vez comparten un solo refresh", async () => {
    signedIn("token-viejo");
    const stale: Array<(response: Response) => void> = [];
    fetchMock.mockImplementation((request) => {
      if (request.url === REFRESH_URL) return Promise.resolve(jsonResponse(200, tokens));
      if (request.headers.get("Authorization") === "Bearer token-1") {
        return Promise.resolve(jsonResponse(200, me));
      }
      // Ambos pedidos salen con el token viejo y sus 401 se retienen hasta que los dos salieron.
      return new Promise<Response>((resolve) => {
        stale.push(resolve);
      });
    });

    const requests = [api.GET("/me"), api.GET("/me")];
    await vi.waitFor(() => {
      expect(stale).toHaveLength(2);
    });
    stale.forEach((answer) => {
      answer(jsonResponse(401, problem));
    });
    const results = await Promise.all(requests);

    expect(results.map(({ data }) => data)).toEqual([me, me]);
    expect(fetchMock.mock.calls.filter(([request]) => request.url === REFRESH_URL)).toHaveLength(1);
  });

  it("si la renovación falla, devuelve el 401 y cierra la sesión sin reintentar", async () => {
    signedIn("token-viejo");
    fetchMock
      .mockResolvedValueOnce(jsonResponse(401, problem))
      .mockResolvedValueOnce(jsonResponse(401, problem));

    const response = await authFetch(new Request(ME_URL));

    expect(response.status).toBe(401);
    expect(fetchMock).toHaveBeenCalledTimes(2);
    expect(getSession()).toEqual({ status: "anonymous", expired: true });
  });

  it("renueva antes de pedir la ruta si el access token está por vencer", async () => {
    signedIn("token-viejo", Date.now() + 5_000);
    fetchMock
      .mockResolvedValueOnce(jsonResponse(200, tokens))
      .mockResolvedValueOnce(jsonResponse(200, me));

    await api.GET("/me");

    expect(fetchMock.mock.calls.map(([request]) => request.url)).toEqual([REFRESH_URL, ME_URL]);
    expect(fetchMock.mock.calls[1][0].headers.get("Authorization")).toBe("Bearer token-1");
  });
});
