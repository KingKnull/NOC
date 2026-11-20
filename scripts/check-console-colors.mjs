// Measured WCAG checks for the shared palette, independent of component layout.
import { readFileSync, readdirSync, writeFileSync } from "node:fs";
import { resolve } from "node:path";
import postcss from "../frontend/node_modules/postcss/lib/postcss.mjs";
const root = resolve(import.meta.dirname, "..");
const palette = postcss.parse(readFileSync(resolve(root, "frontend/src/tokens.css"), "utf8"));
const dark = {}, light = {};
palette.walkRules(rule => {
  if (rule.selector !== ":root" && rule.selector !== ".theme-light") return;
  rule.walkDecls(decl => { if (decl.prop.startsWith("--")) (rule.selector === ":root" ? dark : light)[decl.prop] = decl.value; });
});
const themes = { dark, light: { ...dark, ...light } };
function color(tokens, key) {
  const value = tokens[key];
  if (/^var\(--[\w-]+\)$/.test(value)) return color(tokens, value.slice(4, -1));
  if (!/^#[\da-f]{6}$/i.test(value)) throw new Error(`Invalid solid color ${key}: ${value}`);
  return [1, 3, 5].map(index => parseInt(value.slice(index, index + 2), 16) / 255);
}
function luminance(rgb) {
  const linear = rgb.map(v => v <= .04045 ? v / 12.92 : ((v + .055) / 1.055) ** 2.4);
  return linear[0] * .2126 + linear[1] * .7152 + linear[2] * .0722;
}
const results = [], failures = [];
function measure(theme, foreground, background, minimum) {
  const a = luminance(color(themes[theme], foreground)), b = luminance(color(themes[theme], background));
  const ratio = (Math.max(a, b) + .05) / (Math.min(a, b) + .05);
  const result = { theme, foreground, background, ratio, minimum, passed: ratio >= minimum };
  results.push(result); if (!result.passed) failures.push(result);
}
for (const theme of Object.keys(themes)) {
  for (const background of ["--bg", "--shell-bg", "--surface", "--surface-deep", "--surface-raised", "--hover"]) {
    for (const foreground of ["--text", "--subtle", "--muted-fg", "--dim", "--accent", "--critical-fg", "--high-fg", "--warning-fg", "--info-fg", "--status-ok-fg", "--suppressed-fg"]) measure(theme, foreground, background, 4.5);
    measure(theme, "--border-strong", background, 3);
  }
  for (const state of ["status-ok", "critical", "high", "warning", "info", "suppressed", "neutral", "unknown", "offline"]) {
    measure(theme, `--${state}-fg`, `--${state}-bg`, 4.5);
    measure(theme, `--${state}-border`, `--${state}-bg`, 3);
  }
  measure(theme, "--on-accent", "--accent-fill", 4.5);
  measure(theme, "--on-accent", "--accent-hover", 4.5);
}
for (const file of readdirSync(resolve(root, "frontend/src")).filter(name => name.endsWith(".css") && name !== "tokens.css")) {
  postcss.parse(readFileSync(resolve(root, "frontend/src", file), "utf8")).walkDecls(decl => {
    if (/(?:#[\da-f]{3,8}\b|\brgba?\(|\bhsla?\()/i.test(decl.value)) failures.push({ file, property: decl.prop, value: decl.value, passed: false });
    if (decl.prop === "color" && /var\(--(?:critical|high|warning|info|status-ok|muted)\)/.test(decl.value)) failures.push({ file, property: decl.prop, value: decl.value, reason: "Use the accessible semantic foreground token", passed: false });
  });
}
const report = { checks: results.length, results, failures };
// The standalone browser icon cannot inherit document CSS. Its exported colors
// must match the authoritative dark tokens rather than silently drifting.
const icon = readFileSync(resolve(root, "frontend/public/favicon.svg"), "utf8");
for (const [attribute, token] of [["fill", "--bg"], ["stroke", "--accent"]]) {
  const hex = "#" + color(dark, token).map(channel => Math.round(channel * 255).toString(16).padStart(2, "0")).join("");
  if (!icon.toLowerCase().includes(`${attribute}="${hex}"`)) failures.push({ asset: "favicon.svg", token, reason: "Static icon must match its source palette token", passed: false });
}
if (process.argv[2]) writeFileSync(resolve(root, process.argv[2]), JSON.stringify(report, null, 2) + "\n");
if (failures.length) { console.error(JSON.stringify(failures, null, 2)); process.exitCode = 1; }
else console.log(`${results.length} dark/light text, control and semantic-state contrast checks pass; no component color literals.`);
