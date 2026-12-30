import { useContext, type RefObject } from "react";
import type { Fetch } from "./api";
import { useConversations } from "./conversations";
import { foundIn, seeks } from "./find";
import { FindField, FOUND_NONE } from "./FindField";
import { Folded } from "./folded";
import { groupHeadings, type GroupName, type OverviewGroup } from "./groups";
import type { Rail, TreeNode } from "./lineage";
import { lastLineText } from "./markdown";
import { Mark, markWord } from "./Mark";
import { NOTIFICATIONS_OFF } from "./notify";
import { ago } from "./rowSentences";
import { TREE_UNREADABLE } from "./SessionTree";
import { settles } from "./settle";
import { HELD_UNREADABLE, LOST, REQUESTS_IN_TERMINAL } from "./TaskList";
import type { Conversation as ConversationDoc, TaskEntry, TaskList as TaskListDoc } from "./types";
import type { SessionWait, SessionWaits } from "./waits";

export const OVERVIEW_HEADING = "Overview";
export const LOADING_SESSIONS = "Loading sessions...";
export const NO_SESSIONS = "No sessions yet.";
export const NEW_SESSION = "New session";

const WORKING = markWord({ mark: "working" });
const WILL_RESUME = markWord({ mark: "your_turn" }, false, "wait");
const STUCK = markWord({ mark: "your_turn" }, false, "unarmed");
const REPLIED = markWord({ mark: "your_turn" });

// CLOSING_TICKS is how many of the page's refreshes go by before the closing
// messages are all read again. A session that replies is read as it comes, so this
// is only for one that took a whole turn between two refreshes and for a read
// that failed. Overview has every session that replied, and they're read one at a
// time, so reading them all each time could go on without a pause.
export const CLOSING_TICKS = 6;

// countsLine is the line under the heading: how many sessions work, and how
// many wait on the person, in the count's own text (waitingCount.ts), then a
// sentence for each thing that number may lack.
export function countsLine(working: number, waiting: string, why: readonly string[]): string {
  return [`${working} working, ${waiting === "" ? "0" : waiting} waiting on you.`, ...why].join(" ");
}

// CHILD_WORDS are the words a parent's entry counts its children by, in the order
// it says them, each with how it reads after a number.
const CHILD_WORDS: readonly (readonly [word: string, counted: string])[] = [
  [WORKING, "working"],
  ["Waiting on you", "waiting on you"],
  [STUCK, "stuck"],
  [REPLIED, "replied"],
  [WILL_RESUME, "will resume"],
  ["Not running", "not running"],
  ["Can't tell", "can't tell"],
  ["Session gone", "gone"],
];

// childrenLine counts the sessions right under one by the word each reads, as in
// "1 working, 1 will resume"; empty for a session with none. Those in untold read
// Can't tell.
export function childrenLine(children: readonly TaskEntry[], waits: SessionWaits | undefined, untold: ReadonlySet<string> = new Set()): string {
  const words = children.map((t) => markWord(t, untold.has(t.id), waits?.get(t.id)?.mark));
  return CHILD_WORDS.map(([word, counted]) => ({ n: words.filter((w) => w === word).length, counted }))
    .filter(({ n }) => n > 0)
    .map(({ n, counted }) => `${n} ${counted}`)
    .join(", ");
}

// SENTENCED are the words a wait gives. A session that reads any other, as one
// that's gone, says nothing of the wait it had.
const SENTENCED: ReadonlySet<string> = new Set(["Waiting on you", WILL_RESUME, STUCK]);

// secondLine is what an entry says under its name, from what the page already
// holds. A session that replied has its closing message's line alone. One whose
// wait has a sentence (SessionWait) has that, then its children counted; what it
// asks is only named, since the question is on the Waiting screen. Their heading
// says the state, and shown false has the entry's mark carry the word for a
// screen reader. Any other has its state's word, then the wait's line for one that
// will resume, then its children counted.
export function secondLine(word: string, wait: SessionWait | undefined, closing: string, children: string): { shown: boolean; rest: string } {
  if (word === REPLIED) {
    return { shown: false, rest: closing };
  }
  const sentence = SENTENCED.has(word) ? wait?.sentence : undefined;
  const parts = [sentence ?? (word === WILL_RESUME ? (wait?.line ?? "") : ""), children].filter((p) => p !== "");
  return { shown: sentence === undefined, rest: parts.map((p) => (/[.!?]$/.test(p) ? p : `${p}.`)).join(" ") };
}

