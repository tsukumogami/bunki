import { useContext, useEffect, useId, useRef, useState, useSyncExternalStore, type FormEvent } from "react";
import { sendMessage, withdrawHeld, type Declined, type Fetch, type SendMode, type SendResult } from "./api";
import { Left } from "./conversationOrder";
import { Icon } from "./Icon";
import { settles } from "./settle";
import { Drafts, warningsWith } from "./drafts";
import type { Held, Mark } from "./types";

// Notice is what the box shows about the last send.
export type Notice =
  | { kind: "sent"; text: string; declined: Declined[]; requestDeclined?: boolean }
  // A message that should have gone at once and is held instead: waits says
  // the session waits on the person, rather than works.
  | { kind: "held"; waits: boolean }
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

// Why a message that should have gone at once is held.
export const HELD_BUSY = "The session is still working, so bunki is holding this message and sends it when the turn ends.";
export const HELD_WAITS = "The session is waiting on you, so bunki is holding this message and sends it when the turn ends.";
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

// The line under the field: when a message goes. GOES_THEN takes the place of
// the first two where they don't fit, beside the button that sends at once or
// without it.
export const WORKS = "It's working. Your message goes when this turn ends.";
export const WAITS = "It's waiting on you. Your message goes when this turn ends.";
export const GOES_THEN = "Goes when this turn ends.";

// What declining does, in the description of the button that does it.
export const TURNS_DOWN = "Sending turns the question down.";
export const DECLINES_REQUEST = "Sending declines the request.";
export const DECLINES = "Sending declines what it's waiting on.";

// Turn is what a message has to wait for: the session's work, or the person's
// answer. An open card says it waits before the list's next read does. null
// means a message goes at once.
type Turn = "working" | "waiting" | null;

function turnOf(mark: Mark | undefined, waits: "question" | "permission" | undefined): Turn {
  if (mark === "waiting" || waits !== undefined) {
    return "waiting";
  }
  return mark === "working" ? "working" : null;
}

// sendMode is how a message goes. While the session works or waits the arrow
// holds it for the turn's end. The button beside the line sends it at once,
// which interrupts a session that works and declines what one waits on.
export function sendMode(turn: Turn, atOnce: boolean): SendMode {
  if (turn === null) {
    return "now";
  }
  return !atOnce ? "hold" : turn === "waiting" ? "decline" : "interrupt";
}

