import { test, expect, type Locator, type Page } from "@playwright/test";

const email = process.env.E2E_EMAIL ?? "";
const password = process.env.E2E_PASSWORD ?? "";

test.use({ hasTouch: true });

// Chromium recibe el gesto completo, incluido el arbitraje entre arrastre y scroll.
async function dragTouch(page: Page, card: Locator, target: Locator, cancel = false) {
  const grip = card.locator(".kanban-grip");
  await grip.scrollIntoViewIfNeeded();
  const from = await grip.boundingBox();
  const to = await target.getByRole("heading").boundingBox();
  if (!from || !to) throw new Error("El asa y el destino tienen que estar visibles");
  const session = await page.context().newCDPSession(page);
  const x = from.x + from.width / 2;
  const y = from.y + from.height / 2;
  await session.send("Input.dispatchTouchEvent", { type: "touchStart", touchPoints: [{ x, y }] });
  for (let i = 1; i <= 6; i++) {
    await session.send("Input.dispatchTouchEvent", {
      type: "touchMove",
      touchPoints: [
        { x: x + ((to.x + to.width / 2 - x) * i) / 6, y: y + ((to.y + to.height / 2 - y) * i) / 6 },
      ],
    });
  }
  await expect(target).toHaveAttribute("data-touch-over", "");
  await session.send("Input.dispatchTouchEvent", {
    type: cancel ? "touchCancel" : "touchEnd",
    touchPoints: [],
  });
  await session.detach();
  await expect(page.locator("[data-touch-over],.kanban-touch-preview")).toHaveCount(0);
}

test("Kanban: arrastrar con touch, mover con teclado, delegar a futuro y reactivar en móvil", async ({
  page,
}) => {
  test.skip(!process.env.CI && (!email || !password), "Faltan credenciales de E2E.");
  const title = `Revisar presupuesto ${String(Date.now())}`;
  await page.goto("/login");
  await page.getByLabel("Email").fill(email);
  await page.getByLabel("Contraseña").fill(password);
  await page.getByRole("button", { name: "Entrar" }).click();
  await page.getByPlaceholder("¿Qué tenés en la cabeza?").fill(title);
  await page.getByPlaceholder("¿Qué tenés en la cabeza?").press("Enter");
  const row = page.getByRole("button", { name: new RegExp(title) });
  await row.click();
  const decision = page.getByRole("region", { name: "¿Qué hacemos con esto?" });
  await decision.getByRole("button", { name: "Próxima acción" }).click();
  await decision.getByLabel("Contexto").selectOption({ label: "Roca" });
  await decision.getByLabel("Segmento").selectOption({ index: 1 });
  await decision.getByRole("button", { name: "Guardar" }).click();
  await expect(row).toHaveCount(0);
  await page.getByRole("link", { name: "Kanban" }).click();

  const next = page.getByRole("button", { name: "Contexto siguiente" });
  const prev = page.getByRole("button", { name: "Contexto anterior" });
  await page.setViewportSize({ width: 1240, height: 900 });
  await expect(page.getByText(/Contextos 1–4 de /)).toBeVisible();
  await expect(prev).toBeDisabled();
  await next.press("Enter");
  await expect(page.getByText(/Contextos 2–5 de /)).toBeVisible();
  await prev.click();
  await expect(prev).toBeDisabled();
  await page.setViewportSize({ width: 1920, height: 1080 });
  await expect(next).toBeHidden();
  await page.setViewportSize({ width: 1240, height: 900 });

  const more = page.getByRole("button", { name: `Acciones de "${title}"` });
  const card = page.getByRole("listitem").filter({ has: more });
  const rock = page.getByRole("region", { name: "Roca", exact: true });
  const batch = page.getByRole("region", { name: "Menos de 10 min", exact: true });
  await page.setViewportSize({ width: 390, height: 844 });

  await expect(batch.getByRole("button", { name: "Menos de 10 min" })).toHaveAttribute(
    "aria-expanded",
    "false",
  );
  await dragTouch(page, card, batch, true);
  await expect(rock.getByText(title)).toBeVisible();
  await dragTouch(page, card, batch);
  await expect(batch.getByText(title)).toBeVisible();
  await expect(card).toBeFocused();
  await page.setViewportSize({ width: 1240, height: 900 });
  await expect(prev).toBeVisible();
  if (await prev.isEnabled()) await prev.click();
  await expect(rock).toBeInViewport();
  await dragTouch(page, card, rock);
  await expect(rock.getByText(title)).toBeVisible();
  await expect(card).toBeFocused();
  const move = page.getByRole("button", { name: /Mover a columna/ });
  await more.press("Enter");
  await page.keyboard.press("Tab");
  await expect(move).toBeFocused();
  await page.keyboard.press("Escape");
  await expect(more).toBeFocused();
  // La marca visible refleja la fecha, aunque una acción pueda estar en ambos planes.
  const marked = page.getByRole("listitem").filter({ has: more }).locator(".kanban-day");
  for (const [day, label] of [
    ["hoy", "Para hoy"],
    ["mañana", "Para mañana"],
    ["mañana", ""],
    ["hoy", "Para hoy"],
    ["hoy", ""],
  ] as const) {
    await more.click();
    await page.getByRole("button", { name: `Para ${day} "${title}"` }).click();
    if (label) await expect(marked).toHaveText(label);
    else await expect(marked).toHaveCount(0);
  }
  await more.press("Enter");
  await move.press("Enter");
  const dialog = page.getByRole("dialog");
  await dialog.getByRole("button", { name: "Delegar" }).press("Enter");
  await dialog.getByLabel("Persona a quien delegás").fill("Ana");
  await dialog.getByLabel("Fecha de seguimiento").fill("2099-04-18");
  await dialog.getByRole("button", { name: "Delegar" }).click();
  await expect(card).toBeFocused();
  await expect(card).toContainText("Ana");
  await expect(card).toContainText("2099");

  await page.setViewportSize({ width: 390, height: 844 });
  await expect(next).toBeHidden();
  const section = page.getByRole("button", { name: "Algún día/Tal vez", exact: true });
  await expect(section).toHaveAttribute("aria-expanded", "false");
  await more.click();
  await expect(page.getByRole("button", { name: /Para hoy|Para mañana/ })).toHaveCount(0);
  await page.getByRole("button", { name: /Pasar a Algún día/ }).click();
  await expect(more).toHaveCount(0);
  await section.click();
  await page.getByRole("button", { name: `Reactivar "${title}"` }).click();
  await expect(more).toBeVisible();
  await expect(page.getByRole("button", { name: "Delegar", exact: true })).toHaveAttribute(
    "aria-expanded",
    "true",
  );

  await expect(page.getByRole("button", { name: "Roca", exact: true })).toHaveAttribute(
    "aria-expanded",
    "true",
  );
});
