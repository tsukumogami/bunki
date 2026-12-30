// What npm test takes, refuses and starts, on a copy of its script
// (runnercopy.ts).
import { strict as assert } from "node:assert";
import { existsSync, writeFileSync } from "node:fs";
import { join } from "node:path";
import { test } from "node:test";
import { pathToFileURL } from "node:url";
import { copyWith, FAILS, PASSES, type Copy } from "./runnercopy";

// Writes down when its file started and ended, half a second apart. Its test
// shares a line with the import: a line that starts with test( is read as one of
// this file's own tests by the check on docs/window-list.md.
const TIMED = `import { appendFileSync } from "node:fs";
import { test } from "node:test"; test("takes a while", async () => {
  appendFileSync("times.txt", "start\\n");
  await new Promise((done) => setTimeout(done, 500));
  appendFileSync("times.txt", "end\\n");
});`;

// Loaded into the script's process before the script: writes down each start of
// node's test runner, and starts a node that does nothing in its place. esbuild
// starts its own process the same way, and that one is left alone.
const RECORDER = `import childProcess from "node:child_process";
import { appendFileSync } from "node:fs";
import { syncBuiltinESMExports } from "node:module";
const spawn = childProcess.spawn;
childProcess.spawn = (command, args, options) => {
  if (args[0] !== "--test") return spawn(command, args, options);
  const { env, ...rest } = options;
  appendFileSync("calls.txt", JSON.stringify([command, args, rest]) + "\\n");
  return spawn(command, ["-e", ""], options);
};
syncBuiltinESMExports();`;

function recorded(copy: Copy, args: string[], first = "") {
  writeFileSync(join(copy.root, "recorder.mjs"), `${RECORDER}\n${first}`);
  return copy.run(args, ["--import", pathToFileURL(join(copy.root, "recorder.mjs")).href]);
}
const calls = (copy: Copy) => copy.file("calls.txt").split("\n").filter(Boolean).map((line) => JSON.parse(line) as unknown);

// The one start of node there should be, with these arguments and bundles.
// Nothing here is a terminal, so the report is named too.
function startsNode(copy: Copy, args: string[], names: string[], report = ["--test-reporter=tap"]): void {
  const bundles = names.map((f) => join(copy.root, ".test-build", f));
  assert.deepEqual(calls(copy), [[process.execPath, ["--test", ...args, ...report, ...bundles], { stdio: "inherit", cwd: copy.root }]]);
}

test("npm test with nothing set starts node with --test, the time limit and every bundle", (t) => {
  const copy = copyWith(t, { "a.test.ts": PASSES, "b.test.tsx": PASSES, "helper.ts": "" });
  const run = recorded(copy, []);
  assert.equal(run.status, 0, run.stderr);
  startsNode(copy, ["--test-timeout=1800000"], ["a.test.mjs", "b.test.mjs"]);
});

test("npm test names the tap report, but not in a terminal or when NODE_OPTIONS names one", (t) => {
  const piped = copyWith(t, { "a.test.ts": PASSES });
  assert.match(piped.run([]).stdout, /^ok 1 - passes$/m);
  for (const first of ["process.stdout.isTTY = true;", 'process.env.NODE_OPTIONS = "--test-reporter=dot";']) {
    const copy = copyWith(t, { "a.test.ts": PASSES });
    const run = recorded(copy, [], first);
    assert.equal(run.status, 0, run.stderr);
    startsNode(copy, ["--test-timeout=1800000"], ["a.test.mjs"], []);
  }
});

test("npm test hands the number of files to run at once to node, before the bundles", (t) => {
  const copy = copyWith(t, { "a.test.ts": PASSES, "b.test.tsx": PASSES });
  const run = recorded(copy, ["--test-concurrency=12"]);
  assert.equal(run.status, 0, run.stderr);
  startsNode(copy, ["--test-concurrency=12", "--test-timeout=1800000"], ["a.test.mjs", "b.test.mjs"]);
});

