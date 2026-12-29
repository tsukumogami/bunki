import { useRef, useState, type ReactNode, type RefObject } from "react";
import { CardPlace, SETTLE_MS } from "./cardPlace";

// Cover is where something stood on the screen when it was pressed. id tells one
// press from the next: what was pressed can be opened again by key and closed
// while a cover stands, and the first one's end mustn't end the second.
interface Cover {
  id: number;
  top: number;
  left: number;
  width: number;
  height: number;
}

// useCover keeps a menu's or a card's place from handing a click to what comes
// there once it has gone: a double click's second click was meant for what was
// pressed. For SETTLE_MS after cover is called, an empty CardPlace, the guard a
// permission card has, stands there and takes no press, so the focus doesn't
// move either. Its place is on the screen, not in the page, since giving the
// focus back may scroll what's under the pointer. ended resolves once it's gone,
// at once when there's none.
export function useCover(covered: RefObject<HTMLElement | null>): { shown: ReactNode; cover: () => void; ended: () => Promise<void> } {
  const [place, setPlace] = useState<Cover | null>(null);
  const last = useRef(0);
  const ending = useRef<Promise<void>>(Promise.resolve());
  const cover = () => {
    const el = covered.current;
    // Most of the tests' pages lay nothing out.
    if (el === null || typeof el.getBoundingClientRect !== "function") {
      return;
    }
    const { top, left, width, height } = el.getBoundingClientRect();
    const id = ++last.current;
    setPlace({ id, top, left, width, height });
    ending.current = new Promise((resolve) => {
      setTimeout(() => {
        setPlace((now) => (now?.id === id ? null : now));
        resolve();
      }, SETTLE_MS);
    });
  };
  // The page's policy blocks style attributes, not a script's own changes.
  const placed = (el: HTMLDivElement | null) => {
    if (el !== null && place !== null) {
      el.style.top = `${place.top}px`;
      el.style.left = `${place.left}px`;
      el.style.width = `${place.width}px`;
      el.style.height = `${place.height}px`;
    }
  };
  const shown = place !== null && (
    <CardPlace key={place.id} className="press-place">
      <div className="press-cover" ref={placed} />
    </CardPlace>
  );
  return { shown, cover, ended: () => ending.current };
}
