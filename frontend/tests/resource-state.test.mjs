import assert from "node:assert/strict";
import test from "node:test";
import { loadUI } from "./support/load-ui.mjs";
const { errorMessage, failed, loading, ready, resourceClaim, retainFailure } = await loadUI(`export {
  errorMessage, failed, loading, ready, resourceClaim, retainFailure,
} from './src/resourceState';`);

const none = () => true;
const some = () => false;

test("a failed read is never reported as still reading or as empty", () => {
  // The original defect: a failure left the value null, so the surface kept
  // saying "Reading platform state" and never admitted the read had failed.
  assert.equal(resourceClaim(loading(), none), "reading");
  assert.equal(resourceClaim(failed("dependency unreachable"), none), "failed");
  // A failure must not be able to claim absence of data, even with an empty predicate.
  assert.notEqual(resourceClaim(failed("dependency unreachable"), none), "empty");
  // Nor may a pending read claim an empty estate.
  assert.notEqual(resourceClaim(loading(), none), "empty");
});
test("only a completed successful read can claim emptiness", () => {
  assert.equal(resourceClaim(ready([]), none), "empty");
  assert.equal(resourceClaim(ready([1]), some), "loaded");
  // A genuine empty result is distinct from a failure with no value.
  assert.notEqual(resourceClaim(ready([]), none), resourceClaim(failed("x"), none));
});
test("a success elsewhere does not clear a failed resource", () => {
  // A snapshot reload clears the shared banner; the failed audit read must stay
  // failed rather than silently becoming "loaded" or "empty".
  const denied = failed("access denied");
  assert.deepEqual(retainFailure(denied, ""), denied);
  assert.equal(resourceClaim(retainFailure(denied, ""), none), "failed");
  // A ready resource keeps its value, including a genuine empty result.
  assert.equal(resourceClaim(retainFailure(ready([]), "later error"), none), "empty");
});
test("a failure always carries a usable message", () => {
  assert.equal(errorMessage(new Error("socket closed")), "socket closed");
  assert.equal(errorMessage({ message: "forbidden" }), "forbidden");
  for (const bad of [null, undefined, "", {}, { message: 42 }, { message: "" }]) {
    assert.equal(errorMessage(bad), "The request could not be completed.");
  }
});

// Render the panel through the same component the app uses.
const { PlatformPanel, createElement, renderToStaticMarkup } = await loadUI(
  "export { PlatformPanel } from './src/PlatformPanel';",
);
const panel = (state) => renderToStaticMarkup(createElement(PlatformPanel, { state }));

test("a failed platform read says so instead of claiming to be reading", () => {
  // Before this change a failure left the value null and the panel rendered
  // "Reading platform state" indefinitely.
  const failedPanel = panel(failed("dependency unreachable"));
  assert.match(failedPanel, /Platform state unavailable/);
  assert.match(failedPanel, /dependency unreachable/);
  assert.match(failedPanel, /not an empty fleet/);
  assert.doesNotMatch(failedPanel, /Reading platform state/);
  // The pending state is still distinct and readable.
  const pending = panel(loading());
  assert.match(pending, /Reading platform state/);
  assert.doesNotMatch(pending, /unavailable/);
});
