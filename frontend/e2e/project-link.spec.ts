import { expect, test } from "@playwright/test";

test("Proyectos: vincular a un área y un objetivo, cambiar el área y quitar el vínculo", async ({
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
  const goal = `Objetivo E2E ${stamp}`;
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
  await page.getByLabel("Filtrar por área").selectOption({ label: areaA });
  await button(/^(Nuevo objetivo|Crear mi primer objetivo)$/).click();
  await dialog.getByLabel("¿Qué querés lograr?").fill(goal);
  await dialog.getByLabel("Horizonte").selectOption({ label: "Largo plazo" });
  await button("Crear objetivo").click();
  await expect(dialog).toHaveCount(0);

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
  await dialog.getByLabel("Área", { exact: true }).selectOption({ label: areaA });
  await dialog.getByLabel("Objetivo (opcional)").selectOption({ label: `${goal} · Largo plazo` });
  await button("Guardar").click();
  await expect(dialog).toHaveCount(0);
  await expect(section.getByText(areaA)).toBeVisible();
  await expect(section.getByText(`${goal} · Largo plazo`)).toBeVisible();

  await page.reload();
  await expect(section.getByText(`${goal} · Largo plazo`)).toBeVisible();
  await page.goto("/proyectos");
  await expect(row.getByText(areaA)).toBeVisible();
  await expect(row.getByText(goal)).toBeVisible();

  await row.getByRole("link", { name: project }).click();
  await button("Editar vínculo").click();
  await dialog.getByLabel("Área", { exact: true }).selectOption({ label: areaB });
  await expect(dialog.getByLabel("Objetivo (opcional)")).toHaveValue("");
  await expect(dialog.getByText("El objetivo anterior era de otra área y se quitó.")).toBeVisible();
  await expect(dialog.getByText("Esta área no tiene objetivos.")).toBeVisible();
  await button("Guardar").click();
  await expect(dialog).toHaveCount(0);
  await expect(section.getByText(areaB)).toBeVisible();
  await expect(section.getByText(goal)).toHaveCount(0);

  await button("Editar vínculo").click();
  await button("Quitar vínculo").click();
  await expect(dialog).toHaveCount(0);
  await expect(section.getByText("Todavía no está vinculado a un área.")).toBeVisible();
});
