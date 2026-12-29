import { useLayoutEffect, useRef, useState, type RefObject } from "react";
import { seeks } from "./find";
import { Icon } from "./Icon";

export const FIND = "Find a session";

// FOUND_NONE stands in the list's place when no name holds what was typed.
export const FOUND_NONE = "No session has that name.";

// FindField is the field a session's name is typed in. It keeps nothing: the
// caller holds the text and shows what it finds.
export function FindField({ text, onText }: { text: string; onText: (text: string) => void }) {
  return (
    <label className="find">
      <Icon name="find" />
      <input
        type="text"
        value={text}
        placeholder={FIND}
        aria-label={FIND}
        autoComplete="off"
        spellCheck={false}
        onChange={(event) => onText(event.target.value)}
        onKeyDown={(event) => {
          // An Escape that ends the composing of a letter is the keyboard's, and
          // one that put away a list laid over the page has done its work.
          if (!event.defaultPrevented && event.key === "Escape" && text !== "" && !event.nativeEvent.isComposing) {
            event.preventDefault();
            onText("");
          }
        }}
      />
    </label>
  );
}

export interface Find {
  text: string;
  onText: (text: string) => void;
  // list goes on the element the list scrolls in.
  list: RefObject<HTMLDivElement | null>;
  // turned is called as the list goes from tree to flat or back.
  turned: () => void;
}

// useFind holds what's typed in the field above the list, and the list's place.
// What's found is read from its top. Once nothing is sought the list is back
// where it was scrolled to when the search began, or at its top when Tree or
// Flat turned it into the other layout meanwhile: that place was never the
// other's. A window that moves to another workspace starts with an empty field.
export function useFind(root: string | null): Find {
  const list = useRef<HTMLDivElement>(null);
  const [kept, setKept] = useState({ root, text: "", place: 0, other: false });
  if (kept.root !== root) {
    setKept({ root, text: "", place: 0, other: false });
  }
  const { text, other } = kept;
  const place = other ? 0 : kept.place;
  const seeking = seeks(text);
  const drawn = useRef("");
  useLayoutEffect(() => {
    const before = drawn.current;
    drawn.current = text;
    const scroller = list.current;
    if (scroller !== null && before.trim() !== text.trim()) {
      scroller.scrollTop = seeking ? 0 : place;
    }
  }, [text, seeking, place]);
  const onText = (next: string) => {
    // Read before the found rows are drawn: a shorter list can't be scrolled
    // as far, and the browser moves it at once.
    const at = seeking ? kept.place : (list.current?.scrollTop ?? 0);
    setKept({ root, text: next, place: at, other: seeking && other });
  };
  const turned = () => {
    if (seeking) {
      setKept((was) => ({ ...was, other: !was.other }));
    }
  };
  return { text, onText, list, turned };
}
