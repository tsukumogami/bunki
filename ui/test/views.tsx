// The page's views, each rendered from fixtures, for the tests that hold a
// rule over all of them: words.test.tsx (what a person reads) and
// answers.test.tsx (how a control answers the pointer). A view added to the
// page goes in the list here once, and both read it.
import type { ReactElement } from "react";
import type { AskState } from "../src/askStates";
import { AgentsList } from "../src/AgentsTab";
import type { AgentsRead } from "../src/agents";
import type { Talk } from "../src/agentTalk";
import { AgentView } from "../src/AgentView";
import { App } from "../src/App";
import { Chooser, READING_WORKSPACES, WORKSPACES_HEADING } from "../src/Chooser";
import { Conversation } from "../src/Conversation";
import { WaitItems } from "../src/ConversationHeader";
import { FIND } from "../src/FindField";
import { Folded } from "../src/folded";
import { HandOffNotice } from "../src/HandOffNotice";
import { Icon } from "../src/Icon";
import type { RootLineage, TreeRead } from "../src/lineage";
import { MakeFormView, MakeNoticeView, type MakeNotice } from "../src/MakeForm";
import { MakeView, RecordView } from "../src/MakeView";
import { Drafts } from "../src/drafts";
import { HeldView, MessageBox, NoticeView, type Notice } from "../src/MessageBox";
import { FoldButton, IconBar, ListMenu, type MenuItem } from "../src/Menu";
import { ASK_REMOVE, HIDE_TOOLS, MORE, MoreMenu } from "../src/MoreMenu";
import { NeedItem } from "../src/NeedItem";
import type { Pressed } from "../src/answerPress";
import { NewTaskView, PLAIN, StartNoticeView, StartWarningsView, type StartNotice } from "../src/NewTask";
import { SHOW_ALL } from "../src/OpenAsk";
import { PermissionCard } from "../src/PermissionCard";
import { QuestionSlot } from "../src/QuestionCard";
import { RemoveCard, RemoveNotice } from "../src/RemoveQuestion";
import { Rows } from "../src/Rows";
import { SetupBand } from "../src/SetupBand";
import { PaneButton, SidePane, type PaneTab } from "../src/SidePane";
import type { StepLineState } from "../src/StepLine";
import { StepsTab } from "../src/StepsTab";
import { Start } from "../src/Start";
import { HeldElsewhere, TaskList } from "../src/TaskList";
import { WaitingCount } from "../src/WaitingScreen";
import { WorkingLine } from "../src/WorkingLine";
import { sessionWait, WAIT_TASK, type SessionWait } from "../src/waits";
import { ALL_WORKSPACES, NEW_WINDOW } from "../src/WorkspaceMenu";
import type {
  CallFact,
  Card,
  Conversation as ConversationDoc,
  ConversationStatus,
  Held,
  HeldState,
  MakeRecord,
  MakeRepo,
  MakeRun,
  Mark,
  Need,
  Question,
  StepRun,
  TaskList as TaskListDoc,
  Workspaces,
  WorkspacesState,
} from "../src/types";
import { SENTENCES, type CallText } from "../src/output";
import { CallBody, OutputTab, type OpenOutput } from "../src/OutputTab";
import { call, change, ran as tools, read } from "./calls";
import { WholeHeader } from "./wholeheader";
import { Overview, WaitingScreen } from "./homeview";
import { allNeedsRead, railFor } from "./railfor";

export const noop = () => {};
export const noFetch = () => Promise.reject(new Error("no fetch in this test"));

export const marks: Mark[] = ["working", "your_turn", "not_running", "unknown"];
// refusals are niwa's reasons for not taking a message.
export const refusals = ["instance-gone", "job-entry-gone", "transcript-gone", "unknown-target"];
export const heldStates: HeldState[] = ["waiting", "sending", "delivered", "returned"];

