import type { Page } from "@playwright/test";
export async function accountAction(page: Page, name: RegExp) {
  const action = page.getByRole("button", { name });
  if (!await action.isVisible()) await page.getByRole("button", { name: /^Account preferences for / }).click();
  await action.click();
  const open = page.locator(".account-popover:popover-open");
  if (await open.count()) await page.getByRole("button", { name: /^Account preferences for / }).click();
}
