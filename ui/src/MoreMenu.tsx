import { useContext, useEffect, useId, useLayoutEffect, useRef, useState, type FocusEvent as ReactFocusEvent, type KeyboardEvent as ReactKeyboardEvent, type RefObject } from "react";
import { Covered } from "./covered";
import { useEscape } from "./escapeKey";
import { Icon } from "./Icon";
import { keepOnePress, useCover } from "./pressCover";
import { settles } from "./settle";

// The menu's words.
export const MORE = "More";
export const HIDE_TOOLS = "Hide what it ran";
export const SHOW_TOOLS = "Show what it ran";
export const ASK_REMOVE = "Remove session...";

interface Props {
  // button is the three dots, which take the focus back once the menu, or the
  // question it opened, has closed.
  button: RefObject<HTMLButtonElement | null>;
  // hasTools says the conversation holds something the session ran.
  hasTools: boolean;
  toolsShown: boolean;
  onTools: () => void;
  // onRemove opens the question before a removal; none for a session that can't
  // be removed from here.
  onRemove?: (() => void) | undefined;
  // removing says a removal is under way. The header is inert then, so the item
  // turned off is a second guard, for a click that reaches it all the same.
  removing?: boolean | undefined;
}

interface Item {
  id: "tools" | "remove";
  label: string;
  className: string;
  onSelect: () => void;
  disabled: boolean;
  // keys is the shortcut that does the same. The menu only names it: the
  // conversation listens for it, open or closed.
  keys?: string;
}

// MoreMenu is the three dots in a conversation's header and the menu they open.
// With nothing to offer there are no dots. Escape closes the menu alone and a
// press elsewhere closes it too; opening it, moving in it and choosing work by
// key. What changes in the header while it's open leaves it open.
export function MoreMenu({ button, hasTools, toolsShown, onTools, onRemove, removing = false }: Props) {
  // open is what takes the focus as the menu opens: the item at one of its
  // ends, or, after a press with the mouse, the menu itself.
  const [open, setOpen] = useState<"first" | "last" | "menu" | null>(null);
  const menu = useRef<HTMLDivElement | null>(null);
  const items = useRef<(HTMLButtonElement | null)[]>([]);
  const id = useId();
  const { shown: covered, cover } = useCover(menu);

  const list: Item[] = [
    ...(hasTools ? [{ id: "tools" as const, label: toolsShown ? HIDE_TOOLS : SHOW_TOOLS, className: "more-item", onSelect: onTools, disabled: false, keys: "Control+O" }] : []),
    ...(onRemove !== undefined ? [{ id: "remove" as const, label: ASK_REMOVE, className: "more-item more-remove", onSelect: onRemove, disabled: removing }] : []),
  ];
  const usable = list.flatMap((item, i) => (item.disabled ? [] : [i]));
  const count = usable.length;
  const isOpen = open !== null && list.length > 0;

  // focused is the place among the usable items of the one that has the focus.
  const focused = () => usable.findIndex((i) => items.current[i] === document.activeElement);
  const focusItem = (place: number) => items.current[usable[place] ?? -1]?.focus();
  // It runs again when an item comes or goes, since the focus may have been on
  // the one that went.
  useLayoutEffect(() => {
    if (!isOpen || focused() !== -1) {
      return;
    }
    if (open === "menu") {
      menu.current?.focus();
    } else {
      focusItem(open === "last" ? count - 1 : 0);
    }
  }, [isOpen, open, count]);
  // A menu whose items have all gone doesn't open by itself when they're back.
  useEffect(() => {
    if (list.length === 0) {
      setOpen(null);
    }
  }, [list.length]);

  // A list laid over the main area, or a pane in its place, leaves the menu out
  // of reach, and the next Escape has that to put away.
  const outOfReach = useContext(Covered);
  useEffect(() => {
    if (outOfReach) {
      setOpen(null);
    }
  }, [outOfReach]);

  const close = () => {
    setOpen(null);
    button.current?.focus();
  };
  useEscape(isOpen, close);

  useEffect(() => {
    if (!isOpen) {
      return;
    }
    const onPress = (event: Event) => {
      const on = event.target as Node | null;
      if (menu.current?.contains(on) !== true && button.current?.contains(on) !== true) {
        setOpen(null);
      }
    };
    document.addEventListener("pointerdown", onPress, true);
    return () => document.removeEventListener("pointerdown", onPress, true);
  }, [isOpen]);

  if (list.length === 0) {
    return <>{covered}</>;
  }

  const onMenuKey = (event: ReactKeyboardEvent) => {
    if (event.ctrlKey || event.altKey || event.metaKey) {
      return;
    }
    const now = focused();
    // From the menu itself, where now is -1, either arrow goes to the first item:
    // there are never more than two.
    const next: Record<string, number> = { ArrowDown: (now + 1) % count, ArrowUp: (now - 1 + count) % count, Home: 0, End: count - 1 };
    const to = next[event.key];
    if (to !== undefined) {
      event.preventDefault();
      focusItem(to);
    } else if (event.key === "Tab" && event.shiftKey) {
      event.preventDefault();
      close();
    } else if (event.key === "Tab") {
      // From the dots, the browser goes on to what follows the header.
      close();
    }
  };
  // The focus can leave without a key or a press of its own.
  const onLeave = (event: ReactFocusEvent) => {
    const to = event.relatedTarget as Node | null;
    if (to !== null && to !== button.current && menu.current?.contains(to) !== true) {
      setOpen(null);
    }
  };

  return (
    <>
      <button
        type="button"
        className="head-button"
        ref={button}
        aria-label={MORE}
        title={MORE}
        aria-haspopup="menu"
        aria-expanded={isOpen}
        aria-controls={isOpen ? id : undefined}
        // The second click of a double-click that opened the session may land here.
        {...settles("more")}
        // A click that a key or a screen reader made counts no presses.
        onClick={(event) => setOpen(isOpen ? null : event.detail === 0 ? "first" : "menu")}
        onKeyDown={(event) => {
          keepOnePress(event);
          if (event.key === "ArrowDown" || event.key === "ArrowUp") {
            event.preventDefault();
            setOpen(event.key === "ArrowDown" ? "first" : "last");
          }
        }}
      >
        <Icon name="more" />
      </button>
      {isOpen && (
        <div className="more-menu" id={id} ref={menu} role="menu" tabIndex={-1} aria-label={MORE} onKeyDown={onMenuKey} onBlur={onLeave}>
          {list.map((item, i) => (
            <button
              key={item.id}
              type="button"
              role="menuitem"
              tabIndex={-1}
              className={item.className}
              disabled={item.disabled}
              aria-keyshortcuts={item.keys}
              ref={(el) => {
                items.current[i] = el;
              }}
              onKeyDown={keepOnePress}
              onClick={() => {
                cover();
                close();
                item.onSelect();
              }}
            >
              {item.label}
            </button>
          ))}
        </div>
      )}
      {covered}
    </>
  );
}