// afterSend is the box's text and notice once a send of text in mode has
// answered. A delivery or a held message clears the box; every other answer
// keeps the text, so nothing typed is lost. A message held as the line said
// it would be needs no notice. A refused credential returns null: the page then
// asks for the link instead.
export function afterSend(text: string, r: SendResult, mode: SendMode = "now"): { text: string; notice: Notice | null } | null {
  switch (r.result) {
    case "delivered":
      return {
        text: "",
        notice: r.requestDeclined
          ? { kind: "sent", text, declined: r.declined, requestDeclined: true }
          : { kind: "sent", text, declined: r.declined },
      };
    case "held":
      return { text: "", notice: mode === "hold" ? null : { kind: "held", waits: r.waits === true } };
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

// steady keeps the field's height while the browser edits its text. Putting one
// text in another's place takes the old one out first, and a field that's one
// line high for that moment has the browser scroll the conversation back from
// its end, which reads as the person's own scrolling.
function steady(field: HTMLTextAreaElement | null): (() => void) | undefined {
  if (field === null) {
    return undefined;
  }
  const free = () => {
    field.style.minHeight = "";
  };
  const hold = () => {
    field.style.minHeight = `${field.offsetHeight}px`;
    // An edit that changes nothing has no input event.
    setTimeout(free, 0);
  };
  field.addEventListener("beforeinput", hold);
  field.addEventListener("input", free);
  return () => {
    field.removeEventListener("beforeinput", hold);
    field.removeEventListener("input", free);
  };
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
  // or null when it can. The field stays, read-only, the arrow and the line
  // go, and the sentence stands over the field with the notices; the held
  // strip's Withdraw still works.
  blocked?: string | null | undefined;
  // gone says the session was removed; blocked is then its sentence, which
  // stands alone unless the box holds a text, which stays to be copied.
  gone?: boolean | undefined;
  // waits is what an open card waits for the person to answer.
  waits?: "question" | "permission" | undefined;
  // waitsId is the id of that card's request or question. One that takes
  // another's place makes the button that declines a new one to the click guard.
  waitsId?: string | undefined;
  // drafts keeps the box's text while the person is elsewhere; without it
  // the text goes with the box.
  drafts?: Drafts | undefined;
}

// MessageBox sends a message to the selected task, or holds it for the
// turn's end, and shows the task's held message above the box.
export function MessageBox({ taskId, fetchFn, onRefused, mark, held, onChanged, lost = false, blocked = null, gone = false, waits, waitsId, drafts: kept }: Props) {
  const [own] = useState(() => new Drafts());
  const drafts = kept ?? own;
  const draft = () => drafts.get(taskId);
  const { text, sending, warnings } = useSyncExternalStore(drafts.subscribe, draft, draft);
  const [withdrawing, setWithdrawing] = useState(false);
  // notice is about something that left the box or couldn't be withdrawn. It
  // goes when the person leaves; what's about the text is in the draft's warnings.
  const [notice, setNotice] = useState<Notice | null>(null);
  const handled = useRef(new Set<string>());
  const form = useRef<HTMLFormElement>(null);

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

  const turn = turnOf(mark, waits);
  // Why a message is held follows the session once it goes from working to
  // waiting or back, since the notice would otherwise say it's working while the
  // line under the field says it waits. Until then the answer's own reason
  // stands, which can know of a wait before the list does.
  useEffect(() => {
    if (turn !== null) {
      setNotice((n) => (n?.kind === "held" ? { kind: "held", waits: turn === "waiting" } : n));
    }
  }, [turn]);
  const isBlocked = blocked !== null;
  const leftBox = useContext(Left);
  const id = useId();

  const send = async (mode: SendMode) => {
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
    const warning = !left && drafts.get(taskId).text.trim() !== "" ? next.notice : null;
    // Of the warnings only those that went through this send make way for the
    // same sentence: one that came with other text meanwhile is about that.
    drafts.change(taskId, (d) => ({
      sending: false,
      text: d.text === sent ? next.text : left ? withoutSent(d.text, sent) : d.text,
      warnings: warning !== null
        ? [...d.warnings.filter((w) => !stay.includes(w) || !sameSentence(w, warning)), warning]
        : d.warnings.filter((w) => !stay.includes(w)),
      heldWarnings: r.result === "held" ? [...d.heldWarnings, ...stay.map((w) => ({ text: sent, warning: w }))] : d.heldWarnings,
    }));
    if (warning === null) {
      setNotice(next.notice);
    }
    if (left) {
      leftBox();
    }
    if (r.result === "held" || (r.result === "delivered" && r.requestDeclined === true)) {
      onChanged?.();
    }
  };

  // sendAtOnce puts the focus in the field once the send has answered: its
  // button can't hold it while that runs, and goes with the text. A focus the
  // person has put elsewhere meanwhile stays there. The focus itself never
  // moves the view: on a low window they may have scrolled up from the box to
  // read.
  const sendAtOnce = async (mode: SendMode, button: HTMLButtonElement) => {
    await send(mode);
    const on = document.activeElement;
    if (on === null || on === document.body || on === button) {
      form.current?.querySelectorAll("textarea")[0]?.focus({ preventScroll: true });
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
  const atOnce = turn !== null && !isBlocked && text.trim() !== "" ? sendMode(turn, true) : null;
  const does = turn !== "waiting" ? undefined : waits === "question" ? TURNS_DOWN : waits === "permission" ? DECLINES_REQUEST : DECLINES;
  const why = notice?.kind === "held" ? notice : null;
  // Everything that comes and goes stands over the field, so the field and the
  // arrow keep their places as it does.
  return (
    <form
      ref={form}
      className="message-box"
      onSubmit={(e: FormEvent) => {
        e.preventDefault();
        void send(sendMode(turn, false));
      }}
    >
      <div className="message-notes">
        <div>
          {held !== undefined && <HeldView held={held} withdrawing={withdrawing} onWithdraw={() => void withdraw(held.id)} />}
          {why !== null && <NoticeView notice={why} />}
          {warnings.map((w, i) => (
            <NoticeView key={i} notice={w} shown={isBlocked ? blocked : null} />
          ))}
          {notice !== null && why === null && <NoticeView notice={notice} shown={isBlocked ? blocked : null} />}
          {isBlocked && (
            <p className="notice refused" role="alert">
              {blocked}
            </p>
          )}
        </div>
      </div>
      <div
        className="message-field"
        onMouseDown={(e) => {
          // The whole box looks like the field, so a press beside the text goes to it.
          if (e.target === e.currentTarget) {
            e.preventDefault();
            e.currentTarget.querySelectorAll("textarea")[0]?.focus();
          }
        }}
      >
        <textarea
          id="message-text"
          ref={steady}
          aria-label="Message"
          placeholder={isBlocked ? undefined : "Write a message"}
          value={text}
          readOnly={isBlocked}
          aria-disabled={isBlocked ? "true" : undefined}
          onChange={(e) => {
            const typed = e.target.value;
            // Emptying the box drops its warnings.
            drafts.change(taskId, (d) => ({ text: typed, warnings: typed.trim() === "" ? [] : d.warnings }));
          }}
          rows={1}
        />
        {!isBlocked && (
          <button
            type="submit"
            className="message-send"
            title="Send"
            aria-label="Send"
            disabled={!canSend(text, sending, lost)}
            aria-describedby={turn === null ? undefined : `${id}when`}
            {...settles(`arrow:${taskId}`)}
          >
            <Icon name="up" />
          </button>
        )}
      </div>
      <div className="message-line">
        {!isBlocked && turn !== null && (
          <>
            {/* Both sentences are drawn, and the styles show the one that fits. */}
            <p className="message-when">
              <span className="message-when-short" aria-hidden="true">
                {GOES_THEN}
              </span>
              <span className="message-when-long" id={`${id}when`}>
                {turn === "waiting" ? WAITS : WORKS}
              </span>
            </p>
            {atOnce !== null && (
              <button
                type="button"
                className="message-at-once"
                title={does}
                disabled={!canSend(text, sending, lost)}
                onClick={(e) => void sendAtOnce(atOnce, e.currentTarget)}
                {...settles(`send:${atOnce}:${waits ?? ""}:${waitsId ?? ""}:${taskId}`)}
              >
                {atOnce === "decline" ? "Decline and send" : "Interrupt and send"}
              </button>
            )}
          </>
        )}
      </div>
      <div className="only-heard" role="status">
        {sending ? "Sending" : ""}
      </div>
    </form>
  );
}

// HeldView shows a held message waiting or being sent, over the field, as the
// person's messages look but for its edge. Its text is a text child, which React
// escapes.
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
      <p className="text">{held.text}</p>
      <div className="held-when">
        <p>{held.state === "sending" ? "Sending" : "Goes when this turn ends"}</p>
        {held.state === "waiting" && (
          <button type="button" disabled={withdrawing} onClick={onWithdraw}>
            Withdraw
          </button>
        )}
      </div>
    </div>
  );
}

// NoticeView shows a notice. niwa's detail and the sent text are text
// children, which React escapes. shown is a sentence the box already shows
// over the field: a refusal that names the session gone is followed by a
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
          {notice.waits ? HELD_WAITS : HELD_BUSY}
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
