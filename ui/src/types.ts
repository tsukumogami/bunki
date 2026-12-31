// The documents bunki-core serves, as the page reads them.

export interface Problem {
  subject: string;
  error: string;
}

// Mark is what a task is doing, as bunki-core worked it out. waiting means
// its session is stopped on a person: a permission request, a question or
// another dialog. gone means niwa says the session's Claude Code job no
// longer exists and no process of it is live, so it can't be resumed.
export type Mark = "working" | "waiting" | "your_turn" | "not_running" | "unknown" | "gone";

// WaitKind is what a Waiting task waits on.
export type WaitKind = "permission" | "question" | "dialog";

// Wait is what a Waiting task waits on; card is true while bunki holds the
// session's permission request, so the conversation shows its card. tool is the
// name of the tool that request is for, absent when bunki holds none and when what
// it holds is a question of a session it runs itself.
export interface Wait {
  kind: WaitKind;
  card: boolean;
  tool?: string;
}

// HandOff is the notice of a Waiting task with no card: the kind of wait,
// why bunki doesn't hold a permission request (a permission notice only),
// and the command that attaches a terminal to the session, absent when
// bunki couldn't build one safely.
export interface HandOff {
  kind: WaitKind;
  reason?: "not_held" | "stood_too_long" | "not_delivered";
  attach?: string;
}

// HeldState is where a message held for a turn's end stands.
export type HeldState = "waiting" | "sending" | "delivered" | "returned";

// Held is a task's held message. A delivered one carries the calls niwa
// declined; a returned one niwa's reason, bunki's sentence and niwa's detail,
// and may_have_arrived when the message may have arrived all the same.
// id names it to the request that takes it out, and is a new one once other
// text joins a returned message.
export interface Held {
  id: string;
  state: HeldState;
  text: string;
  reason?: string;
  sentence?: string;
  detail?: string;
  may_have_arrived?: boolean;
  declined: { tool: string; label: string }[];
  created: string;
  last_attempt?: string;
  // unsaved is true on a returned message bunki couldn't write to its file:
  // the text is lost once bunki ends.
  unsaved?: boolean;
}

// DispatchRole is the role niwa reports a session was dispatched in, as
// `niwa sessions --json` gives it in dispatch_role. none is a session
// dispatched without a role, or one niwa didn't dispatch.
export type DispatchRole = "director" | "manager" | "worker" | "none";

export interface TaskEntry {
  id: string;
  // name is what the session is called: its current name when niwa reports
  // one (a person renamed it after dispatch), else its dispatch name.
  name: string;
  // current_name is niwa's current name for the session, when it reports one
  // bunki accepts; name is then the same.
  current_name?: string;
  // dispatch_role is the role niwa reports the session was dispatched in.
  // It's absent when niwa predates the field; the page then groups nothing.
  dispatch_role?: DispatchRole;
  created: string | null;
  agent: string;
  workspace_root: string;
  mark: Mark;
  // wait says what a Waiting task waits on; absent for any other mark.
  wait?: Wait;
  held?: Held;
  // can_message is false once niwa refused a message to the task with a
  // reason saying it can't take messages any more; message_sentence is
  // bunki's sentence for that reason. The page reads only an explicit
  // false as "can't take messages".
  can_message?: boolean;
  message_reason?: string;
  message_sentence?: string;
  // dialog_needs are the koto need identities tagged in the question dialog
  // a Waiting task of kind question is stopped on; absent otherwise.
  dialog_needs?: string[];
}

// HeldTask is a held message whose task the list no longer shows.
export interface HeldTask {
  id: string;
  name: string;
  held: Held;
}

export interface TaskList {
  schema: "bunki.task-list/v1";
  mode: "listing" | "records";
  problems: Problem[];
  tasks: TaskEntry[];
  held_elsewhere?: HeldTask[];
  held_unreadable?: boolean;
  // requests_in_terminal is true when bunki-core couldn't set up the hook
  // its tasks carry, so each task's permission requests stay in its own
  // terminal.
  requests_in_terminal?: boolean;
  // own_unread is true when bunki couldn't open the sessions it runs itself:
  // until its next start it sends no message and removes no session.
  own_unread?: boolean;
}

