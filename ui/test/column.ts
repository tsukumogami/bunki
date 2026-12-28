// A made-up layout of a conversation, for tests under the DOM in dom.ts,
// which lays nothing out: the conversation's top, the column that scrolls and
// the message box under it. The box takes the height of what's in it, and the
// column what's left, as the page's styles have it.
import { elements, FakeElement } from "./dom";

// VIEW is the window's height when a test names none.
export const VIEW = 900;

// Heights gives an element's height, or undefined for one that's as tall as
// what it holds.
export type Heights = (el: FakeElement) => number | undefined;

// HEIGHTS are the heights a test gets when it names none.
export const HEIGHTS: Heights = (el) => {
  if (el.getAttribute("data-item") !== null || el.hasClass("conversation-top") || el.localName === "form") {
    return 100;
  }
  return el.hasClass("earlier-control") ? 40 : undefined;
};

export interface Rect {
  top: number;
  bottom: number;
}

export interface LaidOut {
  // rect is where an element is on the screen.
  rect(el: FakeElement): Rect;
  remove(): void;
}

const NAMES = ["getBoundingClientRect", "clientHeight", "scrollHeight"] as const;

// Window is the window's height, and over how much of it each notice over the
// conversation takes.
export interface Window {
  view?: number;
  over?: number;
}

// layOut gives every element a box until remove is called. What's inside an
// element of a set height is 20 pixels tall, each 10 under the one before.
export function layOut(heights: Heights = HEIGHTS, { view = VIEW, over = 0 }: Window = {}): LaidOut {
  const kids = (el: FakeElement) => el.childNodes.filter((c): c is FakeElement => c instanceof FakeElement);
  const height = (el: FakeElement): number =>
    el.hasAttribute("hidden") || el.hasClass("to-newest")
      ? 0
      : (heights(el) ?? (Number.parseFloat(el.style.height ?? "") || kids(el).reduce((sum, c) => sum + height(c), 0)));
  const part = (section: FakeElement, name: string) => elements(section).find((e) => e.hasClass(name));
  const sectionOf = (el: FakeElement): FakeElement | null => {
    for (let n: unknown = el; n instanceof FakeElement; n = n.parentNode) {
      if (n.hasClass("conversation")) {
        return n;
      }
    }
    return null;
  };
  const topOf = (section: FakeElement) => {
    const beside = section.parentNode instanceof FakeElement ? kids(section.parentNode) : [];
    return over * beside.filter((el) => el.hasClass("notice")).length;
  };
  const offsets = new Map<FakeElement, number>();
  const shown = (section: FakeElement): Rect => {
    const of = (name: string) => {
      const el = part(section, name);
      return el === undefined ? 0 : height(el);
    };
    return { top: topOf(section) + of("conversation-top"), bottom: view - of("conversation-foot") };
  };
  const endOf = (column: FakeElement) => {
    const { top, bottom } = shown(sectionOf(column) as FakeElement);
    return Math.max(0, height(column) - (bottom - top));
  };
  // A browser keeps scrollTop between 0 and the end of what the column holds.
  const scrolls = (column: FakeElement) => {
    if (offsets.has(column)) {
      return;
    }
    offsets.set(column, column.scrollTop);
    const within = (v: number) => {
      const now = sectionOf(column) === null ? v : Math.max(0, Math.min(v, endOf(column)));
      offsets.set(column, now);
      return now;
    };
    Object.defineProperty(column, "scrollTop", { configurable: true, get: () => within(offsets.get(column) ?? 0), set: within });
  };
  const rect = (el: FakeElement): Rect => {
    const section = sectionOf(el);
    if (section === null) {
      return { top: 0, bottom: 0 };
    }
    if (el === section) {
      return { top: topOf(section), bottom: view };
    }
    const column = part(section, "conversation-column");
    if (column !== undefined) {
      scrolls(column);
    }
    const area = shown(section);
    if (el === column) {
      return area;
    }
    const found = new Map<FakeElement, Rect>();
    const place = (at: FakeElement, y: number) => {
      const h = height(at);
      found.set(at, { top: y, bottom: y + h });
      if (heights(at) !== undefined) {
        elements(at).forEach((inner, i) => inner !== at && found.set(inner, { top: y + Math.min(10 * i, h - 20), bottom: y + Math.min(10 * i, h - 20) + 20 }));
        return;
      }
      for (const c of kids(at)) {
        place(c, y);
        y += height(c);
      }
    };
    const [head, foot] = [part(section, "conversation-top"), part(section, "conversation-foot")];
    if (head !== undefined) {
      place(head, topOf(section));
    }
    if (foot !== undefined) {
      place(foot, area.bottom);
    }
    if (column !== undefined) {
      // What's shorter than the column stands at its lower end.
      const short = Math.max(0, area.bottom - area.top - height(column));
      place(column, area.top + short - column.scrollTop);
    }
    return found.get(el) ?? { top: 0, bottom: 0 };
  };
  const measured = (get: (el: FakeElement) => number) => ({
    configurable: true,
    get(this: FakeElement) {
      return get(this);
    },
  });
  const clientHeight = (el: FakeElement) => rect(el).bottom - rect(el).top;
  Object.defineProperties(FakeElement.prototype, {
    getBoundingClientRect: {
      configurable: true,
      value(this: FakeElement) {
        return { left: 0, right: 800, ...rect(this) };
      },
    },
    // A browser gives these two in whole pixels, though a box can end between them.
    clientHeight: measured((el) => Math.round(clientHeight(el))),
    scrollHeight: measured((el) => Math.round(Math.max(clientHeight(el), height(el)))),
  });
  return {
    rect,
    remove() {
      for (const name of NAMES) {
        Reflect.deleteProperty(FakeElement.prototype, name);
      }
    },
  };
}

// columnOf is the one column that scrolls under root.
export function columnOf(root: FakeElement): FakeElement {
  const found = elements(root).filter((e) => e.hasClass("conversation-column"));
  if (found.length !== 1) {
    throw new Error(`${found.length} columns`);
  }
  return found[0] as FakeElement;
}
