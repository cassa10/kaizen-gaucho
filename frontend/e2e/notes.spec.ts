import { expect, test } from "@playwright/test";

// Credenciales solo por variables de entorno: nunca en el repo.
const email = process.env.E2E_EMAIL ?? "";
const password = process.env.E2E_PASSWORD ?? "";
const hasCredentials = email !== "" && password !== "";
// En CI no se saltea: sin credenciales el flujo de Notas tiene que fallar.
if (!hasCredentials && process.env.CI) {
  throw new Error("Faltan E2E_EMAIL o E2E_PASSWORD: en CI el E2E de Notas no se saltea.");
}

test("Aprendizaje: crear, editar y eliminar notas y convertir una lectura", async ({ page }) => {
  test.skip(!hasCredentials, "Faltan credenciales de E2E.");
  await page.goto("/login");
  await page.getByLabel("Email").fill(email);
  await page.getByLabel("Contraseña").fill(password);
  await page.getByRole("button", { name: "Entrar" }).click();
  await page.getByPlaceholder("¿Qué tenés en la cabeza?").waitFor();

  // El título único aísla el test de las notas que ya tenga la cuenta.
  const stamp = String(Date.now());
  const title = `Nota E2E ${stamp}`;
  const reading = `Lectura a nota E2E ${stamp}`;
  const button = (label: string | RegExp, exact = false) =>
    page.getByRole("button", { name: label, exact });
  const dialog = page.getByRole("dialog");
  const row = (text: string) => page.getByRole("listitem").filter({ hasText: text });
  const remove = async (name: string) => {
    await button(`Eliminar «${name}»`).click();
    await button("Eliminar nota", true).click();
    await expect(dialog).toHaveCount(0);
    await expect(row(name)).toHaveCount(0);
  };

  await page.goto("/aprendizaje/notas");
  await button("Nueva nota").click();
  await dialog.getByLabel("Título").fill(title);
  await dialog.getByLabel("Comentario (opcional)").fill("Primera línea\nSegunda línea");
  await button("Guardar nota").click();
  await expect(dialog).toHaveCount(0);
  await expect(row(title)).toContainText("Sin clasificar");

  await button(`Editar «${title}»`).click();
  await dialog.getByLabel("Enlace (opcional)").fill("https://www.example.com/a");
  await button("Guardar cambios").click();
  await expect(dialog).toHaveCount(0);
  await expect(
    row(title).getByRole("link", { name: "example.com (se abre en otra pestaña)" }),
  ).toBeVisible();

  // Elegir lugar: un recurso propio, verlo en su detalle, archivar y volver a sin clasificar.
  const resource = `Recurso de nota E2E ${stamp}`;
  await page.goto("/aprendizaje/recursos");
  await button("Nuevo recurso").click();
  await dialog.getByLabel("Nombre").fill(resource);
  await button("Crear recurso").click();
  await expect(dialog).toHaveCount(0);
  await page.goto("/aprendizaje/notas");
  // La guía P.A.R.A. abre desde la sección y Esc devuelve el foco a su botón.
  const guide = page.getByRole("dialog", { name: "¿Dónde va cada cosa?" });
  await button("Guía P.A.R.A.", true).click();
  await expect(guide.getByRole("listitem")).toHaveCount(4);
  await page.keyboard.press("Escape");
  await expect(guide).toHaveCount(0);
  await expect(button("Guía P.A.R.A.", true)).toBeFocused();

  await button(`Elegir lugar de «${title}»`).click();
  await expect(dialog.getByRole("radio", { checked: true })).toHaveCount(0);
  await dialog.getByRole("radio", { name: "Recurso", exact: true }).check();
  await button("Guardar lugar").click();
  await expect(dialog.getByRole("alert")).toHaveText("Elegí un recurso para guardar.");
  const picker = dialog.getByRole("combobox", { name: "Recurso" });
  await picker.selectOption({ label: resource });
  // Abrirla desde el diálogo de lugar no pierde lo elegido.
  await button("¿No sabés cuál elegir?").click();
  await page.keyboard.press("Escape");
  await expect(guide).toHaveCount(0);
  await expect(button("¿No sabés cuál elegir?")).toBeFocused();
  await expect(dialog.getByRole("radio", { name: "Recurso", exact: true })).toBeChecked();
  await expect(picker.locator("option:checked")).toHaveText(resource);
  await button("Guardar lugar").click();
  await expect(dialog).toHaveCount(0);
  await expect(row(title)).toContainText(`Recurso · ${resource}`);
  await button(/^Sin clasificar \d+$/).click();
  await expect(row(title)).toHaveCount(0);
  await button(/^Recursos \d+$/).click();
  await expect(row(title)).toHaveCount(1);

  await page.goto("/aprendizaje/recursos");
  const card = page.getByRole("link", { name: new RegExp(resource) });
  await expect(card).toContainText("1 nota");
  await card.click();
  await expect(page.getByRole("heading", { level: 2, name: "Notas (1)" })).toBeVisible();
  await button(`Cambiar lugar de «${title}»`).click();
  await dialog.getByRole("radio", { name: "Archivo", exact: true }).check();
  await expect(dialog).toContainText(`Deja de aparecer en ${resource}.`);
  await button("Guardar lugar").click();
  await expect(dialog).toHaveCount(0);
  await expect(page.getByRole("heading", { level: 2, name: /^Notas/ })).toHaveCount(0);

  await page.goto("/aprendizaje/notas");
  await expect(row(title)).toContainText(`Archivo · antes en ${resource}`);
  await button(`Cambiar lugar de «${title}»`).click();
  await dialog.getByRole("radio", { name: "Dejar sin clasificar" }).check();
  await button("Guardar lugar").click();
  await expect(dialog).toHaveCount(0);
  await expect(row(title)).toContainText("Sin clasificar");

  // La nota también se ve desde su área, y cambia de lugar ahí mismo.
  const area = `Área de nota E2E ${stamp}`;
  await page.goto("/planificacion/areas");
  await button(/Nueva área|Crear mi primera área/).click();
  await dialog.getByLabel("Nombre").fill(area);
  await button("Crear área").click();
  await expect(dialog).toHaveCount(0);
  await page.goto("/aprendizaje/notas");
  await button(`Elegir lugar de «${title}»`).click();
  await dialog.getByRole("radio", { name: "Área", exact: true }).check();
  await dialog.getByRole("combobox", { name: "Área" }).selectOption({ label: area });
  await button("Guardar lugar").click();
  await expect(dialog).toHaveCount(0);
  await page.goto("/planificacion/areas");
  await button(new RegExp(`^${area}.*1 nota$`)).click();
  const detail = page.getByRole("dialog", { name: area });
  await expect(detail.getByRole("heading", { level: 3, name: "Notas (1)" })).toBeVisible();
  await expect(detail.getByText("Segunda línea")).toBeHidden();
  await button(title, true).click();
  await expect(detail.getByText("Segunda línea")).toBeVisible();
  await button("Notas (1)").click();
  await expect(detail.getByRole("listitem")).toHaveCount(0);
  await button("Notas (1)").click();
  await button(`Cambiar lugar de «${title}»`).click();
  const placing = page.getByRole("dialog", { name: "¿Dónde va esta nota?" });
  await page.keyboard.press("Escape");
  await expect(placing).toHaveCount(0);
  await expect(button(`Cambiar lugar de «${title}»`)).toBeFocused();
  await button(`Cambiar lugar de «${title}»`).click();
  await placing.getByRole("radio", { name: "Dejar sin clasificar" }).check();
  await button("Guardar lugar").click();
  await expect(placing).toHaveCount(0);
  await expect(detail.getByRole("heading", { name: /^Notas/ })).toHaveCount(0);
  await expect(button("Cerrar detalle")).toBeFocused();
  await button("Cerrar detalle").click();
  await button(`Opciones de ${area}`).click();
  await button("Eliminar área").click();
  await dialog.getByRole("button", { name: "Eliminar área", exact: true }).click();
  await expect(dialog).toHaveCount(0);

  await page.goto("/aprendizaje/recursos");
  await card.click();
  await button("Más acciones").click();
  await button("Eliminar recurso").click();
  await dialog.getByRole("button", { name: "Eliminar recurso", exact: true }).click();
  await expect(dialog).toHaveCount(0);

  await page.goto("/aprendizaje/para-leer");
  await button("Nueva lectura").click();
  await dialog.getByLabel("Título").fill(reading);
  await button("Guardar lectura").click();
  await expect(dialog).toHaveCount(0);
  await button(`Editar «${reading}»`).click();
  await dialog.getByRole("radio", { name: "Leída" }).check();
  await button("Guardar cambios").click();
  await expect(dialog).toHaveCount(0);
  await button(`Guardar como nota «${reading}»`).click();
  await dialog.getByLabel("Comentario (opcional)").fill("Me sirvió");
  await button("Guardar como nota", true).click();
  await expect(dialog).toHaveCount(0);
  await expect(row(reading)).toHaveCount(0);
  await expect(page.getByText(`Guardamos «${reading}» en Notas, sin clasificar.`)).toBeVisible();

  await page.getByRole("link", { name: "Ir a Notas" }).click();
  await expect(row(reading)).toContainText("Me sirvió");
  await remove(reading);
  await remove(title);
});

