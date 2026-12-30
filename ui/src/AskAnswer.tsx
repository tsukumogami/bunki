import { useContext, useId, useLayoutEffect, useRef, type ReactNode } from "react";
import { noMore, notSentChanged, notSentGone, notSentNow, quoted, saidOf, SENDING } from "./answerWords";
import type { AskedText, AskState } from "./askStates";
import { MenuOpen } from "./covered";
import { useEscape } from "./escapeKey";
import type { ShownText } from "./types";

export const SEND_ANSWER = "Send the answer";
export const CANCEL = "Cancel";
export const TRY_AGAIN = "Try again";
export const CHOOSE_ANOTHER = "Choose another answer";
export const CHOOSE = "Choose an answer";
export const DISMISS = "Dismiss";
export const NO_UNDO = "The first answer closes the question, and it can't be taken back here.";

// Option is one answer a person may give. key is what bunki-core knows it by; one
// without can't be sent from here, for ownWords because it needs the person's own
// words. reason is why the one who asked gives the option, and rule is what choosing it says about a rule for later.
export interface Option {
  label: ShownText;
  key?: string | undefined;
  ownWords: boolean;
  reason?: string | undefined;
  rule?: string | undefined;
}

// OnAnswer sends an answer to the ask, once.
export type OnAnswer = (identity: string, key: string, label: ShownText) => void;

// notHere says of an option without a button where to give that answer.
export function notHere({ label, ownWords }: Option): string {
  return `"${label.text}" ${ownWords ? "needs your own words" : "can't be sent from here"}. Give that answer in the session that asked.`;
}

// takesAnswers says whether an ask's options stand as buttons: bunki-core said
// that it can hand an answer over, one of them can be sent, and the question is
// still in the list.
export function takesAnswers(state: AskState, options: readonly { key?: string | undefined }[], gone: boolean): boolean {
  return !gone && state.look === "yes" && options.some((o) => o.key !== undefined);
}

// changed says whether a question reads otherwise than when the person picked an
// answer to it. Details that were still being read then may arrive while they're asked
// whether to send it, since they're drawn over the button. "Try again" asks nothing, so
// for that one they count as a change.
function changed(was: AskedText | undefined, now: AskedText, arrived: "arrived may" | "arrived counts"): boolean {
  return was !== undefined && (was.question !== now.question || (now.details !== undefined && was.details !== now.details && (was.details !== undefined || arrived === "arrived counts")));
}

// withdrawn is what the place says of an answer that was picked and can't be sent as it
// stands, since the question left the list, changed, or takes no answer just now. The person
// is then no longer asked whether to send it, so it's what came of the answer.
export function withdrawn(state: AskState, options: readonly Option[], asked: AskedText, gone: boolean): string | undefined {
  const { answer } = state;
  if (answer?.step !== "confirm") {
    return undefined;
  }
  if (gone) {
    return notSentGone(answer.label);
  }
  if (changed(answer.asked, asked, "arrived may")) {
    return notSentChanged(answer.label);
  }
  return takesAnswers(state, options, gone) && options.some((o) => o.key === answer.key) ? undefined : notSentNow(answer.label);
}

// resultRow says whether what came of an ask's answer stands with its buttons in a row
// under it, where a card may put a button of its own.
export function resultRow({ answer }: AskState, gone: boolean): boolean {
  switch (answer?.step) {
    case "done":
      return gone || answer.pressed.result !== "not_known";
    case "confirm":
      return gone;
    default:
      return false;
  }
}

// RING is how far the outline of a button with the focus reaches past it, in pixels.
const RING = 4;

// bringIntoView scrolls the screen to all of el and the outline of the button at its
// end, or to its start when it's taller than the screen. It moves at once, with no glide, and
// not at all when el is in view. A second click may land on a button that this brought under
// the pointer, but every card's guard sees the move and drops it (CardPlace).
function bringIntoView(el: HTMLElement | null): void {
  const screen = el?.closest<HTMLElement>(".main");
  // Most of the tests' pages lay nothing out.
  if (el === null || screen === null || screen === undefined || typeof el.getBoundingClientRect !== "function") {
    return;
  }
  const [its, seen] = [el.getBoundingClientRect(), screen.getBoundingClientRect()];
  const above = its.top - seen.top;
  const below = its.bottom + RING - seen.bottom;
  const by = above < 0 ? above : Math.min(above, Math.max(0, below));
  if (by !== 0) {
    screen.scrollTop += by;
  }
}