export type ConversationStatus = "ok" | "nothing_recorded" | "other_agent" | "unreadable";

// PermissionOutcome is how a permission request or a question bunki held
// ended: answered on the page (answered is a question's), closed there without
// an answer (dismissed, a question's too), declined by a message sent with
// "Decline and send", answered or ended in the task's own session, refused by
// bunki, or taken back by the session (withdrawn).
export type PermissionOutcome =
  | "allowed"
  | "denied"
  | "ended_in_session"
  | "declined"
  | "refused"
  | "withdrawn"
  | "answered"
  | "dismissed";

// Item is one line of a conversation. A permission item is a request or a
// question bunki held that has ended: its tool, the shortened text, how it
// ended and, for a refused one, the core's word for why.
// An unknown_command item is the harness's word that the session's prompt was
// a slash command it doesn't know: text is the command, slash included. An
// omitted item stands where one line of the record was too long to read.
export interface Item {
  id: string;
  // asked is a prompt an agent was given, by whoever started it or by another
  // agent. Only an agent's conversation has it (AgentConversation).
  kind: "prompt" | "asked" | "burst" | "message" | "closing" | "no_closing" | "permission" | "unknown_command" | "omitted";
  time?: string;
  text?: string;
  request?: boolean;
  calls?: number;
  tools?: string[];
  tool?: string;
  outcome?: PermissionOutcome;
  reason?: string;
  // list is a burst's calls in the record's order, its latest 200.
  list?: CallFact[];
  // more is how many calls of the burst came before those in list.
  more?: number;
}

// CallFact is what a burst's list tells of one tool call, for Rows.tsx and
// WorkingLine.tsx to draw. All the call was given and answered is at
// /api/tasks/<id>/calls/<call's id>, with ?agent=<agent's id> for an agent's
// (schema/bunki.call.v1.json), while a window has the conversation open.
export interface CallFact {
  // id is a hash of the harness's id for the call.
  id: string;
  // kind is what the call was.
  kind: "command" | "read" | "change" | "agent" | "other";
  // about says in at most 200 characters what the call did.
  about: string;
  // files are the files a read or a change names: the path in the session's
  // folder, or the name alone when a file isn't clearly in it. Absent when they
  // aren't known, as a command's are.
  files?: string[];
  // file_count is how many files the call names. Absent means not known, not none.
  file_count?: number;
  // state is whether the call is at work or how it ended. A background call may
  // have ended when it's in an earlier part: its end isn't looked for there.
  // Unknown means that bunki-core can't tell from what it read of the record.
  // docs/notes/core-sessions.md says how sure denied, failed and stopped are.
  state: "running" | "background" | "done" | "failed" | "denied" | "stopped" | "unknown";
  // at is when the call started.
  at?: string;
  // ended_at is when it ended, absent while it's at work or not known.
  ended_at?: string;
  // size is the result's, in bytes. Absent means not known or no text: a call that
  // ended in the background has none, whatever it answered.
  size?: number;
}

export interface Conversation {
  schema: "bunki.conversation/v1";
  task: { id: string; name: string };
  status: ConversationStatus;
  error?: string;
  items: Item[];
  // start is the cursor of the window's first line and end where its items
  // stop; earlier says the record holds lines before start. A window is a
  // recent part of the record: the page polls with from=start and loads the
  // window before its earliest start with before=start.
  start?: string;
  end?: string;
  earlier?: boolean;
  // card is the permission request bunki holds for the task, absent when
  // it holds none.
  card?: Card;
  // notice is the hand-off notice of a Waiting task with no card.
  notice?: HandOff;
  // question is what the task's session asked the person and bunki holds,
  // or shows while it's answered in the session's terminal; absent when
  // there's none. A card can be there too, each answered by its own id.
  question?: Question;
}

