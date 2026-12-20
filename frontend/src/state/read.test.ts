import { QueryObserver } from "@tanstack/react-query";
import { afterEach, describe, expect, it, vi } from "vitest";
import { policy } from "../api/requestPolicy";
import { queryClient, retryLoad } from "./queryClient";
import { read } from "./read";

describe("plazo de una lectura", () => {
  afterEach(() => {
    queryClient.clear();
    vi.restoreAllMocks();
    vi.useRealTimers();
  });

  it("la espera entre intentos consume el plazo y no dispara un GET vencido", async () => {
    vi.useFakeTimers();
    const load = vi.fn(async () => {
      await new Promise((resolve) => setTimeout(resolve, policy.timeoutMs - 100));
      throw new TypeError("sin conexión");
    });
    const result = queryClient.query({
      queryKey: ["lenta"],
      queryFn: read(load),
      retry: retryLoad,
    });
    const check = expect(result).rejects.toMatchObject({ name: "TimeoutError" });
    await vi.advanceTimersByTimeAsync(policy.timeoutMs);
    await check;
    expect(load).toHaveBeenCalledTimes(1);
  });

  it("el segundo intento solo recibe el tiempo restante", async () => {
    vi.useFakeTimers();
    const timer = vi.spyOn(AbortSignal, "timeout");
    const load = vi.fn().mockRejectedValueOnce(new TypeError("red")).mockResolvedValue("ok");
    const result = queryClient.query({
      queryKey: ["dos"],
      queryFn: read(load),
      retry: retryLoad,
    });
    await vi.advanceTimersByTimeAsync(1000);
    expect(await result).toBe("ok");
    expect(timer).toHaveBeenLastCalledWith(policy.timeoutMs - 1000);
  });

  it("desmontar en el mismo turno evita el GET transitorio de StrictMode", async () => {
    const load = vi.fn().mockResolvedValue("dato");
    const observer = new QueryObserver(queryClient, {
      queryKey: ["transitoria"],
      queryFn: read(load),
    });
    const leave = observer.subscribe(() => undefined);
    leave();
    await Promise.resolve();
    expect(load).not.toHaveBeenCalled();
  });

  it("abandonar la pantalla cancela el pedido y descarta una respuesta tardía", async () => {
    let resolve!: (value: string) => void;
    const promise = new Promise<string>((done) => {
      resolve = done;
    });
    const load = vi.fn<(signal: AbortSignal) => Promise<string>>().mockReturnValue(promise);
    const queryKey = ["abandonada"];
    const observer = new QueryObserver(queryClient, { queryKey, queryFn: read(load) });
    const leave = observer.subscribe(() => undefined);
    await Promise.resolve();
    const signal = load.mock.calls[0][0];
    expect(signal.aborted).toBe(false);
    leave();
    expect(signal.aborted).toBe(true);
    queryClient.setQueryData(queryKey, "nuevo");
    resolve("viejo");
    await promise;
    expect(queryClient.getQueryData(queryKey)).toBe("nuevo");
    expect(load).toHaveBeenCalledTimes(1);
  });

  it.each(["AbortError", "TimeoutError"])("no reintenta automáticamente %s", (name) => {
    expect(retryLoad(0, new DOMException("", name))).toBe(false);
  });
});
