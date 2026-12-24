// Finding the toolkit: niwa, koto, shirabe and Claude Code, the programs
// bunki-core and the tasks it starts need. A desktop launcher starts the app
// with the session's environment, not a terminal's, so the PATH a person set
// in their shell startup files is missing. findToolkit reads it from their
// login shell, adds the folders the tools install into, finds each tool as a
// file on that PATH and checks its version against bunki's minimum. It also
// checks that Claude Code has the shirabe plugin (checkPlugin), which the
// shirabe program doesn't install.
//
// This module doesn't import electron, and imports values only from
// shared/toolcheck.ts, which doesn't either, so its tests load both under
// plain Node with the types stripped. That also means they use only erasable
// TypeScript syntax: no enums, namespaces or constructor parameter
// properties.
import { spawn } from "node:child_process";
import { randomBytes } from "node:crypto";
import { accessSync, constants, readFileSync, statSync } from "node:fs";
import { homedir, userInfo } from "node:os";
import { basename, isAbsolute, join } from "node:path";
import { CLAUDE_INSTALL_PAGE, type PluginResult, type ShellRead, type ToolName, type ToolResult } from "../shared/toolcheck.ts";

/** The lowest version of each tool bunki works with. */
export const MINIMUMS: Record<ToolName, string> = {
  niwa: "0.49.0",
  koto: "0.56.0",
  shirabe: "0.66.0",
  claude: "2.1.183",
};

export const INSTALL_URLS: Record<ToolName, string> = {
  niwa: "https://github.com/tsukumogami/niwa",
  koto: "https://github.com/tsukumogami/koto",
  shirabe: "https://github.com/tsukumogami/shirabe",
  claude: CLAUDE_INSTALL_PAGE,
};

/** The order results come in, and the page lists them in. */
export const TOOL_NAMES: readonly ToolName[] = ["niwa", "koto", "shirabe", "claude"];

export const SHELL_TIMEOUT_MS = 5000;
export const VERSION_TIMEOUT_MS = 5000;
/** More output than this from the login shell is a failed read. */
export const SHELL_OUTPUT_CAP = 1 << 20;
/** Output from a version command past this is dropped. */
const VERSION_OUTPUT_CAP = 64 * 1024;

/** The commands that print each tool's version. koto's prints JSON. */
const VERSION_ARGS: Record<ToolName, string[]> = {
  niwa: ["--version"],
  koto: ["version", "--json"],
  shirabe: ["--version"],
  claude: ["--version"],
};

/** Shells whose -l -i -c we know. Any other login shell (fish, nu, ...) is never run. */
const SUPPORTED_SHELLS = new Set(["bash", "zsh", "sh"]);

export interface Toolkit {
  /** The launcher's environment overlaid with the login shell's, PATH rebuilt and loader variables removed. */
  env: Record<string, string>;
  shellRead: ShellRead;
  /** The login shell's name, e.g. "fish", for the page's note. */
  shell: string;
  /** How long the login shell had to print its environment, in milliseconds. */
  shellTimeoutMs: number;
  /** niwa, koto, shirabe and claude, in that order. */
  tools: ToolResult[];
  /** Whether Claude Code has the shirabe plugin (checkPlugin). */
  plugin: PluginResult;
}

export interface FindOptions {
  shell?: string;
  home?: string;
  platform?: NodeJS.Platform;
  shellTimeoutMs?: number;
  versionTimeoutMs?: number;
  /** For tests: replaces /usr/local/bin, Homebrew's folder and the system default PATH. */
  systemDirs?: string[];
}

/** The first dotted version number in output, with any suffix after a '-' (e.g. "0.49.0-rc1"), or null. */
export function parseVersion(output: string): string | null {
  const m = /\d+\.\d+\.\d+(?:-[0-9A-Za-z.-]+)?/.exec(output);
  return m ? m[0] : null;
}

