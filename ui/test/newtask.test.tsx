// The new-task box: reading the workspaces and run-as choices, the start
// request, and what the box shows and keeps after each answer.
import { strict as assert } from "node:assert";
import { test } from "node:test";
import { act } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { getRunAs, getWorkspaces, startTask, UNREADABLE, type Fetch } from "../src/api";
import {
  afterStart,
  canStart,
  CANT_START,
  CANT_START_LOST,
  CHOOSE,
  CHOOSE_ONE,
  choiceNeeded,
  NewTask,
  NewTaskView,
  NOT_READ,
  PLAIN,
  runAsOptions,
  StartNoticeView,
  STARTING,
  whereLine,
  WRITE_FIRST,
  type Form,
  type StartNotice,
} from "../src/NewTask";
import type { RunAs, Workspaces } from "../src/types";
import { elements, FakeElement, FakeEvent, installDom } from "./dom";

Reflect.set(globalThis, "IS_REACT_ACT_ENVIRONMENT", true);
const dom = installDom();
Reflect.set(dom.document, "oninput", null);
const { createRoot } = await import("react-dom/client");

function reply(status: number, body: unknown): Response {
  return new Response(JSON.stringify(body), { status, headers: { "Content-Type": "application/json" } });
}

const ready: Workspaces = {
  schema: "bunki.workspaces/v1",
  state: "ready",
  workspaces: [
    { name: "tsuku", root: "/ws/tsuku", skills: true },
    { name: "koto", root: "/ws/koto", skills: true },
  ],
};

const runAs: RunAs[] = [PLAIN, { id: "shirabe:explore", label: "shirabe:explore" }, { id: "shirabe:work-on", label: "shirabe:work-on" }];

const form: Form = { workspace: "/ws/tsuku", runAs: "shirabe:work-on", name: "login", text: "fix the login redirect" };

function view(props: Partial<Parameters<typeof NewTaskView>[0]>): string {
  return renderToStaticMarkup(
    <NewTaskView
      workspaces={ready}
      runAs={runAs}
      form={form}
      starting={false}
      notice={null}
      onChange={() => {}}
      onSubmit={() => {}}
      {...props}
    />,
  );
}

test("getWorkspaces and getRunAs read their documents by schema", async () => {
  const paths: string[] = [];
  const fetchFn: Fetch = async (input) => {
    paths.push(input);
    return input === "/api/workspaces"
      ? reply(200, ready)
      : reply(200, { schema: "bunki.run-as/v1", options: runAs });
  };
  assert.deepEqual(await getWorkspaces(fetchFn), { ok: true, value: ready });
  assert.deepEqual(await getRunAs(fetchFn), { ok: true, value: { schema: "bunki.run-as/v1", options: runAs } });
  assert.deepEqual(paths, ["/api/workspaces", "/api/run-as"]);
  assert.deepEqual(await getWorkspaces(async () => reply(200, { schema: "other" })), { ok: false, reason: "failed" });
});

test("startTask posts the request, leaving out an empty name", async () => {
  const asked: { path: string; method: string; body: string }[] = [];
  const fetchFn: Fetch = async (input, init) => {
    asked.push({ path: input, method: init?.method ?? "", body: String(init?.body) });
    return reply(200, { result: "started", id: "d1", declined: [] });
  };
  const r = await startTask(fetchFn, { workspace: "/ws", run_as: "plain", text: "fix it", name: "" });
  assert.deepEqual(r, { result: "started", id: "d1" });
  await startTask(fetchFn, { workspace: "/ws", run_as: "shirabe:work-on", text: "fix it", name: "login" });
  assert.deepEqual(asked, [
    { path: "/api/tasks", method: "POST", body: '{"workspace":"/ws","run_as":"plain","text":"fix it"}' },
    { path: "/api/tasks", method: "POST", body: '{"workspace":"/ws","run_as":"shirabe:work-on","text":"fix it","name":"login"}' },
  ]);
});

test("startTask reads refusals, unreadable answers and a refused credential", async () => {
  assert.deepEqual(
    await startTask(async () => reply(200, { result: "refused", reason: "disk-floor", sentence: "S", detail: "D" }), {
      workspace: "/ws",
      run_as: "plain",
      text: "x",
      name: "",
    }),
    { result: "refused", reason: "disk-floor", sentence: "S", detail: "D" },
  );
  const req = { workspace: "/ws", run_as: "plain", text: "x", name: "" };
  assert.deepEqual(await startTask(async () => reply(200, { result: "unreadable" }), req), { result: "unreadable", sentence: UNREADABLE });
  assert.deepEqual(
    await startTask(async () => {
      throw new TypeError("fetch failed");
    }, req),
    { result: "unreadable", sentence: UNREADABLE },
  );
  assert.deepEqual(await startTask(async () => reply(403, { reason: "credential-refused" }), req), { result: "credential" });
  assert.deepEqual(await startTask(async () => reply(400, { reason: "bad-request" }), req), { result: "not-sent" });
});

