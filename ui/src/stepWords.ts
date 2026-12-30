import type { StepRun } from "./types";

// stepWords says a workflow state's name in words: underscores and dashes are
// spaces and the first letter is a capital, so running_the_tests reads "Running
// the tests". Nothing else is changed or made up. A name of nothing but those
// marks has no words.
export function stepWords(state: string): string {
  const words = state.replace(/[_\s-]+/g, " ").trim();
  return words.charAt(0).toUpperCase() + words.slice(1);
}

// latestRun is the workflow that was active last, the first of those active at
// the same moment. A time that can't be read counts as the oldest.
export function latestRun(runs: readonly StepRun[]): StepRun | undefined {
  const at = (run: StepRun) => {
    const time = Date.parse(run.last_activity);
    return Number.isNaN(time) ? -Infinity : time;
  };
  return runs.reduce<StepRun | undefined>((last, run) => (last === undefined || at(run) > at(last) ? run : last), undefined);
}
