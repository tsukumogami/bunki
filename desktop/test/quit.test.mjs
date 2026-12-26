// Unit tests for holding a quit back until bunki-core has stopped, run under
// plain Node with `npm test`: against a stand-in for the running bunki-core,
// and, for the limits, against the real stop of a stand-in script. Linux and
// macOS only.
import { test } from "node:test";
import assert from "node:assert/strict";
import { chmodSync, mkdtempSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { CLEANING_LINE, MAKE_STOP_TIMEOUT_MS, STOP_TIMEOUT_MS, startCore } from "../src/main/core.ts";
import { CLEANING_WINDOW_MS, holdQuits } from "../src/main/quit.ts";

/** An app running core, which quits as main.ts does; did lists what it did. */
function appWith(core) {
  const did = [];
  let running = core;
  const quit = holdQuits(
    (report) => did.push(`window ${report.kind}`),
    () => did.push("quit"),
  );
  return {
    did,
    openAgain: () => quit.showCleaning(),
    /** Asks the app to quit, and returns whether the quit was held back. */
    ask() {
      let held = false;
      const stopping = running;
      running = null;
      quit.willQuit({ preventDefault: () => (held = true) }, stopping);
      return held;
    },
  };
}

/** An app with one bunki-core whose stop ends when the test says so. */
function app() {
  let onCleaning;
  let end;
  const a = appWith({
    stop: (told) => {
      a.did.push("stop");
      onCleaning = told;
      return new Promise((resolve) => {
        end = resolve;
      });
    },
  });
  return {
    ...a,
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

test("opening bunki again shows the waiting window only while a quit waits for niwa", async (t) => {
  t.mock.timers.enable({ apis: ["setTimeout"] });
  const a = app();
  a.openAgain();
  a.ask();
  a.openAgain();
  assert.deepEqual(a.did, ["stop"], "a window opened before bunki-core said it waits for niwa");
  a.cleaning();
  a.openAgain();
  assert.deepEqual(a.did, ["stop", "window cleaning"], "opening bunki again didn't show the window at once");
  t.mock.timers.tick(CLEANING_WINDOW_MS);
  assert.deepEqual(a.did, ["stop", "window cleaning"], "the window opened a second time by itself");
  await a.stopped();
  a.openAgain();
  assert.deepEqual(a.did, ["stop", "window cleaning", "quit"], "a window opened after bunki-core had stopped");
});

/** The app over a real process that prints first with its address, then once its input closes, and never exits by itself. */
async function appNeverAnswered(t, first, then) {
  const dir = mkdtempSync(join(tmpdir(), "bunki-quit-test-"));
  t.after(() => rmSync(dir, { recursive: true, force: true }));
  const binary = join(dir, "bunki-core");
  // One printf, so the app has read all of it once it has the address.
  writeFileSync(binary, `#!/bin/sh\nprintf 'http://127.0.0.1:7471/\\n${first}'\ncat > /dev/null\nprintf '${then}'\nexec sleep 60\n`);
  chmodSync(binary, 0o755);
  return startCore({ binary, env: { PATH: "/usr/bin:/bin" }, dataDir: "/nonexistent/bunki-core-data" });
}

/** Lets the real clock run for ms while the test holds the mocked one. */
async function realTime(ms) {
  for (const from = Date.now(); Date.now() - from < ms; ) {
    await new Promise((resolve) => setImmediate(resolve));
  }
}

/** Asks for two more quits on the way to limit, counted from the first, and checks the app quits at limit and no sooner. */
async function endsAtLimit(t, a, limit) {
  t.mock.timers.tick(limit / 2);
  assert.ok(a.ask(), "a second quit wasn't held back");
  t.mock.timers.tick(limit / 2 - 1);
  assert.ok(a.ask(), "a third quit wasn't held back");
  // Time for a quit that came too early to show; a slower one would be missed.
  await realTime(500);
  assert.ok(!a.did.includes("quit"), "the app quit before the limit");
  t.mock.timers.tick(1);
  t.mock.timers.reset();
  for (const from = Date.now(); !a.did.includes("quit") && Date.now() - from < 10_000; ) {
    await realTime(20);
  }
  assert.equal(a.did.at(-1), "quit", "the app was still held back after the limit");
  assert.ok(!a.ask(), "the quit after the stop was held back");
}

test("a second and a third quit end at the stop limit when bunki-core never answers", async (t) => {
  const a = appWith(await appNeverAnswered(t, "", ""));
  t.mock.timers.enable({ apis: ["setTimeout"] });
  assert.ok(a.ask());
  await endsAtLimit(t, a, STOP_TIMEOUT_MS);
  assert.deepEqual(a.did, ["quit"], "a window opened, though bunki-core said nothing");
});

for (const [when, first, then] of [
  ["once it's told to stop", "", `${CLEANING_LINE}\\n`],
  // As after its server failed during a make.
  ["before the app quits", `${CLEANING_LINE}\\n`, ""],
]) {
  test(`a second and a third quit end at the clean-up's limit when bunki-core says ${when} that it waits for niwa, and never exits`, async (t) => {
    const core = await appNeverAnswered(t, first, then);
    // The test turns the clock, so a slow machine can't use up the stop limit
    // before the app has read the line.
    t.mock.timers.enable({ apis: ["setTimeout"] });
    let a;
    await new Promise((resolve) => {
      a = appWith({
        stop: (told) =>
          core.stop((report) => {
            told(report);
            setImmediate(resolve);
          }),
      });
      assert.ok(a.ask());
      assert.ok(a.ask(), "a quit before the app had read the line wasn't held back");
    });
    await endsAtLimit(t, a, MAKE_STOP_TIMEOUT_MS);
    assert.deepEqual(a.did, ["window cleaning", "quit"]);
  });
}
