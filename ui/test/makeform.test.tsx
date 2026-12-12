// The make form's own checks: the folder that follows the name until the
// person edits it, each field's sentence next to that field before anything
// is sent, bunki-core's answer for a field placed next to it, and a niwa
// refusal shown under the form with the fields kept.
import { strict as assert } from "node:assert";
import { test } from "node:test";
import { act } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import type { Fetch } from "../src/api";
import {
  checkFields,
  coreErrors,
  EMPTY_FIELDS,
  FOLDER_ABS,
  followFolder,
  hasErrors,
  MakeFormView,
  NAME_EMPTY,
  NAME_RULE,
  NO_ERRORS,
  REPO_COUNT,
  REPO_LINE,
  withName,
  withParent,
  type MakeFields,
} from "../src/MakeForm";
import { NewTask } from "../src/NewTask";
import type { Makes } from "../src/types";
import { elements, FakeElement, FakeEvent, installDom } from "./dom";

Reflect.set(globalThis, "IS_REACT_ACT_ENVIRONMENT", true);
const dom = installDom();
Reflect.set(dom.document, "oninput", null);
const { createRoot } = await import("react-dom/client");

function reply(status: number, body: unknown): Response {
  return new Response(JSON.stringify(body), { status, headers: { "Content-Type": "application/json" } });
}

const good: MakeFields = { name: "acme", repos: "host/acme/api.git\nhost/acme/web.git", folder: "/ws/acme" };

test("the folder follows the name from the default parent until the person edits it", () => {
  assert.equal(followFolder("/ws", "acme"), "/ws/acme");
  assert.equal(followFolder("/ws/", " acme "), "/ws/acme");
  assert.equal(followFolder("/", "acme"), "/acme");
  assert.equal(followFolder("", "acme"), "");

  let f = withParent(EMPTY_FIELDS, "/ws");
  assert.equal(f.folder, "/ws/");
  f = withName(f, "a", "/ws");
  f = withName(f, "ac", "/ws");
  assert.deepEqual([f.name, f.folder], ["ac", "/ws/ac"]);
  f = { ...f, folder: "/elsewhere/x", folderEdited: true };
  f = withName(f, "acme", "/ws");
  assert.deepEqual([f.name, f.folder], ["acme", "/elsewhere/x"], "an edited folder no longer follows");
  assert.equal(withParent(f, "/other").folder, "/elsewhere/x");
  assert.equal(withName(EMPTY_FIELDS, "acme", "").folder, "", "no parent, no suggestion");
});

test("checkFields refuses each case with its sentence, a line by its number in the box", () => {
  assert.equal(hasErrors(checkFields(good)), false);
  assert.equal(checkFields({ ...good, name: "" }).name, NAME_EMPTY);
  assert.equal(checkFields({ ...good, name: "  " }).name, NAME_EMPTY);
  for (const name of ["my ws", ".git", ".niwa", "-x", "_x", "a/b", "x".repeat(129)]) {
    assert.equal(checkFields({ ...good, name }).name, NAME_RULE, name);
  }
  assert.equal(checkFields({ ...good, name: "a.b_c-1" }).name, "");
  assert.equal(checkFields({ ...good, repos: "" }).repos, REPO_COUNT);
  assert.equal(checkFields({ ...good, repos: "\n \n" }).repos, REPO_COUNT);
  assert.equal(checkFields({ ...good, repos: Array.from({ length: 21 }, (_, i) => `h/r${i}.git`).join("\n") }).repos, REPO_COUNT);
  assert.equal(checkFields({ ...good, repos: Array.from({ length: 20 }, (_, i) => `h/r${i}.git`).join("\n") }).repos, "");
  assert.deepEqual(checkFields({ ...good, repos: "h/a.git\n\n--upload-pack=x\nh/b\u0001.git" }).lines, [
    { line: 3, sentence: REPO_LINE },
    { line: 4, sentence: REPO_LINE },
  ]);
  assert.equal(checkFields({ ...good, repos: "h/a.git\n\th/b.git" }).lines.length, 0, "spaces around a line are trimmed");
  for (const folder of ["", "ws/acme", "~/acme", "/", "/ws/a\u0007"]) {
    assert.equal(checkFields({ ...good, folder }).folder, FOLDER_ABS, JSON.stringify(folder));
  }
});

