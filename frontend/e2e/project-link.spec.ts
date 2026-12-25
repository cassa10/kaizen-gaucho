import { expect, test } from "@playwright/test";

test("Proyectos: vincular a varias áreas y objetivos, sacar un área y quitar el vínculo", async ({
  page,
}) => {
  const email = process.env.E2E_EMAIL ?? "";
  const password = process.env.E2E_PASSWORD ?? "";
  test.skip(!process.env.CI && (!email || !password), "Faltan credenciales de E2E.");
  await page.goto("/login");
  await page.getByLabel("Email").fill(email);
  await page.getByLabel("Contraseña").fill(password);
  await page.getByRole("button", { name: "Entrar" }).click();
  await page.getByPlaceholder("¿Qué tenés en la cabeza?").waitFor();

  // El nombre único aísla el test de lo que ya tenga la cuenta.
  const stamp = String(Date.now());
  const areaA = `Área A ${stamp}`;
  const areaB = `Área B ${stamp}`;
  const goalA = `Objetivo A ${stamp}`;
  const goalB = `Objetivo B ${stamp}`;
  const project = `Proyecto E2E ${stamp}`;
  const button = (name: string | RegExp) => page.getByRole("button", { name });
  const dialog = page.getByRole("dialog");

  await page.goto("/planificacion/areas");
  for (const name of [areaA, areaB]) {
    await button(/^(Nueva área|Crear mi primera área)$/).click();
    await dialog.getByLabel("Nombre").fill(name);
    await button("Crear área").click();
    await expect(dialog).toHaveCount(0);
  }

  await page.goto("/planificacion/objetivos");
  for (const [area, goal] of [
    [areaA, goalA],
    [areaB, goalB],
  ]) {
    await page.getByLabel("Filtrar por área").selectOption({ label: area });
    await button(/^(Nuevo objetivo|Crear mi primer objetivo)$/).click();
    await dialog.getByLabel("¿Qué querés lograr?").fill(goal);
    await dialog.getByLabel("Horizonte").selectOption({ label: "Largo plazo" });
    await button("Crear objetivo").click();
    await expect(dialog).toHaveCount(0);
  }

  await page.goto("/proyectos");
  await button("+ Nuevo proyecto").click();
  await dialog.getByLabel("Título", { exact: true }).fill(project);
  await dialog.getByLabel("Segmento").selectOption({ index: 1 });
  await button("Crear proyecto").click();
  await expect(dialog).toHaveCount(0);
  const row = page.locator(".projects-row").filter({ hasText: project });
  await expect(row).toBeVisible();
  await expect(row.getByText(areaA)).toHaveCount(0);

  await row.getByRole("link", { name: project }).click();
  const section = page.locator(".project-link");
  await expect(section.getByText("Todavía no está vinculado a un área.")).toBeVisible();
  await button("Vincular").click();
  await dialog.getByRole("checkbox", { name: `${goalA} · Largo plazo` }).check();
  await expect(dialog.getByText(`También se marcó el área ${areaA}.`)).toBeVisible();
  await dialog.getByRole("checkbox", { name: `${goalB} · Largo plazo` }).check();
  await button("Guardar").click();
  await expect(dialog).toHaveCount(0);
  for (const text of [areaA, areaB, `${goalA} · Largo plazo`, `${goalB} · Largo plazo`]) {
    await expect(section.getByText(text)).toBeVisible();
  }

  await page.reload();
  await expect(section.getByText(`${goalB} · Largo plazo`)).toBeVisible();
  await page.goto("/proyectos");
  await expect(row.getByText(areaA)).toBeVisible();
  await expect(row.getByText(areaB)).toBeVisible();
  // Cerrada muestra un solo objetivo; el otro se abre con el botón.
  await expect(row.getByText(goalA).or(row.getByText(goalB))).toHaveCount(1);
  await row.getByRole("button", { name: /^Ver .*más/ }).click();
  await expect(row.getByText(goalA)).toBeVisible();
  await expect(row.getByText(goalB)).toBeVisible();

  await row.getByRole("link", { name: project }).click();
  await button("Editar vínculo").click();
  await dialog.getByRole("group", { name: areaA }).getByRole("checkbox").first().uncheck();
  await expect(dialog.getByText(`También se desmarcó 1 objetivo de ${areaA}.`)).toBeVisible();
  await button("Guardar").click();
  await expect(dialog).toHaveCount(0);
  await expect(section.getByText(areaB)).toBeVisible();
  await expect(section.getByText(`${goalB} · Largo plazo`)).toBeVisible();
  await expect(section.getByText(areaA)).toHaveCount(0);
  await expect(section.getByText(goalA)).toHaveCount(0);
  await page.goto("/proyectos");
  await expect(row.getByText(areaB)).toBeVisible();
  await expect(row.getByText(goalB)).toBeVisible();
  await expect(row.getByText(areaA)).toHaveCount(0);

  await row.getByRole("link", { name: project }).click();
  await button("Editar vínculo").click();
  await button("Quitar vínculo").click();
  await expect(dialog).toHaveCount(0);
  await expect(section.getByText("Todavía no está vinculado a un área.")).toBeVisible();
});
