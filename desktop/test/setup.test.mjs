// Unit tests for the setup check, run under plain Node with `npm test`
// against stand-in claude and gh scripts; Node strips the types from the .ts
// modules it imports. No real claude or gh is ever run, and the toolkit finder is
// replaced in every checkSetup case, so nothing here looks at the machine's
// own tools or sign-in. Linux and macOS only.
import { test } from "node:test";
import assert from "node:assert/strict";
import { execFileSync, spawnSync } from "node:child_process";
import { subscribe } from "node:diagnostics_channel";
import { chmodSync, existsSync, mkdtempSync, readFileSync, readdirSync, rmSync, symlinkSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { dirname, join } from "node:path";
import { pathToFileURL } from "node:url";
import {
  GITHUB_TIMEOUT_MS,
  RECHECK_REUSE_MS,
  Rechecker,
  SIGN_IN_KILL_AFTER_MS,
  SIGN_IN_TIMEOUT_MS,
  asksFromPage,
  checkGithub,
  checkSetup,
  checkSignIn,
} from "../src/main/setup.ts";
import { toSetupLine } from "../src/shared/toolcheck.ts";

// The real one, taken before any test puts mock timers in its place, so sleep
// and waitFor still wait while the limits are on a clock the test moves.
const realSetTimeout = setTimeout;
const sleep = (ms) => new Promise((resolve) => realSetTimeout(resolve, ms));

// Every process setup.ts has started from this one since the last clean-up. Node
// reports each as it's made, so the clean-up needs no process id from a file,
// which a stand-in may not have written yet when its test fails. The tests that
// run setup.ts in a second Node process aren't covered; their stand-ins end on
// their own.
let unended = [];
subscribe("child_process", ({ process: child }) => unended.push(child));

// Each test's folders, removed by the one hook its first newDir registers.
const dirsOf = new WeakMap();

function newDir(t) {
  if (!dirsOf.has(t)) {
    const dirs = [];
    dirsOf.set(t, dirs);
    // One hook for the processes and every folder: t.after hooks run in the
    // order they're registered, and one that throws keeps the later ones from
    // running.
    t.after(async () => {
      try {
        await endStarted();
      } finally {
        for (const dir of dirs) {
          rmSync(dir, { recursive: true, force: true });
        }
      }
    });
  }
  const dir = mkdtempSync(join(tmpdir(), "bunki-setup-test-"));
  dirsOf.get(t).push(dir);
  return dir;
}

/** The command lines of what still runs in a process group; one that has ended and waits to be reaped isn't running. */
function runningIn(group) {
  return execFileSync("ps", ["-A", "-ww", "-o", "pgid=", "-o", "stat=", "-o", "args="], { encoding: "utf8", maxBuffer: 64 * 1024 * 1024 })
    .split("\n")
    .map((line) => /^\s*(\d+)\s+(\S+)\s+(.*)$/.exec(line))
    .filter((m) => m !== null && Number(m[1]) === group && !m[2].startsWith("Z"))
    .map((m) => m[3]);
}

/**
 * Ends whatever a test's stand-ins left running, whether it passed or failed,
 * and fails the test when it can't. It runs after the test's own checks, so a
 * check that bunki ended a group has already looked.
 */
async function endStarted() {
  const children = unended;
  unended = [];
  const problems = [];
  for (const child of children) {
    try {
      await endGroupOf(child);
    } catch (err) {
      problems.push(err.message); // The others still have to be ended.
    }
  }
  assert.deepEqual(problems, []);
}

/** Ends a child and what it left in its process group. Throws when something is left, or can't be shown to be the test's. */
async function endGroupOf(child) {
  const group = child.pid;
  if (group === undefined) {
    return; // It never started.
  }
  const exited = () => child.exitCode !== null || child.signalCode !== null;
  const left = () => (alive(-group) ? runningIn(group) : []);
  if (exited()) {
    // The group's number is this test's own only while something of the test's
    // is in it; once the group is empty another program can get it. So what's
    // left is ended only when it was run from the stand-in's folder, as
    // SLEEPING_CHILD is. One that is just ending may have lost its command line
    // already, hence the wait.
    const own = () => left().some((args) => args.includes(dirname(child.spawnfile)));
    if (!(await waitFor(() => left().length === 0 || own(), 2000))) {
      throw new Error(`what ${child.spawnfile} left in group ${group} can't be shown to be the test's, so it was left running: ${left()}`);
    }
    if (!own()) {
      return; // Nothing is left.
    }
  }
  try {
    process.kill(-group, "SIGKILL");
  } catch {
    // It ended just now, or setup.ts gave it no group of its own.
    child.kill("SIGKILL");
  }
  if (!(await waitFor(() => exited() && left().length === 0, 4000))) {
    throw new Error(`what ${child.spawnfile} started is still running after the clean-up: ${left()}`);
  }
}

// A line of a stand-in's script that starts a child which outlives a short
// test. The child is run through the link beside the script, so its command
// line names the test's folder.
const SLEEPING_CHILD = '"${0%/*}/sleep" 30 &';

/** A stand-in program: a /bin/sh script, with the link SLEEPING_CHILD runs beside it. */
function writeStandIn(path, body) {
  writeFileSync(path, `#!/bin/sh\n${body}\n`);
  chmodSync(path, 0o755);
  symlinkSync("/bin/sleep", join(dirname(path), "sleep"));
}

/** A stand-in claude in a fresh folder. Returns the folder and the script. */
function standIn(t, body) {
  const dir = newDir(t);
  const path = join(dir, "claude");
  writeStandIn(path, body);
  return { dir, path };
}

/** Whether a process with this pid is still there (a zombie counts until reaped). */
function alive(pid) {
  try {
    process.kill(pid, 0);
    return true;
  } catch (err) {
    return err.code !== "ESRCH";
  }
}

async function waitFor(check, ms) {
  const deadline = Date.now() + ms;
  while (!check()) {
    if (Date.now() >= deadline) {
      return false;
    }
    await sleep(25);
  }
  return true;
}

/**
 * The process ids a stand-in writes to file, one a line, once all count of
 * them are there. How soon that is depends on the machine: a check that has
 * reached its limit doesn't show they've been written.
 */
async function pidsIn(file, count) {
  const read = () => (existsSync(file) ? readFileSync(file, "utf8").split("\n").slice(0, -1).map(Number) : []);
  const written = () => read().length === count && read().every((pid) => Number.isInteger(pid) && pid > 0);
  assert.ok(await waitFor(written, 10_000), `the stand-in didn't write ${count} process id(s) to ${file}`);
  return read();
}

/** The environment the toolkit would build, as far as these checks care. */
const env = (dir, extra = {}) => ({ PATH: "/usr/bin:/bin", HOME: dir, ...extra });

/** A toolkit as findToolkit returns it, with claude at path and in the given state. */
function toolkit(dir, claudePath, claudeProblem, extraEnv = {}) {
  const tool = (name, path, problem) => ({
    name,
    path,
    version: "1.0.0",
    minimum: "1.0.0",
    installUrl: `https://example.invalid/${name}`,
    problem,
  });
  return {
    env: env(dir, extraEnv),
    shellRead: "ok",
    shell: "bash",
    shellTimeoutMs: 5000,
    tools: [
      tool("niwa", "/x/niwa", "ok"),
      tool("koto", "/x/koto", "ok"),
      tool("shirabe", "/x/shirabe", "ok"),
      tool("claude", claudePath, claudeProblem),
    ],
    plugin: { problem: "ok", record: "/x/installed_plugins.json" },
  };
}

test("whatever a test leaves running is ended with it: a slow stand-in, its child, and a child whose stand-in has exited", async (t) => {
  const pids = [];
  for (const end of ["wait", "exit 0"]) {
    await t.test(`a stand-in that starts a child and does "${end}"`, async (t) => {
      const dir = newDir(t);
      const pidFile = join(dir, "pid");
      const kidFile = join(dir, "kid");
      const { path } = standIn(t, `echo $$ > '${pidFile}'\n${SLEEPING_CHILD}\necho $! > '${kidFile}'\n${end}`);
      if (end === "wait") {
        assert.equal(await checkSignIn(env(dir), path, { timeoutMs: 300 }), "unknown");
      } else {
        assert.equal(await checkSignIn(env(dir), path), "ok");
      }
      const [pid] = await pidsIn(pidFile, 1);
      const [kid] = await pidsIn(kidFile, 1);
      assert.ok(alive(kid), "the child had ended before the clean-up");
      pids.push(pid, kid);
    });
  }
  assert.equal(pids.length, 4);
  assert.ok(await waitFor(() => !pids.some(alive), 4000), "stand-ins stay behind after the test that started them");
});

test("the sign-in limits are five seconds to answer and one minute before the command is ended", () => {
  assert.equal(SIGN_IN_TIMEOUT_MS, 5000);
  assert.equal(SIGN_IN_KILL_AFTER_MS, 60_000);
});

test("a claude whose auth status exits 0 is signed in (ok)", async (t) => {
  const { dir, path } = standIn(t, "exit 0");
  assert.equal(await checkSignIn(env(dir), path), "ok");
});

test("a claude whose auth status exits 1 is not signed in (missing)", async (t) => {
  const { dir, path } = standIn(t, "exit 1");
  assert.equal(await checkSignIn(env(dir), path), "missing");
});

test("a claude whose auth status exits 2 is unknown", async (t) => {
  const { dir, path } = standIn(t, "exit 2");
  assert.equal(await checkSignIn(env(dir), path), "unknown");
});

test("a claude whose auth status is ended by a signal is unknown", async (t) => {
  const { dir, path } = standIn(t, "kill -KILL $$\nexit 0");
  assert.equal(await checkSignIn(env(dir), path), "unknown");
});

test("a claude that can't be started is unknown", async (t) => {
  const dir = newDir(t);
  assert.equal(await checkSignIn(env(dir), join(dir, "no-such-claude")), "unknown");
  // A file that is there but isn't a program.
  const plain = join(dir, "claude");
  writeFileSync(plain, "not a program\n");
  chmodSync(plain, 0o644);
  assert.equal(await checkSignIn(env(dir), plain), "unknown");
});

test("auth status still running at the default five-second limit is unknown, and is left running", async (t) => {
  const dir = newDir(t);
  const pidFile = join(dir, "pid");
  // exec keeps the shell's pid, so the pid written is the one that sleeps.
  const { path } = standIn(t, `echo $$ > '${pidFile}'\nexec sleep 30`);
  const started = Date.now();
  // No limits given: this is the one test that shows the defaults.
  const result = await checkSignIn(env(dir), path);
  const took = Date.now() - started;
  assert.equal(result, "unknown");
  // A timer may fire a millisecond or so early by the wall clock, and a
  // loaded runner may run late; the bounds allow for both.
  assert.ok(took >= SIGN_IN_TIMEOUT_MS - 50, `the check answered after ${took} ms, before its limit`);
  assert.ok(took <= SIGN_IN_TIMEOUT_MS + 1500, `the check answered after ${took} ms, well past its limit`);
  const pid = Number(readFileSync(pidFile, "utf8").trim());
  assert.ok(alive(pid), "the slow auth status was killed at the limit instead of left to finish");
});

test("a later check while a slow auth status is still running waits on it and starts no second process", async (t) => {
  const dir = newDir(t);
  const pidFile = join(dir, "pid");
  const callsFile = join(dir, "calls");
  const { path } = standIn(t, `echo called >> '${callsFile}'\necho $$ > '${pidFile}'\nexec sleep 30`);
  assert.equal(await checkSignIn(env(dir), path, { timeoutMs: 300 }), "unknown");
  const [pid] = await pidsIn(pidFile, 1);
  assert.ok(alive(pid), "the first auth status isn't running any more");
  assert.equal(await checkSignIn(env(dir), path, { timeoutMs: 300 }), "unknown");
  assert.equal(await checkSignIn(env(dir), path, { timeoutMs: 300 }), "unknown");
  assert.deepEqual(readFileSync(callsFile, "utf8").trim().split("\n"), ["called"], "a second auth status was started");
  assert.equal(Number(readFileSync(pidFile, "utf8").trim()), pid);
});

test("a later check gets the answer of the slow auth status it waited on, and the next one starts afresh", async (t) => {
  const dir = newDir(t);
  const callsFile = join(dir, "calls");
  const { path } = standIn(t, `echo called >> '${callsFile}'\nsleep 1\nexit 1`);
  assert.equal(await checkSignIn(env(dir), path, { timeoutMs: 200 }), "unknown");
  assert.equal(await checkSignIn(env(dir), path, { timeoutMs: 5000 }), "missing", "the later check didn't get the first command's answer");
  assert.equal(readFileSync(callsFile, "utf8").trim().split("\n").length, 1);
  // That command has exited, so this check runs one of its own.
  assert.equal(await checkSignIn(env(dir), path, { timeoutMs: 5000 }), "missing");
  assert.equal(readFileSync(callsFile, "utf8").trim().split("\n").length, 2);
});

test("an auth status still running after the kill limit is ended with its whole process group", async (t) => {
  const dir = newDir(t);
  const pidFile = join(dir, "pid");
  const kidFile = join(dir, "kid");
  // The stand-in starts a child of its own, which stays in its group.
  const { path } = standIn(t, `echo $$ > '${pidFile}'\n${SLEEPING_CHILD}\necho $! > '${kidFile}'\nwait`);
  // The test moves the clock, so neither limit passes before both processes
  // are there, however slow the machine is to start them.
  t.mock.timers.enable({ apis: ["setTimeout"] });
  let answer;
  void checkSignIn(env(dir), path, { timeoutMs: 300, killAfterMs: 1200 }).then((r) => (answer = r));
  const [pid] = await pidsIn(pidFile, 1);
  const [kid] = await pidsIn(kidFile, 1);
  assert.equal(answer, undefined, "the check answered before its limit");
  t.mock.timers.tick(300);
  assert.ok(await waitFor(() => answer !== undefined, 4000), "the check didn't answer at its limit");
  assert.equal(answer, "unknown");
  assert.ok(alive(pid) && alive(kid), "the stand-in and its child were gone before the kill limit");
  t.mock.timers.tick(900);
  assert.ok(await waitFor(() => !alive(pid) && !alive(kid), 4000), "the process group outlived the kill limit");
});

test("auth status gets only PATH, HOME, USER, LOGNAME, TMPDIR, the locale and XDG_ variables and CLAUDE_CONFIG_DIR", async (t) => {
  const dir = newDir(t);
  const envFile = join(dir, "env");
  // A /bin/sh stand-in printing its environment with /usr/bin/env. The
  // shell adds PWD, SHLVL and _ of its own (which of them depends on the
  // shell), so exactly those three names are allowed besides the ones given.
  const { path } = standIn(t, `/usr/bin/env > '${envFile}'\nexit 0`);
  const given = {
    PATH: "/usr/bin:/bin",
    HOME: dir,
    USER: "someone",
    LOGNAME: "someone-else",
    TMPDIR: dir,
    LANG: "C.UTF-8",
    LC_ALL: "C",
    LC_MESSAGES: "C",
    XDG_CONFIG_HOME: join(dir, "config"),
    XDG_DATA_HOME: join(dir, "data"),
    CLAUDE_CONFIG_DIR: join(dir, "claude-config"),
    ANTHROPIC_API_KEY: "sk-leak-1",
    GH_TOKEN: "leak-2",
    CLAUDE_CODE_OAUTH_TOKEN: "leak-3",
    SECRET_THING: "leak-4",
    LANGUAGE: "leak-5",
    CLAUDE_CONFIG_DIR_OTHER: "leak-6",
    NODE_OPTIONS: "",
    UNSET: undefined,
  };
  assert.equal(await checkSignIn(given, path), "ok");
  const dump = readFileSync(envFile, "utf8");
  const got = Object.fromEntries(
    dump
      .trim()
      .split("\n")
      .map((line) => [line.slice(0, line.indexOf("=")), line.slice(line.indexOf("=") + 1)]),
  );
  const shellAdded = new Set(["PWD", "SHLVL", "_"]);
  const passed = Object.keys(got).filter((name) => !shellAdded.has(name)).sort();
  assert.deepEqual(passed, ["CLAUDE_CONFIG_DIR", "HOME", "LANG", "LC_ALL", "LC_MESSAGES", "LOGNAME", "PATH", "TMPDIR", "USER", "XDG_CONFIG_HOME", "XDG_DATA_HOME"]);
  for (const name of passed) {
    assert.equal(got[name], given[name], `${name} wasn't passed as given`);
  }
  for (const name of ["ANTHROPIC_API_KEY", "GH_TOKEN", "CLAUDE_CODE_OAUTH_TOKEN", "SECRET_THING"]) {
    assert.ok(!(name in got), `${name} reached auth status`);
  }
  assert.doesNotMatch(dump, /leak-/);
});

for (const name of ["USER", "LOGNAME", "TMPDIR"]) {
  test(`a signed-in claude that needs ${name} to find its sign-in sends no setup item`, async (t) => {
    // The stand-in answers signed out unless it gets the variable, so taking
    // one off sessionEnv's list fails here. It doesn't show that a real
    // claude needs the variable: that hasn't been measured.
    const { dir, path } = standIn(t, `[ -n "$${name}" ] && exit 0\nexit 1`);
    const given = { USER: "someone", LOGNAME: "someone", TMPDIR: dir };
    const { report } = await checkSetup({}, { findToolkit: async () => toolkit(dir, path, "ok", given) });
    assert.deepEqual(JSON.parse(toSetupLine(report)).items.map((i) => i.sentence), []);
  });
}

test("a claude that is signed in only through a variable of the app's own environment is reported as not signed in (missing)", async (t) => {
  // The stand-in exits 0 only when it can see the token. The token is in
  // this process's own environment, as it would be in the app's, and in the
  // environment handed to the check; a session gets neither, so the answer
  // has to be the one without it.
  t.after(() => {
    delete process.env.BUNKI_TEST_APP_TOKEN;
  });
  const { dir, path } = standIn(t, '[ -n "$BUNKI_TEST_APP_TOKEN" ] && exit 0\n[ -n "$ANTHROPIC_API_KEY" ] && exit 0\nexit 1');
  process.env.BUNKI_TEST_APP_TOKEN = "app-own-token";
  assert.equal(
    await checkSignIn(env(dir, { BUNKI_TEST_APP_TOKEN: "app-own-token", ANTHROPIC_API_KEY: "sk-app-own" }), path),
    "missing",
  );
});

test("the command is run with exactly the arguments auth status", async (t) => {
  const dir = newDir(t);
  const argsFile = join(dir, "args");
  const { path } = standIn(t, `echo "$#" > '${argsFile}'\nprintf '%s\\n' "$@" >> '${argsFile}'\nexit 0`);
  assert.equal(await checkSignIn(env(dir), path), "ok");
  assert.deepEqual(readFileSync(argsFile, "utf8").trim().split("\n"), ["2", "auth", "status"]);
});

test("what auth status prints never reaches the result, the setup line or the app's own output and error streams", async (t) => {
  const dir = newDir(t);
  const callsFile = join(dir, "calls");
  const marker = "MARKER-account-someone@example.invalid-7f3a";
  const { path } = standIn(
    t,
    `echo called >> '${callsFile}'\necho '${marker}'\necho '${marker}' >&2\nprintf '{"email":"${marker}"}\\n'\nexit 1`,
  );
  // The check runs in a Node process of its own, standing in for the app,
  // and everything that process writes to its output and error streams is
  // captured. It prints the result and the setup line itself, so the
  // marker's absence from them is checked through the same capture.
  const script = join(dir, "run.mjs");
  writeFileSync(
    script,
    `import { checkSetup } from ${JSON.stringify(pathToFileURL(join(import.meta.dirname, "..", "src", "main", "setup.ts")).href)};
import { toSetupLine } from ${JSON.stringify(pathToFileURL(join(import.meta.dirname, "..", "src", "shared", "toolcheck.ts")).href)};
const toolkit = ${JSON.stringify(toolkit(dir, path, "ok"))};
const { report } = await checkSetup({}, { findToolkit: async () => toolkit });
console.log(JSON.stringify({ report, line: toSetupLine(report) }));
console.error("done");
`,
  );
  const run = spawnSync(process.execPath, ["--disable-warning=MODULE_TYPELESS_PACKAGE_JSON", script], {
    env: { PATH: "/usr/bin:/bin", HOME: dir },
    encoding: "utf8",
    timeout: 30_000,
  });
  assert.equal(run.status, 0, `the stand-in app failed: ${run.stderr}`);
  assert.equal(readFileSync(callsFile, "utf8").trim(), "called", "the stand-in claude didn't run once");
  const printed = JSON.parse(run.stdout);
  assert.equal(printed.report.signIn, "missing");
  assert.match(printed.line, /"claude-sign-in"/);
  assert.equal(run.stderr.trim(), "done", "the app's error stream holds something the check wrote");
  for (const [name, text] of [
    ["output stream", run.stdout],
    ["error stream", run.stderr],
    ["result", JSON.stringify(printed.report)],
    ["setup line", printed.line],
  ]) {
    assert.ok(!text.includes(marker), `the marker reached the app's ${name}`);
    assert.ok(!text.includes("someone@example.invalid"), `part of the marker reached the app's ${name}`);
  }
});

test("checkSetup with Claude Code not ok reports signIn not-checked and runs no auth status", async (t) => {
  for (const problem of ["missing", "too-old", "unreadable"]) {
    const dir = newDir(t);
    const callsFile = join(dir, "calls");
    const { path } = standIn(t, `echo called >> '${callsFile}'\nexit 0`);
    const found = toolkit(dir, problem === "missing" ? null : path, problem);
    const { toolkit: got, report } = await checkSetup({ HOME: dir }, { findToolkit: async () => found });
    assert.equal(report.signIn, "not-checked", `Claude Code ${problem}`);
    assert.equal(got, found);
    // Long enough for a command started by mistake to have written its line.
    await sleep(150);
    assert.ok(!existsSync(callsFile), `auth status ran for a Claude Code that is ${problem}`);
    // The line names Claude Code itself, and says nothing about a sign-in.
    assert.deepEqual(JSON.parse(toSetupLine(report)).items.map((i) => i.id), ["claude"]);
  }
});

test("checkSetup with Claude Code ok puts the sign-in result in the report, which carries no env", async (t) => {
  for (const [status, signIn] of [
    [0, "ok"],
    [1, "missing"],
    [2, "unknown"],
  ]) {
    const { dir, path } = standIn(t, `exit ${status}`);
    const found = toolkit(dir, path, "ok", { SECRET_THING: "leak-in-the-toolkit-env" });
    let asked;
    const { toolkit: got, report } = await checkSetup(
      { HOME: dir, LAUNCH_ONLY: "1" },
      {
        findToolkit: async (launchEnv) => {
          asked = launchEnv;
          return found;
        },
      },
    );
    assert.deepEqual(asked, { HOME: dir, LAUNCH_ONLY: "1" }, "the toolkit finder didn't get the launch environment");
    assert.equal(report.signIn, signIn, `exit status ${status}`);
    assert.equal(got, found, "the toolkit, with its environment, isn't returned beside the report");
    assert.ok(!("env" in report), "the report carries the environment");
    assert.ok(!JSON.stringify(report).includes("leak-in-the-toolkit-env"));
    assert.deepEqual(Object.keys(report).sort(), ["plugin", "shell", "shellRead", "shellTimeoutMs", "signIn", "tools"]);
    assert.deepEqual(report.tools, found.tools);
  }
});

test("the sign-in options reach checkSetup's check", async (t) => {
  const dir = newDir(t);
  const pidFile = join(dir, "pid");
  const { path } = standIn(t, `echo $$ > '${pidFile}'\nexec sleep 30`);
  const started = Date.now();
  const { report } = await checkSetup({}, { findToolkit: async () => toolkit(dir, path, "ok"), signIn: { timeoutMs: 200 } });
  assert.equal(report.signIn, "unknown");
  assert.ok(Date.now() - started < 3000, "the shortened limit wasn't used");
});

/**
 * A Rechecker over checkSetup with a counted toolkit finder (standing for the
 * login-shell read) and a stand-in claude that logs each auth status, on a
 * clock the test moves.
 */
function rechecker(t, body = "sleep 0.3\nexit 1") {
  const dir = newDir(t);
  const callsFile = join(dir, "calls");
  const { path } = standIn(t, `echo called >> '${callsFile}'\n${body}`);
  const counts = { finds: 0, now: 0 };
  const checks = new Rechecker(
    () =>
      checkSetup(
        {},
        {
          findToolkit: async () => {
            counts.finds += 1;
            return toolkit(dir, path, "ok");
          },
        },
      ),
    () => counts.now,
  );
  const statuses = () => (existsSync(callsFile) ? readFileSync(callsFile, "utf8").trim().split("\n").length : 0);
  return { checks, counts, statuses };
}

test("single-flight join: calls made while a check runs share one toolkit read, one auth status and one result", async (t) => {
  const { checks, counts, statuses } = rechecker(t);
  const got = await Promise.all([checks.run(), checks.run(), sleep(100).then(() => checks.run())]);
  assert.equal(counts.finds, 1);
  assert.equal(statuses(), 1);
  assert.equal(got[0].report.signIn, "missing");
  assert.ok(got.every((g) => g === got[0]), "two callers of one check got different results");
});

test("two-second reuse: a call within 2 seconds of a check finishing gets its result and starts nothing, and a later one checks again", async (t) => {
  assert.equal(RECHECK_REUSE_MS, 2000);
  const { checks, counts, statuses } = rechecker(t, "exit 0");
  const first = await checks.run();
  counts.now = 1999;
  assert.equal(await checks.run(), first);
  assert.deepEqual([counts.finds, statuses()], [1, 1]);
  counts.now = 2000;
  const second = await checks.run();
  assert.notEqual(second, first);
  assert.deepEqual([counts.finds, statuses()], [2, 2]);
  // Counted from when that check finished, not from the first one.
  counts.now = 3999;
  assert.equal(await checks.run(), second);
  assert.deepEqual([counts.finds, statuses()], [2, 2]);
});

test("a check that throws answers only those waiting on it, and the next call checks again at once", async () => {
  let n = 0;
  const checks = new Rechecker(
    async () => {
      n += 1;
      throw new Error(`check ${n}`);
    },
    () => 0,
  );
  const both = await Promise.allSettled([checks.run(), checks.run()]);
  assert.deepEqual(both.map((b) => b.reason?.message), ["check 1", "check 1"]);
  await assert.rejects(checks.run(), /check 2/);
});

test("refused frame: only the window's top frame, at the address main loaded, may ask for a check", () => {
  const top = (url) => ({ processId: 3, routingId: 7, url });
  const core = "http://127.0.0.1:7471/";
  const page = "file:///Applications/My%20Apps/bunki.app/pages/tool-check.html";
  const asks = (frame, main, loaded) => asksFromPage(frame, main, loaded);
  assert.equal(asks(top(`${core}?workspace=%2Fw#x`), top(`${core}?workspace=%2Fw#x`), core), true);
  assert.equal(asks(top(`${page}?report=%7B%7D`), top(`${page}?report=%7B%7D`), page), true);
  // The same file, with the space written as it is.
  assert.equal(asks(top(`${page.replace("%20", " ")}?report=1`), top(page), page), true);

  assert.equal(asks(null, top(core), core), false, "a frame that's gone");
  assert.equal(asks({ processId: 3, routingId: 8, url: core }, top(core), core), false, "a sub-frame at the same address");
  assert.equal(asks({ processId: 4, routingId: 7, url: core }, top(core), core), false, "a frame of another process");
  for (const url of [
    "http://127.0.0.1:7472/",
    "http://127.0.0.1:7471/other",
    "https://127.0.0.1:7471/",
    "http://127.0.0.1:7471.example.test/",
    "http://localhost:7471/",
    "file:///Applications/My%20Apps/bunki.app/pages/core-stopped.html",
    page,
    "about:blank",
    "",
    "file:///%E0%A4%A",
  ]) {
    assert.equal(asks(top(url), top(url), core), false, `${url} asked as bunki-core's page`);
  }
  for (const url of [core, page.replace("tool-check", "core-stopped"), page.replace("My%20Apps", "Other"), "file://host/pages/tool-check.html"]) {
    assert.equal(asks(top(url), top(url), page), false, `${url} asked as the tool-check page`);
  }
});

// main.ts imports electron, so its three handlers are read rather than run:
// each must refuse the asker before anything is checked or sent.
test("every handler that runs a check refuses the wrong frame before it runs or a setup line is sent, and takes no argument", () => {
  const text = readFileSync(join(import.meta.dirname, "..", "src", "main", "main.ts"), "utf8");
  for (const [channel, run] of [["RECHECK", "setupChecks.run()"], ["SETUP_RECHECK", "setupChecks.run()"], ["GITHUB_SIGN_IN", "githubChecks.run()"]]) {
    const start = text.indexOf(`ipcMain.handle(${channel}, async (event)`);
    assert.ok(start >= 0, `${channel} has no handler taking the event alone`);
    const body = text.slice(start, text.indexOf("\n  });", start));
    const refuses = body.search(/if \([^\n]*!asksFromPage\([^\n]*\n\s+throw /);
    const checks = body.indexOf(run);
    assert.ok(refuses >= 0 && checks > refuses, `${channel} doesn't refuse before it checks`);
    const sends = body.indexOf("sendSetup(");
    assert.ok(sends === -1 || sends > checks);
  }
  assert.equal(text.split("checkSetup(").length - 1, 1, "a check runs outside the one Rechecker");
  assert.equal(text.split("checkGithub(").length - 1, 1, "a gh runs outside the one Rechecker");
  assert.equal(text.split("githubChecks.run()").length - 1, 1, "gh is asked outside its handler");
});

// The GitHub check. Every gh below is a stand-in in a folder of its own, put
// first on a PATH the case gives, and every token value is made up.

/** A stand-in gh that appends its arguments, one line a run, to calls. */
function standInGh(t, body) {
  const dir = newDir(t);
  const calls = join(newDir(t), "calls");
  const path = join(dir, "gh");
  writeStandIn(path, `echo "$*" >> '${calls}'\n${body}`);
  const home = newDir(t);
  return {
    home,
    env: { PATH: `${dir}:/usr/bin:/bin`, HOME: home },
    calls: () => (existsSync(calls) ? readFileSync(calls, "utf8").trim().split("\n") : []),
  };
}

const GH_CALL = "auth status --hostname github.com --no-refresh";

test("with no gh on the toolkit's PATH the answer is gh-missing", async (t) => {
  const dir = newDir(t);
  assert.equal(await checkGithub({ PATH: dir, HOME: dir }), "gh-missing");
  assert.equal(await checkGithub({ HOME: dir }), "gh-missing");
  // A file by that name that isn't a program isn't gh.
  writeFileSync(join(dir, "gh"), "not a program\n");
  chmodSync(join(dir, "gh"), 0o644);
  assert.equal(await checkGithub({ PATH: dir, HOME: dir }), "gh-missing");
});

for (const [body, answer] of [
  ["exit 0", "signed-in"],
  ["exit 1", "not-signed-in"],
  ["echo 'not logged in' >&2\nexit 1", "not-signed-in"],
  ["exit 2", "unknown"],
  ["kill -KILL $$", "unknown"],
]) {
  test(`a gh that does "${body.replace("\n", "; ")}" is ${answer}, asked once with the recorded arguments`, async (t) => {
    const gh = standInGh(t, body);
    assert.equal(await checkGithub(gh.env), answer);
    assert.deepEqual(gh.calls(), [GH_CALL]);
  });
}

test("a gh that can't be started is unknown", async (t) => {
  const dir = newDir(t);
  writeFileSync(join(dir, "gh"), "#!/no/such/interpreter\n");
  chmodSync(join(dir, "gh"), 0o755);
  assert.equal(await checkGithub({ PATH: dir, HOME: dir }), "unknown");
});

test("a gh that sleeps past the limit is unknown, and is ended with what it started", async (t) => {
  assert.equal(GITHUB_TIMEOUT_MS, 5000);
  const pids = join(newDir(t), "pids");
  const gh = standInGh(t, `echo $$ > '${pids}'\n${SLEEPING_CHILD}\necho $! >> '${pids}'\nwait`);
  // On a clock the test moves, as in the sign-in check's kill-limit test.
  t.mock.timers.enable({ apis: ["setTimeout"] });
  let answer;
  void checkGithub(gh.env, { timeoutMs: 700 }).then((r) => (answer = r));
  const [pid, kid] = await pidsIn(pids, 2);
  assert.equal(answer, undefined, "the check answered before its limit");
  assert.ok(alive(pid) && alive(kid), "gh and its child were gone before the limit");
  t.mock.timers.tick(700);
  assert.ok(await waitFor(() => answer !== undefined, 4000), "the check didn't answer at its limit");
  assert.equal(answer, "unknown");
  assert.ok(await waitFor(() => !alive(pid) && !alive(kid), 4000), "gh outlived its limit");
});

test("a gh that has exited answers by its status even while something it started holds its error stream", async (t) => {
  const gh = standInGh(t, `${SLEEPING_CHILD}\nexit 1`);
  assert.equal(await checkGithub(gh.env, { timeoutMs: 700 }), "not-signed-in");
});

test("a gh that refuses --no-refresh is asked once more without it", async (t) => {
  for (const [status, answer] of [
    [0, "signed-in"],
    [1, "not-signed-in"],
    [4, "unknown"],
  ]) {
    const gh = standInGh(t, `case "$*" in *--no-refresh*) echo 'unknown flag: --no-refresh' >&2; exit 1;; esac\nexit ${status}`);
    assert.equal(await checkGithub(gh.env), answer);
    assert.deepEqual(gh.calls(), [GH_CALL, "auth status --hostname github.com"]);
  }
  // It's asked twice at most, and both share the one limit.
  const always = standInGh(t, "echo 'unknown flag: --no-refresh' >&2\nexit 1");
  assert.equal(await checkGithub(always.env), "not-signed-in");
  assert.equal(always.calls().length, 2);
  const slow = standInGh(t, `case "$*" in *--no-refresh*) echo 'unknown flag: --no-refresh' >&2; exit 1;; esac\nexec sleep 30`);
  const started = Date.now();
  assert.equal(await checkGithub(slow.env, { timeoutMs: 900 }), "unknown");
  assert.ok(Date.now() - started < 3000);
});

test("gh gets only PATH, HOME, USER, LOGNAME, TMPDIR, the locale and XDG_ variables, so a token only in the app's environment doesn't count", async (t) => {
  t.after(() => {
    delete process.env.BUNKI_TEST_GH;
  });
  const dump = join(newDir(t), "env");
  const gh = standInGh(t, `/usr/bin/env > '${dump}'\n[ -n "$GH_TOKEN$GITHUB_TOKEN$GH_CONFIG_DIR$BUNKI_TEST_GH" ] && exit 0\nexit 1`);
  process.env.BUNKI_TEST_GH = "made-up-0";
  const given = {
    ...gh.env,
    USER: "someone",
    LOGNAME: "someone",
    TMPDIR: gh.home,
    LANG: "C.UTF-8",
    LC_ALL: "C",
    XDG_CONFIG_HOME: join(gh.home, "config"),
    GH_TOKEN: "made-up-1",
    GITHUB_TOKEN: "made-up-2",
    GH_CONFIG_DIR: "/made-up-3",
    CLAUDE_CONFIG_DIR: "/made-up-4",
    GH_HOST: "made-up-5",
  };
  assert.equal(await checkGithub(given), "not-signed-in");
  const text = readFileSync(dump, "utf8");
  const names = text.trim().split("\n").map((line) => line.slice(0, line.indexOf("=")));
  // The stand-in's shell adds these three of its own.
  const passed = names.filter((n) => !["PWD", "SHLVL", "_"].includes(n)).sort();
  assert.deepEqual(passed, ["HOME", "LANG", "LC_ALL", "LOGNAME", "PATH", "TMPDIR", "USER", "XDG_CONFIG_HOME"]);
  assert.doesNotMatch(text, /made-up/);
});

test("what gh prints on either stream reaches nothing, however much it is, and the home folder is left as it was", async (t) => {
  const marker = "MARKER-made-up-token-91c2";
  // More than a pipe holds, so a check that stopped reading would hang.
  const gh = standInGh(t, `i=0\nwhile [ $i -lt 4000 ]; do echo '${marker} ${"x".repeat(40)}'; echo '${marker} ${"x".repeat(40)}' >&2; i=$((i+1)); done\nexit 1`);
  writeFileSync(join(gh.home, "kept"), "as it was\n");
  const script = join(newDir(t), "run.mjs");
  writeFileSync(
    script,
    `import { checkGithub } from ${JSON.stringify(pathToFileURL(join(import.meta.dirname, "..", "src", "main", "setup.ts")).href)};
console.log(JSON.stringify(await checkGithub(${JSON.stringify(gh.env)})));
`,
  );
  const run = spawnSync(process.execPath, ["--disable-warning=MODULE_TYPELESS_PACKAGE_JSON", script], {
    env: { PATH: "/usr/bin:/bin", HOME: gh.home },
    encoding: "utf8",
    timeout: 30_000,
  });
  assert.equal(run.status, 0, "the stand-in app failed");
  assert.equal(run.stdout.trim(), '"not-signed-in"');
  assert.equal(run.stderr, "");
  assert.equal(gh.calls().length, 1);
  assert.deepEqual(readdirSync(gh.home), ["kept"]);
  assert.equal(readFileSync(join(gh.home, "kept"), "utf8"), "as it was\n");
});

test("two GitHub checks at once share one gh, and one within two seconds of its finish starts none", async (t) => {
  const gh = standInGh(t, "sleep 0.3\nexit 0");
  let now = 0;
  const checks = new Rechecker(() => checkGithub(gh.env), () => now);
  assert.deepEqual(await Promise.all([checks.run(), checks.run()]), ["signed-in", "signed-in"]);
  assert.equal(gh.calls().length, 1);
  now = RECHECK_REUSE_MS - 1;
  assert.equal(await checks.run(), "signed-in");
  assert.equal(gh.calls().length, 1);
  now = RECHECK_REUSE_MS;
  assert.equal(await checks.run(), "signed-in");
  assert.equal(gh.calls().length, 2);
});
