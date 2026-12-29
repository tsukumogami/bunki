// The conversation header's Remove session button: it opens an in-page
// confirmation, and confirming posts {} to the removal route once. Each answer
// is covered: removed goes home and reads the list, refused shows the core's
// sentence and niwa's detail and leaves the session as it was, and
// unreadable, a network failure or an answer the page can't read says bunki
// can't tell and reads the list. Only a refused credential takes the
// credential path; any other 403 is an answer bunki can't tell from.
// Cancel and Esc send nothing, the button is disabled while removing, and it
// isn't there while the connection is lost. The page is rendered into the
// fake DOM (see dom.ts) against a fake core.
import { strict as assert } from "node:assert";
import { readFileSync } from "node:fs";
import { test } from "node:test";
import { act } from "react";
import { readStylesheet, type CssNode } from "../scripts/css.mjs";
import { removeSession, type Fetch } from "../src/api";
import { App, POLL_MS } from "../src/App";
import { withNeeds } from "./needsfake";
import { REMOVE_CANCEL, REMOVE_SESSION, REMOVE_UNKNOWN, REMOVING, removeConfirm } from "../src/Conversation";
import type { TaskEntry } from "../src/types";
import { elements, FakeElement, FakeEvent, installDom } from "./dom";

Reflect.set(globalThis, "IS_REACT_ACT_ENVIRONMENT", true);
const dom = installDom();
// Imported only now: react-dom decides at load time whether there's a DOM.
const { createRoot } = await import("react-dom/client");

function json(doc: unknown, status = 200): Response {
  return new Response(JSON.stringify(doc), { status, headers: { "Content-Type": "application/json" } });
}

const REFUSAL = {
  result: "refused",
  reason: "unpushed-work",
  sentence: "niwa didn't remove the session: its instance holds work that isn't pushed.",
  detail: "repo bunki: 2 commits not pushed",
  declined: [],
};

// Core is a fake bunki-core listing one session. remove answers each removal;
// listed says whether the session is still listed; listFails makes list reads
// fail. It counts list reads and records each removal's request.
class Core {
  listed = true;
  listFails = false;
  listReads = 0;
  removals: { path: string; init: RequestInit | undefined }[] = [];
  remove: () => Promise<Response> = async () => json({ result: "removed", declined: [] });

  constructor(
    readonly t: TaskEntry,
    readonly others: TaskEntry[] = [],
  ) {}

  fetch: Fetch = async (input, init) => {
    if (input === "/api/tasks") {
      this.listReads++;
      if (this.listFails) {
        throw new Error("connection lost");
      }
      return json({ schema: "bunki.task-list/v1", mode: "listing", problems: [], tasks: this.listed ? [this.t, ...this.others] : this.others });
    }
    if (input === "/api/workspaces") {
      return json({ schema: "bunki.workspaces/v1", state: "none", sentence: "No workspaces.", workspaces: [] });
    }
    if (input === "/api/run-as") {
      return json({ schema: "bunki.run-as/v1", options: [] });
    }
    if (input === `/api/tasks/${this.t.id}/remove`) {
      this.removals.push({ path: input, init });
      return this.remove();
    }
    const m = /^\/api\/tasks\/([^/]+)\/conversation(?:\?questions=1)?$/.exec(input);
    const id = m === null || m[1] === undefined ? undefined : decodeURIComponent(m[1]);
    if (id !== undefined && ((id === this.t.id && this.listed) || this.others.some((o) => o.id === id))) {
      return json({ schema: "bunki.conversation/v1", task: { id, name: id }, status: "ok", items: [] });
    }
    return new Response("not found", { status: 404 });
  };
}

function task(extra: Partial<TaskEntry> = {}): TaskEntry {
  return { id: "t-1", name: "fix-report", created: "2026-11-30T10:00:00Z", agent: "claude", workspace_root: "/ws", mark: "your_turn", ...extra };
}

async function settle(): Promise<void> {
  await act(async () => {
    for (let i = 0; i < 20; i++) {
      await new Promise<void>((resolve) => setImmediate(resolve));
    }
  });
}

