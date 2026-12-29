import { useEffect, useId, useLayoutEffect, useRef, useState, type ReactNode, type RefObject } from "react";
import { Mark } from "./Mark";
import { PRESENCE_FAILED } from "./presence";
import { StepLine, type StepLineState } from "./StepLine";
import { latestRun, stepWords } from "./stepWords";
import type { Mark as MarkValue } from "./types";
import { STALE_TITLE, type SessionWait } from "./waits";

interface HeaderProps {
  name: string;
  // nameId and lineId are the ids of the name and of the wait's line, which
  // stands among the lines (HeaderLines). The header is named by both.
  nameId: string;
  lineId: string;
  // mark is the session's mark from the latest list; none before the list is
  // read.
  mark?: MarkValue | undefined;
  // cantTell says nothing says yet what the session does now, as after the
  // connection was lost: its state then reads Can't tell, whatever else is known.
  cantTell?: boolean | undefined;
  // gone is the reason the session can't take messages, drawn as its state;
  // undefined while it can.
  gone?: string | undefined;
  // wait is what the session's wait says (waits.ts): the mark it draws in place
  // of the session's own, and the line and the items among the lines.
  wait?: SessionWait | undefined;
  // steps is where the session's workflows stand. The header names the step of
  // the one active last.
  steps?: StepLineState | undefined;
  // menu is the three dots and what they open.
  menu?: ReactNode;
  // inert says a question lies over the conversation.
  inert?: boolean | undefined;
}

// ConversationHeader names the session, says its state and the step its
// workflow is at, and holds the menu. It never scrolls away. What else there is
// to say stands under its line (HeaderLines).
export function ConversationHeader({ name, nameId, lineId, mark, cantTell = false, gone, wait, steps, menu, inert }: HeaderProps) {
  const id = useId();
  const { box, cut } = useCut(name);
  const run = steps?.status === "running" ? latestRun(steps.runs) : undefined;
  const step = run === undefined ? "" : stepWords(run.state);
  const nameTip = useTip();
  const stepTip = useTip();
  const named = [nameId, mark !== undefined ? `${id}mark` : "", wait?.line !== undefined ? lineId : ""].filter((n) => n !== "").join(" ");
  return (
    <header className="conversation-head" role="group" aria-labelledby={named} inert={inert}>
      <div className="head-text">
        <h2 className="head-name" id={nameId} ref={box} tabIndex={cut ? 0 : undefined} {...nameTip.on}>
          {name}
        </h2>
        {cut && nameTip.shown && (
          <span className="head-tip" aria-hidden="true">
            {name}
          </span>
        )}
        {(mark !== undefined || step !== "") && (
          <div className="head-state">
            {mark !== undefined && (
              <span className="head-mark">
                <Mark task={gone === undefined ? { mark } : { mark, can_message: false, message_reason: gone }} lost={cantTell} wait={wait?.mark} wordId={`${id}mark`} />
                {step !== "" && (
                  <span className="head-dot" aria-hidden="true">
                    {"· "}
                  </span>
                )}
              </span>
            )}
            {run !== undefined && step !== "" && (
              <span className="head-step">
                <span className="head-step-words" tabIndex={0} aria-describedby={`${id}raw`} {...stepTip.on}>
                  {step}
                </span>
                <span className="head-tip" role="tooltip" id={`${id}raw`} hidden={!stepTip.shown}>
                  {run.state}
                </span>
              </span>
            )}
          </div>
        )}
      </div>
      {menu}
    </header>
  );
}

interface LinesProps {
  nameId: string;
  lineId: string;
  // wait gives its line and every item, with when it was recorded.
  wait?: SessionWait | undefined;
  // steps are all of the session's workflows, with their history.
  steps?: StepLineState | undefined;
  // presenceFailed says bunki-core's last answer for this session said it
  // couldn't take the lease that tells koto the person is here.
  presenceFailed?: boolean | undefined;
  // unlisted says the session list no longer has the session.
  unlisted?: boolean | undefined;
  // loading says the conversation has yet to be read.
  loading?: boolean | undefined;
  // notice is what a removal's answer left.
  notice?: ReactNode;
}

