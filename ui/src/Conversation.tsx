import { AskedItem, THE_AGENT } from "./Asked";
import { Fragment, memo, useEffect, useId, useLayoutEffect, useMemo, useRef, useState, type KeyboardEvent as ReactKeyboardEvent, type ReactNode, type RefObject } from "react";
import { removeSession, type Fetch } from "./api";
import { AgentText } from "./markdown";
import { CardPlace, InColumn, SETTLE_MS } from "./cardPlace";
import { hasRunning, isLost } from "./conversationParts";
import { Left, useReadingPlace, useScrollingKeys, type NewestButton } from "./conversationOrder";
import { Mark } from "./Mark";
import { MessageTools } from "./MessageTools";
import { HIDE_TOOLS, SHOW_TOOLS } from "./MoreMenu";
import { PRESENCE_FAILED } from "./presence";
import { useRedrawCount } from "./redraws";
import { Rows, type Pressed } from "./Rows";
import { StepLine, type StepLineState } from "./StepLine";
import { dayOf, dayWords, sameDay, timeWords, useToday } from "./times";
import { endedWords } from "./toolWords";
import type { CallFact, Conversation as ConversationDoc, Item, Mark as MarkValue } from "./types";
import { STALE_TITLE, type SessionWait } from "./waits";
import { WorkingLine } from "./WorkingLine";

// A failed read isn't a state here: the page says "bunki isn't responding."
// once, in the list region, and the conversation keeps what it shows.
export type ConversationState = "loading" | "shown" | "gone";

interface Props {
  name: string;
  // mark is the task's mark from the latest list; none before the list is
  // read.
  mark?: MarkValue | undefined;
  // gone is the reason the task can't take messages, shown in place of the
  // mark; undefined while it can.
  gone?: string | undefined;
  // wait is what the session's wait says (waits.ts): the mark it draws in
  // place of the harness mark, the line under the title, and every item of
  // the wait with when it was recorded. None draws the harness mark alone.
  wait?: SessionWait | undefined;
  conversation: ConversationDoc | null;
  state: ConversationState;
  // card is what the task waits on: its permission request, its question, or
  // the hand-off notice of a wait the page can't answer. It shows after the
  // newest item, over the message box.
  card?: ReactNode;
  // footer holds the message box, which stays under the column that scrolls.
  footer?: ReactNode;
  // steps is the task's workflow step, shown under the header; none shows
  // nothing.
  steps?: StepLineState | undefined;
  // toolsAtOpen false hides what the session ran from the start; it shows
  // otherwise.
  toolsAtOpen?: boolean;
  // onToolsShown hears whether what the session ran shows, at first and after
  // each change.
  onToolsShown?: ((shown: boolean) => void) | undefined;
  // open is the id of the call that's open beside the conversation, and onOpen
  // a press on a row that can be opened; without it none can. It has to stay one
  // function, or every item is drawn again.
  open?: string | undefined;
  onOpen?: ((row: Pressed) => void) | undefined;
  // scroller is the main area, which the conversation fills. A key that
  // scrolls, pressed there, scrolls the conversation's column.
  scroller?: RefObject<HTMLElement | null> | undefined;
  // removal offers the header's Remove session button; without it, as for a
  // session no longer listed or while the connection is lost, there's none.
  removal?: Removal | undefined;
  // earlier offers Earlier messages while the conversation says the record
  // holds lines before the items shown; without it there's no control.
  earlier?: Earlier | undefined;
  // presenceFailed says bunki-core's last answer for this session said it
  // couldn't take the lease that tells koto the person is here.
  presenceFailed?: boolean | undefined;
}

// EarlierState is where a read of earlier messages stands: none running, one
// running, or the last one failed.
export type EarlierState = "idle" | "loading" | "failed";

// Earlier is what the Earlier messages control needs: its state and what a
// press does, which reads the window before the earliest one shown.
export interface Earlier {
  state: EarlierState;
  onLoad: () => void;
}

// The Earlier messages control's words.
export const EARLIER_MESSAGES = "Earlier messages";
export const EARLIER_LOADING = "Loading earlier messages…";
export const EARLIER_FAILED = "Earlier messages can't be read.";

