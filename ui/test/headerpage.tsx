// The new header with its menu and the removal's question, without the rest of
// the conversation, for moremenu.test.tsx, removequestion.test.tsx and
// conversationheader.test.tsx. The fake DOM ignores focus(), so it's followed
// here, and an element that leaves the page loses it, as in a browser.
import { strict as assert } from "node:assert";
import { act, useRef, useState, type ReactElement } from "react";
import type { Fetch } from "../src/api";
import type { Removal } from "../src/RemoveQuestion";
import { MoreMenu } from "../src/MoreMenu";
import { useRemoveQuestion } from "../src/RemoveQuestion";
import type { SessionWait } from "../src/waits";
import { elements, FakeElement, FakeEvent, installDom } from "./dom";
import { WholeHeader } from "./wholeheader";

Reflect.set(globalThis, "IS_REACT_ACT_ENVIRONMENT", true);
const dom = installDom();
export const focusCalls: unknown[][] = [];
FakeElement.prototype.focus = function (this: FakeElement, ...options: unknown[]) {
  focusCalls.push([this.textContent, ...options]);
  if (!this.hasAttribute("disabled")) {
    dom.document.activeElement = this;
  }
};
const { createRoot } = await import("react-dom/client");

export async function settle(): Promise<void> {
  await act(async () => {
    for (let i = 0; i < 20; i++) {
      await new Promise<void>((resolve) => setImmediate(resolve));
    }
  });
}

// focused is the element that has the focus, none once it has left the page.
export function focused(): FakeElement | undefined {
  const at = dom.document.activeElement as FakeElement | null;
  return at !== null && dom.document.contains(at) ? at : undefined;
}

export class View {
  // escapes counts the Escapes that the page itself would go home on: those that
  // nothing had taken by the time they came to a listener like the app's, which
  // is there before a menu or a card opens and listens on the way up.
  escapes = 0;

  constructor(
    readonly root: FakeElement,
    readonly draw: (view: ReactElement) => Promise<void>,
  ) {}

  find(test: (e: FakeElement) => boolean): FakeElement | undefined {
    return elements(this.root).find(test);
  }

  all(name: string): FakeElement[] {
    return elements(this.root).filter((e) => e.hasClass(name));
  }

  // covers are the boxes that stand where something was pressed, which are at the
  // end of the page's body and not in the view.
  covers(): FakeElement[] {
    return elements(dom.document.body).filter((e) => e.hasClass("press-cover"));
  }

  button(label: string): FakeElement {
    const found = this.find((e) => e.localName === "button" && (e.textContent === label || e.getAttribute("aria-label") === label));
    assert.ok(found, `a button ${label}`);
    return found;
  }

  has(label: string): boolean {
    return this.find((e) => e.localName === "button" && (e.textContent === label || e.getAttribute("aria-label") === label)) !== undefined;
  }

  role(role: string): FakeElement | undefined {
    return this.find((e) => e.getAttribute("role") === role);
  }

  // send gives an event to an element and returns it.
  async send(el: FakeElement, type: string, init: Record<string, unknown> = {}): Promise<FakeEvent> {
    const event = new FakeEvent(type, init);
    // FakeEvent has no place for where the focus goes, nor for composing.
    Reflect.set(event, "relatedTarget", init.relatedTarget ?? null);
    Reflect.set(event, "isComposing", init.isComposing ?? false);
    await act(async () => {
      el.dispatchEvent(event);
    });
    await settle();
    return event;
  }

  // press is a click made by a key, which counts no presses of the mouse.
  async press(label: string): Promise<void> {
    await this.send(this.button(label), "click", { detail: 0 });
  }

  // key goes to what has the focus, or to the page.
  async key(key: string, init: Record<string, unknown> = {}): Promise<FakeEvent> {
    return this.send(focused() ?? dom.document.body, "keydown", { key, ...init });
  }
}

export async function withView(view: ReactElement, body: (view: View) => Promise<void>): Promise<void> {
  const container = dom.document.createElement("div");
  dom.document.body.appendChild(container);
  dom.document.activeElement = dom.document.body;
  let shown: View | undefined;
  const goHome = (event: FakeEvent) => {
    if (Reflect.get(event, "key") === "Escape" && !event.defaultPrevented && shown !== undefined) {
      shown.escapes++;
    }
  };
  dom.document.addEventListener("keydown", goHome);
  const root = createRoot(container as unknown as Element);
  const draw = async (next: ReactElement) => {
    await act(async () => {
      root.render(next);
    });
    await settle();
  };
  await draw(view);
  try {
    shown = new View(container, draw);
    await body(shown);
  } finally {
    await act(async () => {
      root.unmount();
    });
    container.remove();
    dom.document.removeEventListener("keydown", goHome);
  }
}

// Whole is the header as a conversation has it: the menu opens the question,
// the question's notice stands under the header, all of a long reason in the
// column that scrolls, and what's under the question is inert while it's open.
export function Whole({ removal, wait, hasTools = true }: { removal?: Removal | undefined; wait?: SessionWait | undefined; hasTools?: boolean }) {
  const dots = useRef<HTMLButtonElement | null>(null);
  const [toolsShown, setToolsShown] = useState(true);
  const { ask, removing, open, question, notice, reason } = useRemoveQuestion(removal, dots);
  return (
    <div className="column main sheet">
      <div className="under" inert={open}>
        <WholeHeader
          name="fix-report"
          mark="your_turn"
          wait={wait}
          notice={notice}
          menu={<MoreMenu button={dots} hasTools={hasTools} toolsShown={toolsShown} onTools={() => setToolsShown(!toolsShown)} onRemove={ask} removing={removing} />}
        />
        <div className="conversation-column" tabIndex={0}>
          {reason.whole}
        </div>
        <textarea />
      </div>
      {question}
    </div>
  );
}

export function json(doc: unknown, status = 200): Response {
  return new Response(JSON.stringify(doc), { status });
}

// Asked is a fake bunki-core that notes each removal and answers it when told.
export class Asked {
  requests: { path: string; body: unknown }[] = [];
  events: string[] = [];
  answer: (r: Response | Error) => Promise<void> = async () => {};
  private readonly fetch: Fetch = (path, init) =>
    new Promise((resolve, reject) => {
      this.requests.push({ path, body: init?.body });
      this.answer = async (r) => {
        await act(async () => (r instanceof Error ? reject(r) : resolve(r)));
        await settle();
      };
    });

  // removal is what App hands the conversation; by names whose props they are.
  removal(by = ""): Removal {
    return {
      taskId: "a/b",
      railName: "fix-report-0",
      fetchFn: this.fetch,
      onRemoved: () => this.events.push(`removed${by}`),
      onReadList: () => this.events.push(`read${by}`),
      onRefused: () => this.events.push(`credential${by}`),
    };
  }
}
