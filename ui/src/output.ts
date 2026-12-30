import { readTimed, type Fetch } from "./api";
import { turned } from "./commandVerbs";
import type { CallFact } from "./types";

// What the Output tab reads and says of one call (OutputTab.tsx draws it).
// bunki-core reads a call's text from the session's record, or for an agent's call from
// the agent's, each time it's asked, and nothing here keeps it.

export const CALL_STATUSES = ["ok", "no_result", "record_gone", "not_in_record", "unreadable"] as const;

// CallPart is one field of what a call was given: "file" for the file it names,
// "removed" and "added" for the two texts of an edit, and otherwise the field's
// own name. tail is the end of a text that isn't all there, with left_out bytes
// between text and it, those of later parts left out whole included.
export interface CallPart {
  label: string;
  text: string;
  tail?: string;
  left_out: number;
}

// CallResult is what a call answered. rest_gone says that the harness kept the text
// in a file that can't be read, so that head is only what the record itself holds.
export interface CallResult {
  head: string;
  tail: string;
  left_out: number;
  images: number;
  others: number;
  rest_gone: boolean;
}

// CallText is the bunki.call/v1 document. status is one of CALL_STATUSES, a later
// bunki-core's word this page doesn't know, or NOT_LISTED, which the page sets itself.
export interface CallText {
  schema: "bunki.call/v1";
  session: string;
  agent?: string;
  call: string;
  status: string;
  input?: { parts: CallPart[] };
  result?: CallResult;
}

// CallAnswer is a read's outcome. refused is bunki-core's no to the page itself, gone its
// word that it has no such session or agent (getCall), and lost any other answer that
// can't be used, or none in time.
export type CallAnswer = { ok: true; doc: CallText } | { ok: false; reason: "lost" | "refused" | "gone" };

// CALL_TIMEOUT_MS outlasts the 10 seconds after which bunki-core itself answers
// that it couldn't read the call.
export const CALL_TIMEOUT_MS = 12_000;

export function callPath(session: string, call: string, agent?: string): string {
  const path = `/api/tasks/${encodeURIComponent(session)}/calls/${encodeURIComponent(call)}`;
  return agent === undefined ? path : `${path}?agent=${encodeURIComponent(agent)}`;
}

// getCall reads one call's text. An answer that names another call is refused:
// the page never shows one call's text as another's. gone is bunki-core's word that it
// has no such session, or that the session has no such agent.
export async function getCall(fetchFn: Fetch, session: string, call: string, agent?: string, signal?: AbortSignal): Promise<CallAnswer> {
  const isIt = (d: object) => {
    const doc = d as Partial<CallText>;
    return doc.schema === "bunki.call/v1" && doc.session === session && doc.call === call && doc.agent === agent && typeof doc.status === "string";
  };
  const r = await readTimed<CallText>(fetchFn, callPath(session, call, agent), isIt, CALL_TIMEOUT_MS, false, signal);
  return r.ok ? { ok: true, doc: r.value } : { ok: false, reason: r.reason === "refused" || r.reason === "gone" ? r.reason : "lost" };
}

// NOT_LISTED is the page's own status for a call of a session or an agent that bunki-core
// no longer has. That answer doesn't tell whether the record is gone.
export const NOT_LISTED = "not_listed";

export const SENTENCES = {
  reading: "Reading the output.",
  arrived: "The output is shown.",
  running: "Still running. The output shows here when it ends.",
  background: "It went on in the background, and its output isn't in the session's record.",
  agentBackground: "It went on in the background, and its output isn't in the agent's record.",
  noResult: "No output is in the session's record.",
  agentNoResult: "No output is in the agent's record.",
  empty: "It gave no output.",
  recordGone: "This session's record is no longer on this computer, so the output can't be shown.",
  agentRecordGone: "This agent's record is no longer on this computer, so the output can't be shown.",
  notListed: "This session is no longer listed, so the output can't be shown.",
  agentNotListed: "This agent or its session is no longer listed, so the output can't be shown.",
  notInRecord: "This output is no longer in the session's record.",
  agentNotInRecord: "This output is no longer in the agent's record.",
  restGone: "The rest of this output is no longer on this computer.",
  unreadable: "bunki couldn't read this output.",
  unknown: "bunki can't show this output.",
  lost: "The connection to bunki is lost, so this may have changed.",
  lostEmpty: "The connection to bunki is lost, so the output can't be read now.",
} as const;

// statusSentence says why there's no result to show, or undefined for an answer
// that has one. live says the session is at work and the page hears from it:
// without that, a call with no result can't be said to run. ofAgent says that the call is
// an agent's, whose record is another one than the session's.
export function statusSentence(status: string, state: CallFact["state"], live: boolean, ofAgent = false): string | undefined {
  switch (status) {
    case "ok":
      return undefined;
    case "no_result":
      if (state === "running" && live) {
        return SENTENCES.running;
      }
      if (state === "background") {
        return ofAgent ? SENTENCES.agentBackground : SENTENCES.background;
      }
      return ofAgent ? SENTENCES.agentNoResult : SENTENCES.noResult;
    case "record_gone":
      return ofAgent ? SENTENCES.agentRecordGone : SENTENCES.recordGone;
    case NOT_LISTED:
      return ofAgent ? SENTENCES.agentNotListed : SENTENCES.notListed;
    case "not_in_record":
      return ofAgent ? SENTENCES.agentNotInRecord : SENTENCES.notInRecord;
    case "unreadable":
      return SENTENCES.unreadable;
    default:
      return SENTENCES.unknown;
  }
}

