// A small stand-in for the browser's DOM, enough for react-dom/client to
// render the page under node: elements with attributes and a scroll offset,
// text nodes, child insertion and removal, and event dispatch through capture
// and bubble listeners. The page's toolchain carries no DOM package, and the
// refresh tests need real DOM nodes to show that a refresh keeps the rows and
// the reading position.
//
// installDom() has to run before react-dom/client is first imported: React
// decides at load time whether it runs in a browser.

const XHTML = "http://www.w3.org/1999/xhtml";
const ELEMENT_NODE = 1;
const TEXT_NODE = 3;
const DOCUMENT_NODE = 9;

type EventFn = (event: FakeEvent) => void;

interface Listener {
  type: string;
  fn: EventFn;
  capture: boolean;
}

function isCapture(options: boolean | { capture?: boolean } | undefined): boolean {
  return typeof options === "boolean" ? options : options?.capture === true;
}

// FakeEvent carries the fields React's synthetic mouse event reads. button 0
// is the primary button: React ignores a click made with any other.
export class FakeEvent {
  target: FakeNode | null = null;
  currentTarget: FakeNode | null = null;
  // blur and focus reach the element alone, and those above it only on the way down.
  readonly bubbles: boolean;
  readonly cancelable = true;
  readonly button = 0;
  // timeStamp is when the input happened, on performance.now()'s clock. An
  // event that isn't given one comes long after the page settled, as a
  // person's does.
  readonly timeStamp: number;
  // Where the pointer was, from the window's top left corner.
  readonly clientX: number;
  readonly clientY: number;
  // detail counts a pointer's clicks in a row; a click made by a key has 0.
  readonly detail: number;
  // The pointer that made it, 1 unless given, and the buttons held on it when
  // given. A click that a key made has -1, as in a browser, and any other has
  // none unless given, as in an older one.
  readonly pointerId: number | undefined;
  readonly buttons: number | undefined;
  defaultPrevented = false;
  stopped = false;
  // key is the key of a keyboard event, as KeyboardEvent.key names it.
  readonly key: string | undefined;
  // code is the key's place on the keyboard, whatever it types.
  readonly code: string | undefined;
  // The modifier keys held with it.
  readonly ctrlKey: boolean;
  readonly metaKey: boolean;
  readonly altKey: boolean;
  readonly shiftKey: boolean;
  readonly repeat: boolean;
  // isComposing says an input method is putting a text together, and keyCode is
  // 229 for a key one took.
  readonly isComposing: boolean;
  readonly keyCode: number;

  constructor(
    readonly type: string,
    init: {
      key?: string;
      code?: string;
      ctrlKey?: boolean;
      metaKey?: boolean;
      altKey?: boolean;
      shiftKey?: boolean;
      repeat?: boolean;
      isComposing?: boolean;
      keyCode?: number;
      pointerId?: number;
      buttons?: number;
      timeStamp?: number;
      clientX?: number;
      clientY?: number;
      detail?: number;
    } = {},
  ) {
    this.bubbles = type !== "blur" && type !== "focus";
    this.timeStamp = init.timeStamp ?? Number.MAX_SAFE_INTEGER;
    this.clientX = init.clientX ?? 0;
    this.clientY = init.clientY ?? 0;
    this.detail = init.detail ?? 1;
    this.pointerId = init.pointerId ?? (type !== "click" ? 1 : init.key === undefined ? undefined : -1);
    this.buttons = init.buttons;
    this.key = init.key;
    this.code = init.code;
    this.ctrlKey = init.ctrlKey ?? false;
    this.metaKey = init.metaKey ?? false;
    this.altKey = init.altKey ?? false;
    this.shiftKey = init.shiftKey ?? false;
    this.repeat = init.repeat ?? false;
    this.isComposing = init.isComposing ?? false;
    this.keyCode = init.keyCode ?? 0;
  }

  preventDefault(): void {
    this.defaultPrevented = true;
  }

  stopPropagation(): void {
    this.stopped = true;
  }
}

// FakeMutationObserver calls back once in a microtask after the tree changed,
// as a browser does once the script that changed it has run. It watches every
// node whatever it's asked to observe, and gives no records.
class FakeMutationObserver {
  static readonly watching = new Set<FakeMutationObserver>();
  private queued = false;