// HeaderLines is what there is to say under the header's line. Its box scrolls
// when it would take too much of the conversation's height, and only then a Tab
// stops at it, so that the keys can scroll it.
export function HeaderLines({ nameId, lineId, wait, steps, presenceFailed = false, unlisted = false, loading = false, notice }: LinesProps) {
  const stale = wait?.stale === true;
  const hasSteps = steps !== undefined && steps.status !== "none";
  const hasLines = wait?.line !== undefined || wait?.items !== undefined || hasSteps || presenceFailed || unlisted || loading || (notice ?? null) !== null;
  const { box, held, scrolls } = useScrolls(hasLines);
  return (
    <div className="conversation-top" ref={box} {...(scrolls ? { role: "group", "aria-labelledby": nameId, tabIndex: 0 } : {})}>
      {hasLines && (
        <div className="head-lines" ref={held}>
          {wait?.line !== undefined && (
            <p className={stale ? "conversation-wait stale" : "conversation-wait"} id={lineId} title={stale ? STALE_TITLE : undefined}>
              {wait.line}
            </p>
          )}
          {wait?.items !== undefined && (
            <ul className={stale ? "conversation-wait-items stale" : "conversation-wait-items"}>
              {wait.items.map((item, i) => (
                <li key={i}>{item}</li>
              ))}
              {wait.recorded !== undefined && <li className="conversation-wait-recorded">{wait.recorded}</li>}
            </ul>
          )}
          {notice}
          {steps !== undefined && <StepLine state={steps} />}
          {presenceFailed && (
            <p className="notice" role="status">
              {PRESENCE_FAILED}
            </p>
          )}
          {unlisted && <p className="notice">This session is no longer listed.</p>}
          {loading && <p className="notice">Loading...</p>}
        </div>
      )}
    </div>
  );
}

// useScrolls says whether the box has more in it than it shows. On a low window
// the box is as tall as what it holds, and the conversation scrolls instead.
function useScrolls(filled: boolean): { box: RefObject<HTMLDivElement | null>; held: RefObject<HTMLDivElement | null>; scrolls: boolean } {
  const box = useRef<HTMLDivElement | null>(null);
  const held = useRef<HTMLDivElement | null>(null);
  const [scrolls, setScrolls] = useState(false);
  useEffect(() => {
    const el = box.current;
    if (el === null) {
      return;
    }
    const measure = () => setScrolls(el.scrollHeight > el.clientHeight);
    measure();
    // The tests' DOM has no ResizeObserver.
    if (typeof ResizeObserver === "undefined") {
      return;
    }
    const watcher = new ResizeObserver(measure);
    watcher.observe(el);
    if (held.current !== null) {
      watcher.observe(held.current);
    }
    return () => watcher.disconnect();
  }, [filled]);
  return { box, held, scrolls };
}

// useTip shows the words that belong to an element while the pointer is on it
// or it has the focus, so what the pointer can read a key can too.
function useTip(): { shown: boolean; on: { onPointerEnter: () => void; onPointerLeave: () => void; onFocus: () => void; onBlur: () => void } } {
  const [pointed, setPointed] = useState(false);
  const [focused, setFocused] = useState(false);
  return {
    shown: pointed || focused,
    on: {
      onPointerEnter: () => setPointed(true),
      onPointerLeave: () => setPointed(false),
      onFocus: () => setFocused(true),
      onBlur: () => setFocused(false),
    },
  };
}

// useCut says whether the name is longer than its line. It's measured again
// when the name or the line's width changes.
function useCut(name: string): { box: RefObject<HTMLHeadingElement | null>; cut: boolean } {
  const box = useRef<HTMLHeadingElement | null>(null);
  const [cut, setCut] = useState(false);
  const measure = () => {
    const el = box.current;
    setCut(el !== null && el.scrollWidth > el.clientWidth);
  };
  useLayoutEffect(measure, [name]);
  useEffect(() => {
    // The tests' DOM has no ResizeObserver.
    if (box.current === null || typeof ResizeObserver === "undefined") {
      return;
    }
    const watcher = new ResizeObserver(measure);
    watcher.observe(box.current);
    return () => watcher.disconnect();
  }, []);
  return { box, cut };
}