async function dispatch(el: FakeElement, event: FakeEvent): Promise<void> {
  await act(async () => {
    el.dispatchEvent(event);
  });
  await settle();
}

async function click(el: FakeElement | undefined): Promise<void> {
  assert.ok(el, "the control is there");
  await dispatch(el, new FakeEvent("click"));
}

function headerButton(container: FakeElement): FakeElement | undefined {
  return elements(container).find((e) => e.localName === "button" && e.hasClass("remove-session"));
}

function dialog(container: FakeElement): FakeElement | undefined {
  return elements(container).find((e) => e.getAttribute("role") === "alertdialog");
}

function dialogButton(container: FakeElement, label: string): FakeElement | undefined {
  const d = dialog(container);
  return d === undefined ? undefined : elements(d).find((e) => e.localName === "button" && e.textContent === label);
}

function conversationShown(container: FakeElement): boolean {
  return elements(container).some((e) => e.localName === "section" && e.getAttribute("aria-label") === "Conversation");
}

// opened renders the page against core, selects its session and runs run.
async function opened(core: Core, run: (container: FakeElement) => Promise<void>, onRefused?: () => void): Promise<void> {
  const container = dom.document.createElement("div");
  dom.document.body.appendChild(container);
  const root = createRoot(container as unknown as Element);
  await act(async () => {
    root.render(<App fetchFn={withNeeds(core.fetch)} onRefused={onRefused ?? (() => {})} />);
  });
  await settle();
  try {
    const row = elements(container).find((e) => e.localName === "button" && e.hasClass("task"));
    assert.ok(row, container.textContent);
    await click(row);
    await run(container);
  } finally {
    await act(async () => {
      root.unmount();
    });
    container.remove();
  }
}

// confirmRemoval presses the header's button and the dialog's Remove session.
async function confirmRemoval(container: FakeElement): Promise<void> {
  await click(headerButton(container));
  await click(dialogButton(container, REMOVE_SESSION));
}

test("removeSession posts {} and reads each answer", async () => {
  const calls: { input: string; init: RequestInit | undefined }[] = [];
  const answering =
    (resp: () => Response | Promise<Response>): Fetch =>
    async (input, init) => {
      calls.push({ input, init });
      return resp();
    };
  assert.deepEqual(await removeSession(answering(() => json({ result: "removed", declined: [] })), "a/b"), { result: "removed" });
  assert.equal(calls[0]?.input, "/api/tasks/a%2Fb/remove");
  assert.equal(calls[0]?.init?.method, "POST");
  assert.equal(calls[0]?.init?.body, "{}");
  assert.deepEqual(await removeSession(answering(() => json(REFUSAL)), "t"), {
    result: "refused",
    reason: REFUSAL.reason,
    sentence: REFUSAL.sentence,
    detail: REFUSAL.detail,
  });
  assert.deepEqual(await removeSession(answering(() => json({ result: "unreadable", sentence: "x" })), "t"), { result: "unreadable" });
  assert.deepEqual(await removeSession(answering(() => json({ result: "something" })), "t"), { result: "unreadable" });
  assert.deepEqual(await removeSession(answering(() => new Response("not json", { status: 200 })), "t"), { result: "unreadable" });
  assert.deepEqual(await removeSession(answering(() => json({ reason: "bad-request" }, 400)), "t"), { result: "unreadable" });
  assert.deepEqual(await removeSession(answering(() => json({}, 404)), "t"), { result: "unreadable" });
  assert.deepEqual(await removeSession(answering(() => json({}, 500)), "t"), { result: "unreadable" });
  assert.deepEqual(await removeSession(answering(() => json({ reason: "credential-refused" }, 403)), "t"), { result: "credential" });
  assert.deepEqual(await removeSession(answering(() => json({}, 401)), "t"), { result: "unreadable" });
  for (const reason of ["host-refused", "origin-refused", "link-used", ""]) {
    assert.deepEqual(await removeSession(answering(() => json({ reason }, 403)), "t"), { result: "unreadable" }, reason);
  }
  assert.deepEqual(await removeSession(answering(() => new Response("no", { status: 403 })), "t"), { result: "unreadable" });
  assert.deepEqual(
    await removeSession(async () => {
      throw new Error("network");
    }, "t"),
    { result: "unreadable" },
  );
});

