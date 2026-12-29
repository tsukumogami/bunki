import { useEffect, useRef, useState, useSyncExternalStore, type FormEvent } from "react";
import { sendMessage, withdrawHeld, type Declined, type Fetch, type SendMode, type SendResult } from "./api";
import { Drafts, warningsWith } from "./drafts";
import type { Held, Mark } from "./types";

// Notice is what the box shows about the last send.
export type Notice =
  | { kind: "sent"; text: string; declined: Declined[]; requestDeclined?: boolean }
  | { kind: "held"; busy: boolean }
  | { kind: "refused"; sentence: string; detail: string; mayHaveArrived?: boolean }
  | { kind: "unreadable"; sentence: string }
  | { kind: "not-sent" }
  | { kind: "withdraw-failed" };

// mayHaveArrived says whether a warning leaves it open that niwa has the
// message already, so sending the text again could deliver it twice.
function mayHaveArrived(n: Notice): boolean {
  return n.kind === "unreadable" || (n.kind === "refused" && n.mayHaveArrived === true);
}

// refused is a refusal's notice, with the flag only when it's set.
export function refused(sentence: string, detail: string, arrived: boolean | undefined): Notice {
  return arrived === true ? { kind: "refused", sentence, detail, mayHaveArrived: true } : { kind: "refused", sentence, detail };
}

// sameSentence says whether two warnings show the same sentence.
function sameSentence(a: Notice, b: Notice): boolean {
  return "sentence" in a && "sentence" in b && a.sentence === b.sentence;
}

// besides is earlier without the warnings next says again. niwa's explanation
// can differ between two tries with one sentence; the last try's is shown,
// since the same sentence twice would read as two messages.
export function besides(earlier: readonly Notice[], next: Notice): Notice[] {
  return earlier.filter((w) => !sameSentence(w, next));
}

// The sentences about holding a message.
export const HELD_BUSY = "The session is still working, so bunki is holding this message and sends it when the turn ends.";
export const HELD_CHOSEN = "bunki sends this message when the session's turn ends.";
export const WITHDRAW_FAILED = "bunki couldn't withdraw the held message.";

// REQUEST_DECLINED is the sent notice's sentence when the message declined
// the permission request bunki held for the task.
export const REQUEST_DECLINED = "The permission request was declined by this message.";

// canSend says whether Send is enabled: not while a send is running, not
// for a box that's empty or holds only whitespace, not while the connection
// to bunki is lost, and not for a task that can't take messages.
export function canSend(text: string, sending: boolean, lost = false, blocked = false): boolean {
  return !sending && !lost && !blocked && text.trim() !== "";
}

// WAITING_WARNING is the message box's warning for a task marked Waiting:
// delivering a message now would decline the request, question or dialog
// the session is stopped on.
export const WAITING_WARNING = "The session is waiting on you. Sending now would decline what it's waiting on.";

// What the box says while a card under it waits for an answer: where the
// answer goes, and, for a question and where that choice shows, what Decline
// and send does to it.
export const ANSWER_BELOW = "To answer, use the card below.";
export const DECLINE_TURNS_DOWN = "Decline and send turns the question down.";

// sendMode is how the box sends: while the task is marked Working or
// Waiting the person chooses between holding the message for the turn's end
// and sending it at once, which interrupts a Working task and declines what
// a Waiting task waits on, without interrupting; otherwise it goes now.
export function sendMode(mark: Mark | undefined, choice: "hold" | "interrupt"): SendMode {
  if (mark === "waiting") {
    return choice === "interrupt" ? "decline" : "hold";
  }
  return mark === "working" ? choice : "now";
}

// choiceAfterSend is the send choice once a send has answered. Interrupting
// is the exception, so a message that left the box, delivered or held, puts
// the choice back on holding; an answer that keeps the text keeps the choice
// with it, so a retry goes the way the person chose while the mark stays the
// same (MessageBox puts it back once the mark changes).
export function choiceAfterSend(choice: "hold" | "interrupt", r: SendResult): "hold" | "interrupt" {
  return r.result === "delivered" || r.result === "held" ? "hold" : choice;
}

