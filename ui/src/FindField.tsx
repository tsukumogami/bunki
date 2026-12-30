import { useEffect, useLayoutEffect, useRef, useState, type RefObject } from "react";
import { seeks } from "./find";
import { inHidden } from "./hidden";
import { Icon } from "./Icon";
import { keyName } from "./keys";

// OTHER_FIELDS keep their own Escape.
const OTHER_FIELDS = new Set(["input", "textarea", "select"]);

export const FIND = "Find a session";

// FOUND_NONE stands in the list's place when no name holds what was typed.
export const FOUND_NONE = "No session has that name.";

interface FieldProps {
  text: string;
  onText: (text: string) => void;
  // byKey says that Control or Command with K goes to this field.
  byKey?: boolean;
  // input is given by a caller that puts the focus in the field itself.
  input?: RefObject<HTMLInputElement | null> | undefined;
}

// FindField is the field a session's name is typed in. It keeps nothing: the
// caller holds the text and shows what it finds. There's one above the list and
// one on Overview, and never more than one that isn't hidden.
//
// Escape empties it from anywhere on the page but another field, once nothing
// that lies over the page is left to close. The key held down goes on repeating,
// and that does nothing more. When it was pressed beside the field, in the list
// or on Overview, the focus goes to the field, since what had it may be drawn
// anew. A field that's hidden leaves the key alone.
export function FindField({ text, onText, byKey = false, input }: FieldProps) {
  const own = useRef<HTMLInputElement>(null);
  const field = input ?? own;
  const now = useRef({ text, onText });
  useLayoutEffect(() => {
    now.current = { text, onText };
  });
  // The listener is there from the start, before the page's own for the same key,
  // which goes home.
  useEffect(() => {
    let held = false;
    const onKey = (event: KeyboardEvent) => {
      const el = field.current;
      if (event.key !== "Escape" || el === null) {
        return;
      }
      if (!event.repeat) {
        const other = event.target !== el && OTHER_FIELDS.has((event.target as { localName?: string } | null)?.localName ?? "");
        // An Escape that ends the composing of a letter is the keyboard's, and
        // one that put away a card or a list laid over the page has done its
        // work.
        held = !event.defaultPrevented && !event.isComposing && !other && now.current.text !== "" && !inHidden(el);
        if (held) {
          if (el.closest(".column")?.contains(document.activeElement) === true) {
            el.focus();
          }
          now.current.onText("");
        }
      }
      if (held) {
        event.preventDefault();
      }
    };
    document.addEventListener("keydown", onKey);
    return () => document.removeEventListener("keydown", onKey);
  }, [field]);
  return (
    <label className="find">
      <Icon name="find" />
      <input
        ref={field}
        type="text"
        title={byKey ? `${FIND} (${keyName("K")})` : FIND}
        value={text}
        placeholder={FIND}
        aria-label={FIND}
        autoComplete="off"
        spellCheck={false}
        onChange={(event) => onText(event.target.value)}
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
