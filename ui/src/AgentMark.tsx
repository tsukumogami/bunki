import { Check } from "./Check";
import { Mark } from "./Mark";
import type { AgentState, Mark as MarkValue } from "./types";

// How an agent stands is drawn as a shape beside its word, as a session's state
// is, so none is told by colour alone. Working, Can't tell and the hollow circle
// are the session marks' own (Mark.tsx).

const words: Record<AgentState, string> = {
  working: "Working",
  finished: "Finished",
  failed: "Failed",
  stopped: "Stopped",
  unknown: "Can't tell",
};

export function agentWord(state: AgentState): string {
  return words[state];
}

const sessionMarks: Record<Exclude<AgentState, "finished" | "failed">, MarkValue> = {
  working: "working",
  stopped: "not_running",
  unknown: "unknown",
};

// Failed is the hollow circle with a small cross in it, in the same grey. Its ring
// is whole and the cross stays clear of it, unlike Session gone's.
const failed = (
  <svg className="mark-shape" width="14" height="14" viewBox="0 0 16 16" aria-hidden="true" focusable="false">
    <circle cx="8" cy="8" r="5.6" fill="none" stroke="currentColor" strokeWidth="1.8" />
    <path d="m6.1 6.1 3.8 3.8M9.9 6.1 6.1 9.9" fill="none" stroke="currentColor" strokeWidth="1.6" strokeLinecap="round" />
  </svg>
);

// AgentMark draws the shape alone, hidden from assistive technology: whoever
// draws it says the word (agentWord) beside it. Without a state it only keeps the
// shape's room.
export function AgentMark({ state }: { state: AgentState | undefined }) {
  if (state === undefined) {
    return (
      <span className="mark compact">
        <svg className="mark-shape" width="14" height="14" aria-hidden="true" focusable="false" />
      </span>
    );
  }
  if (state !== "finished" && state !== "failed") {
    return <Mark task={{ mark: sessionMarks[state] }} compact wordless />;
  }
  return <span className={`mark compact agent-${state}`}>{state === "finished" ? <Check className="mark-shape" /> : failed}</span>;
}