export function held(state: HeldState): Held {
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

export const list: TaskListDoc = {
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
    ...[...refusals, "some-later-reason"].map((reason, i) => ({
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

export const empty: TaskListDoc = { schema: "bunki.task-list/v1", mode: "listing", problems: [], tasks: [] };
export const working: TaskListDoc = { ...list, tasks: list.tasks.filter((t) => t.mark === "working") };

export function conversation(status: ConversationStatus): ConversationDoc {
  return {
    schema: "bunki.conversation/v1",
    task: { id: "dispatch-0", name: "fix-report-0" },
    status,
    error: "/x: denied",
    items: [
      { id: "u1", kind: "prompt", time: "2026-11-30T10:00:05Z", text: "Fix the report export.", request: true },
      { id: "u2", kind: "prompt", text: "And the changelog.", request: false },
      tools("b1", "Read"),
      tools("b2", "Read", "Read", "Edit"),
      { id: "c1", kind: "closing", time: "2026-11-30T10:01:00Z", text: "Done." },
      { id: "n1", kind: "no_closing" },
      { id: "line@9", kind: "omitted" },
    ],
  };
}

export function workspaces(state: WorkspacesState): Workspaces {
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

export const repos: MakeRepo[] = [
  { name: "org/one", state: "failed", reason: "auth", detail: "permission denied", sentence: "niwa couldn't sign in to clone it." },
  { name: "org/two", state: "cloned", reason: "", detail: "" },
  { name: "org/three", state: "not-tried", reason: "", detail: "" },
  { name: "org/four", state: "cloning", reason: "", detail: "" },
];

export function run(kind: "make" | "retry", started: boolean): MakeRun {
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

export function record(over: Partial<MakeRecord>): MakeRecord {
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

export const recordNotice = { repo: "org/one", sentence: "bunki didn't start this retry.", detail: "no answer" };

export const notices: Notice[] = [
  { kind: "sent", text: "Done?", declined: [{ tool: "Bash", label: "rm -rf build" }] },
  { kind: "held", waits: true },
  { kind: "held", waits: false },
  { kind: "refused", sentence: "niwa refused this message.", detail: "exit status 1" },
  { kind: "unreadable", sentence: "bunki couldn't read niwa's answer." },
  { kind: "not-sent" },
  { kind: "withdraw-failed" },
];

// drafted is a message box's text, typed and not sent.
function drafted(): Drafts {
  const drafts = new Drafts();
  drafts.change("dispatch-0", () => ({ text: "And add tests." }));
  return drafts;
}

export const startNotices: StartNotice[] = [
  { kind: "started" },
  { kind: "refused", sentence: "niwa refused this request.", detail: "exit status 1" },
  { kind: "unreadable", sentence: "bunki couldn't read niwa's answer." },
  { kind: "not-sent" },
];

export const makeNotices: MakeNotice[] = [
  { kind: "refused", sentence: "niwa refused this make.", detail: "exit status 1" },
  { kind: "unreadable", sentence: "bunki couldn't read niwa's answer." },
  { kind: "not-finished", sentence: "Not every repository was cloned.", repos },
  { kind: "not-sent" },
];

export const form = { workspace: "/ws/tools", runAs: PLAIN.id, name: "", text: "" };
export const fields = { name: "tools", repos: "org/one\norg/two", folder: "/ws/tools" };
export const errors = { name: "Give the workspace a name.", repos: "List between 1 and 20 repositories.", lines: [{ line: 2, sentence: "This line can't be used." }], folder: "Give the full path." };
export const store = { get: () => null, set: noop, clear: noop };

export function recordView(r: MakeRecord, confirming: boolean): ReactElement {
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

// waiting is a stopped session's wait with an item of every kind, the
// background task's included, so the line and the list say each.
export const waiting: SessionWait = sessionWait(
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
export const backgroundTask: SessionWait = { kind: "other", mark: "wait", line: WAIT_TASK };
export const listWaits = new Map(list.tasks.map((t): [string, SessionWait] => [t.id, backgroundTask]));

const WS = "/ws";
const answeredRoot = new Map<string, RootLineage>([[WS, { state: "ok", links: [{ id: "worker", parent: "lead" }] }]]);
const treeTasks: TaskListDoc = {
  ...empty,
  tasks: (
    [
      ["lead", "your_turn"],
      ["worker", "your_turn"],
      ["asker", "waiting"],
      ["ender", "your_turn"],
      ["busy", "working"],
    ] as [string, Mark][]
  ).map(([id, mark]) => ({ id, name: id, created: "2026-11-30T10:00:00Z", agent: "claude", workspace_root: WS, mark })),
};
const openNeed: Need = {
  identity: "lead/1",
  need_kind: "ask",
  text: "Which of the two should go first?",
  shortened: true,
  full_text: "Which of the two should go first, and why?",
  notify_text: "Which of the two should go first?",
  choices: [{ label: "Yes", label_shortened: false, meaning: "confirmed", meaning_shortened: false }],
  age_seconds: 60,
  raised_by: { name: "anchor-worker", task_id: "worker" },
};
// An ask opened in its place, which takes a click on its first line, so it's
// drawn as the band and the Waiting screen draw it.
const wholeAsk: Need = {
  ...openNeed,
  content: {
    status: "read",
    needed: { text: "Pick which change goes first", shortened: false },
    context: { text: "Two changes are ready.", shortened: true, full_text: "Two changes are ready, and each waits for the other." },
    problem: { text: "They touch the same file.", shortened: false },
    command: "git merge --ff-only first",
    options: [{ label: { text: "Yes", shortened: false }, reason: { text: "It's the smaller one.", shortened: false } }],
    waiting: [{ text: "The release", shortened: false }],
  },
};
function askView(className: "home-need", state: Partial<AskState>): ReactElement {
  return (
    <NeedItem
      need={wholeAsk}
      unchecked={true}
      lost={false}
      states={{ of: () => ({ open: true, all: false, ...state }), change: noop }}
      stop="none"
      raiser={undefined}
      target="top"
      onSelect={noop}
      now={Date.now()}
      className={className}
    />
  );
}
// answeringView is a question with its options as buttons, answer being how far
// the person is with it.
function answeringView(answer: AskState["answer"], more: { gone?: boolean; lost?: boolean } = {}): ReactElement {
  const [first, ...others] = wholeAsk.choices;
  const need: Need = { ...wholeAsk, choices: [...(first === undefined ? [] : [{ ...first, key: "yes" }]), ...others.map((c) => ({ ...c, own_words: true }))] };
  return (
    <NeedItem
      need={need}
      unchecked={false}
      lost={more.lost === true}
      states={{ of: () => ({ open: false, all: false, look: "yes", answer }), change: noop }}
      onAnswer={noop}
      gone={more.gone}
      stop="none"
      raiser={undefined}
      target="top"
      onSelect={noop}
      now={Date.now()}
      className="home-need"
    />
  );
}
const picked = { key: "yes", label: { text: "Yes", shortened: false } };
const pressedViews: Pressed[] = [
  { result: "recorded" },
  { result: "recorded", notUploaded: true, command: "koto session upload one" },
  { result: "answered", answer: { text: "No", shortened: false } },
  { result: "not_known" },
  { result: "not_sent", why: "gone" },
  { result: "not_sent", why: "pressing" },
  { result: "not_sent", why: "turned_down" },
  ...["not_checked", "unreachable", "timeout", "throttled"].map((reason): Pressed => ({ result: "not_recorded", reason, tryAgain: true })),
  ...["update_koto", "passed_on", "settings", "elsewhere", "store_mismatch", "upload_owed", "denied", "unreadable", "copied_home", "other_answer", "closed", "not_taken", "refused"].map((reason): Pressed => ({ result: "not_recorded", reason })),
  { result: "not_recorded", reason: "copied_home", command: "koto config set machine two" },
];
const treeNeeds = new Map<string, TreeRead>([
  ...allNeedsRead(treeTasks.tasks),
  ["lead", { state: "ok", needs: [openNeed], unread: true, familyUnread: false }],
]);
const treeRail = railFor(treeTasks, { lineage: answeredRoot, needs: treeNeeds });
const card: Card = { id: "r1", tool: "Bash", text: "make test", raised_at: "2026-11-30T10:00:00Z", shortened: false, touches_bunki: false };
const linked: ConversationDoc = {
  ...conversation("ok"),
  earlier: true,
  items: [{ id: "c9", kind: "closing", time: "2026-11-30T10:02:00Z", text: "Opened [the change](https://example.com/1), see https://example.com/2 and <https://example.com/3>." }],
};

const question: Question = {
  id: "q1",
  raised_at: "2026-11-30T10:00:00Z",
  questions: [
    {
      header: "Format",
      text: "Which report format ships first?",
      multiple: false,
      options: [
        { label: "CSV", description: "Opens in any spreadsheet.", preview: "id,total" },
        { label: "JSON", description: "" },
      ],
    },
    { header: "", text: "Which checks run?", multiple: true, options: [{ label: "All", description: "" }, { label: "Changed files", description: "" }] },
  ],
};
const noAnswer = () => Promise.reject(new Error("no answer in this test"));

// Place is where the window draws a view: in the rail, in the main area, on the
// panel over both, or as the whole page. Each has colours of its own.
export type Place = "rail" | "main" | "panel" | "page";

const agentsView = (read: AgentsRead, lost = false) => <AgentsList read={read} session="fix-report" lost={lost} onOpen={noop} />;
// agents has one in each state, and one that another started.
const agents: AgentsRead = {
  kind: "list",
  more: 5,
  agents: [
    { id: "a1", name: "Read the notes", call: "c1", state: "working", at: "2026-12-17T20:05:00Z" },
    { id: "a2", name: "Check the links", parent: "a1", call: "c2", state: "finished", at: "2026-12-17T20:06:00Z" },
    { id: "a3", name: "Look for tests", call: "c3", state: "failed", at: "2026-12-17T20:04:00Z" },
    { id: "a4", name: "Count the pages", call: "c4", state: "stopped", at: "2026-12-17T20:03:00Z" },
    { id: "a5", name: "agent-5", state: "unknown" },
  ],
};

// menuItems has an item in each state the menu and the bar can draw.
const menuItems: MenuItem[] = [
  { name: "new", label: "New session", short: "New", tip: "New session", onSelect: noop },
  { name: "waiting", label: "Waiting on you", short: "Waiting", tip: "What waits on you", onSelect: noop, badge: { text: "2", says: "2 waiting", kind: "waiting" } },
  { name: "chat", label: "Chat", short: "Chat", tip: "Back to the conversation", onSelect: noop, badge: { text: "1", says: "1 new reply", kind: "replies" } },
  { name: "overview", label: "Overview", short: "Overview", tip: "Overview of the sessions", onSelect: noop, current: true },
  { name: "workspaces", label: "Workspaces", short: "Workspaces", tip: "Workspaces", onSelect: noop, disabled: true },
  { name: "find", label: FIND, short: "Find", tip: FIND, onSelect: noop, barOnly: true },
];

// ran is what a session ran: every kind of call, in every state one can have.
// ranIn is the part of it in one state, the agent first.
const callStates: CallFact["state"][] = ["running", "background", "done", "failed", "denied", "stopped", "unknown"];
const ranIn = (state: CallFact["state"]): CallFact[] => [
  call("agent", "check the other readers", state),
  call("command", "Run the import tests", state),
  call("other", "Used Grep", state),
  read("reader/rows/read.go", state),
  read("reader/cells/read.go"),
  change("reader/rows/rows.go", state),
  change("reader/rows/blank.go"),
];
const ran = callStates.flatMap(ranIn);

// headers has the conversation's header, its menu and the question before a
// removal, in each state.
const refused = { sentence: "The session wasn't removed: it has work that isn't pushed.", detail: "branch main is ahead" };
const ranSteps: StepLineState = {
  status: "running",
  runs: [
    { id: "work-on-125", state: "running_the_tests", last_activity: "2026-12-16T22:52:03.101Z", history: [{ state: "entry", entered_at: "2026-12-16T22:46:48.956Z" }] },
    { id: "release-0", state: "draft", last_activity: "2026-12-16T22:00:00Z" },
  ],
};
const headers: [string, ReactElement][] = [
  ["a header with a step and its menu closed", <WholeHeader name="fix-report-0" mark="working" steps={ranSteps} menu={<MoreMenu button={{ current: null }} hasTools toolsShown={false} onTools={noop} onRemove={noop} />} />],
  ...marks.map((mark): [string, ReactElement] => [`a header, ${mark}`, <WholeHeader name="fix-report-0" mark={mark} />]),
  ...refusals.map((reason): [string, ReactElement] => [`a header of a session that's gone, ${reason}`, <WholeHeader name="fix-report-0" mark="your_turn" gone={reason} />]),
  [
    "a header with a whole wait",
    <>
      <WholeHeader name="x" mark="your_turn" wait={waiting} />
      <WaitItems lineId="line-id" wait={waiting} />
    </>,
  ],
  [
    "a header with everything that can fail under it",
    <WholeHeader name="x" mark="unknown" steps={{ status: "unreadable" }} presenceFailed unlisted loading notice={<RemoveNotice state="unknown" />} />,
  ],
  ...(["refused", "unknown"] as const).map((state): [string, ReactElement] => [`a removal's notice, ${state}`, <RemoveNotice state={state} sentence={refused.sentence} reason={<p className="detail cut-text">{refused.detail}</p>} />]),
  ...(["confirming", "removing"] as const).map((state): [string, ReactElement] => [`the removal's question, ${state}`, <RemoveCard state={state} railName="fix-report-0" onKeep={noop} onConfirm={noop} />]),
  // Only a laid out page can tell that a text is cut.
  [
    "a removal's notice with its reason cut, written out",
    <RemoveNotice
      state="refused"
      sentence={refused.sentence}
      reason={
        <>
          <p className="detail cut-text">{refused.detail}</p>
          <div className="cut-more">
            <button type="button" aria-expanded={false}>
              {SHOW_ALL}
            </button>
          </div>
        </>
      }
    />,
  ],
  // The menu opens on a press, which static markup can't make.
  [
    "the open menu, written out",
    <div className="more-menu" role="menu" aria-label={MORE}>
      <button type="button" role="menuitem" className="more-item">
        {HIDE_TOOLS}
      </button>
      <button type="button" role="menuitem" className="more-item more-remove">
        {ASK_REMOVE}
      </button>
      <button type="button" role="menuitem" className="more-item more-remove" disabled>
        {ASK_REMOVE}
      </button>
    </div>,
  ],
];

// talkOf is agent a2's conversation, as far as it was read.
const talkOf = (more: Partial<Talk> = {}): Talk => ({
  items: [
    { id: "t1", kind: "message", text: "Two pages link to a page that's gone.", time: "2026-12-17T20:06:10Z" },
    { id: "t2", kind: "burst", calls: 2, tools: ["Bash", "Read"], list: [call("command", "Look for the links", "done"), read("notes/links.md", "running")] },
    { id: "t3", kind: "asked", text: "Look at the pictures too.", time: "2026-12-17T20:07:00Z" },
    { id: "t4", kind: "burst", calls: 1, tools: ["Bash"], list: [call("command", "Look for the pictures", "running")] },
  ],
  first: { kind: "known", text: "Check every link in the notes." },
  earlier: false,
  earlierState: "idle",
  trouble: null,
  ...more,
});
const agentView = (id: string, talk: Talk, more: { read?: AgentsRead; lost?: boolean; callsShown?: boolean } = {}) => (
  <AgentView opened={{ id }} session="fix-report" read={agents} talk={{ watch: () => noop, get: () => talk, loadEarlier: noop, again: () => Promise.resolve({ ok: false, items: [] }) }} onBack={noop} {...more} />
);

// stepRuns are a workflow with its history, and one whose history can't be read.
export const stepRuns: StepRun[] = [
  {
    id: "work-on-125",
    state: "running_the_tests",
    last_activity: "2026-12-16T22:00:00Z",
    history: [
      { state: "entry", entered_at: "2026-12-16T21:00:00Z" },
      { state: "implementation", entered_at: "2026-12-16T21:10:00Z" },
      { state: "running_the_tests", entered_at: "2026-12-16T21:50:00Z" },
    ],
  },
  { id: "scope-9", state: "review", last_activity: "2026-12-16T20:00:00Z" },
];

export function stepsTab(steps: StepLineState | undefined, lost = false): [PaneTab] {
  return [{ name: "steps", label: "Steps", draw: (onGone) => <StepsTab steps={steps} lost={lost} onGone={onGone} now={Date.parse("2026-12-16T22:05:00Z")} timeZone="UTC" /> }];
}

const noCall = () => new Promise<never>(noop);
const readTwo: OpenOutput = {
  session: "dispatch-0",
  words: { text: "Read 2 files" },
  calls: [
    { id: "k1", kind: "read", words: { text: "Read", file: "reader/rows" }, note: "", state: "done" },
    { id: "k2", kind: "read", words: { text: "Read", file: "reader/header" }, note: "Failed", state: "failed" },
  ],
};
const callText: CallText = {
  schema: "bunki.call/v1",
  session: "dispatch-0",
  call: "k3",
  status: "ok",
  input: {
    parts: [
      { label: "command", text: "make test", left_out: 0 },
      { label: "removed", text: "stop", left_out: 0 },
      { label: "added", text: "go on", left_out: 0 },
    ],
  },
  result: { head: "3 passed", tail: "1 failed", left_out: 4096, images: 1, others: 2, rest_gone: true },
};

// views is every view the page has, in each state a fixture can put it in,
// with its place when that isn't the main area.
export const views: [string, ReactElement, Place?][] = [
  ["the page before its first read", <App fetchFn={noFetch} />, "page"],
  ["the page of a window on a workspace", <App fetchFn={noFetch} workspace={{ root: "/ws/tools", choose: noop, open: noop }} />, "page"],
  ["the page of a window with no workspace yet", <App fetchFn={noFetch} workspace={{ root: null, choose: noop, open: noop }} />, "page"],
  ["the start page", <Start fetchFn={noFetch} store={store} code={null} />],
  ["the pane beside a conversation, one workflow", <SidePane tabs={stepsTab({ status: "running", runs: [stepRuns[0]!] })} session="x" over={false} onSize={noop} />, "panel"],
  ["the pane beside a conversation, two tabs and several workflows", <SidePane tabs={[...stepsTab({ status: "running", runs: stepRuns }), { name: "other", label: "Other", draw: () => null }]} session="x" over={false} onSize={noop} />, "panel"],
  ["the enlarged pane, two tabs and several workflows", <SidePane tabs={[...stepsTab({ status: "running", runs: stepRuns }), { name: "other", label: "Other", draw: () => null }]} session="x" over={true} onSize={noop} />, "panel"],
  ["the pane, no workflow", <SidePane tabs={stepsTab({ status: "none" })} session="x" over={false} onSize={noop} />, "panel"],
  ["the pane, steps that can't be read", <SidePane tabs={stepsTab({ status: "unreadable" })} session="x" over={false} onSize={noop} />, "panel"],
  ["the pane, connection lost", <SidePane tabs={stepsTab({ status: "none" }, true)} session="x" over={false} onSize={noop} />, "panel"],
  ["the pane, before the first read", <SidePane tabs={stepsTab(undefined)} session="x" over={false} onSize={noop} />, "panel"],
  ["Overview, before the first read", <Overview list={null} rail={railFor(null)} onSelect={noop} onNew={noop} />],
  ["Overview, no sessions", <Overview list={empty} rail={railFor(empty)} onSelect={noop} onNew={noop} />],
  ["Overview, sessions waiting", <Overview list={list} rail={railFor(list, { names: new Map([["/ws", "tools"]]) })} onSelect={noop} onNew={noop} />],
  ["Overview, nothing waiting", <Overview list={working} rail={railFor(working)} onSelect={noop} onNew={noop} />],
  ["Overview, connection lost", <Overview list={list} rail={railFor(list, { lost: true })} onSelect={noop} onNew={noop} />],
  ...["", "dispatch", "no such name"].map((text): [string, ReactElement] => [
    `Overview beside a folded list, "${text}" sought`,
    <Folded value={true}>
      <Overview list={list} rail={railFor(list)} onSelect={noop} find={{ text, onText: noop }} />
    </Folded>,
  ]),
  ["the title bar's button while the pane is open", <PaneButton open={true} onPress={noop} button={{ current: null }} />, "rail"],
  ["the title bar's button while the pane is folded", <PaneButton open={false} onPress={noop} button={{ current: null }} />, "rail"],
  ["the button that folds the list", <FoldButton folded={false} onToggle={noop} button={{ current: null }} />, "rail"],
  ["the list's menu", <ListMenu items={menuItems} />, "rail"],
  ["the bar of icons", <IconBar items={menuItems} />, "rail"],
  // Written out like the header's menu above.
  [
    "the workspace's name and its open menu, written out",
    <header className="topbar">
      <div className="topbar-place">
        <button type="button" className="topbar-workspace">
          <span className="topbar-name">heron</span>
        </button>
        <div className="more-menu workspace-menu" role="menu" aria-label={WORKSPACES_HEADING}>
          <p className="menu-sentence" role="status">
            {READING_WORKSPACES}
          </p>
          <div className="menu-workspaces" role="group" aria-label={WORKSPACES_HEADING}>
            <button type="button" role="menuitemradio" aria-checked className="more-item">
              <span className="menu-check">
                <Icon name="check" />
              </span>
              <span className="menu-text">
                heron <span className="menu-root">/work/heron</span>
              </span>
            </button>
            <button type="button" role="menuitemradio" aria-checked={false} className="more-item">
              <span className="menu-check" />
              <span className="menu-text">wren</span>
            </button>
          </div>
          <div className="menu-line" role="separator" />
          <button type="button" role="menuitem" className="more-item">
            <span className="menu-check" />
            <span className="menu-text">{NEW_WINDOW}</span>
          </button>
          <button type="button" role="menuitem" className="more-item">
            <span className="menu-check" />
            <span className="menu-text">{ALL_WORKSPACES}</span>
          </button>
        </div>
      </div>
    </header>,
    "rail",
  ],
  ["the Waiting screen, sessions waiting", <WaitingScreen rail={railFor(list, { names: new Map([["/ws", "tools"]]) })} onSelect={noop} />],
  ["the Waiting screen, nothing waiting", <WaitingScreen rail={railFor(working)} onSelect={noop} />],
  ["the Waiting screen, connection lost", <WaitingScreen rail={railFor(list, { lost: true })} onSelect={noop} />],
  ["the Waiting screen, a tree with a need and a question", <WaitingScreen rail={treeRail} onSelect={noop} fetchFn={noFetch} />],
  ["the count, sessions waiting", <WaitingCount waiting={railFor(list).waiting} lost={false} current={false} onOpen={noop} />, "rail"],
  ["the count, on its screen", <WaitingCount waiting={railFor(list).waiting} lost={false} current={true} onOpen={noop} />, "rail"],
  ["the count, nothing found so far", <WaitingCount waiting={railFor(null).waiting} lost={false} current={false} onOpen={noop} />, "rail"],
  ["the list, loading", <TaskList list={null} rail={railFor(null)} selected={null} failed={false} onSelect={noop} />, "rail"],
  ["the list, empty", <TaskList list={empty} rail={railFor(empty)} selected={null} failed={false} onSelect={noop} />, "rail"],
  ["the list, filled", <TaskList list={list} rail={railFor(list)} selected="dispatch-0" failed={false} onSelect={noop} fetchFn={noFetch} />, "rail"],
  ["the list, each session waiting on a background task", <TaskList list={list} rail={railFor(list)} waits={listWaits} selected={null} failed={false} onSelect={noop} />, "rail"],
  ["a conversation's header with a whole wait", <Conversation name="x" mark="your_turn" wait={waiting} conversation={null} state="loading" />],
  ["the list, not responding", <TaskList list={list} rail={railFor(list)} selected={null} failed={true} onSelect={noop} />, "rail"],
  ["the list, connection lost", <TaskList list={list} rail={railFor(list, { lost: true })} selected={null} failed={true} lost={true} onSelect={noop} />, "rail"],
  [
    "the list, a workspace whose tree can't be read",
    <TaskList list={list} rail={railFor(list, { lineage: new Map([["/ws", { state: "unreadable" }]]) })} selected={null} failed={false} onSelect={noop} />,
    "rail",
  ],
  [
    "the list, flat, one session selected",
    <TaskList list={list} rail={railFor(list)} selected="dispatch-0" failed={false} onSelect={noop} viewStore={{ get: () => "flat", set: noop }} />,
    "rail",
  ],
  [
    "the list, flat",
    <TaskList list={list} rail={railFor(list)} selected={null} failed={false} onSelect={noop} viewStore={{ get: () => "flat", set: noop }} />,
    "rail",
  ],
  ...heldStates.map((state): [string, ReactElement, Place] => [
    `a held message for a session no longer listed, ${state}`,
    <HeldElsewhere item={{ id: "left", name: "left", held: held(state) }} fetchFn={noFetch} />,
    "rail",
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
    "a conversation whose session can be removed",
    <Conversation
      name="fix-report-0"
      mark="your_turn"
      conversation={conversation("ok")}
      state="shown"
      removal={{ taskId: "fix-report-0", railName: "fix-report-0", fetchFn: noFetch, onRemoved: noop, onReadList: noop }}
    />,
  ],
  ...headers,
  ...refusals.map((reason): [string, ReactElement] => [
    `a conversation whose session is gone, ${reason}`,
    <Conversation name="fix-report-0" mark="your_turn" gone={reason} conversation={conversation("ok")} state="shown" />,
  ]),
  ...marks.map((mark): [string, ReactElement] => [
    `the message box, ${mark}`,
    <MessageBox taskId="dispatch-0" fetchFn={noFetch} mark={mark} held={held("waiting")} />,
  ]),
  ["a session's question", <QuestionSlot question={question} onAnswer={noAnswer} />],
  ["a session's question, one to answer in its terminal", <QuestionSlot question={{ ...question, answer_in_session: "for_record" }} onAnswer={noAnswer} />],
  ...(["working", "waiting"] as const).map((mark): [string, ReactElement] => [
    `the message box with a text in it, ${mark}`,
    <MessageBox taskId="dispatch-0" fetchFn={noFetch} mark={mark} drafts={drafted()} />,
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
  ["a start's warnings", <StartWarningsView warnings={{ lines: ["niwa: a repository was skipped"], leftOut: 1, cutShort: true }} onDismiss={noop} />],
  ["a start's warnings, over a conversation", <StartWarningsView warnings={{ lines: ["niwa: a repository was skipped"], leftOut: 1, cutShort: true }} onDismiss={noop} over />],
  ["the make form", <MakeFormView fields={fields} making={false} notice={null} onChange={noop} onBack={noop} onSubmit={noop} />],
  ["the make form, empty, with shirabe installed", <MakeFormView fields={{ name: "", repos: "", folder: "" }} making={false} notice={null} onChange={noop} onBack={noop} onSubmit={noop} skillsInstalled={true} />],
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
  [
    "the list, a tree with a need, a question and an ended turn",
    <TaskList list={treeTasks} rail={treeRail} selected="lead" failed={false} onSelect={noop} />,
    "rail",
  ],
  ["the list, a waiting session selected", <TaskList list={treeTasks} rail={treeRail} selected="asker" failed={false} onSelect={noop} />, "rail"],
  ["the list, a session whose turn ended selected", <TaskList list={treeTasks} rail={treeRail} selected="ender" failed={false} onSelect={noop} />, "rail"],
  ["the list, the session that raised a question selected", <TaskList list={treeTasks} rail={treeRail} selected="worker" failed={false} onSelect={noop} />, "rail"],
  ["Overview, a tree with a need and a question", <Overview list={treeTasks} rail={treeRail} onSelect={noop} onNew={noop} fetchFn={noFetch} />],
  ["an open ask on the Waiting screen, its command copied", askView("home-need", { all: true, copied: { what: "command", result: "copied" } })],
  ["an open ask on the Waiting screen", askView("home-need", {})],
  ["a question with its options", answeringView(undefined)],
  ["a question with its options, bunki-core not reached", answeringView(undefined, { lost: true })],
  ["a question, its answer to be confirmed", answeringView({ ...picked, step: "confirm" })],
  ["a question, its answer being sent", answeringView({ ...picked, step: "sending" })],
  ...pressedViews.flatMap((pressed, i) =>
    [false, true].map((gone): [string, ReactElement] => [`a question${gone ? " that left the list" : ""}, what came of its answer, ${pressed.result} ${i}`, answeringView({ ...picked, step: "done", pressed }, { gone })]),
  ),
  ["an open ask on the Waiting screen, a copy failed", askView("home-need", { all: true, copied: { what: "pending", result: "failed" } })],
  [
    "a conversation with a permission card, links and earlier messages",
    <Conversation
      name="fix-report-0"
      mark="waiting"
      conversation={linked}
      state="shown"
      earlier={{ state: "idle", onLoad: noop }}
      card={<PermissionCard taskId="dispatch-0" card={card} fetchFn={noFetch} onAnswered={noop} />}
    />,
  ],
  [
    "a permission card, shortened",
    <PermissionCard taskId="dispatch-0" card={{ ...card, shortened: true, full_text: "make test && make lint" }} fetchFn={noFetch} onAnswered={noop} />,
  ],
  ["a hand-off notice", <HandOffNotice notice={{ kind: "dialog", attach: "claude attach 1" }} />],
  ["the Output tab with nothing open", <OutputTab open={undefined} live connected read={noCall} onPick={noop} />, "panel"],
  ["the Output tab, a row of several calls", <OutputTab open={readTwo} live connected read={noCall} onPick={noop} />, "panel"],
  ["the Output tab, one call of several", <OutputTab open={{ ...readTwo, picked: "k2" }} live connected read={noCall} onPick={noop} />, "panel"],
  ["a call's text in the Output tab", <CallBody said={undefined} doc={callText} call={{ kind: "command", state: "done", words: { text: "Ran the import tests" } }} />, "panel"],
  ["a call's text that couldn't be read", <CallBody said={SENTENCES.unreadable} doc={undefined} call={{ kind: "command", state: "done", words: { text: "Ran the import tests" } }} onAgain={noop} />, "panel"],
  ["the agents of a session, one in each state", agentsView(agents)],
  ...["a1", "a2", "a3", "a4", "a5"].map((id): [string, ReactElement] => [`agent ${id} opened`, agentView(id, talkOf())]),
  ["an agent opened, what it ran hidden", agentView("a2", talkOf(), { callsShown: false })],
  ["an agent opened, not read yet", agentView("a2", talkOf({ items: null, first: { kind: "reading" } }))],
  ["an agent opened, its start further back", agentView("a2", talkOf({ first: { kind: "further" }, earlier: true }))],
  ["an agent opened, earlier messages unread", agentView("a2", talkOf({ earlier: true, earlierState: "failed" }))],
  ["an agent opened, the connection lost", agentView("a1", talkOf(), { lost: true })],
  ["an agent opened, unreadable", agentView("a2", talkOf({ trouble: "unreadable" }))],
  ["an agent opened, its record gone", agentView("a2", talkOf({ trouble: "nothing" }))],
  ["an agent opened, nothing recorded", agentView("a2", talkOf({ items: null, trouble: "nothing" }))],
  ["an agent opened, not in the list", agentView("a9", talkOf({ items: null, trouble: "gone" }))],
  ["an agent opened, not known", agentView("a2", talkOf({ items: null, trouble: "gone" }))],
  ["the agents of a session, one left out", agentsView({ ...agents, more: 1 })],
  ["a session with no agents", agentsView({ kind: "none" })],
  ["a session's agents, not read yet", agentsView({ kind: "reading" })],
  ["a session's agents, unreadable", agentsView({ kind: "unreadable" })],
  ["a session's agents, the connection lost", agentsView(agents, true)],
  ["the workspaces, the window's own gone", <Chooser workspaces={workspaces("ready")} current="/ws/old" gone onChoose={noop} onMake={noop} />],
  ["the workspaces, none read", <Chooser workspaces={null} notRead onChoose={noop} onMake={noop} />],
  ["the workspaces of a window with none", <Chooser workspaces={workspaces("ready")} onChoose={noop} onMake={noop} />],
  [
    "the setup band",
    <SetupBand items={[{ id: "niwa", state: "failing", sentence: "niwa isn't installed.", fix: ["brew install niwa"] }]} onCheckAgain={() => Promise.resolve(null)} />,
    "panel",
  ],
  ["what a session ran, as plain text", <Rows list={ran} more={12} live />],
  ...callStates.map((state): [string, ReactElement] => {
    const list = ranIn(state);
    return [`what a session ran, its rows to open, ${state}`, <Rows list={list} live open={list[0]?.id} onOpen={noop} />];
  }),
  ["what a session ran, connection lost", <Rows list={ranIn("running")} live={false} onOpen={noop} />],
  ["what a session is doing now", <WorkingLine calls={ran} working />],
  ["a session with no call at work", <WorkingLine calls={[]} working />],
];
