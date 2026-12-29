// Making a workspace from the new-task box: the requests, the form and its
// kept fields, the progress view, and the whole flow in the fake DOM (see
// dom.ts) with node:test's mocked setInterval standing in for the 1-second
// poll.
import { strict as assert } from "node:assert";
import { test, type TestContext } from "node:test";
import { act } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { getMakes, MAKE_POLL_MS, startMake, UNREADABLE_MAKE, type Fetch } from "../src/api";
import { afterMake, canMake, EMPTY_FIELDS, MakeFormView, MakeNoticeView, MAKING, repoLines, TRUST_LABEL, trusts, type MakeFields } from "../src/MakeForm";
import { CLEANING_SENTENCE, MakeView, STARTING_SENTENCE, stepLabel } from "../src/MakeView";
import { afterMakeEnded, madeWorkspace, NewTask, NOT_FINISHED, UNREADABLE_END } from "../src/NewTask";
import type { MakeLast, MakeRecord, MakeRun, Makes, Workspaces } from "../src/types";
import { elements, FakeElement, FakeEvent, installDom, selectedValue } from "./dom";

Reflect.set(globalThis, "IS_REACT_ACT_ENVIRONMENT", true);
const dom = installDom();
// React handles typing through input events only when the document has
// oninput; the flow below types into the make form.
Reflect.set(dom.document, "oninput", null);
const { createRoot } = await import("react-dom/client");

function reply(status: number, body: unknown): Response {
  return new Response(JSON.stringify(body), { status, headers: { "Content-Type": "application/json" } });
}

const fields: MakeFields = { name: "acme", repos: "host/acme/api.git\n\nhost/acme/web.git\n", folder: "/ws/acme" };

function run(extra: Partial<MakeRun> = {}): MakeRun {
  return { id: "m1", kind: "make", name: "acme", folder: "/ws/acme", listed: false, steps: [], repos: [], ...extra };
}

function last(extra: Partial<MakeLast> = {}): MakeLast {
  return { id: "m1", result: "finished", reason: "", sentence: "", detail: "", name: "acme", folder: "/ws/acme", repos: [], ...extra };
}

function makes(current: MakeRun | null, l: MakeLast | null = null): Makes {
  return { schema: "bunki.makes/v1", current, last: l };
}

test("getMakes reads the document by schema", async () => {
  const doc = makes(run());
  const paths: string[] = [];
  assert.deepEqual(
    await getMakes(async (input) => {
      paths.push(input);
      return reply(200, doc);
    }),
    { ok: true, value: doc },
  );
  assert.deepEqual(paths, ["/api/makes"]);
  assert.deepEqual(await getMakes(async () => reply(200, { schema: "bunki.workspaces/v1" })), { ok: false, reason: "failed" });
});

