import { strict as assert } from "node:assert";
import { test } from "node:test";
import { renderToStaticMarkup } from "react-dom/server";
import { Conversation } from "../src/Conversation";
import { TaskList } from "../src/TaskList";
import type { Mark, TaskEntry, TaskList as TaskListDoc } from "../src/types";
import { answeredRail } from "./railfor";

function entry(id: string, mark: Mark): TaskEntry {
  return { id, name: id, created: null, agent: "claude", workspace_root: "/ws", mark };
}

const list: TaskListDoc = {
  schema: "bunki.task-list/v1",
  mode: "listing",
  problems: [],
  tasks: [entry("busy-task", "working"), entry("done-task", "your_turn"), entry("gone-task", "not_running"), entry("odd-task", "unknown")],
};

const noop = () => {};

// buttons splits the list's markup into each task's button.
function buttons(html: string): Map<string, string> {
  const out = new Map<string, string>();
  for (const m of html.matchAll(/<button[^>]*>.*?<\/button>/g)) {
    const name = /class="task-name">([^<]*)</.exec(m[0])?.[1];
    if (name !== undefined) {
      out.set(name, m[0]);
    }
  }
  return out;
}

test("each task in the list shows its mark as a label", () => {
  const html = renderToStaticMarkup(<TaskList list={list} rail={answeredRail(list)} selected={null} failed={false} onSelect={noop} />);
  const b = buttons(html);
  assert.match(b.get("busy-task") ?? "", />Working<\/span>/);
  assert.match(b.get("done-task") ?? "", />Replied<\/span>/);
  assert.match(b.get("gone-task") ?? "", />Not running<\/span>/);
  assert.match(b.get("odd-task") ?? "", />Can&#x27;t tell<\/span>/);
});

test("only the Replied entry carries its cue", () => {
  const html = renderToStaticMarkup(<TaskList list={list} rail={answeredRail(list)} selected={null} failed={false} onSelect={noop} />);
  const b = buttons(html);
  assert.ok((b.get("done-task") ?? "").includes("mark-replied"));
  for (const name of ["busy-task", "gone-task", "odd-task"]) {
    assert.ok(!(b.get(name) ?? "").includes("mark-replied"), `${name} has the Replied cue`);
  }
  // On the shape and on the word in done-task's row, and on the shape in its
  // entry under Turn ended.
  assert.equal(html.match(/mark-replied/g)?.length, 3);
  assert.equal(html.match(/class="turn-entry"/g)?.length, 1);
});

test("a mark the page doesn't know shows as Can't tell", () => {
  const odd = { ...list, tasks: [{ ...entry("new-task", "working"), mark: "thinking" as Mark }] };
  const html = renderToStaticMarkup(<TaskList list={odd} rail={answeredRail(odd)} selected={null} failed={false} onSelect={noop} />);
  assert.match(html, />Can&#x27;t tell<\/span>/);
  assert.ok(!html.includes("thinking"));
});

test("the conversation header shows the selected task's mark", () => {
  for (const [mark, label] of [
    ["working", "Working"],
    ["your_turn", "Replied"],
    ["not_running", "Not running"],
    ["unknown", "Can&#x27;t tell"],
  ] as const) {
    const html = renderToStaticMarkup(<Conversation name="t" mark={mark} conversation={null} state="loading" />);
    const header = /<header[^>]*>.*<\/header>/.exec(html)?.[0] ?? "";
    assert.ok(header.includes(`>${label}</span>`), header);
    assert.equal(header.includes("mark-replied"), mark === "your_turn");
  }
  const none = renderToStaticMarkup(<Conversation name="t" conversation={null} state="loading" />);
  assert.ok(!none.includes('class="mark'), none);
});

test("a task niwa said can't take messages shows Session gone or Can't tell in place of its mark, without the Replied cue", () => {
  for (const [reason, label] of [
    ["instance-gone", "Session gone"],
    ["job-entry-gone", "Session gone"],
    ["transcript-gone", "Session gone"],
    ["unknown-target", "Can't tell"],
    ["", "Can't tell"],
  ] as const) {
    const gone: TaskEntry = { ...entry("gone-task", "your_turn"), can_message: false, message_reason: reason };
    const html = renderToStaticMarkup(<TaskList list={{ ...list, tasks: [gone] }} rail={answeredRail({ ...list, tasks: [gone] })} selected={null} failed={false} onSelect={noop} />);
    const b = buttons(html).get("gone-task") ?? "";
    assert.ok(!b.includes("Replied"), `${reason}: ${b}`);
    assert.ok(b.includes(`>${label.replace("'", "&#x27;")}</span>`), `${reason}: ${b}`);
    assert.ok(!b.includes("mark-replied"), `${reason}: ${b}`);

    const header = /<header[^>]*>.*<\/header>/.exec(
      renderToStaticMarkup(<Conversation name="t" mark="your_turn" gone={reason} conversation={null} state="loading" />),
    )?.[0] ?? "";
    assert.ok(!header.includes("Replied"), `${reason}: ${header}`);
    assert.ok(!header.includes("mark-replied"), `${reason}: ${header}`);
  }
});

test("a task that can still take messages keeps its mark", () => {
  const ok: TaskEntry = { ...entry("done-task", "your_turn"), can_message: true };
  const html = renderToStaticMarkup(<TaskList list={{ ...list, tasks: [ok] }} rail={answeredRail({ ...list, tasks: [ok] })} selected={null} failed={false} onSelect={noop} />);
  assert.match(buttons(html).get("done-task") ?? "", />Replied<\/span>/);
});

test("a lost connection still reads Can't tell for a task that can't take messages", () => {
  const gone: TaskEntry = { ...entry("gone-task", "your_turn"), can_message: false, message_reason: "instance-gone" };
  const html = renderToStaticMarkup(<TaskList list={{ ...list, tasks: [gone] }} rail={answeredRail({ ...list, tasks: [gone] }, { lost: true })} selected={null} failed={false} lost onSelect={noop} />);
  assert.match(buttons(html).get("gone-task") ?? "", />Can&#x27;t tell<\/span>/);
});
