// The conversation header's Remove session button: it opens an in-page
// confirmation, and confirming posts {} to the removal route once. Each answer
// is covered: removed goes home and reads the list, refused shows the core's
// sentence and niwa's detail and leaves the session as it was, and
// unreadable, a network failure or an answer the page can't read says bunki
// can't tell and reads the list. 401 and 403 take the credential path.
// Cancel and Esc send nothing, the button is disabled while removing, and it
// isn't there while the connection is lost. The page is rendered into the
// fake DOM (see dom.ts) against a fake core.
import { strict as assert } from "node:assert";
import { test } from "node:test";
import { act } from "react";
import { removeSession, type Fetch } from "../src/api";
import { App } from "../src/App";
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
    const m = /^\/api\/tasks\/([^/]+)\/conversation$/.exec(input);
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
  assert.deepEqual(await removeSession(answering(() => json({}, 401)), "t"), { result: "credential" });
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

for (const status of [401, 403]) {
  test(`a ${status} answer takes the credential path`, async () => {
    const core = new Core(task());
    core.remove = async () => json({ reason: "credential-refused" }, status);
    let refused = 0;
    await opened(
      core,
      async (container) => {
        await confirmRemoval(container);
        assert.equal(refused, 1);
        assert.equal(elements(container).find((e) => e.hasClass("remove-notice")), undefined);
      },
      () => refused++,
    );
  });
}

test("the button isn't there while the connection is lost", async () => {
  const core = new Core(task());
  await opened(core, async (container) => {
    assert.ok(headerButton(container));
    core.listFails = true;
    const refresh = elements(container).find((e) => e.localName === "button" && e.hasClass("refresh"));
    await click(refresh);
    assert.equal(headerButton(container), undefined, container.textContent);
    core.listFails = false;
    await click(refresh);
    assert.ok(headerButton(container), "back once the list answers");
  });
});
