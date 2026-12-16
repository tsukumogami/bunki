import { useEffect, useState, type ReactNode } from "react";
import { Mark } from "./Mark";
import { StepLine, type StepLineState } from "./StepLine";
import type { Conversation as ConversationDoc, Item, Mark as MarkValue } from "./types";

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
  conversation: ConversationDoc | null;
  state: ConversationState;
  // card is the permission request the task waits on, or the hand-off
  // notice of a wait the page can't answer, shown between the conversation
  // and the controls.
  card?: ReactNode;
  // footer holds the controls under the conversation.
  footer?: ReactNode;
  // steps is the task's workflow step, shown under the header; none shows
  // nothing.
  steps?: StepLineState | undefined;
  // toolsAtOpen shows tool calls from the start; they open hidden.
  toolsAtOpen?: boolean;
}

// TOOLS_SHORTCUT is the one key that shows and hides tool calls, the same on
// Linux and macOS (Control, not Command, on a Mac). aria-keyshortcuts names
// it as assistive technology expects.
export const TOOLS_SHORTCUT = "Ctrl+O";
const TOOLS_SHORTCUT_ARIA = "Control+O";

// toolsLabel is the control's words: what pressing it does, and its key.
export function toolsLabel(shown: boolean): string {
  return `${shown ? "Hide" : "Show"} tool calls (${TOOLS_SHORTCUT})`;
}

// isToolsShortcut is Control and O with no other modifier.
export function isToolsShortcut(event: Pick<KeyboardEvent, "key" | "ctrlKey" | "metaKey" | "altKey" | "shiftKey">): boolean {
  return event.ctrlKey && !event.metaKey && !event.altKey && !event.shiftKey && event.key.toLowerCase() === "o";
}

export function Conversation({ name, mark, gone, conversation, state, card, footer, steps, toolsAtOpen = false }: Props) {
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
  return (
    <section className="conversation" aria-label="Conversation">
      <header>
        <h2>{name}</h2>
        {mark !== undefined && <Mark task={gone === undefined ? { mark } : { mark, can_message: false, message_reason: gone }} />}
      </header>
      {steps !== undefined && <StepLine state={steps} />}
      {state === "gone" && <p className="notice">This session is no longer listed.</p>}
      {conversation === null && state === "loading" && <p className="notice">Loading...</p>}
      {conversation !== null && <Body conversation={conversation} toolsShown={toolsShown} onToggleTools={() => setToolsShown((shown) => !shown)} />}
      {card}
      {footer}
    </section>
  );
}

// Body shows the record's items. Tool-call lines show only while toolsShown;
// the control above the items says how many there are and toggles them, as
// TOOLS_SHORTCUT does.
function Body({ conversation, toolsShown, onToggleTools }: { conversation: ConversationDoc; toolsShown: boolean; onToggleTools: () => void }) {
  switch (conversation.status) {
    case "nothing_recorded":
      return <p className="notice">Nothing recorded yet.</p>;
    case "other_agent":
      return <p className="notice">This agent's conversation can't be shown yet.</p>;
    case "unreadable":
      return <p className="notice">Couldn't read this session's record: {conversation.error ?? "unknown error"}</p>;
    case "ok": {
      const bursts = conversation.items.filter((item) => item.kind === "burst").length;
      return (
        <>
          {bursts > 0 && (
            <p className="tools-control">
              <button type="button" aria-pressed={toolsShown} aria-keyshortcuts={TOOLS_SHORTCUT_ARIA} onClick={onToggleTools}>
                {toolsLabel(toolsShown)}
              </button>
            </p>
          )}
          <ol className="items">
            {conversation.items
              .filter((item) => toolsShown || item.kind !== "burst")
              .map((item) => (
                <ItemView key={item.id} item={item} />
              ))}
          </ol>
        </>
      );
    }
  }
}

// ItemView renders one item. Everything from the record goes in as text
// children, which React escapes, so nothing a record holds becomes HTML.
function ItemView({ item }: { item: Item }) {
  switch (item.kind) {
    case "prompt":
      return (
        <li className={item.request ? "prompt request" : "prompt"}>
          <p className="label">
            {item.request ? "Request" : "Prompt"}
            <Time time={item.time} />
          </p>
          <p className="text">{item.text ?? ""}</p>
        </li>
      );
    case "burst":
      return <li className="burst">{burstLine(item)}</li>;
    case "closing":
      return (
        <li className="closing">
          <p className="label">
            Closing message
            <Time time={item.time} />
          </p>
          <p className="text">{item.text ?? ""}</p>
        </li>
      );
    case "no_closing":
      return <li className="no-closing">No closing message yet.</li>;
    case "permission":
      return (
        <li className="permission-line">
          {permissionLine(item)}
          <Time time={item.time} />
        </li>
      );
    case "unknown_command":
      return (
        <li className="notice unknown-command" role="alert">
          {unknownCommandLine(item)}
          <Time time={item.time} />
        </li>
      );
  }
}

// unknownCommandLine says the session stopped on a command its workspace
// doesn't have, as a skill whose plugin the workspace doesn't enable is.
export function unknownCommandLine(item: Item): string {
  return `This session didn't run ${item.text ?? ""}: its workspace doesn't have that command, so nothing ran. Start the request again as a plain request, or in a workspace that enables the skill.`;
}

// permissionLine says how a permission request bunki held ended, with its
// tool and the card's text.
export function permissionLine(item: Item): string {
  const tool = item.tool ?? "";
  const text = item.text ?? "";
  switch (item.outcome) {
    case "allowed":
      return `Allowed ${tool}: ${text}`;
    case "denied":
      return `Denied ${tool}: ${text}`;
    case "declined":
      return `${tool} request declined by your message: ${text}`;
    default:
      return `${tool} request answered or ended in the session: ${text}`;
  }
}

// burstLine reads "<n> tool call(s): <tools>", the tools named once each in
// the order they were first used.
export function burstLine(item: Item): string {
  const calls = item.calls ?? 0;
  const tools = (item.tools ?? []).join(", ");
  return `${calls} ${calls === 1 ? "tool call" : "tool calls"}: ${tools}`;
}

// Time shows a line's time as plain text, as the record gave it.
function Time({ time }: { time?: string | undefined }) {
  if (!time) {
    return null;
  }
  return (
    <>
      {" "}
      <time dateTime={time}>{time}</time>
    </>
  );
}
