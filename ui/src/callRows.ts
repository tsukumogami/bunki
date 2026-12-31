import { turned } from "./commandVerbs";
import type { AgentState, CallFact } from "./types";

// The rows for what a session ran, and the words of the line that says what
// it's doing now. All of it is worked out from bunki-core's facts of each call,
// and says no more than they do: docs/notes/core-sessions.md has how sure each
// state is.

// CallRow is one row: a call alone, or neighbours that read or change files.
export interface CallRow {
  // id is the first call's.
  id: string;
  kind: CallFact["kind"];
  calls: CallFact[];
}

// Words are what a row or the last line says. file is the part drawn as a
// file's name: a file, or the folder several of them share.
export interface Words {
  text: string;
  file?: string;
}

// SHOWN is the most rows a run shows whole. A longer one shows its last LAST.
const SHOWN = 6;
const LAST = 5;

function namesFile(c: CallFact): boolean {
  return (c.kind === "read" || c.kind === "change") && (c.files?.length ?? 0) > 0;
}

// joinCalls makes the rows of one run of calls, in the calls' order. Only
// neighbours that name their files share a row: with no file known there is
// nothing to count them by.
export function joinCalls(calls: readonly CallFact[]): CallRow[] {
  const rows: CallRow[] = [];
  let joins = false;
  for (const c of calls) {
    const last = rows[rows.length - 1];
    if (last !== undefined && joins && namesFile(c) && last.kind === c.kind) {
      last.calls.push(c);
    } else {
      rows.push({ id: c.id, kind: c.kind, calls: [c] });
      joins = namesFile(c);
    }
  }
  return rows;
}

// earlierCount is how many of a run's rows stand behind its button.
export function earlierCount(rows: readonly CallRow[]): number {
  return rows.length > SHOWN ? rows.length - LAST : 0;
}

function filesOf(row: CallRow): string[] {
  return [...new Set(row.calls.flatMap((c) => c.files ?? []))];
}

// sharedFolder is the deepest folder all of files are in, or undefined when
// that's the session's own. A file outside the session's folder comes as its
// name alone, so it shares none.
function sharedFolder(files: readonly string[]): string | undefined {
  const folders = files.map((f) => f.split("/").slice(0, -1));
  const first = folders[0] ?? [];
  let depth = 0;
  while (depth < first.length && folders.every((f) => f[depth] === first[depth])) {
    depth++;
  }
  return depth === 0 ? undefined : first.slice(0, depth).join("/");
}

// TOOLS are the tools bunki-core has no description for, but a person knows by what
// they do: what a row says, then what the last line says while one runs. Every
// other tool keeps its name.
const TOOLS = new Map<string, readonly [did: string, does: string]>([
  ["Used Grep", ["Searched in files", "Searching in files"]],
  ["Used Glob", ["Looked for files", "Looking for files"]],
  ["Used WebSearch", ["Searched the web", "Searching the web"]],
  ["Used WebFetch", ["Asked for a web page", "Asking for a web page"]],
]);

// toolWords are a call's words from TOOLS. A command's description that reads the
// same was written by somebody, so it has none.
const toolWords = (c: CallFact) => (c.kind === "other" ? TOOLS.get(c.about) : undefined);

// rowWords is what a row says it did. A command's own description has its first
// word put into the past once it finished or failed, where commandVerbs.ts can: a
// failed one never says that it worked. In any other state, and for an agent, a
// description stays as it was written.
export function rowWords(row: CallRow): Words {
  const files = filesOf(row);
  const [file] = files;
  if (file === undefined) {
    const [call] = row.calls;
    const about = call === undefined ? "" : (toolWords(call)?.[0] ?? call.about);
    const to = call?.state === "done" ? "past" : call?.state === "failed" ? "failed" : undefined;
    return { text: row.kind === "command" && to !== undefined ? turned(about, to) : about };
  }
  const text = row.kind === "change" ? "Changed" : "Read";
  if (files.length === 1) {
    return { text, file };
  }
  const folder = row.kind === "change" ? sharedFolder(files) : undefined;
  return folder === undefined ? { text: `${text} ${files.length} files` } : { text, file: folder };
}

type State = CallFact["state"];

// stateOf is a call's state as a person may be told it: a call without a
// result is at work only while its session is.
function stateOf(c: CallFact, live: boolean): State {
  return c.state === "running" && !live ? "unknown" : c.state;
}

const ALONE: Record<State, string> = {
  running: "Running",
  background: "Sent to the background",
  done: "",
  failed: "Failed",
  denied: "Refused",
  stopped: "Didn't finish",
  unknown: "Can't tell how it ended",
};

