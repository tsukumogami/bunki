import { useContext, useEffect, useLayoutEffect, useRef, useState, useSyncExternalStore, type FormEvent, type KeyboardEvent, type MouseEvent } from "react";
import { createPortal } from "react-dom";
import { sendHeldNow, sendMessage, withdrawHeld, type Declined, type Fetch, type SendMode, type SendResult } from "./api";
import { Left, OwnPlace, TextPlace } from "./conversationOrder";
import { useCutText } from "./CutText";
import { Icon } from "./Icon";
import { modifier } from "./keys";
import { settles } from "./settle";
import { Drafts, warningsWith, type Draft, type PutIn } from "./drafts";
import type { Held, Item, Mark } from "./types";

// Notice is what the box shows about a send, on its way or answered.
export type Notice =
  | { kind: "sending"; text: string }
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
const NOT_SENT = "bunki didn't send this message.";
export const WITHDRAW_FAILED = "bunki couldn't withdraw the held message.";

// MAY_HAVE_ARRIVED stands for a warning that the message may have arrived where other
// notices stand with it. The whole warning comes last there.
export const MAY_HAVE_ARRIVED = "This message may have arrived already.";

// REQUEST_DECLINED is the sent notice's sentence when the message declined
// the permission request bunki held for the task.
export const REQUEST_DECLINED = "The permission request was declined by this message.";

// canSend says whether Send is enabled: not while a send is running, not
// for a box that's empty or holds only whitespace, not while the connection
// to bunki is lost, and not for a task that can't take messages.
export function canSend(text: string, sending: boolean, lost = false, blocked = false): boolean {
  return !sending && !lost && !blocked && text.trim() !== "";
}

// arrowSays is the arrow's hover text, which a screen reader reads after its
// name: when a message goes, and while the session works how one goes at once.
export function arrowSays(turn: Turn): string {
  switch (turn) {
    case null:
      return "Send";
    case "waiting":
      return "Send when this turn ends. It's waiting on you.";
    case "working":
      return `Send when this turn ends. ${modifier()}+Enter, or a click here with ${modifier()}, interrupts it and sends now.`;
  }
}

// The words of the button that sends the waiting message at once.
export const INTERRUPT_NOW = "Interrupt and send now";
export const DECLINE_AND_SEND = "Decline and send";

// What declining does, in the description of the button that does it.
export const TURNS_DOWN = "Sending turns the question down.";
export const DECLINES_REQUEST = "Sending declines the request.";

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

// sendMode is how a message leaves the box. While the session works or waits it
// is held for the turn's end. atOnce interrupts a session that works; one that
// waits on the person has nothing to interrupt, and what it waits on is never
// declined from the box.
export function sendMode(turn: Turn, atOnce: boolean): SendMode {
  if (turn === null) {
    return "now";
  }
  return atOnce && turn === "working" ? "interrupt" : "hold";
}

// afterSend is the box's text and notice once a send of text in mode has
// answered, when nothing was typed since the press. A delivery or a held message
// leaves it empty; every other answer brings the text back (answered), so
// nothing typed is lost. A message held as the
// arrow said it would be needs no notice. A refused credential returns null: the page then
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
// what the box already holds. That's for when no send is under way (handedBack).
export function withText(current: string, text: string): string {
  if (text === "") {
    return current;
  }
  return current.trim() === "" ? text : `${current}\n\n${text}`;
}

// Most answers come within a moment, and a line that comes and goes that fast only
// moves the conversation. So it says what's being sent once a send takes this long.
const LINE_AFTER_MS = 500;

// inFront puts text before what was typed since a send's press, a blank line
// between, or alone into an empty box.
function inFront(d: Draft, text: string): Partial<Draft> {
  if (text === "") {
    return {};
  }
  const joined = d.text.trim() === "" ? text : `${text}\n\n${d.text}`;
  return { text: joined, putIn: { at: 0, length: joined.length - d.text.length } };
}

