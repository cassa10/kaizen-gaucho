import { classifyError } from "../lib/classifyError";
import { Notice } from "./Notice";

interface ActionErrorProps {
  /** El error de la mutación (`mutation.error`). Sin error no se muestra nada. */
  error: unknown;
  /** El texto de la pantalla para un error de formulario (400, 404, 409, 422). */
  text: (error: unknown) => string;
  className?: string;
}

/** Solo el aviso amarillo (401, 429) de una acción fallida: para las pantallas que ya tienen su propio texto rojo siempre montado. */
export function ActionWarning({ error }: { error: unknown }) {
  if (error === null || error === undefined) return null;
  const info = classifyError(error);
  return info.display === "warning" ? <Notice role="alert">{info.message}</Notice> : null;
}

/** Lo que queda en pantalla de una acción fallida cuando no abrió el diálogo: un error de formulario, en rojo con el texto de la pantalla; un aviso (401, 429), en amarillo. */
export function ActionError({ error, text, className }: ActionErrorProps) {
  if (error === null || error === undefined) return null;
  const { display } = classifyError(error);
  if (display === "warning") return <ActionWarning error={error} />;
  if (display === "modal") return null;
  return (
    <p role="alert" className={className}>
      {text(error)}
    </p>
  );
}
