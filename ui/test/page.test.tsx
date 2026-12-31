import { strict as assert } from "node:assert";
import { test } from "node:test";
import { renderToStaticMarkup } from "react-dom/server";
import { App } from "../src/App";
import { Conversation } from "../src/Conversation";
import { clock } from "../src/times";
import { REQUESTS_IN_TERMINAL, TaskList } from "../src/TaskList";
import type { Conversation as ConversationDoc, TaskList as TaskListDoc } from "../src/types";
import { ran } from "./calls";
import { railFor } from "./railfor";

const list: TaskListDoc = {
  schema: "bunki.task-list/v1",
  mode: "listing",
  problems: [],
  tasks: [
    {
      id: "dispatch-fix-report",
      name: "fix-report-export",
      created: "2026-11-30T10:00:00Z",
      agent: "claude",
      workspace_root: "/ws",
      mark: "working",
    },
  ],
};

const conversation: ConversationDoc = {
  schema: "bunki.conversation/v1",
  task: { id: "dispatch-fix-report", name: "fix-report-export" },
  status: "ok",
  items: [
    {
      id: "u1",
      kind: "prompt",
      time: "2026-11-30T10:00:05.12Z",
      text: "Fix the flaky report export and add a test that covers <b>empty</b> reports.",
      request: true,
    },
    { id: "u2", kind: "prompt", text: "Also note the fix in the changelog.", request: false },
  ],
};

const noop = () => {};

test("the task list shows each task as a button named by the task, its mark first and its state's word last", () => {
  const html = renderToStaticMarkup(<TaskList list={list} rail={railFor(list)} selected={null} failed={false} onSelect={noop} />);
  assert.match(
    html,
    /<button[^>]*class="task"[^>]*><span class="mark compact [^"]*"><svg [^>]*>.*?<\/svg><\/span> <span class="task-name">fix-report-export<\/span> <span class="state-word [^"]*">[^<]*<\/span><\/button>/,
  );
});

test("the selected task is marked", () => {
  const html = renderToStaticMarkup(
    <TaskList list={list} rail={railFor(list)} selected="dispatch-fix-report" failed={false} onSelect={noop} />,
  );
  assert.match(html, /class="task selected"/);
  assert.match(html, /aria-current="true"/);
});

test("the task list shows problems and a failed refresh", () => {
  const withProblem: TaskListDoc = { ...list, problems: [{ subject: "niwa", error: "couldn't run niwa" }] };
  const html = renderToStaticMarkup(<TaskList list={withProblem} rail={railFor(withProblem)} selected={null} failed={true} onSelect={noop} />);
  assert.ok(html.includes("niwa: couldn&#x27;t run niwa"), html);
  assert.ok(html.includes("bunki isn&#x27;t responding."), html);
  assert.ok(html.includes("fix-report-export"), "a failed refresh keeps the last list on screen");
});

test("an empty list says there are no tasks yet", () => {
  const empty: TaskListDoc = { ...list, tasks: [] };
  const html = renderToStaticMarkup(<TaskList list={empty} rail={railFor(empty)} selected={null} failed={false} onSelect={noop} />);
  assert.ok(html.includes("No sessions yet."), html);
  assert.ok(!html.includes("session records"), "the listing isn't the records fallback");
});

test("a list with only problems names them and doesn't say there are no tasks", () => {
  const problemsOnly: TaskListDoc = {
    ...list,
    tasks: [],
    problems: [{ subject: "/ws/beta", error: "this workspace root is unreadable" }],
  };
  const html = renderToStaticMarkup(<TaskList list={problemsOnly} rail={railFor(problemsOnly)} selected={null} failed={false} onSelect={noop} />);
  assert.ok(html.includes("/ws/beta: this workspace root is unreadable"), html);
  assert.ok(!html.includes("No sessions yet."), html);
});

test("a list read from niwa's records is drawn like any other, with no word about it", () => {
  const records: TaskListDoc = { ...list, mode: "records" };
  const html = renderToStaticMarkup(<TaskList list={records} rail={railFor(records)} selected={null} failed={false} onSelect={noop} />);
  assert.equal(html, renderToStaticMarkup(<TaskList list={list} rail={railFor(list)} selected={null} failed={false} onSelect={noop} />));
  assert.ok(html.includes("fix-report-export"), html);
});

test("a core that can't receive permission requests says they stay in each terminal", () => {
  const without = renderToStaticMarkup(<TaskList list={list} rail={railFor(list)} selected={null} failed={false} onSelect={noop} />);
  assert.ok(!without.includes("own terminal"), without);
  const html = renderToStaticMarkup(
    <TaskList list={{ ...list, requests_in_terminal: true }} rail={railFor(list)} selected={null} failed={false} onSelect={noop} />,
  );
  assert.equal(
    REQUESTS_IN_TERMINAL,
    "bunki can't receive permission requests right now, so each session's requests stay in its own terminal.",
  );
  assert.ok(html.includes("each session&#x27;s requests stay in its own terminal."), html);
  assert.ok(html.includes("fix-report-export"), html);
});