// Question is one call's questions, asked together. Its id goes with the
// answer, which names a question and its options by their places in these
// lists, from 0. Every text is the session's, whole, with invisible
// characters escaped. answer_in_session is set for a question the page shows
// but can't answer, and says why: "for_record", one meant for a record that
// takes only an answer given in the terminal, or "stood_too_long", one bunki
// held as long as it holds one.
export interface Question {
  id: string;
  raised_at: string;
  questions: QuestionPart[];
  answer_in_session?: string;
}

// QuestionPart is one question. header is a short label and may be empty.
// The person picks one option or types a text of their own; with multiple,
// any number of options and a text.
export interface QuestionPart {
  header: string;
  text: string;
  multiple: boolean;
  options: QuestionOption[];
}

// QuestionOption is one answer the session offers. description says what it
// means and may be empty; preview is a longer sample of it, such as code.
export interface QuestionOption {
  label: string;
  description: string;
  preview?: string;
}

// Card is a permission request the task's session raised: the tool it asks
// to use and the text to show (a command for Bash, the call's input
// otherwise). Its id goes with the answer. The text has invisible
// characters escaped; shortened says it was cut at 2,000 characters, and
// full_text, present only then, is the whole escaped text. touches_bunki
// says the text names bunki's own data directory.
export interface Card {
  id: string;
  tool: string;
  text: string;
  raised_at: string;
  shortened: boolean;
  full_text?: string;
  touches_bunki: boolean;
}

// LineageLink says the listed task id was dispatched by the listed task
// parent. Both are ids from the task list.
export interface LineageLink {
  id: string;
  parent: string;
}

// Lineage is one workspace root's links. links is empty when status is
// "unreadable".
export interface Lineage {
  schema: "bunki.lineage/v1";
  workspace_root: string;
  status: "ok" | "unreadable";
  links: LineageLink[];
}

// StepsStatus says what the step read found: no running workflow (or no
// folder to read), running workflows, or a read that failed.
export type StepsStatus = "none" | "running" | "unreadable";

// StepEntry is one state a run entered and when, as koto gave them.
export interface StepEntry {
  state: string;
  entered_at: string;
}

// StepRun is one running root workflow: its id, its state's raw name and the
// time of its last activity, as koto gave them. history is every state it
// entered, oldest first, the last its current state; the core leaves it out
// when the run's history can't be read.
export interface StepRun {
  id: string;
  state: string;
  last_activity: string;
  history?: StepEntry[];
}

export interface Steps {
  schema: "bunki.steps/v1";
  task_id: string;
  status: StepsStatus;
  // runs is present only with status running, filtered and ordered by the
  // core, latest activity first.
  runs?: StepRun[];
}

// NeedKind is what a need asks of the person, as koto names it.
export type NeedKind = "ask" | "action" | "check" | "review";

// NeedChoice is one choice a need offers: its label and what it means, each
// escaped and cut as a need's text is.
export interface NeedChoice {
  label: string;
  label_shortened: boolean;
  label_full_text?: string;
  meaning: string;
  meaning_shortened: boolean;
  meaning_full_text?: string;
  // key is what bunki-core knows the option by, when a person's answer can name
  // it. own_words says it needs what the person would write, so it has none.
  key?: string;
  own_words?: boolean;
}

// NeedRaiser is the session that raised a need: koto's name for it and,
// when that name is the anchor of a listed task's harness session, that
// task's id.
export interface NeedRaiser {
  name: string;
  task_id?: string;
}

// ContentStatus is how the read of what an ask says went: not done yet, done,
// koto had nothing for it, it couldn't be read, or bunki doesn't know how to
// show it.
export type ContentStatus = "reading" | "none" | "read" | "unreadable" | "not_shown";