test("a start can't go without a workspace, for an empty request or while starting", () => {
  assert.equal(canStart(form, false), true);
  assert.equal(canStart(form, true), false);
  assert.equal(canStart({ ...form, text: "  \n" }, false), false);
  assert.equal(canStart({ ...form, workspace: "" }, false), false);
});

test("a start clears the request and name; a refusal or unreadable answer keeps them", () => {
  assert.deepEqual(afterStart(form, { result: "started", id: "d1" }), {
    form: { ...form, name: "", text: "" },
    notice: { kind: "started" },
  });
  assert.deepEqual(afterStart(form, { result: "refused", reason: "disk-floor", sentence: "S", detail: "D" }), {
    form,
    notice: { kind: "refused", sentence: "S", detail: "D" },
  });
  assert.deepEqual(afterStart(form, { result: "refused", reason: "new-word", sentence: "", detail: "" }), {
    form,
    notice: { kind: "refused", sentence: "niwa refused this request (reason: `new-word`).", detail: "" },
  });
  assert.deepEqual(afterStart(form, { result: "unreadable", sentence: UNREADABLE }), {
    form,
    notice: { kind: "unreadable", sentence: UNREADABLE },
  });
  assert.equal(afterStart(form, { result: "credential" }), null);
});

test("Plain request comes first in the run-as list", () => {
  const sorted = runAsOptions([{ id: "shirabe:a", label: "shirabe:a" }, PLAIN]);
  assert.deepEqual(
    sorted.map((o) => o.label),
    ["Plain request", "shirabe:a"],
  );
});

test("the box lists one row per workspace and the run-as choices in order", () => {
  const html = view({});
  assert.ok(html.includes("tsuku (/ws/tsuku)") && html.includes("koto (/ws/koto)"), html);
  const labels = [...html.matchAll(/<option value="(plain|shirabe:[a-z-]+)"[^>]*>([^<]+)</g)].map((m) => m[2]);
  assert.deepEqual(labels, ["Plain request", "shirabe:explore", "shirabe:work-on"]);
  assert.ok(html.includes(">Start</button>"), html);
});

test("while starting, the box says Starting… and locks every field", () => {
  const html = view({ starting: true });
  assert.ok(html.includes(STARTING), html);
  for (const id of ["new-task-workspace", "new-task-run-as", "new-task-name", "new-task-text"]) {
    assert.match(html, new RegExp(`id="${id}"[^>]*disabled=""`), id);
  }
  assert.match(html, /<button type="submit"[^>]* disabled=""[^>]*>Starting/);
});

test("without a ready niwa or a workspace, the box says why and offers nothing to start", () => {
  // Only niwa with no workspace yet still offers to make one.
  const cases: [Workspaces | "failed", string, boolean][] = [
    [{ schema: "bunki.workspaces/v1", state: "none", sentence: "niwa has no workspace on this machine yet.", workspaces: [] }, "niwa has no workspace on this machine yet.", true],
    [{ schema: "bunki.workspaces/v1", state: "missing", sentence: "bunki can't find niwa.", workspaces: [] }, "bunki can&#x27;t find niwa.", false],
    [{ schema: "bunki.workspaces/v1", state: "too-old", sentence: "bunki needs niwa v0.71.0 or later.", workspaces: [] }, "bunki needs niwa v0.71.0 or later.", false],
    [{ schema: "bunki.workspaces/v1", state: "unreadable", sentence: "bunki couldn't read niwa's answer.", workspaces: [] }, "bunki couldn&#x27;t read niwa&#x27;s answer.", false],
    ["failed", NOT_READ.replaceAll("'", "&#x27;"), false],
  ];
  for (const [workspaces, sentence, make] of cases) {
    const html = view({ workspaces });
    assert.ok(html.includes(sentence), html);
    assert.ok(!html.includes("<form") && !html.includes('type="submit"'), html);
    const buttons = [...html.matchAll(/<button[^>]*>([^<]*)</g)].map((m) => m[1]);
    assert.deepEqual(buttons, make ? ["Make a workspace"] : [], html);
  }
});

test("a ready niwa offers Make a workspace beside Start", () => {
  const html = view({});
  assert.ok(html.includes(">Make a workspace</button>"), html);
});

