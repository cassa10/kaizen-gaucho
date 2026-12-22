import { lazy, type ComponentType } from "react";

export class RouteModuleError extends Error {
  constructor(cause: unknown) {
    super("No se pudo cargar el módulo de la pantalla.", { cause });
  }
}

/** Carga el componente al renderizar la ruta y distingue un import fallido de un error de la pantalla. */
export function lazyRoute(load: () => Promise<ComponentType>) {
  return lazy(async () => {
    try {
      return { default: await load() };
    } catch (cause) {
      throw new RouteModuleError(cause);
    }
  });
}
