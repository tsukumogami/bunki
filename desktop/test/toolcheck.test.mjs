// Unit tests for the tool-check page's words, run under plain Node with
// `npm test`; Node strips the types from the .ts module it imports.
import { test } from "node:test";
import assert from "node:assert/strict";
import { spawnSync } from "node:child_process";
import { readdirSync, readFileSync } from "node:fs";
import { join } from "node:path";
import {
  CLAUDE_INSTALL_PAGE,
  INSTALL_COMMANDS,
  PLUGIN_COMMANDS,
  SETUP_SCHEMA,
  SIGN_IN_FAILING_SENTENCE,
  SIGN_IN_FIX,
  SIGN_IN_ITEM_ID,
  SIGN_IN_UNKNOWN_SENTENCE,
  describeToolCheck,
  needsToolCheck,
  toSetupLine,
} from "../src/shared/toolcheck.ts";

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
        minimum: "0.71.0",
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
      needed: "0.71.0",
      install: "https://github.com/tsukumogami/niwa",
      problem: "not found",
      fixNote: "To install or update niwa, run this in a terminal:",
      fix: "curl -fsSL https://raw.githubusercontent.com/tsukumogami/niwa/main/install.sh | sh",
    },
    {
      name: "koto",
      found: "/home/p/.tsuku/bin/koto",
      version: "0.47.9",
      needed: "0.48.0",
      install: "https://github.com/tsukumogami/koto",
      problem: "too old",
      fixNote: "To install or update koto, run this in a terminal:",
      fix: "curl -fsSL https://raw.githubusercontent.com/tsukumogami/koto/main/install.sh | bash",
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
  assert.equal(text.rows[0].fix, "https://docs.anthropic.com/en/docs/claude-code/setup", "Claude Code gets its install page, not a command");
});