// handedBack is the box's text with that of a held message that came back. During a
// send it goes in front of what was typed since the press, since the text being
// sent may still come back before both, and after the messages that came back during
// the same send. Once the person has changed those, their end can't be told from the
// typed words, and it goes in front of them all.
export function handedBack(d: Draft, text: string): Partial<Draft> {
  if (!d.sending) {
    return { text: withText(d.text, text) };
  }
  if (text === "") {
    return {};
  }
  const back = d.onItsWay?.back;
  const unchanged = back !== undefined && (d.text === back || d.text.startsWith(`${back}\n\n`));
  const now = unchanged ? `${back}\n\n${text}` : text;
  const typed = unchanged ? d.text.slice(back.length) : "";
  return {
    // A caret at the box's end stays at its end, also with nothing typed.
    ...(unchanged ? { text: now + typed, putIn: { at: back.length + (typed === "" ? 0 : 2), length: text.length + 2 } } : inFront(d, text)),
    ...(d.onItsWay === undefined ? {} : { onItsWay: { ...d.onItsWay, back: now } }),
  };
}

// Caret is the field's caret or selection and where its text was scrolled to: top from
// its beginning, under from its end. moved says the page put a text in before the caret,
// so its words moved down.
interface Caret {
  start: number;
  end: number;
  direction: HTMLTextAreaElement["selectionDirection"];
  top: number;
  under: number;
  moved: boolean;
}

// afterPut is the caret once the page has put a text in. What was before that place
// stays, what was from there on moves. Of a selection on both sides only the later part
// is kept, so that the next key can't take away the text that just came.
function afterPut(c: Caret, put: PutIn): Caret {
  if (c.start < put.at && c.end <= put.at) {
    return c;
  }
  return { ...c, start: Math.max(c.start, put.at) + put.length, end: c.end + put.length, moved: true };
}

// pressed is the draft as its text goes out: the box is empty and takes the next
// text. A warning that the message may have arrived holds for this try too, so
// it goes with the text until that's delivered.
function pressed(d: Draft): Partial<Draft> {
  return { text: "", sending: true, onItsWay: { text: d.text, warnings: d.warnings.filter(mayHaveArrived), late: false }, warnings: [] };
}

