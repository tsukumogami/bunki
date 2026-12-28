// The new-session form's GitHub notice: picking a kind of session that opens a
// pull request asks the desktop app's bridge once whether gh is signed in and
// shows what to do when it isn't, and Start asks again first. The form, and
// the whole page for what must not change, are rendered into the fake DOM (see
// dom.ts) against a fake core and a fake bridge; no gh is run here.
import { strict as assert } from "node:assert";
import { readFileSync } from "node:fs";
import { test } from "node:test";
import { act, type ReactElement } from "react";
import { readStylesheet, type CssNode } from "../scripts/css.mjs";
import type { Fetch } from "../src/api";
import { App } from "../src/App";
import { askGithub, GH_ADDRESS, GH_SIGN_IN, GITHUB_SENTENCES, START_ANYWAY, type GithubProblem } from "../src/GithubNotice";
import { NewTask, PLAIN } from "../src/NewTask";
import type { Bridge } from "../src/notify";
import { elements, FakeElement, FakeEvent, installDom } from "./dom";
import { withNeeds } from "./needsfake";

Reflect.set(globalThis, "IS_REACT_ACT_ENVIRONMENT", true);
const dom = installDom();
// React handles typing through input events only when the document has
// oninput; this file types into the form.
Reflect.set(dom.document, "oninput", null);
const { createRoot } = await import("react-dom/client");

const WS = "/ws/tools";
const BARE = "/ws/bare";
const LISTED = "shirabe:work-on";
const LISTED_TOO = "shirabe:scope";
const UNLISTED = "shirabe:explore";

function reply(status: number, body: unknown): Response {
  return new Response(JSON.stringify(body), { status, headers: { "Content-Type": "application/json" } });
}

// FakeCore answers what the page reads and records each start it's asked for.
class FakeCore {
  starts: { run_as: string; workspace: string }[] = [];

  readonly fetch: Fetch = async (input, init) => {
    if (init?.method === "POST" && input === "/api/tasks") {
      this.starts.push(JSON.parse(String(init.body)) as { run_as: string; workspace: string });
      return reply(200, { result: "started", id: `started-${this.starts.length}` });
    }
    if (input === "/api/tasks") {
      const tasks = [{ id: "t-a", name: "t-a", created: "2026-12-01T10:00:00Z", agent: "claude", workspace_root: WS, mark: "working" }];
      return reply(200, { schema: "bunki.task-list/v1", mode: "listing", problems: [], tasks });
    }
    if (input === "/api/workspaces") {
      const rows = [
        { name: "tools", root: WS, skills: true },
        { name: "bare", root: BARE, skills: false },
      ];
      return reply(200, { schema: "bunki.workspaces/v1", state: "ready", workspaces: rows });
    }
    if (input === "/api/run-as") {
      const options = [
        { ...PLAIN, opensPullRequest: false },
        { id: UNLISTED, label: UNLISTED, opensPullRequest: false },
        { id: LISTED_TOO, label: LISTED_TOO, opensPullRequest: true },
        { id: LISTED, label: LISTED, opensPullRequest: true },
      ];
      return reply(200, { schema: "bunki.run-as/v1", options });
    }
    if (input === "/api/makes") {
      return reply(200, { schema: "bunki.makes/v1", current: null, last: null, records: [] });
    }
    if (input.startsWith("/api/lineage?root=")) {
      return reply(200, { schema: "bunki.lineage/v1", workspace_root: WS, status: "ok", links: [] });
    }
    if (input === "/api/tasks/t-a/conversation?questions=1") {
      const items = [{ id: "u-1", kind: "prompt", time: "2026-12-01T10:00:00Z", text: "fix the parser" }];
      return reply(200, { schema: "bunki.conversation/v1", task: { id: "t-a", name: "t-a" }, status: "ok", items });
    }
    return reply(404, {});
  };
}

// FakeGithub is the bridge's side: it gives answer to each question, or holds
// each until the test answers it.
class FakeGithub {
  asked: number[] = [];
  held: ((answer: unknown) => void)[] = [];
  hold = false;
  constructor(public answer: unknown) {}

  githubSignIn(...args: unknown[]): Promise<unknown> {
    this.asked.push(args.length);
    if (this.hold) {
      return new Promise((resolve) => this.held.push(resolve));
    }
    return this.answer instanceof Error ? Promise.reject(this.answer) : Promise.resolve(this.answer);
  }
}

