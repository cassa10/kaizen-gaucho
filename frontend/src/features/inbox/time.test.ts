import { describe, expect, it } from "vitest";
import { formatAge, toRfc3339, wallClock } from "./time";

const HOUR = 3_600_000;
const NOW = Date.parse("2026-12-08T12:00:00-03:00");

describe("formatAge", () => {
  it("muestra la antigüedad en español con la primera letra en mayúscula", () => {
    expect(formatAge(new Date(NOW - 2 * HOUR).toISOString(), NOW)).toBe("Hace 2 h");
    expect(formatAge(new Date(NOW - 25 * HOUR).toISOString(), NOW)).toBe("Ayer");
    expect(formatAge(new Date(NOW - 5 * 60_000).toISOString(), NOW)).toBe("Hace 5 min");
    expect(formatAge(new Date(NOW).toISOString(), NOW)).toBe("Ahora");
  });
});

describe("toRfc3339", () => {
  it("usa el offset negativo de la zona de la cuenta", () => {
    expect(toRfc3339("2026-12-15", "10:30", "America/Argentina/Buenos_Aires")).toBe(
      "2026-12-15T10:30:00-03:00",
    );
  });

  it("usa el offset de media hora de la zona de la cuenta (India, +05:30)", () => {
    expect(toRfc3339("2026-12-15", "10:30", "Asia/Kolkata")).toBe("2026-12-15T10:30:00+05:30");
  });

  it("usa el offset positivo de la zona de la cuenta, con el cambio de horario de esa fecha", () => {
    expect(toRfc3339("2026-12-15", "10:30", "Europe/Madrid")).toBe("2026-12-15T10:30:00+01:00");
    expect(toRfc3339("2026-07-15", "10:30", "Europe/Madrid")).toBe("2026-07-15T10:30:00+02:00");
  });

  it("en UTC escribe +00:00 y no una Z", () => {
    expect(toRfc3339("2026-12-15", "10:30", "UTC")).toBe("2026-12-15T10:30:00+00:00");
  });
});

describe("wallClock", () => {
  it("da la fecha y la hora de pared del instante en la zona de la cuenta", () => {
    expect(wallClock("2026-12-15T13:30:00Z", "America/Argentina/Buenos_Aires")).toEqual({
      date: "2026-12-15",
      time: "10:30",
    });
  });

  it("cruza de día según la zona y respeta su cambio de horario", () => {
    expect(wallClock("2026-12-15T23:30:00Z", "Asia/Kolkata")).toEqual({
      date: "2026-12-16",
      time: "05:00",
    });
    expect(wallClock("2026-07-15T08:30:00Z", "Europe/Madrid")).toEqual({
      date: "2026-07-15",
      time: "10:30",
    });
  });

  it("es la inversa de toRfc3339", () => {
    const iso = toRfc3339("2026-12-15", "10:30", "America/Argentina/Buenos_Aires");
    expect(wallClock(iso, "America/Argentina/Buenos_Aires")).toEqual({
      date: "2026-12-15",
      time: "10:30",
    });
  });
});
