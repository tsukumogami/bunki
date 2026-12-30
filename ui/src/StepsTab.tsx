import { useId, useLayoutEffect, useRef, useState } from "react";
import { Mark } from "./Mark";
import { UNREADABLE_HISTORY, UNREADABLE_STEP, type StepLineState } from "./StepLine";
import { stepWords } from "./stepWords";
import { fullWords, timeWords } from "./times";
import type { StepRun } from "./types";

export const NO_STEPS = "No workflow is running in this session.";
export const STEPS_LOST = "The connection is lost, so the steps can't be read.";

interface Props {
  // steps is where the session's workflows stand, undefined before the first read.
  steps: StepLineState | undefined;
  // lost says the page has lost its connection to bunki-core.
  lost: boolean;
  // onGone is called when the row with the focus is about to go.
  onGone: () => void;
  // now and timeZone are the viewer's, but for a test's.
  now?: number;
  timeZone?: string;
}

// StepsTab lists the steps each running workflow went through, oldest first.
// The core has the workflow active last on top.
export function StepsTab({ steps, lost, onGone, now = Date.now(), timeZone }: Props) {
  // pointed is the row under the pointer. Only one row shows its words, and
  // the pointer's goes before the focus's.
  const [pointed, setPointed] = useState<string | null>(null);
  if (lost) {
    return <p className="pane-note">{STEPS_LOST}</p>;
  }
  if (steps === undefined) {
    return <p className="pane-note">Loading...</p>;
  }
  if (steps.status !== "running") {
    return <p className="pane-note">{steps.status === "none" ? NO_STEPS : UNREADABLE_STEP}</p>;
  }
  return steps.runs.map((run) => <Run key={run.id} run={run} several={steps.runs.length > 1} rows={{ pointed, setPointed, onGone, now, timeZone }} />);
}

// Rows is what every row of the tab is given.
interface Rows {
  pointed: string | null;
  setPointed: (change: (was: string | null) => string | null) => void;
  onGone: () => void;
  now: number;
  timeZone: string | undefined;
}

// Run is one workflow's list. Its name stands over it when there are several,
// and a screen reader hears it with the list either way.
function Run({ run, several, rows }: { run: StepRun; several: boolean; rows: Rows }) {
  // The last step entered is the current one. Without a history the current one
  // is known all the same, but not when it was entered.
  const entered = run.history ?? [];
  const steps: { state: string; at?: string }[] = entered.length > 0 ? entered.map((e) => ({ state: e.state, at: e.entered_at })) : [{ state: run.state }];
  return (
    <section className="step-run-list">
      {several && <h3 className="step-run-name">{run.id}</h3>}
      {run.history === undefined && <p className="pane-note">{UNREADABLE_HISTORY}</p>}
      <ol className="step-rows" aria-label={`Steps of ${run.id}`}>
        {steps.map((step, i) => (
          // Steps repeat names and times, so the position is the key.
          <Row key={i} state={step.state} at={step.at} current={i === steps.length - 1} rows={rows} />
        ))}
      </ol>
    </section>
  );
}

