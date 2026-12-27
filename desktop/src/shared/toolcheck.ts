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
  /** The lowest version bunki works with, e.g. "0.71.0". */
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
  /**
   * Whether Claude Code is signed in (SignIn). Absent in a report from
   * before the check existed. It never decides whether the tool-check page
   * shows (needsToolCheck): that page says it when it's open for another
   * reason, and bunki-core's page says it from the setup line (toSetupLine).
   */
  signIn?: SignIn;
}

/**
 * Whether Claude Code is signed in, from the exit status of `claude auth
 * status` alone: "ok" for status 0, "missing" for status 1 (not logged in,
 * by its documentation, which doesn't say what a sign-in it couldn't read
 * gives, so "missing" is never stated as a fact), "unknown" when the command gave anything else, couldn't be run or hadn't
 * answered in time, and "not-checked" when Claude Code itself wasn't found
 * at or above its minimum, so the command was never run.
 */
export type SignIn = "ok" | "missing" | "unknown" | "not-checked";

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

/**
 * Whether the report keeps bunki-core from starting: a tool that isn't fine,
 * or the shirabe plugin. The tool-check page shows exactly then. The sign-in
 * alone never does it.
 */
export function needsToolCheck(report: ToolCheckReport): boolean {
  return report.tools.some((t) => t.problem !== "ok") || (report.plugin !== undefined && report.plugin.problem !== "ok");
}

/**
 * The command that installs or updates each tool that has an installer of
 * its own. The install guides give the same three, and a test compares them.
 */
export const INSTALL_COMMANDS: Record<Exclude<ToolName, "claude">, string> = {
  niwa: "curl -fsSL https://raw.githubusercontent.com/tsukumogami/niwa/main/install.sh | sh",
  koto: "curl -fsSL https://raw.githubusercontent.com/tsukumogami/koto/main/install.sh | bash",
  shirabe: "curl -fsSL https://raw.githubusercontent.com/tsukumogami/shirabe/main/install.sh | bash",
};

/** The page that says how to install Claude Code, which bunki gives in place of a command. */
export const CLAUDE_INSTALL_PAGE = "https://docs.anthropic.com/en/docs/claude-code/setup";

/**
 * The words on the tool-check page's button for a new check. bunki-core's
 * page has the same words in ui/src/SetupBand.tsx, and the sentences here
 * and in the install guides name the button by them, so change them together.
 */
export const CHECK_AGAIN = "Check again";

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
  /** How to put it right: a line of words, then the text to copy. */
  fixNote: string;
  fix: string;
}

export interface SignInText {
  note: string;
  command: string;
}

export interface ToolCheckText {
  heading: string;
  shellNote: string | null;
  rows: ToolCheckRow[];
  /** Set only when the shirabe plugin isn't fine. */
  plugin: PluginText | null;
  /** Set only when Claude Code is signed out, or the check couldn't tell. */
  signIn: SignInText | null;
  /** The page's last line, over its "Check again" button. */
  closing: string;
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
    after: "Then press Check again.",
  };
}

function signInText(signIn: SignIn | undefined): SignInText | null {
  if (signIn === "missing") {
    return { note: SIGN_IN_FAILING_SENTENCE, command: SIGN_IN_FIX };
  }
  return signIn === "unknown" ? { note: SIGN_IN_UNKNOWN_SENTENCE, command: SIGN_IN_FIX } : null;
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
        fixNote:
          t.name === "claude"
            ? "To install or update Claude Code, follow this page:"
            : `To install or update ${t.name}, run this in a terminal:`,
        fix: installFix(t.name),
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
  return {
    heading,
    shellNote: shellNote(report),
    rows,
    plugin,
    signIn: signInText(report.signIn),
    closing: "Once everything above is fixed, press Check again.",
  };
}

/** What installs or updates a tool: its command, or Claude Code's install page. */
function installFix(name: ToolName): string {
  return name === "claude" ? CLAUDE_INSTALL_PAGE : INSTALL_COMMANDS[name];
}

// The setup line: what the main process tells bunki-core about the machine's
// setup, one JSON document per line on bunki-core's standard input (its
// --setup-on-stdin). bunki-core passes each sentence on word for word, and
// drops a line over 64 KiB, or with a sentence over 500 characters, more
// than 4 fix lines or a fix line over 300 characters, or over 6 items, so the
// words here stay well inside those.

