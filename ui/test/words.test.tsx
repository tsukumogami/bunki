// The page says "session" wherever a person reads or hears a word for one
// unit of work. Two checks hold that, each with planted violations so a check
// that stops catching things fails too:
//
//   - every view, rendered from fixtures, has no "task" in its text or in an
//     attribute a screen reader speaks
//   - no file under src/ has "task" in JSX text or in a string a person could
//     read, so a sentence shown only after a click, and a component added
//     later, are covered without a fixture
//
// The names that aren't read keep the word: file and component names, class
// names, ids, the /api/tasks routes, the bunki.task-list/v1 schema, and the
// new-session box's mode value. One phrase a person reads keeps it too: the
// wait line "Waiting on a background task", koto's word for what a session
// waits on, and only as that whole phrase.
import { strict as assert } from "node:assert";
import { readdirSync, readFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { test } from "node:test";
import { fileURLToPath } from "node:url";
import type { ReactElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import ts from "typescript";
import { App } from "../src/App";
import { ContextPanel } from "../src/ContextPanel";
import { Conversation, RemoveView, type RemoveState } from "../src/Conversation";
import { Home } from "../src/Home";
import { MakeFormView, MakeNoticeView, type MakeNotice } from "../src/MakeForm";
import { MakeView, RecordView } from "../src/MakeView";
import { HeldView, MessageBox, NoticeView, type Notice } from "../src/MessageBox";
import { NewTaskView, PLAIN, StartNoticeView, type StartNotice } from "../src/NewTask";
import { Start } from "../src/Start";
import { goneLabels, HeldElsewhere, TaskList } from "../src/TaskList";
import { sessionWait, WAIT_TASK, type SessionWait } from "../src/waits";
import type {
  Conversation as ConversationDoc,
  ConversationStatus,
  Held,
  HeldState,
  MakeRecord,
  MakeRepo,
  MakeRun,
  Mark,
  TaskList as TaskListDoc,
  Workspaces,
  WorkspacesState,
} from "../src/types";
import { railFor } from "./railfor";

const WORD = /task/i;

// BACKGROUND_TASK is the one phrase a person may read "task" in, as a whole
// phrase: one that goes on into another word isn't it.
const BACKGROUND_TASK = /Waiting on a background task(?![\w-])/g;

// unexcused is text with each whole "Waiting on a background task" taken out.
function unexcused(text: string): string {
  return text.replace(BACKGROUND_TASK, " ");
}

// SPOKEN are the attributes whose value a screen reader speaks or a person
// sees.
const SPOKEN = ["aria-label", "aria-description", "aria-placeholder", "aria-roledescription", "aria-valuetext", "placeholder", "title", "alt"];

// readWords is what a person reads or hears in html: the text between the
// tags and the value of each spoken attribute.
function readWords(html: string): string[] {
  const words = [html.replace(/<[^>]*>/g, " ")];
  for (const name of SPOKEN) {
    for (const m of html.matchAll(new RegExp(`\\s${name}="([^"]*)"`, "g"))) {
      words.push(m[1] ?? "");
    }
  }
  return words;
}

// inWords are the pieces of html's words that hold the word, but for the
// background task phrase.
function inWords(html: string): string[] {
  return readWords(html).filter((w) => WORD.test(unexcused(w)));
}

const noop = () => {};
const noFetch = () => Promise.reject(new Error("no fetch in this test"));

const marks: Mark[] = ["working", "your_turn", "not_running", "unknown"];
const heldStates: HeldState[] = ["waiting", "sending", "delivered", "returned"];

function held(state: HeldState): Held {
  return {
    id: "m1",
    state,
    text: "Also update the changelog.",
    reason: "busy",
    sentence: "niwa couldn't deliver this message.",
    detail: "exit status 1",
    declined: [{ tool: "Bash", label: "rm -rf build" }],
    created: "2026-11-30T10:00:00Z",
  };
}

const list: TaskListDoc = {
  schema: "bunki.task-list/v1",
  mode: "records",
  problems: [{ subject: "niwa", error: "couldn't run niwa" }],
  tasks: [
    ...marks.map((mark, i) => ({
      id: `dispatch-${i}`,
      name: `fix-report-${i}`,
      created: "2026-11-30T10:00:00Z",
      agent: "claude",
      workspace_root: "/ws",
      mark,
      held: held("waiting"),
    })),
    ...[...Object.keys(goneLabels), "some-later-reason"].map((reason, i) => ({
      id: `gone-${i}`,
      name: `gone-${i}`,
      created: null,
      agent: "claude",
      workspace_root: "/ws",
      mark: "your_turn" as Mark,
      can_message: false,
      message_reason: reason,
      message_sentence: "It can't take messages.",
    })),
  ],
  held_elsewhere: heldStates.map((state, i) => ({ id: `left-${i}`, name: `left-${i}`, held: held(state) })),
  held_unreadable: true,
};

const empty: TaskListDoc = { schema: "bunki.task-list/v1", mode: "listing", problems: [], tasks: [] };
const working: TaskListDoc = { ...list, tasks: list.tasks.filter((t) => t.mark === "working") };

function conversation(status: ConversationStatus): ConversationDoc {
  return {
    schema: "bunki.conversation/v1",
    task: { id: "dispatch-0", name: "fix-report-0" },
    status,
    error: "/x: denied",
    items: [
      { id: "u1", kind: "prompt", time: "2026-11-30T10:00:05Z", text: "Fix the report export.", request: true },
      { id: "u2", kind: "prompt", text: "And the changelog.", request: false },
      { id: "b1", kind: "burst", calls: 1, tools: ["Read"] },
      { id: "b2", kind: "burst", calls: 3, tools: ["Read", "Edit"] },
      { id: "c1", kind: "closing", time: "2026-11-30T10:01:00Z", text: "Done." },
      { id: "n1", kind: "no_closing" },
      { id: "line@9", kind: "omitted" },
    ],
  };
}

function workspaces(state: WorkspacesState): Workspaces {
  return {
    schema: "bunki.workspaces/v1",
    state,
    workspaces:
      state === "ready"
        ? [
            { name: "tools", root: "/ws/tools", not_finished: true, missing: ["org/one"], make_id: "m1" },
            { name: "site", root: "/ws/site" },
          ]
        : [],
  };
}

const repos: MakeRepo[] = [
  { name: "org/one", state: "failed", reason: "auth", detail: "permission denied", sentence: "niwa couldn't sign in to clone it." },
  { name: "org/two", state: "cloned", reason: "", detail: "" },
  { name: "org/three", state: "not-tried", reason: "", detail: "" },
  { name: "org/four", state: "cloning", reason: "", detail: "" },
];

function run(kind: "make" | "retry", started: boolean): MakeRun {
  return {
    id: "m1",
    kind,
    repo: "org/one",
    name: "tools",
    folder: "/ws/tools",
    listed: started,
    steps: started
      ? [
          { name: "config", state: "done" },
          { name: "clone", state: "running" },
          { name: "a-later-step", state: "failed" },
        ]
      : [],
    repos: started ? repos : [],
  };
}

function record(over: Partial<MakeRecord>): MakeRecord {
  return {
    id: "m1",
    name: "tools",
    folder: "/ws/tools",
    listed: true,
    repos,
    running: "",
    retry_repo: "",
    no_retry: "",
    no_retry_sentence: "",
    last: { result: "refused", reason: "auth", sentence: "niwa refused this retry.", detail: "exit status 1", repo: "org/one" },
    ...over,
  };
}

const recordNotice = { repo: "org/one", sentence: "bunki didn't start this retry.", detail: "no answer" };

const notices: Notice[] = [
  { kind: "sent", text: "Done?", declined: [{ tool: "Bash", label: "rm -rf build" }] },
  { kind: "held", busy: true },
  { kind: "held", busy: false },
  { kind: "refused", sentence: "niwa refused this message.", detail: "exit status 1" },
  { kind: "unreadable", sentence: "bunki couldn't read niwa's answer." },
  { kind: "not-sent" },
  { kind: "withdraw-failed" },
];

const startNotices: StartNotice[] = [
  { kind: "started" },
  { kind: "refused", sentence: "niwa refused this request.", detail: "exit status 1" },
  { kind: "unreadable", sentence: "bunki couldn't read niwa's answer." },
  { kind: "not-sent" },
];

const makeNotices: MakeNotice[] = [
  { kind: "refused", sentence: "niwa refused this make.", detail: "exit status 1" },
  { kind: "unreadable", sentence: "bunki couldn't read niwa's answer." },
  { kind: "not-finished", sentence: "Not every repository was cloned.", repos },
  { kind: "not-sent" },
];

const form = { workspace: "/ws/tools", runAs: PLAIN.id, name: "", text: "" };
const fields = { name: "tools", repos: "org/one\norg/two", folder: "/ws/tools" };
const errors = { name: "Give the workspace a name.", repos: "List between 1 and 20 repositories.", lines: [{ line: 2, sentence: "This line can't be used." }], folder: "Give the full path." };
const store = { get: () => null, set: noop, clear: noop };

function recordView(r: MakeRecord, confirming: boolean): ReactElement {
  return (
    <RecordView
      record={r}
      running={false}
      asking={false}
      confirming={confirming}
      notice={recordNotice}
      onRetry={noop}
      onGoOn={noop}
      onDismiss={noop}
      onConfirm={noop}
      onCancel={noop}
    />
  );
}

// views is every view the page has, in each state a fixture can put it in.
// waiting is a stopped session's wait with an item of every kind, the
// background task's included, so the line and the header's list say each.
const waiting: SessionWait = sessionWait(
  { id: "w", name: "w", created: null, agent: "claude", workspace_root: "/ws", mark: "your_turn" },
  {
    state: "read",
    doc: {
      status: "ok",
      armed: true,
      reason: "koto",
      session: "anchor-w",
      needs: [],
      wait: {
        recorded_at: "2026-11-30T10:00:00Z",
        activity_hook: "seen",
        ended_at: null,
        items: [
          { kind: "task", task: "t1", met: false },
          { kind: "need", needs: ["n1"], met: false },
          { kind: "next-instruction", met: false },
          { kind: "session", sessions: [{ name: "a" }, { name: "b" }], met: false },
          { kind: "checks", checks: ["build"], met: true },
          { kind: "time", at: "2026-11-30T14:30:00Z", met: false },
          { kind: "event", event: "deploy-done", met: false },
          { kind: "webhook", met: false },
        ],
      },
    },
  },
  { now: Date.parse("2026-11-30T10:05:00Z"), timeZone: "UTC" },
);
const backgroundTask: SessionWait = { kind: "other", mark: "wait", line: WAIT_TASK };
const listWaits = new Map(list.tasks.map((t): [string, SessionWait] => [t.id, backgroundTask]));

const views: [string, ReactElement][] = [
  ["the page before its first read", <App fetchFn={noFetch} />],
  ["the start page", <Start fetchFn={noFetch} store={store} code={null} />],
  ["the context panel", <ContextPanel />],
  ["the home view, before the first read", <Home list={null} rail={railFor(null)} onSelect={noop} onNew={noop} />],
  ["the home view, no sessions", <Home list={empty} rail={railFor(empty)} onSelect={noop} onNew={noop} />],
  ["the home view, sessions waiting", <Home list={list} rail={railFor(list, { names: new Map([["/ws", "tools"]]) })} onSelect={noop} onNew={noop} />],
  ["the home view, nothing waiting", <Home list={working} rail={railFor(working)} onSelect={noop} onNew={noop} />],
  ["the home view, connection lost", <Home list={list} rail={railFor(list, { lost: true })} lost={true} onSelect={noop} onNew={noop} />],
  ["the list, loading", <TaskList list={null} rail={railFor(null)} selected={null} failed={false} onSelect={noop} />],
  ["the list, empty", <TaskList list={empty} rail={railFor(empty)} selected={null} failed={false} onSelect={noop} />],
  ["the list, filled", <TaskList list={list} rail={railFor(list)} selected="dispatch-0" failed={false} onSelect={noop} fetchFn={noFetch} />],
  ["the list, each session waiting on a background task", <TaskList list={list} rail={railFor(list)} waits={listWaits} selected={null} failed={false} onSelect={noop} />],
  ["a conversation's header with a whole wait", <Conversation name="x" mark="your_turn" wait={waiting} conversation={null} state="loading" />],
  ["the list, not responding", <TaskList list={list} rail={railFor(list)} selected={null} failed={true} onSelect={noop} />],
  ["the list, connection lost", <TaskList list={list} rail={railFor(list, { lost: true })} selected={null} failed={true} lost={true} onSelect={noop} />],
  [
    "the list, a workspace whose tree can't be read",
    <TaskList list={list} rail={railFor(list, { lineage: new Map([["/ws", { state: "unreadable" }]]) })} selected={null} failed={false} onSelect={noop} />,
  ],
  [
    "the list, flat",
    <TaskList list={list} rail={railFor(list)} selected={null} failed={false} onSelect={noop} viewStore={{ get: () => "flat", set: noop }} />,
  ],
  ...heldStates.map((state): [string, ReactElement] => [
    `a held message for a session no longer listed, ${state}`,
    <HeldElsewhere item={{ id: "left", name: "left", held: held(state) }} fetchFn={noFetch} />,
  ]),
  ["a conversation, loading", <Conversation name="fix-report-0" conversation={null} state="loading" />],
  ["a conversation, gone", <Conversation name="fix-report-0" mark="unknown" conversation={conversation("ok")} state="gone" />],
  ...(["ok", "nothing_recorded", "other_agent", "unreadable"] as ConversationStatus[]).map((status): [string, ReactElement] => [
    `a conversation, ${status}`,
    <Conversation name="fix-report-0" mark="working" conversation={conversation(status)} state="shown" />,
  ]),
  [
    "a conversation whose presence lease failed",
    <Conversation name="fix-report-0" mark="working" conversation={conversation("ok")} state="shown" presenceFailed />,
  ],
  [
    "a conversation with its message box",
    <Conversation
      name="fix-report-0"
      mark="working"
      conversation={conversation("ok")}
      state="shown"
      footer={<MessageBox taskId="dispatch-0" fetchFn={noFetch} mark="your_turn" />}
    />,
  ],
  [
    "a conversation with its step line, a step history and one that can't be read",
    <Conversation
      name="fix-report-0"
      mark="working"
      conversation={conversation("ok")}
      state="shown"
      steps={{
        status: "running",
        runs: [
          {
            id: "work-on-125",
            state: "analysis",
            last_activity: "2026-12-16T22:52:03.101Z",
            history: [
              { state: "entry", entered_at: "2026-12-16T22:46:48.956Z" },
              { state: "analysis", entered_at: "2026-12-16T22:51:18.253Z" },
            ],
          },
          { id: "release-0", state: "draft", last_activity: "2026-12-16T22:00:00Z" },
        ],
      }}
    />,
  ],
  ["a conversation whose step can't be read", <Conversation name="fix-report-0" mark="working" conversation={conversation("ok")} state="shown" steps={{ status: "unreadable" }} />],
  [
    "a conversation with its Remove session button",
    <Conversation
      name="fix-report-0"
      mark="your_turn"
      conversation={conversation("ok")}
      state="shown"
      removal={{ taskId: "fix-report-0", railName: "fix-report-0", fetchFn: noFetch, onRemoved: noop, onReadList: noop }}
    />,
  ],
  ...(["idle", "confirming", "removing", "refused", "unknown"] as RemoveState[]).map((state): [string, ReactElement] => [
    `a removal, ${state}`,
    <RemoveView
      state={state}
      railName="fix-report-0"
      refusal={{ sentence: "niwa didn't remove the session: its instance holds work that isn't pushed.", detail: "branch main is ahead" }}
      onConfirm={noop}
      onCancel={noop}
    />,
  ]),
  ...Object.keys(goneLabels).map((reason): [string, ReactElement] => [
    `a conversation whose session is gone, ${reason}`,
    <Conversation name="fix-report-0" mark="your_turn" gone={reason} conversation={conversation("ok")} state="shown" />,
  ]),
  ...marks.map((mark): [string, ReactElement] => [
    `the message box, ${mark}`,
    <MessageBox taskId="dispatch-0" fetchFn={noFetch} mark={mark} held={held("waiting")} />,
  ]),
  ["the message box, connection lost", <MessageBox taskId="dispatch-0" fetchFn={noFetch} mark="working" lost={true} />],
  ["the message box, blocked", <MessageBox taskId="dispatch-0" fetchFn={noFetch} mark="your_turn" blocked="It can't take messages." />],
  ...heldStates.map((state): [string, ReactElement] => [
    `a held message, ${state}`,
    <HeldView held={held(state)} withdrawing={false} onWithdraw={noop} />,
  ]),
  ...notices.map((notice, i): [string, ReactElement] => [`a send notice, ${notice.kind} ${i}`, <NoticeView notice={notice} />]),
  ["the new-session box, before its read", <NewTaskView workspaces={null} runAs={[PLAIN]} form={form} starting={false} notice={null} onChange={noop} onSubmit={noop} />],
  ["the new-session box, read failed", <NewTaskView workspaces="failed" runAs={[PLAIN]} form={form} starting={false} notice={null} onChange={noop} onSubmit={noop} />],
  ...(["ready", "none", "missing", "too-old", "unreadable"] as WorkspacesState[]).flatMap((state): [string, ReactElement][] =>
    [false, true].map((starting): [string, ReactElement] => [
      `the new-session box, ${state}${starting ? ", starting" : ""}`,
      <NewTaskView
        workspaces={workspaces(state)}
        runAs={[PLAIN, { id: "shirabe:work-on", label: "work-on" }]}
        form={form}
        starting={starting}
        notice={null}
        makeNotice={makeNotices[2] ?? null}
        unreadable={[record({ unreadable: true, file: "m9.json", no_retry: "unreadable" })]}
        onChange={noop}
        onSubmit={noop}
      />,
    ]),
  ),
  ...(["gh-missing", "not-signed-in", "unknown"] as const).map((problem): [string, ReactElement] => [
    `the new-session box, its GitHub notice, ${problem}`,
    <NewTaskView workspaces={workspaces("ready")} runAs={[PLAIN]} form={form} starting={false} notice={null} github={problem} onChange={noop} onSubmit={noop} />,
  ]),
  ...startNotices.map((notice): [string, ReactElement] => [`a start notice, ${notice.kind}`, <StartNoticeView notice={notice} />]),
  ["the make form", <MakeFormView fields={fields} making={false} notice={null} onChange={noop} onBack={noop} onSubmit={noop} />],
  ["the make form, refused fields", <MakeFormView fields={fields} errors={errors} making={true} notice={null} onChange={noop} onBack={noop} onSubmit={noop} />],
  ...makeNotices.map((notice): [string, ReactElement] => [`a make notice, ${notice.kind}`, <MakeNoticeView notice={notice} />]),
  ["a make, starting", <MakeView run={run("make", false)} />],
  ["a make, running", <MakeView run={run("make", true)} />],
  ["a retry, running", <MakeView run={run("retry", true)} />],
  ["a record", recordView(record({}), false)],
  ["a record, confirming", recordView(record({}), true)],
  ["a record, cut off", recordView(record({ running: "make", last: null }), false)],
  ["a record, retry running", recordView(record({ running: "retry", retry_repo: "org/one" }), false)],
  ["a record, no retry", recordView(record({ no_retry: "instance-unknown" }), false)],
  ["a record, not listed", recordView(record({ listed: false, repos: [], lines: ["org/one"], no_retry: "not-listed" }), false)],
  ["a record, unreadable", recordView(record({ unreadable: true, file: "m9.json", no_retry: "unreadable" }), false)],
  ["a record, unreadable, confirming", recordView(record({ unreadable: true, file: "m9.json", no_retry: "unreadable" }), true)],
];

test("no view says \"task\" in its text or in an attribute a screen reader speaks", () => {
  for (const [name, view] of views) {
    const html = renderToStaticMarkup(view);
    assert.deepEqual(inWords(html), [], `${name}: ${html}`);
  }
});

test("\"Waiting on a background task\" is rendered, and is the only \"task\" a person reads", () => {
  for (const [name, view] of views.filter(([n]) => n.includes("background task") || n.includes("whole wait"))) {
    const html = renderToStaticMarkup(view);
    assert.ok(html.includes(WAIT_TASK), `${name} draws the line: ${html}`);
    assert.deepEqual(inWords(html), [], name);
  }
  assert.ok(sourceFiles(src).some((f) => readFileSync(f, "utf8").includes(`"${WAIT_TASK}"`)), "the line is a string in src/");
});

test("the views say \"session\" where they name one", () => {
  const said = (view: ReactElement) => readWords(renderToStaticMarkup(view)).join("\n");
  assert.match(said(<TaskList list={empty} rail={railFor(empty)} selected={null} failed={false} onSelect={noop} />), /No sessions yet\./);
  assert.match(said(<TaskList list={empty} rail={railFor(empty)} selected={null} failed={false} onSelect={noop} />), /\nSessions(\n|$)/);
  assert.match(said(<TaskList list={null} rail={railFor(null)} selected={null} failed={false} onSelect={noop} />), /Loading sessions\.\.\./);
  assert.match(said(<Conversation name="x" conversation={null} state="gone" />), /This session is no longer listed\./);
  assert.match(said(<Conversation name="x" conversation={null} state="shown" presenceFailed />), /this session may be treated as unattended/);
  assert.match(said(<MessageBox taskId="x" fetchFn={noFetch} mark="working" />), /The session is working/);
  assert.match(said(<StartNoticeView notice={{ kind: "started" }} />), /The session shows in the list/);
  const box = said(<NewTaskView workspaces={workspaces("ready")} runAs={[PLAIN]} form={form} starting={false} notice={null} onChange={noop} onSubmit={noop} />);
  assert.equal(box.split("New session").length - 1, 2, "the box's heading and its spoken name");
  // The home view and the page around it: the counts' place, the button that
  // opens the form, the line beside it, and the rail's button.
  assert.match(said(<Home list={empty} rail={railFor(empty)} onSelect={noop} onNew={noop} />), /No sessions yet\./);
  const homeView = said(<Home list={list} rail={railFor(list)} onSelect={noop} onNew={noop} />);
  assert.match(homeView, /New session/);
  assert.match(homeView, /or pick a session on the left to read its conversation/);
  // The page before its first read draws the top bar, the rail's button, the
  // home view's and the form, hidden but in the markup: none says the word.
  const page = said(<App fetchFn={noFetch} />);
  assert.equal(page.split("New session").length - 1, 4, "the rail's button, the home view's, the form's heading and its spoken name");
  assert.match(page, /bunki, home/);
});

test("a planted \"task\" in a view's text or in a spoken attribute is caught", () => {
  const plants: [string, ReactElement][] = [
    ["text", <p>One task is running.</p>],
    ["upper case", <h2>TASKS</h2>],
    ["inside a word", <p>Multitasking</p>],
    ["aria-label", <nav aria-label="Tasks" />],
    ["placeholder", <input placeholder="Name the task" />],
    ["title", <button title="Start a task">Start</button>],
    ["alt", <img alt="A task" />],
    ["text beside the background task line", <p>Waiting on a background task. One task is running.</p>],
    ["the background task line going on into another word", <p>Waiting on a background tasks</p>],
    ["the background task line in a label", <button aria-label="Waiting on a background task-list">Open</button>],
    ["a value passed in", <TaskList list={{ ...empty, problems: [{ subject: "niwa", error: "no task" }] }} rail={railFor(empty)} selected={null} failed={false} onSelect={noop} />],
  ];
  for (const [name, view] of plants) {
    assert.notDeepEqual(inWords(renderToStaticMarkup(view)), [], `the ${name} plant wasn't caught`);
  }
  // What isn't read is left alone.
  const clean = <nav className="task-list" id="new-task" data-task="1"><button className="task selected">fix-report</button></nav>;
  assert.deepEqual(inWords(renderToStaticMarkup(clean)), []);
});

// WIRE are the names inside a string that the page sends or matches and no
// person reads.
const WIRE = ["bunki.task-list/v1", "/api/tasks"];

// UNREAD are the attributes whose value is a name for the stylesheet or the
// page's own wiring, never read out.
const UNREAD = new Set(["className", "id", "htmlFor", "key"]);

// scan lists the places in one source file where a person could read the
// word: JSX text and every string that isn't an import path, a type, a class
// name or id, or a wire name. The mode value "task" is excused as a whole
// string outside JSX, and the background task line as a whole string.
export function scan(fileName: string, text: string): string[] {
  const kind = fileName.endsWith(".tsx") ? ts.ScriptKind.TSX : ts.ScriptKind.TS;
  const sf = ts.createSourceFile(fileName, text, ts.ScriptTarget.Latest, true, kind);
  const found: string[] = [];
  const report = (node: ts.Node, what: string) => {
    const { line } = sf.getLineAndCharacterOfPosition(node.getStart(sf));
    found.push(`${fileName}:${line + 1}: ${what.trim()}`);
  };
  const inJsx = (node: ts.Node): "unread" | "read" | "none" => {
    for (let p: ts.Node | undefined = node.parent; p !== undefined; p = p.parent) {
      if (ts.isJsxAttribute(p)) {
        return UNREAD.has(p.name.getText(sf)) ? "unread" : "read";
      }
      if (ts.isJsxExpression(p) && !ts.isJsxAttribute(p.parent)) {
        return "read";
      }
      if (ts.isFunctionLike(p)) {
        return "none";
      }
    }
    return "none";
  };
  const visit = (node: ts.Node) => {
    if (ts.isJsxText(node)) {
      if (WORD.test(node.text)) {
        report(node, node.text);
      }
      return;
    }
    if (ts.isStringLiteralLike(node) || ts.isTemplateHead(node) || ts.isTemplateMiddle(node) || ts.isTemplateTail(node)) {
      const parent = node.parent;
      const where = inJsx(node);
      const skipped =
        ts.isImportDeclaration(parent) || ts.isExportDeclaration(parent) || ts.isLiteralTypeNode(parent) || where === "unread";
      let rest = node.text;
      for (const name of WIRE) {
        rest = rest.split(name).join(" ");
      }
      const modeValue = node.text === "task" && where === "none";
      // The background task line is excused as the whole string it is.
      const phrase = node.text === WAIT_TASK;
      if (!skipped && !modeValue && !phrase && WORD.test(rest)) {
        report(node, node.text);
      }
      return;
    }
    ts.forEachChild(node, visit);
  };
  visit(sf);
  return found;
}

const src = join(dirname(fileURLToPath(import.meta.url)), "..", "src");

function sourceFiles(dir: string): string[] {
  return readdirSync(dir, { withFileTypes: true }).flatMap((e) =>
    e.isDirectory() ? sourceFiles(join(dir, e.name)) : /\.(ts|tsx)$/.test(e.name) ? [join(dir, e.name)] : [],
  );
}

test("no source file has \"task\" where a person could read it", () => {
  const files = sourceFiles(src);
  // A scan that found no files would pass saying nothing.
  for (const name of ["App.tsx", "TaskList.tsx", "NewTask.tsx", "MessageBox.tsx", "Conversation.tsx", "api.ts"]) {
    assert.ok(files.includes(join(src, name)), `${name} wasn't scanned`);
  }
  assert.deepEqual(files.flatMap((f) => scan(f, readFileSync(f, "utf8"))), []);
});

test("the stylesheet puts no \"task\" on the page", () => {
  // Class selectors keep the word; text a rule's content adds would be read.
  const css = readFileSync(join(src, "styles.css"), "utf8");
  assert.deepEqual(css.match(/content\s*:[^;}]*task[^;}]*/gi) ?? [], []);
});

