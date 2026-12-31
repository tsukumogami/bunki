import type { Pressed } from "./answerPress";
import { whole } from "./needContent";
import type { ShownText } from "./types";

// What a question's card says once an answer was pressed. The card says that a
// question is answered only from what bunki-core said of the press, never because
// the question left the list. A machine's name or a command that isn't there may
// be one koto named and bunki doesn't show, so no sentence says that koto named
// none. In place of a command that isn't there stands the one koto usually
// gives. That one may not be what's needed, as when two copies of a session differ, so
// the line before it says that its own output tells what to do.

export const SENDING = "Sending the answer. This can take a minute and a half.";

// Said is what the card says: its sentences, and the line before a command when
// there's one to run. choose says that the sentences ask the person to choose an answer again.
export interface Said {
  lines: string[];
  lead?: string;
  command?: string;
  choose?: true;
}

// Asked is what the sentences need to know of the question: its identity, whether
// it's still in the list, whether it was read again since the press, whether its
// options are offered under the sentence, an earlier answer to it that may be recorded, and
// whether to say what to do when the session that asked has stopped.
export interface Asked {
  identity: string;
  open: boolean;
  reread?: boolean | undefined;
  offered?: boolean | undefined;
  earlier?: ShownText | undefined;
  writeToIt?: boolean | undefined;
}

// quoted is an answer's label as a sentence names it, whole when it's there.
export const quoted = (t: ShownText) => `"${whole(t)}"${t.shortened && t.full_text === undefined ? " (shortened)" : ""}`;

// PENDING is what a person types to answer in the session that asked.
export const PENDING = "/shirabe:pending";

// WRITE_TO_IT ends as the row of a Stuck session does (STUCK_ADVICE in rowSentences.ts).
export const WRITE_TO_IT = "If the session that asked has stopped, write to it to get it going.";

const IN_SESSION = "Answer in the session that asked.";
const STAYS_OPEN = "The question stays open.";
// CHOOSE_AGAIN and IF_RUNNING are what a person can do after a refusal that says nothing of
// what would help, one that this page doesn't know included.
const CHOOSE_AGAIN = "You can choose an answer again, or answer in the session that asked if it's still running.";
const IF_RUNNING = "Answer in the session that asked if it's still running.";
const NEW_HOME = "koto session new-home-id";

// USUAL stands before the command koto usually gives, when the reply has none.
export const USUAL = "bunki has no command from koto that it can show. This is the usual one. If it doesn't work, what it prints says what to do:";

// flush is koto's usual command for an upload that's owed. An identity is the
// asking session's name, a slash and a number, and only a plain name goes into a
// line that's there to be pasted into a terminal.
function flush(identity: string): string | undefined {
  const session = identity.slice(0, Math.max(0, identity.lastIndexOf("/")));
  return /^[A-Za-z0-9_][A-Za-z0-9_.~-]*$/.test(session) ? `koto session flush ${session}` : undefined;
}

// toRun is the command of a reply, or else the usual one, with the line before it.
function toRun(command: string | undefined, lead: string, usual: string | undefined): Pick<Said, "lead" | "command"> {
  if (command !== undefined) {
    return { lead, command };
  }
  return usual === undefined ? {} : { lead: USUAL, command: usual };
}

// notSentGone and notSentChanged are for a question that left the list, or
// changed, while the person was asked whether to send the answer label. They name it, since
// an earlier answer to the question may have been sent.
export const notSentGone = (label: ShownText) => `Your answer ${quoted(label)} wasn't sent. The question is no longer in the list.`;
export const notSentChanged = (label: ShownText) => `Your answer ${quoted(label)} wasn't sent. The question changed before you sent it.`;
// notSentNow is for the time bunki-core offers no key for the answer, as while it reads the
// question's details again, and for a press before which it couldn't read the question, or
// where the session that asked runs.
export const notSentNow = (label: ShownText) => `Your answer ${quoted(label)} wasn't sent. bunki can't send it just now.`;

// settledBy says whether what came of a press shows that the question is no
// longer open.
export function settledBy(p: Pressed): boolean {
  return p.result === "recorded" || p.result === "answered" || (p.result === "not_recorded" && (p.reason === "other_answer" || p.reason === "closed"));
}

// noMore says that bunki can't take an answer to the question at all, so the
// options don't come back after it. After copied_home it could once the machine is mended,
// but the question is only looked at again when the window comes back to its workspace.
export function noMore(p: Pressed): boolean {
  return p.result === "not_recorded" && ["update_koto", "passed_on", "settings", "elsewhere", "store_mismatch", "copied_home", "not_taken"].includes(p.reason ?? "");
}

