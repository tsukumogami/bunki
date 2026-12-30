import { useEffect, useId, useLayoutEffect, useRef, useState, type FocusEvent, type HTMLAttributes, type KeyboardEvent, type MouseEvent, type ReactNode, type Ref, type RefObject } from "react";
import { useEscape } from "./escapeKey";
import { keepOnePress, useCover } from "./pressCover";

// MenuEntry is what a menu has to know of an entry: a name no other has, and
// whether it's off, so that the keys pass it by.
export interface MenuEntry {
  id: string;
  disabled?: boolean;
}

interface OpenMenu {
  isOpen: boolean;
  // buttonProps, menuProps and entryProps go on the button, on the box with the
  // role of a menu, and on the entry at that place in the list.
  buttonProps: HTMLAttributes<HTMLButtonElement>;
  menuProps: HTMLAttributes<HTMLDivElement> & { ref: Ref<HTMLDivElement> };
  entryProps: (place: number) => { ref: Ref<HTMLButtonElement>; onKeyDown: (event: KeyboardEvent) => void };
  // pick closes the menu on an entry, and then does what it says.
  pick: (does: () => void) => void;
  // covered is what stands where the menu was, for a moment after pick. It's
  // drawn whether the menu is open or not.
  covered: ReactNode;
}

// useOpenMenu opens and closes a menu under its button, and moves in it. Escape
// closes the menu alone and a press elsewhere closes it too; opening it, moving
// in it and choosing work by key. The focus goes back to the button, but after a
// press elsewhere it's where the press put it. What changes on the page while it's
// open, its entries included, leaves it open. With closesWithWindow it closes too
// when the window loses the focus, and it closes as outOfReach becomes true, which
// leaves the focus alone.
export function useOpenMenu(
  button: RefObject<HTMLButtonElement | null>,
  entries: MenuEntry[],
  { closesWithWindow = false, outOfReach = false }: { closesWithWindow?: boolean; outOfReach?: boolean } = {},
): OpenMenu {
  // open is what takes the focus as the menu opens: the entry at one of its
  // ends, or, after a press with the mouse, the menu itself.
  const [open, setOpen] = useState<"first" | "last" | "menu" | null>(null);
  // byArrow is the end an arrow key opens the menu at. The key clicks the button,
  // since a click is what settle.tsx takes for the person's own opening: the
  // entries then take a press at once.
  const byArrow = useRef<"first" | "last" | null>(null);
  const menu = useRef<HTMLDivElement | null>(null);
  const drawn = useRef<(HTMLButtonElement | null)[]>([]);
  const id = useId();
  const { shown: covered, cover } = useCover(menu);

  const usable = entries.flatMap((entry, i) => (entry.disabled === true ? [] : [i]));
  const count = usable.length;
  const isOpen = open !== null && entries.length > 0;
  // which says when an entry came, went or was turned off.
  const which = JSON.stringify(usable.map((i) => entries[i]?.id));

  // focused is the place among the usable entries of the one that has the focus.
  const focused = () => usable.findIndex((i) => drawn.current[i] === document.activeElement);
  const focusEntry = (place: number) => drawn.current[usable[place] ?? -1]?.focus();
  // It runs again when an entry comes or goes, since the focus may have been on
  // the one that went.
  useLayoutEffect(() => {
    if (!isOpen || focused() !== -1) {
      return;
    }
    if (open === "menu") {
      menu.current?.focus();
    } else {
      focusEntry(open === "last" ? count - 1 : 0);
    }
  }, [isOpen, open, which]);
  // A menu whose entries have all gone doesn't open by itself when they're back.
  useEffect(() => {
    if (entries.length === 0) {
      setOpen(null);
    }
  }, [entries.length]);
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
  }, [isOpen, button]);

  useEffect(() => {
    if (!isOpen || !closesWithWindow) {
      return;
    }
    // The button has the focus when the window gets it back.
    const onBlur = () => {
      setOpen(null);
      button.current?.focus();
    };
    window.addEventListener("blur", onBlur);
    return () => window.removeEventListener("blur", onBlur);
  }, [isOpen, closesWithWindow, button]);

  const onMenuKey = (event: KeyboardEvent) => {
    if (event.ctrlKey || event.altKey || event.metaKey) {
      return;
    }
    const now = focused();
    // From the menu itself, where now is -1, either arrow goes to the first entry.
    const next: Record<string, number> = { ArrowDown: (now + 1) % count, ArrowUp: now === -1 ? 0 : (now - 1 + count) % count, Home: 0, End: count - 1 };
    const to = next[event.key];
    if (to !== undefined) {
      event.preventDefault();
      focusEntry(to);
    } else if (event.key === "Tab" && event.shiftKey) {
      event.preventDefault();
      close();
    } else if (event.key === "Tab") {
      // From the button, the browser goes on to what follows it.
      close();
    }
  };
  // The focus can leave without a key or a press of its own.
  const onLeave = (event: FocusEvent) => {
    const to = event.relatedTarget as Node | null;
    if (to !== null && to !== button.current && menu.current?.contains(to) !== true) {
      setOpen(null);
    }
  };

  return {
    isOpen,
    buttonProps: {
      "aria-haspopup": "menu",
      "aria-expanded": isOpen,
      "aria-controls": isOpen ? id : undefined,
      // A click that a key or a screen reader made counts no presses.
      onClick: (event: MouseEvent) => {
        setOpen(byArrow.current ?? (isOpen ? null : event.detail === 0 ? "first" : "menu"));
        byArrow.current = null;
      },
      onKeyDown: (event: KeyboardEvent) => {
        keepOnePress(event);
        if (event.key === "ArrowDown" || event.key === "ArrowUp") {
          event.preventDefault();
          byArrow.current = event.key === "ArrowDown" ? "first" : "last";
          button.current?.click();
          // A button that just came or moved takes no click yet (settle.tsx). The
          // key was pressed on it all the same.
          if (byArrow.current !== null) {
            setOpen(byArrow.current);
            byArrow.current = null;
          }
        }
      },
    },
    menuProps: { id, ref: menu, role: "menu", tabIndex: -1, onKeyDown: onMenuKey, onBlur: onLeave },
    entryProps: (place) => ({
      ref: (el) => {
        drawn.current[place] = el;
      },
      onKeyDown: keepOnePress,
    }),
    pick: (does) => {
      cover();
      close();
      does();
    },
    covered,
  };
}
