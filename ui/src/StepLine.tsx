import type { StepRun, StepsStatus } from "./types";

// StepLineState is where the selected session's workflows stand: none (no
// running workflow or no folder), the running ones, or a read that failed.
// Before the first answer there is no state, which the pane tells from none.
export type StepLineState = { status: "none" } | { status: "running"; runs: StepRun[] } | { status: "unreadable" };

// UNREADABLE_STEP is the sentence shown when the step can't be read.
export const UNREADABLE_STEP = "The workflow step can't be read.";

// stepLineState turns a steps document's status and runs into that state. A
// running answer without runs is none.
export function stepLineState(status: StepsStatus, runs: StepRun[] | undefined): StepLineState {
  if (status === "running" && runs !== undefined && runs.length > 0) {
    return { status: "running", runs };
  }
  if (status === "unreadable") {
    return { status: "unreadable" };
  }
  return { status: "none" };
}

// lostLine is the state once the page has lost its connection to the core: runs
// give way to unreadable, since they may no longer be true, and the others stay.
export function lostLine(state: StepLineState): StepLineState {
  return state.status === "running" ? { status: "unreadable" } : state;
}

// UNREADABLE_HISTORY is the sentence shown in place of a run's step history
// when the core left it out.
export const UNREADABLE_HISTORY = "The step history can't be read.";
