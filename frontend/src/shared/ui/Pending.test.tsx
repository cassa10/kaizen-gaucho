import { act, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { strings } from "../lib/i18n";
import { SLOW_DELAY_MS, SlowNotice, Spinner, SPINNER_DELAY_MS } from "./Pending";

describe("Spinner", () => {
  beforeEach(() => {
    vi.useFakeTimers();
  });

  afterEach(() => {
    vi.useRealTimers();
  });

  it("no aparece antes del umbral: una respuesta rápida no lo hace parpadear", () => {
    const { container, unmount } = render(<Spinner label="Cargando" />);

    act(() => {
      vi.advanceTimersByTime(SPINNER_DELAY_MS - 1);
    });
    expect(container.querySelector(".spinner")).toBeNull();

    // Si termina antes del umbral, nunca llegó a verse.
    unmount();
    act(() => {
      vi.advanceTimersByTime(SPINNER_DELAY_MS);
    });
    expect(document.querySelector(".spinner")).toBeNull();
  });

  it("pasado el umbral aparece como un estado que los lectores de pantalla anuncian", () => {
    render(<Spinner label="Cargando" />);
    // La región existe desde el principio y vacía: el texto que entra después es lo que se anuncia.
    const status = screen.getByRole("status");
    expect(status.textContent).toBe("");

    act(() => {
      vi.advanceTimersByTime(SPINNER_DELAY_MS);
    });

    expect(screen.getByRole("status")).toBe(status);
    expect(status.textContent).toBe("Cargando");
  });

  it("sin etiqueta decora un texto que ya dice qué pasa y no suma un estado", () => {
    const { container } = render(<Spinner />);

    act(() => {
      vi.advanceTimersByTime(SPINNER_DELAY_MS);
    });

    expect(container.querySelector(".spinner")?.getAttribute("aria-hidden")).toBe("true");
    expect(screen.queryByRole("status")).toBeNull();
  });
});

describe("SlowNotice", () => {
  beforeEach(() => {
    vi.useFakeTimers();
  });

  afterEach(() => {
    vi.useRealTimers();
  });

  it("avisa que está tardando solo si la acción sigue en curso pasado el umbral", () => {
    const { rerender } = render(<SlowNotice pending />);
    // La región en vivo está montada y vacía desde que arranca la acción.
    const status = screen.getByRole("status");
    expect(status.textContent).toBe("");

    act(() => {
      vi.advanceTimersByTime(SLOW_DELAY_MS);
    });
    expect(screen.getByRole("status")).toBe(status);
    expect(status.textContent).toBe(strings.errors.slow);
    expect(status.querySelector(".notice")).not.toBeNull();

    rerender(<SlowNotice pending={false} />);
    expect(screen.getByRole("status")).toBe(status);
    expect(status.textContent).toBe("");
  });

  it("una acción que termina antes del umbral no avisa, ni en la siguiente", () => {
    const { rerender } = render(<SlowNotice pending />);
    act(() => {
      vi.advanceTimersByTime(SLOW_DELAY_MS - 1);
    });
    rerender(<SlowNotice pending={false} />);
    rerender(<SlowNotice pending />);

    expect(screen.queryByText(strings.errors.slow)).toBeNull();
    act(() => {
      vi.advanceTimersByTime(SLOW_DELAY_MS - 1);
    });
    expect(screen.queryByText(strings.errors.slow)).toBeNull();
  });
});
