import { useId, useLayoutEffect, useRef, useState, type MouseEvent as ReactMouseEvent, type ReactNode, type RefObject } from "react";
import { SHOW_ALL } from "./OpenAsk";
import { keepOnePress } from "./pressCover";
import { settles } from "./settle";

export const SHOW_LESS = "Show less";

export interface CutText {
  // short is the text in at most three lines and, when that cuts it, the button
  // for the whole of it. While the whole text is open it's the button alone.
  short: ReactNode;
  // whole is all of the text once it's asked for, null before. It belongs in the
  // conversation's column, which scrolls.
  whole: ReactNode;
  shown: boolean;
  // box is whole's element, for the conversation to scroll to.
  box: RefObject<HTMLDivElement | null>;
}

// WholeText is the text as it came, never read as Markdown. words says it's what a
// person or bunki wrote, rather than a program's output. When it goes with the
// focus on it, the column it stood in gets the focus.
function WholeText({ id, text, of, words, box }: { id: string; text: string; of: string; words: boolean; box: RefObject<HTMLDivElement | null> }) {
  useLayoutEffect(() => {
    const own = box.current;
    const column = own?.closest<HTMLElement>(".conversation-column");
    return () => {
      if (own !== null && document.activeElement === own) {
        column?.focus({ preventScroll: true });
      }
    };
  }, [box]);
  return (
    <div className="whole-text" id={id} ref={box} role="group" aria-label={of} tabIndex={-1}>
      {words ? text : <code>{text}</code>}
    </div>
  );
}

// useCutText shows a text of any length over the conversation, where nothing
// scrolls by itself: three lines of it there, and all of it further down. of is
// what the text is of. It names the whole text to a screen reader, and its button
// to the guard for what moves. words is
// WholeText's. Another text is cut again. It's measured with the button there, which
// goes in the same step where it isn't needed: without it the conversation would be
// higher for a moment, the browser would scroll it back, and it would no longer
// be at its end.
export function useCutText(text: string, of: string, words = false): CutText {
  const line = useRef<HTMLParagraphElement | null>(null);
  const box = useRef<HTMLDivElement | null>(null);
  const [measured, setMeasured] = useState({ text: "", cut: false });
  const cut = measured.text !== text || measured.cut;
  const [asked, setAsked] = useState("");
  const id = useId();
  const shown = text !== "" && asked === text;
  // The same text that comes back later is cut again too.
  useLayoutEffect(() => setAsked(""), [text]);
  useLayoutEffect(() => {
    const el = line.current;
    // The three lines are away while the whole text shows.
    if (el === null) {
      return;
    }
    const measure = () => {
      const cut = el.scrollHeight > el.clientHeight;
      setMeasured((was) => (was.text === text && was.cut === cut ? was : { text, cut }));
    };
    measure();
    // The tests' DOM has no ResizeObserver.
    if (typeof ResizeObserver === "undefined") {
      return;
    }
    const watcher = new ResizeObserver(measure);
    watcher.observe(el);
    return () => watcher.disconnect();
  }, [text, shown]);
  // The second click of a double click doesn't take the text away again.
  const onPress = (event: ReactMouseEvent) => {
    if (event.detail <= 1) {
      setAsked(shown ? "" : text);
    }
  };
  return {
    short: text !== "" && (
      <>
        {!shown && (
          <p className={words ? "cut-text" : "detail cut-text"} ref={line}>
            {text}
          </p>
        )}
        {(cut || shown) && (
          <div className="cut-more">
            <button type="button" aria-expanded={shown} aria-controls={shown ? id : undefined} onKeyDown={keepOnePress} onClick={onPress} {...settles(`whole:${of}`)}>
              {shown ? SHOW_LESS : SHOW_ALL}
            </button>
          </div>
        )}
      </>
    ),
    whole: shown ? <WholeText id={id} text={text} of={of} words={words} box={box} /> : null,
    shown,
    box,
  };
}