export const CONTENT_STATUSES: readonly ContentStatus[] = ["reading", "none", "read", "unreadable", "not_shown"];

// ShownText is a text from koto, escaped and cut as a need's text is;
// full_text is the whole escaped text when shortened is set.
export interface ShownText {
  text: string;
  shortened: boolean;
  full_text?: string;
}

// ContentOption is one possible answer: why one would give it, what it means,
// and the rule it sets when it sets one.
export interface ContentOption {
  label: ShownText;
  reason?: ShownText;
  description?: ShownText;
  rule?: ShownText;
  standing?: boolean;
  // key and own_words are as in NeedChoice.
  key?: string;
  own_words?: boolean;
}

// NeedContent is what the session that raised a need wrote beside its
// question; only a read one carries more than its status. command is whole
// and as written, and command_withheld says there was one bunki-core can't
// give. waiting is what waits on the answer.
export interface NeedContent {
  status: ContentStatus;
  needed?: ShownText;
  ask?: ShownText;
  context?: ShownText;
  problem?: ShownText;
  label?: ShownText;
  command?: string;
  command_withheld?: boolean;
  standing?: boolean;
  options?: ContentOption[];
  waiting?: ShownText[];
}

// Need is one open need waiting on the person. text is escaped and cut at
// 2,000 characters as a permission card's is; full_text is the whole escaped
// text when shortened is set. notify_text is the text as a desktop
// notification carries it: what text escapes removed instead, cut at 100
// characters.
export interface Need {
  identity: string;
  need_kind: NeedKind;
  text: string;
  shortened: boolean;
  full_text?: string;
  notify_text: string;
  choices: NeedChoice[];
  age_seconds: number;
  raised_by: NeedRaiser;
  // content is left out by a bunki-core that doesn't read it.
  content?: NeedContent;
  // unchecked is the page's own: the need is one an earlier read gave, since
  // the last one was partial and left it out, or is slow (needsPoll.ts). A
  // failed read doesn't set it: notChecked reads both.
  unchecked?: boolean;
}

// NeedsStatus is how a tree's needs read went: ok, a koto too old to read
// the tree whole, or a read that failed.
export type NeedsStatus = "ok" | "update_koto" | "unreadable";

// Needs is the open needs of one top session's tree. unread is true when
// koto couldn't read some of them; family_unread, left out when false, when
// koto read only the session's own tree and not the needs raised after the
// session was continued. elsewhere names the tree's open questions that wait on
// somebody other than the person, and settled those koto lists as settled, which
// wait on nobody. Neither are needs. Both are left out when empty, and by a
// bunki-core that doesn't read them.
export interface Needs {
  schema: "bunki.needs/v1";
  task_id: string;
  status: NeedsStatus;
  needs: Need[];
  unread: boolean;
  family_unread?: boolean;
  elsewhere?: Elsewhere[];
  settled?: string[];
}

// Elsewhere is one open question that waits on somebody other than the person.
// name is koto's for the addressee, task_id the listed session's id when it's
// one. A question for anyone bunki-core can't tell is unknown.
export interface Elsewhere {
  identity: string;
  waiting_on: { kind: "session" | "person" | "unknown"; name?: string; task_id?: string };
}

// The wait document: what koto says a stopped session waits for. It has no
// schema field; status says how the read went, and only ok carries more.
export type WaitStatus = "ok" | "unconfirmed" | "unreadable" | "update_koto" | "not_stopped";

export const WAIT_STATUSES: readonly WaitStatus[] = ["ok", "unconfirmed", "unreadable", "update_koto", "not_stopped"];

// ModeStatus is a bunki.mode/v1 document's status: whether koto counts a
// stopped session as interactive, a read that can't tell, or not_asked when
// the core doesn't mark the session your_turn and koto wasn't asked.
export type ModeStatus = "interactive" | "not_interactive" | "unreadable" | "not_asked";

export const MODE_STATUSES: readonly ModeStatus[] = ["interactive", "not_interactive", "unreadable", "not_asked"];

