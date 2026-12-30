// A workspace that isn't finished: the record view with its failed rows,
// Retry, "Go on without them" and dismiss, the "Not finished" mark and note
// in the new-task box, and the flows between them in the fake DOM (see
// dom.ts) with node:test's mocked setInterval standing in for the poll.
import { strict as assert } from "node:assert";
import { test, type TestContext } from "node:test";
import { act } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { MAKE_POLL_MS, type Fetch } from "../src/api";
import { MakeNoticeView } from "../src/MakeForm";
import {
  CANCEL,
  DISMISS,
  DISMISS_CONFIRM,
  folderLine,
  FORGET,
  GO_ON,
  INSTANCE_UNKNOWN,
  MakeView,
  RecordView,
  RETRY,
  type RecordNotice,
} from "../src/MakeView";
import { CANT_START, canStart, keptRecord, NewTask, NewTaskView, PLAIN, recordWorkspace, workspaceLabel } from "../src/NewTask";
import type { MakeLast, MakeRecord, MakeRepo, MakeRun, Makes, Workspaces } from "../src/types";
import { elements, FakeElement, FakeEvent, installDom, selectedValue } from "./dom";

Reflect.set(globalThis, "IS_REACT_ACT_ENVIRONMENT", true);
const dom = installDom();
Reflect.set(dom.document, "oninput", null);
const { createRoot } = await import("react-dom/client");

const UNREACHABLE = "This repository couldn't be reached. Check the address and that your account can read it.";
const OCCUPIED =
  "A leftover copy of this repository is in the workspace's folder, so niwa won't clone over it. Remove that folder and retry.";

const api: MakeRepo = { name: "api", state: "cloned", reason: "", detail: "" };
const webFailed: MakeRepo = {
  name: "web",
  state: "failed",
  reason: "unreachable",
  detail: "fatal: <b>repository</b> not found",
  sentence: UNREACHABLE,
};

function record(extra: Partial<MakeRecord> = {}): MakeRecord {
  return {
    id: "0123456789abcdef",
    name: "acme",
    folder: "/ws/acme",
    listed: true,
    repos: [api, webFailed],
    running: "",
    retry_repo: "",
    no_retry: "",
    no_retry_sentence: "",
    last: null,
    ...extra,
  };
}

function last(extra: Partial<MakeLast> = {}): MakeLast {
  return {
    id: "0123456789abcdef",
    kind: "make",
    result: "not-finished",
    reason: "not-cloned",
    sentence: "",
    detail: "",
    name: "acme",
    folder: "/ws/acme",
    repos: [api, webFailed],
    ...extra,
  };
}

function run(extra: Partial<MakeRun> = {}): MakeRun {
  return { id: "0123456789abcdef", kind: "make", name: "acme", folder: "/ws/acme", listed: false, steps: [], repos: [], ...extra };
}

function makes(current: MakeRun | null, l: MakeLast | null = null, records: MakeRecord[] = []): Makes {
  return { schema: "bunki.makes/v1", current, last: l, records };
}

interface ViewOpts {
  running?: boolean;
  confirming?: boolean;
  notice?: RecordNotice | null;
}

function view(r: MakeRecord, o: ViewOpts = {}): string {
  return renderToStaticMarkup(
    <RecordView
      record={r}
      running={o.running ?? false}
      asking={false}
      confirming={o.confirming ?? false}
      notice={o.notice ?? null}
      onRetry={() => {}}
      onGoOn={() => {}}
      onDismiss={() => {}}
      onConfirm={() => {}}
      onCancel={() => {}}
    />,
  );
}

function count(html: string, text: string): number {
  return html.split(text).length - 1;
}

const retryButton = `>${RETRY}</button>`;

