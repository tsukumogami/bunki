import { useState, type ReactNode } from "react";
import { withdrawHeld, type Fetch } from "./api";
import { nameHolds, seeks } from "./find";
import { FOUND_NONE, type Find } from "./FindField";
import { age, type Placed, type Rail } from "./lineage";
import { Mark, StateWord, markWord } from "./Mark";
import { WITHDRAW_FAILED } from "./MessageBox";
import { NOTIFICATIONS_OFF } from "./notify";
import type { RailView, RailViewStore } from "./railView";
import { FlatList, SessionTree } from "./SessionTree";
import { settles } from "./settle";
import type { HeldTask, TaskEntry, TaskList as TaskListDoc } from "./types";
import { STALE_TITLE, WAITING_ON_YOU, type SessionWait, type SessionWaits } from "./waits";

// HELD_UNREADABLE is shown when bunki found held-message files it couldn't
// read; it leaves them as they are.
export const HELD_UNREADABLE = "bunki couldn't read its held messages.";

// REQUESTS_IN_TERMINAL is shown when bunki-core couldn't set up the hook
// its tasks carry: it starts tasks without it, so the page can't answer
// their permission requests.
export const REQUESTS_IN_TERMINAL =
  "bunki can't receive permission requests right now, so each session's requests stay in its own terminal.";

// LOST is shown once while the last task-list read got no answer from the
// core. Every mark then reads Can't tell, and the page starts and sends nothing
// until a read answers again.
export const LOST = "Lost connection to bunki.";

// NOT_RESPONDING is shown when only the selected conversation's read got no
// answer.
export const NOT_RESPONDING = "bunki isn't responding.";

// The reason a session can't take messages lives with the mark it changes.
// It's named here too for the callers that read it from the list.
export { goneReason } from "./Mark";

// SESSIONS heads the list of every session.
export const SESSIONS = "Sessions";

// foldedTitle says what a collapsed node's "+n" counts, and, when holds is
// set, that the selected session is among them.
export function foldedTitle(n: number, holds = false): string {
  if (holds) {
    return n === 1 ? "1 session hidden below, the selected session" : `${n} sessions hidden below, the selected session among them`;
  }
  return n === 1 ? "1 session hidden below" : `${n} sessions hidden below`;
}

// rowTitle is what a row says when the pointer rests on it, and what assistive
// technology reads after its name: everything its one line has no room for,
// a line each. The name comes first, whole, since the row may cut it short.
// Then the workspace, what the session waits for, why it can't take messages,
// who started it and when. It leaves the state's word to the row, but for
// Waiting on you, which a deep row cuts short: onYou says the session is in
// that state, and the title then says so once, in the wait's own line when
// that begins with it.
export function rowTitle({ task, workspace, starter }: Placed, wait: SessionWait | undefined, ago: string, onYou: boolean): string {
  const parts = [task.name];
  if (workspace !== "") {
    parts.push(workspace);
  }
  if (onYou && wait?.line?.startsWith(WAITING_ON_YOU) !== true) {
    parts.push(WAITING_ON_YOU);
  }
  if (wait?.line !== undefined) {
    parts.push(wait.line);
    if (wait.stale === true) {
      parts.push(STALE_TITLE);
    }
  }
  if (task.can_message === false && task.message_sentence !== undefined && task.message_sentence !== "") {
    parts.push(task.message_sentence);
  }
  if (starter !== undefined) {
    parts.push(starter.kind === "person" ? "Started by you" : `Started by ${starter.name}`);
  }
  if (ago !== "") {
    parts.push(ago === "now" ? "Started just now" : `Started ${ago} ago`);
  }
  return parts.join("\n");
}

// TaskListHeader opens the rail's list: a place for whatever the caller puts
// at the very top (top, drawn first so nothing below it moves when it's
// filled), then the control that chooses between the tree and the flat run.
// The control is two ordinary buttons, each reached with Tab and worked with
// Enter or Space, and aria-pressed tells assistive technology which is
// chosen.
export function TaskListHeader({
  view,
  onView,
  top,
}: {
  view: RailView;
  onView: (view: RailView) => void;
  top?: ReactNode;
}) {
  const part = (value: RailView, label: string) => (
    <button
      type="button"
      className={view === value ? "rail-view-part chosen" : "rail-view-part"}
      aria-pressed={view === value}
      onClick={() => onView(value)}
    >
      {label}
    </button>
  );
  return (
    <div className="rail-header">
      <div className="rail-top">{top}</div>
      <div className="rail-view" role="group" aria-label="Session list layout">
        {part("tree", "Tree")}
        {part("flat", "Flat")}
      </div>
    </div>
  );
}

// The heading over held messages whose session the list doesn't hold. A held
// message doesn't say which workspace its session is in, so while the list came
// with a problem, the heading is the one that's true whichever it is.
export const HELD_NO_LONGER_LISTED = "Messages for sessions no longer listed";
export const HELD_NOT_IN_LIST = "Messages for sessions not in this list";