// ModeDoc is the bunki.mode/v1 document: its status and nothing else.
export interface ModeDoc {
  status: ModeStatus;
}

// WaitSession is a session a wait item names: koto's name, and the listed
// session it is when just one is.
export interface WaitSession {
  name: string;
  task?: string;
}

// WaitItem is one thing a wait waits on. met is true, false or "unknown";
// the target fields present depend on kind.
export interface WaitItem {
  kind: string;
  met: boolean | "unknown";
  note?: string;
  ref?: string;
  checks?: string[];
  sessions?: WaitSession[];
  needs?: string[];
  event?: string;
  at?: string;
  task?: string;
}

export interface WaitRecord {
  recorded_at: string;
  activity_hook: "seen" | "unseen" | "host";
  items: WaitItem[];
  ended_at: string | null;
}

export interface WaitNeed {
  identity: string;
  need_kind: NeedKind;
  blocking: boolean;
}

export interface WaitDoc {
  status: WaitStatus;
  armed?: boolean;
  reason?: string;
  wait?: WaitRecord | null;
  needs?: WaitNeed[];
  session?: string | null;
}

// The documents behind the new-task box.

export type WorkspacesState = "ready" | "none" | "missing" | "too-old" | "unreadable";

export interface Workspace {
  name: string;
  root: string;
  // not_finished marks a workspace bunki still holds a make record for;
  // missing names its repositories not cloned, and make_id is the record's
  // id. A record niwa doesn't list yet is a row of its own.
  not_finished?: boolean;
  missing?: string[];
  make_id?: string;
  // skills says a session started here loads shirabe, so Run as offers its
  // skills here; elsewhere it offers a plain request only.
  skills?: boolean;
}

// SetupItem is one thing bunki needs that the desktop app's check found
// failing, or couldn't tell about (unknown). sentence says what's wrong and
// what to do; fix holds the lines to run, none when there's nothing to run.
export type SetupState = "failing" | "unknown";

export interface SetupItem {
  id: string;
  state: SetupState;
  sentence: string;
  fix: string[];
}

export interface Workspaces {
  schema: "bunki.workspaces/v1";
  state: WorkspacesState;
  sentence?: string;
  workspaces: Workspace[];
  // setup lists what the desktop app's setup check found failing or couldn't
  // tell about: empty when nothing is, and absent from a core that doesn't
  // send it, which the page reads as empty. The desktop app's main process
  // writes it and the core passes it on word for word, so getWorkspaces
  // reads it item by item (readSetup).
  setup?: SetupItem[];
}

export interface RunAs {
  id: string;
  label: string;
  // opensPullRequest says a session run this way ends by opening a pull
  // request, so the page looks at gh's sign-in before starting one. A
  // bunki-core that leaves it out names no such kind.
  opensPullRequest?: boolean;
}

export interface RunAsList {
  schema: "bunki.run-as/v1";
  options: RunAs[];
}

// The make-a-workspace document: the make running now, if any, and how the
// last one ended.

export type MakeStepState = "running" | "done" | "failed";

// MakeStep is one step niwa reported: config, register, clone or content,
// or a word a later niwa adds.
export interface MakeStep {
  name: string;
  state: MakeStepState | string;
}

export type MakeRepoState = "waiting" | "cloning" | "cloned" | "failed" | "not-tried" | "unknown";

// MakeRepo is one repository. A failed one carries niwa's clone reason,
// bunki's sentence for it and niwa's detail.
export interface MakeRepo {
  name: string;
  state: MakeRepoState | string;
  reason: string;
  detail: string;
  sentence?: string;
}

// MakeRun is the make or retry running now. steps and repos are empty until
// niwa prints its first line. A retry names its repository.
export interface MakeRun {
  id: string;
  kind: "make" | "retry";
  repo?: string;
  name: string;
  folder: string;
  listed: boolean;
  steps: MakeStep[];
  repos: MakeRepo[];
  // cleaning is set once bunki has told niwa to end and niwa hasn't yet.
  cleaning?: boolean;
}