for (const mark of ["your_turn", "gone"] as const) {
  test(`a listed ${mark} session's header offers Remove session, and the confirmation names it`, async () => {
    const core = new Core(task({ mark }));
    await opened(core, async (container) => {
      const button = headerButton(container);
      assert.ok(button, container.textContent);
      assert.equal(button.textContent, REMOVE_SESSION);
      assert.equal(button.parentNode && (button.parentNode as FakeElement).localName, "header");
      assert.equal(dialog(container), undefined, "no dialog before the press");
      await click(button);
      const d = dialog(container);
      assert.ok(d, container.textContent);
      assert.ok(d.textContent.includes(removeConfirm("fix-report")), d.textContent);
      assert.ok(dialogButton(container, REMOVE_SESSION));
      assert.ok(dialogButton(container, REMOVE_CANCEL));
      assert.equal(core.removals.length, 0, "opening the confirmation sends nothing");
    });
  });
}

test("Cancel closes the confirmation and sends nothing", async () => {
  const core = new Core(task());
  await opened(core, async (container) => {
    await click(headerButton(container));
    await click(dialogButton(container, REMOVE_CANCEL));
    assert.equal(dialog(container), undefined);
    assert.equal(core.removals.length, 0);
    assert.ok(conversationShown(container), "the conversation stays");
  });
});

test("Esc closes the confirmation, sends nothing and stays on the session", async () => {
  const core = new Core(task());
  await opened(core, async (container) => {
    await click(headerButton(container));
    const cancel = dialogButton(container, REMOVE_CANCEL);
    assert.ok(cancel);
    await dispatch(cancel, new FakeEvent("keydown", { key: "Escape" }));
    assert.equal(dialog(container), undefined);
    assert.equal(core.removals.length, 0);
    assert.ok(conversationShown(container), "Esc closed the dialog, not the session");
  });
});

// recordFocus runs run with every focus() the page asks for noted, and gives
// run a way to read the last one. The fake DOM's own focus does nothing.
async function recordFocus(run: (focused: () => FakeElement | undefined) => Promise<void>): Promise<void> {
  const own = FakeElement.prototype.focus;
  let last: FakeElement | undefined;
  FakeElement.prototype.focus = function (this: FakeElement) {
    last = this;
  };
  try {
    await run(() => last);
  } finally {
    FakeElement.prototype.focus = own;
  }
}

type StyleRule = Extract<CssNode, { type: "rule" }>;
const RULES = readStylesheet(readFileSync("src/styles.css", "utf8"), "src/styles.css").filter((n): n is StyleRule => n.type === "rule");

// declared is what the stylesheet's last rule with exactly this selector,
// outside any media condition, gives property.
function declared(selector: string, property: string): string | undefined {
  return RULES.filter((r) => r.media === null && r.selectors.includes(selector))
    .flatMap((r) => r.declarations)
    .filter((d) => d.property === property)
    .at(-1)?.value;
}

test("the prompt's Remove session button is filled and Cancel is not, so they differ without the colour", async () => {
  await opened(new Core(task()), async (container) => {
    await click(headerButton(container));
    assert.ok(dialogButton(container, REMOVE_SESSION)?.hasClass("remove-danger"));
    assert.equal(dialogButton(container, REMOVE_CANCEL)?.className, "", "Cancel stays the plain button");
  });
  assert.equal(declared(".remove-danger", "color"), "var(--surface)");
  assert.equal(declared(".remove-danger", "border-color"), "var(--danger)");
  assert.equal(declared(".remove-danger", "background"), "var(--danger)");
  assert.equal(declared("button", "background"), "var(--surface)", "the plain button has the surface's own colour");
  const pairs = JSON.parse(readFileSync("contrast.json", "utf8")).pairs as { fg: string; bg: string; kind: string }[];
  for (const pair of [
    { fg: "--danger", bg: "--surface", kind: "mark" },
    { fg: "--surface", bg: "--danger", kind: "text" },
  ]) {
    assert.ok(
      pairs.some((p) => p.fg === pair.fg && p.bg === pair.bg && p.kind === pair.kind),
      `the contrast check holds ${pair.fg} on ${pair.bg}`,
    );
  }
  assert.equal(declared(".remove-danger", "font-weight"), "700");
  assert.equal(declared("button", "font-weight"), undefined, "the plain button isn't bold");
});