test("a refusal shows the sentence with niwa's detail as text", () => {
  const notice: StartNotice = { kind: "refused", sentence: "There isn't enough free disk space to start a task.", detail: "<img src=x>" };
  const html = renderToStaticMarkup(<StartNoticeView notice={notice} />);
  assert.ok(html.includes("There isn&#x27;t enough free disk space to start a task."), html);
  assert.ok(html.includes("&lt;img src=x&gt;") && !html.includes("<img"), html);
  const kept = view({ notice });
  assert.ok(kept.includes("fix the login redirect"), "the request stays in the box");
});

test("page: the box reads the workspaces and the make once and shows niwa's sentence", async () => {
  const paths: string[] = [];
  const fetchFn: Fetch = async (input) => {
    paths.push(input);
    if (input === "/api/workspaces") {
      return reply(200, { schema: "bunki.workspaces/v1", state: "too-old", sentence: "bunki needs niwa v0.71.0 or later.", workspaces: [] });
    }
    if (input === "/api/makes") {
      return reply(200, { schema: "bunki.makes/v1", current: null, last: null });
    }
    return reply(200, { schema: "bunki.run-as/v1", options: [PLAIN] });
  };
  const container = dom.document.createElement("div");
  dom.document.body.appendChild(container);
  const root = createRoot(container as unknown as Element);
  await act(async () => {
    root.render(<NewTask fetchFn={fetchFn} />);
  });
  await act(async () => {
    for (let i = 0; i < 20; i++) {
      await new Promise<void>((resolve) => setImmediate(resolve));
    }
  });
  assert.ok(container.textContent.includes("bunki needs niwa v0.71.0 or later."), container.textContent);
  assert.deepEqual(paths.sort(), ["/api/makes", "/api/run-as", "/api/workspaces"]);
  assert.ok(!container.textContent.includes("Make a workspace"), "too old a niwa offers no make");
  await act(() => root.unmount());
});

// escaped is text as static markup writes it.
function escaped(text: string): string {
  return text.replaceAll("'", "&#x27;");
}

test("the form asks what to do and for a name, then has Start, and keeps the rest in the closed part under it", () => {
  const html = view({ onMake: () => {} });
  const at = ["<h2>New session</h2>", 'class="new-task-lead"', "What should it do?", "Name (you can leave this empty)", ">Start</button>", "<details", ">More options<", ">Workspace<", ">Run as<", ">Make a workspace<", "</details>"].map((part) => html.indexOf(part));
  assert.ok(!at.includes(-1), `${at.join(" ")} in ${html}`);
  assert.deepEqual(at, [...at].sort((a, b) => a - b), html);
  assert.match(html, /<textarea[^>]* rows="5"/);
  assert.match(html, /<details class="new-task-more">/);
  assert.match(view({ more: true }), /<details class="new-task-more" open="">/);
});

test("the line under the title names the workspace, its folder when two share a name, and a run that isn't plain", () => {
  const plain: Form = { ...form, runAs: PLAIN.id };
  const two = [...ready.workspaces, { name: "koto", root: "/old/koto", skills: false }];
  assert.equal(whereLine(ready.workspaces, plain, runAs), "In tsuku.");
  assert.equal(whereLine(ready.workspaces, form, runAs), "In tsuku, run as shirabe:work-on.");
  assert.equal(whereLine(two, { ...plain, workspace: "/ws/koto" }, runAs), "In koto (/ws/koto).");
  // A skill this workspace doesn't offer isn't sent, so it isn't named.
  assert.equal(whereLine(two, { ...form, workspace: "/old/koto" }, runAs), "In koto (/old/koto).");
  assert.equal(whereLine(ready.workspaces, { ...plain, workspace: "" }, runAs), "No workspace chosen.");
  assert.equal(whereLine(ready.workspaces, { ...plain, workspace: "/ws/gone" }, runAs), "In gone.");
  assert.ok(view({}).includes('<p class="new-task-lead">In tsuku, run as shirabe:work-on.</p>'));
});