// afterSend is the box's text and notice once a send of text in mode has
// answered. A delivery or a held message clears the box; every other answer
// keeps the text, so nothing typed is lost. A refused credential returns
// null: the page then asks for the link instead.
export function afterSend(text: string, r: SendResult, mode: SendMode = "now"): { text: string; notice: Notice } | null {
  switch (r.result) {
    case "delivered":
      return {
        text: "",
        notice: r.requestDeclined
          ? { kind: "sent", text, declined: r.declined, requestDeclined: true }
          : { kind: "sent", text, declined: r.declined },
      };
    case "held":
      return { text: "", notice: { kind: "held", busy: mode !== "hold" } };
    case "refused":
      return { text, notice: refused(r.sentence, r.detail, r.mayHaveArrived) };
    case "unreadable":
      return { text, notice: { kind: "unreadable", sentence: r.sentence } };
    case "not-sent":
      return { text, notice: { kind: "not-sent" } };
    case "credential":
      return null;
  }
}

// withText puts text taken back from a held message into the box, after
// what the box already holds.
export function withText(current: string, text: string): string {
  if (text === "") {
    return current;
  }
  return current.trim() === "" ? text : `${current}\n\n${text}`;
}

// withoutSent is what the box keeps of its text once sent has left it, when
// more was put after it during the send, as withText does.
function withoutSent(current: string, sent: string): string {
  const before = `${sent}\n\n`;
  return current.startsWith(before) ? current.slice(before.length) : current;
}

// heldKey names one state of one held message, so the box handles a
// delivered or returned message once. A returned one that other text joined
// keeps its created time and may keep its last attempt, but has a new id.
function heldKey(taskId: string, h: Held): string {
  return `${taskId} ${h.id} ${h.state} ${h.created} ${h.last_attempt ?? ""}`;
}

interface Props {
  taskId: string;
  fetchFn: Fetch;
  onRefused?: (() => void) | undefined;
  // mark is the task's mark from the latest list.
  mark?: Mark | undefined;
  // held is the task's held message from the latest list.
  held?: Held | undefined;
  // onChanged is called once a message is held or a held one removed, or a
  // delivered message declined the task's permission request, so the list
  // and the conversation are read again and the request's card goes at once
  // rather than at the next timed read.
  onChanged?: (() => void) | undefined;
  // lost says the last task-list read got no answer; nothing is sent then.
  lost?: boolean | undefined;
  // blocked is the sentence for why the task can't take messages any more,
  // or null when it can. The box stays, read-only, with the sentence in
  // place of Send; the held strip's Withdraw still works.
  blocked?: string | null | undefined;
  // gone says the session was removed; blocked is then its sentence, which
  // stands alone unless the box holds a text, which stays to be copied.
  gone?: boolean | undefined;
  // waits is what a card under the box waits for the person to answer.
  waits?: "question" | "permission" | undefined;
  // drafts keeps the box's text while the person is elsewhere; without it
  // the text goes with the box.
  drafts?: Drafts | undefined;
}