test("coreErrors puts the core's sentence next to its field and its line", () => {
  const fields = { ...good, repos: "h/a.git\n\nh/b.git" };
  assert.deepEqual(coreErrors(fields, { field: "folder", line: null, sentence: "F" }), { ...NO_ERRORS, folder: "F" });
  assert.deepEqual(coreErrors(fields, { field: "name", line: null, sentence: "N" }), { ...NO_ERRORS, name: "N" });
  assert.deepEqual(coreErrors(fields, { field: "repos", line: 1, sentence: "L" }), { ...NO_ERRORS, lines: [{ line: 3, sentence: "L" }] });
  assert.deepEqual(coreErrors(fields, { field: "repos", line: null, sentence: "C" }), { ...NO_ERRORS, repos: "C" });
  assert.deepEqual(coreErrors(fields, { field: "repos", line: 9, sentence: "C" }), { ...NO_ERRORS, repos: "C" });
});

test("each sentence shows next to its own field, as text", () => {
  const html = renderToStaticMarkup(
    <MakeFormView
      fields={good}
      errors={{ name: "<b>N</b>", repos: "R", lines: [{ line: 2, sentence: REPO_LINE }], folder: "F" }}
      making={false}
      notice={null}
      onChange={() => {}}
      onBack={() => {}}
      onSubmit={() => {}}
    />,
  );
  const at = (s: string) => html.indexOf(s);
  assert.ok(at('id="make-name"') < at("&lt;b&gt;N&lt;/b&gt;") && at("&lt;b&gt;N&lt;/b&gt;") < at('id="make-repos"'), html);
  assert.ok(!html.includes("<b>"), html);
  assert.ok(at('id="make-repos"') < at(">R<") && at(">R<") < at('id="make-folder"'), html);
  assert.ok(html.includes("Line 2: This repository line can&#x27;t be used."), html);
  assert.ok(at('id="make-folder"') < at(">F<"), html);
  assert.match(html, /id="make-name"[^>]*aria-invalid="true"/);
  const clean = renderToStaticMarkup(
    <MakeFormView fields={good} making={false} notice={null} onChange={() => {}} onBack={() => {}} onSubmit={() => {}} />,
  );
  assert.ok(!clean.includes("field-error"), clean);
});

// core answers the box's reads and records every request; post is the
// answer to POST /api/makes, as a status and body.
class Core {
  calls: string[] = [];
  bodies: string[] = [];
  post: [number, unknown] = [200, { result: "started", id: "m1" }];
  doc: Makes = { schema: "bunki.makes/v1", default_parent: "/ws", current: null, last: null, records: [] };

  readonly fetch: Fetch = async (input, init) => {
    const method = init?.method ?? "GET";
    this.calls.push(`${method} ${input}`);
    if (method === "POST" && input === "/api/makes") {
      this.bodies.push(String(init?.body));
      return reply(this.post[0], this.post[1]);
    }
    if (input === "/api/makes") {
      return reply(200, this.doc);
    }
    if (input === "/api/workspaces") {
      return reply(200, { schema: "bunki.workspaces/v1", state: "none", sentence: "No workspaces yet.", workspaces: [] });
    }
    if (input === "/api/run-as") {
      return reply(200, { schema: "bunki.run-as/v1", options: [] });
    }
    return reply(404, {});
  };
}