interface Props {
  identity: string;
  options: readonly Option[];
  // asked is the question's words as they are now.
  asked: AskedText;
  state: AskState;
  onState: (identity: string, change: Partial<AskState>) => void;
  onAnswer: OnAnswer;
  // gone says the question is no longer in the list, and off that nothing can be
  // sent, the connection to bunki-core being lost.
  gone: boolean;
  off: boolean;
  // commandLine draws a command with its Copy button.
  commandLine: (command: string) => ReactNode;
  // beside is a button of the card's, drawn last in the row under a result (resultRow).
  beside?: ReactNode;
  // writeToIt says that a recorded answer's words say what to do when the session has stopped.
  writeToIt?: boolean | undefined;
}

// AskAnswer is the place under a question where it's answered: a button for
// each option, then the one question whether to send that answer, then what
// came of it. Nothing is sent before the second press, and the page never says
// that a question is answered but from what bunki-core said of the press.
//
// Of an answer that may be recorded, the word stands with the options under it once
// the question was read again. It comes back when a second answer isn't sent after all, or
// is turned down.
//
// A question that changes or goes while the person is asked whether to send the
// answer is another question, so the card says that it wasn't sent and why. Nor is the
// answer to it sent again: "Try again" goes.
//
// A press takes its own button away. A choice puts the focus on Cancel, so an Enter
// that's still down sends nothing, and Cancel or Escape puts it back on the choice.
// Any other press puts it on the place itself, where another Enter presses nothing.
// The choice also brings its confirmation into view, which near the screen's lower edge
// would open below it. Nothing that comes later scrolls.
// Every button here is behind the ask's guard (CardPlace), so the second click of a
// double-click does nothing.
export function AskAnswer({ identity, options, asked, state, onState, onAnswer, gone, off, commandLine, beside, writeToIt }: Props) {
  const id = useId();
  const box = useRef<HTMLDivElement>(null);
  const confirmation = useRef<HTMLDivElement>(null);
  const cancelButton = useRef<HTMLButtonElement>(null);
  // Where the focus goes once a press is drawn: to Cancel, or back to an option.
  const focusNext = useRef<{ cancel: true } | { option: string } | undefined>(undefined);
  const { answer } = state;
  const takes = takesAnswers(state, options, gone);
  const picked = answer === undefined || !takes ? undefined : options.find((o) => o.key === answer.key);
  const to = (change: Partial<AskState>) => {
    box.current?.focus({ preventScroll: true });
    onState(identity, change);
  };
  const choose = (key: string, label: ShownText) => {
    focusNext.current = { cancel: true };
    to({ answer: { step: "confirm", key, label, asked, before: answer?.step === "done" ? answer : undefined } });
  };
  const send = () => {
    if (answer !== undefined) {
      box.current?.focus({ preventScroll: true });
      onAnswer(identity, answer.key, answer.label);
    }
  };

  const confirming = answer?.step === "confirm" ? answer : undefined;
  const stopped = withdrawn(state, options, asked, gone);
  const confirms = confirming !== undefined && stopped === undefined;
  const cancel = () => {
    if (confirming !== undefined) {
      focusNext.current = { option: confirming.key };
      to({ answer: confirming.before });
    }
  };
  // While a menu of the title bar is open, Escape closes that. A list laid over the
  // page takes its Escape before this one hears it (Frame.tsx).
  const menuOpen = useContext(MenuOpen);
  useEscape(confirms && !menuOpen, cancel);
  // A confirmation that's withdrawn, not by a press, takes Cancel and the focus with it.
  const confirmed = useRef(false);
  useLayoutEffect(() => {
    const next = focusNext.current;
    focusNext.current = undefined;
    const tookFocus = confirmed.current && stopped !== undefined;
    confirmed.current = confirms;
    if (next === undefined) {
      if (tookFocus && document.activeElement === document.body) {
        box.current?.focus({ preventScroll: true });
      }
      return;
    }
    const at = "cancel" in next ? cancelButton.current : [...(box.current?.querySelectorAll("button") ?? [])].find((b) => b.getAttribute("data-key") === next.option);
    at?.focus({ preventScroll: true });
    if ("cancel" in next) {
      bringIntoView(confirmation.current);
    }
  });

  const said = answer?.step === "done" ? saidOf(answer.pressed, answer.label, { identity, open: !gone, reread: answer.reread, offered: takes, earlier: answer.before?.label, writeToIt }) : undefined;
  const pressed = answer?.step === "done" ? answer.pressed : undefined;
  // Of an answer that may be recorded, the options come back only once the
  // question was read again, and until then there's nothing to press.
  const unknown = pressed?.result === "not_known" && !gone;
  const reread = answer?.step === "done" && answer.reread === true;
  const again = pressed?.result === "not_recorded" && pressed.tryAgain === true;
  const owed = pressed?.result === "not_recorded" && pressed.reason === "upload_owed";
  // Another answer is offered where the one pressed may be sent again beside it, or never
  // went. After an owed upload, or a refusal that doesn't say what would help, any answer may
  // do, the same one too. After a refusal that names what's wrong, another answer wouldn't help.
  const back = !takes ? DISMISS : owed || stopped !== undefined || said?.choose === true ? CHOOSE : again || pressed?.result === "not_sent" ? CHOOSE_ANOTHER : DISMISS;
  const dismiss = () => {
    const over = pressed !== undefined && noMore(pressed);
    const change: Partial<AskState> = { answer: answer?.before, ...(over && !gone ? { look: "no" } : {}) };
    if (answer?.before !== undefined) {
      to(change);
    } else if (gone) {
      // The card goes with this, so the focus goes where a change of view puts it.
      box.current?.closest<HTMLElement>(".main")?.focus({ preventScroll: true });
      onState(identity, change);
    } else {
      to(change);
      if (over || !takes) {
        // This place goes too, so the focus goes to the question.
        box.current?.closest<HTMLElement>(".ask")?.querySelectorAll("button")[0]?.focus({ preventScroll: true });
      }
    }
  };

  return (
    <div className="ask-answer" ref={box} tabIndex={-1}>
      {/* There before its words are, so a screen reader hears them come. */}
      <div className="ask-said" role="status">
        {answer?.step === "sending" && <p>{SENDING}</p>}
        {stopped !== undefined && <p>{stopped}</p>}
        {said?.lines.map((line, i) => <p key={i}>{line}</p>)}
      </div>
      {said?.command !== undefined && (
        <div className="ask-run">
          <p>{said.lead}</p>
          {commandLine(said.command)}
        </div>
      )}
      {(said !== undefined || stopped !== undefined) && !unknown && (
        <div className="ask-options">
          {again && picked !== undefined && !changed(answer?.asked, asked, "arrived counts") && (
            <button type="button" key="again" disabled={off} onClick={send}>
              {TRY_AGAIN}
            </button>
          )}
          <button type="button" key="dismiss" onClick={dismiss}>
            {back}
          </button>
          {resultRow(state, gone) && beside}
        </div>
      )}
      {confirms && picked !== undefined && (
        <div className="ask-confirm" ref={confirmation} role="group" aria-label={`Answer with ${quoted(picked.label)}?`} aria-describedby={[`${id}-undo`, picked.reason !== undefined && `${id}-reason`, picked.rule !== undefined && `${id}-rule`].filter(Boolean).join(" ")}>
          <p>
            Answer with <strong>{quoted(picked.label)}</strong>? <span id={`${id}-undo`}>{NO_UNDO}</span>
          </p>
          {picked.reason !== undefined && <p className="ask-reason" id={`${id}-reason`}>{picked.reason}</p>}
          {picked.rule !== undefined && <p id={`${id}-rule`}>{picked.rule}</p>}
          <div className="ask-options">
            <button type="button" key="send" className="primary" disabled={off} onClick={send}>
              {SEND_ANSWER}
            </button>
            <button type="button" key="cancel" ref={cancelButton} onClick={cancel}>
              {CANCEL}
            </button>
          </div>
        </div>
      )}
      {takes && (answer === undefined || (unknown && reread)) && (
        <>
          <div className="ask-options">
            {options.map(
              (o) =>
                o.key !== undefined && (
                  <button type="button" key={`option:${o.key}`} data-key={o.key} disabled={off} onClick={() => choose(o.key as string, o.label)}>
                    {o.label.text}
                    {o.label.shortened && " (shortened)"}
                  </button>
                ),
            )}
          </div>
          {options.map((o, i) => o.key === undefined && <p key={i} className="ask-not-here">{notHere(o)}</p>)}
        </>
      )}
      {unknown && reread && (
        <div className="ask-options">
          <button type="button" key="dismiss" onClick={dismiss}>
            {DISMISS}
          </button>
        </div>
      )}
    </div>
  );
}
