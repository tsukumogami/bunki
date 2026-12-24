// The setup check: the toolkit check (toolkit.ts) and, when Claude Code is
// there, whether it's signed in. The app learns that by running `claude auth
// status` and reading its exit status and nothing else. The command's
// output can name the account, so it's never piped: its three streams go
// nowhere, and no part of it can reach a log, a page or bunki-core.
//
// Beside it is the GitHub check (checkGithub): whether `gh` is there and signed
// in, asked when a person picks a kind of session that opens a pull request.
// It isn't part of the setup check and nothing waits on it but the page. It
// too answers by exit status; its error text is read only for one marker.
//
// This module imports nothing from electron and uses only erasable
// TypeScript syntax, so `npm test` runs it under plain Node against
// stand-in claude and gh scripts.
import { spawn } from "node:child_process";
import type { SignIn, ToolCheckReport } from "../shared/toolcheck.ts";
import { findToolkit, lookPath, type Toolkit } from "./toolkit.ts";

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
 * HOME, USER, LOGNAME, TMPDIR, LANG, every LC_ variable, every XDG_ variable
 * and CLAUDE_CONFIG_DIR. Change the two together. USER, LOGNAME and TMPDIR
 * are there because a program can need them to find what it stored for the
 * person, a sign-in in the macOS keychain among it; which of them claude
 * needs, if any, hasn't been measured. (bunki-core replaces
 * PATH with its own search path, built from the one the toolkit gives it;
 * here the toolkit's PATH is passed as it is.)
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
      name === "USER" ||
      name === "LOGNAME" ||
      name === "TMPDIR" ||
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
      // Status 0 is signed in and 1 is "not logged in", which the page words
      // as doubt (SignIn in toolcheck.ts). Any other status, and a command
      // ended by a signal (code is null then), says nothing.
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

/** What the GitHub check answers, one word that says nothing about the account. */
export type GithubSignIn = "gh-missing" | "signed-in" | "not-signed-in" | "unknown";

/** How long the GitHub check waits for `gh`, over both runs when there are two. */
export const GITHUB_TIMEOUT_MS = 5000;

/** The most of gh's error text that's kept to look for the marker in. */
const GITHUB_ERROR_LIMIT = 4096;

/** What a gh older than --no-refresh prints when it's given the flag. */
const NO_REFRESH_UNKNOWN = /unknown (?:flag|option)[^\n]*--no-refresh/;

export interface GithubOptions {
  /** How long to wait for gh, in milliseconds. GITHUB_TIMEOUT_MS when absent. */
  timeoutMs?: number;
}

/**
 * The environment `gh` gets: sessionEnv without Claude Code's own folder. A
 * GH_TOKEN, GITHUB_TOKEN or GH_CONFIG_DIR in the app's environment isn't
 * passed: no session sees it, so it mustn't make the check pass.
 */
function githubEnv(env: Record<string, string | undefined>): Record<string, string> {
  const kept = sessionEnv(env);
  delete kept.CLAUDE_CONFIG_DIR;
  return kept;
}

/** Runs gh once: its exit status, null when it has none to give, and whether it refused --no-refresh. */
function runGh(path: string, args: string[], env: Record<string, string>, timeoutMs: number): Promise<{ code: number | null; refused: boolean }> {
  return new Promise((resolve) => {
    let child: ReturnType<typeof spawn>;
    try {
      // No shell and fixed arguments, in a process group of its own so the
      // kill below reaches whatever gh started too. Its output goes nowhere.
      child = spawn(path, args, { env, detached: true, stdio: ["ignore", "ignore", "pipe"] });
    } catch {
      resolve({ code: null, refused: false });
      return;
    }
    const pid = child.pid;
    let errors = "";
    let code: number | null = null;
    const done = (): void => {
      clearTimeout(timer);
      child.stderr?.destroy();
      resolve({ code, refused: NO_REFRESH_UNKNOWN.test(errors) });
    };
    // Unlike `claude auth status`, a gh past the limit is ended: with
    // --no-refresh it renews no token, so stopping it leaves nothing half
    // written. The second run, which only a gh too old for that flag gets,
    // is ended too, or a stuck network would leave one running after every
    // pick. A gh that has exited while something it started still holds
    // its error stream answers by the status it gave.
    const timer = setTimeout(() => {
      if (pid !== undefined) {
        try {
          process.kill(-pid, "SIGKILL");
        } catch {
          // The group ended on its own.
        }
      }
      done();
    }, timeoutMs);
    child.stderr?.setEncoding("utf8");
    child.stderr?.on("data", (text: string) => {
      // Read to the end so gh never blocks on a full pipe; kept to the limit.
      errors = (errors + text).slice(0, GITHUB_ERROR_LIMIT);
    });
    child.stderr?.on("error", () => {});
    child.once("error", done);
    child.once("exit", (status) => {
      code = status;
      // Status 1 alone needs the error text, to tell a refused flag from a
      // signed-out gh, so it waits for the stream to end. Any other status
      // answers at once.
      if (status !== 1) {
        done();
      }
    });
    child.once("close", done);
  });
}

/**
 * Whether `gh`, looked for on the PATH the toolkit built, is signed in to
 * github.com, by the exit status of `gh auth status`: 0 is signed in and 1
 * isn't. Anything else, no answer within the limit included, is "unknown". A
 * gh too old for --no-refresh is asked once more without it, in the time
 * that's left.
 *
 * It never throws, and nothing gh prints is returned or logged.
 */
export async function checkGithub(env: Record<string, string | undefined>, opts: GithubOptions = {}): Promise<GithubSignIn> {
  const path = lookPath("gh", env.PATH ?? "");
  if (path === null) {
    return "gh-missing";
  }
  const kept = githubEnv(env);
  const deadline = performance.now() + (opts.timeoutMs ?? GITHUB_TIMEOUT_MS);
  const args = ["auth", "status", "--hostname", "github.com"];
  let run = await runGh(path, [...args, "--no-refresh"], kept, deadline - performance.now());
  if (run.code === 1 && run.refused) {
    const left = deadline - performance.now();
    if (left <= 0) {
      return "unknown";
    }
    run = await runGh(path, args, kept, left);
  }
  return run.code === 0 ? "signed-in" : run.code === 1 ? "not-signed-in" : "unknown";
}

/** How long a finished check answers for the next ones, in milliseconds. */
export const RECHECK_REUSE_MS = 2000;

/**
 * The one way the app runs a check: the setup check, at launch and for every
 * "Check again", and the GitHub check, each through a Rechecker of its own.
 * Calls made while a check runs share it, and one made within
 * RECHECK_REUSE_MS of a check finishing gets that check's result, so pressing
 * the button many times, or in several windows, never starts two login shells,
 * two `claude auth status` runs or two `gh` checks at once. A check that threw
 * answers only those already waiting on it.
 */
export class Rechecker<T> {
  readonly #check: () => Promise<T>;
  readonly #now: () => number;
  #running: Promise<T> | null = null;
  #last: { result: T; at: number } | null = null;

  /** now is a clock that never goes back, in milliseconds. */
  constructor(check: () => Promise<T>, now: () => number = () => performance.now()) {
    this.#check = check;
    this.#now = now;
  }

  run(): Promise<T> {
    if (this.#running !== null) {
      return this.#running;
    }
    if (this.#last !== null && this.#now() - this.#last.at < RECHECK_REUSE_MS) {
      return Promise.resolve(this.#last.result);
    }
    const running = this.#check().then(
      (result) => {
        this.#last = { result, at: this.#now() };
        this.#running = null;
        return result;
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
