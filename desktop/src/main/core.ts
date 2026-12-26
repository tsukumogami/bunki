// Starting and stopping bunki-core. The app owns its lifetime: bunki-core
// runs with --exit-with-stdin and a pipe on its standard input, so when the
// app quits, or is killed, the pipe closes and bunki-core stops with
// whatever niwa run it had in flight. A bunki-core the app has to kill
// instead runs none of its own shutdown, so the kill (killCore) ends the
// process group of each run it started first.
//
// The same pipe carries the setup lines (--setup-on-stdin): what the app
// found out about the machine's setup, one JSON document per line
// (toSetupLine in shared/toolcheck.ts). The first is written as bunki-core
// starts, because bunki-core waits up to five seconds for it before it
// prints its address; later ones go through sendSetup. Nothing else is ever
// written there.
//
// This module imports nothing from electron and uses only erasable
// TypeScript syntax, so `npm test` runs it under plain Node against
// stand-in bunki-core scripts.
import { execFile, spawn, type ChildProcessWithoutNullStreams } from "node:child_process";
import { createInterface } from "node:readline";
import type { CoreStopKind, CoreStoppedReport } from "../shared/corestopped.ts";

/** The port bunki-core listens on in the app. */
export const CORE_PORT = 7471;

/**
 * How long bunki-core has to print its address. Before printing it makes up
 * to two niwa calls one after the other: the version probe, for up to
 * niwarun.ProbeTimeout (10 s), and, when held messages are left over,
 * `niwa workspace list`, for up to niwarun.WorkspacesTimeout (10 s). Both are
 * in core/internal/niwarun/niwarun.go, so this has to be longer than their
 * sum.
 */
export const START_TIMEOUT_MS = 25000;

/**
 * How long a stop waits for bunki-core to exit before killing it. Once its
 * standard input closes, bunki-core takes at most 3 seconds to stop
 * (ShutdownLimit in core/internal/api/runs.go): its HTTP server drains
 * while a task start or a send still waiting on niwa gets 2 seconds
 * (RunGrace in core/internal/api/runs.go), after which bunki-core kills that
 * niwa run's process group and waits up to half a second for it to end
 * (niwarun.KillWait). This is longer than that, with half a second for the
 * process to exit. A kill that follows spends up to GROUP_READ_TIMEOUT_MS
 * reading bunki-core's process groups, which leaves the app 1.25 seconds of
 * the 5 a quit has to end every bunki process. Change
 * it with RunGrace, ShutdownLimit and its copy, stopTimeout, in
 * core/cmd/bunki-core/e2e_test.go.
 */
export const STOP_TIMEOUT_MS = 3500;

/**
 * What bunki-core prints when it's told to stop, or its server fails, while
 * niwa makes a workspace or retries a clone (CleaningLine in core/internal/api/runs.go).
 */
export const CLEANING_LINE = "bunki-core: waiting for niwa to clean up";

/**
 * How long a stop waits for bunki-core, from CLEANING_LINE on, or from the stop
 * when the line came first, before killing it: longer than the 12 seconds
 * bunki-core then takes at most (MakeShutdownLimit in
 * core/internal/api/runs.go). Without that line a stop keeps STOP_TIMEOUT_MS.
 */
export const MAKE_STOP_TIMEOUT_MS = 12500;

/**
 * How long a kill of bunki-core may spend listing the process groups it
 * started. ps answers in a few milliseconds; one that hasn't answered by
 * then is killed, and bunki-core is killed alone.
 */
export const GROUP_READ_TIMEOUT_MS = 250;

/** How long to wait, once bunki-core has exited, for the rest of its error output. */
const STDERR_DRAIN_MS = 500;

export interface RunningCore {
  /** The address bunki-core printed, exactly as printed. */
  url: string;
  /**
   * Closes bunki-core's standard input and waits for it to exit, killing it,
   * with the process groups it started, after STOP_TIMEOUT_MS. When it says
   * niwa is cleaning up (CLEANING_LINE), that's MAKE_STOP_TIMEOUT_MS instead,
   * and onCleaning is called with a report for the stopped-core page.
   */
  stop(onCleaning?: (report: CoreStoppedReport) => void): Promise<void>;
  /**
   * Writes one more setup line on bunki-core's standard input, adding the
   * line break. It never throws: a line for a bunki-core that has exited, or
   * whose input is closed, is dropped, as is one with a line break in it.
   *
   * The first line, from the check that let bunki-core start (the launch's,
   * or the tool-check page's "Check again"), goes through this same
   * function; later ones come from the band's "Check again" (main.ts).
   */
  sendSetup(line: string): void;
  /**
   * Calls listener once if bunki-core exits without stop() having asked it
   * to: it crashed, or something killed it. The report's kind is "exited".
   */
  onExit(listener: (report: CoreStoppedReport) => void): void;
}

/** Why bunki-core didn't start. report is what the stopped-core page shows. */
export class CoreStartError extends Error {
  readonly report: CoreStoppedReport;