// Row is one step: a tick, or the working mark for the current one, the step in
// words and when it was entered. Its name as koto has it and the time in full
// show by pointer and by key, where put has them.
function Row({ state, at, current, rows }: { state: string; at: string | undefined; current: boolean; rows: Rows }) {
  const { pointed, setPointed, onGone, now, timeZone } = rows;
  const id = useId();
  const [focused, setFocused] = useState(false);
  const told = pointed === null ? focused : pointed === id;
  const row = useRef<HTMLLIElement>(null);
  const gone = useRef(onGone);
  useLayoutEffect(() => {
    gone.current = onGone;
  });
  // The cleanup runs while the row is still on the page.
  useLayoutEffect(() => {
    const el = row.current;
    return () => {
      if (el !== null && document.activeElement === el) {
        gone.current();
      }
      setPointed((was) => (was === id ? null : was));
    };
  }, [id, setPointed]);
  // Where the words stand is measured: as they come, whenever the row is drawn
  // again, since the list may have changed over it, and as the pane scrolls or
  // gets another size. By key a row has the focus before it's scrolled to.
  const tip = useRef<HTMLSpanElement>(null);
  useLayoutEffect(() => {
    if (told) {
      put(row.current, tip.current);
    }
  });
  useLayoutEffect(() => {
    const [pane, box] = [row.current?.closest(".pane-body"), tip.current];
    if (!told || pane === null || pane === undefined) {
      return;
    }
    const again = () => put(row.current, tip.current);
    pane.addEventListener("scroll", again);
    // The tests' DOM has no ResizeObserver of its own.
    const sizes = typeof ResizeObserver === "undefined" ? null : new ResizeObserver(again);
    sizes?.observe(pane);
    return () => {
      pane.removeEventListener("scroll", again);
      sizes?.disconnect();
      if (box !== null) {
        box.className = OVER_LIST;
      }
    };
  }, [told]);
  const words = stepWords(state);
  return (
    <li
      className={told ? "step-row told" : "step-row"}
      ref={row}
      tabIndex={0}
      aria-current={current ? "step" : undefined}
      aria-describedby={`${id}raw`}
      onPointerEnter={() => setPointed(() => id)}
      onPointerLeave={() => setPointed((was) => (was === id ? null : was))}
      onFocus={() => setFocused(true)}
      onBlur={() => setFocused(false)}
    >
      <span className="step-mark">{current ? <Mark task={{ mark: "working" }} compact wordless /> : <Tick />}</span>
      <span className="step-words">{words === "" ? state : words}</span>
      {at !== undefined && (
        <time className="step-time" dateTime={at}>
          {timeWords(at, now, timeZone)}
        </time>
      )}
      <span className={OVER_LIST} ref={tip} role="tooltip" id={`${id}raw`} hidden={!told}>
        {state}
        {at !== undefined && <span className="step-full">{fullWords(at, timeZone)}</span>}
      </span>
    </li>
  );
}

// The classes of words that stand over the list, and of those that stand in their
// row. React only ever sets the first, so it leaves the second where put wrote it.
const OVER_LIST = "head-tip step-tip";
const IN_ROW = `${OVER_LIST} in-row`;

// put places a row's words over it where the pane (SidePane's .pane-body, which
// scrolls) has room there, else under it, and where neither side has room over the
// row itself, inside what the pane shows. The pane would cut off what stands out of
// its top, and scroll for what stands out below. Words higher than all the pane shows
// take their place in the row, so the list scrolls past them, and keep it until they go.
//
// Where scrollbars take room, words that stand out below bring one, and the rows
// under it wrap differently. So they're measured again once they've moved.
// The page's CSP takes no style attribute, so the place is set here.
function put(row: HTMLElement | null, tip: HTMLElement | null): void {
  const pane = row?.closest(".pane-body");
  if (row === null || tip === null || pane === null || pane === undefined || typeof row.getBoundingClientRect !== "function") {
    return;
  }
  for (let turn = 0; turn < 2 && tip.className !== IN_ROW; turn++) {
    const [at, room, { height }] = [row.getBoundingClientRect(), pane.getBoundingClientRect(), tip.getBoundingClientRect()];
    if (height > room.height) {
      tip.style.top = "";
      tip.className = IN_ROW;
      return;
    }
    const [over, under] = [at.top - room.top, room.bottom - at.bottom];
    const top = over >= height ? at.top - height : under >= height ? at.bottom : over > under ? room.top : room.bottom - height;
    const to = `${top - at.top}px`;
    if (tip.style.top === to) {
      return;
    }
    tip.style.top = to;
  }
}

// Tick is drawn like a mark, for a step that's done.
function Tick() {
  return (
    <span className="mark compact step-done">
      <svg className="mark-shape" width="14" height="14" viewBox="0 0 16 16" aria-hidden="true" focusable="false">
        <path d="m3.5 8.5 3 3 6-7" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round" />
      </svg>
    </span>
  );
}
