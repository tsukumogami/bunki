import type { StepRun, StepsStatus } from "./types";

// StepLineState is what the step line shows: nothing (no running workflow,
// no folder, or no answer yet), the running workflows, or the sentence for
// a read that failed.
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

// StepLine shows the selected task's running workflows, one line each: its
// id, its state's raw name and "last activity" with the time as koto gave
// it. Everything goes in as text children, which React escapes.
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
              {run.id} {run.state} last activity <time dateTime={run.last_activity}>{run.last_activity}</time>
            </li>
          ))}
        </ul>
      );
  }
}