test("a planted \"task\" in a source file is caught where it could be read", () => {
  const plants: [string, string][] = [
    ["text.tsx", `export const A = () => <p>No tasks yet.</p>;`],
    ["label.tsx", `export const A = () => <nav aria-label="Tasks" />;`],
    ["title.tsx", `export const A = () => <button title={"Start a task"}>Start</button>;`],
    ["placeholder.tsx", `export const A = () => <input placeholder="Name the task" />;`],
    ["sentence.ts", `export const GONE = "This task is no longer listed.";`],
    ["upper.ts", `export const HEAD = "TASKS";`],
    ["template.ts", "export const line = (n: number) => `${n} tasks are running`;"],
    ["plain-template.ts", "export const line = `No tasks yet.`;"],
    ["labels.ts", `export const labels = { gone: "Task gone" };`],
    ["choice.tsx", `export const A = ({ n }: { n: number }) => <p>{n === 1 ? "task" : "tasks"}</p>;`],
    ["after-route.ts", `export const line = "/api/tasks answers each task";`],
    ["label-choice.tsx", `export const A = ({ on }: { on: boolean }) => <nav aria-label={on ? "task" : "none"} />;`],
    ["background-more.ts", `export const LINE = "Waiting on a background task list";`],
    ["background-other.ts", `export const LINE = "A background task";`],
    ["background-jsx.tsx", `export const A = () => <p>Waiting on a background task</p>;`],
  ];
  for (const [name, text] of plants) {
    assert.notDeepEqual(scan(`planted/${name}`, text), [], `the ${name} plant wasn't caught`);
  }
  const clean: [string, string][] = [
    ["names.tsx", `import { TaskList } from "./TaskList"; export const A = () => <TaskList className="task-list" id="new-task" />;`],
    ["class-choice.tsx", `export const A = ({ on }: { on: boolean }) => <button className={on ? "task selected" : "task"}>Open</button>;`],
    ["label-for.tsx", `export const A = () => <label htmlFor="new-task-name">Name (optional)</label>;`],
    ["routes.ts", "export const a = \"/api/tasks\"; export const b = (id: string) => `/api/tasks/${id}/held`; export const c = \"bunki.task-list/v1\";"],
    ["mode.ts", `export type Mode = "task" | "make-form"; export const first: Mode = "task"; export const isFirst = (m: Mode) => m === "task";`],
    ["handler.tsx", `export const A = ({ go }: { go: (m: string) => void }) => <button onClick={() => go("task")}>Back</button>;`],
    ["comment.ts", `// the selected task\nexport const a = 1;`],
    ["field.ts", `export const tasks = (list: { tasks: string[] }) => list.tasks;`],
  ];
  for (const [name, text] of clean) {
    assert.deepEqual(scan(`planted/${name}`, text), [], `the ${name} plant is a name nobody reads`);
  }
});
