import type { ReactNode } from "react";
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

const shapes: Record<"finished" | "failed", ReactNode> = {
  finished: <path d="m3.5 8.5 3 3 6-7" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round" />,
  // The hollow circle with a small cross in it, in the same grey. Its ring is
  // whole and the cross stays clear of it, unlike Session gone's.
  failed: (
    <>
      <circle cx="8" cy="8" r="5.6" fill="none" stroke="currentColor" strokeWidth="1.8" />
      <path d="m6.1 6.1 3.8 3.8M9.9 6.1 6.1 9.9" fill="none" stroke="currentColor" strokeWidth="1.6" strokeLinecap="round" />
    </>
  ),
};

// AgentMark draws the shape alone, hidden from assistive technology: whoever
// draws it says the word (agentWord) beside it.
export function AgentMark({ state }: { state: AgentState }) {
  if (state !== "finished" && state !== "failed") {
    return <Mark task={{ mark: sessionMarks[state] }} compact wordless />;
  }
  return (
    <span className={`mark compact agent-${state}`}>
      <svg className="mark-shape" width="14" height="14" viewBox="0 0 16 16" aria-hidden="true" focusable="false">
        {shapes[state]}
      </svg>
    </span>
  );
}
