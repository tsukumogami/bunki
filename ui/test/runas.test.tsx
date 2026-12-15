// Run as in a workspace whose sessions don't load shirabe, as one made from
// the page doesn't, and the conversation of a session that stopped on a
// command its workspace doesn't have.
import { strict as assert } from "node:assert";
import { test } from "node:test";
import { renderToStaticMarkup } from "react-dom/server";
import { Conversation, unknownCommandLine } from "../src/Conversation";
import { chooseWorkspace, NewTaskView, NO_SKILLS, offeredRunAs, PLAIN, type Form } from "../src/NewTask";
import type { Conversation as ConversationDoc, RunAs, Workspaces } from "../src/types";

const runAs: RunAs[] = [PLAIN, { id: "shirabe:work-on", label: "shirabe:work-on" }];

const workspaces: Workspaces = {
  schema: "bunki.workspaces/v1",
  state: "ready",
  workspaces: [
    { name: "tools", root: "/ws/tools", skills: true },
    { name: "made", root: "/ws/made", skills: false },
    { name: "older", root: "/ws/older" },
  ],
};

function options(html: string): string[] {
  const select = html.slice(html.indexOf('id="new-task-run-as"'));
  const end = select.indexOf("</select>");
  return [...select.slice(0, end).matchAll(/<option value="([^"]*)"/g)].map((m) => m[1] ?? "");
}

function view(form: Form): string {
  return renderToStaticMarkup(
    <NewTaskView workspaces={workspaces} runAs={runAs} form={form} starting={false} notice={null} onChange={() => {}} onSubmit={() => {}} />,
  );
}

test("Run as offers skills only in a workspace whose sessions load shirabe", () => {
  const skillForm: Form = { workspace: "/ws/tools", runAs: "shirabe:work-on", name: "", text: "x" };
  const tools = view(skillForm);
  assert.deepEqual(options(tools), ["plain", "shirabe:work-on"]);
  assert.ok(!tools.includes(escaped(NO_SKILLS)));

  for (const root of ["/ws/made", "/ws/older"]) {
    const html = view({ ...skillForm, workspace: root });
    assert.deepEqual(options(html), ["plain"], root);
    assert.ok(html.includes(escaped(NO_SKILLS)), root);
    assert.ok(html.includes('aria-describedby="run-as-no-skills"'), root);
  }

  assert.deepEqual(offeredRunAs(runAs, undefined), [PLAIN]);
  assert.deepEqual(offeredRunAs(runAs, workspaces.workspaces[0]), runAs);
});

test("choosing a workspace without shirabe puts a skill back to Plain request", () => {
  const form: Form = { workspace: "/ws/tools", runAs: "shirabe:work-on", name: "n", text: "t" };
  assert.deepEqual(chooseWorkspace(form, "/ws/made", workspaces.workspaces, runAs), { ...form, workspace: "/ws/made", runAs: "plain" });
  const back = chooseWorkspace({ ...form, workspace: "/ws/made", runAs: "plain" }, "/ws/tools", workspaces.workspaces, runAs);
  assert.equal(back.runAs, "plain");
  assert.equal(chooseWorkspace(form, "/ws/tools", workspaces.workspaces, runAs).runAs, "shirabe:work-on");
});

test("a session that stopped on an unknown command says so instead of showing nothing", () => {
  const doc: ConversationDoc = {
    schema: "bunki.conversation/v1",
    task: { id: "d1", name: "t" },
    status: "ok",
    items: [{ id: "u-1", kind: "unknown_command", time: "2026-12-12T13:54:41.541Z", text: "/shirabe:work-on" }],
  };
  const html = renderToStaticMarkup(<Conversation name="t" conversation={doc} state="shown" />);
  const line = unknownCommandLine(doc.items[0] ?? { id: "", kind: "unknown_command" });
  assert.ok(line.includes("/shirabe:work-on"));
  assert.ok(html.includes('class="notice unknown-command" role="alert"'));
  assert.ok(html.includes(escaped(line)));
});

// escaped is text as static markup writes it.
function escaped(text: string): string {
  return text.replaceAll("'", "&#x27;");
}