// EarlierControl loads the window before the items shown. It sits at the
// conversation's old end, over the items.
export function EarlierControl({ earlier }: { earlier: Earlier }) {
  const loading = earlier.state === "loading";
  return (
    <p className="earlier-control">
      <button type="button" disabled={loading} aria-busy={loading} onClick={earlier.onLoad}>
        {loading ? EARLIER_LOADING : EARLIER_MESSAGES}
      </button>
      {earlier.state === "failed" && (
        <span className="unreadable" role="alert">
          {" "}
          {EARLIER_FAILED}
        </span>
      )}
    </p>
  );
}

// The words of the button over the column's lower edge (NewestButton).
export const NEWEST_MESSAGES = "Newest messages";
export const WAITING_ON_YOU = "Waiting on you";

// ToNewest goes to the conversation's newest end. It comes up over what the
// person reads, so it takes no press for SETTLE_MS after that. A key can take
// the view to the end while the button has the focus: the column gets it then,
// where the keys go on scrolling and Enter answers nothing.
function ToNewest({ shown, onPress, button, column }: { shown: Exclude<NewestButton, null>; onPress: () => void; button: RefObject<HTMLButtonElement | null>; column: RefObject<HTMLElement | null> }) {
  const [since] = useState(() => performance.now());
  useLayoutEffect(() => {
    const own = button.current;
    return () => {
      if (own !== null && document.activeElement === own) {
        column.current?.focus({ preventScroll: true });
      }
    };
  }, [button, column]);
  return (
    <button
      type="button"
      ref={button}
      onClick={(e) => {
        if (e.timeStamp >= since + SETTLE_MS) {
          onPress();
        }
      }}
    >
      {shown === "waiting" ? WAITING_ON_YOU : NEWEST_MESSAGES}
    </button>
  );
}

// Removal is what the header's Remove session button needs: the listed
// session, the name the rail gives it, and what to do with each answer.
export interface Removal {
  taskId: string;
  railName: string;
  fetchFn: Fetch;
  // onRemoved runs once the core answers removed: the window goes home and
  // reads the session list at once.
  onRemoved: () => void;
  // onReadList reads the session list now.
  onReadList: () => void;
  // onRefused runs when the core no longer takes the page's credential.
  onRefused?: (() => void) | undefined;
}

// RemoveState is where a removal stands. "refused" and "unknown" show a
// notice under the header and offer the button again.
export type RemoveState = "idle" | "confirming" | "removing" | "refused" | "unknown";

// The removal's words.
export const REMOVE_SESSION = "Remove session";
export const REMOVE_CANCEL = "Cancel";
export const REMOVING = "Removing the session…";
export const REMOVE_UNKNOWN = "bunki can't tell whether the session was removed. Check the session list.";

// removeConfirm is the confirmation's sentence for the session the rail
// names railName.
export function removeConfirm(railName: string): string {
  return `Remove ${railName}? niwa removes this session's instance folder and its Claude Code entry. Sessions it started stay. If the instance holds work that isn't pushed, niwa refuses and nothing is removed.`;
}

// RemoveRefusal is the core's sentence for niwa's refusal and niwa's detail.
export interface RemoveRefusal {
  sentence: string;
  detail: string;
}

interface RemoveViewProps {
  state: RemoveState;
  railName: string;
  refusal: RemoveRefusal | null;
  onConfirm: () => void;
  onCancel: () => void;
  cancelRef?: RefObject<HTMLButtonElement | null> | undefined;
  promptRef?: RefObject<HTMLDivElement | null> | undefined;
}