test("npm test hands on a name pattern and a time limit, and keeps the memory limit to itself", (t) => {
  const copy = copyWith(t, { "a.test.ts": PASSES });
  const run = recorded(copy, ["--test-name-pattern=the rail, or a=b", "--memory-limit=500", "--test-timeout=2000"]);
  assert.equal(run.status, 0, run.stderr);
  startsNode(copy, ["--test-name-pattern=the rail, or a=b", "--test-timeout=2000"], ["a.test.mjs"]);
});

for (const [how, names] of [["by its name", ["b.test.tsx"]], ["by its path", ["test/b.test.tsx"]], ["twice", ["b.test.tsx", "./test/b.test.tsx"]]] as const) {
  test(`npm test runs only the file named ${how}`, (t) => {
    const copy = copyWith(t, { "a.test.ts": FAILS, "b.test.tsx": PASSES, "c.test.ts": FAILS });
    const run = copy.run([...names]);
    assert.equal(run.status, 0, run.stderr);
    assert.match(run.stdout, /^(#|ℹ) tests 1$/m);
    assert.ok(!existsSync(join(copy.root, ".test-build", "a.test.mjs")), "another file was built");
  });
}

// Each with the argument the refusal names.
const refused: [string, string[], string][] = [
  ["0", ["--test-concurrency=0"], '"--test-concurrency=0"'],
  ["a negative number", ["--test-concurrency=-1"], '"--test-concurrency=-1"'],
  ["1.5", ["--test-concurrency=1.5"], '"--test-concurrency=1.5"'],
  ["text", ["--test-concurrency=four"], '"--test-concurrency=four"'],
  ["a number with text after it", ["--test-concurrency=4x"], '"--test-concurrency=4x"'],
  ["an empty value", ["--test-concurrency="], '"--test-concurrency="'],
  ["no value", ["--test-concurrency"], '"--test-concurrency"'],
  ["the number as an argument of its own", ["--test-concurrency", "4"], '"--test-concurrency"'],
  ["the setting twice", ["--test-concurrency=4", "--test-concurrency=2"], "--test-concurrency is given twice"],
  ["another of node's options", ["--test-only"], '"--test-only"'],
  ["a file that isn't there", ["a.test.ts", "gone.test.ts"], '"gone.test.ts"'],
  ["a file that holds no tests", ["helper.ts"], '"helper.ts"'],
  ["a file outside test/", ["../test/a.test.ts"], '"../test/a.test.ts"'],
  ["another of node's options with a value", ["--test-reporter=dot"], '"--test-reporter=dot"'],
  ["an empty name pattern", ["--test-name-pattern="], '"--test-name-pattern="'],
  ["a memory limit of 0", ["--memory-limit=0"], '"--memory-limit=0"'],
  ["a time limit in words", ["--test-timeout=long"], '"--test-timeout=long"'],
  ["an empty argument", [""], '""'],
];
for (const [what, args, named] of refused) {
  test(`npm test refuses ${what} before it builds or runs a test`, (t) => {
    const copy = copyWith(t, { "a.test.ts": PASSES, "helper.ts": "" });
    const run = recorded(copy, args);
    assert.equal(run.status, 2);
    const [why, , ...usage] = run.stderr.split("\n");
    assert.ok(why?.startsWith("npm test: ") && why.includes(named), why);
    for (const taken of ["<file>", "--test-name-pattern=", "--test-concurrency=", "--test-timeout=", "--memory-limit="]) {
      assert.ok(usage.some((line) => line.trim().startsWith(taken)), `the refusal doesn't name ${taken}`);
    }
    assert.deepEqual(calls(copy), []);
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
  const lines = copy.file("times.txt").trim().split("\n");
  assert.equal(lines.length, 2 * names.length);
  let running = 0;
  let most = 0;
  for (const line of lines) {
    running += line === "start" ? 1 : -1;
    most = Math.max(most, running);
  }
  assert.ok(most <= 2, `${most} files ran at once`);
});
