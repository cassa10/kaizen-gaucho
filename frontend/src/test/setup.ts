import { cleanup } from "@testing-library/react";
import { afterEach } from "vitest";

// Sin globals de Vitest, Testing Library no limpia el DOM entre tests.
afterEach(cleanup);

// jsdom no implementa showModal ni close. Solo prenden y apagan open: el foco atrapado y Esc los pone el navegador.
HTMLDialogElement.prototype.showModal = function showModal(this: HTMLDialogElement) {
  this.setAttribute("open", "");
};
HTMLDialogElement.prototype.close = function close(this: HTMLDialogElement) {
  this.removeAttribute("open");
};

// jsdom no trae matchMedia. Se simula escritorio, el diseño por defecto; los tests de móvil lo espían.
Object.defineProperty(window, "matchMedia", {
  writable: true,
  value: (query: string) =>
    ({
      matches: true,
      media: query,
      onchange: null,
      addEventListener: () => undefined,
      removeEventListener: () => undefined,
      dispatchEvent: () => false,
    }) as unknown as MediaQueryList,
});