// RemoveView is what shows for a removal: the confirmation, which reads
// "Removing the session…" once confirmed, or the notice an answer left, which
// stands in the header's part and scrolls with it. Idle shows nothing. The
// confirmation is drawn over the conversation (remove-place in styles.css), so
// opening it moves nothing the person is reading, but for a scroll to its
// buttons when they're out of view. It's modal: Tab goes between its two
// buttons only, since what comes after them may be under it.
export function RemoveView({ state, railName, refusal, onConfirm, onCancel, cancelRef, promptRef }: RemoveViewProps) {
  const confirmRef = useRef<HTMLButtonElement | null>(null);
  const onTab = (event: ReactKeyboardEvent) => {
    if (event.key !== "Tab" || event.ctrlKey || event.altKey || event.metaKey) {
      return;
    }
    event.preventDefault();
    (event.target === confirmRef.current ? cancelRef : confirmRef)?.current?.focus();
  };
  switch (state) {
    case "confirming":
      return (
        <div className="remove-place">
          <div className="remove-confirm" ref={promptRef} role="alertdialog" aria-modal="true" aria-label={REMOVE_SESSION} onKeyDown={onTab}>
            <p>{removeConfirm(railName)}</p>
            <button type="button" className="remove-danger" ref={confirmRef} onClick={onConfirm}>
              {REMOVE_SESSION}
            </button>
            <button type="button" ref={cancelRef} onClick={onCancel}>
              {REMOVE_CANCEL}
            </button>
          </div>
        </div>
      );
    case "removing":
      return (
        <div className="remove-place">
          <div className="remove-confirm" role="alertdialog" aria-label={REMOVE_SESSION} aria-busy="true">
            <p>{REMOVING}</p>
          </div>
        </div>
      );
    case "refused":
      return (
        <div className="notice refused remove-notice" role="alert">
          <p>{refusal?.sentence ?? ""}</p>
          {refusal !== null && refusal.detail !== "" && <p className="detail">{refusal.detail}</p>}
        </div>
      );
    case "unknown":
      return (
        <p className="notice unreadable remove-notice" role="alert">
          {REMOVE_UNKNOWN}
        </p>
      );
    case "idle":
      return null;
  }
}

// focusInView gives button the focus and scrolls the page only as far as
// showing it needs, not at all when it's in view: a browser's own scroll to
// a focused control can go further. The tests' DOM has no scrollIntoView.
function focusInView(button: HTMLButtonElement | null): void {
  if (button === null) {
    return;
  }
  button.focus({ preventScroll: true });
  if (typeof button.scrollIntoView === "function") {
    button.scrollIntoView({ block: "nearest", inline: "nearest" });
  }
}

// Cover is where the prompt stood on the screen when one of its buttons was
// pressed. id tells one press from the next: the prompt can be opened again by
// key and closed while a cover stands, and the first one's end mustn't end the
// second.
interface Cover {
  id: number;
  top: number;
  left: number;
  width: number;
  height: number;
}

// useCover keeps the prompt's place from handing a click to what lies under it
// once the prompt has gone or shrunk: a double click's second click was meant
// for the button. For SETTLE_MS after cover is called, an empty CardPlace, the
// guard a permission card has, stands there and takes no press, so the focus
// doesn't move either. Its place is on the screen, not in the page, since
// giving the focus back may scroll what's under the pointer. ended resolves
// once it's gone, at once when there's none.
function useCover(promptRef: RefObject<HTMLDivElement | null>): { shown: ReactNode; cover: () => void; ended: () => Promise<void> } {
  const [place, setPlace] = useState<Cover | null>(null);
  const last = useRef(0);
  const ending = useRef<Promise<void>>(Promise.resolve());
  const cover = () => {
    const prompt = promptRef.current;
    // Most of the tests' pages lay nothing out.
    if (prompt === null || typeof prompt.getBoundingClientRect !== "function") {
      return;
    }
    const { top, left, width, height } = prompt.getBoundingClientRect();
    const id = ++last.current;
    setPlace({ id, top, left, width, height });
    ending.current = new Promise((resolve) => {
      setTimeout(() => {
        setPlace((now) => (now?.id === id ? null : now));
        resolve();
      }, SETTLE_MS);
    });
  };
  // The page's policy blocks style attributes, not a script's own changes.
  const placed = (el: HTMLDivElement | null) => {
    if (el !== null && place !== null) {
      el.style.top = `${place.top}px`;
      el.style.left = `${place.left}px`;
      el.style.width = `${place.width}px`;
      el.style.height = `${place.height}px`;
    }
  };
  const shown = place !== null && (
    <CardPlace key={place.id}>
      <div className="remove-cover" ref={placed} />
    </CardPlace>
  );
  return { shown, cover, ended: () => ending.current };
}