// whole is github as the app's whole bridge.
function whole(github: FakeGithub): Bridge {
  return {
    observe: () => {},
    listed: () => {},
    onSelect: () => () => {},
    notificationsOff: async () => false,
    onNotificationsOff: () => () => {},
    recheck: async () => {},
    githubSignIn: () => github.githubSignIn(),
  };
}

async function settle(): Promise<void> {
  await act(async () => {
    for (let i = 0; i < 20; i++) {
      await new Promise<void>((resolve) => setImmediate(resolve));
    }
  });
}

async function mounted(ui: ReactElement, body: (root: FakeElement) => Promise<void>): Promise<void> {
  const container = dom.document.createElement("div");
  dom.document.body.appendChild(container);
  const root = createRoot(container as unknown as Element);
  await act(async () => {
    root.render(ui);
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

async function dispatch(el: FakeElement | undefined, type: string): Promise<void> {
  assert.ok(el, "the control is there");
  await act(async () => {
    el.dispatchEvent(new FakeEvent(type));
  });
  await settle();
}

function byClass(root: FakeElement, name: string): FakeElement[] {
  return elements(root).filter((e) => e.hasClass(name));
}

function byId(root: FakeElement, id: string): FakeElement {
  const found = elements(root).find((e) => e.getAttribute("id") === id);
  assert.ok(found, `${id} is there`);
  return found;
}

// choose picks value in the select called id, as a person does.
async function choose(root: FakeElement, id: string, value: string): Promise<void> {
  const select = byId(root, id);
  assert.ok(select.options.some((o) => o.value === value), `${value} is offered`);
  Reflect.set(select, "value", value);
  await dispatch(select, "change");
  Reflect.deleteProperty(select, "value");
}

const pick = (root: FakeElement, kind: string): Promise<void> => choose(root, "new-task-run-as", kind);

async function write(root: FakeElement): Promise<void> {
  const text = byId(root, "new-task-text");
  Reflect.set(text, "value", "fix the login redirect");
  await dispatch(text, "input");
}

const formOf = (root: FakeElement): FakeElement | undefined => byClass(root, "new-task-form")[0];
const start = (root: FakeElement): Promise<void> => dispatch(formOf(root), "submit");

// notice is what the GitHub notice says and gives to copy, or null.
function notice(root: FakeElement): { says: string; copy: string[] } | null {
  const found = byClass(root, "github-notice");
  assert.ok(found.length <= 1, "one notice at most");
  const [one] = found;
  if (one === undefined) {
    return null;
  }
  assert.equal(one.getAttribute("role"), "status");
  const says = elements(one).find((e) => e.localName === "p")?.textContent ?? "";
  assert.ok(one.textContent.includes(START_ANYWAY));
  return { says, copy: byClass(one, "github-fix").map((e) => e.textContent) };
}

function want(problem: GithubProblem): { says: string; copy: string[] } {
  return { says: GITHUB_SENTENCES[problem], copy: problem === "gh-missing" ? [GH_ADDRESS, GH_SIGN_IN] : [GH_SIGN_IN] };
}

for (const problem of ["gh-missing", "not-signed-in", "unknown"] as const) {
  test(`picking a kind that opens a pull request asks once and shows the notice for ${problem}`, async () => {
    const core = new FakeCore();
    const github = new FakeGithub(problem);
    await mounted(<NewTask fetchFn={core.fetch} bridge={github} />, async (root) => {
      assert.deepEqual(github.asked, [], "a plain request asks nothing");
      await pick(root, LISTED);
      assert.deepEqual(github.asked, [0], "asked once, with no argument");
      assert.deepEqual(notice(root), want(problem));
      await write(root);
      assert.equal(github.asked.length, 1, "typing asks nothing");
      // The notice for this case shows already, so Start isn't held.
      await start(root);
      assert.equal(github.asked.length, 2, "Start asks again");
      assert.deepEqual(core.starts.map((s) => s.run_as), [LISTED]);
    });
  });
}

test("the notices name the address and the sign-in command", () => {
  assert.equal(GH_ADDRESS, "cli.github.com");
  assert.equal(GH_SIGN_IN, "gh auth login");
  assert.match(GITHUB_SENTENCES["gh-missing"], /isn't installed/);
  assert.match(GITHUB_SENTENCES["not-signed-in"], /isn't signed in/);
  assert.match(GITHUB_SENTENCES.unknown, /couldn't tell/);
});

test("the notice's commands and address are text a person can select", () => {
  const sheet = readStylesheet(readFileSync("src/styles.css", "utf8"), "styles.css");
  const found: string[] = [];
  const walk = (nodes: CssNode[]): void => {
    for (const n of nodes) {
      if (n.type === "rule" && n.selectors.includes(".github-fix")) {
        found.push(...n.declarations.filter((d) => d.property === "user-select").map((d) => d.value));
      }
    }
  };
  walk(sheet);
  assert.deepEqual(found, ["text"]);
});

test("a signed-in gh shows nothing and the start goes out on the first press", async () => {
  const core = new FakeCore();
  const github = new FakeGithub("signed-in");
  await mounted(<NewTask fetchFn={core.fetch} bridge={github} />, async (root) => {
    await pick(root, LISTED);
    assert.equal(notice(root), null);
    await write(root);
    await start(root);
    assert.equal(github.asked.length, 2);
    assert.equal(core.starts.length, 1);
    assert.equal(notice(root), null);
  });
});

test("a sign-in made between the pick and Start clears the notice and starts", async () => {
  const core = new FakeCore();
  const github = new FakeGithub("not-signed-in");
  await mounted(<NewTask fetchFn={core.fetch} bridge={github} />, async (root) => {
    await pick(root, LISTED);
    await write(root);
    assert.deepEqual(notice(root), want("not-signed-in"));
    github.answer = "signed-in";
    await start(root);
    assert.equal(notice(root), null);
    assert.equal(core.starts.length, 1);
  });
});

test("a first press that finds a new case only shows its notice, keeping the request, and the next press starts", async () => {
  const core = new FakeCore();
  const github = new FakeGithub("signed-in");
  await mounted(<NewTask fetchFn={core.fetch} bridge={github} />, async (root) => {
    await pick(root, LISTED);
    await write(root);
    github.answer = "not-signed-in";
    await start(root);
    assert.deepEqual(core.starts, [], "nothing is posted");
    assert.deepEqual(notice(root), want("not-signed-in"));
    assert.equal(Reflect.get(byId(root, "new-task-text"), "value"), "fix the login redirect");
    assert.equal(byId(root, "new-task-text").hasAttribute("disabled"), false, "the form is open again");
    // Another case isn't the one that was showing, so it shows first too.
    github.answer = "gh-missing";
    await start(root);
    assert.deepEqual(core.starts, []);
    assert.deepEqual(notice(root), want("gh-missing"));
    await start(root);
    assert.equal(core.starts.length, 1);
  });
});

test("the form can't be submitted twice while Start's check runs", async () => {
  const core = new FakeCore();
  const github = new FakeGithub("signed-in");
  await mounted(<NewTask fetchFn={core.fetch} bridge={github} />, async (root) => {
    await pick(root, LISTED);
    await write(root);
    github.hold = true;
    // Two in one go, before the form is drawn again, then one more after.
    await act(async () => {
      formOf(root)?.dispatchEvent(new FakeEvent("submit"));
      formOf(root)?.dispatchEvent(new FakeEvent("submit"));
    });
    await settle();
    await start(root);
    assert.equal(github.asked.length, 2, "the pick's and one for Start");
    assert.ok(byId(root, "new-task-run-as").hasAttribute("disabled"));
    assert.deepEqual(core.starts, []);
    await act(async () => github.held[0]?.("signed-in"));
    await settle();
    assert.equal(core.starts.length, 1);
  });
});

test("a kind that isn't listed asks nothing, clears the notice and starts as before", async () => {
  const core = new FakeCore();
  const github = new FakeGithub("not-signed-in");
  await mounted(<NewTask fetchFn={core.fetch} bridge={github} />, async (root) => {
    await pick(root, UNLISTED);
    assert.deepEqual(github.asked, []);
    await pick(root, LISTED);
    assert.notEqual(notice(root), null);
    for (const kind of [UNLISTED, PLAIN.id]) {
      await pick(root, LISTED);
      const asked: number = github.asked.length;
      await pick(root, kind);
      assert.equal(notice(root), null, kind);
      assert.equal(github.asked.length, asked, kind);
    }
    const before = github.asked.length;
    await write(root);
    await start(root);
    assert.equal(github.asked.length, before);
    assert.deepEqual(core.starts.map((s) => s.run_as), [PLAIN.id]);
  });
});

test("a workspace that offers only a plain request clears the notice and asks nothing", async () => {
  const core = new FakeCore();
  const github = new FakeGithub("not-signed-in");
  await mounted(<NewTask fetchFn={core.fetch} bridge={github} />, async (root) => {
    await pick(root, LISTED);
    assert.notEqual(notice(root), null);
    await choose(root, "new-task-workspace", BARE);
    assert.equal(notice(root), null);
    assert.equal(github.asked.length, 1);
    await write(root);
    await start(root);
    assert.equal(github.asked.length, 1);
    assert.deepEqual(core.starts.map((s) => [s.run_as, s.workspace]), [[PLAIN.id, BARE]]);
  });
});

test("a late answer, after the person picked another kind, changes nothing", async () => {
  const core = new FakeCore();
  const github = new FakeGithub("signed-in");
  github.hold = true;
  await mounted(<NewTask fetchFn={core.fetch} bridge={github} />, async (root) => {
    await pick(root, LISTED);
    await pick(root, PLAIN.id);
    await act(async () => github.held[0]?.("gh-missing"));
    await settle();
    assert.equal(notice(root), null);

    // Picked, left and picked again: only the last question's answer counts.
    await pick(root, LISTED);
    await pick(root, LISTED_TOO);
    await act(async () => github.held[2]?.("not-signed-in"));
    await settle();
    assert.deepEqual(notice(root), want("not-signed-in"));
    await act(async () => github.held[1]?.("gh-missing"));
    await settle();
    assert.deepEqual(notice(root), want("not-signed-in"));
  });
});

test("a call that rejects, or answers a word the page doesn't know, is one bunki couldn't tell about", async () => {
  const core = new FakeCore();
  const github = new FakeGithub(new Error("not bunki-core's page"));
  await mounted(<NewTask fetchFn={core.fetch} bridge={github} />, async (root) => {
    await pick(root, LISTED);
    assert.deepEqual(notice(root), want("unknown"));
    assert.ok(!root.textContent.includes("not bunki-core's page"));
  });
  for (const answer of [undefined, null, 0, "ok", "", ["signed-in"], { answer: "signed-in" }]) {
    assert.equal(await askGithub(new FakeGithub(answer)), "unknown", JSON.stringify(answer));
  }
  const throws = {
    githubSignIn: (): Promise<unknown> => {
      throw new Error("no");
    },
  };
  assert.equal(await askGithub(throws), "unknown");
});

test("a page with no bridge shows no notice and starts at once", async () => {
  const core = new FakeCore();
  await mounted(<NewTask fetchFn={core.fetch} />, async (root) => {
    await pick(root, LISTED);
    assert.equal(notice(root), null);
    await write(root);
    await start(root);
    assert.deepEqual(core.starts.map((s) => s.run_as), [LISTED]);
    assert.equal(notice(root), null);
  });
});

// rail and conversation are what the page draws of each with the form's notice
// in the given state.
async function drawn(answer: string): Promise<{ noticed: boolean; rail: string; conversation: string }> {
  const out = { noticed: false, rail: "", conversation: "" };
  const core = new FakeCore();
  await mounted(<App fetchFn={withNeeds(core.fetch)} bridge={whole(new FakeGithub(answer))} />, async (root) => {
    await dispatch(byClass(root, "rail-new")[0], "click");
    await pick(root, LISTED);
    out.noticed = notice(root) !== null;
    out.rail = byClass(root, "tasks").map(outline).join("");
    // The form stays mounted under the conversation, its notice with it.
    await dispatch(elements(root).find((e) => e.localName === "button" && e.hasClass("task")), "click");
    assert.equal(notice(root) !== null, out.noticed);
    out.conversation = byClass(root, "conversation").map(outline).join("");
  });
  return out;
}

// outline is an element's tags, classes and text, down through its children.
function outline(root: FakeElement): string {
  return [root, ...elements(root)].map((e) => `${e.localName}.${e.getAttribute("class") ?? ""}:${e.textContent}`).join("\n");
}

test("the session list and an open conversation are the same with the notice as without it", async (t) => {
  t.mock.timers.enable({ apis: ["setInterval"] });
  const without = await drawn("signed-in");
  const withNotice = await drawn("not-signed-in");
  assert.deepEqual([without.noticed, withNotice.noticed], [false, true]);
  assert.match(without.rail, /t-a/);
  assert.match(without.conversation, /fix the parser/);
  assert.equal(withNotice.rail, without.rail);
  assert.equal(withNotice.conversation, without.conversation);
});
