import { Fragment, useEffect, useId, useLayoutEffect, useMemo, useRef, useState, type ReactNode, type RefObject } from "react";
import { AgentText } from "./markdown";
import { InColumn, SETTLE_MS } from "./cardPlace";
import { Left, OwnPlace, TextPlace, useReadingPlace, useScrollingKeys, type NewestButton } from "./conversationOrder";
import { ConversationHeader, HeaderLines, WaitItems } from "./ConversationHeader";
import { MessageTools } from "./MessageTools";
import { MoreMenu } from "./MoreMenu";
import { useRemoveQuestion, type Removal } from "./RemoveQuestion";
import type { StepLineState } from "./StepLine";
import { dayWords, sameDay, timeWords, useToday } from "./times";
import { endedWords } from "./toolWords";
import type { Conversation as ConversationDoc, Item, Mark as MarkValue } from "./types";
import type { SessionWait } from "./waits";

// A failed read isn't a state here: the page says "bunki isn't responding."
// once, in the list region, and the conversation keeps what it shows.
export type ConversationState = "loading" | "shown" | "gone";

interface Props {
  name: string;
  // mark is the task's mark from the latest list; none before the list is
  // read.
  mark?: MarkValue | undefined;
  // cantTell says nothing says yet what the session does now, so its state
  // reads Can't tell: while the connection is lost, and after it until the
  // session's wait is read again.
  cantTell?: boolean | undefined;
  // gone is the reason the task can't take messages, shown in place of the
  // mark; undefined while it can.
  gone?: string | undefined;
  // wait is what the session's wait says (waits.ts): the mark it draws in
  // place of the harness mark, the line under the header, and after the last
  // message every item of the wait with when it was recorded. None draws the
  // harness mark alone.
  wait?: SessionWait | undefined;
  conversation: ConversationDoc | null;
  state: ConversationState;
  // card is what the task waits on: its permission request, its question, or
  // the hand-off notice of a wait the page can't answer. It shows after the
  // newest item, over the message box.
  card?: ReactNode;
  // footer holds the message box, which stays under the column that scrolls.
  footer?: ReactNode;
  // steps is the task's workflow step, shown in the header; none shows
  // nothing.
  steps?: StepLineState | undefined;
  // toolsAtOpen shows tool calls from the start; they open hidden.
  toolsAtOpen?: boolean;
  // scroller is the main area, which the conversation fills. A key that
  // scrolls, pressed there, scrolls the conversation's column.
  scroller?: RefObject<HTMLElement | null> | undefined;
  // removal offers Remove session in the header's menu; without it, as for a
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
function EarlierControl({ earlier }: { earlier: Earlier }) {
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

// isToolsShortcut is Control and O with no other modifier, the one key that
// shows and hides tool calls, the same on Linux and macOS (Control, not
// Command, on a Mac). The menu's item names it in aria-keyshortcuts.
export function isToolsShortcut(event: Pick<KeyboardEvent, "key" | "ctrlKey" | "metaKey" | "altKey" | "shiftKey">): boolean {
  return event.ctrlKey && !event.metaKey && !event.altKey && !event.shiftKey && event.key.toLowerCase() === "o";
}

export function Conversation({
  name,
  mark,
  cantTell = false,
  gone,
  wait,
  conversation,
  state,
  card,
  footer,
  steps,
  toolsAtOpen = false,
  scroller,
  removal,
  earlier,
  presenceFailed = false,
}: Props) {
  const dots = useRef<HTMLButtonElement | null>(null);
  const { ask, removing, open, question, notice, reason, told } = useRemoveQuestion(removal, dots);
  // A session's conversation opens with its tool calls hidden; App keys this
  // view by session, so each one opens that way. The card, the hand-off
  // notice and the permission lines aren't tool calls and always show.
  const [toolsShown, setToolsShown] = useState(toolsAtOpen);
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
  const [own, setOwn] = useState<HTMLElement | null>(null);
  const [texts, setTexts] = useState<HTMLElement | null>(null);
  const { button, low, lid, toNewest, left, show, view } = useReadingPlace(column, cards);
  // The person has to see what came of a removal, wherever they've scrolled to.
  // This stands after useReadingPlace so that it runs after its hold.
  const answered = notice !== null;
  useLayoutEffect(() => {
    if (answered && told.current !== null) {
      show(told.current);
    }
  }, [answered, told, show]);
  // All of a refusal's reason, once asked for, takes the view and the focus.
  const { shown: reasonShown, box: reasonBox } = reason;
  useLayoutEffect(() => {
    if (reasonShown && reasonBox.current !== null) {
      show(reasonBox.current);
      reasonBox.current.focus({ preventScroll: true });
    }
  }, [reasonShown, reasonBox, show]);
  const textPlace = useMemo(() => ({ at: texts, show }), [texts, show]);
  useScrollingKeys(scroller, column);
  const id = useId();
  const nameId = `${id}title`;
  const lineId = `${id}line`;
  const bursts = conversation?.status === "ok" ? conversation.items.filter((item) => item.kind === "burst").length : 0;
  const newest = button !== null && (
    <div className="to-newest">
      <ToNewest shown={button} onPress={toNewest} button={lid} column={column} />
    </div>
  );
  // The header and the message box stay in view; the column between them
  // scrolls. It reads oldest first and ends with what waits on the person. On a
  // low window all but the header scrolls as one, and the button comes last so it
  // stands at the lower edge wherever that is. The question before a removal lies
  // over all of it, so nothing under it can be used.
  return (
    <>
      <ConversationHeader
        name={name}
        nameId={nameId}
        lineId={lineId}
        mark={mark}
        cantTell={cantTell}
        gone={gone}
        wait={wait}
        steps={steps}
        menu={<MoreMenu button={dots} hasTools={bursts > 0} toolsShown={toolsShown} onTools={() => setToolsShown((shown) => !shown)} onRemove={ask} removing={removing} />}
        inert={open}
      />
      <section className="conversation" aria-label="Conversation" inert={open}>
        <HeaderLines
          lineId={lineId}
          wait={wait}
          presenceFailed={presenceFailed}
          unlisted={state === "gone"}
          loading={conversation === null && state === "loading"}
          notice={notice}
        />
        <div className="conversation-view">
          <div className="conversation-column" ref={column} role="group" aria-labelledby={nameId} tabIndex={0}>
            <div className="conversation-flow">
              {conversation !== null && <Body conversation={conversation} toolsShown={toolsShown} earlier={earlier} />}
              {/* The message box draws the message that waits here, after the
                  last item. */}
              <div className="conversation-own" ref={setOwn} />
              <div className="conversation-texts" ref={setTexts} />
              {reason.whole}
              <WaitItems lineId={lineId} wait={wait} />
              <div className="conversation-cards" ref={cards}>
                <InColumn value={view}>{card}</InColumn>
              </div>
            </div>
            {!low && newest}
          </div>
        </div>
        <div className="conversation-foot">
          <OwnPlace value={own}>
            <TextPlace value={textPlace}>
              <Left value={left}>{footer}</Left>
            </TextPlace>
          </OwnPlace>
        </div>
        {low && newest}
      </section>
      {question}
    </>
  );
}

// Body shows the record's items, oldest first, with Earlier messages over
// them. Tool-call lines show only while toolsShown.
function Body({ conversation, toolsShown, earlier }: { conversation: ConversationDoc; toolsShown: boolean; earlier?: Earlier | undefined }) {
  // An item can come after midnight before useToday has looked for the new day.
  // The last item may have no time, so every item's counts.
  const today = conversation.items.reduce((latest, i) => Math.max(latest, Date.parse(i.time ?? "") || 0), useToday());
  switch (conversation.status) {
    case "nothing_recorded":
      return <p className="notice">Nothing recorded yet.</p>;
    case "other_agent":
      return <p className="notice">This agent's conversation can't be shown yet.</p>;
    case "unreadable":
      return <p className="notice">Couldn't read this session's record: {conversation.error ?? "unknown error"}</p>;
    case "ok": {
      const shown = conversation.items.filter((item) => toolsShown || item.kind !== "burst");
      const days = firstOfDay(shown);
      return (
        <>
          {earlier !== undefined && conversation.earlier === true && <EarlierControl earlier={earlier} />}
          <ol className="items">
            {shown.map((item) => (
              <Fragment key={item.id}>
                {days.has(item) && <DayLine time={item.time ?? ""} today={today} />}
                <ItemView item={item} today={today} />
              </Fragment>
            ))}
          </ol>
        </>
      );
    }
  }
}

// isMessage says that an item is something a person, another session or the
// agent wrote.
function isMessage(item: Item): boolean {
  return item.kind === "prompt" || item.kind === "message" || item.kind === "closing";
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
function ItemView({ item, today }: { item: Item; today: number }) {
  switch (item.kind) {
    case "prompt":
      return (
        <li data-item={item.id} className={item.request ? "prompt request" : "prompt"}>
          <p className="message-by">{item.request ? REQUEST : SENT}</p>
          <p className="text">{item.text ?? ""}</p>
          <MessageTools time={item.time} text={item.text ?? ""} />
        </li>
      );
    case "burst":
      return <li data-item={item.id} className="burst">{burstLine(item)}</li>;
    // A message is text the session wrote before something else in the same
    // turn; the closing message is the turn's last text. Both show the same way.
    case "message":
    case "closing":
      return (
        <li data-item={item.id} className={item.kind}>
          <p className="message-by">{THE_SESSION}</p>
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
          Something is left out here: this part of the session's record is too long for bunki to show.
        </li>
      );
  }
}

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

// burstLine reads "<n> tool call(s): <tools>", the tools named once each in
// the order they were first used.
export function burstLine(item: Item): string {
  const calls = item.calls ?? 0;
  const tools = (item.tools ?? []).join(", ");
  return `${calls} ${calls === 1 ? "tool call" : "tool calls"}: ${tools}`;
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