test("the record view shows a failed row's sentence and detail as text, api cloned, and Retry for web only", () => {
  const html = view(record());
  assert.ok(html.includes("acme") && html.includes("/ws/acme"), html);
  assert.ok(html.includes(">api<") && html.includes(">cloned<"), html);
  assert.ok(html.includes(">web<") && html.includes(">failed<"), html);
  assert.ok(html.includes("This repository couldn&#x27;t be reached. Check the address and that your account can read it."), html);
  assert.ok(html.includes("fatal: &lt;b&gt;repository&lt;/b&gt; not found") && !html.includes("<b>"), html);
  assert.equal(count(html, retryButton), 1, html);
  const webRow = html.slice(html.indexOf(">web<"));
  assert.ok(webRow.includes(retryButton), "the Retry is in web's row");
  assert.ok(html.includes(`>${GO_ON}</button>`) && html.includes(`>${DISMISS}</button>`), html);
});

test("a failed row with no sentence names niwa's reason word; the running view shows the sentence too", () => {
  const html = view(record({ repos: [{ name: "web", state: "failed", reason: "other", detail: "" }] }));
  assert.ok(html.includes("This repository didn&#x27;t clone (reason: `other`)."), html);
  const running = renderToStaticMarkup(
    <MakeView run={run({ steps: [{ name: "clone", state: "done" }], repos: [api, webFailed] })} />,
  );
  assert.ok(running.includes("This repository couldn&#x27;t be reached."), running);
  assert.ok(running.includes("&lt;b&gt;repository&lt;/b&gt;"), running);
  assert.ok(!running.includes(retryButton), "no Retry while a run is shown");
});

test("Retry is offered for failed, not-tried and unknown repositories, never for cloned or running ones", () => {
  const html = view(
    record({
      repos: [
        api,
        { name: "a", state: "not-tried", reason: "", detail: "" },
        { name: "b", state: "unknown", reason: "", detail: "" },
        { name: "c", state: "waiting", reason: "", detail: "" },
        webFailed,
      ],
    }),
  );
  assert.equal(count(html, retryButton), 3, html);
});

test("a repository niwa didn't try reads \"not tried\", in the record, in a running make and under the make form", () => {
  const repos: MakeRepo[] = [{ name: "docs", state: "not-tried", reason: "", detail: "" }];
  for (const html of [
    view(record({ repos })),
    renderToStaticMarkup(<MakeView run={run({ steps: [{ name: "clone", state: "done" }], repos })} />),
    renderToStaticMarkup(<MakeNoticeView notice={{ kind: "not-finished", sentence: "S", repos }} />),
  ]) {
    assert.ok(html.includes('docs</span> <span class="make-state">not tried</span>'), html);
    assert.ok(!html.includes("not-tried"), html);
  }
});