// answered is the draft once its send has answered r. A message that was
// delivered or held leaves the box as it is. Every other one comes back in front
// of what was typed since, with its earlier warnings first and why last.
function answered(d: Draft, r: SendResult, why: Notice | null): Partial<Draft> {
  const out = d.onItsWay ?? { text: "", warnings: [] };
  const over = { sending: false, onItsWay: undefined };
  switch (r.result) {
    case "delivered":
      return over;
    case "held":
      return { ...over, heldWarnings: [...d.heldWarnings, ...out.warnings.map((w) => ({ text: out.text, warning: w }))] };
    default:
      // Only its own earlier warning makes way for the same sentence: one that came
      // with other text meanwhile is about that.
      return {
        ...over,
        ...inFront(d, out.text),
        warnings: why === null ? [...out.warnings, ...d.warnings] : [...besides(out.warnings, why), ...d.warnings, why],
      };
  }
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

// heldKey names one state of one held message, so the box handles a
// delivered or returned message once. A returned one that other text joined
// keeps its created time and may keep its last attempt, but has a new id.
function heldKey(taskId: string, h: Held): string {
  return `${taskId} ${h.id} ${h.state} ${h.created} ${h.last_attempt ?? ""}`;
}

// recorded says whether the session's record has the message that was held, so the
// conversation shows it as an ordinary one. The same words sent earlier don't
// count.
export function recorded(items: readonly Item[] | undefined, held: Held): boolean {
  const from = Date.parse(held.last_attempt ?? held.created);
  return items?.some((item) => item.kind === "prompt" && item.text?.trim() === held.text.trim() && Date.parse(item.time ?? "") >= from) === true;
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
  // or null when it can. The field stays, read-only, the arrow
  // goes, and the sentence stands over the field with the notices; the waiting
  // message's Withdraw still works.
  blocked?: string | null | undefined;
  // gone says the session was removed; blocked is then its sentence, which
  // stands alone unless the box holds a text, which stays to be copied, or a send
  // is still unanswered.
  gone?: boolean | undefined;
  // waits is what an open card waits for the person to answer.
  waits?: "question" | "permission" | undefined;
  // waitsId is the id of the open request or question, also of a question that can
  // only be answered in the terminal. "Decline and send" names it, so a press never
  // declines another one. Without it, for a wait bunki has only a notice of, the
  // button isn't there.
  waitsId?: string | undefined;
  // items are the conversation's, to tell when it shows the held message itself.
  items?: readonly Item[] | undefined;
  // drafts keeps the box's text while the person is elsewhere; without it
  // the text goes with the box.
  drafts?: Drafts | undefined;
}

// MessageBox sends a message to the selected task, or holds it for the
// turn's end. It draws the task's held message at the conversation's end, in
// OwnPlace, since what's done with it there ends in the box.
export function MessageBox({ taskId, fetchFn, onRefused, mark, held, onChanged, lost = false, blocked = null, gone = false, waits, waitsId, items, drafts: kept }: Props) {
  const [own] = useState(() => new Drafts());
  const drafts = kept ?? own;
  const draft = () => drafts.get(taskId);
  const { text, sending, onItsWay, warnings } = useSyncExternalStore(drafts.subscribe, draft, draft);
  const [withdrawing, setWithdrawing] = useState(false);
  // asked is the held message the person had sent at once. until is what the
  // list said of it when the answer came: until the next list the message shows as
  // being sent, so its button doesn't come back for a moment. That rests on each read
  // of the list giving new objects, for a message that hasn't changed too.
  const [asked, setAsked] = useState<{ id: string; until?: Held | undefined } | null>(null);
  const latest = useRef(held);
  latest.current = held;
  // turnedDown are the messages sent at once that declined a permission request.
  const turnedDown = useRef(new Set<string>());
  const place = useContext(OwnPlace);
  // notice is about something that left the box or couldn't be withdrawn. It
  // goes when the person leaves; what's about the text is in the draft's warnings.
  const [notice, setNotice] = useState<Notice | null>(null);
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
        const sent = { kind: "sent", text: held.text, declined: held.declined } as const;
        setNotice(turnedDown.current.has(held.id) ? { ...sent, requestDeclined: true } : sent);
      } else if (r.ok) {
        const why = refused(held.sentence ?? "", held.detail ?? "", held.may_have_arrived);
        await drafts.whenComposed(taskId);
        drafts.change(taskId, (d) => {
          const { its, rest } = warningsWith(d.heldWarnings, r.text);
          return {
            ...handedBack(d, r.text),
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
  // arrow says it waits. Until then the answer's own reason
  // stands, which can know of a wait before the list does.
  useEffect(() => {
    if (turn !== null) {
      setNotice((n) => (n?.kind === "held" ? { kind: "held", waits: turn === "waiting" } : n));
    }
  }, [turn]);
  const isBlocked = blocked !== null;
  const leftBox = useContext(Left);

  const send = async (mode: SendMode) => {
    // Read here, since a second Enter can come before the first is drawn.
    const current = drafts.get(taskId);
    if (!canSend(current.text, current.sending, lost, isBlocked)) {
      return;
    }
    const sent = current.text;
    drafts.change(taskId, (d) => pressed(d));
    setNotice(null);
    // The arrow is off from here on. Focus on it would be lost, so it goes to the field.
    if (field.current?.contains(document.activeElement) === true) {
      toField();
    }
    // Not bound to the box: the line is due too when the session is opened again.
    const late = setTimeout(() => {
      drafts.change(taskId, (d) => (d.onItsWay === undefined ? {} : { onItsWay: { ...d.onItsWay, late: true } }));
    }, LINE_AFTER_MS);
    const r = await sendMessage(fetchFn, taskId, sent, mode);
    const next = afterSend(sent, r, mode);
    const left = r.result === "delivered" || r.result === "held";
    if (!left) {
      // The send isn't over before its text is back, so nothing else goes meanwhile.
      await drafts.whenComposed(taskId, "failed");
    }
    clearTimeout(late);
    drafts.change(taskId, (d) => answered(d, r, next?.notice ?? null));
    if (next === null) {
      onRefused?.();
      return;
    }
    if (left) {
      setNotice(next.notice);
      leftBox();
    }
    if (r.result === "held" || (r.result === "delivered" && r.requestDeclined === true)) {
      onChanged?.();
    }
  };

  // dead says the last key typed was a dead key, an accent that waits for its
  // letter. Not every system reports that as composing.
  const dead = useRef(false);
  // composition says an input method is composing in the field.
  const composition = useRef(false);
  // letGo says a letter is done, a moment later: the browser can still have to put
  // it into the field.
  const letGo = () => {
    setTimeout(() => {
      if (!dead.current && !composition.current) {
        drafts.composed(taskId);
      }
    }, 0);
  };
  // The box can be empty during a send, while the line that says "Sending" and the
  // text is still wanted.
  const onlyGone = gone && text === "" && !sending;
  // A field that goes gets no word that its letter is done, so the texts that wait for
  // it go into the draft now: as the box goes, and as onlyGone takes the field away.
  // Otherwise they'd wait until the person typed in this session's box again. A refused
  // one can wait only as the box goes, since a send keeps the field. The app draws a
  // new box for each session. The two marks are cleared with it: they say what the
  // field is in the middle of.
  useEffect(
    () => () => {
      dead.current = false;
      composition.current = false;
      drafts.composed(taskId);
    },
    [drafts, taskId, onlyGone],
  );

  // besideText is a press in the box beside its text and buttons. The whole box looks
  // like the field, so the press goes to it.
  const besideText = (e: MouseEvent<HTMLElement>) => {
    if (e.target === e.currentTarget) {
      e.preventDefault();
      toField();
    }
  };

  // onKeyDown sends by Enter. One that ends an input method's composition, or
  // that a dead key waits for, belongs to the text; so does Enter with Shift or
  // Alt. A key held down sends once and adds no lines after it.
  const onKeyDown = (e: KeyboardEvent<HTMLTextAreaElement>) => {
    if (e.key === "Shift" || e.key === "Control" || e.key === "Alt" || e.key === "Meta") {
      return;
    }
    const pending = dead.current;
    dead.current = e.key === "Dead";
    if (dead.current) {
      drafts.compose(taskId);
    }
    // 229 is the key code of a key an input method took.
    if (e.key !== "Enter" || e.nativeEvent.isComposing || e.keyCode === 229 || pending || e.shiftKey || e.altKey) {
      return;
    }
    e.preventDefault();
    if (!e.repeat) {
      void send(sendMode(turn, e.metaKey || e.ctrlKey));
    }
  };

  const withdraw = async (message: string) => {
    if (withdrawing) {
      return;
    }
    setWithdrawing(true);
    const r = await withdrawHeld(fetchFn, taskId, message);
    setWithdrawing(false);
    if (r.ok) {
      await drafts.whenComposed(taskId);
      drafts.change(taskId, (d) => {
        const { its, rest } = warningsWith(d.heldWarnings, r.text);
        return { ...handedBack(d, r.text), warnings: [...d.warnings, ...its], heldWarnings: rest };
      });
      setNotice(null);
      onChanged?.();
    } else if (r.reason === "credential") {
      onRefused?.();
    } else if (r.reason !== "gone") {
      setNotice({ kind: "withdraw-failed" });
    }
  };

  const sendNow = async (message: string, now: SendsNow) => {
    setAsked({ id: message });
    setNotice(null);
    const r = await sendHeldNow(fetchFn, taskId, message, now.mode, now.mode === "decline" ? now.request : "");
    if (r.result === "credential" || r.result === "not-sent") {
      setAsked(null);
      if (r.result === "credential") {
        onRefused?.();
      } else {
        setNotice({ kind: "not-sent" });
      }
      return;
    }
    if (r.result === "delivered" && r.requestDeclined === true) {
      turnedDown.current.add(message);
    }
    if (r.result === "held") {
      setNotice({ kind: "held", waits: r.waits === true });
    }
    // Whatever came of it, the list has it: delivered, waiting still, or handed
    // back with the reason, which then goes to the box.
    setAsked({ id: message, until: latest.current });
    onChanged?.();
  };

  const field = useRef<HTMLDivElement | null>(null);
  const toField = () => field.current?.querySelectorAll("textarea")[0]?.focus({ preventScroll: true });

  // A text the page puts into the field takes the caret to its end. The caret and a
  // selection stay with the words they were in: they're read as the draft changes,
  // before the field is drawn again, and put back right after. An empty field
  // has none to keep.
  const drawn = useRef(text);
  const caret = useRef<Caret | null>(null);
  // puts counts the texts the page put into this box. It's in the arrow's name for the
  // guard (settle.tsx), so a click that began before such a text came, or too soon
  // after it for the person to have read it, doesn't send it. A ref is enough: each
  // such text changes the draft's text, which draws the box again.
  const puts = useRef(0);
  useLayoutEffect(() => {
    let seen = drafts.get(taskId).putIn;
    return drafts.subscribe(() => {
      const area = field.current?.querySelectorAll("textarea")[0];
      const d = drafts.get(taskId);
      const put = d.putIn === seen ? undefined : d.putIn;
      seen = d.putIn;
      // What the person types is in the field before it's in the draft.
      const byPage = area !== undefined && d.text !== area.value && d.text !== "";
      if (byPage) {
        puts.current++;
      }
      if (!byPage || drawn.current.trim() === "") {
        caret.current = null;
        return;
      }
      // Two texts can come in before the field is drawn again, so the second goes on
      // from where the first left the caret.
      const { selectionStart: start, selectionEnd: end, selectionDirection: direction, scrollTop: top } = area;
      const was = caret.current ?? { start, end, direction, top, under: area.scrollHeight - top, moved: false };
      caret.current = put === undefined ? was : afterPut(was, put);
    });
  }, [drafts, taskId]);
  useLayoutEffect(() => {
    drawn.current = text;
    const area = field.current?.querySelectorAll("textarea")[0];
    const putBack = caret.current;
    caret.current = null;
    if (area !== undefined && putBack !== null) {
      area.setSelectionRange(putBack.start, putBack.end, putBack.direction);
      area.scrollTop = putBack.moved ? area.scrollHeight - putBack.under : putBack.top;
    }
  }, [drafts, taskId, text]);

  if (onlyGone) {
    // A standing state, not news, so no role="alert".
    return <p className="cannot-message">{blocked}</p>;
  }
  const now = isBlocked ? undefined : sendsNow(turn, waits, waitsId);
  const sendingHeld = held !== undefined && (held.state === "sending" || (asked?.id === held.id && (asked.until === undefined || asked.until === held)));
  const bubble =
    held === undefined || ((sendingHeld || held.state === "delivered") && recorded(items, held)) ? null : (
      <HeldView
        held={sendingHeld ? { ...held, state: "sending" } : held}
        now={now === undefined ? undefined : { what: now, disabled: lost || withdrawing, onPress: () => void sendNow(held.id, now) }}
        withdrawing={withdrawing}
        onWithdraw={() => void withdraw(held.id)}
        onFocusLost={toField}
      />
    );
  // A text on its way is the newest there is to say, after its own warnings.
  const notices = [
    ...(onItsWay?.warnings ?? []),
    ...warnings,
    ...(notice === null ? [] : [notice]),
    ...(onItsWay === undefined || !onItsWay.late ? [] : [{ kind: "sending", text: onItsWay.text } as const]),
  ];
  // Everything that comes and goes stands over the field, so the field and the
  // arrow keep their places as it does.
  return (
    <form
      className="message-box"
      onSubmit={(e: FormEvent) => {
        e.preventDefault();
        void send(sendMode(turn, false));
      }}
    >
      {place !== null && createPortal(bubble, place)}
      <div className="message-notes">
        <Notices notices={notices} blocked={blocked} />
      </div>
      <div
        className="message-field"
        ref={field}
        onMouseDown={besideText}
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
          onKeyDown={onKeyDown}
          onKeyUp={letGo}
          onCompositionStart={() => {
            composition.current = true;
            drafts.compose(taskId);
          }}
          onCompositionEnd={() => {
            composition.current = false;
            // A dead key's letter is in, or was given up.
            dead.current = false;
            letGo();
          }}
          onBlur={() => {
            dead.current = false;
            letGo();
          }}
          rows={1}
        />
        {!isBlocked && (
          // While the arrow is off, a press and the pointer reach this place under it.
          <span className="message-send-place" title={arrowSays(turn)} onMouseDown={besideText}>
            <button
              type="submit"
              className="message-send"
              title={arrowSays(turn)}
              aria-label="Send"
              disabled={!canSend(text, sending, lost)}
              onClick={(e: MouseEvent) => {
                // Without a modifier the form's own submit sends.
                if (e.metaKey || e.ctrlKey) {
                  e.preventDefault();
                  void send(sendMode(turn, true));
                }
              }}
              {...settles(`arrow:${taskId}:${puts.current}`)}
            >
              <Icon name="send" />
            </button>
          </span>
        )}
      </div>
      <div className="only-heard" role="status">
        {sending ? "Sending" : ""}
      </div>
    </form>
  );
}

// HeldView shows the held message as the conversation's last one: as the person's
// messages look, but for its dashed edge and the buttons under it. Its text is a
// text child, which React escapes. It's an aside so that the reading place finds it
// (conversationOrder.ts).
export function HeldView({
  held,
  now,
  withdrawing,
  onWithdraw,
  onFocusLost,
}: {
  held: Held;
  // now is what sending it at once does; without it there's no button for that.
  now?: { what: SendsNow; disabled: boolean; onPress: () => void } | undefined;
  withdrawing: boolean;
  onWithdraw: () => void;
  // onFocusLost is told when a button goes with the focus on it.
  onFocusLost?: (() => void) | undefined;
}) {
  if (held.state === "returned") {
    return null;
  }
  const waiting = held.state === "waiting";
  return (
    <aside className={waiting ? "held waiting" : "held"} role="status">
      <p className="text">{held.text}</p>
      <div className="held-when">
        <p>{waiting ? "Goes when this turn ends" : held.state === "delivered" ? "Sent" : "Sending"}</p>
        {waiting && (
          <span className="held-buttons">
            {now !== undefined && <NowButton id={held.id} {...now} onFocusLost={onFocusLost} />}
            <WithdrawButton id={held.id} withdrawing={withdrawing} onWithdraw={onWithdraw} onFocusLost={onFocusLost} />
          </span>
        )}
      </div>
    </aside>
  );
}

// SendsNow is what sending the waiting message at once does: it interrupts the
// session's work, or it declines the request or the question named.
type SendsNow = { mode: "interrupt" } | { mode: "decline"; request: string; does: string };

function sendsNow(turn: Turn, waits: "question" | "permission" | undefined, waitsId: string | undefined): SendsNow | undefined {
  if (turn === "working") {
    return { mode: "interrupt" };
  }
  if (turn === null || waitsId === undefined) {
    return undefined;
  }
  return { mode: "decline", request: waitsId, does: waits === "permission" ? DECLINES_REQUEST : TURNS_DOWN };
}

// useFocusKept gives the focus to onLost when the button it's on goes.
function useFocusKept(onLost: (() => void) | undefined) {
  const button = useRef<HTMLButtonElement | null>(null);
  const lost = useRef(onLost);
  lost.current = onLost;
  useLayoutEffect(() => {
    const own = button.current;
    return () => {
      if (own !== null && document.activeElement === own) {
        lost.current?.();
      }
    };
  }, []);
  return button;
}

// NowButton and WithdrawButton are what can be done with a message while it waits.
// Each is guarded by what it does, to which message and to which request
// (settle.tsx), so one that comes to mean something else takes no press meant for
// what it was.
function NowButton({ id, what, disabled, onPress, onFocusLost }: { id: string; what: SendsNow; disabled: boolean; onPress: () => void; onFocusLost?: (() => void) | undefined }) {
  const button = useFocusKept(onFocusLost);
  const [does, request, label] = what.mode === "decline" ? [what.does, what.request, DECLINE_AND_SEND] : [undefined, "", INTERRUPT_NOW];
  return (
    <button type="button" ref={button} title={does} disabled={disabled} onClick={onPress} {...settles(`held:${what.mode}:${does ?? ""}:${request}:${id}`)}>
      {label}
    </button>
  );
}

function WithdrawButton({ id, withdrawing, onWithdraw, onFocusLost }: { id: string; withdrawing: boolean; onWithdraw: () => void; onFocusLost?: (() => void) | undefined }) {
  const button = useFocusKept(onFocusLost);
  // Not disabled while it runs: a browser takes the focus off a disabled button.
  return (
    <button type="button" ref={button} aria-disabled={withdrawing ? "true" : undefined} onClick={onWithdraw} {...settles(`withdraw:${id}`)}>
      Withdraw
    </button>
  );
}

// Cut is a text of any length in a notice: three lines of it, and a button that
// shows all of it in the conversation, with the view and the focus. of and words are
// useCutText's. instead stands in the three lines' place while all of it shows.
export function Cut({ text, of, words = false, instead }: { text: string; of: string; words?: boolean; instead?: string }) {
  const { short, whole, shown, box } = useCutText(text, of, words);
  const { at, show } = useContext(TextPlace);
  useLayoutEffect(() => {
    if (shown && box.current !== null) {
      show(box.current);
      box.current.focus({ preventScroll: true });
    }
  }, [shown, box, show]);
  return (
    <>
      {shown && instead !== undefined && <p>{instead}</p>}
      {short}
      {at !== null && createPortal(whole, at)}
    </>
  );
}

// NOTICES, NIWA_SAID, SENT and BEING_SENT name a notice's whole texts to a screen reader.
const NOTICES = "What bunki says about your messages";
const NIWA_SAID = "What niwa said";
const SENT = "What was sent";
const BEING_SENT = "What is being sent";

// declinedWords is a line for each call niwa declined.
const declinedWords = (declined: readonly Declined[]) =>
  declined.map((d) => `niwa declined a call to ${d.tool}${d.label === "" ? "" : ` (${d.label})`}`).join("\n");

// wordsOf is all a notice says, as one text. shown is a sentence the box already shows
// over the field: a refusal that names the session gone is followed by a
// list read that marks it so, with the same sentence, and the notice then
// keeps only niwa's detail, so the sentence shows once.
function wordsOf(notice: Notice, shown: string | null): string {
  switch (notice.kind) {
    case "sending":
      return `Sending: ${notice.text}`;
    case "sent":
      // What became of the request comes first: the text can fill the three lines alone.
      return [notice.requestDeclined === true ? REQUEST_DECLINED : "", `Sent: ${notice.text}`, declinedWords(notice.declined)].filter((s) => s !== "").join("\n");
    case "held":
      return notice.waits ? HELD_WAITS : HELD_BUSY;
    case "refused":
      return [notice.sentence === shown ? "" : notice.sentence, notice.detail].filter((s) => s !== "").join("\n");
    case "unreadable":
      return notice.sentence;
    case "not-sent":
      return NOT_SENT;
    case "withdraw-failed":
      return WITHDRAW_FAILED;
  }
}

// Notices shows what there is to say over the field, the oldest of notices first.
// Several at once would push the arrow out of a low window, since nothing scrolls
// here: they share one text, cut to three lines. Why nothing can be sent stands first.
// Then, in one short line, that the message may have arrived, since a person who misses
// that may send it twice, and right under it the other notices, the newest first. The
// whole warnings, which can take all three lines, come last.
function Notices({ notices, blocked }: { notices: readonly Notice[]; blocked: string | null }) {
  const said = notices.filter((n) => wordsOf(n, blocked) !== "");
  const [first] = said;
  if (first !== undefined && said.length + (blocked === null ? 0 : 1) > 1) {
    const newest = [...said].reverse();
    const words = (notices: Notice[]) => notices.map((n) => wordsOf(n, blocked)).join("\n\n");
    const warned = words(newest.filter(mayHaveArrived));
    const others = words(newest.filter((n) => !mayHaveArrived(n)));
    const top = warned === "" ? [blocked ?? "", others] : [[blocked ?? "", MAY_HAVE_ARRIVED, others].filter((s) => s !== "").join("\n"), warned];
    const all = top.filter((s) => s !== "");
    return (
      <div className={blocked !== null || said.some((n) => n.kind === "refused") ? "notice refused" : "notice"} role="alert">
        <Cut text={all.join("\n\n")} of={NOTICES} words />
      </div>
    );
  }
  if (blocked !== null) {
    return (
      <p className="notice refused" role="alert">
        {blocked}
      </p>
    );
  }
  return first === undefined ? null : <NoticeView notice={first} />;
}

// NoticeView shows a notice. niwa's detail and the sent text are text
// children, which React escapes.
export function NoticeView({ notice }: { notice: Notice }) {
  switch (notice.kind) {
    case "sending":
      // No role: a screen reader hears "Sending" from the line under the field. That
      // holds while this notice stands alone. Beside a warning it's part of that
      // one's alert (Notices), and the text can be read out with it.
      return (
        <div className="notice">
          <Cut text={wordsOf(notice, null)} of={BEING_SENT} words />
        </div>
      );
    case "sent":
      return (
        <div className="notice sent" role="status">
          <Cut text={wordsOf(notice, null)} of={SENT} words />
        </div>
      );
    case "held":
      return (
        <p className="notice held-notice" role="status">
          {notice.waits ? HELD_WAITS : HELD_BUSY}
        </p>
      );
    case "refused":
      return (
        <div className="notice refused" role="alert">
          <p>{notice.sentence}</p>
          {notice.detail !== "" && <Cut text={notice.detail} of={NIWA_SAID} />}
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
          {NOT_SENT}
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