async function settle(): Promise<void> {
  await act(async () => {
    for (let i = 0; i < 20; i++) {
      await new Promise<void>((resolve) => setImmediate(resolve));
    }
  });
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

function text(root: FakeElement, id: string): string {
  return elements(root).find((e) => e.getAttribute("id") === id)?.textContent ?? "";
}

async function type(el: FakeElement, value: string): Promise<void> {
  Reflect.set(el, "value", value);
  await dispatch(el, "input");
}

async function withForm(core: Core, body: (root: FakeElement) => Promise<void>): Promise<void> {
  const container = dom.document.createElement("div");
  dom.document.body.appendChild(container);
  const root = createRoot(container as unknown as Element);
  await act(async () => {
    root.render(<NewTask fetchFn={core.fetch} />);
  });
  await settle();
  try {
    const open = elements(container).find((e) => e.localName === "button" && e.textContent === "Make a workspace");
    assert.ok(open, container.textContent);
    await dispatch(open, "click");
    await body(container);
  } finally {
    await act(async () => {
      root.unmount();
    });
    container.remove();
  }
}

async function submit(root: FakeElement): Promise<void> {
  const form = elements(root).find((e) => e.localName === "form");
  assert.ok(form);
  await dispatch(form, "submit");
}

test("page: the folder starts at the default parent and follows the name until edited", async () => {
  const core = new Core();
  await withForm(core, async (root) => {
    assert.equal(Reflect.get(byId(root, "make-folder"), "value"), "/ws/");
    await type(byId(root, "make-name"), "ac");
    await type(byId(root, "make-name"), "acme");
    assert.equal(Reflect.get(byId(root, "make-folder"), "value"), "/ws/acme");
    await type(byId(root, "make-folder"), "/elsewhere/acme");
    await type(byId(root, "make-name"), "acme2");
    assert.equal(Reflect.get(byId(root, "make-folder"), "value"), "/elsewhere/acme", "an edited folder stays");
  });
});

test("page: Make with fields at fault shows each sentence by its field and sends nothing", async () => {
  const core = new Core();
  core.doc = { ...core.doc, default_parent: "" };
  await withForm(core, async (root) => {
    await submit(root);
    assert.equal(text(root, "make-name-error"), NAME_EMPTY);
    assert.equal(text(root, "make-repos-count"), REPO_COUNT);
    assert.equal(text(root, "make-folder-error"), FOLDER_ABS);

    await type(byId(root, "make-name"), ".niwa");
    assert.equal(text(root, "make-name-error"), NAME_RULE, "checked again as typed");
    await type(byId(root, "make-repos"), "h/a.git\n-c x");
    assert.equal(text(root, "make-repos-count"), "");
    assert.ok(text(root, "make-repos-error").includes(`Line 2: ${REPO_LINE}`), root.textContent);
    await type(byId(root, "make-folder"), "relative/acme");
    await submit(root);
    assert.equal(text(root, "make-folder-error"), FOLDER_ABS);
    assert.equal(core.calls.filter((c) => c === "POST /api/makes").length, 0, "nothing is sent");

    await type(byId(root, "make-name"), "acme");
    await type(byId(root, "make-repos"), "h/a.git");
    await type(byId(root, "make-folder"), "/ws/acme");
    assert.equal(text(root, "make-name-error") + text(root, "make-folder-error"), "");
    assert.equal(elements(root).some((e) => e.getAttribute("id") === "make-repos-error"), false);
  });
});

test("page: the core's answer that the folder's parent is missing shows next to the folder, fields kept", async () => {
  const core = new Core();
  const parentMissing = "This folder's parent doesn't exist. Create it first or choose another folder.";
  core.post = [400, { reason: "bad-request", field: "folder", sentence: parentMissing }];
  await withForm(core, async (root) => {
    await type(byId(root, "make-name"), "acme");
    await type(byId(root, "make-repos"), "h/a.git");
    await type(byId(root, "make-folder"), "/nowhere/acme");
    await submit(root);
    assert.equal(core.bodies.length, 1);
    assert.equal(text(root, "make-folder-error"), parentMissing);
    assert.equal(Reflect.get(byId(root, "make-name"), "value"), "acme");
    assert.equal(Reflect.get(byId(root, "make-folder"), "value"), "/nowhere/acme");
    assert.ok(!root.textContent.includes("bunki didn't make this workspace."), root.textContent);
  });
});

test("page: a refusal shows under the form with its detail as text and the fields kept", async () => {
  const core = new Core();
  core.post = [200, { result: "refused", reason: "name-registered", sentence: "A workspace with this name already exists elsewhere. Choose another name.", detail: "<i>acme</i>" }];
  await withForm(core, async (root) => {
    await type(byId(root, "make-name"), "acme");
    await type(byId(root, "make-repos"), "h/a.git");
    await submit(root);
    const form = elements(root).find((e) => e.localName === "form");
    const notice = elements(root).find((e) => e.hasClass("refused"));
    assert.ok(form && notice, root.textContent);
    assert.ok(notice.textContent.includes("already exists elsewhere") && notice.textContent.includes("<i>acme</i>"), notice.textContent);
    assert.equal(Reflect.get(byId(root, "make-name"), "value"), "acme");
    assert.equal(Reflect.get(byId(root, "make-repos"), "value"), "h/a.git");
    assert.equal(Reflect.get(byId(root, "make-folder"), "value"), "/ws/acme");
  });
});