// A browser draws :focus-visible's ring on focus a script moved only when the
// keyboard was used last, so the prompt's rule is on :focus, which holds
// however the prompt was opened.
test("Cancel shows that it has the focus when the prompt opens: it takes it, and its ring is on any focus", async () => {
  await recordFocus(async (focused) => {
    await opened(new Core(task()), async (container) => {
      await click(headerButton(container));
      assert.ok(focused() !== undefined && focused() === dialogButton(container, REMOVE_CANCEL), "Cancel takes the focus");
    });
  });
  assert.equal(declared(".remove-confirm button:focus", "outline"), declared(":focus-visible", "outline"));
  assert.equal(declared(".remove-confirm button:focus", "outline-offset"), declared(":focus-visible", "outline-offset"));
});

test("opening and cancelling scroll only as far as showing the focused button needs, not as far as a browser's focus would", async () => {
  const own = FakeElement.prototype.focus;
  const calls: unknown[] = [];
  FakeElement.prototype.focus = function (this: FakeElement, ...options: unknown[]) {
    calls.push(["focus", this.textContent, ...options]);
  };
  Reflect.set(FakeElement.prototype, "scrollIntoView", function (this: FakeElement, options: unknown) {
    calls.push(["scrollIntoView", this.textContent, options]);
  });
  try {
    await opened(new Core(task()), async (container) => {
      calls.length = 0;
      await click(headerButton(container));
      assert.deepEqual(calls, [
        ["focus", REMOVE_CANCEL, { preventScroll: true }],
        ["scrollIntoView", REMOVE_CANCEL, { block: "nearest", inline: "nearest" }],
      ]);
      calls.length = 0;
      await click(dialogButton(container, REMOVE_CANCEL));
      assert.deepEqual(calls, [
        ["focus", REMOVE_SESSION, { preventScroll: true }],
        ["scrollIntoView", REMOVE_SESSION, { block: "nearest", inline: "nearest" }],
      ]);
    });
  } finally {
    FakeElement.prototype.focus = own;
    Reflect.deleteProperty(FakeElement.prototype, "scrollIntoView");
  }
});

test("Enter and Escape on the opened prompt both cancel, and give the focus back to the header's button", async () => {
  for (const key of ["Enter", "Escape"]) {
    const core = new Core(task());
    await recordFocus(async (focused) => {
      await opened(core, async (container) => {
        await click(headerButton(container));
        const at = focused();
        assert.ok(at, key);
        const event = new FakeEvent("keydown", { key });
        await dispatch(at, event);
        if (key === "Enter") {
          // A browser clicks the focused button on Enter unless the page took the key.
          assert.equal(event.defaultPrevented, false, "the page leaves Enter to the focused button");
          await click(at);
        }
        assert.equal(dialog(container), undefined, `${key} closes the prompt`);
        assert.equal(core.removals.length, 0, `${key} removes nothing`);
        assert.ok(focused() === headerButton(container), `${key} gives the focus back`);
      });
    });
  }
});

test("Tab and Shift+Tab go between the prompt's two buttons, never to what it's drawn over", async () => {
  await recordFocus(async (focused) => {
    await opened(new Core(task()), async (container) => {
      await click(headerButton(container));
      for (const shiftKey of [false, true]) {
        for (const label of [REMOVE_SESSION, REMOVE_CANCEL]) {
          const at = focused();
          assert.ok(at);
          const event = new FakeEvent("keydown", { key: "Tab", shiftKey });
          await dispatch(at, event);
          assert.equal(event.defaultPrevented, true);
          assert.ok(focused() === dialogButton(container, label), `${label} is next`);
        }
      }
    });
  });
});

