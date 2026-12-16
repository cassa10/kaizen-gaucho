import { fireEvent, render, screen } from "@testing-library/react";
import { useState } from "react";
import { describe, expect, it, vi } from "vitest";
import type { ContextColor } from "../lib/contextColors";
import { ContextColorPicker } from "./ContextColorPicker";

const NOMBRES = ["Rojo", "Verde", "Amarillo", "Celeste", "Violeta", "Cuero", "Piedra"];

/** El picker es controlado: este contenedor guarda el color como lo haría la pantalla. */
function Harness({ initial, onChange }: { initial: ContextColor; onChange?: () => void }) {
  const [color, setColor] = useState<ContextColor>(initial);
  return (
    <ContextColorPicker
      name="Casa"
      color={color}
      onChange={(next) => {
        onChange?.();
        setColor(next);
      }}
    />
  );
}

const preview = () => screen.getByText("Casa", { selector: ".context-badge" });

describe("ContextColorPicker", () => {
  it("muestra las siete opciones con su nombre, en el orden de la paleta", () => {
    render(<Harness initial="stone" />);

    const radios = screen.getAllByRole("radio");
    expect(radios.map((radio) => radio.getAttribute("value"))).toEqual([
      "red",
      "green",
      "yellow",
      "celeste",
      "violet",
      "leather",
      "stone",
    ]);
    NOMBRES.forEach((nombre) => {
      expect(screen.getByRole("radio", { name: nombre })).toBeTruthy();
    });
  });

  it("marca la opción elegida con el check, y solo esa", () => {
    render(<Harness initial="celeste" />);

    const chosen = screen.getByRole<HTMLInputElement>("radio", { name: "Celeste" });
    expect(chosen.checked).toBe(true);
    expect(chosen.closest("label")?.querySelector("svg")).not.toBeNull();
    const others = screen.getAllByRole<HTMLInputElement>("radio").filter((r) => r !== chosen);
    expect(others.every((radio) => !radio.checked)).toBe(true);
    expect(others.every((radio) => radio.closest("label")?.querySelector("svg") === null)).toBe(
      true,
    );
  });

  it("elegir otra opción cambia la selección y avisa con la clave", () => {
    const onChange = vi.fn();
    render(<Harness initial="stone" onChange={onChange} />);

    fireEvent.click(screen.getByRole("radio", { name: "Violeta" }));

    expect(onChange).toHaveBeenCalledTimes(1);
    expect(screen.getByRole<HTMLInputElement>("radio", { name: "Violeta" }).checked).toBe(true);
    expect(screen.getByRole<HTMLInputElement>("radio", { name: "Piedra" }).checked).toBe(false);
  });

  it("la vista previa usa el nombre y el color elegidos", () => {
    render(<Harness initial="stone" />);
    expect(preview().style.getPropertyValue("--ctx")).toBe("var(--ctx-stone)");

    fireEvent.click(screen.getByRole("radio", { name: "Verde" }));

    expect(preview().textContent).toBe("Casa");
    expect(preview().style.getPropertyValue("--ctx")).toBe("var(--ctx-green)");
  });

  it("sin nombre, la vista previa dice que no tiene", () => {
    render(<ContextColorPicker name="  " color="red" onChange={() => undefined} />);

    expect(screen.getByText("Sin nombre", { selector: ".context-badge" })).toBeTruthy();
  });

  it("el grupo se nombra con el contexto, así cada fila tiene el suyo; sin nombre, queda 'Color'", () => {
    render(
      <>
        <ContextColorPicker name="Casa" color="red" onChange={() => undefined} />
        <ContextColorPicker name="  " color="red" onChange={() => undefined} />
      </>,
    );

    expect(screen.getByRole("group", { name: "Color de Casa" })).toBeTruthy();
    expect(screen.getByRole("group", { name: "Color" })).toBeTruthy();
  });

  it("con preview apagado no muestra la vista previa", () => {
    render(
      <ContextColorPicker name="Casa" color="red" preview={false} onChange={() => undefined} />,
    );

    expect(screen.queryByText("Vista previa")).toBeNull();
    expect(document.querySelector(".context-badge")).toBeNull();
  });

  it("todas las opciones comparten un name: así las flechas del navegador mueven la selección", () => {
    // jsdom no implementa las flechas entre radios: lo que se prueba es el agrupamiento que las habilita.
    render(<Harness initial="stone" />);

    const names = new Set(screen.getAllByRole<HTMLInputElement>("radio").map((r) => r.name));
    expect(names.size).toBe(1);
    expect([...names][0]).not.toBe("");
  });
});