/**
 * Compares major, minor and patch as numbers. A suffix after '-' is ignored,
 * so a release candidate of the minimum counts as the minimum: the tools
 * ship candidates people run, and the check is about features, not ordering.
 */
export function compareVersions(a: string, b: string): number {
  const parts = (v: string) =>
    (v.split("-")[0] ?? "")
      .split(".")
      .slice(0, 3)
      .map((p) => Number.parseInt(p, 10) || 0);
  const pa = parts(a);
  const pb = parts(b);
  for (let i = 0; i < 3; i++) {
    const d = (pa[i] ?? 0) - (pb[i] ?? 0);
    if (d !== 0) {
      return d < 0 ? -1 : 1;
    }
  }
  return 0;
}

/**
 * The PATH bunki uses: the login shell's PATH when it was read, then the
 * folders the tools install into, then the system's. The launcher's own PATH
 * isn't used, so a failed read leaves exactly the fixed list. Empty and
 * relative entries are dropped (they'd resolve against whatever folder a
 * program runs in), and a repeated entry keeps its first place.
 */
export function buildPath(
  shellPath: string | undefined,
  home: string,
  platform: NodeJS.Platform,
  systemDirs?: string[],
): string {
  const homeDirs = [
    join(home, ".tsuku", "bin"),
    join(home, ".tsuku", "tools", "current"),
    join(home, ".local", "bin"),
    join(home, ".claude", "local"),
    // Where each tool's own install.sh puts it. They come after the folders
    // above so a tool that's also in one of those still resolves there.
    join(home, ".niwa", "bin"),
    join(home, ".koto", "bin"),
    join(home, ".shirabe", "bin"),
  ];
  let system: string[];
  if (systemDirs !== undefined) {
    system = systemDirs;
  } else if (platform === "darwin") {
    system = ["/opt/homebrew/bin", "/usr/local/bin", "/usr/bin", "/bin", "/usr/sbin", "/sbin"];
  } else {
    system = [
      "/usr/local/bin",
      "/home/linuxbrew/.linuxbrew/bin",
      "/usr/local/sbin",
      "/usr/sbin",
      "/usr/bin",
      "/sbin",
      "/bin",
    ];
  }
  const seen = new Set<string>();
  const out: string[] = [];
  for (const dir of [...(shellPath ?? "").split(":"), ...homeDirs, ...system]) {
    if (dir === "" || !dir.startsWith("/") || seen.has(dir)) {
      continue;
    }
    seen.add(dir);
    out.push(dir);
  }
  return out.join(":");
}

/**
 * Variables that change how every program loads (a library injected into
 * each process, Node or Electron flags). They're dropped from what the login
 * shell and bunki-core get: a launcher may carry them for the app itself,
 * and they'd follow into every tool a task runs.
 */
function sanitize(env: NodeJS.ProcessEnv | Record<string, string>): Record<string, string> {
  const out: Record<string, string> = {};
  for (const [name, value] of Object.entries(env)) {
    if (typeof value !== "string") {
      continue;
    }
    if (
      name === "LD_PRELOAD" ||
      name === "LD_LIBRARY_PATH" ||
      name === "NODE_OPTIONS" ||
      name === "ELECTRON_RUN_AS_NODE" ||
      name.startsWith("DYLD_")
    ) {
      continue;
    }
    out[name] = value;
  }
  return out;
}

function killGroup(pid: number | undefined): void {
  if (pid === undefined) {
    return;
  }
  try {
    // The child was started detached, so it leads its own process group and
    // this reaches anything it started in the background too.
    process.kill(-pid, "SIGKILL");
  } catch {
    // Already gone.
  }
}