// sizeWords is a count of bytes in words, rounded down, so that it never says
// more is missing than is.
export function sizeWords(bytes: number): string {
  if (bytes < 1024) {
    return bytes === 1 ? "1 byte" : `${bytes} bytes`;
  }
  const [unit, name] = bytes < 1024 * 1024 ? [1024, "KB"] : [1024 * 1024, "MB"];
  const n = Math.floor((bytes / unit) * 10) / 10;
  return `${n >= 10 ? Math.floor(n) : n} ${name}`;
}

export function leftOutWords(bytes: number): string {
  return `${sizeWords(bytes)} left out here`;
}

export function heldWords(result: Pick<CallResult, "images" | "others">): string[] {
  const said: string[] = [];
  if (result.images > 0) {
    said.push(result.images === 1 ? "It gave an image, which isn't shown here." : `It gave ${result.images} images, which aren't shown here.`);
  }
  if (result.others > 0) {
    said.push(result.others === 1 ? "It gave something else that bunki can't show." : `It gave ${result.others} other things that bunki can't show.`);
  }
  return said;
}

// Piece is one run of text in a block, or the place where some is left out.
export type Piece = { text: string } | { leftOut: number };

// Block is one box of text. label is what stands above it, absent for the lines
// of a change, whose signs say what they are.
export interface Block {
  label?: string;
  pieces: Piece[];
}

function piecesOf(text: string, tail: string, leftOut: number): Piece[] {
  const pieces: Piece[] = [];
  if (text !== "") {
    pieces.push({ text });
  }
  if (leftOut > 0) {
    pieces.push({ leftOut });
  }
  if (tail !== "") {
    pieces.push({ text: tail });
  }
  return pieces;
}

// signed puts a sign before each line. The line break at a text's end ends its
// last line and starts none.
function signed(sign: string, text: string): string {
  if (text === "") {
    return "";
  }
  const lines = (text.endsWith("\n") ? text.slice(0, -1) : text).split("\n");
  return lines.map((line) => `${sign} ${line}`).join("\n");
}

const SIGNS = new Map([["removed", "-"], ["added", "+"]]);

// LABELS are the names a person reads for the fields of the calls sessions make
// most. Any other field keeps its own, which can be any word at all.
const LABELS = new Map([["command", "Command"], ["file", "File"], ["pattern", "Pattern"], ["content", "Content"], ["description", "Description"]]);

// OutputWords are a row's words, as the conversation has them. file is the part
// that names a file.
export interface OutputWords {
  text: string;
  file?: string;
}

// titleSays reports whether the words already say all of a part. A file in the
// session's folder is named by its path there. One elsewhere is named by its last
// part alone, which looks like a file at the top of the folder, so neither counts.
// A command's own description has its first word in the past there (callRows.ts), and
// says nothing more as it was written.
function titleSays(p: CallPart, words: OutputWords): boolean {
  if (p.left_out > 0) {
    return false;
  }
  if (p.label !== "file") {
    return p.text === words.text || (p.label === "description" && turned(p.text, "past") === words.text);
  }
  return words.file !== undefined && (p.text === words.file || (words.file.includes("/") && p.text.endsWith(`/${words.file}`)));
}

// inputBlocks are the boxes for what a call was given, without what the title
// already says in full. The two sides of an edit share a
// box only when nothing is left out between them: past a gap, the next part may
// belong to another edit.
// Only a change has the two sides: another tool can have a field called "added".
export function inputBlocks(parts: readonly CallPart[], words: OutputWords, kind: CallFact["kind"]): Block[] {
  const blocks: Block[] = [];
  let removedBefore = false;
  for (const p of parts) {
    const sign = kind === "change" ? SIGNS.get(p.label) : undefined;
    if (sign === undefined) {
      removedBefore = false;
      const pieces = piecesOf(p.text, p.tail ?? "", p.left_out);
      if (pieces.length > 0 && !titleSays(p, words)) {
        blocks.push({ label: LABELS.get(p.label) ?? p.label, pieces });
      }
      continue;
    }
    const pieces = piecesOf(signed(sign, p.text), signed(sign, p.tail ?? ""), p.left_out);
    const last = blocks[blocks.length - 1];
    if (p.label === "added" && removedBefore && last !== undefined) {
      last.pieces.push(...pieces);
    } else if (pieces.length > 0) {
      blocks.push({ pieces });
    }
    removedBefore = p.label === "removed" && p.left_out === 0 && pieces.length > 0;
  }
  return blocks;
}

export function resultPieces(result: CallResult): Piece[] {
  return piecesOf(result.head, result.tail, result.left_out);
}
