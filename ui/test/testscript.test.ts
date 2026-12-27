// Runs a copy of scripts/test.mjs, the script behind npm test, in a folder of
// its own with small test files. The copy builds into that folder's
// .test-build, so it never touches the one this test runs from, and it never
// starts the page's own tests.
import { strict as assert } from "node:assert";
import { spawnSync } from "node:child_process";
import { copyFileSync, existsSync, mkdirSync, mkdtempSync, readFileSync, realpathSync, rmSync, symlinkSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join, resolve } from "node:path";
import { test, type TestContext } from "node:test";
import { pathToFileURL } from "node:url";

const PASSES = `import { test } from "node:test"; test("passes", () => {});`;
const FAILS = `import { test } from "node:test"; test("fails", () => { throw new Error("on purpose"); });`;

// Writes down when its file started and ended, half a second apart. Its test
// shares a line with the import: a line that starts with test( is read as one of
// this file's own tests by the check on docs/window-list.md.
const TIMED = `import { appendFileSync } from "node:fs";
import { test } from "node:test"; test("takes a while", async () => {
  appendFileSync("times.txt", "start\\n");
  await new Promise((done) => setTimeout(done, 500));
  appendFileSync("times.txt", "end\\n");
});`;

// Loaded into the script's process before the script: writes down each call to
// spawnSync instead of making it, and answers that the tests passed.
const RECORDER = `import childProcess from "node:child_process";
import { appendFileSync } from "node:fs";
import { syncBuiltinESMExports } from "node:module";
childProcess.spawnSync = (...call) => {
  appendFileSync("calls.txt", JSON.stringify(call) + "\\n");
  return { status: 0 };
};
syncBuiltinESMExports();`;

interface Copy {
  root: string;
  run: (args: string[], nodeArgs?: string[]) => { status: number | null; stdout: string; stderr: string };
  calls: () => unknown[];
}

function copyWith(t: TestContext, files: Record<string, string>): Copy {
  // The script finds its own folder by its real path, which on a Mac isn't the
  // one tmpdir() gives.
  const root = realpathSync(mkdtempSync(join(tmpdir(), "bunki-test-script-")));
  t.after(() => rmSync(root, { recursive: true, force: true }));
  mkdirSync(join(root, "scripts"));
  mkdirSync(join(root, "test"));
  copyFileSync("scripts/test.mjs", join(root, "scripts", "test.mjs"));
  symlinkSync(resolve("node_modules"), join(root, "node_modules"), "dir");
  for (const [name, text] of Object.entries(files)) writeFileSync(join(root, "test", name), text);
  writeFileSync(join(root, "recorder.mjs"), RECORDER);

  // node sets NODE_TEST_CONTEXT for this file, and a runner that inherits it
  // skips its files.
  const env = { ...process.env };
  delete env["NODE_TEST_CONTEXT"];
  return {
    root,
    run: (args, nodeArgs = []) =>
      spawnSync(process.execPath, [...nodeArgs, join(root, "scripts", "test.mjs"), ...args], { cwd: root, env, encoding: "utf8" }),
    calls: () => {
      const file = join(root, "calls.txt");
      return existsSync(file) ? readFileSync(file, "utf8").trim().split("\n").map((line) => JSON.parse(line) as unknown) : [];
    },
  };
}

const recorded = (copy: Copy, args: string[]) =>
  copy.run(args, ["--import", pathToFileURL(join(copy.root, "recorder.mjs")).href]);

test("npm test with nothing set starts node with --test and the bundles alone", (t) => {
  const copy = copyWith(t, { "a.test.ts": PASSES, "b.test.tsx": PASSES, "helper.ts": "" });
  const run = recorded(copy, []);
  assert.equal(run.status, 0, run.stderr);
  const bundles = ["a.test.mjs", "b.test.mjs"].map((f) => join(copy.root, ".test-build", f));
  assert.deepEqual(copy.calls(), [[process.execPath, ["--test", ...bundles], { stdio: "inherit", cwd: copy.root }]]);
});

test("npm test hands the number of files to run at once to node, before the bundles", (t) => {
  const copy = copyWith(t, { "a.test.ts": PASSES, "b.test.tsx": PASSES });
  const run = recorded(copy, ["--test-concurrency=12"]);
  assert.equal(run.status, 0, run.stderr);
  const bundles = ["a.test.mjs", "b.test.mjs"].map((f) => join(copy.root, ".test-build", f));
  assert.deepEqual(copy.calls(), [
    [process.execPath, ["--test", "--test-concurrency=12", ...bundles], { stdio: "inherit", cwd: copy.root }],
  ]);
});

const refused: [string, string[]][] = [
  ["0", ["--test-concurrency=0"]],
  ["a negative number", ["--test-concurrency=-1"]],
  ["1.5", ["--test-concurrency=1.5"]],
  ["text", ["--test-concurrency=four"]],
  ["a number with text after it", ["--test-concurrency=4x"]],
  ["an empty value", ["--test-concurrency="]],
  ["no value", ["--test-concurrency"]],
  ["the number as an argument of its own", ["--test-concurrency", "4"]],
  ["the setting twice", ["--test-concurrency=4", "--test-concurrency=2"]],
  ["another of node's options", ["--test-only"]],
  ["a file name", ["test/a.test.ts"]],
  ["an empty argument", [""]],
];
for (const [what, args] of refused) {
  test(`npm test refuses ${what} before it builds or runs a test`, (t) => {
    const copy = copyWith(t, { "a.test.ts": PASSES });
    const run = recorded(copy, args);
    assert.equal(run.status, 2);
    const given = args.map((a) => JSON.stringify(a)).join(" ");
    assert.equal(
      run.stderr,
      "npm test takes only --test-concurrency=<n>, where <n> is a whole number above zero, " +
        `as in npm test -- --test-concurrency=4; it was given ${given}.\n`,
    );
    assert.deepEqual(copy.calls(), []);
    assert.ok(!existsSync(join(copy.root, ".test-build")), "the script built the tests first");
  });
}

for (const args of [[], ["--test-concurrency=2"]]) {
  const how = args.length === 0 ? "with nothing set" : "with the number set";
  // The runner's summary lines start with # or, from node 23 on, with ℹ.
  test(`npm test ${how} passes on whether the tests passed`, (t) => {
    const failing = copyWith(t, { "a.test.ts": PASSES, "b.test.ts": FAILS }).run(args);
    assert.equal(failing.status, 1, failing.stderr);
    assert.match(failing.stdout, /^(#|ℹ) fail 1$/m);
    const passing = copyWith(t, { "a.test.ts": PASSES, "b.test.ts": PASSES }).run(args);
    assert.equal(passing.status, 0, passing.stderr);
    assert.match(passing.stdout, /^(#|ℹ) pass 2$/m);
  });
}

test("npm test runs no more files at once than the number set", (t) => {
  const names = ["a", "b", "c", "d", "e"];
  const copy = copyWith(t, Object.fromEntries(names.map((n) => [`${n}.test.ts`, TIMED])));
  const run = copy.run(["--test-concurrency=2"]);
  assert.equal(run.status, 0, run.stderr);
  const lines = readFileSync(join(copy.root, "times.txt"), "utf8").trim().split("\n");
  assert.equal(lines.length, 2 * names.length);
  let running = 0;
  let most = 0;
  for (const line of lines) {
    running += line === "start" ? 1 : -1;
    most = Math.max(most, running);
  }
  assert.ok(most <= 2, `${most} files ran at once`);
});