test("whatever stops a start stands above Start, outside the closed part, and describes Start", () => {
  const unfinished: Workspaces = { ...ready, workspaces: [{ name: "tsuku", root: "/ws/tsuku", skills: true, not_finished: true, missing: ["web"], make_id: "m1" }] };
  const cases: [string, Partial<Parameters<typeof NewTaskView>[0]>, string, string, boolean][] = [
    ["no workspace", { form: { ...form, workspace: "" } }, CHOOSE_ONE, "nothing-chosen", true],
    ["withheld", { withheld: "This one can't start now." }, "This one can't start now.", "cannot-start", true],
    ["not finished", { workspaces: unfinished }, CANT_START, "not-finished", true],
    ["lost", { lost: true }, CANT_START_LOST, "start-lost", true],
    ["refused", { notice: { kind: "refused", sentence: "The disk is full.", detail: "" } }, "The disk is full.", "start-refused", false],
  ];
  for (const [name, props, sentence, id, off] of cases) {
    const html = view(props);
    const start = /<button type="submit"[^>]*>/.exec(html)?.[0] ?? "";
    const reason = html.indexOf(`id="${id}"`);
    assert.ok(reason !== -1 && reason < html.indexOf(start), `${name}: ${html}`);
    assert.ok(html.indexOf(escaped(sentence), reason) < html.indexOf(start), `${name}: ${html}`);
    assert.ok(html.includes(escaped(sentence)), name);
    assert.ok(start.includes(`aria-describedby="${id}"`), `${name}: ${start}`);
    assert.equal(start.includes("disabled"), off, `${name}: ${start}`);
  }
  assert.ok(!(/<button type="submit"[^>]*>/.exec(view({}))?.[0] ?? "").includes("aria-describedby"));
  assert.equal(CANT_START_LOST, "Lost connection to bunki. You can start this once it's back.");
});

test("with no workspace chosen the list shows none as chosen", () => {
  assert.ok(view({ form: { ...form, workspace: "" } }).includes(`<option value="" disabled="" selected="">${CHOOSE}</option>`));
  assert.ok(!view({}).includes(CHOOSE));
});

test("a choice under More options is needed with no workspace chosen, none that can start, or none at all", () => {
  const none: Workspaces = { schema: "bunki.workspaces/v1", state: "none", workspaces: [] };
  const unfinished: Workspaces = { ...ready, workspaces: [{ name: "tsuku", root: "/ws/tsuku", not_finished: true }] };
  assert.equal(choiceNeeded(ready, null, "/ws/tsuku"), false);
  assert.equal(choiceNeeded(ready, null, ""), true);
  assert.equal(choiceNeeded(ready, "It can't be read.", "/ws/tsuku"), true);
  assert.equal(choiceNeeded(unfinished, null, "/ws/tsuku"), true);
  assert.equal(choiceNeeded(none, null, ""), true);
  assert.equal(choiceNeeded(null, null, ""), false);
  assert.equal(choiceNeeded("failed", null, ""), false);
});

// Live is the form drawn into the fake DOM, over a core whose workspaces can
// change and that answers a start with started.
interface Live {
  root: FakeElement;
  posts: string[];
  draw: (props?: Partial<Parameters<typeof NewTask>[0]>) => Promise<void>;
  byId: (id: string) => FakeElement | undefined;
  type: (id: string, words: string) => Promise<void>;
  submit: () => Promise<void>;
}

async function live(first: Workspaces, body: (page: Live) => Promise<void>, now: { doc: Workspaces } = { doc: first }): Promise<void> {
  const posts: string[] = [];
  const fetchFn: Fetch = async (input, init) => {
    if (init?.method === "POST") {
      posts.push(String(init.body));
      return reply(200, { result: "started", id: "d1", declined: [] });
    }
    if (input === "/api/workspaces") {
      return reply(200, now.doc);
    }
    if (input === "/api/makes") {
      return reply(200, { schema: "bunki.makes/v1", current: null, last: null, records: [] });
    }
    return reply(200, { schema: "bunki.run-as/v1", options: runAs });
  };
  const root = dom.document.createElement("div");
  dom.document.body.appendChild(root);
  const page = createRoot(root as unknown as Element);
  const settle = () =>
    act(async () => {
      for (let i = 0; i < 20; i++) {
        await new Promise<void>((resolve) => setImmediate(resolve));
      }
    });
  const byId = (id: string) => elements(root).find((e) => e.getAttribute("id") === id);
  const draw: Live["draw"] = async (props = {}) => {
    await act(async () => {
      page.render(<NewTask fetchFn={fetchFn} {...props} />);
    });
    await settle();
  };
  const type: Live["type"] = async (id, words) => {
    const box = byId(id);
    assert.ok(box !== undefined, `no #${id}`);
    Reflect.set(box, "value", words);
    await act(async () => {
      box.dispatchEvent(new FakeEvent("input"));
    });
    await settle();
  };
  const submit = async () => {
    const [form] = elements(root).filter((e) => e.localName === "form");
    assert.ok(form !== undefined, "no form");
    await act(async () => {
      form.dispatchEvent(new FakeEvent("submit"));
    });
    await settle();
  };
  await draw();
  try {
    await body({ root, posts, draw, byId, type, submit });
  } finally {
    await act(async () => {
      page.unmount();
    });
    root.remove();
  }
}

