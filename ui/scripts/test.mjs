// Runs the page's unit tests: bundles test/*.test.ts and .test.tsx with esbuild
// into .test-build/ and runs the bundles with node's built-in test runner, a
// process for each file. USAGE below says what it takes; anything else is
// refused before a test runs, so a mistyped argument can't pass unnoticed.
//
// It puts testsetup.mjs into every bundle, and while the tests run it looks at
// their processes every two seconds and ends one that holds too much memory or
// takes too long.
// docs/notes/ui-tests.md says why.
import { spawn } from "node:child_process";
import { existsSync, mkdirSync, readdirSync, readFileSync, rmSync } from "node:fs";
import { constants } from "node:os";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";
import * as esbuild from "esbuild";
import { memory, parents, under } from "./testwatch.mjs";

// Read before the build: npm can be gone by the time that's over, and this
// process then belongs to another one.
const startedBy = process.ppid;

const USAGE = `npm test runs every test file in test/, or only the ones named, and takes:
  <file>                       a test file in test/, as in npm test -- rail.test.tsx
  --test-name-pattern=<text>   only the tests whose name matches
  --test-concurrency=<n>       how many files run at once; node picks it unless given
  --test-timeout=<ms>          how long one file may take, 1800000 unless given
  --memory-limit=<MB>          how much memory one file's process may hold, 8192 unless given`;

const LOOK_EVERY_MS = 2000;
// After a look that failed the next one comes sooner, and after this many in a
// row the run ends: nobody would see a test process grow.
const LOOK_AGAIN_MS = 500;
const FAILED_LOOKS = 3;
// How long past the time limit a file is left to node, whose own report says
// which test was running. Not every version of node ends or names the file.
const GRACE_MS = 5000;

const root = join(dirname(fileURLToPath(import.meta.url)), "..");
const out = join(root, ".test-build");
const started = join(out, "started");

function refuse(why) {
  console.error(`npm test: ${why}\n\n${USAGE}`);
  process.exit(2);
}

const all = readdirSync(join(root, "test")).filter((f) => f.endsWith(".test.tsx") || f.endsWith(".test.ts"));
if (all.length === 0) {
  throw new Error("no tests found under test/");
}