export type MakeResult = "finished" | "not-finished" | "refused" | "unreadable";

// MakeLast is how the last make or retry ended.
export interface MakeLast {
  id: string;
  kind?: "make" | "retry";
  repo?: string;
  result: MakeResult;
  reason: string;
  sentence: string;
  detail: string;
  name: string;
  folder: string;
  // repos is each repository's state when the make ended.
  repos: MakeRepo[];
  // trust is what a make asked to trust did to the workspace's config
  // ("added", "present" or "failed"), with bunki's sentence for it; absent
  // when trust wasn't asked or no config was made.
  trust?: MakeTrust;
  trust_sentence?: string;
  // plugin is, the same way, what a make that asked for shirabe did to the
  // config, with its sentence; absent when skills weren't asked.
  plugin?: MakeTrust;
  plugin_sentence?: string;
}

// MakeTrust is what bunki did to a made workspace's config when the make
// form's trust box was ticked.
export type MakeTrust = "added" | "present" | "failed";

// MakeRecordLast is how the last run on a kept record ended; a refused
// retry names its repository.
export interface MakeRecordLast {
  result: MakeResult | "";
  reason: string;
  sentence: string;
  detail: string;
  repo: string;
  trust?: MakeTrust;
  trust_sentence?: string;
  // plugin is, the same way, what a make that asked for shirabe did to the
  // config, with its sentence; absent when skills weren't asked.
  plugin?: MakeTrust;
  plugin_sentence?: string;
}

// MakeRecord is bunki's record of a workspace that isn't finished. running
// is "make", "retry" or empty; no_retry is a word saying no retry can work
// (such as "instance-unknown"), with bunki's sentence for it.
// A record bunki couldn't read comes with unreadable set, its file name and
// no_retry "unreadable", and nothing else. lines are the repository lines of
// a make cut off before niwa listed the repositories.
export interface MakeRecord {
  id: string;
  unreadable?: boolean;
  file?: string;
  lines?: string[];
  name: string;
  folder: string;
  listed: boolean;
  repos: MakeRepo[];
  running: "make" | "retry" | "";
  retry_repo: string;
  no_retry: string;
  no_retry_sentence: string;
  last: MakeRecordLast | null;
}

export interface Makes {
  schema: "bunki.makes/v1";
  // default_parent is the folder a new workspace's folder goes in by
  // default: the parent most of niwa's workspaces share, else the home
  // directory.
  default_parent?: string;
  current: MakeRun | null;
  last: MakeLast | null;
  records?: MakeRecord[];
}

// AgentState is how an agent stands (bunki.agents/v1). unknown means its record
// doesn't say.
export type AgentState = "working" | "finished" | "failed" | "stopped" | "unknown";

// AgentFact is one agent of a session. name is what the call that started it
// said it was for, or its id. parent is the agent that started it, absent for one
// the session started and for one the core knows nothing of, and may name one that
// isn't listed. call is the id of the call that started it. state is absent while
// the core still reads the records.
export interface AgentFact {
  id: string;
  name: string;
  kind?: string;
  parent?: string;
  call?: string;
  state?: AgentState;
  at?: string;
  ended_at?: string;
}

// Agents is the bunki.agents/v1 document: the agents a session started. more is
// how many were left out.
export interface Agents {
  schema: string;
  task: { id: string; name: string };
  status: "reading" | "read" | "none" | "unreadable";
  agents?: AgentFact[];
  more?: number;
}

// AgentConversation is the bunki.agent/v1 document: a window of one agent's
// conversation. Its fields are as a Conversation's.
export interface AgentConversation {
  schema: string;
  task: { id: string; name: string };
  agent: string;
  status: ConversationStatus;
  error?: string;
  items: Item[];
  start?: string;
  end?: string;
  earlier?: boolean;
}