test("startMake posts the exact body and reads every answer", async () => {
  const asked: { path: string; method: string; body: string }[] = [];
  const req = { name: "acme", folder: "/ws/acme", repos: ["host/acme/api.git", "name=web,group=g,url=host/acme/web.git"], trust: true };
  const started = await startMake(async (input, init) => {
    asked.push({ path: input, method: init?.method ?? "", body: String(init?.body) });
    return reply(200, { result: "started", id: "m1" });
  }, req);
  assert.deepEqual(started, { result: "started", id: "m1" });
  assert.deepEqual(asked, [
    {
      path: "/api/makes",
      method: "POST",
      body: '{"name":"acme","folder":"/ws/acme","repos":["host/acme/api.git","name=web,group=g,url=host/acme/web.git"],"trust":true}',
    },
  ]);
  assert.deepEqual(
    await startMake(async () => reply(200, { result: "refused", reason: "busy", sentence: "S", detail: "D" }), req),
    { result: "refused", reason: "busy", sentence: "S", detail: "D" },
  );
  assert.deepEqual(
    await startMake(async () => reply(200, { result: "refused", reason: "busy", sentence: "S" }), req),
    { result: "refused", reason: "busy", sentence: "S", detail: "" },
  );
  assert.deepEqual(await startMake(async () => reply(403, { reason: "credential-refused" }), req), { result: "credential" });
  assert.deepEqual(await startMake(async () => reply(403, { reason: "origin-refused" }), req), { result: "not-sent" });
  assert.deepEqual(await startMake(async () => reply(400, { reason: "bad-request", field: "name", detail: "x" }), req), {
    result: "not-sent",
  });
  assert.deepEqual(await startMake(async () => reply(400, { reason: "bad-request" }), req), { result: "not-sent" });
  assert.deepEqual(await startMake(async () => reply(400, { reason: "bad-request", field: "folder", sentence: "F" }), req), {
    result: "field",
    field: "folder",
    line: null,
    sentence: "F",
  });
  assert.deepEqual(await startMake(async () => reply(400, { reason: "bad-request", field: "repos", line: 1, sentence: "L" }), req), {
    result: "field",
    field: "repos",
    line: 1,
    sentence: "L",
  });
  assert.deepEqual(await startMake(async () => reply(400, { reason: "bad-request", field: "other", sentence: "S" }), req), {
    result: "not-sent",
  });
  assert.deepEqual(
    await startMake(async () => {
      throw new TypeError("fetch failed");
    }, req),
    { result: "unreadable", sentence: UNREADABLE_MAKE },
  );
  assert.deepEqual(await startMake(async () => reply(200, { result: "odd" }), req), { result: "unreadable", sentence: UNREADABLE_MAKE });
});

test("repoLines trims lines and drops empty ones; canMake is off only while asking or lost", () => {
  assert.deepEqual(repoLines(fields.repos), ["host/acme/api.git", "host/acme/web.git"]);
  assert.deepEqual(repoLines("\n \n"), []);
  assert.deepEqual(repoLines("  host/acme/api.git \r\n\thost/acme/web.git\n"), ["host/acme/api.git", "host/acme/web.git"]);
  assert.equal(canMake(false), true);
  assert.equal(canMake(true), false);
  assert.equal(canMake(false, true), false);
});

test("afterMake keeps the fields on every answer", () => {
  assert.deepEqual(afterMake(fields, { result: "started", id: "m1" }), { fields, notice: null });
  assert.deepEqual(afterMake(fields, { result: "refused", reason: "folder-not-empty", sentence: "S", detail: "D" }), {
    fields,
    notice: { kind: "refused", sentence: "S", detail: "D" },
  });
  assert.deepEqual(afterMake(fields, { result: "refused", reason: "new-word", sentence: "", detail: "" }), {
    fields,
    notice: { kind: "refused", sentence: "niwa refused this request (reason: `new-word`).", detail: "" },
  });
  assert.deepEqual(afterMake(fields, { result: "unreadable", sentence: UNREADABLE_MAKE }), {
    fields,
    notice: { kind: "unreadable", sentence: UNREADABLE_MAKE },
  });
  assert.deepEqual(afterMake(fields, { result: "not-sent" }), { fields, notice: { kind: "not-sent" } });
  assert.equal(afterMake(fields, { result: "credential" }), null);
});