  constructor(private readonly callback: () => void) {}

  observe(): void {
    FakeMutationObserver.watching.add(this);
  }

  disconnect(): void {
    FakeMutationObserver.watching.delete(this);
  }

  changed(): void {
    if (this.queued) {
      return;
    }
    this.queued = true;
    queueMicrotask(() => {
      this.queued = false;
      if (FakeMutationObserver.watching.has(this)) {
        this.callback();
      }
    });
  }
}

// changed tells every observer the tree changed.
function changed(): void {
  for (const o of FakeMutationObserver.watching) {
    o.changed();
  }
}

// loseFocus moves the focus to the body when node, about to leave its parent, has
// it or holds what has it. As in Chrome, the element hears blur and focusout once
// each, while it's still in its place and the body already has the focus. A test
// may keep its page outside the document, so that isn't looked at.
function loseFocus(node: FakeNode): void {
  const doc = node.ownerDocument;
  const had = doc?.activeElement;
  if (!doc || !had || had === doc.body || !node.contains(had)) {
    return;
  }
  doc.activeElement = doc.body;
  had.dispatchEvent(new FakeEvent("blur"));
  had.dispatchEvent(new FakeEvent("focusout"));
}

export class FakeNode {
  parentNode: FakeNode | null = null;
  childNodes: FakeNode[] = [];
  private listeners: Listener[] = [];

  constructor(
    readonly nodeType: number,
    readonly nodeName: string,
    public ownerDocument: FakeDocument | null,
  ) {}

