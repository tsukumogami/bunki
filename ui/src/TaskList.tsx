import { useState } from "react";
import { withdrawHeld, type Fetch } from "./api";
import { nest, type LineageByRoot } from "./lineage";
import { WITHDRAW_FAILED } from "./MessageBox";
import type { HeldTask, Mark, TaskEntry, TaskList as TaskListDoc } from "./types";

// HELD_UNREADABLE is shown when bunki found held-message files it couldn't
// read; it leaves them as they are.
export const HELD_UNREADABLE = "bunki couldn't read its held messages.";

// LOST is shown once while the last task-list read got no answer from the
// core. Every mark then reads Unknown, and the page starts and sends nothing
// until a read answers again.
export const LOST = "Lost connection to bunki.";

// NOT_RESPONDING is shown when only the selected conversation's read got no
// answer.
export const NOT_RESPONDING = "bunki isn't responding.";

// markLabels are the words each mark shows as.
export const markLabels: Record<Mark, string> = {
  working: "Working",
  your_turn: "Your turn",
  not_running: "Not running",
  unknown: "Unknown",
};

// goneLabels are the words a task shows in place of its mark once niwa
// refused a message to it with a reason saying it can't take messages any
// more. The harness process may still be idle then, so the mark alone would
// read Your turn for a task nobody can answer.
export const goneLabels: Record<string, string> = {
  "instance-gone": "Instance gone",
  "job-entry-gone": "Session gone",
  "transcript-gone": "Record gone",
  "unknown-target": "Unknown to niwa",
};

// GONE_FALLBACK is shown for a reason goneLabels doesn't hold.
export const GONE_FALLBACK = "Can't take messages";

// goneReason is the reason a task can't take messages, or undefined when it
// can. Only an explicit can_message false counts, as for the message box.
export function goneReason(t: TaskEntry | undefined): string | undefined {
  return t?.can_message === false ? (t.message_reason ?? "") : undefined;
}

// MarkLabel shows a task's mark as text. Only Your turn gets a cue of its
// own, so the tasks waiting on the person stand out; nothing else is raised.
// gone, when set, is the reason the task can't take messages, and its label
// replaces the mark.
export function MarkLabel({ mark, gone }: { mark: Mark | undefined; gone?: string | undefined }) {
  if (gone !== undefined) {
    return <span className="mark">{goneLabels[gone] ?? GONE_FALLBACK}</span>;
  }
  const m: Mark = mark !== undefined && mark in markLabels ? mark : "unknown";
  return <span className={m === "your_turn" ? "mark mark-your-turn" : "mark"}>{markLabels[m]}</span>;
}

// TaskListHeader is where later work puts controls above the list. It
// renders nothing yet.
export function TaskListHeader() {
  return null;
}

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
  // lineage says which task dispatched which, per workspace root. A task is
  // drawn one level under its parent; without it every task is top level.
  lineage?: LineageByRoot | undefined;
}

export function TaskList({ list, selected, failed, lost = false, onSelect, fetchFn, onRefused, onChanged, lineage }: Props) {
  // row is one task's button, the same at the top level and nested.
  const row = (t: TaskEntry) => (
    <button
      type="button"
      className={t.id === selected ? "task selected" : "task"}
      aria-current={t.id === selected ? "true" : undefined}
      onClick={() => onSelect(t.id)}
    >
      <span className="task-name">{t.name}</span> {lost ? <MarkLabel mark="unknown" /> : <MarkLabel mark={t.mark} gone={goneReason(t)} />}
    </button>
  );
  return (
    <nav className="task-list" aria-label="Sessions">
      <TaskListHeader />
      {lost && (
        <p className="notice lost" role="alert">
          {LOST}
        </p>
      )}
      {failed && !lost && <p className="notice">{NOT_RESPONDING}</p>}
      {list === null && !failed && !lost && <p className="notice">Loading sessions...</p>}
      {list?.mode === "records" && <p className="notice">Reading niwa's session records directly.</p>}
      {list?.problems.map((p, i) => (
        <p className="problem" key={`${p.subject}-${i}`}>
          {p.subject}: {p.error}
        </p>
      ))}
      {list?.held_unreadable === true && <p className="problem">{HELD_UNREADABLE}</p>}
      {list !== null && list.tasks.length === 0 && list.problems.length === 0 && (
        <p className="notice">No sessions yet.</p>
      )}
      <ul>
        {nest(list?.tasks ?? [], lineage).map(({ task, children }) => (
          <li key={task.id}>
            {row(task)}
            {children.length > 0 && (
              <ul className="task-children">
                {children.map((c) => (
                  <li key={c.id}>{row(c)}</li>
                ))}
              </ul>
            )}
          </li>
        ))}
      </ul>
      {list?.held_elsewhere !== undefined && list.held_elsewhere.length > 0 && (
        <section className="held-elsewhere" aria-label="Messages for sessions no longer listed">
          <h2>Messages for sessions no longer listed</h2>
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
    const r = await withdrawHeld(fetchFn, item.id);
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
