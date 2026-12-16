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
  /**
   * Whether Claude Code has the shirabe plugin, through which sessions run
   * shirabe's skills. Absent in a report from before the check existed.
   */
  plugin?: PluginResult;
}

/**
 * The shirabe plugin for Claude Code: "ok" when the harness's
 * installed-plugins record lists a shirabe install, "missing" when it lists
 * none or there's no record, "unreadable" when the record can't be read.
 */
export interface PluginResult {
  problem: "ok" | "missing" | "unreadable";
  /** The record read, for the page to name. */
  record: string;
}

/** The commands the install guides give for the plugin, user scope. */
export const PLUGIN_COMMANDS: readonly string[] = [
  'claude plugin marketplace add "tsukumogami/shirabe" --scope user',
  "claude plugin install shirabe@shirabe --scope user",
];

export interface PluginText {
  /** What's wrong and why it matters. */
  note: string;
  /** The commands to run in a terminal, one per line. */
  commands: readonly string[];
  /** What to do once they've run. */
  after: string;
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
  /** Set only when the shirabe plugin isn't fine. */
  plugin: PluginText | null;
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

function pluginText(plugin: PluginResult | undefined): PluginText | null {
  if (plugin === undefined || plugin.problem === "ok") {
    return null;
  }
  const found =
    plugin.problem === "missing"
      ? `Claude Code doesn't have the shirabe plugin (no shirabe install is listed in ${plugin.record}).`
      : `bunki couldn't read Claude Code's list of installed plugins (${plugin.record}), so it can't tell whether the shirabe plugin is there.`;
  return {
    note: `${found} Sessions run shirabe's skills through that plugin, and installing the shirabe program doesn't add it. Add it once, in a terminal:`,
    commands: PLUGIN_COMMANDS,
    after: "Then open bunki again.",
  };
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
  const plugin = pluginText(report.plugin);
  // The plugin counts as one more thing bunki needs.
  const needed = rows.length + (plugin === null ? 0 : 1);
  const heading =
    needed === 1
      ? rows.length === 1
        ? "bunki needs one more tool before it can start"
        : "bunki needs the shirabe plugin for Claude Code before it can start"
      : "bunki needs these tools before it can start";
  return { heading, shellNote: shellNote(report), rows, plugin };
}