// childrenOf is each session's children in the tree, by its id.
// It goes by a list and not by calling itself, so a long chain can't run out of
// stack.
function childrenOf(rail: Rail): Map<string, TaskEntry[]> {
  const found = new Map<string, TaskEntry[]>();
  const nodes: TreeNode[] = rail.arranged.groups.flatMap((g) => g.nodes);
  for (let node = nodes.pop(); node !== undefined; node = nodes.pop()) {
    found.set(node.task.id, node.children.map((c) => c.task));
    for (const child of node.children) {
      nodes.push(child);
    }
  }
  return found;
}

// closingLine is the last thing a session that replied said:
// the last line with words in it of the conversation's last closing message,
// which is where a session's closing message usually asks its question.
// The line reads as the conversation shows the message, without its Markdown
// marks. Empty when the conversation has no closing message with words, or
// when a part of the record left out as too long comes after it, since that
// part may be a later one.
export function closingLine(conversation: ConversationDoc | undefined): string {
  if (conversation?.status !== "ok") {
    return "";
  }
  for (let i = conversation.items.length - 1; i >= 0; i--) {
    const item = conversation.items[i];
    if (item?.kind === "omitted") {
      return "";
    }
    if (item?.kind !== "closing") {
      continue;
    }
    const last = lastLineText(item.text ?? "");
    if (last !== "") {
      return last;
    }
  }
  return "";
}

interface Props {
  // list is the latest session list; null until the first read answers.
  list: TaskListDoc | null;
  rail: Rail;
  // groups are the sessions by state (useGroups). App keeps them, so they
  // outlive this screen.
  groups: readonly OverviewGroup[];
  // untold are the sessions whose state isn't known yet after a lost connection
  // (useGroups).
  untold: ReadonlySet<string>;
  onSelect: (id: string) => void;
  // onNew opens the new-session form, for a workspace with no session yet.
  // Without it there's no way to start one, as while a setup item is failing.
  onNew?: (() => void) | undefined;
  notificationsOff?: boolean | undefined;
  // now is the time ages are counted from, in milliseconds; the time of the
  // draw when it isn't given.
  now?: number | undefined;
  fetchFn?: Fetch | undefined;
  // tick is the page's refresh count.
  tick?: number | undefined;
  onRefused?: (() => void) | undefined;
  // find is what's typed in the search field, which only shows while the list,
  // with a field of its own, is folded.
  find?: { text: string; onText: (text: string) => void; input?: RefObject<HTMLInputElement | null> } | undefined;
}

// troubles are what's wrong with the list, in the session list's own words.
// The list announces them, so here they're plain text.
function troubles(list: TaskListDoc | null, rail: Rail, notificationsOff: boolean): string[] {
  if (list === null) {
    return [];
  }
  const lines = list.problems.map((p) => `${p.subject}: ${p.error}`);
  if (rail.arranged.groups.some((g) => g.unreadable)) {
    lines.push(TREE_UNREADABLE);
  }
  if (list.held_unreadable === true) {
    lines.push(HELD_UNREADABLE);
  }
  if (list.requests_in_terminal === true) {
    lines.push(REQUESTS_IN_TERMINAL);
  }
  if (notificationsOff) {
    lines.push(NOTIFICATIONS_OFF);
  }
  return lines;
}

