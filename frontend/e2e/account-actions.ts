import { expect, type Page } from "@playwright/test";
export async function accountAction(page: Page, name: RegExp) {
  const mobileMenu = page.getByRole("button", { name: "Open navigation", exact: true });
  const openedNavigation = await mobileMenu.isVisible();
  if (openedNavigation) await mobileMenu.click();
  const action = page.getByRole("button", { name });
  const open = page.locator(".account-popover:popover-open");
  if (!await open.count()) await page.locator(".identity").click();
  await action.click();
  if (await open.count()) {
    await page.keyboard.press("Escape");
    await expect(open).toHaveCount(0);
  }
  if (openedNavigation && await page.locator(".sidebar.mobile-open").count()) await page.locator(".sidebar-close").click();
}