test("Aprendizaje: cerrar un proyecto clasifica sus notas y deja pendiente la que no se decide", async ({
  page,
}) => {
  test.skip(!hasCredentials, "Faltan credenciales de E2E.");
  await page.goto("/login");
  await page.getByLabel("Email").fill(email);
  await page.getByLabel("Contraseña").fill(password);
  await page.getByRole("button", { name: "Entrar" }).click();
  await page.getByPlaceholder("¿Qué tenés en la cabeza?").waitFor();

  const stamp = String(Date.now());
  const project = `Proyecto con notas E2E ${stamp}`;
  const area = `Área de cierre E2E ${stamp}`;
  const moved = `Nota que se mueve E2E ${stamp}`;
  const left = `Nota pendiente E2E ${stamp}`;
  const button = (label: string | RegExp, exact = false) =>
    page.getByRole("button", { name: label, exact });
  const dialog = page.getByRole("dialog");
  const row = (text: string) => page.getByRole("listitem").filter({ hasText: text });

  await page.goto("/planificacion/areas");
  await button(/Nueva área|Crear mi primera área/).click();
  await dialog.getByLabel("Nombre").fill(area);
  await button("Crear área").click();
  await expect(dialog).toHaveCount(0);

  await page.goto("/proyectos");
  await button("+ Nuevo proyecto", true).click();
  await dialog.getByLabel("Título", { exact: true }).fill(project);
  await dialog.getByLabel("Segmento").selectOption({ index: 1 });
  await button("Crear proyecto", true).click();
  await expect(dialog).toHaveCount(0);

  await page.goto("/aprendizaje/notas");
  for (const title of [moved, left]) {
    await button("Nueva nota").click();
    await dialog.getByLabel("Título").fill(title);
    await button("Guardar nota").click();
    await expect(dialog).toHaveCount(0);
    await button(`Elegir lugar de «${title}»`).click();
    await dialog.getByRole("radio", { name: "Proyecto", exact: true }).check();
    await dialog.getByRole("combobox", { name: "Proyecto" }).selectOption({ label: project });
    await button("Guardar lugar").click();
    await expect(dialog).toHaveCount(0);
  }

  await page.goto("/proyectos");
  await page.getByRole("link", { name: project, exact: true }).click();
  await expect(page.getByRole("heading", { level: 2, name: "Notas (2)" })).toBeVisible();
  const projectUrl = page.url();
  const status = page.getByRole("combobox", { name: "Estado" });
  await status.selectOption("completed");
  await expect(dialog).toContainText("¿Qué hacemos con sus 2 notas?");
  await dialog.getByRole("combobox", { name: moved }).selectOption({ label: area });
  await dialog.getByRole("button", { name: "Cerrar proyecto" }).click();
  await expect(dialog).toHaveCount(0);
  await expect(status).toHaveValue("completed");
  await expect(page.getByRole("heading", { level: 2, name: "Notas (1)" })).toBeVisible();

  await page.goto("/aprendizaje/notas");
  await expect(row(moved)).toContainText(`Área · ${area}`);
  await expect(row(left)).toContainText(`Proyecto cerrado · ${project}`);
  await button(/^Sin clasificar \d+$/).click();
  await expect(row(left)).toHaveCount(1);
  await expect(row(moved)).toHaveCount(0);

  await page.goto(projectUrl);
  await status.selectOption("active");
  await expect(status).toHaveValue("active");
  await expect(status).toBeEnabled();
  await page.goto("/aprendizaje/notas");
  await expect(row(left)).toContainText(`Proyecto · ${project}`);
  await button(/^Sin clasificar \d+$/).click();
  await expect(row(left)).toHaveCount(0);

  await button(/^Todas \d+$/).click();
  for (const title of [moved, left]) {
    await button(`Eliminar «${title}»`).click();
    await button("Eliminar nota", true).click();
    await expect(dialog).toHaveCount(0);
  }
  await page.goto(projectUrl);
  await button("Eliminar proyecto", true).click();
  await dialog.getByRole("button", { name: "Eliminar", exact: true }).click();
  await expect(dialog).toHaveCount(0);
  await page.goto("/planificacion/areas");
  await button(`Opciones de ${area}`).click();
  await button("Eliminar área").click();
  await dialog.getByRole("button", { name: "Eliminar área", exact: true }).click();
  await expect(dialog).toHaveCount(0);
});