test("text typed in the message box is still there after the prompt opens over it and is cancelled", async () => {
  await opened(new Core(task()), async (container) => {
    const box = () => elements(container).find((e) => e.localName === "textarea");
    const before = box();
    assert.ok(before !== undefined);
    Reflect.set(before, "value", "half a thought");
    await dispatch(before, new FakeEvent("input"));
    await click(headerButton(container));
    assert.equal(dialog(container)?.getAttribute("aria-modal"), "true", "what's under the prompt is out of reach");
    assert.equal(Reflect.get(box() ?? {}, "value"), "half a thought", "with the prompt open");
    await click(dialogButton(container, REMOVE_CANCEL));
    assert.equal(dialog(container), undefined);
    assert.ok(box() === before, "the same box");
    assert.equal(Reflect.get(before, "value"), "half a thought", "once it's cancelled");
  });
});

test("opening the prompt moves nothing under it: it's drawn over the conversation from a place with no height", async () => {
  await opened(new Core(task()), async (container) => {
    await click(headerButton(container));
    const place = dialog(container)?.parentNode;
    assert.ok(place instanceof FakeElement && place.hasClass("remove-place"));
    assert.equal(elements(place).filter((e) => e.parentNode === place).length, 1, "the place holds the prompt alone");
  });
  assert.equal(declared(".remove-confirm", "position"), "absolute");
  assert.equal(declared(".remove-confirm p", "overflow-wrap"), "anywhere", "a long name stays inside the prompt");
  assert.equal(declared(".remove-confirm", "background"), "var(--surface)", "nothing under it shows through");
  const place = RULES.filter((r) => r.selectors.includes(".remove-place")).flatMap((r) => r.declarations);
  assert.deepEqual(
    place.map((d) => `${d.property}: ${d.value}`),
    ["position: relative", "margin: 0 var(--s-4)"],
    "the sheet has no edge of its own while a conversation shows",
  );
});

test("while removing the dialog says so, the button is disabled and one confirm sends one request", async () => {
  const core = new Core(task());
  let answer: (r: Response) => void = () => {};
  core.remove = () => new Promise<Response>((resolve) => (answer = resolve));
  await opened(core, async (container) => {
    await click(headerButton(container));
    const confirm = dialogButton(container, REMOVE_SESSION);
    assert.ok(confirm);
    await act(async () => {
      confirm.dispatchEvent(new FakeEvent("click"));
      confirm.dispatchEvent(new FakeEvent("click"));
    });
    await settle();
    assert.equal(core.removals.length, 1, "exactly one request");
    assert.equal(core.removals[0]?.init?.body, "{}");
    const d = dialog(container);
    assert.ok(d);
    assert.equal(d.textContent, REMOVING);
    assert.ok(headerButton(container)?.hasAttribute("disabled"), "the header's button is disabled");
    await click(headerButton(container));
    assert.equal(core.removals.length, 1, "still one request");
    await act(async () => {
      answer(json(REFUSAL));
    });
    await settle();
    assert.ok(!headerButton(container)?.hasAttribute("disabled"));
  });
});

test("removed goes home and reads the session list at once", async () => {
  const core = new Core(task());
  core.remove = async () => {
    core.listed = false;
    return json({ result: "removed", declined: [] });
  };
  await opened(core, async (container) => {
    const before = core.listReads;
    await confirmRemoval(container);
    assert.equal(core.removals.length, 1);
    assert.ok(!conversationShown(container), "the window went home");
    assert.ok(core.listReads > before, "the list was read");
    assert.ok(!elements(container).some((e) => e.localName === "button" && e.hasClass("task")), "the session's row is gone");
  });
});