/** The environment a login shell sets up, read between markers only this run knows. */
export function readLoginShell(
  shell: string,
  env: NodeJS.ProcessEnv | Record<string, string>,
  timeoutMs: number,
): Promise<{ status: ShellRead; env: Record<string, string> | null }> {
  if (!SUPPORTED_SHELLS.has(basename(shell))) {
    return Promise.resolve({ status: "unsupported-shell", env: null });
  }
  // A startup file can print anything, including lines that look like an
  // environment. The markers carry a random value the startup file can't
  // guess, so only the block printed by the command below is read.
  const nonce = randomBytes(16).toString("hex");
  const begin = Buffer.from(`__BUNKI_ENV_BEGIN_${nonce}__\0`);
  const end = Buffer.from(`__BUNKI_ENV_END_${nonce}__`);
  // `command` and the absolute /usr/bin/env keep a startup file's function
  // named printf or env out of it.
  const cmd = `command printf '%s\\0' __BUNKI_ENV_BEGIN_${nonce}__; /usr/bin/env -0; command printf '%s' __BUNKI_ENV_END_${nonce}__`;

  return new Promise((resolve) => {
    // -l and -i make it read the same startup files a terminal's shell
    // does. Standard input is /dev/null and `detached` starts a new session
    // with no controlling terminal, so an interactive startup file can't
    // wait on input, and the shell leads its own process group, which a
    // timeout kills whole.
    const child = spawn(shell, ["-l", "-i", "-c", cmd], {
      env: sanitize(env),
      stdio: ["ignore", "pipe", "ignore"],
      detached: true,
    });
    const chunks: Buffer[] = [];
    let total = 0;
    let settled = false;
    const finish = (status: ShellRead, out: Record<string, string> | null, kill: boolean) => {
      if (settled) {
        return;
      }
      settled = true;
      clearTimeout(timer);
      if (kill) {
        killGroup(child.pid);
      }
      child.stdout?.destroy();
      // Don't keep the app (or a test) alive for a shell that lingers after
      // printing the block.
      child.unref();
      resolve({ status, env: out });
    };
    const timer = setTimeout(() => finish("timeout", null, true), timeoutMs);

    child.stdout?.on("data", (chunk: Buffer) => {
      chunks.push(chunk);
      total += chunk.length;
      if (total > SHELL_OUTPUT_CAP) {
        finish("failed", null, true);
        return;
      }
      const buf = Buffer.concat(chunks);
      const b = buf.indexOf(begin);
      if (b < 0) {
        return;
      }
      const e = buf.indexOf(end, b + begin.length);
      if (e < 0) {
        return;
      }
      // Settle as soon as the block is complete rather than on close: a
      // program a startup file started in the background can hold the pipe
      // open for as long as it runs. The shell itself isn't killed, as a
      // terminal wouldn't kill it either.
      finish("ok", parseEnvBlock(buf.subarray(b + begin.length, e).toString("utf8")), false);
    });
    child.once("error", () => finish("failed", null, false));
    child.once("close", () => finish("failed", null, false));
  });
}

/** NAME=value entries separated by NUL bytes, as env -0 prints them. */
function parseEnvBlock(block: string): Record<string, string> {
  const out: Record<string, string> = {};
  for (const entry of block.split("\0")) {
    const eq = entry.indexOf("=");
    if (eq <= 0) {
      continue;
    }
    const name = entry.slice(0, eq);
    // Exported shell functions (BASH_FUNC_name%%) and anything else that
    // isn't a plain variable name stay behind; so does _, the shell's last
    // argument.
    if (!/^[A-Za-z_][A-Za-z0-9_]*$/.test(name) || name === "_") {
      continue;
    }
    out[name] = entry.slice(eq + 1);
  }
  return out;
}

/**
 * The first file called name on path that is a regular file (after
 * following symlinks) and executable. Only files count: a shell function or
 * alias of that name lives in the shell, which bunki-core never runs tools
 * through.
 */
export function lookPath(name: string, path: string): string | null {
  for (const dir of path.split(":")) {
    if (dir === "") {
      continue;
    }
    const file = join(dir, name);
    try {
      if (statSync(file).isFile()) {
        accessSync(file, constants.X_OK);
        return file;
      }
    } catch {
      // Not there, or not executable.
    }
  }
  return null;
}