test("a make's end chooses where the box goes", () => {
  assert.deepEqual(afterMakeEnded(last()), { mode: "task", notice: null });
  assert.deepEqual(afterMakeEnded(null), { mode: "task", notice: null });
  assert.deepEqual(afterMakeEnded(last({ result: "refused", reason: "folder-not-empty", sentence: "S", detail: "D" })), {
    mode: "make-form",
    notice: { kind: "refused", sentence: "S", detail: "D" },
  });
  assert.deepEqual(afterMakeEnded(last({ result: "unreadable", sentence: "S" })), {
    mode: "task",
    notice: { kind: "unreadable", sentence: "S" },
  });
  assert.deepEqual(afterMakeEnded(last({ result: "unreadable" })), {
    mode: "task",
    notice: { kind: "unreadable", sentence: UNREADABLE_END },
  });
  const web = { name: "web", state: "failed", reason: "clone-failed", detail: "no such repository" };
  const repos = [{ name: "api", state: "cloned", reason: "", detail: "" }, web];
  assert.deepEqual(afterMakeEnded(last({ result: "not-finished", reason: "not-cloned", sentence: "S", repos })), {
    mode: "task",
    notice: { kind: "not-finished", sentence: "S", repos: [web] },
  });
  assert.deepEqual(afterMakeEnded(last({ result: "not-finished", repos })), {
    mode: "task",
    notice: { kind: "not-finished", sentence: NOT_FINISHED, repos: [web] },
  });
  const rows = [
    { name: "acme", root: "/private/ws/acme" },
    { name: "other", root: "/ws/acme" },
  ];
  assert.equal(madeWorkspace(rows, last())?.root, "/ws/acme", "the folder wins");
  assert.equal(madeWorkspace(rows.slice(0, 1), last())?.root, "/private/ws/acme", "then the name");
  assert.equal(madeWorkspace([], last()), undefined);
});

test("with no steps yet the view shows only the Starting sentence", () => {
  const html = renderToStaticMarkup(<MakeView run={run()} />);
  assert.ok(html.includes(STARTING_SENTENCE), html);
  assert.ok(html.includes("Making acme") && html.includes("/ws/acme"), html);
  assert.ok(!html.includes("make-repo"), html);
});

test("a run bunki has stopped says niwa is cleaning up, and offers no retry", () => {
  const steps = [{ name: "clone", state: "running" }];
  const repos = [{ name: "api", state: "failed", reason: "clone-failed", detail: "" }];
  for (const extra of [{ steps, repos }, {}]) {
    const html = renderToStaticMarkup(<MakeView run={run({ ...extra, cleaning: true })} />);
    assert.ok(html.includes(CLEANING_SENTENCE), html);
    assert.ok(!html.includes(STARTING_SENTENCE) && !html.includes("<button"), html);
  }
  assert.ok(!renderToStaticMarkup(<MakeView run={run({ steps, repos })} />).includes(CLEANING_SENTENCE));
});

test("the view shows each step and repository with its state, as text", () => {
  const html = renderToStaticMarkup(
    <MakeView
      run={run({
        steps: [
          { name: "config", state: "done" },
          { name: "register", state: "done" },
          { name: "clone", state: "running" },
          { name: "later-word", state: "running" },
        ],
        repos: [
          { name: "api", state: "cloned", reason: "", detail: "" },
          { name: "web", state: "cloning", reason: "", detail: "" },
          { name: "docs", state: "waiting", reason: "", detail: "" },
          { name: "ops", state: "failed", reason: "unreachable", detail: "<img src=x>" },
        ],
      })}
    />,
  );
  assert.ok(!html.includes(STARTING_SENTENCE), html);
  for (const text of [
    "Writing the configuration",
    "Registering the workspace",
    "Cloning the repositories",
    "later-word",
    ">api<",
    ">cloned<",
    ">cloning<",
    ">waiting<",
    ">failed<",
  ]) {
    assert.ok(html.includes(text), text);
  }
  assert.ok(html.includes("&lt;img src=x&gt;") && !html.includes("<img"), html);
  assert.equal(stepLabel("content"), "Installing content");
  assert.equal(stepLabel("toString"), "toString");
});