test("a retry niwa refused with repo-path-occupied shows that sentence under web and keeps Retry", () => {
  const html = view(
    record({ last: { result: "refused", reason: "repo-path-occupied", sentence: OCCUPIED, detail: "<i>/ws/acme/web</i>", repo: "web" } }),
  );
  assert.ok(html.includes(OCCUPIED.replace(/'/g, "&#x27;")), html);
  assert.ok(html.includes("&lt;i&gt;/ws/acme/web&lt;/i&gt;"), html);
  assert.equal(count(html, retryButton), 1, html);
  assert.ok(html.indexOf(">web<") < html.indexOf("A leftover copy"), "the sentence is under web");
});

test("instance-unknown shows its sentence and the folder, and no Retry anywhere", () => {
  const html = view(record({ no_retry: "instance-unknown", no_retry_sentence: INSTANCE_UNKNOWN }));
  assert.ok(html.includes("niwa didn&#x27;t record this workspace before it was cut off, so it can&#x27;t be retried from here."), html);
  assert.ok(html.includes("Its folder, /ws/acme, has to be removed with niwa before a workspace can be made there again."), html);
  assert.equal(folderLine("/x"), "Its folder, /x, has to be removed with niwa before a workspace can be made there again.");
  assert.equal(count(html, retryButton), 0, html);
  assert.ok(html.includes(`>${GO_ON}</button>`), "going on is still offered");
  const fallback = view(record({ no_retry: "instance-unknown" }));
  assert.ok(fallback.includes("can&#x27;t be retried from here."), fallback);
});

test("a retry answered repo-cloned shows the repository cloned and offers no Retry", () => {
  const html = view(
    record({
      repos: [api, { name: "web", state: "cloned", reason: "", detail: "" }, { name: "docs", state: "failed", reason: "network", detail: "" }],
      last: { result: "refused", reason: "repo-cloned", sentence: "This repository is already cloned.", detail: "", repo: "web" },
    }),
  );
  const webRow = html.slice(html.indexOf(">web<"), html.indexOf(">docs<"));
  assert.ok(webRow.includes(">cloned<"), webRow);
  assert.ok(!webRow.includes(retryButton), webRow);
  assert.equal(count(html, retryButton), 1, "only docs");
});

test("while a run is current, neither Go on without them, dismiss nor Retry is offered", () => {
  for (const html of [view(record(), { running: true }), view(record({ running: "retry", retry_repo: "web" }))]) {
    assert.ok(!html.includes(GO_ON), html);
    assert.ok(!html.includes(`>${DISMISS}<`), html);
    assert.equal(count(html, retryButton), 0, html);
  }
});

test("dismiss first shows the exact confirmation with confirm and cancel", () => {
  const html = view(record(), { confirming: true });
  assert.equal(
    DISMISS_CONFIRM,
    "Forget bunki's record of this workspace? It will then show like any other workspace niwa lists, and nothing niwa made is changed or removed.",
  );
  assert.ok(html.includes(DISMISS_CONFIRM.replace(/'/g, "&#x27;")), html);
  assert.ok(html.includes(`>${FORGET}</button>`) && html.includes(`>${CANCEL}</button>`), html);
  assert.ok(!html.includes(GO_ON), html);
});

test("a retry run is titled by its repository", () => {
  const html = renderToStaticMarkup(<MakeView run={run({ kind: "retry", repo: "web" })} />);
  assert.ok(html.includes("Retrying web in acme"), html);
});

test("keptRecord, recordWorkspace, workspaceLabel and canStart", () => {
  const rec = record();
  assert.equal(keptRecord(makes(null, last(), [rec])), rec);
  assert.equal(keptRecord(makes(null, last({ result: "finished" }), [rec])), undefined);
  assert.equal(keptRecord(makes(null, last({ id: "ffffffffffffffff" }), [rec])), undefined);
  assert.equal(keptRecord(makes(null, null, [rec])), undefined);
  assert.equal(keptRecord({ schema: "bunki.makes/v1", current: null, last: last() }), undefined, "an older core sends no records");
  const rows = [
    { name: "acme", root: "/private/ws/acme" },
    { name: "x", root: "/ws/acme" },
    { name: "y", root: "/ws/y", make_id: rec.id },
  ];
  assert.equal(recordWorkspace(rows, rec)?.root, "/ws/y", "the id wins");
  assert.equal(recordWorkspace(rows.slice(0, 2), rec)?.root, "/ws/acme", "then the folder");
  assert.equal(recordWorkspace(rows.slice(0, 1), rec)?.root, "/private/ws/acme", "then the name");
  assert.equal(workspaceLabel({ name: "acme", root: "/ws/acme", not_finished: true }), "acme (/ws/acme) - Not finished");
  assert.equal(workspaceLabel({ name: "acme", root: "/ws/acme" }), "acme (/ws/acme)");
  const form = { workspace: "/ws/acme", runAs: "plain", name: "", text: "do it" };
  assert.equal(canStart(form, false, false, true), false);
  assert.equal(canStart(form, false, false, false), true);
});

const unfinished: Workspaces = {
  schema: "bunki.workspaces/v1",
  state: "ready",
  workspaces: [
    { name: "tsuku", root: "/ws/tsuku" },
    { name: "acme", root: "/ws/acme", not_finished: true, missing: ["web"], make_id: "0123456789abcdef" },
  ],
};

test("the box marks a workspace Not finished and, when it's chosen, names what's missing and disables Start", () => {
  const html = renderToStaticMarkup(
    <NewTaskView
      workspaces={unfinished}
      runAs={[PLAIN]}
      form={{ workspace: "/ws/acme", runAs: PLAIN.id, name: "", text: "do it" }}
      starting={false}
      notice={null}
      onChange={() => {}}
      onSubmit={() => {}}
    />,
  );
  assert.ok(html.includes("acme (/ws/acme) - Not finished"), html);
  assert.ok(html.includes("tsuku (/ws/tsuku)<"), "a finished workspace has no mark");
  assert.ok(html.includes("A session can&#x27;t start here until these clone."), html);
  assert.ok(html.includes("Not cloned: web"), html);
  assert.ok(html.includes(retryButton), html);
  assert.match(html, /<button type="submit"[^>]* disabled=""[^>]*>Start<\/button>/);
  const other = renderToStaticMarkup(
    <NewTaskView
      workspaces={unfinished}
      runAs={[PLAIN]}
      form={{ workspace: "/ws/tsuku", runAs: PLAIN.id, name: "", text: "do it" }}
      starting={false}
      notice={null}
      onChange={() => {}}
      onSubmit={() => {}}
    />,
  );
  assert.ok(!other.includes("A session can"), other);
  assert.match(other, /<button type="submit"(?![^>]* disabled)[^>]*>Start<\/button>/);
});

// FakeCore answers the box's requests from scripted documents, the last
// /api/makes one repeating, and records every request.
class FakeCore {
  calls: string[] = [];
  bodies: string[] = [];
  makes: Makes[] = [];
  workspaces: Workspaces = unfinished;
  retryAnswer: unknown = { result: "started", id: "0123456789abcdef" };
  dismissAnswer: unknown = { result: "dismissed" };
  onRetry: (() => void) | null = null;
  onDismiss: (() => void) | null = null;

  readonly fetch: Fetch = async (input, init) => {
    const method = init?.method ?? "GET";
    this.calls.push(`${method} ${input}`);
    if (method === "POST" && input.endsWith("/retry")) {
      this.bodies.push(String(init?.body));
      this.onRetry?.();
      return reply(200, this.retryAnswer);
    }
    if (method === "DELETE") {
      this.onDismiss?.();
      return reply(200, this.dismissAnswer);
    }
    if (input === "/api/makes") {
      const doc = this.makes.length > 1 ? this.makes.shift() : this.makes[0];
      return reply(200, doc ?? makes(null));
    }
    if (input === "/api/workspaces") {
      return reply(200, this.workspaces);
    }
    if (input === "/api/run-as") {
      return reply(200, { schema: "bunki.run-as/v1", options: [] });
    }
    return reply(404, {});
  };

  count(call: string): number {
    return this.calls.filter((c) => c === call).length;
  }

  changes(): string[] {
    return this.calls.filter((c) => !c.startsWith("GET "));
  }
}

function reply(status: number, body: unknown): Response {
  return new Response(JSON.stringify(body), { status, headers: { "Content-Type": "application/json" } });
}

async function settle(): Promise<void> {
  await act(async () => {
    for (let i = 0; i < 20; i++) {
      await new Promise<void>((resolve) => setImmediate(resolve));
    }
  });
}

async function withBox(t: TestContext, core: FakeCore, body: (root: FakeElement) => Promise<void>): Promise<void> {
  t.mock.timers.enable({ apis: ["setInterval"] });
  const container = dom.document.createElement("div");
  dom.document.body.appendChild(container);
  const root = createRoot(container as unknown as Element);
  await act(async () => {
    root.render(<NewTask fetchFn={core.fetch} />);
  });
  await settle();
  try {
    await body(container);
  } finally {
    await act(async () => {
      root.unmount();
    });
    container.remove();
  }
}

async function tick(t: TestContext, ms: number): Promise<void> {
  await act(async () => {
    t.mock.timers.tick(ms);
  });
  await settle();
}

async function click(el: FakeElement | undefined): Promise<void> {
  assert.ok(el, "the button is there");
  await act(async () => {
    el.dispatchEvent(new FakeEvent("click"));
  });
  await settle();
}

function buttons(root: FakeElement, text: string): FakeElement[] {
  return elements(root).filter((e) => e.localName === "button" && e.textContent === text);
}

function button(root: FakeElement, text: string): FakeElement | undefined {
  return buttons(root, text)[0];
}

function byId(root: FakeElement, id: string): FakeElement {
  const el = elements(root).find((e) => e.getAttribute("id") === id);
  assert.ok(el, `#${id} in ${root.textContent}`);
  return el;
}

// toRecord follows the make notFinishedCore scripts to its not-finished
// end, where the box shows the record view.
async function toRecord(t: TestContext): Promise<void> {
  await tick(t, MAKE_POLL_MS);
}

function notFinishedCore(rec: MakeRecord = record()): FakeCore {
  const core = new FakeCore();
  core.workspaces = { schema: "bunki.workspaces/v1", state: "ready", workspaces: [{ name: "tsuku", root: "/ws/tsuku" }] };
  core.makes = [makes(run()), makes(null, last(), [rec])];
  return core;
}

test("page: Retry posts web once, follows the retry, and on finished returns to the box with the workspace chosen", async (t) => {
  const core = notFinishedCore();
  await withBox(t, core, async (root) => {
    await toRecord(t);
    assert.ok(root.textContent.includes(UNREACHABLE), root.textContent);
    assert.equal(buttons(root, RETRY).length, 1, root.textContent);

    core.makes = [
      makes(run({ kind: "retry", repo: "web", listed: true, steps: [{ name: "clone", state: "running" }], repos: [api, { ...webFailed, state: "cloning", sentence: "", detail: "", reason: "" }] })),
      makes(null, last({ kind: "retry", repo: "web", result: "finished", reason: "", repos: [api, { name: "web", state: "cloned", reason: "", detail: "" }] }), []),
    ];
    core.workspaces = {
      schema: "bunki.workspaces/v1",
      state: "ready",
      workspaces: [
        { name: "tsuku", root: "/ws/tsuku" },
        { name: "acme", root: "/ws/acme" },
      ],
    };
    await click(button(root, RETRY));
    assert.deepEqual(core.changes(), ["POST /api/makes/0123456789abcdef/retry"]);
    assert.deepEqual(core.bodies, ['{"repo":"web"}']);
    assert.ok(root.textContent.includes("Retrying web in acme"), root.textContent);
    assert.ok(!root.textContent.includes(GO_ON), "no going on while the retry runs");

    await tick(t, MAKE_POLL_MS);
    assert.ok(root.textContent.includes("web cloning"), root.textContent);
    assert.ok(!root.textContent.includes(GO_ON), "no going on while the retry runs");

    await tick(t, MAKE_POLL_MS);
    assert.equal(selectedValue(byId(root, "new-task-workspace")), "/ws/acme", root.textContent);
    assert.ok(!root.textContent.includes("Not finished"), root.textContent);
    assert.deepEqual(core.changes(), ["POST /api/makes/0123456789abcdef/retry"], "the retry was asked for once");
  });
});

test("page: a retry the core refuses shows its sentence under web and keeps Retry", async (t) => {
  const core = notFinishedCore();
  core.retryAnswer = { result: "refused", reason: "record-unwritable", sentence: "bunki couldn't save its record of this workspace, so nothing was started.", detail: "" };
  await withBox(t, core, async (root) => {
    await toRecord(t);
    await click(button(root, RETRY));
    assert.ok(root.textContent.includes("bunki couldn't save its record of this workspace, so nothing was started."), root.textContent);
    assert.equal(buttons(root, RETRY).length, 1, root.textContent);
    assert.equal(core.count("POST /api/makes/0123456789abcdef/retry"), 1);
  });
});

test("page: a retry niwa refuses comes back to the record view with the refusal under web", async (t) => {
  const core = notFinishedCore();
  await withBox(t, core, async (root) => {
    await toRecord(t);
    const refused = record({ last: { result: "refused", reason: "repo-path-occupied", sentence: OCCUPIED, detail: "", repo: "web" } });
    core.makes = [makes(null, last({ kind: "retry", repo: "web", result: "refused", reason: "repo-path-occupied", sentence: OCCUPIED }), [refused])];
    await click(button(root, RETRY));
    await tick(t, MAKE_POLL_MS);
    assert.ok(root.textContent.includes(OCCUPIED), root.textContent);
    assert.equal(buttons(root, RETRY).length, 1, root.textContent);
    assert.ok(button(root, GO_ON), root.textContent);
  });
});

test("page: Go on without them returns to the box with the workspace chosen, marked, and a Retry that opens the same view", async (t) => {
  const core = notFinishedCore();
  await withBox(t, core, async (root) => {
    await toRecord(t);
    core.workspaces = unfinished;
    await click(button(root, GO_ON));
    const select = byId(root, "new-task-workspace");
    assert.equal(selectedValue(select), "/ws/acme", root.textContent);
    const chosen = select.options.find((o) => o.selected);
    assert.ok(chosen?.textContent.includes("Not finished"), chosen?.textContent);
    assert.ok(root.textContent.includes(CANT_START), root.textContent);
    assert.ok(root.textContent.includes("Not cloned: web"), root.textContent);
    const text = byId(root, "new-task-text");
    Reflect.set(text, "value", "do it");
    await act(async () => {
      text.dispatchEvent(new FakeEvent("input"));
    });
    await settle();
    assert.equal(button(root, "Start")?.hasAttribute("disabled"), true, "Start is disabled for a workspace not finished");
    assert.deepEqual(core.changes(), [], "going on changes nothing");

    await click(button(root, RETRY));
    assert.ok(root.textContent.includes(UNREACHABLE), root.textContent);
    assert.ok(button(root, GO_ON), root.textContent);
    assert.deepEqual(core.changes(), [], "opening the view changes nothing");
  });
});

test("page: dismiss asks first; cancel sends nothing; confirming sends one DELETE and returns to the box unmarked", async (t) => {
  const core = notFinishedCore();
  await withBox(t, core, async (root) => {
    await toRecord(t);
    await click(button(root, DISMISS));
    assert.ok(root.textContent.includes(DISMISS_CONFIRM), root.textContent);
    await click(button(root, CANCEL));
    assert.ok(!root.textContent.includes(DISMISS_CONFIRM), root.textContent);
    assert.deepEqual(core.changes(), [], "cancel sends nothing");

    core.workspaces = {
      schema: "bunki.workspaces/v1",
      state: "ready",
      workspaces: [
        { name: "tsuku", root: "/ws/tsuku" },
        { name: "acme", root: "/ws/acme" },
      ],
    };
    await click(button(root, DISMISS));
    await click(button(root, FORGET));
    assert.deepEqual(core.changes(), ["DELETE /api/makes/0123456789abcdef"]);
    const select = byId(root, "new-task-workspace");
    assert.equal(selectedValue(select), "/ws/acme", root.textContent);
    assert.ok(!root.textContent.includes("Not finished"), root.textContent);
    assert.ok(!root.textContent.includes(CANT_START), root.textContent);
  });
});

test("page: a dismiss the core refuses stays on the view with its sentence", async (t) => {
  const core = notFinishedCore();
  core.dismissAnswer = { result: "refused", reason: "already-making", sentence: "A workspace is being made already.", detail: "" };
  await withBox(t, core, async (root) => {
    await toRecord(t);
    await click(button(root, DISMISS));
    await click(button(root, FORGET));
    assert.equal(core.count("DELETE /api/makes/0123456789abcdef"), 1);
    assert.ok(root.textContent.includes("A workspace is being made already."), root.textContent);
    assert.ok(button(root, GO_ON), root.textContent);
  });
});