interface CommandOutput {
  stdout: string;
  stderr: string;
  code: number | null;
  signal: NodeJS.Signals | null;
  error?: string;
  timedOut: boolean;
}

/** Runs file with args (no shell), killing its process group after timeoutMs. */
function runCommand(file: string, args: string[], env: Record<string, string>, timeoutMs: number): Promise<CommandOutput> {
  return new Promise((resolve) => {
    const child = spawn(file, args, { env, stdio: ["ignore", "pipe", "pipe"], detached: true });
    const out = { stdout: "", stderr: "" };
    const collect = (key: "stdout" | "stderr") => (chunk: Buffer) => {
      if (out[key].length < VERSION_OUTPUT_CAP) {
        out[key] += chunk.toString("utf8").slice(0, VERSION_OUTPUT_CAP - out[key].length);
      }
    };
    child.stdout?.on("data", collect("stdout"));
    child.stderr?.on("data", collect("stderr"));
    let exited = false;
    let settled = false;
    const finish = (result: Omit<CommandOutput, "stdout" | "stderr">) => {
      if (settled) {
        return;
      }
      settled = true;
      clearTimeout(timer);
      child.stdout?.destroy();
      child.stderr?.destroy();
      child.unref();
      resolve({ ...out, ...result });
    };
    child.once("exit", () => {
      exited = true;
    });
    const timer = setTimeout(() => {
      killGroup(child.pid);
      if (exited) {
        // The tool exited but something it started still holds its output
        // open; what it printed is all there is.
        finish({ code: child.exitCode, signal: child.signalCode, timedOut: false });
      } else {
        finish({ code: null, signal: null, timedOut: true });
      }
    }, timeoutMs);
    child.once("error", (err: NodeJS.ErrnoException) =>
      finish({ code: null, signal: null, error: err.code ?? err.message, timedOut: false }),
    );
    child.once("close", (code, signal) => finish({ code, signal, timedOut: false }));
  });
}

async function checkTool(name: ToolName, path: string, env: Record<string, string>, timeoutMs: number): Promise<ToolResult> {
  const base = { name, path, minimum: MINIMUMS[name], installUrl: INSTALL_URLS[name] };
  const unreadable = (detail: string): ToolResult => ({ ...base, version: null, problem: "unreadable", detail });
  const r = await runCommand(path, VERSION_ARGS[name], env, timeoutMs);
  if (r.timedOut) {
    return unreadable("timeout");
  }
  if (r.error !== undefined) {
    return unreadable(r.error);
  }
  if (r.signal !== null) {
    return unreadable(`killed by ${r.signal}`);
  }
  if (r.code !== 0) {
    return unreadable(`exit status ${r.code}`);
  }
  let version: string | null = null;
  if (name === "koto") {
    try {
      const doc: unknown = JSON.parse(r.stdout);
      const v = typeof doc === "object" && doc !== null ? (doc as { version?: unknown }).version : undefined;
      version = typeof v === "string" ? parseVersion(v) : null;
    } catch {
      version = null;
    }
  } else {
    version = parseVersion(`${r.stdout}\n${r.stderr}`);
  }
  if (version === null) {
    return unreadable("no version");
  }
  return { ...base, version, problem: compareVersions(version, MINIMUMS[name]) < 0 ? "too-old" : "ok" };
}

/** An installed-plugins record past this is unreadable, as bunki-core's maxRecord. */
export const PLUGIN_RECORD_CAP = 4 << 20;

/**
 * Where Claude Code keeps its installed-plugins record: under
 * CLAUDE_CONFIG_DIR when env sets it, and ~/.claude otherwise. bunki-core
 * runs with env and finds the harness home the same way
 * (core/internal/transcript), so this is the record its Run as list reads.
 */
export function pluginRecordPath(env: Record<string, string>, home: string): string {
  const dir = env.CLAUDE_CONFIG_DIR ? env.CLAUDE_CONFIG_DIR : join(home, ".claude");
  return join(dir, "plugins", "installed_plugins.json");
}