// useRemoval holds a removal's state and gives the header's button, the notice
// an answer left, which scrolls with the header, and the prompt, which is drawn
// over what follows it. noticeRef is the notice's element while answered is
// true. One confirm sends one request; the answer is handled with the latest
// props the conversation had.
function useRemoval(removal: Removal | undefined): { button: ReactNode; notice: ReactNode; answered: boolean; noticeRef: RefObject<HTMLDivElement | null>; prompt: ReactNode } {
  const [state, setState] = useState<RemoveState>("idle");
  const [refusal, setRefusal] = useState<RemoveRefusal | null>(null);
  const latest = useRef(removal);
  if (removal !== undefined) {
    latest.current = removal;
  }
  const sending = useRef(false);
  const cancelRef = useRef<HTMLButtonElement | null>(null);
  const openerRef = useRef<HTMLButtonElement | null>(null);
  const promptRef = useRef<HTMLDivElement | null>(null);
  const noticeRef = useRef<HTMLDivElement | null>(null);
  const { shown: covered, cover, ended } = useCover(promptRef);
  // cancel closes the confirmation, sends nothing and gives the focus back to
  // the button that opened it.
  const cancel = () => {
    setState("idle");
    focusInView(openerRef.current);
  };
  const confirming = state === "confirming";
  const answered = (state === "refused" || state === "unknown") && removal !== undefined;

  // shown says this conversation is still the one on screen. App keys the
  // conversation by session, so another pick unmounts it; a removal that
  // answers after that reads the list but doesn't take the window home
  // from the session now shown.
  const shown = useRef(true);
  useEffect(() => {
    shown.current = true;
    return () => {
      shown.current = false;
    };
  }, []);

  // The confirmation takes focus, so Tab and Esc reach it at once.
  useEffect(() => {
    if (confirming) {
      focusInView(cancelRef.current);
    }
  }, [confirming]);

  // Esc closes the confirmation and sends nothing. It's taken on the way
  // down, before the page's own Esc, which would otherwise go home.
  useEffect(() => {
    if (!confirming) {
      return;
    }
    const onKey = (event: KeyboardEvent) => {
      if (event.key !== "Escape" || event.defaultPrevented) {
        return;
      }
      event.preventDefault();
      cancel();
    };
    document.addEventListener("keydown", onKey, true);
    return () => document.removeEventListener("keydown", onKey, true);
  }, [confirming]);

  const confirm = () => {
    const r = latest.current;
    if (r === undefined || sending.current) {
      return;
    }
    sending.current = true;
    cover();
    setState("removing");
    void removeSession(r.fetchFn, r.taskId).then(async (answer) => {
      // These two take the whole conversation off the page, and the cover with
      // it, so they wait for the cover to end.
      if (answer.result === "removed" || answer.result === "credential") {
        await ended();
      }
      sending.current = false;
      const now = latest.current ?? r;
      switch (answer.result) {
        case "removed":
          setState("idle");
          if (shown.current) {
            now.onRemoved();
          } else {
            now.onReadList();
          }
          return;
        case "refused":
          setRefusal({ sentence: answer.sentence, detail: answer.detail });
          setState("refused");
          return;
        case "credential":
          setState("idle");
          now.onRefused?.();
          return;
        case "unreadable":
          setState("unknown");
          now.onReadList();
          return;
      }
    });
  };

  const button =
    removal === undefined ? null : (
      <button
        type="button"
        className="remove-session"
        ref={openerRef}
        disabled={state === "removing"}
        aria-expanded={confirming}
        onClick={() => setState(confirming ? "idle" : "confirming")}
      >
        {REMOVE_SESSION}
      </button>
    );
  const view =
    removal === undefined && state !== "removing" ? null : (
      <RemoveView
        state={state}
        railName={removal?.railName ?? latest.current?.railName ?? ""}
        refusal={refusal}
        onConfirm={confirm}
        onCancel={() => {
          cover();
          cancel();
        }}
        cancelRef={cancelRef}
        promptRef={promptRef}
      />
    );
  return {
    button,
    notice: answered ? <div ref={noticeRef}>{view}</div> : null,
    answered,
    noticeRef,
    prompt: (
      <>
        {answered ? null : view}
        {covered}
      </>
    ),
  };
}

// TOOLS_SHORTCUT is the one key that shows and hides what a session ran, the same on
// Linux and macOS (Control, not Command, on a Mac). aria-keyshortcuts names
// it as assistive technology expects.
export const TOOLS_SHORTCUT = "Ctrl+O";
const TOOLS_SHORTCUT_ARIA = "Control+O";

// toolsLabel is the control's words, the menu's own (MoreMenu.tsx): what
// pressing it does, and its key.
export function toolsLabel(shown: boolean): string {
  return `${shown ? HIDE_TOOLS : SHOW_TOOLS} (${TOOLS_SHORTCUT})`;
}

