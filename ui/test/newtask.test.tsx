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
  NewTask,
  NewTaskView,
  NOT_READ,
  PLAIN,
  runAsOptions,
  StartNoticeView,
  STARTING,
  type Form,
  type StartNotice,
} from "../src/NewTask";
import type { RunAs, Workspaces } from "../src/types";
import { installDom } from "./dom";

Reflect.set(globalThis, "IS_REACT_ACT_ENVIRONMENT", true);
const dom = installDom();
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

test("Start is off without a workspace, for an empty request and while starting", () => {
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
  assert.match(html, /<button type="submit" disabled="">/);
});

test("without a ready niwa or a workspace, the box says why and offers nothing to start", () => {
  // Only niwa with no workspace yet still offers to make one.
  const cases: [Workspaces | "failed", string, boolean][] = [
    [{ schema: "bunki.workspaces/v1", state: "none", sentence: "niwa has no workspace on this machine yet.", workspaces: [] }, "niwa has no workspace on this machine yet.", true],
    [{ schema: "bunki.workspaces/v1", state: "missing", sentence: "bunki can't find niwa.", workspaces: [] }, "bunki can&#x27;t find niwa.", false],
    [{ schema: "bunki.workspaces/v1", state: "too-old", sentence: "bunki needs niwa v0.49.0 or later.", workspaces: [] }, "bunki needs niwa v0.49.0 or later.", false],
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
      return reply(200, { schema: "bunki.workspaces/v1", state: "too-old", sentence: "bunki needs niwa v0.49.0 or later.", workspaces: [] });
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
  assert.ok(container.textContent.includes("bunki needs niwa v0.49.0 or later."), container.textContent);
  assert.deepEqual(paths.sort(), ["/api/makes", "/api/run-as", "/api/workspaces"]);
  assert.ok(!container.textContent.includes("Make a workspace"), "too old a niwa offers no make");
  await act(() => root.unmount());
});
