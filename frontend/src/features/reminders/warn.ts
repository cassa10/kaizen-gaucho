export const DEFAULT_WARN_BEFORE_HOURS = 24;
const MAX_WARN_BEFORE_HOURS = 720;

/** Horas de aviso que escribió la persona: un entero de 0 a 720 (el mismo rango que valida el servidor), o null. */
export function parseWarnBeforeHours(value: string): number | null {
  if (!/^\d+$/.test(value)) return null;
  const hours = Number(value);
  return hours <= MAX_WARN_BEFORE_HOURS ? hours : null;
}