// TOGETHER are the states a shared row counts, in the order it says them.
const TOGETHER: [State, (n: number) => string][] = [
  ["failed", (n) => `${n} failed`],
  ["denied", (n) => `${n} refused`],
  ["stopped", (n) => `${n} didn't finish`],
  ["background", (n) => `${n} sent to the background`],
  ["unknown", (n) => `can't tell how ${n} ended`],
];

// agentMark is the state whose shape stands at the start of an agent's row, as far
// as its call alone tells. It can't tell more of an agent in the background than that it was sent
// there: nobody has read an end, so it may be at work or not.
export function agentMark(row: CallRow, live: boolean): AgentState {
  const [call] = row.calls;
  const state = call === undefined ? "unknown" : stateOf(call, live);
  switch (state) {
    case "running":
      return "working";
    case "done":
      return "finished";
    case "failed":
      return "failed";
    case "denied":
    case "stopped":
      return "stopped";
    default:
      return "unknown";
  }
}

// rowState is what a row says at its right edge, or "" when there's nothing to
// say. An agent has a word for being at work and for its end, since its row
// stands for work of its own. live is whether the session is Working or Waiting
// on you and the page still hears from it.
export function rowState(row: CallRow, live: boolean): string {
  const states = row.calls.map((c) => stateOf(c, live));
  const [only] = states;
  if (states.length === 1 && only !== undefined) {
    if (row.kind === "agent" && (only === "running" || only === "done")) {
      return only === "running" ? "Working" : "Finished";
    }
    return ALONE[only];
  }
  const parts: string[] = [];
  // The words have named the folder, so the count of files comes here.
  if (rowWords(row).file !== undefined && filesOf(row).length > 1) {
    parts.push(`${filesOf(row).length} files`);
  }
  if (states.includes("running")) {
    parts.push("running");
  } else {
    for (const [state, say] of TOGETHER) {
      const n = states.filter((s) => s === state).length;
      if (n > 0) {
        parts.push(say(n));
      }
    }
  }
  const said = parts.join(", ");
  return said.charAt(0).toUpperCase() + said.slice(1);
}

// runningCalls are the calls the session is at now. One sent to the background
// isn't, though it may still be at work: the session went on without it.
export function runningCalls(calls: readonly CallFact[]): CallFact[] {
  return calls.filter((c) => c.state === "running");
}

// nowWords is what a call at work is doing. The words bunki-core makes itself
// are turned: "Ran npm" for a command without a description, and "Used Edit" for
// any other tool, where TOOLS has no words of its own. A description that reads the same, "Ran tests", can't be told
// from them and is turned too. So is a command's own description that begins with
// a verb commandVerbs.ts knows.
export function nowWords(c: CallFact): Words {
  const [file] = c.files ?? [];
  if (namesFile(c) && file !== undefined) {
    return { text: c.kind === "change" ? "Changing" : "Reading", file };
  }
  const text =
    c.kind === "command"
      ? turned(c.about, "now").replace(/^Ran (a command|[A-Za-z0-9._+-]+)$/, "Running $1")
      : c.kind === "agent"
        ? c.about.replace(/^Used Agent$/, "Using Agent")
        : (toolWords(c)?.[1] ?? c.about.replace(/^Used /, "Using "));
  return { text };
}

const SECOND = 1000;
const MINUTE = 60 * SECOND;

const count = (n: number, one: string) => `${n} ${one}${n === 1 ? "" : "s"}`;

// soFar says how long a call has been at work: seconds under a minute, then
// whole minutes. It's "" for the first second, and for a start that isn't known
// or is still to come.
export function soFar(at: string | undefined, now: number): string {
  const ran = now - Date.parse(at ?? "");
  if (!(ran >= SECOND)) {
    return "";
  }
  if (ran < MINUTE) {
    return `${count(Math.floor(ran / SECOND), "second")} so far`;
  }
  const minutes = Math.floor(ran / MINUTE);
  const hours = Math.floor(minutes / 60);
  const parts = [hours > 0 ? count(hours, "hour") : "", minutes % 60 > 0 ? count(minutes % 60, "minute") : ""];
  return `${parts.filter((p) => p !== "").join(" ")} so far`;
}

// untilChange is how long soFar's words still hold, in milliseconds, and at
// most a minute, or undefined when no time will change them.
export function untilChange(at: string | undefined, now: number): number | undefined {
  const ran = now - Date.parse(at ?? "");
  if (Number.isNaN(ran)) {
    return undefined;
  }
  if (ran < 0) {
    return Math.min(SECOND - ran, MINUTE);
  }
  const step = ran < MINUTE ? SECOND : MINUTE;
  return step - (ran % step);
}
