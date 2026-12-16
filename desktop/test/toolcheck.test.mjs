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

const allOk = () => [ok("niwa", "0.49.0"), ok("koto", "0.48.0"), ok("shirabe", "0.66.0"), ok("claude", "2.1.183")];
const record = "/home/p/.claude/plugins/installed_plugins.json";

test("with every tool fine and the shirabe plugin missing, the page names the plugin and gives the guides' commands", () => {
  const text = describeToolCheck({ shellRead: "ok", tools: allOk(), plugin: { problem: "missing", record } });
  assert.deepEqual(text.rows, []);
  assert.equal(text.heading, "bunki needs the shirabe plugin for Claude Code before it can start");
  assert.ok(text.plugin !== null);
  assert.match(text.plugin.note, /Claude Code doesn't have the shirabe plugin/);
  assert.ok(text.plugin.note.includes(record), "the note names the record it read");
  assert.match(text.plugin.note, /Sessions run shirabe's skills through that plugin/);
  // The two user-scope commands docs/install gives, exactly.
  assert.deepEqual(text.plugin.commands, [
    'claude plugin marketplace add "tsukumogami/shirabe" --scope user',
    "claude plugin install shirabe@shirabe --scope user",
  ]);
  assert.equal(text.plugin.after, "Then open bunki again.");
});

test("an unreadable plugin record says bunki couldn't tell, with the same commands", () => {
  const text = describeToolCheck({ shellRead: "ok", tools: allOk(), plugin: { problem: "unreadable", record } });
  assert.match(text.plugin.note, /couldn't read Claude Code's list of installed plugins/);
  assert.equal(text.plugin.commands.length, 2);
});

test("a missing plugin beside a missing tool counts in the heading", () => {
  const tools = allOk();
  tools[0] = { ...tools[0], path: null, version: null, problem: "missing" };
  const text = describeToolCheck({ shellRead: "ok", tools, plugin: { problem: "missing", record } });
  assert.equal(text.rows.length, 1);
  assert.equal(text.heading, "bunki needs these tools before it can start");
  assert.ok(text.plugin !== null);
});

test("with the shirabe plugin present nothing about it shows, and a missing tool reads as before", () => {
  const tools = allOk();
  tools[1] = { ...tools[1], path: null, version: null, problem: "missing" };
  const text = describeToolCheck({ shellRead: "ok", tools, plugin: { problem: "ok", record } });
  assert.equal(text.plugin, null);
  assert.equal(text.heading, "bunki needs one more tool before it can start");
  assert.equal(text.rows.length, 1);
});

test("every plugin word says session, never task", () => {
  for (const problem of ["missing", "unreadable"]) {
    const text = describeToolCheck({ shellRead: "ok", tools: allOk(), plugin: { problem, record } });
    const words = [text.heading, text.plugin.note, text.plugin.after].join(" ");
    assert.doesNotMatch(words, /\btasks?\b/i);
  }
});