test("the form shows its fields, the kept values and a refusal with its detail as text", () => {
  const html = renderToStaticMarkup(
    <MakeFormView
      fields={fields}
      making={false}
      notice={{ kind: "refused", sentence: "This folder isn't empty.", detail: "<b>/ws/acme</b>" }}
      onChange={() => {}}
      onBack={() => {}}
      onSubmit={() => {}}
    />,
  );
  for (const id of ["make-name", "make-repos", "make-folder"]) {
    assert.match(html, new RegExp(`id="${id}"`), id);
  }
  assert.ok(html.includes('value="acme"') && html.includes('value="/ws/acme"'), html);
  assert.ok(html.includes("host/acme/web.git"), html);
  assert.ok(html.includes("This folder isn&#x27;t empty."), html);
  assert.ok(html.includes("&lt;b&gt;/ws/acme&lt;/b&gt;") && !html.includes("<b>"), html);
  assert.ok(html.includes(">Make</button>") && html.includes(">Back</button>"), html);
  const busy = renderToStaticMarkup(
    <MakeFormView fields={fields} making={true} notice={null} onChange={() => {}} onBack={() => {}} onSubmit={() => {}} />,
  );
  assert.ok(busy.includes(MAKING), busy);
  assert.match(busy, /<button type="submit"[^>]* disabled="">/);
});

// FakeCore answers the box's reads from scripted /api/makes documents, the
// last one repeating, and records every request.
class FakeCore {
  calls: string[] = [];
  bodies: string[] = [];
  makes: Makes[] = [];
  workspaces: Workspaces = { schema: "bunki.workspaces/v1", state: "none", sentence: "No workspaces yet.", workspaces: [] };
  post: unknown = { result: "started", id: "m1" };