// MessageBox sends a message to the selected task, or holds it for the
// turn's end, and shows the task's held message above the box.
export function MessageBox({ taskId, fetchFn, onRefused, mark, held, onChanged, lost = false, blocked = null, gone = false, waits, drafts: kept }: Props) {
  const [own] = useState(() => new Drafts());
  const drafts = kept ?? own;
  const draft = () => drafts.get(taskId);
  const { text, sending, warnings } = useSyncExternalStore(drafts.subscribe, draft, draft);
  const [withdrawing, setWithdrawing] = useState(false);
  // notice is about something that left the box or couldn't be withdrawn. It
  // goes when the person leaves; what's about the text is in the draft's warnings.
  const [notice, setNotice] = useState<Notice | null>(null);
  const [choice, setChoice] = useState<"hold" | "interrupt">("hold");
  // A choice is made under one mark: the same radio interrupts a Working
  // task and declines what a Waiting one waits on. Once the mark changes, an
  // unsent choice goes back to holding, in the same draw, so no send can go
  // the other way in between. A lost connection reads as unknown, so it puts
  // the choice back too.
  const [choiceMark, setChoiceMark] = useState(mark);
  if (choiceMark !== mark) {
    setChoiceMark(mark);
    setChoice("hold");
  }
  const handled = useRef(new Set<string>());

  // A delivered message is shown once and its notice cleared; a returned
  // one comes back to the box with its sentence, and is taken back. handled
  // goes with the view, so a box opened again before the answer is in can ask
  // for the same message again. For a returned one, only the answer that
  // carries the text changes the draft; a request that finds nothing, or
  // fails, shows nothing.
  useEffect(() => {
    if (held === undefined || (held.state !== "delivered" && held.state !== "returned")) {
      return;
    }
    const key = heldKey(taskId, held);
    if (handled.current.has(key)) {
      return;
    }
    handled.current.add(key);
    if (held.state === "delivered") {
      drafts.change(taskId, (d) => ({ heldWarnings: warningsWith(d.heldWarnings, held.text).rest }));
    }
    void (async () => {
      const r = await withdrawHeld(fetchFn, taskId, held.id);
      if (!r.ok && r.reason === "credential") {
        onRefused?.();
        return;
      }
      if (held.state === "delivered") {
        setNotice({ kind: "sent", text: held.text, declined: held.declined });
      } else if (r.ok) {
        const why = refused(held.sentence ?? "", held.detail ?? "", held.may_have_arrived);
        drafts.change(taskId, (d) => {
          const { its, rest } = warningsWith(d.heldWarnings, r.text);
          return {
            text: withText(d.text, r.text),
            warnings: [...d.warnings, ...besides(its, why), why],
            heldWarnings: rest,
          };
        });
        setNotice(null);
      }
      onChanged?.();
    })();
  }, [taskId, held, fetchFn, onRefused, onChanged, drafts]);

  const mode = sendMode(mark, choice);
  const isBlocked = blocked !== null;

  const send = async (e: FormEvent) => {
    e.preventDefault();
    if (!canSend(text, sending, lost, isBlocked)) {
      return;
    }
    const sent = text;
    // A warning that the message may have arrived holds for this try too, so
    // it stays with the text, in the box or held, until that's delivered.
    const stay = warnings.filter(mayHaveArrived);
    drafts.change(taskId, () => ({ sending: true, warnings: stay }));
    setNotice(null);
    const r = await sendMessage(fetchFn, taskId, sent, mode);
    const next = afterSend(sent, r, mode);
    if (next === null) {
      drafts.change(taskId, () => ({ sending: false }));
      onRefused?.();
      return;
    }
    // A delivery clears only what was sent; text typed, or taken back, while
    // it ran stays.
    const left = r.result === "delivered" || r.result === "held";
    // A failed send's notice is a warning only while there's text to warn about.
    const warns = !left && drafts.get(taskId).text.trim() !== "";
    // Of the warnings only those that went through this send make way for the
    // same sentence: one that came with other text meanwhile is about that.
    drafts.change(taskId, (d) => ({
      sending: false,
      text: d.text === sent ? next.text : left ? withoutSent(d.text, sent) : d.text,
      warnings: warns
        ? [...d.warnings.filter((w) => !stay.includes(w) || !sameSentence(w, next.notice)), next.notice]
        : d.warnings.filter((w) => !stay.includes(w)),
      heldWarnings: r.result === "held" ? [...d.heldWarnings, ...stay.map((warning) => ({ text: sent, warning }))] : d.heldWarnings,
    }));
    if (!warns) {
      setNotice(next.notice);
    }
    setChoice((current) => choiceAfterSend(current, r));
    if (r.result === "held" || (r.result === "delivered" && r.requestDeclined === true)) {
      onChanged?.();
    }
  };

  const withdraw = async (message: string) => {
    setWithdrawing(true);
    const r = await withdrawHeld(fetchFn, taskId, message);
    setWithdrawing(false);
    if (r.ok) {
      drafts.change(taskId, (d) => {
        const { its, rest } = warningsWith(d.heldWarnings, r.text);
        return { text: withText(d.text, r.text), warnings: [...d.warnings, ...its], heldWarnings: rest };
      });
      setNotice(null);
      onChanged?.();
    } else if (r.reason === "credential") {
      onRefused?.();
    } else if (r.reason !== "gone") {
      setNotice({ kind: "withdraw-failed" });
    }
  };

  if (gone && text === "") {
    // A standing state, not news, so no role="alert".
    return <p className="cannot-message">{blocked}</p>;
  }
  return (
    <>
      {held !== undefined && <HeldView held={held} withdrawing={withdrawing} onWithdraw={() => void withdraw(held.id)} />}
      <form className="message-box" onSubmit={(e) => void send(e)}>
        <label className="label" htmlFor="message-text">
          Message
        </label>
        <textarea
          id="message-text"
          value={text}
          readOnly={isBlocked}
          aria-disabled={isBlocked ? "true" : undefined}
          onChange={(e) => {
            const typed = e.target.value;
            // Emptying the box drops its warnings.
            drafts.change(taskId, (d) => ({ text: typed, warnings: typed.trim() === "" ? [] : d.warnings }));
          }}
          rows={3}
        />
        {mark === "waiting" && !isBlocked && (
          <fieldset className="send-mode waiting" disabled={lost}>
            <legend>{WAITING_WARNING}</legend>
            <label>
              <input
                type="radio"
                name="send-mode"
                value="hold"
                checked={choice === "hold"}
                onChange={() => setChoice("hold")}
              />{" "}
              Send when the turn ends
            </label>
            <label>
              <input
                type="radio"
                name="send-mode"
                value="interrupt"
                checked={choice === "interrupt"}
                onChange={() => setChoice("interrupt")}
              />{" "}
              Decline and send
            </label>
          </fieldset>
        )}
        {mark === "working" && !isBlocked && (
          <fieldset className="send-mode" disabled={lost}>
            <legend>The session is working</legend>
            <label>
              <input
                type="radio"
                name="send-mode"
                value="hold"
                checked={choice === "hold"}
                onChange={() => setChoice("hold")}
              />{" "}
              Send when the turn ends
            </label>
            <label>
              <input
                type="radio"
                name="send-mode"
                value="interrupt"
                checked={choice === "interrupt"}
                onChange={() => setChoice("interrupt")}
              />{" "}
              Interrupt and send
            </label>
          </fieldset>
        )}
        {isBlocked ? (
          <p className="notice refused cannot-message" role="alert">
            {blocked}
          </p>
        ) : (
          <button type="submit" disabled={!canSend(text, sending, lost)}>
            {sending ? "Sending..." : "Send"}
          </button>
        )}
        {/* Under Send, so it can't push Send from under the pointer. */}
        {waits !== undefined && !isBlocked && (
          <p className="answer-below">{waits === "question" && mark === "waiting" ? `${ANSWER_BELOW} ${DECLINE_TURNS_DOWN}` : ANSWER_BELOW}</p>
        )}
        {warnings.map((w, i) => (
          <NoticeView key={i} notice={w} shown={isBlocked ? blocked : null} />
        ))}
        {notice !== null && <NoticeView notice={notice} shown={isBlocked ? blocked : null} />}
      </form>
    </>
  );
}

