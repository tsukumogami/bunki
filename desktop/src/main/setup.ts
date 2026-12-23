// The setup check: the toolkit check (toolkit.ts) and, when Claude Code is
// there, whether it's signed in. The app learns that by running `claude auth
// status` and reading its exit status and nothing else. The command's
// output can name the account, so it's never piped: its three streams go
// nowhere, and no part of it can reach a log, a page or bunki-core.
//
// This module imports nothing from electron and uses only erasable
// TypeScript syntax, so `npm test` runs it under plain Node against
// stand-in claude scripts.
import { spawn } from "node:child_process";
import type { SignIn, ToolCheckReport } from "../shared/toolcheck.ts";
import { findToolkit, type Toolkit } from "./toolkit.ts";

/** How long a check waits for `claude auth status` to exit. */
export const SIGN_IN_TIMEOUT_MS = 5000;

/**
 * How long a `claude auth status` that outlived its check may keep running
 * before its process group is killed.
 */
export const SIGN_IN_KILL_AFTER_MS = 60_000;

/** What a sign-in check reports; "not-checked" is checkSetup's, for when it runs none. */
export type SignInResult = Exclude<SignIn, "not-checked">;

export interface SignInOptions {
  /** How long to wait for the command, in milliseconds. SIGN_IN_TIMEOUT_MS when absent. */
  timeoutMs?: number;
  /** How long the command may run before it's killed, in milliseconds. SIGN_IN_KILL_AFTER_MS when absent. */
  killAfterMs?: number;
}

/**
 * The environment `claude auth status` gets: what a session gets and nothing
 * else, so the answer is about the sign-in a session will use. A token in
 * the app's environment (an API key, say) could make the command report a
 * sign-in no session will have, since sessions never see it.
 *
 * The names mirror Env in core/internal/niwarun/niwarun.go, which builds the
 * environment of every niwa run and so of the sessions niwa starts: PATH,
 * HOME, LANG, every LC_ variable, every XDG_ variable and CLAUDE_CONFIG_DIR.
 * Change the two together. (bunki-core replaces PATH with its own search
 * path, built from the one the toolkit gives it; here the toolkit's PATH is
 * passed as it is.)
 */
export function sessionEnv(env: Record<string, string | undefined>): Record<string, string> {
  const kept: Record<string, string> = {};
  for (const [name, value] of Object.entries(env)) {
    if (value === undefined) {
      continue;
    }
    if (
      name === "PATH" ||
      name === "HOME" ||
      name === "LANG" ||
      name === "CLAUDE_CONFIG_DIR" ||
      name.startsWith("LC_") ||
      name.startsWith("XDG_")
    ) {
      kept[name] = value;
    }
  }
  return kept;
}

// The `claude auth status` commands still running, by the program and
// environment each was started with. A check that gives up waiting leaves
// its command here to finish, and the next check for the same program and
// environment waits on it instead of starting a second beside it. An entry
// leaves when its command exits.
//
// "Check again" is what makes that next check. Waiting on the same process
// bounds the commands a hung `claude` can pile up to one.
const running = new Map<string, Promise<SignInResult>>();

/** Starts `claude auth status` and resolves with what its exit says. */
function runAuthStatus(key: string, claudePath: string, env: Record<string, string>, killAfterMs: number): Promise<SignInResult> {
  const result = new Promise<SignInResult>((resolve) => {
    let child;
    try {
      // No shell and fixed arguments. detached puts it in a process group of
      // its own, so the kill below reaches whatever it started too. Nothing
      // is piped: see the note at the top of this file.
      child = spawn(claudePath, ["auth", "status"], { env, detached: true, stdio: "ignore" });
    } catch {
      resolve("unknown");
      return;
    }
    const pid = child.pid;
    // Not at the check's own limit: a command that is only slow (a keychain
    // prompt, a cold start) is left to finish. Only one still there after
    // killAfterMs is ended, with its group. The timer is unref'ed so it
    // never keeps the app, or a test, from exiting.
    const killTimer = setTimeout(() => {
      if (pid !== undefined) {
        try {
          process.kill(-pid, "SIGKILL");
        } catch {
          // The group ended on its own.
        }
      }
    }, killAfterMs);
    killTimer.unref();
    const done = (r: SignInResult): void => {
      // Cleared as soon as the command is known to have ended, so the kill
      // can never reach a process id that has since been reused.
      clearTimeout(killTimer);
      resolve(r);
    };
    child.once("error", () => done("unknown"));
    child.once("exit", (code) => {
      // Status 0 is signed in and 1 is signed out. Any other status, and a
      // command ended by a signal (code is null then), says nothing.
      done(code === 0 ? "ok" : code === 1 ? "missing" : "unknown");
    });
  });
  running.set(key, result);
  void result.then(() => {
    if (running.get(key) === result) {
      running.delete(key);
    }
  });
  return result;
}

/**
 * Whether Claude Code is signed in, by the exit status of `<claudePath> auth
 * status`: "ok" for 0, "missing" for 1, and "unknown" for any other status,
 * a command ended by a signal, one that couldn't be started, and one still
 * running after the limit. The slow one isn't killed at the limit: the check
 * stops waiting and leaves it to finish (see runAuthStatus), and a later
 * check that finds it still running waits on it.
 *
 * env is the environment the toolkit built; the command gets only
 * sessionEnv(env), never the app's own environment.
 */
