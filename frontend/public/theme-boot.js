// Script clásico y bloqueante de index.html: aplica el tema que la persona eligió antes del primer pintado.
// Tiene que quedar en sync con initializeTheme() en src/state/theme.ts: misma clave y mismos valores light y dark.
// Sin atributo, el tema es el del sistema hasta que initializeTheme() fija data-theme (en "system" lo deja así).
try {
  const saved = localStorage.getItem("kaizen.theme");
  if (saved === "light" || saved === "dark") document.documentElement.dataset.theme = saved;
} catch {
  // El almacenamiento puede estar bloqueado: queda el tema del sistema, como en theme.ts.
}
