import type { ReactNode } from "react";
import { strings } from "../lib/i18n";
import { useDelayed } from "../lib/useDelayed";
import { Notice } from "./Notice";
import "./Pending.css";

/** Debajo de este umbral una respuesta rápida no tiene que hacer parpadear el anillo. */
export const SPINNER_DELAY_MS = 300;
/** Pasado este tiempo el pedido "está tardando" y se avisa. */
export const SLOW_DELAY_MS = 5000;

/** Anillo de espera. Sin `label` decora un texto que ya dice "Guardando…"; con `label` suma un estado que los lectores de pantalla anuncian. */
export function Spinner({ label }: { label?: string }) {
  const visible = useDelayed(true, SPINNER_DELAY_MS);
  if (label === undefined) return visible ? <span className="spinner" aria-hidden="true" /> : null;
  // La región vive desde el primer render y el texto entra después: así se anuncia.
  return (
    <span role="status">
      {visible && (
        <>
          <span className="spinner" aria-hidden="true" />
          <span className="visually-hidden">{label}</span>
        </>
      )}
    </span>
  );
}

/** Aviso amarillo cuando una acción en curso pasa el umbral de demora. Va fuera de todo `aria-busy`. */
export function SlowNotice({ pending }: { pending: boolean }) {
  const slow = useDelayed(pending, SLOW_DELAY_MS);
  return <div role="status">{slow && <Notice>{strings.errors.slow}</Notice>}</div>;
}

/** Bloquea el formulario o diálogo con una acción en curso (sin doble envío) y no toca el resto de la app. No genera caja, así que no cambia la maquetación. aria-busy va acá y no en el form: SlowNotice y las regiones en vivo no pueden quedar bajo un aria-busy. */
export function PendingFieldset({ pending, children }: { pending: boolean; children: ReactNode }) {
  return (
    <fieldset className="pending-fieldset" disabled={pending} aria-busy={pending}>
      {children}
    </fieldset>
  );
}
