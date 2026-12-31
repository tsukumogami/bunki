import { useId, useState } from "react";
import { settles } from "./settle";
import type { HandOff } from "./types";

// waitSentences say what a Waiting task waits on, by kind.
export const waitSentences: Record<HandOff["kind"], string> = {
  permission: "This session is waiting on a permission request.",
  question: "This session is waiting on a question.",
  dialog: "This session is waiting on a dialog.",
};

// reasonSentences say why the page can't answer a permission request.
export const reasonSentences: Record<NonNullable<HandOff["reason"]>, string> = {
  not_held: "bunki didn't receive this request, so the page can't answer it.",
  stood_too_long: "bunki held this request as long as it can and left it to the session, so the page can't answer it now.",
  not_delivered: "Your answer didn't reach the session, and you can't answer from this page now.",
};

// CANT_ANSWER says the page can't answer a question or another dialog.
export const CANT_ANSWER = "The page can't answer it.";

// ATTACH_LEAD comes before the command that attaches a terminal.
export const ATTACH_LEAD = "Answer it in a terminal attached to the session:";

// NO_COMMAND stands in for the command when bunki couldn't build one.
export const NO_COMMAND = "Answer it in the session's own terminal.";

// LOOK_LEAD and LOOK_NO_COMMAND stand in for those two after an answer that
// didn't reach the session: the request may have been answered in a terminal
// already, which bunki-core can't tell.
export const LOOK_LEAD = "A terminal attached to the session shows whether a request is still open:";
export const LOOK_NO_COMMAND = "The session's own terminal shows whether a request is still open.";

export const COPIED = "Copied.";
export const COPY_FAILED = "Couldn't copy. Select the command and copy it.";

// Clipboard is the part of the browser's clipboard the notice uses.
export interface Clipboard {
  writeText: (text: string) => Promise<void>;
}

// browserClipboard is the page's clipboard, when it has one.
export function browserClipboard(): Clipboard | undefined {
  return typeof navigator === "undefined" ? undefined : navigator.clipboard;
}

interface Props {
  notice: HandOff;
  // clipboard is where Copy puts the command; the browser's by default.
  clipboard?: Clipboard | undefined;
  // name is Copy's name to the guard for buttons that move (settle.tsx). A
  // notice that comes anew without one, as in a session just opened, has a new
  // name, so its Copy waits.
  name?: string | undefined;
}

// HandOffNotice tells the person a task waits on something the page can't
// answer, what kind of wait it is, and the command that attaches a terminal
// to the session, with a control that copies it. Without a command it says
// to answer in the task's own terminal and offers nothing to copy. After an
// answer that didn't reach the session it says to look there instead. Every
// string goes in as a text child, which React escapes.
export function HandOffNotice({ notice, clipboard, name }: Props) {
  const [copied, setCopied] = useState<"copied" | "failed" | null>(null);
  const id = useId();
  const kind = notice.kind in waitSentences ? notice.kind : "dialog";
  const reason =
    kind === "permission" && notice.reason !== undefined && notice.reason in reasonSentences
      ? reasonSentences[notice.reason]
      : CANT_ANSWER;
  const look = kind === "permission" && notice.reason === "not_delivered";
  const attach = notice.attach !== undefined && notice.attach !== "" ? notice.attach : undefined;

  const copy = async () => {
    const target = clipboard ?? browserClipboard();
    if (target === undefined || attach === undefined) {
      setCopied("failed");
      return;
    }
    try {
      await target.writeText(attach);
      setCopied("copied");
    } catch {
      setCopied("failed");
    }
  };

  return (
    <section className="hand-off" aria-label="Waiting on you">
      <p className="label">{waitSentences[kind]}</p>
      <p>{reason}</p>
      {attach === undefined ? (
        <p>{look ? LOOK_NO_COMMAND : NO_COMMAND}</p>
      ) : (
        <>
          <p>{look ? LOOK_LEAD : ATTACH_LEAD}</p>
          <div className="attach">
            <code>{attach}</code>
            <button type="button" onClick={() => void copy()} {...settles(name ?? `copy:${id}`)}>
              Copy
            </button>
          </div>
          {copied !== null && (
            <p className="notice" role="status">
              {copied === "copied" ? COPIED : COPY_FAILED}
            </p>
          )}
        </>
      )}
    </section>
  );
}
