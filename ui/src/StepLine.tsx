import { timeWords } from "./times";
import type { StepRun, StepsStatus } from "./types";

// StepLineState is what the step line shows: nothing (no running workflow or no
// folder), the running workflows, or the sentence for a read that failed. Before
// the first answer there is none, which the pane tells from no workflow.
export type StepLineState = { status: "none" } | { status: "running"; runs: StepRun[] } | { status: "unreadable" };

// UNREADABLE_STEP is the sentence shown when the step can't be read.
export const UNREADABLE_STEP = "The workflow step can't be read.";

// stepLineState turns a steps document's status and runs into what the line
// shows. A running answer without runs shows nothing.
export function stepLineState(status: StepsStatus, runs: StepRun[] | undefined): StepLineState {
  if (status === "running" && runs !== undefined && runs.length > 0) {
    return { status: "running", runs };
  }
  if (status === "unreadable") {
    return { status: "unreadable" };
  }
  return { status: "none" };
}

// lostLine is what the line shows once the page has lost its connection to
// the core: runs it showed give way to the sentence, since they may no longer
// be true, while the sentence stays and an empty line stays empty.
export function lostLine(state: StepLineState): StepLineState {
  return state.status === "running" ? { status: "unreadable" } : state;
}

// UNREADABLE_HISTORY is the sentence shown in place of a run's step history
// when the core left it out.
export const UNREADABLE_HISTORY = "The step history can't be read.";

// StepLine shows the selected task's running workflows, one line each: its
// id, its state's raw name and "last activity" with the time of it, then
// the run's step history, every state it entered and when, oldest first. Everything goes in as text children, which React escapes.
export function StepLine({ state }: { state: StepLineState }) {
  switch (state.status) {
    case "none":
      return null;
    case "unreadable":
      return <p className="step-line notice">{UNREADABLE_STEP}</p>;
    case "running":
      return (
        <ul className="step-line" aria-label="Workflow step">
          {state.runs.map((run) => (
            <li key={run.id}>
              <span className="step-run">
                {run.id} {run.state} last activity <time dateTime={run.last_activity}>{timeWords(run.last_activity, Date.now())}</time>
              </span>
              <StepHistory run={run} />
            </li>
          ))}
        </ul>
      );
  }
}

// StepHistory is one run's history under its line, open from the start.
// The details element is left uncontrolled on purpose: React sets open only
// when the prop changes, and it never does, so a fold the person makes holds
// across polls while the run's item stays on the page (it's keyed by run id).
// A new item, after a switch or a read that removed the runs, starts open.
function StepHistory({ run }: { run: StepRun }) {
  return (
    <details className="step-history" open>
      <summary>Step history</summary>
      {run.history === undefined ? (
        <p className="step-history-unreadable">{UNREADABLE_HISTORY}</p>
      ) : (
        <ol className="step-history-list" tabIndex={0} aria-label={`Step history of ${run.id}`}>
          {run.history.map((entry, i) => (
            // Entries repeat states and times, so the position is the key.
            <li key={i}>
              {entry.state} entered <time dateTime={entry.entered_at}>{timeWords(entry.entered_at, Date.now())}</time>
            </li>
          ))}
        </ol>
      )}
    </details>
  );
}