test("a removal that answers after another session was picked reads the list and leaves that session shown", async () => {
  const other = task({ id: "t-2", name: "other-session", created: "2026-11-29T10:00:00Z" });
  const core = new Core(task(), [other]);
  let answer: (r: Response) => void = () => {};
  core.remove = () => new Promise<Response>((resolve) => (answer = resolve));
  await opened(core, async (container) => {
    await confirmRemoval(container);
    assert.equal(core.removals.length, 1);
    const otherRow = elements(container).find((e) => e.localName === "button" && e.hasClass("task") && e.textContent.includes("other-session"));
    await click(otherRow);
    const before = core.listReads;
    core.listed = false;
    await act(async () => {
      answer(json({ result: "removed", declined: [] }));
    });
    await settle();
    assert.ok(core.listReads > before, "the list was read");
    assert.ok(conversationShown(container), "the other session stays shown");
    const heading = elements(container).find((e) => e.localName === "h2" && e.textContent === "other-session");
    assert.ok(heading, container.textContent);
  });
});

test("refused shows the sentence and niwa's detail and leaves the session as it was", async () => {
  const core = new Core(task());
  core.remove = async () => json(REFUSAL);
  await opened(core, async (container) => {
    await confirmRemoval(container);
    const notice = elements(container).find((e) => e.hasClass("remove-notice"));
    assert.ok(notice, container.textContent);
    assert.ok(notice.hasClass("refused"));
    assert.equal(notice.getAttribute("role"), "alert");
    assert.ok(notice.textContent.includes(REFUSAL.sentence));
    const detail = elements(notice).find((e) => e.hasClass("detail"));
    assert.equal(detail?.textContent, REFUSAL.detail);
    assert.ok(notice.textContent.startsWith(REFUSAL.sentence), "bunki's sentence comes before niwa's detail");
    assert.equal(dialog(container), undefined, "the dialog closed");
    assert.ok(conversationShown(container));
    assert.equal(elements(container).filter((e) => e.localName === "textarea").length, 1, "the message box stays");
    const button = headerButton(container);
    assert.ok(button && !button.hasAttribute("disabled"), "the button is offered again");
  });
});

for (const [name, remove] of [
  ["unreadable", async () => json({ result: "unreadable", sentence: "x", declined: [] })],
  ["a network failure", async () => Promise.reject(new Error("network"))],
  ["an answer the page can't read", async () => new Response("<html>", { status: 502 })],
  ["a session list bunki couldn't read", async () => json({ reason: "sessions-unreadable" }, 503)],
] as [string, () => Promise<Response>][]) {
  test(`${name} says bunki can't tell, reads the list and offers the button again`, async () => {
    const core = new Core(task());
    core.remove = remove;
    await opened(core, async (container) => {
      const before = core.listReads;
      await confirmRemoval(container);
      assert.ok(core.listReads > before, "the list was read");
      const notice = elements(container).find((e) => e.hasClass("remove-notice"));
      assert.equal(notice?.textContent, REMOVE_UNKNOWN);
      assert.ok(conversationShown(container));
      const button = headerButton(container);
      assert.ok(button && !button.hasAttribute("disabled"));
    });
  });
}