  readonly fetch: Fetch = async (input, init) => {
    const method = init?.method ?? "GET";
    this.calls.push(`${method} ${input}`);
    if (method === "POST" && input === "/api/makes") {
      this.bodies.push(String(init?.body));
      return reply(200, this.post);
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

async function dispatch(el: FakeElement, type: string): Promise<void> {
  await act(async () => {
    el.dispatchEvent(new FakeEvent(type));
  });
  await settle();
}

function byId(root: FakeElement, id: string): FakeElement {
  const el = elements(root).find((e) => e.getAttribute("id") === id);
  assert.ok(el, `#${id} in ${root.textContent}`);
  return el;
}

function button(root: FakeElement, text: string): FakeElement | undefined {
  return elements(root).find((e) => e.localName === "button" && e.textContent === text);
}

async function type(el: FakeElement, text: string): Promise<void> {
  Reflect.set(el, "value", text);
  await dispatch(el, "input");
}

function states(root: FakeElement): string[] {
  return elements(root)
    .filter((e) => e.hasClass("make-step") || e.hasClass("make-repo"))
    .map((e) => e.textContent);
}

test("page: opened mid-make, the box follows it every second and comes back with the new workspace chosen", async (t) => {
  const core = new FakeCore();
  core.makes = [
    makes(run()),
    makes(run({ steps: [{ name: "config", state: "running" }] })),
    makes(
      run({
        steps: [
          { name: "config", state: "done" },
          { name: "register", state: "done" },
          { name: "clone", state: "running" },
        ],
        repos: [
          { name: "api", state: "cloning", reason: "", detail: "" },
          { name: "web", state: "waiting", reason: "", detail: "" },
        ],
      }),
    ),
    makes(null, last()),
  ];
  core.workspaces = {
    schema: "bunki.workspaces/v1",
    state: "ready",
    workspaces: [{ name: "tsuku", root: "/ws/tsuku" }],
  };
  await withBox(t, core, async (root) => {
    assert.ok(root.textContent.includes(STARTING_SENTENCE), root.textContent);
    assert.deepEqual(states(root), [], "no rows before niwa's first line");
    assert.equal(core.count("GET /api/makes"), 1);

    core.workspaces = {
      schema: "bunki.workspaces/v1",
      state: "ready",
      workspaces: [
        { name: "tsuku", root: "/ws/tsuku" },
        { name: "acme", root: "/ws/acme" },
      ],
    };
    await tick(t, MAKE_POLL_MS);
    assert.equal(core.count("GET /api/makes"), 2);
    assert.deepEqual(states(root), ["Writing the configuration running"]);

    await tick(t, MAKE_POLL_MS);
    assert.equal(core.count("GET /api/makes"), 3);
    assert.deepEqual(states(root), [
      "Writing the configuration done",
      "Registering the workspace done",
      "Cloning the repositories running",
      "api cloning",
      "web waiting",
    ]);

    await tick(t, MAKE_POLL_MS);
    assert.equal(core.count("GET /api/makes"), 4);
    assert.equal(core.count("GET /api/workspaces"), 2, "the workspaces are read again");
    assert.equal(selectedValue(byId(root, "new-task-workspace")), "/ws/acme", root.textContent);
    assert.ok(!root.textContent.includes(STARTING_SENTENCE));

    await tick(t, MAKE_POLL_MS * 3);
    assert.equal(core.count("GET /api/makes"), 4, "polling stopped");
  });
});

test("page: Make a workspace shows the form, Make posts once, and a refusal comes back to the form with the fields kept", async (t) => {
  const core = new FakeCore();
  core.makes = [makes(null)];
  await withBox(t, core, async (root) => {
    assert.ok(root.textContent.includes("No workspaces yet."), root.textContent);
    const open = button(root, "Make a workspace");
    assert.ok(open, root.textContent);
    await dispatch(open, "click");
    await type(byId(root, "make-name"), "acme");
    await type(byId(root, "make-repos"), "host/acme/api.git\nhost/acme/web.git");
    await type(byId(root, "make-folder"), "/ws/acme");
    assert.equal(button(root, "Make")?.hasAttribute("disabled"), false, root.textContent);

    core.makes = [makes(run()), makes(null, last({ result: "refused", reason: "folder-not-empty", sentence: "That folder isn't empty.", detail: "<i>x</i>" }))];
    const form = elements(root).find((e) => e.localName === "form");
    assert.ok(form);
    await dispatch(form, "submit");
    assert.equal(core.count("POST /api/makes"), 1);
    assert.deepEqual(core.bodies, ['{"name":"acme","folder":"/ws/acme","repos":["host/acme/api.git","host/acme/web.git"],"trust":true}']);
    assert.ok(root.textContent.includes(STARTING_SENTENCE), root.textContent);

    await tick(t, MAKE_POLL_MS);
    assert.ok(root.textContent.includes(STARTING_SENTENCE), root.textContent);
    await tick(t, MAKE_POLL_MS);
    assert.ok(root.textContent.includes("That folder isn't empty."), root.textContent);
    assert.ok(root.textContent.includes("<i>x</i>"), "the detail is text");
    assert.equal(Reflect.get(byId(root, "make-name"), "value"), "acme");
    assert.equal(Reflect.get(byId(root, "make-folder"), "value"), "/ws/acme");
    assert.equal(core.count("POST /api/makes"), 1, "nothing is asked again");

    const back = button(root, "Back");
    assert.ok(back);
    await dispatch(back, "click");
    assert.ok(button(root, "Make a workspace"), root.textContent);
  });
});

test("page: a make that doesn't finish shows its record: the repositories, the sentence and Retry for the one not cloned", async (t) => {
  const core = new FakeCore();
  const repos = [
    { name: "api", state: "cloned", reason: "", detail: "" },
    { name: "web", state: "failed", reason: "clone-failed", detail: "no such repository" },
  ];
  const record: MakeRecord = {
    id: "m1",
    name: "acme",
    folder: "/ws/acme",
    listed: true,
    repos,
    running: "",
    retry_repo: "",
    no_retry: "",
    no_retry_sentence: "",
    last: null,
  };
  core.makes = [
    makes(run()),
    { ...makes(null, last({ result: "not-finished", reason: "not-cloned", sentence: NOT_FINISHED, repos })), records: [record] },
  ];
  await withBox(t, core, async (root) => {
    assert.ok(root.textContent.includes(STARTING_SENTENCE), root.textContent);
    await tick(t, MAKE_POLL_MS);
    assert.ok(root.textContent.includes(NOT_FINISHED), root.textContent);
    assert.ok(root.textContent.includes("web failed"), root.textContent);
    assert.ok(root.textContent.includes("no such repository"), root.textContent);
    assert.ok(root.textContent.includes("api cloned"), root.textContent);
    assert.equal(elements(root).filter((e) => e.localName === "button" && e.textContent === "Retry").length, 1, root.textContent);
    assert.ok(button(root, "Go on without them"), root.textContent);
    assert.equal(button(root, "Make a workspace"), undefined, root.textContent);
  });
});

test("the make form's trust box is ticked by default and says what trusting means before Make", () => {
  const html = renderToStaticMarkup(<MakeFormView fields={EMPTY_FIELDS} making={false} notice={null} onChange={() => {}} onBack={() => {}} onSubmit={() => {}} />);
  assert.ok(html.includes('id="make-trust"') && html.includes('checked=""'), html);
  assert.ok(html.includes(TRUST_LABEL), html);
  assert.ok(html.includes('aria-describedby="make-trust-help"'), html);
  assert.ok(html.includes("[claude] trust_instances = true") && html.includes("No other workspace is changed."), html);
  const unticked = renderToStaticMarkup(
    <MakeFormView fields={{ ...fields, trust: false }} making={false} notice={null} onChange={() => {}} onBack={() => {}} onSubmit={() => {}} />,
  );
  assert.ok(unticked.includes('id="make-trust"') && !unticked.includes('checked=""'), unticked);
  // Fields kept from before the box existed read as ticked.
  assert.equal(trusts(fields), true);
  assert.equal(trusts({ ...fields, trust: false }), false);
});

test("a finished make that was asked to trust says what bunki did; one that wasn't says nothing", () => {
  assert.deepEqual(afterMakeEnded(last()), { mode: "task", notice: null });
  assert.deepEqual(afterMakeEnded(last({ trust: "added", trust_sentence: "Added." })), {
    mode: "task",
    notice: { kind: "made", trust: "added", sentence: "Added." },
  });
  const failed = renderToStaticMarkup(<MakeNoticeView notice={{ kind: "made", trust: "failed", sentence: "Couldn't." }} />);
  assert.ok(failed.includes('role="alert"') && failed.includes("Couldn&#x27;t."), failed);
  const added = renderToStaticMarkup(<MakeNoticeView notice={{ kind: "made", trust: "added", sentence: "Added." }} />);
  assert.ok(added.includes('role="status"') && added.includes("Added."), added);
});

test("page: unticking the trust box sends trust false, and a finished make shows what bunki did to the config", async (t) => {
  const core = new FakeCore();
  core.makes = [makes(null)];
  await withBox(t, core, async (root) => {
    await dispatch(button(root, "Make a workspace") as FakeElement, "click");
    await type(byId(root, "make-name"), "acme");
    await type(byId(root, "make-repos"), "host/acme/api.git");
    await type(byId(root, "make-folder"), "/ws/acme");
    const box = byId(root, "make-trust");
    assert.equal(Reflect.get(box, "checked"), true);
    Reflect.set(box, "checked", false);
    await dispatch(box, "click");
    assert.equal(Reflect.get(byId(root, "make-trust"), "checked"), false);

    core.makes = [makes(run()), makes(null, last({ trust: "failed", trust_sentence: "bunki couldn't turn on trust." }))];
    core.workspaces = { schema: "bunki.workspaces/v1", state: "ready", sentence: "", workspaces: [{ name: "acme", root: "/ws/acme" }] };
    const form = elements(root).find((e) => e.localName === "form");
    assert.ok(form);
    await dispatch(form, "submit");
    assert.deepEqual(core.bodies, ['{"name":"acme","folder":"/ws/acme","repos":["host/acme/api.git"],"trust":false}']);
    await tick(t, MAKE_POLL_MS);
    await tick(t, MAKE_POLL_MS);
    assert.ok(root.textContent.includes("bunki couldn't turn on trust."), root.textContent);
    assert.equal(selectedValue(byId(root, "new-task-workspace")), "/ws/acme");
  });
});