test("the conversation names the task and shows its request as text", () => {
  const html = renderToStaticMarkup(
    <Conversation name="fix-report-export" conversation={conversation} state="shown" />,
  );
  assert.match(html, /<h2[^>]*>fix-report-export<\/h2>/);
  assert.ok(html.includes("covers &lt;b&gt;empty&lt;/b&gt; reports."), html);
  assert.ok(!html.includes("<b>empty</b>"), "the request must be rendered as text, not HTML");
  const request = html.indexOf("Request");
  const prompt = html.indexOf("Also note the fix");
  assert.ok(request >= 0 && prompt > request, "the request, the oldest item, comes first, marked as the request");
});

test("a conversation shows prompts, bursts, messages, closings and missing closings, oldest first", () => {
  const doc: ConversationDoc = {
    ...conversation,
    items: [
      { id: "p1", kind: "prompt", time: "2026-11-30T10:00:05.12Z", text: "Fix the export.", request: true },
      { id: "m1", kind: "message", time: "2026-11-30T10:00:20Z", text: "Reading the export code first." },
      ran("b1", "Read"),
      { id: "c1", kind: "closing", time: "2026-11-30T10:01:00Z", text: "The export is fixed." },
      { id: "p2", kind: "prompt", time: "2026-11-30T10:03:00Z", text: "Note it in the changelog.", request: false },
      ran("b2", "Grep", "Grep", "Edit"),
      { id: "p2:no-closing", kind: "no_closing" },
    ],
  };
  const html = renderToStaticMarkup(<Conversation name="t" conversation={doc} state="shown" />);
  const order = [
    "Fix the export.",
    "Reading the export code first.",
    "Used Read",
    "The export is fixed.",
    "Note it in the changelog.",
    "Searched in files",
    "Used Edit",
    "No closing message yet.",
  ];
  let at = -1;
  for (const text of order) {
    const next = html.indexOf(text);
    assert.ok(next > at, `${text} should follow the item before it: ${html}`);
    at = next;
  }
  assert.match(html, /<li data-item="b1" class="burst"><div class="call-rows"><ul class="call-list"><li>/);
  assert.ok(html.toLowerCase().includes(`<time datetime="2026-11-30t10:01:00z">${clock(Date.parse("2026-11-30T10:01:00Z"))}</time>`), html);
  assert.match(html, /<time datetime="2026-11-30T10:00:05\.12Z">/i);
  assert.match(html, /<li data-item="m1" class="message"><p class="message-by">The session<\/p>/);
  assert.match(html, /<li data-item="c1" class="closing"><p class="message-by">The session<\/p>/);
  assert.match(html, /<li data-item="p2" class="prompt"><p class="message-by">Sent to the session<\/p>/);
});

test("a run without its calls says how many there were", () => {
  const doc: ConversationDoc = {
    schema: "bunki.conversation/v1",
    task: { id: "t", name: "t" },
    status: "ok",
    items: [{ id: "b", kind: "burst", calls: 3, tools: ["Bash"] }],
  };
  assert.match(renderToStaticMarkup(<Conversation name="t" conversation={doc} state="shown" />), /3 earlier calls aren&#x27;t shown/);
});

test("closings and tool names from the record are rendered as text", () => {
  const doc: ConversationDoc = {
    ...conversation,
    items: [
      { id: "p1", kind: "prompt", text: "go", request: true },
      ran("b1", "<img src=x>"),
      { id: "m1", kind: "message", text: "Said <b>mid-turn</b>" },
      { id: "c1", kind: "closing", time: "<i>t</i>", text: "Done <script>alert(1)</script>" },
    ],
  };
  const html = renderToStaticMarkup(<Conversation name="t" conversation={doc} state="shown" />);
  assert.ok(html.includes("Said &lt;b&gt;mid-turn&lt;/b&gt;"), html);
  assert.ok(html.includes("Used &lt;img src=x&gt;"), html);
  assert.ok(html.includes("Done &lt;script&gt;alert(1)&lt;/script&gt;"), html);
  assert.ok(html.includes("&lt;i&gt;t&lt;/i&gt;"), html);
  assert.ok(!html.includes("<img") && !html.includes("<script") && !html.includes("<i>"), html);
});

test("conversation statuses each get a message", () => {
  const cases: [ConversationDoc["status"], string][] = [
    ["nothing_recorded", "Nothing recorded yet."],
    ["other_agent", "This agent&#x27;s conversation can&#x27;t be shown yet."],
    ["unreadable", "Couldn&#x27;t read this session&#x27;s record: /x: denied"],
  ];
  for (const [status, text] of cases) {
    const doc: ConversationDoc = { ...conversation, status, error: "/x: denied", items: [] };
    const html = renderToStaticMarkup(<Conversation name="t" conversation={doc} state="shown" />);
    assert.ok(html.includes(text), `${status}: ${html}`);
  }
  const gone = renderToStaticMarkup(<Conversation name="t" conversation={conversation} state="gone" />);
  assert.ok(gone.includes("no longer listed"), gone);
});

test("the page has the top bar, the rail and the main area, which opens on Overview", () => {
  const html = renderToStaticMarkup(<App fetchFn={() => new Promise<Response>(noop)} />);
  assert.match(html, /class="topbar"/);
  assert.match(html, /class="column tasks"/);
  assert.match(html, /class="column main sheet"/);
  assert.ok(!html.includes("pane"), "Overview has no pane beside it, and no button for one");
  assert.match(html, /<section class="overview"/);
  assert.ok(!html.includes("Select a session"), html);
});
