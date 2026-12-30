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
  if (at === null || at.expand === undefined) {
    return null;
  }
  return <ButtonThere expand={at.expand} onPress={at.onPress} onFocusGone={at.onFocusGone} />;
}

// ButtonThere is the button while there's room for it. It's a component of its own
// because it has to go as a whole: React runs its cleanup before it takes the button
// off the page then. In a component that stays and draws nothing the cleanup comes
// after that, when the browser has given the focus to the body.
function ButtonThere({ expand, onPress, onFocusGone }: Omit<Expanding, "expand"> & { expand: Expand }) {
  const button = useRef<HTMLButtonElement>(null);
  const focusGone = useRef(onFocusGone);
  useLayoutEffect(() => {
    focusGone.current = onFocusGone;
  });
  useLayoutEffect(() => {
    const el = button.current;
    return () => {
      if (el !== null && document.activeElement === el) {
        focusGone.current();
      }
    };
  }, []);
  return (
    <button type="button" className="head-button" ref={button} aria-label={expand.name} title={expand.name} onClick={() => onPress(expand)} onKeyDown={once}>
      <Icon name={expand.back ? "shrink" : "enlarge"} />
    </button>
  );
}
