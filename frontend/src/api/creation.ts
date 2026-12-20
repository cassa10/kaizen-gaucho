// Se arma al enviar el formulario, fuera de la función que ejecuta Reintentar.
export function creationHeaders() {
  return { "Idempotency-Key": crypto.randomUUID() };
}

export function creation<T>(body: T) {
  return { body, headers: creationHeaders() };
}

export type CreationHeaders = ReturnType<typeof creationHeaders>;
export type Creation<T> = ReturnType<typeof creation<T>>;
