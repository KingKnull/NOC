// Local font integrity, CSS typography lint, and optional production packaging.
import assert from "node:assert/strict";
import { createHash } from "node:crypto";
import { readFileSync, readdirSync } from "node:fs";
import { resolve } from "node:path";
import postcss from "../frontend/node_modules/postcss/lib/postcss.mjs";

const root = resolve(import.meta.dirname, "..");
const read = (file) => readFileSync(resolve(root, file));
const manifest = JSON.parse(read("frontend/public/fonts/manifest.json"));
const sources = readdirSync(resolve(root, "frontend/src"))
  .filter((name) => name.endsWith(".css"))
  .map((name) => ({ name, css: read(`frontend/src/${name}`).toString() }));
const fontCSS = sources.find(({ name }) => name === "fonts.css").css;
const declared = new Set();
for (const { name, css } of sources) {
  assert.ok(!/(?:url\(|@import\s+)[\s"']*(?:https?:)?\/\//i.test(css), `${name}: remote CSS/font dependency`);
  const parsed = postcss.parse(css);
  parsed.walkDecls((decl) => {
    if (/^(font-size|font-weight|font|font-family)$/.test(decl.prop)) {
      assert.ok(name === "tokens.css" || name === "typography.css" || name === "fonts.css", `${name}: typography must use the centralized roles`);
      if (name === "typography.css") assert.ok(/var\(|inherit/.test(decl.value), `${decl.prop}: use a token, not ${decl.value}`);
    }
    if (decl.prop === "line-height") assert.ok(/var\(|^0$/.test(decl.value), `${name}: line height must use a token`);
    if (decl.prop === "font-size" || decl.prop.startsWith("--font-size-")) {
      for (const match of decl.value.matchAll(/([\d.]+)(px|rem)/g)) assert.ok(Number(match[1]) * (match[2] === "rem" ? 16 : 1) >= 11, `${name}: text below 11px`);
    }
  });
  parsed.walkAtRules("font-face", (face) => {
    const family = face.nodes.find((n) => n.prop === "font-family")?.value.replaceAll('"', "");
    declared.add(family);
  });
}
for (const family of ["Inter", "JetBrains Mono", manifest.arabicPrimary.fallback]) assert.ok(declared.has(family), `${family}: missing local font-face`);
if (manifest.arabicPrimary.status === "bundled") assert.ok(declared.has(manifest.arabicPrimary.family), `${manifest.arabicPrimary.family}: missing local font-face`);
for (const asset of manifest.assets) {
  const bytes = read(`frontend/public/fonts/${asset.file}`);
  assert.equal(bytes.toString("ascii", 0, 4), "wOF2", `${asset.file}: invalid WOFF2 signature`);
  assert.ok(bytes.length > 48 && bytes.readUInt16BE(12) > 0 && bytes.readUInt32BE(16) > 0, `${asset.file}: invalid WOFF2 header`);
  assert.equal(bytes.readUInt32BE(8), bytes.length, `${asset.file}: truncated WOFF2`);
  assert.equal(bytes.length, asset.bytes, `${asset.file}: incorrect asset size`);
  assert.equal(createHash("sha256").update(bytes).digest("hex"), asset.sha256, `${asset.file}: integrity mismatch`);
  assert.ok(fontCSS.includes(`/fonts/${asset.file}`), `${asset.file}: not declared`);
  const license = read(`frontend/public/fonts/${asset.license}`).toString();
  assert.match(license, /SIL OPEN FONT LICENSE/);
  assert.match(license, /Copyright/i);
}
assert.match(read("frontend/public/fonts/OFL.txt").toString(), /Copyright 2017 IBM/);
assert.match(read("frontend/public/fonts/OFL.txt").toString(), /SIL OPEN FONT LICENSE/);

if (process.argv.includes("--dist")) {
  const built = readdirSync(resolve(root, "frontend/dist/assets")).filter((name) => name.endsWith(".css"))
    .map((name) => read(`frontend/dist/assets/${name}`).toString()).join("\n");
  assert.ok(built.length, "Production CSS missing");
  assert.ok(!/url\([\s"']*(?:https?:)?\/\//i.test(built), "Production CSS contains a remote asset");
  for (const asset of manifest.assets) {
    assert.ok(built.includes(`/fonts/${asset.file}`), `${asset.file}: missing production declaration`);
    assert.deepEqual(read(`frontend/dist/fonts/${asset.file}`), read(`frontend/public/fonts/${asset.file}`), `${asset.file}: incorrectly packaged`);
    assert.deepEqual(read(`frontend/dist/fonts/${asset.license}`), read(`frontend/public/fonts/${asset.license}`), `${asset.file}: license not packaged`);
  }
  console.log("Production font assets and licenses match the source assets byte for byte.");
}
if (process.argv.includes("--require-arabic")) {
  assert.equal(manifest.arabicPrimary.status, "bundled", "IBM Plex Sans Arabic remains unavailable; Cairo is the disclosed offline fallback.");
  assert.ok(declared.has("IBM Plex Sans Arabic"), "IBM Plex Sans Arabic is not declared");
}
console.log(`Typography lint and ${manifest.assets.length} local WOFF2 integrity/license checks passed. No remote font services.`);
if (manifest.arabicPrimary.status !== "bundled") console.log("Incomplete requirement: IBM Plex Sans Arabic is unavailable. Local Cairo Arabic 400/500/600 is bundled as fallback.");