/** The setup line's schema name; bunki-core reads no other. */
export const SETUP_SCHEMA = "bunki-setup/1";

/** The id of the setup item for Claude Code's sign-in. */
export const SIGN_IN_ITEM_ID = "claude-sign-in";

/** The command that signs Claude Code in, the sign-in item's one fix line. */
export const SIGN_IN_FIX = "claude auth login";

/**
 * What both pages, bunki-core's and the tool-check page, say when Claude Code
 * answers that it isn't signed in. A signed-in person was once told so, so the
 * sentence says it may not be.
 */
export const SIGN_IN_FAILING_SENTENCE =
  "Claude Code may not be signed in. Its own check says it isn't, which can be wrong. If a session doesn't start, or says it isn't signed in, run claude auth login in a terminal, then press Check again.";

/** What they say when the check couldn't tell either way. */
export const SIGN_IN_UNKNOWN_SENTENCE =
  "bunki couldn't tell whether Claude Code is signed in. If a session doesn't start, or says it isn't signed in, run claude auth login in a terminal, then press Check again.";

/** The id of the setup item for the shirabe plugin. A tool's item has the tool's name. */
export const PLUGIN_ITEM_ID = "plugin";

/** What bunki-core's page says about a tool found wrong while bunki-core runs. */
function toolSentence(name: ToolName, problem: Exclude<Problem, "ok">, minimum: string): string {
  const shown = DISPLAY_NAMES[name];
  switch (problem) {
    case "missing":
      return `bunki can't find ${shown}. Install it, then press Check again.`;
    case "too-old":
      return `The ${shown} bunki found is too old for it. bunki needs ${minimum} or later. Update it, then press Check again.`;
    case "unreadable":
      return `bunki couldn't read ${shown}'s version. Install it again, then press Check again.`;
  }
}

/** And about the shirabe plugin. */
const PLUGIN_SENTENCES: Record<Exclude<PluginResult["problem"], "ok">, string> = {
  missing: "Claude Code doesn't have the shirabe plugin, which sessions run shirabe's skills through. Add it, then press Check again.",
  unreadable:
    "bunki couldn't read Claude Code's list of installed plugins, so it can't tell whether the shirabe plugin is there. Add it, then press Check again.",
};

export interface SetupItem {
  id: string;
  /** "failing" when the thing is known to be wrong, "unknown" when the check couldn't tell. */
  state: "failing" | "unknown";
  sentence: string;
  /** The commands that put it right, one per line. */
  fix: string[];
}

/**
 * The setup line for a report: one line of JSON with no line break in it and
 * none at its end, so whoever writes it adds exactly one "\n". Its items
 * are what's failing or unknown, each under one of six ids and none twice,
 * and it has none when nothing is: each tool that isn't fine under its name,
 * the shirabe plugin, then the sign-in, where "missing" and "unknown" are
 * both an unknown item, each with its own sentence, and "ok", "not-checked" or
 * no result send nothing. The sign-in is never a failing item: a failing one
 * takes New session and Make a workspace away and refuses every start, and
 * no answer of that check is sure enough for it. Every word in the line is a constant from this file but a
 * too-old tool's minimum, a constant in main/toolkit.ts; nothing found on the
 * computer (a path, a version, a detail) is ever copied into it.
 */
export function toSetupLine(report: ToolCheckReport): string {
  const items: SetupItem[] = [];
  for (const tool of report.tools) {
    if (tool.problem !== "ok") {
      items.push({ id: tool.name, state: "failing", sentence: toolSentence(tool.name, tool.problem, tool.minimum), fix: [installFix(tool.name)] });
    }
  }
  if (report.plugin !== undefined && report.plugin.problem !== "ok") {
    items.push({ id: PLUGIN_ITEM_ID, state: "failing", sentence: PLUGIN_SENTENCES[report.plugin.problem], fix: [...PLUGIN_COMMANDS] });
  }
  if (report.signIn === "missing") {
    items.push({ id: SIGN_IN_ITEM_ID, state: "unknown", sentence: SIGN_IN_FAILING_SENTENCE, fix: [SIGN_IN_FIX] });
  } else if (report.signIn === "unknown") {
    items.push({ id: SIGN_IN_ITEM_ID, state: "unknown", sentence: SIGN_IN_UNKNOWN_SENTENCE, fix: [SIGN_IN_FIX] });
  }
  return JSON.stringify({ schema: SETUP_SCHEMA, items });
}