// isToolsShortcut is Control and O with no other modifier.
export function isToolsShortcut(event: Pick<KeyboardEvent, "key" | "ctrlKey" | "metaKey" | "altKey" | "shiftKey">): boolean {
  return event.ctrlKey && !event.metaKey && !event.altKey && !event.shiftKey && event.key.toLowerCase() === "o";
}

export function Conversation({
  name,
  mark,
  gone,
  wait,
  conversation,
  state,
  card,
  footer,
  steps,
  toolsAtOpen = true,
  onToolsShown,
  open,
  onOpen,
  scroller,
  removal,
  earlier,
  presenceFailed = false,
}: Props) {
  const removing = useRemoval(removal);
  // A session's conversation opens with what it ran in view; App keys this view
  // by session, so each one opens that way. The line that says what it's doing
  // now, the card, the hand-off notice and the permission lines always show.
  const [toolsShown, setToolsShown] = useState(toolsAtOpen);
  useEffect(() => onToolsShown?.(toolsShown), [onToolsShown, toolsShown]);
  useEffect(() => {
    const onKey = (event: KeyboardEvent) => {
      if (event.defaultPrevented || event.repeat || !isToolsShortcut(event)) {
        return;
      }
      event.preventDefault();
      setToolsShown((shown) => !shown);
    };
    document.addEventListener("keydown", onKey);
    return () => document.removeEventListener("keydown", onKey);
  }, []);
  const column = useRef<HTMLDivElement | null>(null);
  const cards = useRef<HTMLDivElement | null>(null);
  const { button, low, lid, toNewest, left, folding, show, view } = useReadingPlace(column, cards);
  // The person has to see what came of a removal, wherever they've scrolled to.
  // This stands after useReadingPlace so that it runs after its hold.
  const { answered, noticeRef } = removing;
  useLayoutEffect(() => {
    if (answered && noticeRef.current !== null) {
      show(noticeRef.current);
    }
  }, [answered, noticeRef, show]);
  useScrollingKeys(scroller, column);
  const id = useId();
  const named = [`${id}title`, mark !== undefined ? `${id}mark` : "", wait?.line !== undefined ? `${id}line` : ""].filter((n) => n !== "").join(" ");
  const ran = conversation?.items.some((item) => item.kind === "burst") === true;
  // While the session is at work or waits on the person, and its record can be
  // read, a call without a result is still at work.
  const listed = gone === undefined && state !== "gone";
  const readable = conversation?.status === "ok";
  const live = listed && readable && (mark === "working" || mark === "waiting");
  // The line under the messages follows the state the header shows.
  const working = listed && mark === "working" && wait?.mark === undefined && conversation !== null && conversation.status !== "other_agent";
  // bunki-core gives a call as running only in the open turn, so these are that
  // turn's, whichever part of the conversation they began in.
  const calls = useMemo(() => (readable ? conversation.items.flatMap((item) => (hasRunning(item) ? (item.list ?? NO_CALLS) : NO_CALLS)) : NO_CALLS), [readable, conversation]);
  const newest = button !== null && (
    <div className="to-newest">
      <ToNewest shown={button} onPress={toNewest} button={lid} column={column} />
    </div>
  );
  // The header and the message box stay in view; the column between them
  // scrolls. It reads oldest first and ends with what waits on the person. On a
  // low window all three scroll as one, and the button comes last so it stands at
  // the lower edge wherever that is.
  return (
    <section className="conversation" aria-label="Conversation">
      <div className="conversation-top">
        <header role="group" aria-labelledby={named}>
          <h2 id={`${id}title`}>{name}</h2>
          {mark !== undefined && (
            <Mark task={gone === undefined ? { mark } : { mark, can_message: false, message_reason: gone }} wait={wait?.mark} wordId={`${id}mark`} />
          )}
          {removing.button}
          {wait?.line !== undefined && (
            <p className={wait.stale === true ? "conversation-wait stale" : "conversation-wait"} id={`${id}line`} title={wait.stale === true ? STALE_TITLE : undefined}>
              {wait.line}
            </p>
          )}
          {wait?.items !== undefined && (
            <ul className={wait.stale === true ? "conversation-wait-items stale" : "conversation-wait-items"}>
              {wait.items.map((item, i) => (
                <li key={i}>{item}</li>
              ))}
              {wait.recorded !== undefined && <li className="conversation-wait-recorded">{wait.recorded}</li>}
            </ul>
          )}
        </header>
        {steps !== undefined && <StepLine state={steps} />}
        {presenceFailed && (
          <p className="notice" role="status">
            {PRESENCE_FAILED}
          </p>
        )}
        {state === "gone" && <p className="notice">This session is no longer listed.</p>}
        {conversation === null && state === "loading" && <p className="notice">Loading...</p>}
        {ran && (
          <p className="tools-control">
            <button type="button" aria-pressed={toolsShown} aria-keyshortcuts={TOOLS_SHORTCUT_ARIA} onClick={() => setToolsShown((shown) => !shown)}>
              {toolsLabel(toolsShown)}
            </button>
          </p>
        )}
        {removing.notice}
      </div>
      {removing.prompt}
      <div className="conversation-view">
        <div className="conversation-column" ref={column} role="group" aria-labelledby={`${id}title`} tabIndex={0}>
          <div className="conversation-flow">
            {conversation !== null && <Body conversation={conversation} toolsShown={toolsShown} live={live} working={working} earlier={earlier} open={open} onOpen={onOpen} onFold={folding} />}
            {/* The page's own messages go here, after the last item and before
                the cards. It's empty as yet. */}
            <div className="conversation-own" />
            <WorkingLine calls={calls} working={working} />
            <div className="conversation-cards" ref={cards}>
              <InColumn value={view}>{card}</InColumn>
            </div>
          </div>
          {!low && newest}
        </div>
      </div>
      <div className="conversation-foot">
        <Left value={left}>{footer}</Left>
      </div>
      {low && newest}
    </section>
  );
}

