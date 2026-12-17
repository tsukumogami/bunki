// Unit tests for starting bunki-core, run under plain Node with `npm test`
// against stand-in bunki-core scripts. Linux and macOS only.
import { test } from "node:test";
import assert from "node:assert/strict";
import { chmodSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { createServer } from "node:net";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { CoreStartError, START_TIMEOUT_MS, STOP_TIMEOUT_MS, isBusyPort, startCore } from "../src/main/core.ts";

// The PRD gives a quit 5 seconds to end every bunki process. The app waits
// STOP_TIMEOUT_MS for bunki-core before killing it, and then needs time of
// its own to exit; this much of the 5 seconds is kept for that. The margin
// is a budget, not a measurement: this only checks the numbers add up, and
// the installed-app test times real quits.
const QUIT_LIMIT_MS = 5000;
const APP_EXIT_MARGIN_MS = 1500;

test("the stop limit leaves the app time to quit within 5 seconds", () => {
  assert.ok(
    STOP_TIMEOUT_MS + APP_EXIT_MARGIN_MS <= QUIT_LIMIT_MS,
    `by its own limits the app's quit can't finish within 5 s every time: it waits ${STOP_TIMEOUT_MS} ms for bunki-core and keeps ${APP_EXIT_MARGIN_MS} ms to exit, over ${QUIT_LIMIT_MS} ms`,
  );
});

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
