import { fireEvent, render, screen, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { initializeTheme } from "../../state/theme";
import { ThemePicker } from "./ThemePicker";

describe("Apariencia", () => {
  afterEach(() => {
    vi.restoreAllMocks();
    localStorage.removeItem("kaizen.theme");
    initializeTheme();
  });

  it("sin preferencia válida sigue el sistema y sincroniza la cabecera con Configuración", () => {
    localStorage.setItem("kaizen.theme", "otro");
    initializeTheme();
    render(
      <>
        <header>
          <ThemePicker compact />
        </header>
        <ThemePicker />
      </>,
    );
    const header = within(screen.getByRole("banner"));
    expect(header.getByRole("radio", { name: "Sistema" })).toHaveProperty("checked", true);
    fireEvent.click(header.getByRole("radio", { name: "Oscuro" }));
    expect(
      screen.getAllByRole("radio", { checked: true }).map((r) => r.getAttribute("value")),
    ).toEqual(["dark", "dark"]);
    expect(localStorage.getItem("kaizen.theme")).toBe("dark");
    fireEvent.click(screen.getByText("Claro"));
    expect(header.getByRole("radio", { name: "Claro" })).toHaveProperty("checked", true);
    expect(document.documentElement.style.colorScheme).toBe("light");
  });

  it.each(["light", "dark", "system"])("restaura %s al iniciar", (value) => {
    localStorage.setItem("kaizen.theme", value);
    initializeTheme();
    expect(document.documentElement.style.colorScheme).toBe(
      value === "system" ? "light dark" : value,
    );
  });

  it("con almacenamiento bloqueado se puede elegir el tema durante la sesión", () => {
    const denied = () => {
      throw new Error("Bloqueado");
    };
    vi.spyOn(Storage.prototype, "getItem").mockImplementation(denied);
    vi.spyOn(Storage.prototype, "setItem").mockImplementation(denied);
    initializeTheme();
    render(<ThemePicker />);
    fireEvent.click(screen.getByText("Oscuro"));
    expect(document.documentElement.style.colorScheme).toBe("dark");
    fireEvent.click(screen.getByText("Sistema"));
    expect(document.documentElement.style.colorScheme).toBe("light dark");
  });
});