// Overview is what the main area shows while no session is open and no other
// screen is asked for: every session of the workspace once, a child too, under
// a heading for its state. What a session asks is on the Waiting screen; an
// entry here only opens its session.
//
// An entry is the name on one line, then what it's doing (secondLine), which wraps.
// When that grows by a line the entries below move, and useSettle drops a press
// meant for one of them. The lost line stands where the counts do, so it moves
// nothing when it comes.
//
// The headings and the entries are one run of siblings, so an entry that goes
// to another group is the same element there and keeps the focus.
//
// While something is sought here, the sessions that have the name stand in that
// run instead, with no heading, and each says its state's word alone. The field
// stays in the markup while the list is open, hidden: a text typed in it is
// there again when the list is folded.
export function Overview({ list, rail, groups, untold: held, onSelect, onNew, notificationsOff = false, now, fetchFn, tick = 0, onRefused, find }: Props) {
  const at = now ?? Date.now();
  const { arranged, waits, waiting } = rail;
  const { lost } = arranged;
  const folded = useContext(Folded);
  const hits = folded && find !== undefined && seeks(find.text) ? foundIn(arranged.flat, find.text) : null;
  const replied = groups.find((g) => g.name === "replied")?.ids ?? [];
  const conversations = useConversations(lost ? undefined : fetchFn, replied, Math.floor(tick / CLOSING_TICKS), onRefused);
  const none = list !== null && !lost && list.tasks.length === 0 && !rail.band.listShort;
  // Counted as the entries read: a session that works and asked something reads
  // Waiting on you, and is in that number alone.
  const working = arranged.flat.filter(({ task }) => markWord(task, lost, waits?.get(task.id)?.mark) === WORKING).length;
  const lead = lost
    ? LOST
    : list === null
      ? LOADING_SESSIONS
      : none
        ? NO_SESSIONS
        : countsLine(working, waiting.text, waiting.why);
  const children = childrenOf(rail);
  // entry draws a session in its group, or as one that was found.
  const entry = (id: string, group: GroupName | "found") => {
    const placed = arranged.placed.get(id);
    if (placed === undefined) {
      return null;
    }
    const { task, workspace } = placed;
    const wait = waits?.get(id);
    const started = ago(task.created, at, "short");
    const untold = lost || held.has(id);
    const word = markWord(task, untold, wait?.mark);
    const { shown, rest } = untold || group === "found"
      ? { shown: true, rest: "" }
      : secondLine(word, wait, group === "replied" ? closingLine(conversations.get(id)) : "", childrenLine(children.get(id) ?? [], waits, held));
    // Beside lines that are sentences Working is one too. A session that was
    // found, and one with any other state alone, has the bare word.
    const alone = word === WORKING && group !== "found" ? `${word}.` : word;
    const line = !shown ? rest : rest === "" ? alone : `${word}. ${rest}`;
    return (
      <button key={`session:${id}`} type="button" className="overview-entry" onClick={() => onSelect(id)} {...settles(`overview:${id}`)}>
        <Mark task={task} lost={untold} compact wordless={shown} wait={wait?.mark} />{" "}
        <span className="overview-text">
          <span className="overview-name" title={started === undefined ? task.name : `${task.name}, started ${started}`}>
            {arranged.groups.length > 1 ? `${task.name} (${workspace})` : task.name}
          </span>{" "}
          <span className="overview-line" title={line}>
            {line}
          </span>
        </span>
      </button>
    );
  };
  return (
    <section className="overview" aria-label={OVERVIEW_HEADING}>
      <h2>{OVERVIEW_HEADING}</h2>
      <p className="overview-lead">{lead}</p>
      {find !== undefined && (
        <div className="overview-find" hidden={!folded}>
          <FindField text={find.text} onText={find.onText} input={find.input} />
        </div>
      )}
      {[...new Set(troubles(list, rail, notificationsOff))].map((line) => (
        <p key={line} className="problem">
          {line}
        </p>
      ))}
      {hits?.length === 0 && arranged.flat.length > 0 && (
        <p className="overview-lead" role="status">
          {FOUND_NONE}
        </p>
      )}
      <div className="overview-groups">
        {hits !== null
          ? hits.map(({ task }) => entry(task.id, "found"))
          : groups.flatMap(({ name, ids }) => [
              <h3 key={`group:${name}`}>{groupHeadings[name]}</h3>,
              ...ids.map((id) => entry(id, name)),
            ])}
      </div>
      {none && onNew !== undefined && (
        <button type="button" className="primary" onClick={onNew}>
          {NEW_SESSION}
        </button>
      )}
    </section>
  );
}
