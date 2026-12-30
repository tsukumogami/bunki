// The page's stylesheet worked out on static markup, the way a browser would
// apply it: which rules match an element, which declaration wins, and what
// an element inherits. The tests have no browser, so this is how they ask
// what a control looks like at rest, under the pointer and while pressed.
// It lays nothing out. A selector it can't read throws, so a new kind of
// selector is added here on purpose instead of being skipped.
import { readStylesheet, type CssNode } from "../scripts/css.mjs";

export interface El {
  tag: string;
  attrs: Map<string, string>;
  classes: Set<string>;
  parent: El | null;
  children: El[];
  // text says the element holds text of its own, not only its children's.
  text: boolean;
  // checked is the live element's own property (readLive). A click changes it
  // and leaves the attribute as it was. Markup has only the attribute.
  checked?: boolean | undefined;
}

const VOID = new Set(["input", "br", "hr", "img", "wbr"]);

function element(tag: string, attrs: Map<string, string>, parent: El | null): El {
  const e: El = { tag, attrs, classes: new Set((attrs.get("class") ?? "").split(/\s+/).filter((c) => c !== "")), parent, children: [], text: false };
  parent?.children.push(e);
  return e;
}

// readMarkup reads renderToStaticMarkup's output under an html element.
export function readMarkup(html: string): El {
  const root = element("html", new Map(), null);
  let at: El = root;
  let last = 0;
  for (const m of html.matchAll(/<(\/?)([a-zA-Z][a-zA-Z0-9]*)((?:\s+[a-zA-Z_:][-a-zA-Z0-9_:.]*(?:="[^"]*")?)*)\s*(\/?)>/g)) {
    if (html.slice(last, m.index).trim() !== "") {
      at.text = true;
    }
    last = m.index + m[0].length;
    const tag = (m[2] ?? "").toLowerCase();
    if (m[1] === "/") {
      if (at.tag !== tag || at.parent === null) {
        throw new Error(`the markup closes ${tag} inside ${at.tag}`);
      }
      at = at.parent;
      continue;
    }
    const attrs = new Map([...(m[3] ?? "").matchAll(/([a-zA-Z_:][-a-zA-Z0-9_:.]*)(?:="([^"]*)")?/g)].map((a): [string, string] => [a[1] ?? "", a[2] ?? ""]));
    const e = element(tag, attrs, at);
    if (!VOID.has(tag) && m[4] !== "/") {
      at = e;
    }
  }
  if (at !== root) {
    throw new Error(`the markup never closes ${at.tag}`);
  }
  return root;
}

// Live is what readLive asks of an element of the page while it runs.
export interface Live {
  localName: string;
  childNodes: readonly unknown[];
  getAttributeNames(): string[];
  getAttribute(name: string): string | null;
}

function isLive(node: unknown): node is Live {
  return typeof node === "object" && node !== null && "getAttributeNames" in node;
}

// readLive reads a rendered element and what it holds, under an html element,
// with each box's checked as the page has it now.
export function readLive(live: Live): El {
  const root = element("html", new Map(), null);
  const read = (node: Live, parent: El) => {
    const e = element(node.localName, new Map(node.getAttributeNames().map((n): [string, string] => [n, node.getAttribute(n) ?? ""])), parent);
    // React sets a field's type as a property, which dom.ts doesn't write back.
    const type: unknown = Reflect.get(node, "type");
    if (typeof type === "string") {
      e.attrs.set("type", type);
    }
    const checked: unknown = Reflect.get(node, "checked");
    if (typeof checked === "boolean") {
      e.checked = checked;
    }
    for (const child of node.childNodes) {
      if (isLive(child)) {
        read(child, e);
      } else if (String(Reflect.get(child as object, "textContent") ?? "").trim() !== "") {
        e.text = true;
      }
    }
  };
  read(live, root);
  return root;
}

export function all(e: El): El[] {
  return e.children.flatMap((c) => [c, ...all(c)]);
}

// State is what the pointer is on, and whether it's pressing. Both reach the
// element and everything it's in, as :hover and :active do.
export interface State {
  on: El;
  pressed: boolean;
}

interface Compound {
  tag: string | null;
  classes: string[];
  attrs: [string, string | null][];
  pseudos: string[];
  not: Compound[];
  // has is what the element has to hold: as a child, or at any depth.
  has: { compound: Compound; child: boolean }[];
}

interface Selector {
  parts: { compound: Compound; child: boolean; later: boolean }[];
  weight: number;
}

const PSEUDO = new Set([":root", ":enabled", ":disabled", ":checked", ":hover", ":active", ":focus", ":focus-visible", ":focus-within", ":first-child", ":last-child", ":empty"]);

function readCompound(text: string): { compound: Compound; weight: number } {
  const c: Compound = { tag: null, classes: [], attrs: [], pseudos: [], not: [], has: [] };
  let weight = 0;
  let rest = text;
  while (rest !== "") {
    const m =
      /^([a-z][a-z0-9]*)/.exec(rest) ??
      /^\*/.exec(rest) ??
      /^\.([\w-]+)/.exec(rest) ??
      /^\[([\w-]+)(?:="([^"]*)")?\]/.exec(rest) ??
      /^:not\(([^()]+)\)/.exec(rest) ??
      /^:has\(\s*(>?)\s*([^\s()>]+)\s*\)/.exec(rest) ??
      /^:[a-z-]+/.exec(rest);
    if (m === null) {
      throw new Error(`the selector part "${text}" is outside what this reads`);
    }
    const found = m[0];
    if (found.startsWith(".")) {
      c.classes.push(m[1] ?? "");
      weight += 100;
    } else if (found.startsWith("[")) {
      c.attrs.push([m[1] ?? "", m[2] ?? null]);
      weight += 100;
    } else if (found.startsWith(":not(")) {
      const inner = readCompound(m[1] ?? "");
      c.not.push(inner.compound);
      weight += inner.weight;
    } else if (found.startsWith(":has(")) {
      const inner = readCompound(m[2] ?? "");
      c.has.push({ compound: inner.compound, child: m[1] === ">" });
      weight += inner.weight;
    } else if (found.startsWith(":")) {
      if (!PSEUDO.has(found)) {
        throw new Error(`the selector part "${text}" is outside what this reads`);
      }
      c.pseudos.push(found);
      weight += 100;
    } else if (found !== "*") {
      c.tag = found;
      weight += 1;
    }
    rest = rest.slice(found.length);
  }
  return { compound: c, weight };
}

// readSelector is null for a ::before or ::after box, a field's placeholder or a scrollbar,
// none of which is an element.
function readSelector(text: string): Selector | null {
  if (/::(before|after|placeholder|-webkit-scrollbar(-thumb)?)$/.test(text)) {
    return null;
  }
  const parts: Selector["parts"] = [];
  let weight = 0;
  let child = false;
  let later = false;
  // What's in brackets stays with its part, a ">" of :has() included.
  for (const token of text.match(/(?:\([^()]*\)|[^\s>~()])+|[>~]|[()]/g) ?? []) {
    if (token === ">") {
      child = true;
      continue;
    }
    if (token === "~") {
      later = true;
      continue;
    }
    const read = readCompound(token);
    parts.push({ compound: read.compound, child, later });
    weight += read.weight;
    child = false;
    later = false;
  }
  return { parts, weight };
}

function holds(e: El, inside: El): boolean {
  for (let p: El | null = inside; p !== null; p = p.parent) {
    if (p === e) {
      return true;
    }
  }
  return false;
}

export function isOff(e: El): boolean {
  return e.attrs.has("disabled");
}

const FIELD = new Set(["button", "input", "select", "textarea", "fieldset"]);

function fits(e: El, c: Compound, state: State | null): boolean {
  const siblings = e.parent?.children ?? [e];
  const pseudo = (p: string): boolean => {
    switch (p) {
      case ":root":
        return e.parent === null;
      case ":enabled":
        return FIELD.has(e.tag) && !isOff(e);
      case ":disabled":
        return FIELD.has(e.tag) && isOff(e);
      case ":checked":
        return e.tag === "input" && (e.checked ?? e.attrs.has("checked"));
      case ":hover":
        return state !== null && holds(e, state.on);
      case ":active":
        return state !== null && state.pressed && holds(e, state.on);
      case ":first-child":
        return siblings[0] === e;
      case ":last-child":
        return siblings[siblings.length - 1] === e;
      case ":empty":
        return e.children.length === 0 && !e.text;
      default:
        // The focus is a look of its own, and nothing here has it.
        return false;
    }
  };
  return (
    (c.tag === null || c.tag === e.tag) &&
    c.classes.every((n) => e.classes.has(n)) &&
    c.attrs.every(([n, v]) => (v === null ? e.attrs.has(n) : e.attrs.get(n) === v)) &&
    c.pseudos.every(pseudo) &&
    !c.not.some((n) => fits(e, n, state)) &&
    c.has.every((h) => (h.child ? e.children : all(e)).some((inside) => fits(inside, h.compound, state)))
  );
}

function matches(e: El, parts: Selector["parts"], state: State | null, at = parts.length - 1): boolean {
  const part = parts[at];
  if (part === undefined || !fits(e, part.compound, state)) {
    return false;
  }
  if (at === 0) {
    return true;
  }
  if (part.later) {
    const siblings = e.parent?.children ?? [];
    return siblings.slice(0, siblings.indexOf(e)).some((s) => matches(s, parts, state, at - 1));
  }
  if (part.child) {
    return e.parent !== null && matches(e.parent, parts, state, at - 1);
  }
  for (let p = e.parent; p !== null; p = p.parent) {
    if (matches(p, parts, state, at - 1)) {
      return true;
    }
  }
  return false;
}

// selects says whether a selector picks e, at rest.
export function selects(selector: string, e: El): boolean {
  const read = readSelector(selector);
  return read !== null && matches(e, read.parts, null);
}

export type Style = Map<string, string>;

export interface Sheet {
  // style is every declaration that wins on e itself, by property.
  style(e: El, state?: State | null): Style;
  // inherited is e's value for a property that children take from their
  // parents: its own, or its nearest ancestor's that has one.
  inherited(e: El, property: string, state?: State | null): string | undefined;
}

// SAME are the properties a shorthand sets with it, so a later shorthand
// takes the place of an earlier longhand.
const SAME: Record<string, RegExp> = {
  background: /^background-/,
  font: /^(font-|line-height$)/,
  border: /^border-(?!radius|collapse)/,
};

// LOW_RULES are the page's own rules for a low window, whole, by condition and
// selector. readSheet skips them, so what they set isn't seen here: a rule is
// listed once it's sure that it hides no part and changes no colour, with the
// reason. Any other rule, property or value under these conditions fails, but for
// the room and the corners readSheet leaves out in every narrow or low window.
const LOW_RULES: Record<string, Record<string, string>> = {
  "(max-height: 39.99rem) and (max-width: 56.24rem), (max-height: 34.99rem)": {
    // The conversation scrolls as one, and what gets the focus stops above the strip.
    ".main:has(.conversation) > .conversation": "overflow-y: auto; scroll-padding-bottom: 2.5rem",
    // So its parts stand at their full height, with nothing cut off.
    ".conversation-column, .conversation-foot": "max-height: none; overflow-y: visible",
    // The messages take up the empty room, and never less than they need.
    ".conversation-view": "flex: 1 0 auto; min-height: 0",
    ".conversation-column": "display: flex; flex-direction: column",
    ".conversation-flow": "flex: 1 0 auto; min-height: 0",
    // Empty room after Send, which holds no words.
    ".conversation-foot::after": 'flex: none; height: 2.5rem; content: ""',
  },
  "(max-height: 420px)": {
    // The sheet, and what's laid over it, go down to the window's own edge, which
    // takes the place of theirs. No part is hidden and no colour changes.
    ".main, .pane.over, .tasks.over": "margin-bottom: 0; border-bottom-width: 0; border-bottom-right-radius: 0; border-bottom-left-radius: 0",
  },
  "(max-height: 30rem)": {
    // Less room around the field, and one line of text in it, which scrolls.
    ".message-box": "gap: var(--s-1); padding-top: var(--s-1)",
    ".message-box textarea": "height: 2.25rem",
    // The one part that does leave the view: the field's caption, while the
    // choice of how to send shows. It still names the field.
    ".message-box:has(.send-mode) > .label": "position: absolute; width: 1px; height: 1px; overflow: hidden; clip-path: inset(50%)",
  },
};

// FORCED_RULES are the page's rules under forced colours, whole: they give the
// round choices and tick boxes back to the browser, and nothing here asks about
// that setting. The selectors are the controls' own, one by one, so a rule there
// for anything else fails. fieldlooks.test.tsx checks that the page has each one.
export const FORCED_RULES: Record<string, string> = {
  ".question-option input, .make-trust input": "appearance: auto",
  ".question-option input:checked::before, .make-trust input:checked::before": "content: none",
};

export function readSheet(css: string, file: string): Sheet {
  const rules = (readStylesheet(css, file) as CssNode[]).flatMap((node, order) => {
    if (node.type !== "rule") {
      return [];
    }
    // Nothing here asks about these, so readSheet leaves them out:
    // - what LOW_RULES and FORCED_RULES list;
    // - the room and the sheet's corners in a narrow or a low window;
    // - the shadows of what floats (the menu, the words over the header, the
    //   removal question, the card beside a row), in the dark setting, which are
    //   boxes before and after it, and no element's, but for the sheet's own
    //   shadow, which may change there and nothing else of the sheet's;
    // - motion, and a pointer that doesn't hover, since the tests ask with one
    //   that does. The rules under "(hover: none), (any-pointer: coarse)" are
    //   left out only because rail.test.tsx reads them, so neither goes without
    //   the other.
    // Any other condition, and any other property under these, could change what
    // an element looks like, so it's added here before the page uses it.
    if (node.media !== null) {
      const listed = node.media === "(forced-colors: active)" ? FORCED_RULES : LOW_RULES[node.media];
      const low = listed?.[node.selectors.join(", ")] === node.declarations.map((d) => `${d.property}: ${d.value}`).join("; ");
      const room = /^\(max-(width|height): \d+px\)$/.test(node.media) && node.declarations.every((d) => /^(padding-(left|right)|margin-bottom|border-bottom-(left|right)-radius)$/.test(d.property));
      const shadows =
        node.media === "(prefers-color-scheme: dark)" &&
        node.selectors.every((text) => /^(\.(more-menu|head-tip|remove-card|row-card)::(before|after)|\.sheet)$/.test(text)) &&
        (!node.selectors.includes(".sheet") || node.declarations.every((d) => d.property === "box-shadow")) &&
        node.declarations.every((d) => /^(box-shadow|opacity)$/.test(d.property));
      if (!low && !room && !shadows && node.media !== "(prefers-reduced-motion: reduce)" && node.media !== "(hover: none)" && node.media !== "(hover: none), (any-pointer: coarse)") {
        throw new Error(`${file}: ${node.selectors.join(", ")} { ${node.declarations.map((d) => `${d.property}: ${d.value}`).join("; ")} } under @media ${node.media} is outside what this reads`);
      }
      return [];
    }
    return node.selectors.flatMap((text) => {
      const selector = readSelector(text);
      return selector === null ? [] : [{ selector, declarations: node.declarations, order }];
    });
  });
  rules.sort((a, b) => a.selector.weight - b.selector.weight || a.order - b.order);
  const style = (e: El, state: State | null = null): Style => {
    const out: Style = new Map();
    for (const rule of rules) {
      if (!matches(e, rule.selector.parts, state)) {
        continue;
      }
      for (const d of rule.declarations) {
        for (const name of [...out.keys()]) {
          if (SAME[d.property]?.test(name) === true) {
            out.delete(name);
          }
        }
        out.set(d.property, d.value);
      }
    }
    return out;
  };
  const inherited = (e: El, property: string, state: State | null = null): string | undefined => {
    for (let p: El | null = e; p !== null; p = p.parent) {
      const value = style(p, state).get(property);
      if (value !== undefined && value !== "inherit") {
        return value;
      }
    }
    return undefined;
  };
  return { style, inherited };
}
