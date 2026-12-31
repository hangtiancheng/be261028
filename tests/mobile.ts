import assert from "node:assert/strict";
import { randomUUID } from "node:crypto";
import { test } from "node:test";
import { chromium, type Page } from "playwright";

const phone = { width: 320, height: 568 };
const landscape = { width: 568, height: 320 };

async function checkWidths(page: Page, section: string) {
  for (const viewport of [
    phone,
    { width: 390, height: 844 },
    landscape,
    { width: 768, height: 1024 },
    { width: 1280, height: 800 },
  ]) {
    await page.setViewportSize(viewport);
    const fits = await page.evaluate(
      () =>
        document.documentElement.scrollWidth <= window.innerWidth &&
        Array.from(
          document.querySelectorAll("[data-modal-panel], [role=dialog]"),
        ).every((el) => el.scrollWidth <= el.clientWidth),
    );
    assert.ok(
      fits,
      `${section} overflows at ${viewport.width}×${viewport.height}`,
    );
  }
  await page.setViewportSize(phone);
}

test("mobile storefront, landscape payment, refund and administration", async (t) => {
  const browser = await chromium.launch();
  t.after(() => browser.close());
  const password = process.env.BE_ADMIN_PASSWORD;
  const page = await browser.newPage({
    viewport: phone,
    hasTouch: true,
    isMobile: true,
    timezoneId: "America/New_York",
    httpCredentials: password ? { username: "admin", password } : undefined,
  });
  const errors: string[] = [];
  page.on("pageerror", (error) => errors.push(error.message));
  page.setDefaultTimeout(12000);
  const click = (name: string) =>
    page.getByRole("button", { name, exact: true }).click();

  await page.goto("http://127.0.0.1:8091/#/?goodsId=9890002");
  await page
    .getByPlaceholder("Username")
    .fill(randomUUID().replaceAll("-", "").repeat(2));
  await checkWidths(page, "login");
  await click("Sign in");
  await page.getByText("Two-person group-buy kit").waitFor();
  await checkWidths(page, "storefront");
  await page.getByRole("button", { name: /Start a team/ }).click();
  await page.getByRole("dialog").waitFor();
  await checkWidths(page, "payment");
  await page.setViewportSize(landscape);
  await click("Confirm payment");
  await page.getByText("Payment settled").waitFor();
  await page.locator(".team-card").first().waitFor();
  await checkWidths(page, "teams");
  await click("Refund");
  await page.getByText("Refund successful").waitFor();
  await click("Admin");
  const card = page.locator(".admin-card").first();
  await card.waitFor();
  await checkWidths(page, "activities");
  await card.getByRole("button", { name: "Edit" }).click();
  await page.getByText("Save changes").waitFor();
  await checkWidths(page, "edit activity");
  assert.ok(
    await page.locator('input[type="datetime-local"]').first().inputValue(),
  );
  await click("Cancel");
  await click("Create activity");
  await page.locator("[data-modal-panel]").waitFor();
  await checkWidths(page, "create activity");
  await click("Cancel");
  await click("Dynamic config");
  await page.getByLabel("cutRange value").waitFor();
  await checkWidths(page, "dynamic configuration");
  assert.deepEqual(errors, []);
});
