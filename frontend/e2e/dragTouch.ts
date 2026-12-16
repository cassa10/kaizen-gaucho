import { expect, type Locator, type Page } from "@playwright/test";
// Chromium recibe el gesto completo, incluido el arbitraje entre arrastre y scroll.
export async function dragTouch(
  page: Page,
  grip: Locator,
  target: Locator,
  destination: Locator,
  cancel = false,
) {
  await grip.scrollIntoViewIfNeeded();
  const from = await grip.boundingBox();
  const to = await destination.boundingBox();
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
  await expect(page.locator("[data-touch-over],.touch-drag-preview")).toHaveCount(0);
}