// HeldView shows a held message waiting or being sent, under the
// conversation's last item. Its text is a text child, which React escapes.
export function HeldView({
  held,
  withdrawing,
  onWithdraw,
}: {
  held: Held;
  withdrawing: boolean;
  onWithdraw: () => void;
}) {
  if (held.state !== "waiting" && held.state !== "sending") {
    return null;
  }
  return (
    <div className="held" role="status">
      <p className="label">{held.state === "sending" ? "Sending now" : "Waiting to be sent when the turn ends"}</p>
      <p className="text">{held.text}</p>
      {held.state === "waiting" && (
        <button type="button" disabled={withdrawing} onClick={onWithdraw}>
          Withdraw
        </button>
      )}
    </div>
  );
}

// NoticeView shows a notice. niwa's detail and the sent text are text
// children, which React escapes. shown is a sentence the box already shows
// in place of Send: a refusal that names the session gone is followed by a
// list read that marks it so, with the same sentence, and the notice then
// keeps only niwa's detail, so the sentence shows once.
export function NoticeView({ notice, shown = null }: { notice: Notice; shown?: string | null }) {
  switch (notice.kind) {
    case "sent":
      return (
        <div className="notice sent" role="status">
          <p>Sent: {notice.text}</p>
          {notice.requestDeclined === true && <p className="request-declined">{REQUEST_DECLINED}</p>}
          {notice.declined.length > 0 && (
            <ul className="declined">
              {notice.declined.map((d, i) => (
                <li key={i}>
                  niwa declined a call to {d.tool}
                  {d.label !== "" && <> ({d.label})</>}
                </li>
              ))}
            </ul>
          )}
        </div>
      );
    case "held":
      return (
        <p className="notice held-notice" role="status">
          {notice.busy ? HELD_BUSY : HELD_CHOSEN}
        </p>
      );
    case "refused":
      if (notice.sentence === shown && notice.detail === "") {
        return null;
      }
      return (
        <div className="notice refused" role="alert">
          {notice.sentence !== shown && <p>{notice.sentence}</p>}
          {notice.detail !== "" && <p className="detail">{notice.detail}</p>}
        </div>
      );
    case "unreadable":
      return (
        <p className="notice unreadable" role="alert">
          {notice.sentence}
        </p>
      );
    case "not-sent":
      return (
        <p className="notice" role="alert">
          bunki didn't send this message.
        </p>
      );
    case "withdraw-failed":
      return (
        <p className="notice" role="alert">
          {WITHDRAW_FAILED}
        </p>
      );
  }
}
