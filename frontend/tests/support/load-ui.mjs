import { build } from "esbuild";
import { mkdtemp, writeFile, rm } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join, resolve } from "node:path";
import { createRequire } from "node:module";

// Exercise the real TSX and React server renderer without requiring a listener.
// This is component/markup coverage; it does not qualify browser behavior.
export async function loadUI(entry) {
  const directory = await mkdtemp(join(tmpdir(), "aether-atlas-ui-"));
  const filename = join(directory, "test-ui.cjs");
  try {
    const result = await build({
      stdin: {
        contents: `${entry}\nexport { renderToStaticMarkup } from 'react-dom/server';\nexport { createElement } from 'react';`,
        resolveDir: resolve(import.meta.dirname, "../.."), loader: "tsx",
      },
      bundle: true, write: false, platform: "node", format: "cjs", jsx: "automatic",
      logLevel: "silent",
    });
    await writeFile(filename, result.outputFiles[0].contents);
    const require = createRequire(import.meta.url);
    const module = require(filename);
    delete require.cache[filename];
    return module;
  } finally {
    await rm(directory, { recursive: true, force: true });
  }
}