interface Props {
  list: TaskListDoc | null;
  selected: string | null;
  // failed says the last conversation read got no answer.
  failed: boolean;
  // lost says the last task-list read got no answer.
  lost?: boolean;
  onSelect: (id: string) => void;
  // fetchFn withdraws the held messages of tasks no longer listed.
  fetchFn?: Fetch | undefined;
  // onRefused is called when the core refuses the page's credential.
  onRefused?: (() => void) | undefined;
  // onChanged is called once a held message is removed, so the list is
  // read again.
  onChanged?: (() => void) | undefined;
  // rail is the list arranged in the rail's order (railOrder) and what waits
  // on the person, which App works out once per draw for the rail and the
  // Overview alike.
  rail: Rail;
  // waits holds what each stopped session's wait says, by session id: the
  // mark it draws in place of the harness mark and the line in its title.
  // A session it doesn't hold, or one with no line, has none.
  waits?: SessionWaits | undefined;
  // untold are the sessions whose state isn't known yet after a lost
  // connection (useGroups in groups.ts). Their rows read Can't tell, as their
  // entries on Overview do.
  untold?: ReadonlySet<string> | undefined;
  // notificationsOff says a refusal has turned the desktop notification
  // off, which a line over the rows then says.
  notificationsOff?: boolean | undefined;
  // mayLack says the whole list came with a problem, this window's or another
  // workspace's, so a session that isn't in it may still be there.
  mayLack?: boolean | undefined;
  // viewStore keeps the Tree or Flat choice across loads. Without one the
  // list opens on Tree and the choice lasts for this load.
  viewStore?: RailViewStore | undefined;
  // find is what's typed in the search field. While it seeks a name, the
  // sessions that have it are drawn as the flat run, whatever the view.
  find?: Find | undefined;
  // top is drawn at the very top of the list, above the Tree and Flat
  // control.
  top?: ReactNode;
  // now is the time ages are counted from, in milliseconds; the time of the
  // draw when it isn't given.
  now?: number | undefined;
}