// NO_CALLS is one list for every place without calls.
const NO_CALLS: readonly CallFact[] = [];

// RECORD_GONE stands under the messages an open conversation keeps when its
// record goes.
export const RECORD_GONE = "This session's record is no longer on this computer.";

interface BodyProps {
  conversation: ConversationDoc;
  toolsShown: boolean;
  // live says that a call without a result is still at work.
  live: boolean;
  // working says the line of what the session is doing now stands under the
  // items.
  working: boolean;
  earlier?: Earlier | undefined;
  // open is the id of the call that's open, and onOpen a press on a row that can
  // be opened. Without onOpen no row can.
  open?: string | undefined;
  onOpen?: ((row: Pressed) => void) | undefined;
  onFold: () => void;
}

// Body shows the record's items, oldest first, with Earlier messages over
// them. What the session ran shows only while toolsShown. Items the page keeps
// of a record that went stay, with the sentence for that under them.
function Body({ conversation, toolsShown, live, working, earlier, open, onOpen, onFold }: BodyProps) {
  const lost = isLost(conversation);
  if (conversation.items.length === 0 && conversation.status !== "ok") {
    return <Without conversation={conversation} />;
  }
  return (
    <>
      {earlier !== undefined && !lost && conversation.earlier === true && <EarlierControl earlier={earlier} />}
      <Items items={conversation.items} toolsShown={toolsShown} live={live} working={working} open={open} onOpen={onOpen} onFold={onFold} />
      {conversation.status === "nothing_recorded" ? <p className="notice">{RECORD_GONE}</p> : <Without conversation={conversation} />}
    </>
  );
}

// Without says why a record gives no items, or no more of them.
function Without({ conversation }: { conversation: ConversationDoc }) {
  switch (conversation.status) {
    case "nothing_recorded":
      return <p className="notice">Nothing recorded yet.</p>;
    case "other_agent":
      return <p className="notice">This agent's conversation can't be shown yet.</p>;
    case "unreadable":
      return <p className="notice">Couldn't read this session's record: {conversation.error ?? "unknown error"}</p>;
    case "ok":
      return null;
  }
}