// saidOf puts what came of a press into sentences. label is the answer that was
// pressed, which every sentence names that has "Try again" under it.
export function saidOf(p: Pressed, label: ShownText, { identity, open, reread, offered, earlier, writeToIt }: Asked): Said {
  const yours = `Your answer ${quoted(label)}`;
  const stays = open ? [STAYS_OPEN] : [];
  switch (p.result) {
    case "recorded": {
      const lines = [`You answered ${quoted(label)}.`, ...(writeToIt === true ? [WRITE_TO_IT] : []), "If you change your mind, say so in the session that asked."];
      if (p.notUploaded !== true) {
        return { lines: [...lines, ...(p.uploadUnknown === true ? ["bunki can't tell whether the answer was uploaded."] : [])] };
      }
      return { lines: [...lines, "It's recorded on this computer, but not uploaded."], ...toRun(p.command, "To upload it, run this:", flush(identity)) };
    }
    case "answered":
      return { lines: [p.reason === "closed" ? "This question was closed without an answer." : p.answer === undefined ? "This question was already answered." : `This question was already answered: ${quoted(p.answer)}.`, "Nothing was sent."] };
    case "not_known": {
      const may = `${earlier === undefined ? "Your first" : "Either"} answer may still count`;
      return { lines: [`bunki can't tell whether your answer ${quoted(label)} was recorded${earlier === undefined ? "" : `, nor your earlier answer ${quoted(earlier)}`}.`, !open ? "The question is no longer in the list. The session that asked can say what stands." : reread === true ? `The question still shows as open${offered === true ? `, so you can answer it again. ${may}.` : `. ${may}: the session that asked can say what stands.`}` : "bunki is reading the question again."] };
    }
    case "not_sent":
      switch (p.why) {
        case "gone":
          return { lines: ["Nothing was sent. This question, or this answer to it, isn't there any more."] };
        case "pressing":
          return { lines: ["Another answer to this question was already being sent, so this one wasn't."] };
        default:
          return { lines: ["Nothing was sent. bunki couldn't take the answer just then."] };
      }
    case "credential":
      return { lines: [] };
  }
  switch (p.reason) {
    case "not_checked":
      return { lines: [notSentNow(label)] };
    case "update_koto":
      return { lines: ["Nothing was sent. Answering here needs a newer koto.", IN_SESSION] };
    case "passed_on":
      return { lines: ["Nothing was sent. The question waits on someone else now."] };
    case "settings":
      return { lines: ["Nothing was sent. bunki can't use the settings of the session that asked.", IN_SESSION] };
    case "elsewhere":
      return { lines: [`${yours} wasn't recorded. The session that asked runs on ${p.machine ?? "another machine"}.`, `Answer it on that machine: type ${PENDING} in the session that asked.`] };
    case "store_mismatch":
      return { lines: [`${yours} wasn't recorded. The session that asked is kept in a different store from the one its settings name.`, IN_SESSION] };
    case "upload_owed":
      return {
        lines: [`${yours} wasn't recorded. koto has something from earlier to upload first. Once that's done, answer again.`],
        ...toRun(p.command, "Run this first:", flush(identity)),
      };
    case "unreachable":
      return { lines: [`${yours} wasn't recorded. koto couldn't reach the store that keeps the session.`] };
    case "timeout":
      return { lines: [`${yours} wasn't recorded. The store that keeps the session didn't answer in time.`] };
    case "throttled":
      return { lines: [`${yours} wasn't recorded. The store that keeps the session is taking too many requests.`] };
    case "denied":
      return { lines: [`${yours} wasn't recorded. The store that keeps the session refused this machine.`, "Check this machine's access to the store.", ...stays] };
    case "unreadable":
      return { lines: [`${yours} wasn't recorded. koto couldn't tell where the session that asked is kept.`, ...stays, ...(open ? [IF_RUNNING] : [])] };
    case "copied_home":
      return {
        lines: [`${yours} wasn't recorded. This machine's koto folder is a copy of another machine's.`, "Answer where the session that asked runs."],
        ...toRun(p.command, "To mend this machine, run this:", NEW_HOME),
      };
    case "other_answer":
      return { lines: [`${yours} wasn't recorded. ${p.answer === undefined ? "Another answer stands." : `Another answer stands: ${quoted(p.answer)}.`}`] };
    case "closed":
      return { lines: [`${yours} wasn't recorded. The question was closed without an answer.`] };
    case "not_taken":
      return { lines: [`${yours} wasn't recorded. koto takes no answer to this question any more, and doesn't say why.`] };
    default:
      return { lines: [`${yours} wasn't recorded. koto didn't take it.`, ...stays, ...(!open ? [] : [offered === true ? CHOOSE_AGAIN : IF_RUNNING])], ...(offered === true ? { choose: true } : {}) };
  }
}