// The conversation's top part stands at 40 to 100 on the screen here, and what
// it holds at tops[state] from its start, scrolled by its own scrollTop.
for (const [name, answer, top, height, from, scrolled] of [
  ["a refusal that starts under its edge and fits", "refused", 90, 50, 0, 80],
  ["a refusal taller than it, from its start", "refused", 90, 200, 0, 90],
  ["bunki can't tell, half in view", "unreadable", 30, 50, 0, 20],
  ["a refusal over its upper edge", "refused", 10, 50, 35, 10],
  ["a refusal that's in view already", "refused", 5, 50, 0, 0],
] as const) {
  test(`the notice of a removal scrolls the conversation's top part until it shows, and nothing else: ${name}`, async () => {
    const core = new Core(task());
    core.remove = async () => json(answer === "refused" ? REFUSAL : { result: "unreadable", sentence: "x", declined: [] });
    await opened(core, async (container) => {
      const withClass = (c: string) => elements(container).filter((e) => e.hasClass(c));
      const [part] = withClass("conversation-top");
      const [column] = withClass("conversation-column");
      assert.ok(part !== undefined && column !== undefined);
      part.scrollTop = from;
      const main = elements(container).find((e) => e.hasClass("main"));
      assert.ok(main !== undefined);
      const before = [column.scrollTop, main.scrollTop];
      Object.defineProperty(FakeElement.prototype, "getBoundingClientRect", {
        configurable: true,
        value(this: FakeElement) {
          const holds = elements(this).some((e) => e.hasClass("remove-notice"));
          const box = this === part ? { top: 40, bottom: 100 } : holds && part.contains(this) ? { top: 40 + top - part.scrollTop, bottom: 40 + top + height - part.scrollTop } : { top: 0, bottom: 0 };
          return { left: 0, right: 0, width: 0, height: box.bottom - box.top, ...box };
        },
      });
      try {
        await confirmRemoval(container);
        assert.equal(withClass("remove-notice").length, 1, "it's there once");
        assert.equal(part.scrollTop, scrolled);
        assert.deepEqual([column.scrollTop, main.scrollTop], before, "neither the messages nor the main area moved");
      } finally {
        Reflect.deleteProperty(FakeElement.prototype, "getBoundingClientRect");
      }
    });
  });
}

test("the notice of a removal scrolls with the conversation's header, and the prompt stands outside it", async () => {
  const core = new Core(task());
  core.remove = async () => json(REFUSAL);
  await opened(core, async (container) => {
    const inTop = (el: FakeElement | undefined) => el?.closest(".conversation-top") != null;
    await click(headerButton(container));
    assert.ok(dialog(container) !== undefined && !inTop(dialog(container)), "the header's scrolling would cut the prompt off");
    await click(dialogButton(container, REMOVE_SESSION));
    const notices = elements(container).filter((e) => e.hasClass("remove-notice"));
    assert.equal(notices.length, 1);
    assert.ok(inTop(notices[0]), "beside the header, it would push the session's name and the button out of a small window");
    assert.equal(elements(container).filter((e) => e.getAttribute("role") === "alert").length, 1, "it's announced once");
  });
  assert.equal(declared(".conversation-top", "overflow-y"), "auto");
});

test("unreadable for a session no longer listed shows it as no longer listed", async () => {
  const core = new Core(task());
  core.remove = async () => {
    core.listed = false;
    return json({ result: "unreadable", sentence: "x", declined: [] });
  };
  await opened(core, async (container) => {
    await confirmRemoval(container);
    assert.ok(container.textContent.includes("This session is no longer listed."), container.textContent);
    assert.equal(headerButton(container), undefined, "no button for a session not listed");
  });
});

for (const [reason, times] of [
  ["credential-refused", 1],
  ["origin-refused", 0],
] as const) {
  test(`a removal answered ${reason} ${times === 1 ? "takes" : "doesn't take"} the credential path`, async () => {
    const core = new Core(task());
    core.remove = async () => json({ reason }, 403);
    let refused = 0;
    await opened(
      core,
      async (container) => {
        await confirmRemoval(container);
        assert.equal(refused, times);
        const notice = elements(container).find((e) => e.hasClass("remove-notice"));
        assert.equal(notice?.textContent, times === 1 ? undefined : REMOVE_UNKNOWN);
      },
      () => refused++,
    );
  });
}

test("the button isn't there while the connection is lost", async (t) => {
  t.mock.timers.enable({ apis: ["setInterval"] });
  const core = new Core(task());
  await opened(core, async (container) => {
    const poll = async () => {
      await act(async () => t.mock.timers.tick(POLL_MS));
      await settle();
    };
    assert.ok(headerButton(container));
    core.listFails = true;
    await poll();
    assert.equal(headerButton(container), undefined, container.textContent);
    core.listFails = false;
    await poll();
    assert.ok(headerButton(container), "back once the list answers");
  });
});
