import { describe, expect, it } from "vitest";
import {
  addDays,
  formatAge,
  formatCaptureTime,
  formatDay,
  formatInstantDay,
  toRfc3339,
  wallClock,
} from "./time";

const HOUR = 3_600_000;
const NOW = Date.parse("2026-12-08T12:00:00-03:00");
const BUENOS_AIRES = "America/Argentina/Buenos_Aires";

describe("formatAge", () => {
  it("muestra la antigüedad en español con la primera letra en mayúscula", () => {
    expect(formatAge(new Date(NOW - 2 * HOUR).toISOString(), NOW)).toBe("Hace 2 h");
    expect(formatAge(new Date(NOW - 25 * HOUR).toISOString(), NOW)).toBe("Ayer");
    expect(formatAge(new Date(NOW - 5 * 60_000).toISOString(), NOW)).toBe("Hace 5 min");
    expect(formatAge(new Date(NOW).toISOString(), NOW)).toBe("Ahora");
  });
});

describe("formatCaptureTime", () => {
  it("distingue hoy de ayer por la medianoche de la cuenta", () => {
    const now = Date.parse("2026-12-09T03:01:00Z");
    expect(formatCaptureTime("2026-12-09T03:00:00Z", BUENOS_AIRES, now)).toBe("00:00");
    expect(formatCaptureTime("2026-12-09T02:59:00Z", BUENOS_AIRES, now)).toBe("Ayer");
    expect(formatCaptureTime("2026-12-09T02:59:00Z", "UTC", now)).toBe("02:59");
  });
  it("muestra la fecha local y agrega el año si es distinto", () => {
    expect(formatCaptureTime("2026-12-06T02:59:00Z", BUENOS_AIRES, NOW)).toMatch(/^5 dic\.?$/);
    expect(formatCaptureTime("2026-01-01T01:00:00Z", BUENOS_AIRES, NOW)).toMatch(
      /^31 dic\.? 2025$/,
    );
  });
  it("sin zona conserva la antigüedad relativa", () => {
    expect(formatCaptureTime(new Date(NOW - HOUR).toISOString(), undefined, NOW)).toBe(
      formatAge(new Date(NOW - HOUR).toISOString(), NOW),
    );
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

  it("su fecha es el día de la zona, que en Buenos Aires va un día atrás respecto de UTC", () => {
    expect(wallClock("2026-12-09T02:00:00Z", BUENOS_AIRES).date).toBe("2026-12-08");
  });
});

describe("formatInstantDay", () => {
  it("cuenta el día de la zona: al este de UTC, la medianoche local ya es el día siguiente en UTC", () => {
    // 20:00 UTC del 8 son las 01:30 del 9 en India (+05:30).
    expect(formatInstantDay("2026-12-08T20:00:00Z", "Asia/Kolkata")).toBe(formatDay("2026-12-09"));
  });

  it("cuenta el día de la zona: al oeste de UTC, la noche local todavía es el día anterior en UTC", () => {
    // 02:00 UTC del 9 son las 23:00 del 8 en Buenos Aires (-03:00).
    expect(formatInstantDay("2026-12-09T02:00:00Z", BUENOS_AIRES)).toBe(formatDay("2026-12-08"));
  });

  it("cambia de día justo en la medianoche local", () => {
    // Inicio del día de Buenos Aires: 03:00 UTC. Un segundo antes sigue el día anterior.
    expect(formatInstantDay("2026-12-08T03:00:00Z", BUENOS_AIRES)).toBe(formatDay("2026-12-08"));
    expect(formatInstantDay("2026-12-08T02:59:59Z", BUENOS_AIRES)).toBe(formatDay("2026-12-07"));
  });

  it("con un instante que no es RFC 3339 lanza RangeError y no cae a UTC", () => {
    expect(() => formatInstantDay("no es una fecha", BUENOS_AIRES)).toThrow(RangeError);
  });

  it("con una zona que no existe lanza RangeError y no cae a UTC", () => {
    expect(() => formatInstantDay("2026-12-08T03:00:00Z", "Mars/Olympus")).toThrow(RangeError);
  });
});

describe("addDays", () => {
  it("suma y resta días sobre el calendario", () => {
    expect(addDays("2026-12-09", 1)).toBe("2026-12-10");
    expect(addDays("2026-12-09", -1)).toBe("2026-12-08");
  });

  it("cruza el fin de mes y de año", () => {
    expect(addDays("2026-12-31", 1)).toBe("2027-01-01");
  });
});