// TaskList is the rail's list: every listed session exactly once, as a tree
// per workspace, or as one flat run when the person chose that. What the
// sessions wait for isn't in it, only that they wait: App puts the count of
// those at its top (WaitingCount), and the Waiting screen has the rest. onSelect
// is called on every click of a row, the selected session's included, so the
// caller can tell a second click from a first.
export function TaskList({
  list,
  selected,
  failed,
  lost = false,
  onSelect,
  fetchFn,
  onRefused,
  onChanged,
  rail,
  waits,
  untold,
  notificationsOff,
  mayLack = false,
  viewStore,
  find,
  top,
  now,
}: Props) {
  const [view, setView] = useState<RailView>(() => viewStore?.get() ?? "tree");
  const choose = (next: RailView) => {
    setView(next);
    viewStore?.set(next);
  };
  // collapsed holds the tree nodes the person collapsed, by session id. It
  // lives here, not in the tree, so a refresh keeps it; every node opens
  // expanded.
  const [collapsed, setCollapsed] = useState<ReadonlySet<string>>(() => new Set());
  const fold = {
    collapsed,
    selected,
    waits,
    onToggle: (id: string) =>
      setCollapsed((prev) => {
        const next = new Set(prev);
        if (!next.delete(id)) {
          next.add(id);
        }
        return next;
      }),
  };
  const at = now ?? Date.now();
  const { arranged, band } = rail;
  const seeking = find !== undefined && seeks(find.text);
  const found = seeking ? arranged.flat.filter(({ task }) => nameHolds(task.name, find.text)) : arranged.flat;

  // row is one session's button, the same wherever it's drawn: the mark's
  // shape, the name and the state's word, on one line of one height, whatever
  // the session waits for. The name gives way when there's no room; the word
  // doesn't. The rest is in its title. The flat run gives the workspace's
  // name when it holds several, since its rows sit under no group, and a
  // collapsed tree node says how many sessions it hides. One that hides the
  // selected session is marked, so the selection doesn't vanish without a
  // trace when its row is folded away.
  const row = (t: TaskEntry, workspace?: string, folded?: number, holds = false) => {
    const wait = waits?.get(t.id);
    const cantTell = lost || untold?.has(t.id) === true;
    const placed = arranged.placed.get(t.id) ?? { task: t, workspace: workspace ?? "" };
    return (
      <button
        type="button"
        className={t.id === selected ? "task selected" : holds ? "task holds-selected" : "task"}
        aria-current={t.id === selected ? "true" : undefined}
        title={rowTitle(placed, wait, age(t.created, at), markWord(t, cantTell, wait?.mark) === WAITING_ON_YOU)}
        onClick={() => onSelect(t.id)}
        {...settles(`row:${t.id}`)}
      >
        <Mark task={t} lost={cantTell} compact wordless wait={wait?.mark} /> <span className="task-name">{t.name}</span>
        {workspace !== undefined && arranged.groups.length > 1 && (
          <>
            {" "}
            <span className="task-workspace">{workspace}</span>
          </>
        )}
        {folded !== undefined && (
          <>
            {" "}
            <span className="task-folded" title={foldedTitle(folded, holds)}>
              +{folded}
            </span>
          </>
        )}{" "}
        <StateWord task={t} lost={cantTell} wait={wait?.mark} />
      </button>
    );
  };
  return (
    <nav className="task-list" aria-label="Sessions" ref={find?.list}>
      <TaskListHeader view={view} onView={choose} top={top} />
      {lost && (
        <p className="notice lost" role="alert">
          {LOST}
        </p>
      )}
      {failed && !lost && <p className="notice">{NOT_RESPONDING}</p>}
      {list === null && !failed && !lost && <p className="notice">Loading sessions...</p>}
      {list?.mode === "records" && <p className="notice">Reading niwa's session records directly.</p>}
      {/* A workspace's folder as the subject means its sessions dropped out of
          the list, which happens while the person looks elsewhere. The key
          goes by the subject, so a line isn't drawn, and said, again when one
          above it goes. */}
      {list?.problems.map((p, i, all) => (
        <p className="problem" role={p.subject.startsWith("/") ? "status" : undefined} key={`${p.subject}-${all.slice(0, i).filter((q) => q.subject === p.subject).length}`}>
          {p.subject}: {p.error}
        </p>
      ))}
      {list?.held_unreadable === true && <p className="problem">{HELD_UNREADABLE}</p>}
      {list?.requests_in_terminal === true && <p className="problem">{REQUESTS_IN_TERMINAL}</p>}
      {list !== null && !lost && band.choosing !== true && list.tasks.length === 0 && list.problems.length === 0 && (
        <p className="notice">No sessions yet.</p>
      )}
      {list !== null && notificationsOff === true && <p className="notice">{NOTIFICATIONS_OFF}</p>}
      {list !== null && list.tasks.length > 0 && <h2 className="rail-heading">{SESSIONS}</h2>}
      {seeking && found.length === 0 && arranged.flat.length > 0 && (
        <p className="notice" role="status">
          {FOUND_NONE}
        </p>
      )}
      {view === "tree" && !seeking ? <SessionTree groups={arranged.groups} row={row} fold={fold} /> : <FlatList entries={found} row={row} />}
      {list?.held_elsewhere !== undefined && list.held_elsewhere.length > 0 && (
        <section className="held-elsewhere" aria-label={mayLack ? HELD_NOT_IN_LIST : HELD_NO_LONGER_LISTED}>
          <h2>{mayLack ? HELD_NOT_IN_LIST : HELD_NO_LONGER_LISTED}</h2>
          <ul>
            {list.held_elsewhere.map((h) => (
              <HeldElsewhere key={h.id} item={h} fetchFn={fetchFn} onRefused={onRefused} onChanged={onChanged} />
            ))}
          </ul>
        </section>
      )}
    </nav>
  );
}

// HeldElsewhere shows the held message of a task no longer listed in the
// state it's in: waiting or being sent, delivered with the calls niwa
// declined, or returned with bunki's sentence, niwa's detail and the text.
// A waiting or returned message can be withdrawn and a delivered one's
// notice cleared, as for a listed task; a message being sent can't. Text
// and detail are text children, which React escapes.
export function HeldElsewhere({
  item,
  fetchFn,
  onRefused,
  onChanged,
}: {
  item: HeldTask;
  fetchFn?: Fetch | undefined;
  onRefused?: (() => void) | undefined;
  onChanged?: (() => void) | undefined;
}) {
  const [busy, setBusy] = useState(false);
  const [failed, setFailed] = useState(false);
  const h = item.held;

  const remove = async () => {
    if (fetchFn === undefined) {
      return;
    }
    setBusy(true);
    setFailed(false);
    const r = await withdrawHeld(fetchFn, item.id, h.id);
    setBusy(false);
    if (r.ok || r.reason === "gone") {
      onChanged?.();
    } else if (r.reason === "credential") {
      onRefused?.();
    } else {
      setFailed(true);
    }
  };

  const control = (label: string) =>
    fetchFn !== undefined && (
      <button type="button" disabled={busy} onClick={() => void remove()}>
        {label}
      </button>
    );

  return (
    <li className="held-task">
      <span className="task-name">{item.name}</span>
      {(h.state === "waiting" || h.state === "sending") && (
        <div className="held">
          <p className="label">{h.state === "sending" ? "Sending now" : "Waiting to be sent when the turn ends"}</p>
          <p className="text">{h.text}</p>
          {h.state === "waiting" && control("Withdraw")}
        </div>
      )}
      {h.state === "delivered" && (
        <div className="notice sent">
          <p>Sent: {h.text}</p>
          {h.declined.length > 0 && (
            <ul className="declined">
              {h.declined.map((d, i) => (
                <li key={i}>
                  niwa declined a call to {d.tool}
                  {d.label !== "" && <> ({d.label})</>}
                </li>
              ))}
            </ul>
          )}
          {control("Clear")}
        </div>
      )}
      {h.state === "returned" && (
        <div className="notice refused">
          <p>{h.sentence ?? ""}</p>
          {h.detail !== undefined && h.detail !== "" && <p className="detail">{h.detail}</p>}
          <p className="text">{h.text}</p>
          {control("Withdraw")}
        </div>
      )}
      {failed && (
        <p className="notice" role="alert">
          {WITHDRAW_FAILED}
        </p>
      )}
    </li>
  );
}