  // querySelectorAll knows one shape of selector, a tag name followed by
  // [attribute="value"] tests, which is what React asks for when a radio
  // button is clicked and it looks up the others in its group. Anything else
  // throws, so a test doesn't pass on a selector this doesn't read.
  querySelectorAll(selector: string): FakeElement[] {
    const m = /^([a-z]+)((?:\[[a-z-]+="[^"\\]*"\])*)$/.exec(selector);
    if (m === null) {
      throw new Error(`the fake DOM can't read the selector ${selector}`);
    }
    const tag = m[1];
    const tests = [...(m[2] ?? "").matchAll(/\[([a-z-]+)="([^"]*)"\]/g)].map((t) => [t[1] ?? "", t[2] ?? ""] as const);
    return elements(this).filter(
      (e) => (e as FakeNode) !== this && e.localName === tag && tests.every(([name, value]) => e.getAttribute(name) === value),
    );
  }

  get firstChild(): FakeNode | null {
    return this.childNodes[0] ?? null;
  }

  get lastChild(): FakeNode | null {
    return this.childNodes[this.childNodes.length - 1] ?? null;
  }

  get nextSibling(): FakeNode | null {
    const siblings = this.parentNode?.childNodes;
    if (siblings === undefined) {
      return null;
    }
    return siblings[siblings.indexOf(this) + 1] ?? null;
  }

  get textContent(): string {
    return this.childNodes.map((c) => c.textContent).join("");
  }

  set textContent(text: string) {
    for (const c of this.childNodes) {
      loseFocus(c);
    }
    for (const c of this.childNodes) {
      c.parentNode = null;
    }
    this.childNodes = [];
    changed();
    const value = String(text);
    if (value !== "") {
      this.appendChild(new FakeText(value, this.ownerDocument));
    }
  }

  appendChild<T extends FakeNode>(child: T): T {
    return this.insertBefore(child, null);
  }

  insertBefore<T extends FakeNode>(child: T, before: FakeNode | null): T {
    child.parentNode?.removeChild(child);
    if (before === null) {
      this.childNodes.push(child);
    } else {
      const at = this.childNodes.indexOf(before);
      if (at < 0) {
        throw new Error("insertBefore: the reference node isn't a child of this node");
      }
      this.childNodes.splice(at, 0, child);
    }
    child.parentNode = this;
    changed();
    return child;
  }

  removeChild<T extends FakeNode>(child: T): T {
    if (child.parentNode === this) {
      loseFocus(child);
    }
    const at = this.childNodes.indexOf(child);
    if (at < 0) {
      throw new Error("removeChild: the node isn't a child of this node");
    }
    this.childNodes.splice(at, 1);
    child.parentNode = null;
    changed();
    return child;
  }

  remove(): void {
    this.parentNode?.removeChild(this);
  }

  contains(other: FakeNode | null): boolean {
    for (let n = other; n !== null; n = n.parentNode) {
      if (n === this) {
        return true;
      }
    }
    return false;
  }

  addEventListener(type: string, fn: EventFn, options?: boolean | { capture?: boolean }): void {
    this.listeners.push({ type, fn, capture: isCapture(options) });
  }

  removeEventListener(type: string, fn: EventFn, options?: boolean | { capture?: boolean }): void {
    const capture = isCapture(options);
    this.listeners = this.listeners.filter((l) => !(l.type === type && l.fn === fn && l.capture === capture));
  }

  // dispatchEvent runs the capture listeners from the top of the tree down to
  // this node, then the bubble listeners back up, as a browser does. React
  // listens on its root container, so a click on a button reaches it there.
  dispatchEvent(event: FakeEvent): boolean {
    event.target = this;
    const path: FakeNode[] = [];
    for (let n: FakeNode | null = this; n !== null; n = n.parentNode) {
      path.push(n);
    }
    for (const node of [...path].reverse()) {
      if (!event.stopped) {
        node.fire(event, true);
      }
    }
    for (const node of event.bubbles ? path : [this]) {
      if (!event.stopped) {
        node.fire(event, false);
      }
    }
    event.currentTarget = null;
    return !event.defaultPrevented;
  }

  private fire(event: FakeEvent, capture: boolean): void {
    event.currentTarget = this;
    for (const l of [...this.listeners]) {
      if (l.type === event.type && l.capture === capture) {
        l.fn.call(this, event);
      }
    }
  }
}

export class FakeText extends FakeNode {
  private value: string;

  constructor(text: string, ownerDocument: FakeDocument | null) {
    super(TEXT_NODE, "#text", ownerDocument);
    this.value = text;
  }

  get nodeValue(): string {
    return this.value;
  }

  set nodeValue(text: string) {
    this.value = text;
    changed();
  }

  override get textContent(): string {
    return this.nodeValue;
  }

  override set textContent(text: string) {
    this.nodeValue = String(text);
  }
}

export class FakeElement extends FakeNode {
  readonly tagName: string;
  readonly localName: string;
  readonly namespaceURI: string;
  readonly style: Record<string, string> = {};
  // A browser clamps scrollTop to the content's height; nothing here lays
  // content out, so it keeps whatever was last set. The tests read it to see
  // whether the page or React set it.
  scrollTop = 0;
  scrollLeft = 0;
  private readonly attributes = new Map<string, string>();

  constructor(tag: string, ownerDocument: FakeDocument, namespaceURI: string = XHTML) {
    super(ELEMENT_NODE, tag.toUpperCase(), ownerDocument);
    this.tagName = tag.toUpperCase();
    this.localName = tag.toLowerCase();
    this.namespaceURI = namespaceURI;
  }

  get firstElementChild(): FakeElement | null {
    return this.childNodes.find((c) => c instanceof FakeElement) ?? null;
  }

  setAttribute(name: string, value: string): void {
    this.attributes.set(name.toLowerCase(), String(value));
    changed();
  }

  getAttribute(name: string): string | null {
    return this.attributes.get(name.toLowerCase()) ?? null;
  }

  getAttributeNames(): string[] {
    return [...this.attributes.keys()];
  }

  hasAttribute(name: string): boolean {
    return this.attributes.has(name.toLowerCase());
  }

  removeAttribute(name: string): void {
    this.attributes.delete(name.toLowerCase());
    changed();
  }

  get className(): string {
    return this.getAttribute("class") ?? "";
  }

  set className(value: string) {
    this.setAttribute("class", value);
  }

  hasClass(name: string): boolean {
    // The layouts ask this many thousand times, mostly of an element without it.
    const all = this.className;
    return all.includes(name) && all.split(/\s+/).includes(name);
  }

  // closest finds the nearest element, this one included, with the one class the
  // selector names, which is all the page asks for.
  closest(selector: string): FakeElement | null {
    let e: FakeNode | null = this;
    while (e !== null && !(e instanceof FakeElement && e.hasClass(selector.slice(1)))) {
      e = e.parentNode;
    }
    return e;
  }

  focus(): void {}

  blur(): void {}

  // The caret or the selection in a text field. Only setSelectionRange moves it here.
  selectionStart = 0;
  selectionEnd = 0;
  selectionDirection: "forward" | "backward" | "none" = "none";

  setSelectionRange(start: number, end: number, direction: "forward" | "backward" | "none" = "none"): void {
    this.selectionStart = start;
    this.selectionEnd = end;
    this.selectionDirection = direction;
  }

  // click is a script's click, which counts no presses.
  click(): void {
    this.dispatchEvent(new FakeEvent("click", { detail: 0 }));
  }

  // options is a <select>'s option elements, which React walks to mark the
  // chosen one.
  get options(): FakeOption[] {
    return elements(this).filter((e): e is FakeOption => e instanceof FakeOption);
  }
}

// FakeOption is an <option>: its value is its value attribute, or its text.
// Choosing one unchooses the others in its <select>, as in a browser.
export class FakeOption extends FakeElement {
  private chosen = false;
  defaultSelected = false;
  disabled = false;

  get selected(): boolean {
    return this.chosen;
  }

  set selected(v: boolean) {
    if (v) {
      let select: FakeNode | null = this.parentNode;
      while (select !== null && !(select instanceof FakeElement && select.localName === "select")) {
        select = select.parentNode;
      }
      for (const o of select instanceof FakeElement ? select.options : []) {
        o.chosen = false;
      }
    }
    this.chosen = v;
  }

  get value(): string {
    return this.getAttribute("value") ?? this.textContent;
  }

  set value(v: string) {
    this.setAttribute("value", v);
  }
}

// selectedValue is the value of a <select>'s chosen option, as a browser's
// select.value reads it.
export function selectedValue(select: FakeElement): string | undefined {
  return select.options.find((o) => o.selected)?.value;
}

// FakeIFrame exists only so React's `instanceof HTMLIFrameElement` check,
// made on every commit while it looks for the focused element, has a class.
class FakeIFrame {}

export class FakeWindow {
  readonly HTMLIFrameElement = FakeIFrame;
  readonly event = undefined;
  readonly location = { protocol: "http:", href: "http://127.0.0.1/" };

  constructor(readonly document: FakeDocument) {}

  get self(): FakeWindow {
    return this;
  }

  get top(): FakeWindow {
    return this;
  }

  addEventListener(): void {}

  removeEventListener(): void {}
}

export class FakeDocument extends FakeNode {
  readonly documentElement: FakeElement;
  readonly head: FakeElement;
  readonly body: FakeElement;
  activeElement: FakeElement;
  defaultView: FakeWindow | null = null;

  constructor() {
    super(DOCUMENT_NODE, "#document", null);
    this.documentElement = new FakeElement("html", this);
    this.head = new FakeElement("head", this);
    this.body = new FakeElement("body", this);
    this.documentElement.appendChild(this.head);
    this.documentElement.appendChild(this.body);
    this.appendChild(this.documentElement);
    this.activeElement = this.body;
  }

  createElement(tag: string): FakeElement {
    return tag.toLowerCase() === "option" ? new FakeOption(tag, this) : new FakeElement(tag, this);
  }

  createElementNS(namespaceURI: string, tag: string): FakeElement {
    return new FakeElement(tag, this, namespaceURI);
  }

  createTextNode(text: string): FakeText {
    return new FakeText(String(text), this);
  }
}

// installDom puts a fresh document and window on the global object.
export function installDom(): { document: FakeDocument; window: FakeWindow } {
  const document = new FakeDocument();
  const window = new FakeWindow(document);
  document.defaultView = window;
  Object.assign(globalThis, { window, document, HTMLIFrameElement: FakeIFrame, MutationObserver: FakeMutationObserver });
  return { document, window };
}

// elements lists every element under root, root included, in document order.
export function elements(root: FakeNode): FakeElement[] {
  const found: FakeElement[] = [];
  const walk = (node: FakeNode) => {
    if (node instanceof FakeElement) {
      found.push(node);
    }
    for (const c of node.childNodes) {
      walk(c);
    }
  };
  walk(root);
  return found;
}
