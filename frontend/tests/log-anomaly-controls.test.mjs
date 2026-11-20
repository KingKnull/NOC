import assert from "node:assert/strict";
import test from "node:test";
import { loadUI } from "./support/load-ui.mjs";

const { detectorUpdateBody } = await loadUI("export { detectorUpdateBody } from './src/LogIntelligence';");

test("detector edits preserve authored sequences and strip server-owned fields", () => {
  const sequences = [{ name: "reviewed order", steps: [{ category: "authentication" }], min_occurrences: 1 }];
  const body = detectorUpdateBody({ definition: { id: "server-id", version: 4, created_at: "server-clock", type: "sequence", window_seconds: 300, threshold: 3.5, min_samples: 5, enabled: true, sequences } }, { threshold: 5 });
  assert.deepEqual(body, { type: "sequence", window_seconds: 300, threshold: 5, min_samples: 5, enabled: true, sequences });
});
