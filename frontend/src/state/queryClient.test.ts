import { MutationObserver, onlineManager, QueryObserver, type Query } from "@tanstack/react-query";
import { afterEach, describe, expect, it, vi } from "vitest";
import { HttpError } from "../features/inbox/queries";
import { queryClient, retryLoad, throwOnLoadFailure, throwUnlessNotFound } from "./queryClient";
import { endSession, setSession } from "./session";

describe("queryClient", () => {
  afterEach(() => {
    onlineManager.setOnline(true);
    queryClient.clear();
  });

  it("una mutación corre sin red en vez de quedar pausada, y su error llega a quien la espera", async () => {
    onlineManager.setOnline(false);
    const mutationFn = vi.fn().mockRejectedValue(new TypeError("Failed to fetch"));
    const observer = new MutationObserver(queryClient, { mutationFn });

    await expect(observer.mutate(undefined)).rejects.toThrow(TypeError);

    expect(mutationFn).toHaveBeenCalledTimes(1);
    expect(observer.getCurrentResult().isPaused).toBe(false);
  });

  it("las consultas llevan la regla de carga y la de reintentos por defecto", () => {
    expect(queryClient.getDefaultOptions().queries?.throwOnError).toBe(throwOnLoadFailure);
    expect(queryClient.getDefaultOptions().queries?.retry).toBe(retryLoad);
  });
});

describe("throwOnLoadFailure", () => {
  // La regla recibe la consulta: se arma una de verdad y se le da el estado que se quiere probar.
  function queryWith(data: unknown): Query {
    const queryKey: readonly unknown[] = ["regla", String(data)];
    const query: Query = queryClient.getQueryCache().build(queryClient, { queryKey });
    query.setState({ ...query.state, data });
    return query;
  }

  afterEach(() => {
    queryClient.clear();
    endSession();
  });

  it.each([
    ["un 500", new HttpError(500)],
    ["un 503", new HttpError(503)],
    ["la red caída", new TypeError("Failed to fetch")],
    ["un error desconocido", new RangeError("inesperado")],
    ["un 403", new HttpError(403)],
    ["un 404 (nadie lo maneja: la pantalla no queda en blanco)", new HttpError(404)],
    ["un 429 (ErrorView muestra el aviso amarillo)", new HttpError(429)],
    ["un 422", new HttpError(422)],
  ])("sin datos en caché, %s sube al errorElement", (_, error) => {
    expect(throwOnLoadFailure(error, queryWith(undefined))).toBe(true);
  });

  it("sin datos en caché, un 401 no sube si la sesión ya no está abierta: lo resuelve el flujo de /login", () => {
    setSession({ status: "anonymous", expired: true });
    expect(throwOnLoadFailure(new HttpError(401), queryWith(undefined))).toBe(false);
  });

  it("sin datos en caché, un 401 con la sesión todavía abierta sube: la renovación falló por otra razón y nadie redirige", () => {
    setSession({ status: "authenticated", accessToken: "t", expiresAt: Date.now() + 900_000 });
    expect(throwOnLoadFailure(new HttpError(401), queryWith(undefined))).toBe(true);
    // Con datos en caché sigue sin subir.
    expect(throwOnLoadFailure(new HttpError(401), queryWith([{ id: "1" }]))).toBe(false);
  });

  it("con datos en caché, un refetch de fondo que falla deja la vista como está", () => {
    expect(throwOnLoadFailure(new HttpError(500), queryWith([{ id: "1" }]))).toBe(false);
  });

  it("con datos en caché, un 429 tampoco sube", () => {
    expect(throwOnLoadFailure(new HttpError(429), queryWith([{ id: "1" }]))).toBe(false);
  });

  it("con un observador real, la primera carga fallida se ve como error sin datos", async () => {
    const observer = new QueryObserver(queryClient, {
      queryKey: ["fallida"],
      queryFn: () => Promise.reject(new HttpError(500)),
      retry: false,
    });
    await observer.refetch().catch(() => undefined);

    const query = queryClient.getQueryCache().find({ queryKey: ["fallida"] });
    expect(query?.state.data).toBeUndefined();
    expect(throwOnLoadFailure(query?.state.error as Error, query as Query)).toBe(true);
  });
});

describe("throwUnlessNotFound", () => {
  function queryWith(data: unknown): Query {
    const queryKey: readonly unknown[] = ["regla-404", String(data)];
    const query: Query = queryClient.getQueryCache().build(queryClient, { queryKey });
    query.setState({ ...query.state, data });
    return query;
  }

  afterEach(() => {
    queryClient.clear();
  });

  it("un 404 sin datos no sube: lo maneja la pantalla", () => {
    expect(throwUnlessNotFound(new HttpError(404), queryWith(undefined))).toBe(false);
  });

  it.each([
    ["un 500", new HttpError(500)],
    ["un 429", new HttpError(429)],
    ["la red caída", new TypeError("Failed to fetch")],
  ])("%s sin datos sube igual que en el resto", (_, error) => {
    expect(throwUnlessNotFound(error, queryWith(undefined))).toBe(true);
  });

  it("un 401 sin datos no sube si la sesión ya no está abierta", () => {
    setSession({ status: "anonymous" });
    expect(throwUnlessNotFound(new HttpError(401), queryWith(undefined))).toBe(false);
  });
});

describe("retryLoad", () => {
  it.each([
    ["un 500", new HttpError(500)],
    ["un 503", new HttpError(503)],
    ["la red caída", new TypeError("Failed to fetch")],
    ["un error desconocido", new RangeError("inesperado")],
  ])("%s se reintenta dos veces y después no", (_, error) => {
    expect(retryLoad(0, error)).toBe(true);
    expect(retryLoad(1, error)).toBe(true);
    expect(retryLoad(2, error)).toBe(false);
  });

  it.each([
    ["un 400", new HttpError(400)],
    ["un 401", new HttpError(401)],
    ["un 403", new HttpError(403)],
    ["un 404", new HttpError(404)],
    ["un 422", new HttpError(422)],
    ["un 429", new HttpError(429)],
  ])("%s no se reintenta: fallaría igual", (_, error) => {
    expect(retryLoad(0, error)).toBe(false);
  });
});