  constructor(message: string, report: CoreStoppedReport) {
    super(message);
    this.name = "CoreStartError";
    this.report = report;
  }
}

export interface StartOptions {
  binary: string;
  env: NodeJS.ProcessEnv;
  /**
   * The directory bunki-core keeps its own files in (its required
   * --data-dir). bunki-core creates it owner-only when it's missing, but not
   * its parent.
   */
  dataDir: string;
  port?: number;
  startTimeoutMs?: number;
  /**
   * The first setup line, without a line break, written on bunki-core's
   * standard input as it starts. The app always gives one. bunki-core waits
   * up to five seconds for it before printing its address, so starting it
   * without one costs that wait.
   */
  setupLine?: string;
}

/**
 * Whether bunki-core's exit means the port was taken: it exits with status 1
 * after writing `bunki-core: can't listen on 127.0.0.1 port <port>: ...`
 * naming an address already in use.
 */
export function isBusyPort(exitCode: number | null, lastErrorLine: string, port: number): boolean {
  return (
    exitCode === 1 &&
    lastErrorLine.startsWith(`bunki-core: can't listen on 127.0.0.1 port ${port}: `) &&
    /address already in use/i.test(lastErrorLine)
  );
}

/**
 * How bunki-core's last error line ends when an earlier bunki-core on the same
 * data directory is still waiting for niwa to clean up (ErrCleaning in
 * core/internal/appdata/appdata.go).
 */
export const FINISHING_ERROR =
  "an earlier bunki-core is still waiting for niwa to clean up; start bunki-core again in a few seconds";

/** Whether bunki-core's exit means an earlier one is still finishing a clean-up. */
export function isFinishing(exitCode: number | null, lastErrorLine: string): boolean {
  return exitCode === 1 && lastErrorLine.startsWith("bunki-core: ") && lastErrorLine.endsWith(`: ${FINISHING_ERROR}`);
}

/**
 * The process groups led by a child of parent, read from `ps -A -o
 * pid=,ppid=,pgid=` output: each line whose parent is parent and whose
 * process id is its group id. bunki-core starts every niwa and koto run in a
 * group of its own, so these are its runs; a child left in bunki-core's own
 * group, or a group a run started apart from itself, isn't one.
 */
export function childGroups(psOutput: string, parent: number): number[] {
  const groups: number[] = [];
  for (const line of psOutput.split("\n")) {
    const fields = line.trim().split(/\s+/);
    if (fields.length !== 3 || !fields.every((f) => /^[0-9]+$/.test(f))) {
      continue;
    }
    const [pid, ppid, pgid] = fields.map(Number);
    if (ppid === parent && pid === pgid && pid > 1) {
      groups.push(pgid);
    }
  }
  return groups;
}

/** Runs ps for childGroups, resolving to no groups when it fails or runs out of time. */
function readChildGroups(parent: number): Promise<number[]> {
  return new Promise((resolve) => {
    execFile(
      "/bin/ps",
      ["-A", "-o", "pid=,ppid=,pgid="],
      { env: { PATH: "/usr/bin:/bin", LC_ALL: "C" }, timeout: GROUP_READ_TIMEOUT_MS, killSignal: "SIGKILL", maxBuffer: 4 << 20 },
      (err, stdout) => resolve(err ? [] : childGroups(stdout, parent)),
    );
  });
}

/**
 * Kills bunki-core and the process group of each run it started. bunki-core
 * is stopped first, so it can neither start a run nor reap one while its
 * groups are read and killed, and no process id read can be reused before
 * its group is killed. Resolves once every signal is sent.
 */
export async function killCore(child: ChildProcessWithoutNullStreams): Promise<void> {
  const pid = child.pid;
  if (pid !== undefined && child.exitCode === null && child.signalCode === null) {
    try {
      process.kill(pid, "SIGSTOP");
      for (const group of await readChildGroups(pid)) {
        try {
          process.kill(-group, "SIGKILL");
        } catch {
          // The group ended on its own.
        }
      }
    } catch {
      // bunki-core has already exited.
    }
  }
  child.kill("SIGKILL");
}

/**
 * Starts bunki-core and resolves once it has printed its address. It rejects
 * with a CoreStartError when bunki-core can't be started, exits first, or
 * prints nothing within the start limit (then it's killed).
 */
