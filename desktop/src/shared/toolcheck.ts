// What the toolkit check found, as data the main process and the tool-check
// page share, and the words the page shows for it.
//
// This file imports nothing, Node or DOM: the main process bundles it, the
// page bundles it, and the unit tests load it straight under plain Node with
// its types stripped, so it may use only erasable TypeScript syntax.

export type ToolName = "niwa" | "koto" | "shirabe" | "claude";

export type Problem = "ok" | "missing" | "too-old" | "unreadable";

/** How reading the login shell went. */
export type ShellRead = "ok" | "timeout" | "failed" | "unsupported-shell";

export interface ToolResult {
  name: ToolName;
  /** The file found, or null when none. */
  path: string | null;
  /** The version read, or null. */
  version: string | null;
  /** The lowest version bunki works with, e.g. "0.49.0". */
  minimum: string;
  installUrl: string;
  problem: Problem;
  /** Why the version couldn't be read: "timeout", "exit status N", "no version", or a spawn error code. */
  detail?: string;
}

/**
 * What the tool-check page is given. It's the toolkit without its
 * environment, which can hold tokens and never leaves the main process.
 */
export interface ToolCheckReport {
  shellRead: ShellRead;
  /** The login shell's name, for the unsupported-shell note. */
  shell?: string;
  /** How long the login shell had to print its environment, in milliseconds. */
  shellTimeoutMs: number;
  tools: ToolResult[];
}

export interface ToolCheckRow {
  name: string;
  found: string;
  version: string;
  needed: string;
  install: string;
  problem: string;
}

export interface ToolCheckText {
  heading: string;
  shellNote: string | null;
  rows: ToolCheckRow[];
}

const DISPLAY_NAMES: Record<ToolName, string> = {
  niwa: "niwa",
  koto: "koto",
  shirabe: "shirabe",
  claude: "Claude Code",
};

const PROBLEMS: Record<Problem, string> = {
  ok: "fine",
  missing: "not found",
  "too-old": "too old",
  unreadable: "version couldn't be read",
};

/** A limit in milliseconds as the page says it, e.g. "5 seconds". */
function seconds(ms: number): string {
  const n = ms / 1000;
  return n === 1 ? "1 second" : `${n} seconds`;
}

function shellNote(report: ToolCheckReport): string | null {
  switch (report.shellRead) {
    case "ok":
      return null;
    case "timeout":
      return `Your login shell wasn't read (it took longer than ${seconds(report.shellTimeoutMs)}), so only the usual install folders were searched.`;
    case "unsupported-shell":
      return `Your login shell wasn't read (${report.shell ?? "it"} isn't bash, zsh or sh), so only the usual install folders were searched.`;
    case "failed":
      return "Your login shell wasn't read (it failed or printed too much), so only the usual install folders were searched.";
  }
}

/** Turns the report into the plain strings the page shows. Only tools with a problem get a row. */
export function describeToolCheck(report: ToolCheckReport): ToolCheckText {
  const rows = report.tools
    .filter((t) => t.problem !== "ok")
    .map((t) => {
      let version: string;
      if (t.problem === "missing") {
        version = "-";
      } else if (t.problem === "unreadable") {
        version = `couldn't be read: ${t.detail ?? "unknown"}`;
      } else {
        version = t.version ?? "-";
      }
      return {
        name: DISPLAY_NAMES[t.name] ?? t.name,
        found: t.path ?? "none found",
        version,
        needed: t.minimum,
        install: t.installUrl,
        problem: PROBLEMS[t.problem] ?? t.problem,
      };
    });
  const heading =
    rows.length === 1
      ? "bunki needs one more tool before it can start"
      : "bunki needs these tools before it can start";
  return { heading, shellNote: shellNote(report), rows };
}
