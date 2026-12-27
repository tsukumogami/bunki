import assert from "node:assert/strict";
import { test } from "node:test";

// Planted: the next commit takes this file out again.
test("a planted page test that fails", () => {
  assert.fail("planted failure");
});
