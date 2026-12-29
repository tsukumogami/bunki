import type { Fetch } from "./api";
import { useConversations } from "./conversations";
import { groupHeadings, type OverviewGroup } from "./groups";
import { closingLine, NEW_SESSION, NO_SESSIONS } from "./Home";
import { age, type Rail } from "./lineage";
import { Mark, markWord, StateWord } from "./Mark";
import { NOTIFICATIONS_OFF } from "./notify";
import { TREE_UNREADABLE } from "./SessionTree";
import { settles } from "./settle";
import { HELD_UNREADABLE, LOST, REQUESTS_IN_TERMINAL } from "./TaskList";
import type { TaskList as TaskListDoc } from "./types";

export const OVERVIEW_HEADING = "Overview";
export const LOADING_SESSIONS = "Loading sessions...";

const WORKING = markWord({ mark: "working" });

// CLOSING_TICKS is how many of the page's refreshes go by before the closing
// messages are read again. A session that replies is read as it comes, so this
// is only for one that took a whole turn between two refreshes and for a read
// that failed. Overview has every session that replied, and bunki-core reads two
// conversations at a time, so reading them all each time would hold up the open
// conversation.
export const CLOSING_TICKS = 6;

// countsLine is the line under the heading: how many sessions work, and how
// many wait on the person, in the count's own text (waitingCount.ts), then a
// sentence for each thing that number may lack.
export function countsLine(working: number, waiting: string, why: readonly string[]): string {
  return [`${working} working, ${waiting === "" ? "0" : waiting} waiting on you.`, ...why].join(" ");
}

interface Props {
  // list is the latest session list; null until the first read answers.
  list: TaskListDoc | null;
  rail: Rail;
  // groups are the sessions by state (useGroups). App keeps them, so they
  // outlive this screen.
  groups: readonly OverviewGroup[];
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
// An entry is two lines high whatever it says: the name and the age, then the
// state's word, with the closing message's last line after it for a session
// that replied. So that line moves nothing when it comes. The lost line stands
// where the counts do, for the same reason.
//
// The headings and the entries are one run of siblings, so an entry that goes
// to another group is the same element there and keeps the focus.
export function Overview({ list, rail, groups, onSelect, onNew, notificationsOff = false, now, fetchFn, tick = 0, onRefused }: Props) {
  const at = now ?? Date.now();
  const { arranged, waits, waiting } = rail;
  const { lost } = arranged;
  const replied = groups.find((g) => g.name === "replied")?.ids ?? [];
  const conversations = useConversations(lost ? undefined : fetchFn, replied, Math.floor(tick / CLOSING_TICKS), onRefused);
  const none = list !== null && !lost && list.tasks.length === 0;
  // Counted as the entries read: a session that works and asked something reads
  // Waiting on you, and is in that number alone.
  const working = arranged.flat.filter(({ task }) => markWord(task, lost, waits?.get(task.id)?.mark) === WORKING).length;
  const lead = lost
    ? LOST
    : list === null
      ? LOADING_SESSIONS
      : none && !rail.band.listShort
        ? NO_SESSIONS
        : countsLine(working, waiting.text, waiting.why);
  const entry = (id: string, closes: boolean) => {
    const placed = arranged.placed.get(id);
    if (placed === undefined) {
      return null;
    }
    const { task, workspace } = placed;
    const wait = waits?.get(id)?.mark;
    const ago = age(task.created, at);
    const closing = closes ? closingLine(conversations.get(id)) : "";
    return (
      <button key={`session:${id}`} type="button" className="overview-entry" onClick={() => onSelect(id)} {...settles(`overview:${id}`)}>
        <Mark task={task} lost={lost} compact wordless wait={wait} />{" "}
        <span className="overview-name" title={task.name}>
          {task.name}
        </span>{" "}
        {arranged.groups.length > 1 && <span className="overview-workspace">{workspace} </span>}
        <span className="overview-age">{ago}</span>{" "}
        <span className="overview-line">
          <StateWord task={task} lost={lost} wait={wait} />
          {closing !== "" && <span className="overview-closing"> {closing}</span>}
        </span>
      </button>
    );
  };
  return (
    <section className="overview" aria-label={OVERVIEW_HEADING}>
      <h2>{OVERVIEW_HEADING}</h2>
      <p className="overview-lead">{lead}</p>
      {troubles(list, rail, notificationsOff).map((line, i) => (
        <p key={`${i}:${line}`} className="problem">
          {line}
        </p>
      ))}
      <div className="overview-groups">
        {groups.flatMap(({ name, ids }) => [
          <h3 key={`group:${name}`}>{groupHeadings[name]}</h3>,
          ...ids.map((id) => entry(id, name === "replied")),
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
