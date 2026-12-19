import { expect, test } from "@playwright/test";

test("Objetivos: crear, editar y ver cada objetivo en su horizonte", async ({ page }) => {
  const email = process.env.E2E_EMAIL ?? "";
  const password = process.env.E2E_PASSWORD ?? "";
  test.skip(!process.env.CI && (!email || !password), "Faltan credenciales de E2E.");
  await page.goto("/login");
  await page.getByLabel("Email").fill(email);
  await page.getByLabel("Contraseña").fill(password);
  await page.getByRole("button", { name: "Entrar" }).click();
  await page.getByPlaceholder("¿Qué tenés en la cabeza?").waitFor();

  // El nombre único aísla el test de las áreas y los objetivos que ya tenga la cuenta.
  const stamp = String(Date.now());
  const area = `Área E2E ${stamp}`;
  const title = `Objetivo E2E ${stamp}`;
  const button = (name: string | RegExp) => page.getByRole("button", { name });
  const filter = page.getByLabel("Filtrar por área");
  const dialog = page.getByRole("dialog");

  await page.goto("/planificacion/areas");
  await button(/^(Nueva área|Crear mi primera área)$/).click();
  await dialog.getByLabel("Nombre").fill(area);
  await button("Crear área").click();
  await expect(dialog).toHaveCount(0);

  await page.goto("/planificacion/objetivos");
  await filter.selectOption({ label: area });
  await button("Crear mi primer objetivo").click();
  await dialog.getByLabel("¿Qué querés lograr?").fill(title);
  await expect(dialog.getByLabel("Área")).toHaveValue(await filter.inputValue());
  await expect(dialog.getByLabel("Horizonte")).toHaveValue("quarter");
  await button("Crear objetivo").click();
  await expect(dialog).toHaveCount(0);
  const card = page.getByRole("heading", { name: title, exact: true });
  await expect(card).toBeVisible();

  await button(`Editar «${title}»`).click();
  await dialog.getByLabel("¿Qué querés lograr?").fill(`${title} editado`);
  await dialog.getByLabel("Horizonte").selectOption({ label: "Largo plazo" });
  await expect(dialog.getByLabel("Trimestre")).toHaveCount(0);
  await button("Guardar cambios").click();
  await expect(dialog).toHaveCount(0);
  await expect(card).toHaveCount(0);

  await page.getByRole("tab", { name: "Mediano plazo" }).click();
  await expect(page.getByRole("heading", { name: `${title} editado` })).toHaveCount(0);
  await page.getByRole("tab", { name: "Largo plazo" }).click();
  await expect(page.getByRole("heading", { name: `${title} editado` })).toBeVisible();

  await page.reload();
  await page.getByRole("tab", { name: "Largo plazo" }).click();
  await filter.selectOption({ label: area });
  await expect(page.getByRole("heading", { name: `${title} editado` })).toBeVisible();

  await button(`Eliminar objetivo · ${title} editado`).click();
  await expect(dialog.getByText(`¿Querés eliminar «${title} editado»?`)).toBeVisible();
  await dialog.getByRole("button", { name: "Eliminar objetivo", exact: true }).click();
  await expect(dialog).toHaveCount(0);
  await expect(page.getByRole("heading", { name: `${title} editado` })).toHaveCount(0);
  // El aviso de sin conexión del marco también es un role=status (vacío): se busca el de este mensaje.
  await expect(page.getByRole("status").filter({ hasText: "Objetivo eliminado." })).toHaveText(
    "Objetivo eliminado.",
  );

  await page.reload();
  await page.getByRole("tab", { name: "Largo plazo" }).click();
  await filter.selectOption({ label: area });
  await expect(
    page.getByRole("heading", { name: `¿Qué querés lograr a largo plazo?` }),
  ).toBeVisible();
  await expect(page.getByRole("heading", { name: `${title} editado` })).toHaveCount(0);
});
