import { act, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { strings } from "../shared/lib/i18n";
import { OfflineNotice } from "./OfflineNotice";

function setOnline(online: boolean) {
  vi.spyOn(navigator, "onLine", "get").mockReturnValue(online);
  window.dispatchEvent(new Event(online ? "online" : "offline"));
}

describe("OfflineNotice", () => {
  afterEach(() => {
    vi.restoreAllMocks();
  });

  it("con red la región en vivo está montada y vacía", () => {
    render(<OfflineNotice />);

    expect(screen.getByRole("status").textContent).toBe("");
  });

  it("al perder la red muestra el aviso amarillo y al volver lo saca", () => {
    render(<OfflineNotice />);

    act(() => {
      setOnline(false);
    });
    const status = screen.getByRole("status");
    expect(status.textContent).toBe(strings.errors.offline);
    expect(status.querySelector(".notice")).not.toBeNull();

    act(() => {
      setOnline(true);
    });
    expect(screen.getByRole("status")).toBe(status);
    expect(status.textContent).toBe("");
  });

  it("si ya arranca sin red lo muestra", () => {
    vi.spyOn(navigator, "onLine", "get").mockReturnValue(false);

    render(<OfflineNotice />);

    expect(screen.getByRole("status").textContent).toBe(strings.errors.offline);
  });
});