const named = new Set();
const options = new Map();
for (const arg of process.argv.slice(2)) {
  const option = /^(--[a-z-]+)=(.*)$/s.exec(arg);
  if (option === null) {
    const file = arg.replace(/^(\.\/)?test\//, "");
    if (!all.includes(file)) {
      refuse(`${JSON.stringify(arg)} is neither a test file in test/ nor a setting it knows.`);
    }
    named.add(file);
    continue;
  }
  const [, name, value] = option;
  const takesNumber = ["--test-concurrency", "--test-timeout", "--memory-limit"].includes(name);
  if (!(takesNumber ? /^0*[1-9][0-9]*$/.test(value) : name === "--test-name-pattern" && value !== "")) {
    refuse(`it can't take ${JSON.stringify(arg)}.`);
  }
  if (options.has(name)) {
    refuse(`${name} is given twice.`);
  }
  options.set(name, value);
}
const files = named.size === 0 ? all : [...named];
const limit = Number(options.get("--memory-limit") ?? 8192) * 2 ** 20;
options.delete("--memory-limit");
if (!options.has("--test-timeout")) {
  options.set("--test-timeout", "1800000");
}
const timeLimit = Number(options.get("--test-timeout"));
// From version 23 on node's own choice for a file or a pipe is the report for a
// person, which CI's look for a line that starts with "ok" doesn't match.
if (!process.stdout.isTTY && !/--test-reporter\b/.test(process.env.NODE_OPTIONS ?? "")) {
  options.set("--test-reporter", "tap");
}

rmSync(out, { recursive: true, force: true });
await esbuild.build({
  absWorkingDir: root,
  entryPoints: files.map((f) => join("test", f)),
  outdir: ".test-build",
  outExtension: { ".js": ".mjs" },
  inject: [join("scripts", "testsetup.mjs")],
  bundle: true,
  platform: "node",
  format: "esm",
  target: "node22",
  jsx: "automatic",
  // Some tests load src/main.tsx, which imports the stylesheet; no test draws it.
  loader: { ".css": "empty" },
  packages: "external",
  logLevel: "warning",
});
mkdirSync(started);

const bundleOf = (file) => file.replace(/\.tsx?$/, ".mjs");
const node = spawn(
  process.execPath,
  ["--test", ...[...options].map(([name, value]) => `${name}=${value}`), ...files.map((f) => join(out, bundleOf(f)))],
  {
    stdio: "inherit",
    cwd: root,
    env: { ...process.env, BUNKI_TEST_STARTED: started, BUNKI_TEST_RUNNER: String(process.pid), BUNKI_TEST_LIMIT: String(timeLimit) },
  },
);

function signal(pid, name) {
  try {
    process.kill(pid, name);
  } catch (error) {
    if (error.code !== "ESRCH") throw error;
  }
}

// endAll ends node's runner and everything under it. The runner is halted
// first, so that it can't start another file while its processes are listed,
// and is still there as their parent. When they can't be listed, the test
// processes notice that this one is gone and end themselves (testsetup.mjs).
let ended = false;
function endAll() {
  if (ended) {
    return;
  }
  ended = true;
  signal(node.pid, "SIGSTOP");
  let below = [];
  try {
    below = under(parents(), node.pid);
  } catch (error) {
    console.error(`npm test: the test processes couldn't be listed, so they end themselves. ${error.message}`);
  }
  try {
    for (const pid of below) signal(pid, "SIGKILL");
  } finally {
    signal(node.pid, "SIGKILL");
  }
}
process.on("exit", endAll);
// SIGALRM is what a time limit set from outside sends, as perl's alarm does. It
// reaches this process only when that started node itself: npm ends without
// passing it on, and lookAndGoOn sees that npm is gone.
for (const name of ["SIGHUP", "SIGINT", "SIGTERM", "SIGALRM"]) {
  process.on(name, () => process.exit(128 + constants.signals[name]));
}

// What went wrong besides a failed test. It's said at once, and again at the
// end, where it isn't lost among the tests' own lines.
const problems = [];
function problem(text) {
  problems.push(text);
  console.error(`\nnpm test: ${text}`);
}

function fileOf(pid) {
  const note = join(started, String(pid));
  const bundle = existsSync(note) ? readFileSync(note, "utf8") : "";
  return files.find((f) => bundleOf(f) === bundle);
}

const nameOf = (file) => (file === undefined ? "a test process whose file isn't known" : `test/${file}`);
const size = (bytes) => `${Math.round(bytes / 2 ** 20)} MB`;
const tookLonger = `took longer than ${timeLimit % 60_000 === 0 ? `${timeLimit / 60_000} min` : `${timeLimit / 1000} s`}`;

// endFile ends a file's process and what its tests started, and says whether it
// did. A number can belong to somebody else's process by now, so it looks again.
function endFile(pid, because = pid) {
  const now = parents();
  const below = under(now, pid);
  if (now.get(pid) !== node.pid || !(because === pid || below.includes(because))) {
    return false;
  }
  for (const each of [pid, ...below]) signal(each, "SIGKILL");
  return true;
}

// When a look first saw each file's process.
const since = new Map();

function lookAtTime(pids) {
  for (const pid of since.keys()) if (!pids.includes(pid)) since.delete(pid);
  for (const pid of pids) {
    if (!since.has(pid)) since.set(pid, performance.now());
    if (performance.now() - since.get(pid) > timeLimit + GRACE_MS && endFile(pid)) {
      problem(`${nameOf(fileOf(pid))} ${tookLonger} and was ended.`);
    }
  }
}

// A file can also pass the limit and still end by itself, within the grace: in
// some versions node ends only the test that hangs. testsetup.mjs notes those.
function endedLate() {
  return readdirSync(started)
    .filter((name) => name.startsWith("late-"))
    .map((name) => readFileSync(join(started, name), "utf8"))
    .map((bundle) => `${nameOf(files.find((f) => bundleOf(f) === bundle))} ${tookLonger}.`);
}

function look() {
  const seen = parents();
  const pids = [...seen].filter(([, parent]) => parent === node.pid).map(([pid]) => pid);
  lookAtTime(pids);
  // Each file's process, and the ones its tests started.
  const mine = pids.map((pid) => [pid, ...under(seen, pid)]);
  const held = memory([node.pid, ...mine.flat()]);
  const over = (pid) => (held.get(pid) ?? 0) > limit;
  const says = (pid) => `held ${size(held.get(pid))} of memory, over the limit of ${size(limit)}, and was ended`;
  if (over(node.pid)) {
    problem(`node's own test runner ${says(node.pid)}.`);
    process.exit(1);
  }
  for (const [pid, ...below] of mine) {
    const large = [pid, ...below].find(over);
    if (large === undefined || !endFile(pid, large)) {
      continue;
    }
    const what = nameOf(fileOf(pid));
    problem(`${large === pid ? what : `a process started by ${what}`} ${says(large)}.`);
  }
}

let failed = 0;
let next;
function lookAndGoOn() {
  if (process.ppid !== startedBy) {
    problem("what started this run is gone, so the run was ended.");
    process.exit(1);
  }
  try {
    look();
    failed = 0;
  } catch (error) {
    failed++;
    if (failed === FAILED_LOOKS) {
      problem(`the memory of the tests couldn't be read ${FAILED_LOOKS} times in a row, so the run was ended. ${error.message}`);
      process.exit(1);
    }
  }
  next = setTimeout(lookAndGoOn, failed === 0 ? LOOK_EVERY_MS : LOOK_AGAIN_MS);
}
next = setTimeout(lookAndGoOn, LOOK_EVERY_MS);

node.on("error", (error) => {
  ended = true;
  throw error;
});
node.on("exit", (code) => {
  ended = true;
  clearTimeout(next);
  problems.push(...endedLate());
  for (const text of problems) console.error(`npm test: ${text}`);
  process.exit(problems.length > 0 ? 1 : (code ?? 1));
});
