// Unit tests for starting bunki-core, run under plain Node with `npm test`
// against stand-in bunki-core scripts. Linux and macOS only.
import { test } from "node:test";
import assert from "node:assert/strict";
import { chmodSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { createServer } from "node:net";
import { tmpdir } from "node:os";
import { join } from "node:path";
import {
  CLEANING_LINE,
  CoreStartError,
  FINISHING_ERROR,
  GROUP_READ_TIMEOUT_MS,
  MAKE_STOP_TIMEOUT_MS,
  START_TIMEOUT_MS,
  STOP_TIMEOUT_MS,
  childGroups,
  isBusyPort,
  startCore,
} from "../src/main/core.ts";

// The PRD gives a quit 5 seconds to end every bunki process. The app waits
// STOP_TIMEOUT_MS for bunki-core, may spend GROUP_READ_TIMEOUT_MS reading
// its process groups before killing it, and then needs time of its own to
// exit; this much of the 5 seconds is kept for that. The margin is a
// budget, not a measurement: this only checks the numbers add up, and the
// installed-app test times real quits.
const QUIT_LIMIT_MS = 5000;
const APP_EXIT_MARGIN_MS = 1250;

test("the stop limit leaves the app time to quit within 5 seconds", () => {
  assert.ok(
    STOP_TIMEOUT_MS + GROUP_READ_TIMEOUT_MS + APP_EXIT_MARGIN_MS <= QUIT_LIMIT_MS,
    `by its own limits the app's quit can't finish within 5 s every time: it waits ${STOP_TIMEOUT_MS} ms for bunki-core, up to ${GROUP_READ_TIMEOUT_MS} ms reading its groups and keeps ${APP_EXIT_MARGIN_MS} ms to exit, over ${QUIT_LIMIT_MS} ms`,
  );
});

test("the groups killed with bunki-core are the ones its children lead", () => {
  const ps = [
    "    1     0     1",
    "  500     1   500", // bunki-core's own parent
    "  600   500   500", // bunki-core, in the app's group
    "  700   600   700", // a niwa run, leading its own group
    "  701   700   700", // that run's child, in its group
    "  800   600   500", // a child left in bunki-core's own group
    "  900   600   900", // a koto run
    "  950   700   950", // a group a run started apart from itself
    "  pid  ppid  pgid", // a header, were one printed
    "  1000 600", // a short line
    "",
  ].join("\n");
  assert.deepEqual(childGroups(ps, 600), [700, 900]);
  assert.deepEqual(childGroups(ps, 4242), [], "a process with no children leads no groups");
  assert.deepEqual(childGroups("", 600), []);
});

function alive(pid) {
  try {
    process.kill(pid, 0);
    return true;
  } catch {
    return false;
  }
}

async function waitFor(check, ms) {
  const deadline = Date.now() + ms;
  while (!check()) {
    if (Date.now() >= deadline) {
      return false;
    }
    await new Promise((resolve) => setTimeout(resolve, 50));
  }
  return true;
}

function standIn(t, body) {
  const dir = mkdtempSync(join(tmpdir(), "bunki-core-test-"));
  t.after(() => rmSync(dir, { recursive: true, force: true }));
  const path = join(dir, "bunki-core");
  writeFileSync(path, `#!/bin/sh\n${body}\n`);
  chmodSync(path, 0o755);
  return path;
}

const env = { PATH: "/usr/bin:/bin" };
// The stand-ins never create it.
const dataDir = "/nonexistent/bunki-core-data";

async function startFailure(opts) {
  try {
    const core = await startCore(opts);
    await core.stop();
  } catch (err) {
    assert.ok(err instanceof CoreStartError, `not a CoreStartError: ${err}`);
    return err.report;
  }
  assert.fail("bunki-core started");
}

test("a bunki-core that exits 3 reports the status and its last error line", async (t) => {
  const binary = standIn(t, 'echo "first line" >&2\necho "bunki-core: <b>broken</b>" >&2\nexit 3');
  const report = await startFailure({ binary, env, dataDir, port: 7471 });
  assert.deepEqual(report, {
    kind: "start-failed",
    port: 7471,
    startTimeoutMs: START_TIMEOUT_MS,
    exitCode: 3,
    signal: null,
    lastErrorLine: "bunki-core: <b>broken</b>",
  });
});

test("a bunki-core that prints nothing is killed at the start limit", async (t) => {
  const binary = standIn(t, "exec sleep 30");
  const started = Date.now();
  const report = await startFailure({ binary, env, dataDir, startTimeoutMs: 500 });
  assert.equal(report.kind, "start-timeout");
  assert.equal(report.signal, "SIGKILL");
  assert.ok(Date.now() - started < 3000, "the start limit wasn't kept");
});

test("a binary that can't be run is a start failure", async () => {
  const report = await startFailure({ binary: "/nonexistent/bunki-core", env, dataDir });
  assert.equal(report.kind, "start-failed");
  assert.equal(report.exitCode, null);
});

test("the busy-port exit is told apart from other failures", async (t) => {
  const server = createServer();
  await new Promise((resolve) => server.listen(0, "127.0.0.1", resolve));
  t.after(() => server.close());
  const port = server.address().port;
  // The real bunki-core's message for a taken port.
  const line = `bunki-core: can't listen on 127.0.0.1 port ${port}: listen tcp4 127.0.0.1:${port}: bind: address already in use`;
  const lineFile = join(mkdtempSync(join(tmpdir(), "bunki-core-test-")), "line");
  t.after(() => rmSync(join(lineFile, ".."), { recursive: true, force: true }));
  writeFileSync(lineFile, `${line}\n`);
  const binary = standIn(t, `cat '${lineFile}' >&2\nexit 1`);
  const report = await startFailure({ binary, env, dataDir, port });
  assert.equal(report.kind, "busy-port");
  assert.equal(report.port, port);

  assert.equal(isBusyPort(1, line, port), true);
  assert.equal(isBusyPort(2, line, port), false, "only status 1 is the listen failure");
  assert.equal(isBusyPort(1, line, port + 1), false, "another port's message isn't this one");
  assert.equal(
    isBusyPort(1, `bunki-core: can't listen on 127.0.0.1 port ${port}: listen tcp4: permission denied`, port),
    false,
    "a listen failure that isn't a taken address isn't a busy port",
  );
});

test("an earlier bunki-core still cleaning up is told apart from a data folder in use", async (t) => {
  const go = readFileSync(new URL("../../core/internal/appdata/appdata.go", import.meta.url), "utf8");
  assert.equal(/^var ErrCleaning = errors\.New\("(.*)"\)$/m.exec(go)?.[1], FINISHING_ERROR);

  for (const [words, status, kind] of [
    [FINISHING_ERROR, 1, "finishing"],
    ["another bunki-core is already using this data directory", 1, "start-failed"],
    [FINISHING_ERROR, 2, "start-failed"],
  ]) {
    const line = `bunki-core: ${dataDir}: ${words}`;
    const binary = standIn(t, `echo '${line}' >&2\nexit ${status}`);
    const report = await startFailure({ binary, env, dataDir });
    assert.equal(report.kind, kind, `status ${status} with "${line}"`);
    assert.equal(report.exitCode, status);
    assert.equal(report.lastErrorLine, line);
  }
});

test("bunki-core gets its port, data folder and --exit-with-stdin, and its link is kept as printed", async (t) => {
  const argsFile = join(mkdtempSync(join(tmpdir(), "bunki-core-test-")), "args");
  t.after(() => rmSync(join(argsFile, ".."), { recursive: true, force: true }));
  // The real bunki-core prints its address with the start code as the fragment.
  const link = "http://127.0.0.1:7471/#Ab3_-x9ZqWm2Lr8KpTn5Vc7Hd1Jf4Gs6Ye0Ui2Oa9Q";
  const binary = standIn(t, `printf '%s\\n' "$@" > '${argsFile}'\necho '${link}'\nexec cat > /dev/null`);
  const core = await startCore({ binary, env, dataDir: "/home/someone/.config/bunki/core" });
  t.after(() => core.stop());
  assert.equal(core.url, link, "the link wasn't kept exactly as printed");
  assert.deepEqual(readFileSync(argsFile, "utf8").trim().split("\n"), [
    "--port",
    "7471",
    "--data-dir",
    "/home/someone/.config/bunki/core",
    "--exit-with-stdin",
    "--setup-on-stdin",
  ]);
});

test("a running bunki-core that is killed is reported once, and a stopped one isn't", async (t) => {
  const pidFile = join(mkdtempSync(join(tmpdir(), "bunki-core-test-")), "pid");
  t.after(() => rmSync(join(pidFile, ".."), { recursive: true, force: true }));
  // exec keeps the shell's pid, so the pid written is the one that sleeps.
  // The error line goes out before the address: startCore resolves on the
  // address and the kill follows at once, so a line written after it could
  // still be unwritten when the shell dies.
  const binary = standIn(
    t,
    `echo $$ > '${pidFile}'\necho "bunki-core: dying" >&2\necho "http://127.0.0.1:7471/"\nexec sleep 30`,
  );
  const core = await startCore({ binary, env, dataDir });
  const exited = new Promise((resolve) => core.onExit(resolve));
  process.kill(Number(readFileSync(pidFile, "utf8").trim()), "SIGKILL");
  const report = await exited;
  assert.equal(report.kind, "exited");
  assert.equal(report.signal, "SIGKILL");
  assert.equal(report.lastErrorLine, "bunki-core: dying");

  const quiet = await startCore({ binary, env, dataDir });
  let told = false;
  quiet.onExit(() => {
    told = true;
  });
  await quiet.stop();
  await new Promise((resolve) => setTimeout(resolve, 700));
  assert.equal(told, false, "a stop asked for counted as bunki-core stopping on its own");
});

test("a bunki-core that ignores the stop is killed with the process group of each run it started", async (t) => {
  const dir = mkdtempSync(join(tmpdir(), "bunki-core-test-"));
  const pidsFile = join(dir, "pids");
  // A Node stand-in, since sh has no portable way to start a child in a
  // group of its own: the run is spawned detached, so it leads its own
  // group as niwa and koto runs do, and it starts a child of its own in that
  // group. A second child stays in bunki-core's own group, which isn't a
  // run's and must not be killed. The stand-in reads its standard input and
  // ignores its end, as a stuck bunki-core would.
  const binary = join(dir, "bunki-core");
  writeFileSync(
    binary,
    `#!${process.execPath}
const { spawn } = require("node:child_process");
const { readFileSync, writeFileSync } = require("node:fs");
const run = spawn("/bin/sh", ["-c", "sleep 60 & echo $! > '${pidsFile}.kid'; exec sleep 60"], { detached: true, stdio: "ignore" });
const stay = spawn("/bin/sleep", ["60"], { stdio: "ignore" });
const ready = () => {
  let kid = "";
  try {
    kid = readFileSync("${pidsFile}.kid", "utf8").trim();
  } catch {}
  if (kid === "") {
    setTimeout(ready, 20);
    return;
  }
  writeFileSync("${pidsFile}", [process.pid, run.pid, kid, stay.pid].join(" "));
  console.log("http://127.0.0.1:7471/");
};
ready();
process.stdin.on("data", () => {});
process.stdin.on("end", () => {});
setInterval(() => {}, 1000);
`,
  );
  chmodSync(binary, 0o755);
  const core = await startCore({ binary, env, dataDir });
  const [corePid, runPid, kidPid, stayPid] = readFileSync(pidsFile, "utf8").trim().split(" ").map(Number);
  t.after(() => {
    for (const pid of [corePid, runPid, kidPid, stayPid]) {
      try {
        process.kill(pid, "SIGKILL");
      } catch {
        // Already gone.
      }
    }
    rmSync(dir, { recursive: true, force: true });
  });
  assert.ok(alive(runPid) && alive(kidPid) && alive(stayPid), "the stand-in's children aren't running");

  const started = Date.now();
  await core.stop();
  const took = Date.now() - started;
  // A timer may fire a millisecond or so early by the wall clock, and a
  // loaded runner may run late; the bounds allow for both.
  assert.ok(took >= STOP_TIMEOUT_MS - 50, `the stop didn't wait ${STOP_TIMEOUT_MS} ms before killing (${took} ms)`);
  assert.ok(took <= STOP_TIMEOUT_MS + GROUP_READ_TIMEOUT_MS + 1_000, `the stop took ${took} ms, past its limit and the group read`);
  assert.ok(!alive(corePid), "bunki-core is still running after the stop");
  // A killed run's processes are reaped by init or launchd once bunki-core,
  // their parent, is gone, so give that a moment.
  assert.ok(await waitFor(() => !alive(runPid) && !alive(kidPid), 2_000), "the run's process group outlived bunki-core's kill");
  assert.ok(alive(stayPid), "a child in bunki-core's own group was killed, so the kill reached a group that isn't a run's");
});

// A stand-in that, once its input closes, runs then, a shell script, in
// place of bunki-core's own shutdown.
const stopStandIn = (t, then) => standIn(t, `echo 'http://127.0.0.1:7471/'\ncat > /dev/null\n${then}`);

test("the cleaning line and its limit are the ones bunki-core has", () => {
  const go = readFileSync(new URL("../../core/internal/api/runs.go", import.meta.url), "utf8");
  assert.equal(/^const CleaningLine = "(.*)"$/m.exec(go)?.[1], CLEANING_LINE);
  const limit = Number(/^const MakeShutdownLimit = (\d+) \* time\.Second$/m.exec(go)?.[1]) * 1000;
  assert.ok(limit > STOP_TIMEOUT_MS && limit < MAKE_STOP_TIMEOUT_MS, `bunki-core may take ${limit} ms, the app waits ${MAKE_STOP_TIMEOUT_MS} ms`);
});

test("a bunki-core waiting for niwa outlives the stop limit, its line late, split across writes and repeated", async (t) => {
  const [head, tail] = [CLEANING_LINE.slice(0, 12), CLEANING_LINE.slice(12)];
  const binary = stopStandIn(t, `sleep 1\nprintf '%s' '${head}'\nsleep 0.3\necho '${tail}'\necho '${CLEANING_LINE}'\nsleep 3\nexit 0`);
  const core = await startCore({ binary, env, dataDir });
  const kinds = [];
  const started = Date.now();
  await core.stop((report) => kinds.push(report.kind));
  const took = Date.now() - started;
  assert.ok(took > STOP_TIMEOUT_MS + 500, `bunki-core was gone after ${took} ms, before it had finished`);
  assert.ok(took < MAKE_STOP_TIMEOUT_MS - 5_000, `the stop took ${took} ms, long after bunki-core exited`);
  assert.deepEqual(kinds, ["cleaning"]);
});

test("the stop ends as soon as bunki-core does, not at the clean-up's limit", async (t) => {
  const core = await startCore({ binary: stopStandIn(t, `echo '${CLEANING_LINE}'\nsleep 1`), env, dataDir });
  const started = Date.now();
  await core.stop();
  const took = Date.now() - started;
  t.diagnostic(`the stop took ${took} ms for a clean-up of 1000 ms`);
  assert.ok(took >= 950 && took < 3_000, `the stop took ${took} ms for a clean-up of 1000 ms`);
});

// The timers that keep Node running at this moment, the test's own included.
const timers = () => process.getActiveResourcesInfo().filter((kind) => kind === "Timeout").length;

const assertNoTimer = () => assert.equal(timers(), 0, "stop() leaves no timer running once bunki-core has exited, but one still runs");

test("a stop that bunki-core ends by exiting clears its limit", async (t) => {
  // An earlier test's timer would be counted here too.
  assert.ok(await waitFor(() => timers() === 0, 5_000), "a timer from before this test still runs");

  const plain = await startCore({ binary: stopStandIn(t, "exit 0"), env, dataDir });
  await plain.stop();
  assertNoTimer();

  const cleaning = await startCore({ binary: stopStandIn(t, `echo '${CLEANING_LINE}'\nsleep 0.3`), env, dataDir });
  let atLine;
  await cleaning.stop(() => {
    atLine = timers();
  });
  assert.equal(atLine, 0, "the first limit still ran once the clean-up's took its place");
  assertNoTimer();
});

test("a second stop, before the cleaning line or after it, ends with the first and clears its own limit", async (t) => {
  assert.ok(await waitFor(() => timers() === 0, 5_000), "a timer from before this test still runs");
  const core = await startCore({ binary: stopStandIn(t, `sleep 0.3\necho '${CLEANING_LINE}'\nsleep 0.3`), env, dataDir });
  const kinds = [];
  let afterLine;
  const first = core.stop((report) => {
    kinds.push(report.kind);
    afterLine = core.stop();
  });
  await Promise.all([first, core.stop((report) => kinds.push(report.kind))]);
  await afterLine;
  assert.deepEqual(kinds, ["cleaning", "cleaning"], "a stop wasn't told that niwa is cleaning up");
  assertNoTimer();
  await core.stop();
  assertNoTimer();
});

test("a bunki-core still waiting for niwa at the clean-up's limit is killed, and no sooner", async (t) => {
  const pidFile = join(mkdtempSync(join(tmpdir(), "bunki-core-test-")), "pid");
  t.after(() => rmSync(join(pidFile, ".."), { recursive: true, force: true }));
  // exec keeps the shell's pid, so the pid written is the one that sleeps.
  const binary = stopStandIn(t, `echo $$ > '${pidFile}'\necho '${CLEANING_LINE}'\nexec sleep 60`);
  const core = await startCore({ binary, env, dataDir });
  let ended = false;
  // From the line on, the test turns the clock, so it needn't wait it out.
  await new Promise((resolve) => {
    const onCleaning = () => {
      t.mock.timers.enable({ apis: ["setTimeout"] });
      resolve();
    };
    void core.stop(onCleaning).then(() => {
      ended = true;
    });
  });
  t.mock.timers.tick(MAKE_STOP_TIMEOUT_MS - 1);
  // Time enough, on the real clock, for a kill to have ended the stop.
  for (const from = Date.now(); Date.now() - from < 1_000; ) {
    await new Promise((resolve) => setImmediate(resolve));
  }
  assert.ok(!ended, "bunki-core was killed before the clean-up's limit");
  t.mock.timers.tick(1);
  t.mock.timers.reset();
  assert.ok(await waitFor(() => ended, 3_000), "bunki-core outlived the clean-up's limit");
  assert.ok(!alive(Number(readFileSync(pidFile, "utf8").trim())), "the stop ended at the clean-up's limit with bunki-core still running");
});

// A stand-in that does what the real bunki-core does with --setup-on-stdin:
// it reads one line from its standard input before printing its address.
// It records its arguments and that line, then appends every later line to
// a file of its own, and exits when its input closes.
function setupStandIn(t) {
  const dir = mkdtempSync(join(tmpdir(), "bunki-core-test-"));
  t.after(() => rmSync(dir, { recursive: true, force: true }));
  const files = { args: join(dir, "args"), first: join(dir, "first"), later: join(dir, "later") };
  const binary = join(dir, "bunki-core");
  writeFileSync(
    binary,
    `#!/bin/sh
printf '%s\\n' "$@" > '${files.args}'
IFS= read -r line
printf '%s\\n' "$line" > '${files.first}'
echo 'http://127.0.0.1:7471/'
while IFS= read -r line; do
  printf '%s\\n' "$line" >> '${files.later}'
done
`,
  );
  chmodSync(binary, 0o755);
  return { binary, files };
}

const read = (path) => {
  try {
    return readFileSync(path, "utf8");
  } catch {
    return "";
  }
};

test("bunki-core is started with --setup-on-stdin and gets the first setup line on its standard input before it prints its address", async (t) => {
  const { binary, files } = setupStandIn(t);
  const setupLine = '{"schema":"bunki-setup/1","items":[{"id":"claude-sign-in","state":"failing","sentence":"It isn\'t signed in.","fix":["claude auth login"]}]}';
  // The stand-in prints its address only once it has read a line, so a
  // start that waited for the address before writing would time out here.
  const core = await startCore({ binary, env, dataDir, setupLine, startTimeoutMs: 5000 });
  t.after(() => core.stop());
  assert.equal(core.url, "http://127.0.0.1:7471/");
  const args = read(files.args).trim().split("\n");
  assert.deepEqual(args, ["--port", "7471", "--data-dir", dataDir, "--exit-with-stdin", "--setup-on-stdin"]);
  assert.equal(read(files.first), `${setupLine}\n`, "the first line didn't arrive whole, with one line break");
  assert.equal(read(files.later), "", "more than the first line was written at the start");
});

test("sendSetup delivers a later setup line, one line each", async (t) => {
  const { binary, files } = setupStandIn(t);
  const core = await startCore({ binary, env, dataDir, setupLine: '{"schema":"bunki-setup/1","items":[]}', startTimeoutMs: 5000 });
  t.after(() => core.stop());
  const second = '{"schema":"bunki-setup/1","items":[{"id":"claude-sign-in","state":"unknown","sentence":"s","fix":[]}]}';
  const third = '{"schema":"bunki-setup/1","items":[]}';
  core.sendSetup(second);
  core.sendSetup(third);
  // A line with a break in it would arrive as two documents, so it's dropped.
  core.sendSetup("{}\n{}");
  assert.ok(await waitFor(() => read(files.later) === `${second}\n${third}\n`, 3000), `bunki-core got ${JSON.stringify(read(files.later))}`);
  assert.equal(read(files.first), '{"schema":"bunki-setup/1","items":[]}\n');
  await core.stop();
  assert.equal(read(files.later), `${second}\n${third}\n`);
});

test("sendSetup after bunki-core has exited, or after a stop, doesn't throw", async (t) => {
  // This one prints its address and exits at once, without reading a thing.
  const gone = standIn(t, 'echo "http://127.0.0.1:7471/"\nexit 0');
  const core = await startCore({ binary: gone, env, dataDir, setupLine: "{}" });
  await new Promise((resolve) => core.onExit(resolve));
  assert.doesNotThrow(() => core.sendSetup('{"schema":"bunki-setup/1","items":[]}'));

  // One that has exited but whose exit the app hasn't seen yet: the write
  // goes to a closed pipe, and the error it raises later mustn't escape.
  const quick = await startCore({ binary: gone, env, dataDir, setupLine: "{}" });
  assert.doesNotThrow(() => quick.sendSetup('{"schema":"bunki-setup/1","items":[]}'));
  await new Promise((resolve) => setTimeout(resolve, 300));
  assert.doesNotThrow(() => quick.sendSetup('{"schema":"bunki-setup/1","items":[]}'));

  const { binary } = setupStandIn(t);
  const stopped = await startCore({ binary, env, dataDir, setupLine: "{}", startTimeoutMs: 5000 });
  await stopped.stop();
  assert.doesNotThrow(() => stopped.sendSetup('{"schema":"bunki-setup/1","items":[]}'));
});
