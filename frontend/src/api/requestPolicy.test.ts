import { describe, expect, it } from "vitest";
import { requestPolicy } from "./requestPolicy";

describe("configuración de pedidos", () => {
  it("acepta desactivar los reintentos y un plazo en milisegundos", () => {
    expect(requestPolicy("4000", "0")).toEqual({ timeoutMs: 4000, readRetries: 0 });
    expect(requestPolicy("120000", "5")).toEqual({ timeoutMs: 120000, readRetries: 5 });
  });

  it.each([
    [undefined, undefined],
    ["", ""],
    ["999", "-1"],
    ["120001", "6"],
    ["10s", "1.5"],
  ])("usa los valores seguros ante %s y %s", (timeout, retries) => {
    expect(requestPolicy(timeout, retries)).toEqual({ timeoutMs: 15000, readRetries: 2 });
  });
});
