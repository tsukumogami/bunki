import { useEffect, useRef, useState, useSyncExternalStore, type FormEvent } from "react";
import { sendMessage, withdrawHeld, type Declined, type Fetch, type SendMode, type SendResult } from "./api";
import { Drafts } from "./drafts";
import type { Held, Mark } from "./types";

// Notice is what the box shows about the last send.
export type Notice =
  | { kind: "sent"; text: string; declined: Declined[]; requestDeclined?: boolean }
  | { kind: "held"; busy: boolean }
  | { kind: "refused"; sentence: string; detail: string }
  | { kind: "unreadable"; sentence: string }
  | { kind: "not-sent" }
  | { kind: "withdraw-failed" };

// The sentences about holding a message.
export const HELD_BUSY = "The session was still working, so bunki is holding this message and sends it when the turn ends.";
export const HELD_CHOSEN = "bunki sends this message when the session's turn ends.";
// The same two while the session's status can't be read. bunki then doesn't send
// the message by itself, and for a session that keeps no status it never will, so
// neither promises anything.
export const HELD_BUSY_UNKNOWN = "The session was still working, so bunki is holding this message.";
export const HELD_CHOSEN_UNKNOWN = "bunki is holding this message.";
// HELD_UNKNOWN is why a held message waits while the session's status can't be
// read, and what sending it all the same may do.
export const HELD_UNKNOWN =
  "bunki can't tell what the session is doing, so it's holding this message. Sending it now declines anything the session is waiting on.";
// HELD_ELSEWHERE is what the rail says of a message held for a session it has no
// row for, or whose row says it's gone. bunki may know what that session does and
// send the message, or not, so it says neither.
export const HELD_ELSEWHERE = "bunki is holding this message for this session.";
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
      return { text, notice: { kind: "refused", sentence: r.sentence, detail: r.detail } };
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
  // drafts keeps the box's text while the person is elsewhere; without it
  // the text goes with the box.
  drafts?: Drafts | undefined;
}

// MessageBox sends a message to the selected task, or holds it for the
// turn's end, and shows the task's held message above the box.
export function MessageBox({ taskId, fetchFn, onRefused, mark, held, onChanged, lost = false, blocked = null, drafts: kept }: Props) {
  const [own] = useState(() => new Drafts());
  const drafts = kept ?? own;
  const draft = () => drafts.get(taskId);
  const { text, sending, warnings } = useSyncExternalStore(drafts.subscribe, draft, draft);
  // withdrawing is set while a held message is taken out. One that's to be sent
  // counts as sending from the start, in the draft, so that a box opened again
  // meanwhile doesn't send its text beside it.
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
    void (async () => {
      const r = await withdrawHeld(fetchFn, taskId, held.id);
      if (!r.ok && r.reason === "credential") {
        onRefused?.();
        return;
      }
      if (held.state === "delivered") {
        setNotice({ kind: "sent", text: held.text, declined: held.declined });
      } else if (r.ok) {
        drafts.change(taskId, (d) => ({
          text: withText(d.text, r.text),
          warnings: [...d.warnings, { kind: "refused", sentence: held.sentence ?? "", detail: held.detail ?? "" }],
        }));
        setNotice(null);
      }
      onChanged?.();
    })();
  }, [taskId, held, fetchFn, onRefused, onChanged, drafts]);

  const mode = sendMode(mark, choice);
  const isBlocked = blocked !== null;

  const send = async (e: FormEvent) => {
    e.preventDefault();
    if (canSend(text, sending, lost, isBlocked)) {
      await deliver(text, mode);
    }
  };

  // deliver sends sent, which the box's text is or begins with.
  const deliver = async (sent: string, mode: SendMode) => {
    drafts.change(taskId, () => ({ sending: true, warnings: [] }));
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
    drafts.change(taskId, (d) => ({
      sending: false,
      text: d.text === sent ? next.text : left ? withoutSent(d.text, sent) : d.text,
      warnings: warns ? [...d.warnings, next.notice] : d.warnings,
    }));
    if (!warns) {
      setNotice(next.notice);
    }
    setChoice((current) => choiceAfterSend(current, r));
    if (r.result === "held" || (r.result === "delivered" && r.requestDeclined === true)) {
      onChanged?.();
    }
  };

  const withdraw = async (message: string, thenSend: boolean) => {
    if (thenSend) {
      if (draft().sending) {
        return;
      }
      drafts.change(taskId, () => ({ sending: true }));
    }
    setWithdrawing(true);
    const r = await withdrawHeld(fetchFn, taskId, message);
    setWithdrawing(false);
    if (thenSend && !r.ok) {
      drafts.change(taskId, () => ({ sending: false }));
    }
    if (r.ok) {
      // One to be sent goes ahead of what the box holds, which stays there.
      drafts.change(taskId, (d) => ({ text: thenSend ? withText(r.text, d.text.trim() === "" ? "" : d.text) : withText(d.text, r.text) }));
      setNotice(null);
      if (thenSend) {
        await deliver(r.text, "now");
      }
      onChanged?.();
    } else if (r.reason === "credential") {
      onRefused?.();
    } else if (r.reason !== "gone") {
      setNotice({ kind: "withdraw-failed" });
    }
  };

  return (
    <>
      {held !== undefined && (
        <HeldView
          held={held}
          withdrawing={withdrawing}
          sending={sending}
          unknown={mark === "unknown"}
          onWithdraw={() => void withdraw(held.id, false)}
          onSend={mark === "unknown" && !lost && !isBlocked ? () => void withdraw(held.id, true) : undefined}
        />
      )}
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
        {warnings.map((w, i) => (
          <NoticeView key={i} notice={w} shown={isBlocked ? blocked : null} />
        ))}
        {notice !== null && <NoticeView notice={notice} shown={isBlocked ? blocked : null} unknown={mark === "unknown"} />}
      </form>
    </>
  );
}

// HeldView shows a held message waiting or being sent, under the
// conversation's last item. Its text is a text child, which React escapes.
// unknown says bunki can't tell what the session is doing, so the message doesn't
// go at the turn's end. onSend is given while the person can send it all the same,
// and sending while another message of the box's is on its way.
export function HeldView({
  held,
  withdrawing,
  sending = false,
  unknown = false,
  onWithdraw,
  onSend,
}: {
  held: Held;
  withdrawing: boolean;
  sending?: boolean;
  unknown?: boolean;
  onWithdraw: () => void;
  onSend?: (() => void) | undefined;
}) {
  if (held.state !== "waiting" && held.state !== "sending") {
    return null;
  }
  return (
    <div className="held" role="status">
      <p className="label">
        {held.state === "sending"
          ? "Sending now"
          : onSend !== undefined
            ? HELD_UNKNOWN
            : unknown
              ? "Waiting to be sent"
              : "Waiting to be sent when the turn ends"}
      </p>
      <p className="text">{held.text}</p>
      {held.state === "waiting" && onSend !== undefined && (
        <button type="button" disabled={withdrawing || sending} onClick={onSend}>
          Send anyway
        </button>
      )}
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
// keeps only niwa's detail, so the sentence shows once. unknown says the
// session's status can't be read now, which a held notice goes by for as long as
// it stands, and not by the status at the send.
export function NoticeView({ notice, shown = null, unknown = false }: { notice: Notice; shown?: string | null; unknown?: boolean }) {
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
          {unknown ? (notice.busy ? HELD_BUSY_UNKNOWN : HELD_CHOSEN_UNKNOWN) : notice.busy ? HELD_BUSY : HELD_CHOSEN}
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
