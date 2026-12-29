import { useEffect, useId, useLayoutEffect, useRef, useState, type ReactNode, type RefObject } from "react";
import { Mark } from "./Mark";
import { PRESENCE_FAILED } from "./presence";
import { StepLine, type StepLineState } from "./StepLine";
import { latestRun, stepWords } from "./stepWords";
import type { Mark as MarkValue } from "./types";
import { STALE_TITLE, type SessionWait } from "./waits";

interface Props {
  name: string;
  // mark is the session's mark from the latest list; none before the list is
  // read.
  mark?: MarkValue | undefined;
  // gone is the reason the session can't take messages, drawn as its state;
  // undefined while it can.
  gone?: string | undefined;
  // wait is what the session's wait says (waits.ts): the mark it draws in place
  // of the session's own, the line under the header, and every item of the wait
  // with when it was recorded.
  wait?: SessionWait | undefined;
  // steps is where the session's workflows stand. The header names the step of
  // the one active last; the lines under it have them all, with their history.
  steps?: StepLineState | undefined;
  // menu is the three dots and what they open.
  menu?: ReactNode;
  // presenceFailed says bunki-core's last answer for this session said it
  // couldn't take the lease that tells koto the person is here.
  presenceFailed?: boolean | undefined;
  // unlisted says the session list no longer has the session.
  unlisted?: boolean | undefined;
  // loading says the conversation has yet to be read.
  loading?: boolean | undefined;
  // notice is what a removal's answer left.
  notice?: ReactNode;
  // nameId is the id the name takes, for a label elsewhere that points at it.
  nameId?: string | undefined;
}

// ConversationHeader names the session, says its state and the step its
// workflow is at, and holds the menu. What else there is to say stands under
// its line.
export function ConversationHeader({ name, mark, gone, wait, steps, menu, presenceFailed = false, unlisted = false, loading = false, notice, nameId }: Props) {
  const id = useId();
  const title = nameId ?? `${id}title`;
  const { box, cut } = useCut(name);
  const run = steps?.status === "running" ? latestRun(steps.runs) : undefined;
  const step = run === undefined ? "" : stepWords(run.state);
  const nameTip = useTip();
  const stepTip = useTip();
  const named = [title, mark !== undefined ? `${id}mark` : "", wait?.line !== undefined ? `${id}line` : ""].filter((n) => n !== "").join(" ");
  const stale = wait?.stale === true;
  const hasSteps = steps !== undefined && steps.status !== "none";
  const hasLines = wait?.line !== undefined || wait?.items !== undefined || hasSteps || presenceFailed || unlisted || loading || (notice ?? null) !== null;
  return (
    <>
      <header className="conversation-head" role="group" aria-labelledby={named}>
        <div className="head-text">
          <h2 className="head-name" id={title} ref={box} tabIndex={cut ? 0 : undefined} {...nameTip.on}>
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
                  <Mark task={gone === undefined ? { mark } : { mark, can_message: false, message_reason: gone }} wait={wait?.mark} wordId={`${id}mark`} />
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
      {hasLines && (
        <div className="head-lines">
          {wait?.line !== undefined && (
            <p className={stale ? "conversation-wait stale" : "conversation-wait"} id={`${id}line`} title={stale ? STALE_TITLE : undefined}>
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
    </>
  );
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
