import { strict as assert } from "node:assert";
import { test } from "node:test";
import { nameHolds, seeks } from "../src/find";

test("a name holds what was typed in any letter case, anywhere in it", () => {
  assert.ok(nameHolds("Import from file", "FROM"));
  assert.ok(nameHolds("IMPORT", "port"));
  assert.ok(nameHolds("flaky upload test", "d t"), "a blank inside counts");
  assert.ok(!nameHolds("flaky upload test", "dt"));
  assert.ok(!nameHolds("import", "imports"));
});

test("blanks around what was typed don't count, and blanks alone seek nothing", () => {
  assert.ok(nameHolds("import from file", "  file "));
  assert.ok(!seeks("  "));
  assert.ok(!seeks(""));
  assert.ok(seeks(" a"));
});

test("an accented letter is found however it's written, and so is a sigma at a word's end", () => {
  assert.ok(nameHolds("caf\u0065\u0301", "CAF\u00c9"));
  assert.ok(nameHolds("\u03bf\u03b4\u03cc\u03c2", "\u039f\u0394\u038c\u03a3"));
  assert.ok(nameHolds("\u03c3\u03b1\u03c2", "\u03a3"));
  assert.ok(nameHolds("\u03b1\u03c2", "\u03a3"), "the one at the word's end alone");
});

test("a sign that has a meaning in a pattern is only itself", () => {
  assert.ok(nameHolds("release 2.4", "2.4"));
  assert.ok(!nameHolds("release 214", "2.4"));
  assert.ok(nameHolds("fix [ui] (again", "] ("));
});
