// Unit tests for the tool-check page's words, run under plain Node with
// `npm test`; Node strips the types from the .ts module it imports.
import { test } from "node:test";
import assert from "node:assert/strict";
import { describeToolCheck } from "../src/shared/toolcheck.ts";

const ok = (name, minimum) => ({
  name,
  path: `/home/p/.tsuku/tools/current/${name}`,
  version: minimum,
  minimum,
  installUrl: `https://github.com/tsukumogami/${name}`,
  problem: "ok",
});

test("niwa missing and koto too old are listed together, with what was found and what's needed", () => {
  const text = describeToolCheck({
    shellRead: "ok",
    tools: [
      {
        name: "niwa",
        path: null,
        version: null,
        minimum: "0.49.0",
        installUrl: "https://github.com/tsukumogami/niwa",
        problem: "missing",
      },
      {
        name: "koto",
        path: "/home/p/.tsuku/bin/koto",
        version: "0.47.9",
        minimum: "0.48.0",
        installUrl: "https://github.com/tsukumogami/koto",
        problem: "too-old",
      },
      ok("shirabe", "0.66.0"),
      ok("claude", "2.1.183"),
    ],
  });
  assert.equal(text.shellNote, null);
  assert.deepEqual(text.rows, [
    {
      name: "niwa",
      found: "none found",
      version: "-",
      needed: "0.49.0",
      install: "https://github.com/tsukumogami/niwa",
      problem: "not found",
    },
    {
      name: "koto",
      found: "/home/p/.tsuku/bin/koto",
      version: "0.47.9",
      needed: "0.48.0",
      install: "https://github.com/tsukumogami/koto",
      problem: "too old",
    },
  ]);
  assert.match(text.heading, /tools/);
});

test("an unreadable version says why", () => {
  const text = describeToolCheck({
    shellRead: "ok",
    tools: [{ ...ok("claude", "2.1.183"), version: null, problem: "unreadable", detail: "timeout" }],
  });
  assert.equal(text.rows.length, 1);
  assert.equal(text.rows[0].name, "Claude Code");
  assert.equal(text.rows[0].version, "couldn't be read: timeout");
});

test("the page says when the login shell wasn't read, and why", () => {
  const tools = [{ ...ok("niwa", "0.49.0"), path: null, version: null, problem: "missing" }];
  const shellTimeoutMs = 5000;
  assert.match(
    describeToolCheck({ shellRead: "timeout", shellTimeoutMs, tools }).shellNote,
    /login shell wasn't read \(it took longer than 5 seconds\)/,
  );
  assert.match(
    describeToolCheck({ shellRead: "timeout", shellTimeoutMs: 12000, tools }).shellNote,
    /it took longer than 12 seconds/,
  );
  assert.match(
    describeToolCheck({ shellRead: "timeout", shellTimeoutMs: 1000, tools }).shellNote,
    /it took longer than 1 second\)/,
  );
  assert.match(
    describeToolCheck({ shellRead: "unsupported-shell", shell: "fish", shellTimeoutMs, tools }).shellNote,
    /login shell wasn't read \(fish isn't bash, zsh or sh\)/,
  );
  assert.match(describeToolCheck({ shellRead: "failed", shellTimeoutMs, tools }).shellNote, /login shell wasn't read/);
  assert.equal(describeToolCheck({ shellRead: "ok", shellTimeoutMs, tools }).shellNote, null);
});
