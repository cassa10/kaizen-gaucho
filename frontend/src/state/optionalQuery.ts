/**
 * Una consulta que no es la pantalla (el marco de la app, una etiqueta, una pista, una lista lazy): si falla, la pantalla sigue con un aviso en línea o sin ese dato.
 * Los hooks la aceptan en su último parámetro. Sin ella rige la regla de state/queryClient.ts: la falla de una carga sube a ErrorView.
 * Es un objeto que se esparce y no un `throwOnError` suelto: un `undefined` explícito pisaría el valor por defecto y la consulta dejaría de subir.
 */
export interface OptionalQuery {
  throwOnError?: false;
}

export const OPTIONAL: OptionalQuery = { throwOnError: false };