export function checkSignIn(
  env: Record<string, string | undefined>,
  claudePath: string,
  opts: SignInOptions = {},
): Promise<SignInResult> {
  const timeoutMs = opts.timeoutMs ?? SIGN_IN_TIMEOUT_MS;
  const killAfterMs = opts.killAfterMs ?? SIGN_IN_KILL_AFTER_MS;
  const kept = sessionEnv(env);
  const key = JSON.stringify([claudePath, Object.entries(kept).sort(([a], [b]) => (a < b ? -1 : a > b ? 1 : 0))]);
  const result = running.get(key) ?? runAuthStatus(key, claudePath, kept, killAfterMs);
  return new Promise<SignInResult>((resolve) => {
    const timer = setTimeout(() => resolve("unknown"), timeoutMs);
    void result.then((r) => {
      clearTimeout(timer);
      resolve(r);
    });
  });
}

/**
 * What the tool-check page gets, and what the setup line is built from: the
 * toolkit's results and the sign-in result, without the environment, which
 * can hold tokens and never leaves the main process.
 */
function toReport(toolkit: Toolkit, signIn: SignIn): ToolCheckReport {
  return {
    shellRead: toolkit.shellRead,
    shell: toolkit.shell,
    shellTimeoutMs: toolkit.shellTimeoutMs,
    tools: toolkit.tools,
    plugin: toolkit.plugin,
    signIn,
  };
}

export interface SetupCheck {
  /** The toolkit, with the environment bunki-core gets. It stays in the main process. */
  toolkit: Toolkit;
  /** The same results without the environment, and the sign-in result. */
  report: ToolCheckReport;
}

export interface SetupOptions {
  signIn?: SignInOptions;
  /** For tests: stands in for findToolkit, so a test never looks at the machine's own tools. */
  findToolkit?: (launchEnv: NodeJS.ProcessEnv) => Promise<Toolkit>;
}

/**
 * Runs the toolkit check and then, only when Claude Code was found at or
 * above its minimum, the sign-in check, with the toolkit's environment and
 * the claude it found. With any other Claude Code result no command is run
 * and the report's signIn is "not-checked": a claude that is missing or too
 * old has no `auth status` worth asking.
 */
export async function checkSetup(launchEnv: NodeJS.ProcessEnv, opts: SetupOptions = {}): Promise<SetupCheck> {
  const toolkit = await (opts.findToolkit ?? findToolkit)(launchEnv);
  const claude = toolkit.tools.find((t) => t.name === "claude");
  let signIn: SignIn = "not-checked";
  if (claude !== undefined && claude.problem === "ok" && claude.path !== null) {
    signIn = await checkSignIn(toolkit.env, claude.path, opts.signIn);
  }
  return { toolkit, report: toReport(toolkit, signIn) };
}

/** How long a finished check answers for the next ones, in milliseconds. */
export const RECHECK_REUSE_MS = 2000;

/**
 * The one way the app runs the setup check, at launch and for every "Check
 * again". Calls made while a check runs share it, and one made within
 * RECHECK_REUSE_MS of a check finishing gets that check's result, so pressing
 * the button many times, or in several windows, never starts two login shells
 * or two `claude auth status` runs at once. A check that threw answers only
 * those already waiting on it.
 */
export class Rechecker {
  readonly #check: () => Promise<SetupCheck>;
  readonly #now: () => number;
  #running: Promise<SetupCheck> | null = null;
  #last: { setup: SetupCheck; at: number } | null = null;

  /** now is a clock that never goes back, in milliseconds. */
  constructor(check: () => Promise<SetupCheck>, now: () => number = () => performance.now()) {
    this.#check = check;
    this.#now = now;
  }

  run(): Promise<SetupCheck> {
    if (this.#running !== null) {
      return this.#running;
    }
    if (this.#last !== null && this.#now() - this.#last.at < RECHECK_REUSE_MS) {
      return Promise.resolve(this.#last.setup);
    }
    const running = this.#check().then(
      (setup) => {
        this.#last = { setup, at: this.#now() };
        this.#running = null;
        return setup;
      },
      (err: unknown) => {
        this.#running = null;
        throw err;
      },
    );
    this.#running = running;
    return running;
  }
}

/** The part of Electron's WebFrameMain the frame rule reads. */
export interface Frame {
  processId: number;
  routingId: number;
  url: string;
}

/** An address down to its page: no query, no fragment, percent-encoding undone. */
function pageOf(address: string): string | null {
  try {
    const url = new URL(address);
    return `${url.protocol}//${url.host}${decodeURIComponent(url.pathname)}`;
  } catch {
    return null;
  }
}

/**
 * Whether a request for a check came from the page the main process loaded:
 * the frame asking is its window's top frame, and shows the page at loaded.
 * The query and fragment aren't compared, since both pages carry their own
 * data there.
 */
export function asksFromPage(frame: Frame | null, top: Frame, loaded: string): boolean {
  if (frame === null || frame.processId !== top.processId || frame.routingId !== top.routingId) {
    return false;
  }
  const page = pageOf(frame.url);
  return page !== null && page === pageOf(loaded);
}
