import { describe, expect, it } from "vitest";
import { decideDrop } from "./dnd";

const CARD = { actionId: "a1", contextId: "c-lote" };

describe("decideDrop", () => {
  it("soltar una tarjeta en otra columna pide mover la acción a ese contexto", () => {
    expect(decideDrop(CARD, { contextId: "c-casa" })).toEqual({
      actionId: "a1",
      fromContextId: "c-lote",
      toContextId: "c-casa",
    });
  });

  it("soltar en la columna de origen no mueve nada", () => {
    expect(decideDrop(CARD, { contextId: "c-lote" })).toBeNull();
  });

  it.each([undefined, {}, { actionId: 1, contextId: "c-lote" }, "texto"])(
    "ignora un origen que no es una tarjeta: %j",
    (source) => {
      expect(decideDrop(source, { contextId: "c-casa" })).toBeNull();
    },
  );

  it("ignora un destino sin contextId", () => {
    expect(decideDrop(CARD, {})).toBeNull();
  });
});
