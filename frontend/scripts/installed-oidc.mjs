import { readFile, writeFile } from "node:fs/promises";
import assert from "node:assert/strict";
import { chromium, expect } from "@playwright/test";

// Real provider and API only. Temporary SPKI trust is limited to the lab key;
// broad certificate-error bypass and API response fulfillment are forbidden.
const settings = JSON.parse(await readFile(process.env.NOC_OIDC_BROWSER_SETTINGS, "utf8"));
const origin = process.env.NOC_OIDC_API;
assert.equal(new URL(origin).hostname, "127.0.0.1");
assert.equal(new URL(origin).protocol, "https:");
const mode = process.env.NOC_OIDC_BROWSER_MODE;
const result = { checks: [], session: null };
const browser = await chromium.launch({ executablePath: process.env.NOC_CHROME_BIN || "/usr/bin/google-chrome",
  args: ["--ignore-certificate-errors-spki-list=" + settings.spki] });
const context = await browser.newContext({ ignoreHTTPSErrors: false, viewport: { width: 1440, height: 1000 } });
const page = await context.newPage();
const unexpected = [];
page.on("request", request => {
  const url = new URL(request.url());
  if (!["data:", "blob:"].includes(url.protocol) && ![new URL(origin).origin, new URL(settings.issuer).origin].includes(url.origin)) unexpected.push(url.origin);
});
let authorization, callback, stage = "initial_login";
page.on("request", request => {
  const url = new URL(request.url());
  if (url.pathname.endsWith("/protocol/openid-connect/auth")) authorization = url;
  if (url.origin === origin && url.pathname === "/auth/callback") callback = url;
});
try {
  if (mode === "login") {
    stage = "untrusted_certificate";
    const negativePage = await context.newPage();
    try {
      await assert.rejects(negativePage.goto(process.env.NOC_OIDC_UNTRUSTED_API), /ERR_CERT_AUTHORITY_INVALID/);
      result.checks.push("untrusted_certificate_refused");
    } finally { await negativePage.close(); }
  }
  stage = "initial_login";
  await page.goto(origin);
  await expect(page.getByRole("link", { name: "Sign in with local identity" })).toBeVisible();
  await page.getByRole("link", { name: "Sign in with local identity" }).focus();
  await page.keyboard.press("Enter");
  await expect(page.locator("#username")).toBeVisible();
  const actor = mode === "unknown" ? settings.unknown : settings.enrolled;
  await page.locator("#username").fill(actor.username);
  await page.locator("#password").fill(actor.password);
  stage = "provider_submission";
  const callbackResponse = mode === "disabled" ? null : page.waitForResponse(response => new URL(response.url()).origin === origin && new URL(response.url()).pathname === "/auth/callback");
  await page.locator("#kc-login").click();
  stage = "authorization_parameters";
  assert.equal(authorization.searchParams.get("code_challenge_method"), "S256");
  assert.ok(authorization.searchParams.get("code_challenge").length >= 43);
  assert.ok(authorization.searchParams.get("state").length >= 32);
  assert.ok(authorization.searchParams.get("nonce").length >= 32);
  result.checks.push("real_keycloak_authorization_pkce_nonce");
  if (mode === "disabled") {
    stage = "provider_disabled_refusal";
    await expect(page.getByText(/Invalid username or password|Account is disabled/i).first()).toBeVisible();
    assert.equal((await context.cookies(origin)).filter(cookie => cookie.name === "noc_session").length, 0);
    result.checks.push("disabled_provider_identity_refused_new_login");
  } else {
    stage = "callback_response";
    const response = await callbackResponse;
    if (["unknown", "wrong_mapping"].includes(mode)) {
      assert.equal(response.status(), 403);
      assert.equal((await response.json()).code, "membership_required");
      assert.equal((await context.cookies(origin)).filter(cookie => cookie.name === "noc_session").length, 0);
      result.checks.push("unenrolled_exact_identity_denied");
    } else {
      assert.equal(response.status(), 303);
      await expect(page.getByRole("heading", { name: "Command center", exact: true }).first()).toBeVisible();
      const me = await page.evaluate(async () => {
        const response = await fetch("/api/v1/me");
        if (!response.ok) throw new Error("principal unavailable");
        return response.json();
      });
      assert.equal(me.id, settings.localUserID);
      const cookies = await context.cookies(origin);
      const session = cookies.find(cookie => cookie.name === "noc_session");
      assert.ok(session?.secure && session.httpOnly && session.sameSite === "Lax");
      assert.equal(cookies.filter(cookie => cookie.name === "noc_oidc_state").length, 0);
      assert.ok(me.csrf_token?.length >= 32);
      result.session = { token: session.value, csrf: me.csrf_token };
      result.authorization = authorization.toString();
      result.callback = callback.toString();
      await page.reload();
      await expect(page.getByRole("heading", { name: "Command center", exact: true }).first()).toBeVisible();
      result.checks.push("real_postgresql_session_secure_cookie_keyboard_login_reload");
      if (mode === "logout") {
        stage = "browser_logout";
        await page.getByTitle("Sign out", { exact: true }).click();
        await expect(page.getByRole("link", { name: "Sign in with local identity" })).toBeVisible();
        assert.equal((await context.cookies(origin)).filter(cookie => cookie.name === "noc_session").length, 0);
        result.checks.push("browser_logout_cookie_removed");
      }
    }
  }
  assert.deepEqual(unexpected, []);
  result.checks.push("requests_stayed_in_loopback_lab_origins");
  await writeFile(process.env.NOC_OIDC_BROWSER_RESULT, JSON.stringify(result), { mode: 0o600 });
  console.log("NOC_OIDC_BROWSER " + JSON.stringify({ mode, checks: result.checks }));
} catch (error) {
  let detail = String(error.message).split("\n")[0];
  for (const secret of [settings.enrolled.password, settings.unknown.password, settings.clientSecret, settings.adminPassword, result.session?.token, result.session?.csrf].filter(Boolean)) detail = detail.replaceAll(secret, "[redacted]");
  detail = detail.replace(/https?:\/\/\S+/g, "[lab URL]");
  console.error("Installed OIDC browser assertion failed in " + mode + "/" + stage + ": " + detail);
  process.exitCode = 1;
} finally {
  await context.close();
  await browser.close();
}