// Items draws the items. The line of a turn without a closing message gives way
// to the one that says what the session is doing now. Only the item that holds
// the open call is told of it, so a press doesn't draw the others again. ofAgent
// says that an agent of the session wrote the messages, not the session.
export function Items({ items, toolsShown, live, working, ofAgent = false, open, onOpen, onFold }: Pick<BodyProps, "toolsShown" | "live" | "working" | "open" | "onOpen" | "onFold"> & { items: Item[]; ofAgent?: boolean }) {
  // An item can come after midnight before useToday has looked for the new day.
  // The last item may have no time, so every item's counts. Only a new day
  // draws the items anew.
  const today = dayOf(items.reduce((latest, i) => Math.max(latest, Date.parse(i.time ?? "") || 0), useToday()));
  const shown = items.filter((item) => (toolsShown || item.kind !== "burst") && !(working && item.kind === "no_closing"));
  const days = firstOfDay(shown);
  return (
    <ol className="items">
      {shown.map((item) => (
        <Fragment key={item.id}>
          {days.has(item) && <DayLine time={item.time ?? ""} today={today} />}
          <ItemView item={item} today={today} live={live && hasRunning(item)} ofAgent={ofAgent} open={open !== undefined && holds(item, open) ? open : undefined} onOpen={onOpen} onFold={onFold} />
        </Fragment>
      ))}
    </ol>
  );
}

// holds says that an item lists the call.
function holds(item: Item, call: string): boolean {
  return item.list?.some((c) => c.id === call) === true;
}

// isMessage says that an item is something a person, another session or the
// agent wrote.
function isMessage(item: Item): boolean {
  return item.kind === "prompt" || item.kind === "asked" || item.kind === "message" || item.kind === "closing";
}

// firstOfDay is each message that's the first of its day among those shown. A
// time the page can't read begins no day.
function firstOfDay(items: Item[]): Set<Item> {
  const first = new Set<Item>();
  let last: number | undefined;
  for (const item of items) {
    const at = isMessage(item) && item.time !== undefined ? Date.parse(item.time) : Number.NaN;
    if (Number.isNaN(at)) {
      continue;
    }
    if (last === undefined || !sameDay(last, at)) {
      first.add(item);
    }
    last = at;
  }
  return first;
}

// DayLine is the day and time over a day's first message. It's an element of
// its own with no item's id: it goes from its message when earlier ones of that
// day load, and the reading place is kept by the message.
function DayLine({ time, today }: { time: string; today: number }) {
  return (
    <li className="day-line">
      <time dateTime={time}>{dayWords(Date.parse(time), today)}</time>
    </li>
  );
}

// What a screen reader hears before a message, where the eye sees its side and
// shape. The record doesn't say who sent a session's messages: another session
// can, so the page doesn't say "you".
export const REQUEST = "Request";
export const SENT = "Sent to the session";
export const THE_SESSION = "The session";

// ItemView renders one item. Everything from the record goes in as text
// children, which React escapes, so nothing a record holds becomes HTML.
// Text the agent wrote goes through AgentText, which reads it as Markdown
// into React elements; a person's prompt stays plain text.
// Each element carries the item's id (data-item), which the reading place is
// kept by (conversationOrder.ts).
// It's drawn again only when something in it changes: the page keeps an item
// that a read didn't change (conversationParts.ts), and live is true only for a
// run with a call at work.
const ItemView = memo(function ItemView({ item, today, live, ofAgent, open, onOpen, onFold }: { item: Item; today: number; live: boolean; ofAgent: boolean } & Pick<BodyProps, "open" | "onOpen" | "onFold">) {
  useRedrawCount("item", item.id);
  switch (item.kind) {
    case "asked":
      return <AskedItem item={item} />;
    case "prompt":
      return (
        <li data-item={item.id} className={item.request ? "prompt request" : "prompt"}>
          <p className="message-by">{item.request ? REQUEST : SENT}</p>
          <p className="text">{item.text ?? ""}</p>
          <MessageTools time={item.time} text={item.text ?? ""} />
        </li>
      );
    case "burst":
      return (
        <li data-item={item.id} className="burst">
          <Rows list={item.list ?? NO_CALLS} more={item.list === undefined ? item.calls : item.more} live={live} open={open} onOpen={onOpen} onFold={onFold} />
        </li>
      );
    // A message is text the session wrote before something else in the same
    // turn; the closing message is the turn's last text. Both show the same way.
    case "message":
    case "closing":
      return (
        <li data-item={item.id} className={item.kind}>
          <p className="message-by">{ofAgent ? THE_AGENT : THE_SESSION}</p>
          <AgentText text={item.text ?? ""} />
          <MessageTools time={item.time} text={item.text ?? ""} />
        </li>
      );
    case "no_closing":
      return <li data-item={item.id} className="no-closing">No closing message yet.</li>;
    case "permission":
      return (
        <li data-item={item.id} className="permission-line" tabIndex={item.time ? 0 : undefined}>
          <span className="permission-words" title={item.tool === QUESTION_TOOL ? undefined : item.tool || undefined}>
            {permissionLine(item)}
          </span>
          <Time time={item.time} today={today} />
        </li>
      );
    case "unknown_command":
      return (
        <li data-item={item.id} className="notice unknown-command" role="alert">
          {unknownCommandLine(item)}
          <Time time={item.time} today={today} />
        </li>
      );
    case "omitted":
      return (
        <li data-item={item.id} className="notice">
          Something is left out here: this part of the {ofAgent ? "agent's" : "session's"} record is too long for bunki to show.
        </li>
      );
  }
});