export function startCore(opts: StartOptions): Promise<RunningCore> {
  const port = opts.port ?? CORE_PORT;
  const startTimeoutMs = opts.startTimeoutMs ?? START_TIMEOUT_MS;
  const args = ["--port", String(port), "--data-dir", opts.dataDir, "--exit-with-stdin", "--setup-on-stdin"];
  const child: ChildProcessWithoutNullStreams = spawn(opts.binary, args, {
    env: opts.env,
    stdio: ["pipe", "pipe", "pipe"],
  });

  let lastErrorLine = "";
  const errLines = createInterface({ input: child.stderr });
  errLines.on("line", (line) => {
    if (line.trim() !== "") {
      lastErrorLine = line;
    }
  });
  const stderrClosed = new Promise<void>((resolve) => errLines.once("close", () => resolve()));
  /** Resolves once the error output has ended, or after a short wait when something still holds it open. */
  const drained = () =>
    Promise.race([stderrClosed, new Promise<void>((resolve) => setTimeout(resolve, STDERR_DRAIN_MS))]);

  const exited = new Promise<void>((resolve) => {
    child.once("exit", () => resolve());
    child.once("error", () => resolve());
  });
  // A setup line written to a bunki-core that has gone fails with EPIPE,
  // which must not crash the app.
  child.stdin.on("error", () => {});

  // One line, one line break. A line holding a break of its own would reach
  // bunki-core as two documents, so it's dropped; toSetupLine makes none.
  const sendSetup = (line: string): void => {
    if (line.includes("\n") || child.exitCode !== null || child.signalCode !== null || !child.stdin.writable) {
      return;
    }
    try {
      child.stdin.write(`${line}\n`);
    } catch {
      // The pipe closed between the check and the write.
    }
  };
  // Written now, not once the address arrives: bunki-core reads this line
  // before it prints its address. Node holds the bytes until the pipe takes
  // them, and START_TIMEOUT_MS needs no room for bunki-core's five-second
  // wait, which only a line that never comes would use up.
  if (opts.setupLine !== undefined) {
    sendSetup(opts.setupLine);
  }

  const lines = createInterface({ input: child.stdout });
  const cleaning = new Promise<"cleaning">((resolve) => {
    lines.on("line", (line) => {
      if (line === CLEANING_LINE) {
        resolve("cleaning");
      }
    });
  });

  let stopRequested = false;
  const exitListeners: Array<(report: CoreStoppedReport) => void> = [];

  const stop = async (onCleaning?: (report: CoreStoppedReport) => void): Promise<void> => {
    stopRequested = true;
    if (child.exitCode !== null || child.signalCode !== null) {
      return;
    }
    child.stdin.end();
    // Each limit's timer is cleared once the wait is over, whatever ended it:
    // one left running keeps Node alive until it fires.
    const within = async <T>(ms: number, ...ends: Array<Promise<T>>): Promise<T | "timeout"> => {
      let timer: ReturnType<typeof setTimeout> | undefined;
      const limit = new Promise<"timeout">((resolve) => {
        timer = setTimeout(() => resolve("timeout"), ms);
      });
      try {
        return await Promise.race([...ends, limit]);
      } finally {
        clearTimeout(timer);
      }
    };
    let ended = await within<void | "cleaning">(STOP_TIMEOUT_MS, exited, cleaning);
    if (ended === "cleaning") {
      onCleaning?.(report("cleaning", null, null));
      ended = await within(MAKE_STOP_TIMEOUT_MS, exited);
    }
    if (ended === "timeout") {
      await killCore(child);
      await exited;
    }
  };

  const report = (kind: CoreStopKind, exitCode: number | null, signal: string | null): CoreStoppedReport => ({
    kind,
    port,
    startTimeoutMs,
    exitCode,
    signal,
    lastErrorLine,
  });

  return new Promise<RunningCore>((resolve, reject) => {
    let settled = false;
    const fail = (message: string, kind: CoreStopKind, code: number | null, signal: string | null) => {
      if (settled) {
        return;
      }
      settled = true;
      clearTimeout(timer);
      // Let the error output's last line arrive before reporting it.
      void drained().then(() => {
        const r = report(kind, code, signal);
        if (kind === "start-failed" && isBusyPort(code, lastErrorLine, port)) {
          r.kind = "busy-port";
        } else if (kind === "start-failed" && isFinishing(code, lastErrorLine)) {
          r.kind = "finishing";
        }
        reject(new CoreStartError(message, r));
      });
    };
    const timer = setTimeout(() => {
      fail(`bunki-core didn't print its address within ${startTimeoutMs} ms`, "start-timeout", null, "SIGKILL");
      void killCore(child);
    }, startTimeoutMs);

    child.once("error", (err) => fail(`bunki-core couldn't be started: ${err.message}`, "start-failed", null, null));
    child.once("exit", (code, signal) => {
      if (!settled) {
        fail(`bunki-core exited before printing its address (${signal ?? `status ${code}`})`, "start-failed", code, signal);
        return;
      }
      if (stopRequested) {
        return;
      }
      void drained().then(() => {
        const r = report("exited", code, signal);
        for (const listener of exitListeners) {
          listener(r);
        }
      });
    });

    lines.once("line", (line) => {
      if (settled) {
        return;
      }
      if (!/^http:\/\/127\.0\.0\.1:\d+\/\S*$/.test(line)) {
        fail(`bunki-core printed ${JSON.stringify(line)} instead of its address`, "start-failed", null, null);
        void killCore(child);
        return;
      }
      settled = true;
      clearTimeout(timer);
      resolve({
        url: line,
        stop,
        sendSetup,
        onExit: (listener) => {
          exitListeners.push(listener);
        },
      });
    });
  });
}
