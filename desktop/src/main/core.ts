// Starting and stopping bunki-core. The app owns its lifetime: bunki-core
// runs with --exit-with-stdin and a pipe on its standard input that the app
// never writes to, so when the app quits, or is killed, the pipe closes and
// bunki-core stops with whatever niwa run it had in flight.
import { spawn, type ChildProcessWithoutNullStreams } from "node:child_process";
import { createInterface } from "node:readline";

/** The port bunki-core listens on in the app. */
export const CORE_PORT = 7471;

/** How long bunki-core has to print its address. */
export const START_TIMEOUT_MS = 5000;

/** How long a stop waits for bunki-core to exit before killing it. */
export const STOP_TIMEOUT_MS = 3000;

export interface RunningCore {
  /** The address bunki-core printed, exactly as printed. */
  url: string;
  /** Closes bunki-core's standard input and waits for it to exit, killing it after STOP_TIMEOUT_MS. */
  stop(): Promise<void>;
}

/** Why bunki-core didn't start: its exit status when it exited, and the last line it wrote to its error output. */
export class CoreStartError extends Error {
  constructor(
    message: string,
    readonly exitCode: number | null,
    readonly lastErrorLine: string,
  ) {
    super(message);
    this.name = "CoreStartError";
  }
}

export interface StartOptions {
  binary: string;
  env: NodeJS.ProcessEnv;
  port?: number;
  startTimeoutMs?: number;
}

/**
 * Starts bunki-core and resolves once it has printed its address. It rejects
 * with a CoreStartError when bunki-core can't be started, exits first, or
 * prints nothing within the start limit (then it's killed).
 */
export function startCore(opts: StartOptions): Promise<RunningCore> {
  const port = opts.port ?? CORE_PORT;
  const child: ChildProcessWithoutNullStreams = spawn(
    opts.binary,
    ["--port", String(port), "--exit-with-stdin"],
    { env: opts.env, stdio: ["pipe", "pipe", "pipe"] },
  );
  let lastErrorLine = "";
  createInterface({ input: child.stderr }).on("line", (line) => {
    if (line.trim() !== "") {
      lastErrorLine = line;
    }
  });
  const exited = new Promise<void>((resolve) => {
    child.once("exit", () => resolve());
    child.once("error", () => resolve());
  });
  // A write never happens, but an EPIPE on the pipe must not crash the app.
  child.stdin.on("error", () => {});

  const stop = async (): Promise<void> => {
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

  return new Promise<RunningCore>((resolve, reject) => {
    let settled = false;
    const fail = (message: string, code: number | null) => {
      if (settled) {
        return;
      }
      settled = true;
      clearTimeout(timer);
      // Let the error output's last line arrive before reporting it.
      setImmediate(() => reject(new CoreStartError(message, code, lastErrorLine)));
    };
    const timer = setTimeout(() => {
      fail(`bunki-core didn't print its address within ${opts.startTimeoutMs ?? START_TIMEOUT_MS} ms`, null);
      child.kill("SIGKILL");
    }, opts.startTimeoutMs ?? START_TIMEOUT_MS);

    child.once("error", (err) => fail(`bunki-core couldn't be started: ${err.message}`, null));
    child.once("exit", (code, signal) =>
      fail(`bunki-core exited before printing its address (${signal ?? `status ${code}`})`, code),
    );
    const lines = createInterface({ input: child.stdout });
    lines.once("line", (line) => {
      if (settled) {
        return;
      }
      if (!/^http:\/\/127\.0\.0\.1:\d+\/\S*$/.test(line)) {
        fail(`bunki-core printed ${JSON.stringify(line)} instead of its address`, null);
        child.kill("SIGKILL");
        return;
      }
      settled = true;
      clearTimeout(timer);
      resolve({ url: line, stop });
    });
  });
}
