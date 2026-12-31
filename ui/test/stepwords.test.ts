// A workflow state's name in words, and which workflow the header names.
import { strict as assert } from "node:assert";
import { test } from "node:test";
import { latestRun, stepWords } from "../src/stepWords";
import type { StepRun } from "../src/types";

test("a state's name reads as words", () => {
  for (const [state, words] of [
    ["running_the_tests", "Running the tests"],
    ["implementation", "Implementation"],
    ["take-issue", "Take issue"],
    ["pr__creation--now", "Pr creation now"],
    ["_done_", "Done"],
    ["reads_the_API", "Reads the API"],
    ["étape_deux", "Étape deux"],
    ["__", ""],
    ["", ""],
  ] as const) {
    assert.equal(stepWords(state), words, state);
  }
});

function run(id: string, last_activity: string): StepRun {
  return { id, state: "s", last_activity };
}

test("the workflow that was active last is the one named, whatever the order and the clock's offset", () => {
  const early = run("early", "2026-12-16T22:52:03.101Z");
  const late = run("late", "2026-12-16T20:00:00-05:00");
  assert.equal(latestRun([early, late])?.id, "late");
  assert.equal(latestRun([late, early])?.id, "late");
  assert.equal(latestRun([]), undefined);
});

test("a time that can't be read counts as the oldest, and the first of two alike is named", () => {
  const unread = run("unread", "yesterday");
  assert.equal(latestRun([unread, run("read", "1960-01-01T00:00:00Z")])?.id, "read");
  assert.equal(latestRun([unread])?.id, "unread");
  assert.equal(latestRun([run("a", "2026-12-16T22:00:00Z"), run("b", "2026-12-16T22:00:00Z")])?.id, "a");
});