// unknownCommandLine says the session stopped on a command its workspace
// doesn't have, as a skill whose plugin the workspace doesn't enable is.
export function unknownCommandLine(item: Item): string {
  return `This session didn't run ${item.text ?? ""}: its workspace doesn't have that command, so nothing ran. Start the request again as a plain request, or in a workspace that enables the skill.`;
}

// QUESTION_TOOL is the tool an agent asks the person a question with.
const QUESTION_TOOL = "AskUserQuestion";

// REFUSED says why bunki refused a request, by the core's word. bunki knows
// that a conversation is open only from what its windows say, and their word
// can come late or get lost, so the first two say what bunki saw. The core
// refuses the requests before it interrupts, stops or ends a session, and that
// can still fail, so those two say it was under way.
const REFUSED = new Map([
  ["not_open", "bunki saw nobody with this conversation open"],
  ["left", "bunki saw nobody return to this conversation in time"],
  ["no_answer", "nobody answered in time"],
  ["interrupted", "the session was being interrupted"],
  ["stopped", "the session was being stopped or ended"],
  ["bunki_closed", "bunki closed"],
  ["cannot_show", "bunki couldn't show it"],
]);

// permissionLine says how a permission request or a question bunki held ended,
// in the card's words for it and with the card's text. The core writes withdrawn, and refused with
// exited, for an answer of the person's that it had to drop too, so both say that
// none reached the session. allowed, denied, answered and dismissed say what the
// person did: their reply was on its way, which doesn't prove that the session
// read it.
export function permissionLine(item: Item): string {
  const tool = item.tool ?? "";
  const text = item.text ?? "";
  const question = tool === QUESTION_TOOL;
  const { doing, request } = question ? { doing: "a question", request: "question" } : endedWords(tool);
  const requestAtStart = `${request.charAt(0).toUpperCase()}${request.slice(1)}`;
  // Some lines have no text: one read back from a session's log, and one of a
  // request that bunki couldn't read.
  const line = (words: string) => (text === "" ? `${words}.` : `${words}: ${text}`);
  switch (item.outcome) {
    case "allowed":
      return line(`Allowed ${doing}`);
    case "denied":
      return line(`Denied ${doing}`);
    case "answered":
      return line(`You answered the ${request}`);
    case "dismissed":
      return line(`You closed the ${request} without an answer`);
    case "declined":
      return line(question ? "Question closed by your message" : `${requestAtStart} declined by your message`);
    case "withdrawn":
      return line(`The session took back its ${request} before an answer reached it`);
    case "refused": {
      if (item.reason === "exited") {
        const said = "No answer reached the session, because its process had exited or was ending.";
        return text === "" ? said : `${said} The ${request} was: ${text}`;
      }
      const why = REFUSED.get(item.reason ?? "");
      return line(`bunki refused the ${request}${why === undefined ? "" : ` because ${why}`}`);
    }
    // Only the sessions niwa runs have this line, and it keeps its own form.
    case "ended_in_session":
      return `${question ? "Question ended" : `${requestAtStart} answered or ended`} in the session: ${text}`;
    default:
      return line(question ? "Question ended" : `${requestAtStart} ended`);
  }
}

// Time shows a line's time after its words, with the day when that isn't today.
function Time({ time, today }: { time?: string | undefined; today: number }) {
  if (!time) {
    return null;
  }
  return (
    <>
      {" "}
      <time dateTime={time}>{timeWords(time, today)}</time>
    </>
  );
}
