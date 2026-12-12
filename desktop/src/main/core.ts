// Starting and stopping bunki-core. The app owns its lifetime: bunki-core
// runs with --exit-with-stdin and a pipe on its standard input that the app
// never writes to, so when the app quits, or is killed, the pipe closes and
// bunki-core stops with whatever niwa run it had in flight.
//
// This module imports nothing from electron and uses only erasable
// TypeScript syntax, so `npm test` runs it under plain Node against
// stand-in bunki-core scripts.
import { spawn, type ChildProcessWithoutNullStreams } from "node:child_process";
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
 * (ShutdownLimit in core/cmd/bunki-core/main.go): its HTTP server drains
 * while a task start or a send still waiting on niwa gets 2 seconds
 * (RunGrace in core/internal/api/runs.go), after which bunki-core kills that
 * niwa run's process group and waits up to half a second for it to end
 * (niwarun.KillWait). This is longer than that, with half a second for the
 * process to exit, and leaves the app 1.5 seconds of the 5 a quit has to
 * end every bunki process. Change it with RunGrace, ShutdownLimit in
 * core/cmd/bunki-core/main.go and its copy, stopTimeout, in
 * core/cmd/bunki-core/e2e_test.go.
 */
export const STOP_TIMEOUT_MS = 3500;

/** How long to wait, once bunki-core has exited, for the rest of its error output. */
const STDERR_DRAIN_MS = 500;

export interface RunningCore {
  /** The address bunki-core printed, exactly as printed. */
  url: string;
  /** Closes bunki-core's standard input and waits for it to exit, killing it after STOP_TIMEOUT_MS. */
  stop(): Promise<void>;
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
 * Starts bunki-core and resolves once it has printed its address. It rejects
 * with a CoreStartError when bunki-core can't be started, exits first, or
 * prints nothing within the start limit (then it's killed).
 */
export function startCore(opts: StartOptions): Promise<RunningCore> {
  const port = opts.port ?? CORE_PORT;
  const startTimeoutMs = opts.startTimeoutMs ?? START_TIMEOUT_MS;
  const args = ["--port", String(port), "--data-dir", opts.dataDir, "--exit-with-stdin"];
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
  // A write never happens, but an EPIPE on the pipe must not crash the app.
  child.stdin.on("error", () => {});

  let stopRequested = false;
  const exitListeners: Array<(report: CoreStoppedReport) => void> = [];

  const stop = async (): Promise<void> => {
    stopRequested = true;
    if (child.exitCode !== null || child.signalCode !== null) {
      return;
    }
    child.stdin.end();
    const timer = new Promise<"timeout">((resolve) => setTimeout(() => resolve("timeout"), STOP_TIMEOUT_MS));
    if ((await Promise.race([exited, timer])) === "timeout") {
      child.kill("SIGKILL");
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
        }
        reject(new CoreStartError(message, r));
      });
    };
    const timer = setTimeout(() => {
      fail(`bunki-core didn't print its address within ${startTimeoutMs} ms`, "start-timeout", null, "SIGKILL");
      child.kill("SIGKILL");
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

    const lines = createInterface({ input: child.stdout });
    lines.once("line", (line) => {
      if (settled) {
        return;
      }
      if (!/^http:\/\/127\.0\.0\.1:\d+\/\S*$/.test(line)) {
        fail(`bunki-core printed ${JSON.stringify(line)} instead of its address`, "start-failed", null, null);
        child.kill("SIGKILL");
        return;
      }
      settled = true;
      clearTimeout(timer);
      resolve({
        url: line,
        stop,
        onExit: (listener) => {
          exitListeners.push(listener);
        },
      });
    });
  });
}