test("the page says when the login shell wasn't read, and why", () => {
  const tools = [{ ...ok("niwa", "0.71.0"), path: null, version: null, problem: "missing" }];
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

const allOk = () => [ok("niwa", "0.71.0"), ok("koto", "0.48.0"), ok("shirabe", "0.66.0"), ok("claude", "2.1.183")];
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
  assert.equal(text.plugin.after, "Then press Check again.");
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

// The setup line: what the main process writes on bunki-core's standard
// input. bunki-core drops a line over 64 KiB, or with a sentence over 500
// characters, more than 4 fix lines or a fix line over 300 characters.

/** Parses a setup line after checking it's one line of JSON under the size limit. */
function parseSetupLine(line) {
  assert.equal(typeof line, "string");
  assert.ok(!line.includes("\n") && !line.includes("\r"), "the setup line holds a line break");
  assert.ok(Buffer.byteLength(line) + 1 <= 64 * 1024, "the setup line is over 64 KiB");
  const doc = JSON.parse(line);
  assert.equal(doc.schema, "bunki-setup/1");
  assert.deepEqual(Object.keys(doc).sort(), ["items", "schema"]);
  assert.ok(Array.isArray(doc.items));
  return doc;
}

const setupReport = (signIn) => ({ shellRead: "ok", shellTimeoutMs: 5000, tools: allOk(), plugin: { problem: "ok", record }, signIn });

test("the setup line for a signed-out Claude Code is one unknown claude-sign-in item that states no fact and refuses no start", () => {
  const doc = parseSetupLine(toSetupLine(setupReport("missing")));
  assert.deepEqual(doc.items, [
    {
      id: "claude-sign-in",
      state: "unknown",
      sentence:
        "Claude Code may not be signed in. Its own check says it isn't, which can be wrong. If a session doesn't start, or says it isn't signed in, run claude auth login in a terminal, then press Check again.",
      fix: ["claude auth login"],
    },
  ]);
});

test("the setup line for a sign-in bunki couldn't tell is one unknown claude-sign-in item saying so", () => {
  const doc = parseSetupLine(toSetupLine(setupReport("unknown")));
  assert.deepEqual(doc.items, [
    {
      id: "claude-sign-in",
      state: "unknown",
      sentence:
        "bunki couldn't tell whether Claude Code is signed in. If a session doesn't start, or says it isn't signed in, run claude auth login in a terminal, then press Check again.",
      fix: ["claude auth login"],
    },
  ]);
});

test("the setup line has no items when Claude Code is signed in, wasn't checked, or the report has no sign-in result", () => {
  for (const signIn of ["ok", "not-checked", undefined]) {
    const line = toSetupLine(setupReport(signIn));
    assert.equal(line, '{"schema":"bunki-setup/1","items":[]}', `signIn ${signIn}`);
    assert.deepEqual(parseSetupLine(line).items, []);
  }
  // A report from before the check existed has no such field at all.
  const old = setupReport("ok");
  delete old.signIn;
  assert.deepEqual(parseSetupLine(toSetupLine(old)).items, []);
});

test("the setup line's words are the exported constants and fit bunki-core's limits", () => {
  assert.equal(SETUP_SCHEMA, "bunki-setup/1");
  assert.equal(SIGN_IN_ITEM_ID, "claude-sign-in");
  assert.equal(SIGN_IN_FIX, "claude auth login");
  for (const sentence of [SIGN_IN_FAILING_SENTENCE, SIGN_IN_UNKNOWN_SENTENCE]) {
    assert.ok(sentence.length > 0 && sentence.length < 500, `a sentence of ${sentence.length} characters`);
    assert.ok(sentence.includes(SIGN_IN_FIX), "the sentence doesn't name the command");
    assert.doesNotMatch(sentence, /\btasks?\b/i);
  }
  for (const signIn of ["missing", "unknown"]) {
    for (const item of parseSetupLine(toSetupLine(setupReport(signIn))).items) {
      assert.ok(item.sentence.length < 500);
      assert.ok(item.fix.length >= 1 && item.fix.length <= 4);
      for (const fix of item.fix) {
        assert.ok(fix.length < 300);
      }
    }
  }
});

test("nothing from the report's paths, versions or details leaks into the setup line", () => {
  const marker = "MARKER-<script>alert(1)</script>-\"quoted\"-\nnewline";
  for (const signIn of ["missing", "unknown", "ok", "not-checked", undefined]) {
    const report = {
      shellRead: "unsupported-shell",
      shell: marker,
      shellTimeoutMs: 5000,
      tools: allOk().map((tool) => ({ ...tool, path: `/home/${marker}/bin`, version: marker, installUrl: marker, detail: marker })),
      plugin: { problem: "ok", record: marker },
      signIn,
      // Not a field of the report; a stray one must not be sent either.
      env: { SECRET_THING: marker },
    };
    const line = toSetupLine(report);
    parseSetupLine(line);
    for (const part of ["MARKER", "script", "quoted", "newline", "/home/", "SECRET_THING"]) {
      assert.ok(!line.includes(part), `"${part}" from the report reached the setup line (signIn ${signIn})`);
    }
  }
});

/** A report with every tool, the plugin and the sign-in in the given problem. */
const allWrong = (problem, plugin, signIn) => ({
  shellRead: "ok",
  shellTimeoutMs: 5000,
  tools: allOk().map((tool) => ({ ...tool, problem, path: "/MARKER/bin", version: "MARKER", installUrl: "MARKER", detail: "MARKER" })),
  plugin: { problem: plugin, record: "/MARKER/record" },
  signIn,
});

test("the setup line names each failing item by one of the six item ids, none twice, inside bunki-core's limits", () => {
  for (const problem of ["missing", "too-old", "unreadable"]) {
    for (const plugin of ["missing", "unreadable"]) {
      const line = toSetupLine(allWrong(problem, plugin, "missing"));
      const { items } = parseSetupLine(line);
      assert.deepEqual(
        items.map((i) => i.id),
        ["niwa", "koto", "shirabe", "claude", "plugin", "claude-sign-in"],
      );
      assert.ok(!line.includes("MARKER"), "something from the report reached the line");
      assert.deepEqual(
        items.map((i) => i.fix),
        [[INSTALL_COMMANDS.niwa], [INSTALL_COMMANDS.koto], [INSTALL_COMMANDS.shirabe], [CLAUDE_INSTALL_PAGE], [...PLUGIN_COMMANDS], [SIGN_IN_FIX]],
      );
      assert.equal(new Set(items.map((i) => i.sentence)).size, 6, "two items say the same");
      for (const item of items) {
        // The sign-in is never failing, whatever its check said.
        assert.equal(item.state, item.id === "claude-sign-in" ? "unknown" : "failing", item.id);
        assert.ok(item.sentence.length < 500 && item.fix.length <= 4 && item.fix.every((f) => f.length < 300), item.id);
        assert.match(item.sentence, /press Check again\.$/, item.id);
        assert.doesNotMatch(item.sentence, /open bunki again|\btasks?\b/i, item.id);
      }
    }
  }
});

test("one failing tool is the setup line's one item, under its own item id", () => {
  for (const name of ["niwa", "koto", "shirabe", "claude"]) {
    const report = setupReport(name === "claude" ? "not-checked" : "ok");
    report.tools = report.tools.map((tool) => (tool.name === name ? { ...tool, problem: "missing" } : tool));
    assert.deepEqual(
      parseSetupLine(toSetupLine(report)).items.map((i) => [i.id, i.state]),
      [[name, "failing"]],
    );
  }
});

test("a tool or the plugin leads to the tool-check page, and a sign-in alone never does", () => {
  for (const signIn of ["ok", "missing", "unknown", "not-checked", undefined]) {
    assert.equal(needsToolCheck(setupReport(signIn)), false, `signIn ${signIn}`);
  }
  for (const problem of ["missing", "too-old", "unreadable"]) {
    for (let i = 0; i < 4; i++) {
      const report = setupReport("ok");
      report.tools = report.tools.map((tool, n) => (n === i ? { ...tool, problem } : tool));
      assert.equal(needsToolCheck(report), true, `${report.tools[i].name} ${problem}`);
    }
  }
  for (const problem of ["missing", "unreadable"]) {
    assert.equal(needsToolCheck({ ...setupReport("ok"), plugin: { problem, record } }), true, `plugin ${problem}`);
  }
});

test("the tool-check page says the sign-in only when it's missing or unknown, and never to open bunki again", () => {
  assert.deepEqual(describeToolCheck(allWrong("missing", "missing", "missing")).signIn, { note: SIGN_IN_FAILING_SENTENCE, command: SIGN_IN_FIX });
  assert.deepEqual(describeToolCheck(allWrong("missing", "missing", "unknown")).signIn, { note: SIGN_IN_UNKNOWN_SENTENCE, command: SIGN_IN_FIX });
  for (const signIn of ["ok", "not-checked", undefined]) {
    assert.equal(describeToolCheck(allWrong("missing", "missing", signIn)).signIn, null);
  }
  const text = describeToolCheck(allWrong("missing", "missing", "missing"));
  assert.match(text.closing, /press Check again\.$/);
  assert.doesNotMatch(JSON.stringify(text), /open bunki again/i);
});

test("every install guide gives the same install commands as the pages do", () => {
  const dir = join(import.meta.dirname, "..", "..", "docs", "install");
  const guides = readdirSync(dir).filter((f) => f.endsWith(".md"));
  assert.ok(guides.length >= 6, "the install guides aren't where this test looks");
  for (const guide of guides) {
    const text = readFileSync(join(dir, guide), "utf8");
    const given = text.split("\n").filter((line) => /^curl .*tsukumogami\/(niwa|koto|shirabe)\//.test(line));
    assert.deepEqual(given, Object.values(INSTALL_COMMANDS), guide);
    for (const command of PLUGIN_COMMANDS) {
      assert.ok(text.includes(`\n${command}\n`), `${guide} lacks ${command}`);
    }
    assert.ok(text.includes(CLAUDE_INSTALL_PAGE), `${guide} lacks Claude Code's page`);
  }
});

test("install.sh prints the same commands for a failed tool or plugin as the pages do", () => {
  const script = readFileSync(join(import.meta.dirname, "..", "..", "install.sh"), "utf8");
  const last = 'main "$@"\n';
  assert.ok(script.endsWith(`\n${last}`), "install.sh no longer ends by calling main");
  const names = Object.keys(INSTALL_COMMANDS);
  const r = spawnSync("/bin/bash", ["-s", "--", ...names], {
    input: `${script.slice(0, -last.length)}\nfor name in "$@"; do tool_command "$name"; done\nplugin_command\n`,
    env: { PATH: "/usr/bin:/bin" },
    encoding: "utf8",
  });
  assert.equal(r.stderr, "");
  assert.deepEqual(r.stdout.trimEnd().split("\n"), [...Object.values(INSTALL_COMMANDS), PLUGIN_COMMANDS.join(" && ")]);
});

test("the setup line for a niwa that's too old names the version needed and carries the command that gets it", () => {
  const report = { ...setupReport("ok"), tools: [{ ...ok("niwa", "0.71.0"), version: "0.70.0", problem: "too-old" }] };
  const [item] = JSON.parse(toSetupLine(report)).items;
  assert.equal(item.sentence, "The niwa bunki found is too old for it. bunki needs 0.71.0 or later. Update it, then press Check again.");
  assert.ok(JSON.stringify(item.fix).includes(INSTALL_COMMANDS.niwa), JSON.stringify(item.fix));
});
