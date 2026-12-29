// A session waiting on the person is drawn as the visual design's gold
// diamond, with an exclamation mark, and not as an icon of its own: in the
// rail's rows and in the conversation's header alike.
import { strict as assert } from "node:assert";
import { test } from "node:test";
import { renderToStaticMarkup } from "react-dom/server";
import { Conversation } from "../src/Conversation";
import { TaskList } from "../src/TaskList";
import type { Mark, TaskEntry, TaskList as TaskListDoc } from "../src/types";
import { railFor } from "./railfor";

// DIAMOND is the outline of the design's diamond (docs/wireframes/visual-design).
const DIAMOND = 'd="M8 1.5 14.5 8 8 14.5 1.5 8Z"';

function entry(id: string, mark: Mark, extra: Partial<TaskEntry> = {}): TaskEntry {
  return { id, name: id, created: null, agent: "claude", workspace_root: "/ws", mark, ...extra };
}

const noop = () => {};

function row(html: string, name: string): string {
  for (const m of html.matchAll(/<button[^>]*>.*?<\/button>/g)) {
    if (m[0].includes(`class="task-name">${name}<`)) {
      return m[0];
    }
  }
  return "";
}

// checkDiamond fails unless html draws the Waiting mark on the gold diamond,
// with none of the old Waiting icon's class or attribute.
function checkDiamond(where: string, html: string) {
  assert.ok(html.replace(/<[^>]*>/g, "").includes("Waiting on you"), `${where}: no Waiting on you word in ${html}`);
  assert.ok(html.includes(DIAMOND), `${where}: waiting is not drawn as the gold diamond: ${html}`);
  assert.ok(!html.includes("mark-waiting"), `${where}: waiting still carries mark-waiting: ${html}`);
  assert.ok(!html.includes('data-icon="waiting"'), `${where}: waiting still carries the WaitingIcon: ${html}`);
}

test("a Waiting session is drawn as the gold diamond in its row and in the header", () => {
  const list: TaskListDoc = {
    schema: "bunki.task-list/v1",
    mode: "listing",
    problems: [],
    tasks: [entry("asks", "waiting", { wait: { kind: "permission", card: true } }), entry("questions", "waiting", { wait: { kind: "question", card: false } })],
  };
  const html = renderToStaticMarkup(<TaskList list={list} rail={railFor(list)} selected={null} failed={false} onSelect={noop} />);
  for (const name of ["asks", "questions"]) {
    checkDiamond(`the ${name} row`, row(html, name));
  }
  const page = renderToStaticMarkup(<Conversation name="t" mark="waiting" conversation={null} state="loading" />);
  checkDiamond("the header", /<header[^>]*>.*<\/header>/.exec(page)?.[0] ?? "");
});
