import { render, screen, waitFor } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { Skeleton } from "./Skeleton";

describe("Skeleton", () => {
  it("marca los bloques como ocupados y anuncia la carga una sola vez, sin mostrar texto", async () => {
    const { container } = render(<Skeleton label="Cargando tus proyectos…" rows={4} />);

    // La región nace vacía y se llena en el turno siguiente: así se anuncia.
    const status = screen.getByRole("status");
    expect(status.textContent).toBe("");
    await waitFor(() => {
      expect(status.textContent).toBe("Cargando tus proyectos…");
    });
    expect(status.className).toBe("visually-hidden");
    expect(
      container.querySelector("[aria-busy='true']")?.querySelectorAll(".skeleton-row"),
    ).toHaveLength(4);
  });

  it("la región en vivo no queda dentro de un aria-busy", () => {
    render(<Skeleton label="Cargando" />);

    expect(screen.getByRole("status").closest("[aria-busy='true']")).toBeNull();
  });

  it("los bloques mudos quedan fuera del árbol de accesibilidad y no hay spinner", () => {
    const { container } = render(<Skeleton label="Cargando" />);

    for (const row of container.querySelectorAll(".skeleton-row")) {
      expect(row.getAttribute("aria-hidden")).toBe("true");
    }
    expect(container.querySelector(".spinner")).toBeNull();
    expect(container.querySelectorAll(".skeleton-row")).toHaveLength(3);
  });
});
