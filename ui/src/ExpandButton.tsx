import { createContext, useContext, useLayoutEffect, useRef } from "react";
import { Icon } from "./Icon";
import { once } from "./Menu";
import type { Expand } from "./paneShape";

// Expanding is what the button needs of the window's shape. Frame.tsx gives it,
// and the views between them don't pass it on.
export interface Expanding {
  // expand is the button as it is now, none in a window with no room for the list.
  expand: Expand | undefined;
  onPress: (expand: Expand) => void;
  // onFocusGone is called as the button goes while it has the focus.
  onFocusGone: () => void;
}
export const ExpandContext = createContext<Expanding | null>(null);

// ExpandButton gives the conversation all the room there is, and brings back
// what it had beside it. It's one element both ways, so it keeps the focus.
export function ExpandButton() {
  const at = useContext(ExpandContext);
  const button = useRef<HTMLButtonElement>(null);
  const focusGone = useRef(at?.onFocusGone);
  useLayoutEffect(() => {
    focusGone.current = at?.onFocusGone;
  });
  const expand = at?.expand;
  const there = expand !== undefined;
  // React cleans up here before it takes the button off the page.
  useLayoutEffect(() => {
    const el = button.current;
    return () => {
      if (el !== null && document.activeElement === el) {
        focusGone.current?.();
      }
    };
  }, [there]);
  if (at === null || expand === undefined) {
    return null;
  }
  return (
    <button type="button" className="head-button" ref={button} aria-label={expand.name} title={expand.name} onClick={() => at.onPress(expand)} onKeyDown={once}>
      <Icon name={expand.back ? "shrink" : "enlarge"} />
    </button>
  );
}
