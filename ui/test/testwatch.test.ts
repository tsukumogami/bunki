// How npm test looks after its test processes: one that holds too much memory
// or takes too long is ended and named, no other process is touched, an
// interrupted run leaves nothing behind, and no test process outlives its
// runner. Each run here is a copy of the script
// (runnercopy.ts) with limits of its own, and each file that grows stops by
// itself at 1000 MB.
import { strict as assert } from "node:assert";
import { spawn, type ChildProcess } from "node:child_process";
import { writeFileSync } from "node:fs";
import { join } from "node:path";
import { test, type TestContext } from "node:test";
import { setTimeout as wait } from "node:timers/promises";
import { pathToFileURL } from "node:url";
import { memory, parents, readParents, readStatus, readTop, under } from "../scripts/testwatch.mjs";
import { copyWith, PASSES, type Copy } from "./runnercopy";

const MB = 2 ** 20;

// Fills memory with one short text over and over, which compresses to almost
// nothing, as the text of a failed comparison does.
const GROW = `const held = [];
  for (let i = 0; i < 20; i++) {
    held.push(Buffer.alloc(50 * ${MB}, "<li class=row>"));
    await new Promise((done) => setTimeout(done, 100));
  }
  await new Promise((done) => setTimeout(done, 15000));`;
const NOTES_PID = `import { writeFileSync } from "node:fs"; writeFileSync("pid.txt", String(process.pid));`;
const GROWS = `${NOTES_PID}
import { test } from "node:test"; test("grows", async () => { ${GROW} });`;
const lasts = (ms: number) => `${NOTES_PID}
import { test } from "node:test"; test("lasts", async () => { await new Promise((done) => setTimeout(done, ${ms})); });`;

function alive(pid: number): boolean {
  assert.ok(pid > 0, "no process number");
  try {
    process.kill(pid, 0);
    return true;
  } catch {
    return false;
  }
}

async function until(what: string, holds: () => boolean): Promise<void> {
  for (let i = 0; i < 200; i++) {
    if (holds()) return;
    await wait(50);
  }
  assert.fail(`waited 10 seconds: ${what}`);
}

// stranger starts a process that belongs to this test and to no runner.
function stranger(t: TestContext, code: string): ChildProcess & { pid: number } {
  const child = spawn(process.execPath, ["-e", code], { stdio: "ignore" });
  t.after(() => child.kill("SIGKILL"));
  assert.ok(child.pid !== undefined, "the process never started");
  return child as ChildProcess & { pid: number };
}

test("top's memory column is read in every unit", () => {
  const text = "Processes: 700 total\nPhysMem: 30G used (3000M wired), 2000M unused.\n\nPID    MEM\n17     900B\n18     4096K\n19*    97M+\n20     1.5G-\n21     N/A\n";
  assert.deepEqual([...readTop(text)], [[17, 900], [18, 4 * MB], [19, 97 * MB], [20, 1536 * MB]]);
});

test("a status file counts what is swapped out with what is resident", () => {
  const text = "Name:\tnode\nPid:\t9\nPPid:\t7\nVmPeak:\t 9000000 kB\nVmRSS:\t    2048 kB\nVmSwap:\t 1046528 kB\n";
  assert.deepEqual(readStatus(text), { parent: 7, memory: 1024 * MB });
  assert.deepEqual(readStatus("Name:\tnode\nState:\tZ (zombie)\nPPid:\t7\n"), { parent: 7, memory: 0 });
});

test("the processes under one are its own and theirs, and no others", () => {
  const started = readParents("    1     0\n   10     1\n   13    12\n   11    10\n   12    11\n   20     1\n");
  assert.deepEqual(under(started, 10).sort(), [11, 12, 13]);
  assert.deepEqual(under(started, 20), []);
});

test("a look sees all the memory a process has filled, and who started it", async (t) => {
  const { pid } = stranger(t, `const held = Buffer.alloc(300 * ${MB}, "<li class=row>"); setInterval(() => held.length, 1000);`);
  await until("the process never held 300 MB", () => (memory([pid]).get(pid) ?? 0) >= 300 * MB);
  assert.ok((memory([pid]).get(pid) as number) < 600 * MB);
  assert.equal(parents().get(pid), process.pid);
});

