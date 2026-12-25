// Unit tests for holding a quit back until bunki-core has stopped, run under
// plain Node with `npm test` against a stand-in for the running bunki-core.
import { test } from "node:test";
import assert from "node:assert/strict";
import { CLEANING_WINDOW_MS, holdQuits } from "../src/main/quit.ts";

/** An app with one bunki-core whose stop ends when the test says so. */
function app() {
  const did = [];
  let onCleaning;
  let end;
  let running = {
    stop: (told) => {
      did.push("stop");
      onCleaning = told;
      return new Promise((resolve) => {
        end = resolve;
      });
    },
  };
  const quit = holdQuits(
    (report) => did.push(`window ${report.kind}`),
    () => did.push("quit"),
  );
  return {
    did,
    /** Quits as main.ts does, and returns whether the quit was held back. */
    ask() {
      let held = false;
      const stopping = running;
      running = null;
      quit.willQuit({ preventDefault: () => (held = true) }, stopping);
      return held;
    },
    cleaning: () => onCleaning({ kind: "cleaning" }),
    async stopped() {
      end();
      await new Promise((resolve) => setImmediate(resolve));
    },
  };
}

test("a second quit waits for bunki-core too, before it has said whether niwa is cleaning up", async (t) => {
  t.mock.timers.enable({ apis: ["setTimeout"] });
  const a = app();
  assert.ok(a.ask(), "the first quit wasn't held back");
  assert.ok(a.ask(), "a second quit ended the app before bunki-core had stopped");
  a.cleaning();
  t.mock.timers.tick(CLEANING_WINDOW_MS);
  assert.deepEqual(a.did, ["stop", "window cleaning"]);
  assert.ok(a.ask(), "a quit during niwa's clean-up ended the app");
  await a.stopped();
  assert.deepEqual(a.did, ["stop", "window cleaning", "quit"]);
  assert.ok(!a.ask(), "the quit after the stop was held back");
});