const opened = (root: FakeElement) => elements(root).find((e) => e.localName === "details")?.hasAttribute("open");

test("page: Start over an empty box sends nothing, leads to the box, and says so beside Start until something is written", async () => {
  await live(ready, async ({ root, posts, draw, byId, type, submit }) => {
    const box = () => byId("new-task-text");
    const start = () => elements(root).find((e) => e.getAttribute("type") === "submit");
    // What Start and the fields stand after: none of it may change with the line.
    const above = () => {
      const acts = start()?.parentNode;
      assert.ok(acts instanceof FakeElement && acts.parentNode instanceof FakeElement);
      const parts = acts.parentNode.childNodes;
      return parts.slice(0, parts.indexOf(acts)).map((n) => n.textContent).concat(String(acts.childNodes.findIndex((n) => n === start())));
    };
    const fresh = () => {
      assert.equal(root.textContent.includes(WRITE_FIRST), false);
      assert.equal(box()?.hasAttribute("aria-invalid"), false);
      assert.equal(box()?.hasAttribute("aria-describedby"), false);
    };
    fresh();
    assert.equal(start()?.hasAttribute("disabled"), false, "Start is on with only the text missing");
    assert.equal(start()?.getAttribute("data-settles"), "start", "a notice that moves Start holds off a press on it (settle.tsx)");
    const before = above();

    for (const empty of ["", "  \n"]) {
      await type("new-task-text", empty);
      // Where the focus goes, and what the box was described by as it came.
      const focused: (string | null)[] = [];
      const el = box();
      assert.ok(el !== undefined);
      Reflect.set(el, "focus", () => void focused.push(el.getAttribute("aria-describedby")));
      await submit();
      assert.deepEqual(posts, [], "nothing is sent");
      assert.deepEqual(focused, ["unwritten"], "the box has the line as the focus comes");
      assert.equal(byId("unwritten")?.textContent, WRITE_FIRST);
      assert.equal(byId("unwritten")?.hasAttribute("role"), false, "it's said with the box, not a second time");
      assert.equal(box()?.getAttribute("aria-invalid"), "true");
      assert.deepEqual(above(), before, "Start and the fields stay where they were");
      await type("new-task-text", "fix it");
      fresh();
      await type("new-task-text", "");
      fresh();
    }

    // Leaving the form ends it too.
    await submit();
    assert.equal(root.textContent.includes(WRITE_FIRST), true);
    await draw({ hidden: true });
    await draw();
    fresh();

    // So does another reason that turns Start off.
    await submit();
    assert.equal(root.textContent.includes(WRITE_FIRST), true);
    await draw({ lost: true });
    assert.equal(start()?.hasAttribute("disabled"), true);
    fresh();
    await draw();
    fresh();

    await type("new-task-text", "fix it");
    await submit();
    assert.equal(posts.length, 1);
  });
});

test("page: More options opens by itself when a choice in it is needed, stays as the person leaves it, and never closes on a read", async () => {
  const none: Workspaces = { schema: "bunki.workspaces/v1", state: "none", sentence: "niwa has no workspace on this machine yet.", workspaces: [] };
  const unfinished: Workspaces = { ...ready, workspaces: [{ name: "tsuku", root: "/ws/tsuku", skills: true, not_finished: true, missing: ["web"] }] };
  const now = { doc: ready };
  const toggle = async (root: FakeElement, open: boolean) => {
    const part = elements(root).find((e) => e.localName === "details");
    assert.ok(part !== undefined, "no More options");
    Reflect.set(part, "open", open);
    await act(async () => {
      part.dispatchEvent(new FakeEvent("toggle"));
    });
  };
  await live(ready, async ({ root, draw, type, byId }) => {
    assert.equal(opened(root), false, "closed when nothing in it is needed");
    await toggle(root, true);
    await type("new-task-text", "half a sent");
    const box = byId("new-task-text");
    await draw({ setupReads: 1 });
    assert.equal(opened(root), true, "a read leaves it open");
    assert.equal(byId("new-task-text") === box, true, "and the box is the same one");
    assert.equal(Reflect.get(box ?? {}, "value"), "half a sent");

    await toggle(root, false);
    now.doc = unfinished;
    await draw({ setupReads: 2 });
    assert.equal(opened(root), true, "it opens once the chosen workspace can't start");
    await toggle(root, false);
    await draw({ setupReads: 3 });
    assert.equal(opened(root), false, "the person's close stands");
  }, now);
  for (const doc of [unfinished, none]) {
    await live(doc, async ({ root }) => {
      assert.equal(opened(root), true, doc.state);
    });
  }
});
