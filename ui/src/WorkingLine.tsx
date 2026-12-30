import { useEffect, useReducer } from "react";
import { Mark } from "./Mark";
import { WordsView } from "./Rows";
import { useRedrawCount } from "./redraws";
import { realClock } from "./poller";
import { nowWords, runningCalls, soFar, untilChange } from "./callRows";
import type { CallFact } from "./types";

// LineClock is where the line takes the time from. after calls back once, ms
// from now, and gives what calls it off.
export interface LineClock {
  now(): number;
  after(ms: number, then: () => void): () => void;
}

const pageClock: LineClock = {
  now: () => Date.now(),
  after: (ms, then) => {
    const timer = realClock.set(then, ms);
    return () => realClock.clear(timer);
  },
};

function Line({ calls, clock }: { calls: readonly CallFact[]; clock: LineClock }) {
  useRedrawCount("working-line");
  const [tick, again] = useReducer((n: number) => n + 1, 0);
  const running = runningCalls(calls);
  const call = running[running.length - 1];
  const at = call?.at;
  // The words and the next wake go by one reading of the clock: with two, a second
  // that turns between them would leave the old words a step longer.
  const now = clock.now();
  // It wakes only when its own words change, and asks for nothing.
  useEffect(() => {
    const wait = untilChange(at, now);
    return wait === undefined ? undefined : clock.after(wait, again);
  }, [at, clock, tick]);
  const time = soFar(at, now);
  const others = running.length - 1;
  const more = [time, others > 0 ? `and ${others} more` : ""].filter((s) => s !== "").join(", ");
  // Never read out by itself: its seconds would be spoken one after the other.
  return (
    <p className="working-line" aria-live="off">
      <Mark task={{ mark: "working" }} compact wordless />
      <span className="working-says">
        <WordsView words={call === undefined ? { text: "Working" } : nowWords(call)} comma={more !== ""} />
        {more !== "" && <span className="working-time">{` ${more}`}</span>}
      </span>
    </p>
  );
}

// WorkingLine says what a session is doing now, and for how long: the call that
// started last of those at work. working is whether the session is; without it
// there's no line. calls are its open turn's, in the record's order: the last one
// at work is taken for the one that started last.
export function WorkingLine({ calls, working, clock = pageClock }: { calls: readonly CallFact[]; working: boolean; clock?: LineClock }) {
  return working ? <Line calls={calls} clock={clock} /> : null;
}
