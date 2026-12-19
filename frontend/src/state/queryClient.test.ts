import { MutationObserver, onlineManager } from "@tanstack/react-query";
import { afterEach, describe, expect, it, vi } from "vitest";
import { queryClient } from "./queryClient";

describe("queryClient", () => {
  afterEach(() => {
    onlineManager.setOnline(true);
  });

  it("una mutación corre sin red en vez de quedar pausada, y su error llega a quien la espera", async () => {
    onlineManager.setOnline(false);
    const mutationFn = vi.fn().mockRejectedValue(new TypeError("Failed to fetch"));
    const observer = new MutationObserver(queryClient, { mutationFn });

    await expect(observer.mutate(undefined)).rejects.toThrow(TypeError);

    expect(mutationFn).toHaveBeenCalledTimes(1);
    expect(observer.getCurrentResult().isPaused).toBe(false);
  });
});