/**
 * Checks for the shirabe plugin for Claude Code, through which sessions run
 * shirabe's skills; installing the shirabe program doesn't add it. It's
 * there when the record lists some "shirabe@<marketplace>" key with an entry
 * whose installPath is absolute, the entries core/internal/skills chooses
 * from. No record, or none such, is missing; a record that can't be read,
 * is past PLUGIN_RECORD_CAP or isn't that JSON is unreadable. It runs
 * nothing and reads only that file.
 */
export function checkPlugin(env: Record<string, string>, home: string): PluginResult {
  const record = pluginRecordPath(env, home);
  let text: string;
  try {
    if (statSync(record).size > PLUGIN_RECORD_CAP) {
      return { problem: "unreadable", record };
    }
    text = readFileSync(record, "utf8");
  } catch (err) {
    const code = (err as NodeJS.ErrnoException).code;
    return { problem: code === "ENOENT" || code === "ENOTDIR" ? "missing" : "unreadable", record };
  }
  let plugins: unknown;
  try {
    const doc: unknown = JSON.parse(text);
    plugins = typeof doc === "object" && doc !== null ? (doc as { plugins?: unknown }).plugins : undefined;
  } catch {
    return { problem: "unreadable", record };
  }
  if (typeof plugins !== "object" || plugins === null || Array.isArray(plugins)) {
    return { problem: "unreadable", record };
  }
  for (const [key, entries] of Object.entries(plugins)) {
    if (key.split("@")[0] !== "shirabe" || !key.includes("@") || !Array.isArray(entries)) {
      continue;
    }
    for (const e of entries) {
      const path: unknown = typeof e === "object" && e !== null ? (e as { installPath?: unknown }).installPath : undefined;
      if (typeof path === "string" && isAbsolute(path)) {
        return { problem: "ok", record };
      }
    }
  }
  return { problem: "missing", record };
}

function loginShell(launchEnv: NodeJS.ProcessEnv): string {
  try {
    const s = userInfo().shell;
    if (s) {
      return s;
    }
  } catch {
    // No passwd entry for this user.
  }
  return launchEnv.SHELL || "/bin/sh";
}

/**
 * Reads the login shell, builds the environment bunki-core gets and checks
 * the four tools and the shirabe plugin. launchEnv is the environment the app was started with,
 * taken before the app changed its own; the shell and the version commands
 * run with it or with what's built from it, never with process.env.
 */
export async function findToolkit(launchEnv: NodeJS.ProcessEnv, opts: FindOptions = {}): Promise<Toolkit> {
  const shell = opts.shell ?? loginShell(launchEnv);
  const home = opts.home ?? launchEnv.HOME ?? homedir();
  const platform = opts.platform ?? process.platform;

  const shellTimeoutMs = opts.shellTimeoutMs ?? SHELL_TIMEOUT_MS;
  const read = await readLoginShell(shell, launchEnv, shellTimeoutMs);
  const env = sanitize({ ...sanitize(launchEnv), ...(read.env ?? {}) });
  env.PATH = buildPath(read.status === "ok" ? read.env?.PATH : undefined, home, platform, opts.systemDirs);

  const versionTimeout = opts.versionTimeoutMs ?? VERSION_TIMEOUT_MS;
  // The version commands run at once, so hanging tools cost one timeout, not four.
  const tools = await Promise.all(
    TOOL_NAMES.map((name): Promise<ToolResult> => {
      const path = lookPath(name, env.PATH ?? "");
      if (path === null) {
        return Promise.resolve({
          name,
          path: null,
          version: null,
          minimum: MINIMUMS[name],
          installUrl: INSTALL_URLS[name],
          problem: "missing",
        });
      }
      return checkTool(name, path, env, versionTimeout);
    }),
  );
  return { env, shellRead: read.status, shell: basename(shell), shellTimeoutMs, tools, plugin: checkPlugin(env, home) };
}