test("a test file that holds too much memory is ended and named, and the others go on", async (t) => {
  const copy = copyWith(t, { "a.test.ts": GROWS, "b.test.ts": PASSES });
  const run = copy.run(["--memory-limit=300"]);
  assert.equal(run.status, 1);
  const says = /^npm test: test\/a\.test\.ts held \d+ MB of memory, over the limit of 300 MB, and was ended\.$/gm;
  assert.equal(run.stderr.match(says)?.length, 2, `not said at once and at the end: ${run.stderr}`);
  assert.match(run.stdout, /^(#|ℹ) pass 1$/m);
  await until("the process is still there", () => !alive(Number(copy.file("pid.txt"))));
});

test("one that grows before its file is known is ended too", (t) => {
  // Growing before the setup has run can't be arranged, so this one takes back
  // the note the setup left.
  const forgets = `import { rmSync } from "node:fs"; rmSync(process.env.BUNKI_TEST_STARTED + "/" + process.pid);\n${GROWS}`;
  const run = copyWith(t, { "a.test.ts": forgets }).run(["--memory-limit=300"]);
  assert.equal(run.status, 1);
  assert.match(run.stderr, /^npm test: a test process whose file isn't known held \d+ MB/m);
});

test("a process that a test started is ended for its memory with the test", async (t) => {
  const starts = `import { spawnSync } from "node:child_process";
    import { test } from "node:test"; test("waits", () => { spawnSync(process.execPath, ["--input-type=module", "-e", ${JSON.stringify(GROWS)}]); });`;
  const copy = copyWith(t, { "a.test.ts": starts });
  const run = copy.run(["--memory-limit=300"]);
  assert.equal(run.status, 1);
  assert.match(run.stderr, /^npm test: a process started by test\/a\.test\.ts held \d+ MB/m);
  await until("the process is still there", () => !alive(Number(copy.file("pid.txt"))));
});

test("a process whose number was a test's a moment ago is left alone", async (t) => {
  // The first list with a test file's process in it says that a process of this
  // test's is that one, and that it holds too much. The next list is the real
  // one.
  const other = stranger(t, "setInterval(() => {}, 1000)");
  const { pid } = other;
  const copy = copyWith(t, { "a.test.ts": lasts(6500) });
  copy.watchWith(`import * as real from "./real.mjs";
    import { existsSync, writeFileSync } from "node:fs";
    export const under = real.under;
    export function parents() {
      const found = real.parents();
      const node = [...found].find(([pid, parent]) => parent === process.pid && [...found.values()].includes(pid))?.[0];
      if (node !== undefined && !existsSync("swapped.txt")) {
        writeFileSync("swapped.txt", "yes");
        for (const [pid, parent] of found) if (parent === node) found.delete(pid);
        found.set(${pid}, node);
      }
      return found;
    }
    export const memory = (pids) => new Map(pids.slice(1).map((pid) => [pid, pid === ${pid} ? 2 ** 40 : 1]));`);
  const run = copy.run([]);
  assert.equal(run.status, 0, run.stderr);
  assert.equal(copy.file("swapped.txt"), "yes", "the runner never saw the other process");
  // This test's own process hears that a child has ended only once it waits.
  await wait(200);
  assert.ok(other.exitCode === null && other.signalCode === null, "a process of somebody else's was ended");
});

// A look that fails, by its count, and one that works.
const looksThatFail = (fails: string) => `import * as real from "./real.mjs";
  import { appendFileSync } from "node:fs";
  export const { parents, under } = real;
  let looks = 0;
  export function memory(pids) {
    looks++;
    appendFileSync("looks.txt", "x");
    if (${fails}) throw new Error("no answer");
    return real.memory(pids);
  }`;

test("three looks that fail in a row end the run and its tests", async (t) => {
  const copy = copyWith(t, { "a.test.ts": lasts(20000) });
  copy.watchWith(looksThatFail("true"));
  const run = copy.run([]);
  assert.equal(run.status, 1);
  assert.match(run.stderr, /^npm test: the memory of the tests couldn't be read 3 times in a row, so the run was ended\. no answer$/m);
  assert.equal(copy.file("looks.txt"), "xxx");
  await until("the test process is still there", () => !alive(Number(copy.file("pid.txt"))));
});

test("two looks that fail, one that works and two more don't end the run", (t) => {
  // The test in the copy lasts until the fifth look, however long the looks
  // take, and fails when there hasn't been one after 30 seconds. Its test
  // doesn't start a line, or core/tools/windowlist would take it for this file's.
  const fiveLooks = `import { existsSync, readFileSync } from "node:fs";
    const looks = () => (existsSync("looks.txt") ? readFileSync("looks.txt", "utf8").length : 0);
    import { test } from "node:test"; test("lasts five looks", async () => {
      const end = Date.now() + 30000;
      while (looks() < 5) {
        if (Date.now() > end) throw new Error("only " + looks() + " looks in 30 seconds");
        await new Promise((done) => setTimeout(done, 50));
      }
    });`;
  const copy = copyWith(t, { "a.test.ts": fiveLooks });
  copy.watchWith(looksThatFail("looks !== 3 && looks < 6"));
  const run = copy.run([]);
  assert.equal(run.status, 0, run.stderr + run.stdout);
  assert.ok(copy.file("looks.txt").length >= 5, `${copy.file("looks.txt").length} looks`);
});

// Loaded into the runner before it starts: node's test runner gets no time limit,
// so what a run says about one is the runner's own, whatever this node does.
const NODE_TIMES_NOTHING = `import childProcess from "node:child_process";
import { syncBuiltinESMExports } from "node:module";
const spawn = childProcess.spawn;
childProcess.spawn = (command, args, options) => spawn(command, args.filter((arg) => !arg.startsWith("--test-timeout=")), options);
syncBuiltinESMExports();`;

function timedByTheRunner(copy: Copy, args: string[]) {
  writeFileSync(join(copy.root, "notimes.mjs"), NODE_TIMES_NOTHING);
  return copy.run(args, ["--import", pathToFileURL(join(copy.root, "notimes.mjs")).href]);
}

// Each would go on for two minutes, far past the limit and the grace.
const HANGS = {
  "inside a test": lasts(120_000),
  "before its first test": `${NOTES_PID}
    await new Promise((done) => setTimeout(done, 120000));`,
  "and keeps its process busy": `${NOTES_PID}
    import { test } from "node:test"; test("is busy", () => { const end = Date.now() + 120000; while (Date.now() < end); });`,
};
for (const [how, text] of Object.entries(HANGS)) {
  test(`a test file that hangs ${how} is ended and named, and the others go on`, async (t) => {
    const copy = copyWith(t, { "a.test.ts": text, "b.test.ts": PASSES });
    const run = timedByTheRunner(copy, ["--test-timeout=5000"]);
    assert.equal(run.status, 1);
    const says = /^npm test: test\/a\.test\.ts took longer than 5 s and was ended\.$/gm;
    assert.equal(run.stderr.match(says)?.length, 2, `not said at once and at the end: ${run.stderr}`);
    assert.match(run.stdout, /^(#|ℹ) pass 1$/m);
    await until("the process is still there", () => !alive(Number(copy.file("pid.txt"))));
  });
}

test("a test file that ends by itself after the time limit fails the run and is named", (t) => {
  const run = timedByTheRunner(copyWith(t, { "a.test.ts": lasts(5500) }), ["--test-timeout=5000"]);
  assert.equal(run.status, 1);
  assert.match(run.stdout, /^(#|ℹ) pass 1$/m);
  assert.match(run.stderr, /^npm test: test\/a\.test\.ts took longer than 5 s\.$/m);
});

test("node gets the time limit too, and its own report says which test hung", (t) => {
  const run = copyWith(t, { "a.test.ts": lasts(120_000) }).run(["--test-timeout=5000"]);
  assert.equal(run.status, 1);
  assert.match(run.stdout, /timed out after 5000ms/);
});

for (const [name, status] of [["SIGINT", 130], ["SIGTERM", 143], ["SIGHUP", 129], ["SIGALRM", 142]] as const) {
  test(`a run ended by ${name} leaves no process behind`, async (t) => {
    // The test starts a process of its own, which has to go with it.
    const copy = copyWith(t, {
      "a.test.ts": `import { spawn } from "node:child_process"; import { writeFileSync as write } from "node:fs";
        write("child.txt", String(spawn(process.execPath, ["-e", "setTimeout(() => {}, 20000)"], { stdio: "ignore" }).pid));
        ${lasts(20000)}`,
    });
    const run = copy.start([]);
    const ended = new Promise((done) => run.once("exit", done));
    t.after(() => run.kill("SIGKILL"));
    await until("the test never started", () => copy.file("pid.txt") !== "" && copy.file("child.txt") !== "");
    const all = under(parents(), run.pid as number);
    const pids = [Number(copy.file("pid.txt")), Number(copy.file("child.txt"))];
    assert.ok(pids.every((pid) => all.includes(pid)), "the test's processes aren't under the runner");
    run.kill(name);
    assert.equal(await ended, status);
    await until("a process of the run is still there", () => !all.some(alive));
  });
}

// Never lets its process do anything else, as a failing test does while node
// writes out its values.
const BUSY = `${NOTES_PID}
import { test } from "node:test"; test("is busy", () => { const end = Date.now() + 20000; while (Date.now() < end); });`;

test("a run whose processes can't be listed leaves none behind", async (t) => {
  const copy = copyWith(t, { "a.test.ts": BUSY });
  copy.watchWith(`export { memory, under } from "./real.mjs";
    export function parents() { throw new Error("no list"); }`);
  const run = copy.run([]);
  assert.equal(run.status, 1);
  assert.match(run.stderr, /3 times in a row, so the run was ended\. no list$/m);
  await until("the test process is still there", () => !alive(Number(copy.file("pid.txt"))));
});

test("test processes end by themselves when their runner is killed", async (t) => {
  const copy = copyWith(t, { "a.test.ts": BUSY });
  const run = copy.start([]);
  await until("the test never started", () => copy.file("pid.txt") !== "");
  const all = under(parents(), run.pid as number);
  assert.ok(all.includes(Number(copy.file("pid.txt"))), "the test's process isn't under the runner");
  run.kill("SIGKILL");
  await until("a process of the run is still there", () => !all.some(alive));
});

test("a run ends with its tests when what started it is gone", async (t) => {
  const copy = copyWith(t, { "a.test.ts": BUSY });
  // The shell stands for npm, which passes on no SIGALRM and no SIGKILL.
  const env = { ...process.env };
  delete env["NODE_TEST_CONTEXT"];
  const shell = spawn("/bin/sh", ["-c", '"$0" scripts/test.mjs & wait', process.execPath], { cwd: copy.root, env, stdio: "ignore" });
  t.after(() => shell.kill("SIGKILL"));
  await until("the test never started", () => copy.file("pid.txt") !== "");
  const all = under(parents(), shell.pid as number);
  assert.ok(all.includes(Number(copy.file("pid.txt"))), "the test's process isn't under the shell");
  shell.kill("SIGKILL");
  await until("a process of the run is still there", () => !all.some(alive));
});

// Loaded into the runner before it starts: once the build is done it notes its
// number and waits until what started it is gone, so that happens during the build.
const WAITS_IN_THE_BUILD = `import fs from "node:fs";
import { syncBuiltinESMExports } from "node:module";
const { mkdirSync, writeFileSync } = fs;
const startedBy = process.ppid;
fs.mkdirSync = (path, ...rest) => {
  if (String(path).endsWith("started")) {
    writeFileSync("runner.txt", String(process.pid));
    const nap = new Int32Array(new SharedArrayBuffer(4));
    for (let i = 0; i < 200 && process.ppid === startedBy; i++) Atomics.wait(nap, 0, 0, 50);
  }
  return mkdirSync(path, ...rest);
};
syncBuiltinESMExports();`;

test("a run ends by itself when what started it went away during the build", async (t) => {
  const copy = copyWith(t, { "a.test.ts": BUSY });
  writeFileSync(join(copy.root, "waits.mjs"), WAITS_IN_THE_BUILD);
  const env = { ...process.env };
  delete env["NODE_TEST_CONTEXT"];
  const shell = spawn("/bin/sh", ["-c", '"$0" --import ./waits.mjs scripts/test.mjs & wait', process.execPath], { cwd: copy.root, env, stdio: "ignore" });
  t.after(() => shell.kill("SIGKILL"));
  await until("the build never ended", () => copy.file("runner.txt") !== "");
  shell.kill("SIGKILL");
  await until("the runner is still there", () => !alive(Number(copy.file("runner.txt"))));
});
