import { useCallback, useEffect, useLayoutEffect, useRef, useState, type FormEvent, type ReactNode, type RefObject } from "react";
import { flushSync } from "react-dom";
import {
  dismissMake,
  getMakes,
  getRunAs,
  getWorkspaces,
  MAKE_POLL_MS,
  retryRepo,
  startTask,
  type Fetch,
  type StartTaskResult,
  type StartWarnings,
} from "./api";
import { askGithub, GithubNotice, type GithubProblem } from "./GithubNotice";
import { EMPTY_FIELDS, MakeForm, MakeNoticeView, withParent, type MakeFields, type MakeNotice } from "./MakeForm";
import { Cut } from "./MessageBox";
import type { Bridge } from "./notify";
import { startsWithheld } from "./SetupBand";
import { SETTLE_MS } from "./cardPlace";
import { settles } from "./settle";
import { LOST } from "./TaskList";
import { MakeView, RecordView, RETRY, UNREADABLE_RECORD, type RecordNotice } from "./MakeView";
import type { MakeLast, MakeRecord, MakeRun, Makes, Problem, RunAs, Workspace, Workspaces } from "./types";

// SETUP_INCOMPLETE is the reason of the core's refusal to start a session
// while a setup item is failing.
export const SETUP_INCOMPLETE = "setup-incomplete";

// PLAIN is the run-as choice for a plain request; the list always has it.
export const PLAIN: RunAs = { id: "plain", label: "Plain request" };

// STARTING is what the Start button says while a dispatch runs.
export const STARTING = "Starting…";

// The box's own sentences.
export const NOT_READ = "bunki couldn't read niwa's list of workspaces.";

// CHECKING_AGAIN stands under the last answer while the form, opened again,
// asks whether niwa is ready now.
export const CHECKING_AGAIN = "Checking again...";
export const NOT_FINISHED_MARK = "Not finished";
export const CANT_START = "A session can't start here until these clone.";
// CANT_START_UNREAD follows the session list's own words for a workspace niwa
// can't read, and CANT_START_UNLISTED stands alone.
export const CANT_START_UNREAD = "A session can't start here until niwa reads it again.";
export const CANT_START_UNLISTED = "This workspace isn't in niwa's list now. A session can't start here until it is.";
// CANT_START_LOST stands above Start while the last list read got no answer.
export const CANT_START_LOST = `${LOST} You can start this once it's back.`;
// NOTHING_CHOSEN is the line under the title with no workspace chosen, and
// CHOOSE_ONE says above Start what to do about it. CHOOSE is what the closed
// list of workspaces shows then.
export const NOTHING_CHOSEN = "No workspace chosen.";
export const CHOOSE_ONE = "Choose a workspace under More options.";
export const CHOOSE = "Choose a workspace";
export const MORE_OPTIONS = "More options";
// WRITE_FIRST stands beside Start once it was pressed with nothing written.
export const WRITE_FIRST = "Write what the session should do first.";
export const RETRY_NOT_SENT = "bunki didn't start this retry.";
export const DISMISS_NOT_SENT = "bunki didn't dismiss this record.";
export const OPEN_RECORD = "Open";

// unreadableRecords are the records in a make document bunki couldn't read.
export function unreadableRecords(doc: Makes): MakeRecord[] {
  return (doc.records ?? []).filter((r) => r.unreadable === true);
}

// workspaceLabel is a workspace's entry in the choice; a workspace bunki
// still holds a make record for carries "Not finished".
export function workspaceLabel(w: Workspace): string {
  const label = `${w.name} (${w.root})`;
  return w.not_finished === true ? `${label} - ${NOT_FINISHED_MARK}` : label;
}

// unlistedLabel names the chosen workspace while niwa's list lacks it.
export function unlistedLabel(root: string): string {
  return `${root.split("/").filter(Boolean).pop() ?? root} (${root}) - not in niwa's list now`;
}

// whereLine is the line under the title. It says what the closed part holds, so
// nothing out of the ordinary hides there: the chosen workspace, with its folder
// when another has its name, and how the session runs unless that's a plain
// request.
export function whereLine(workspaces: Workspace[], form: Form, runAs: RunAs[]): string {
  if (form.workspace === "") {
    return NOTHING_CHOSEN;
  }
  const chosen = workspaces.find((w) => w.root === form.workspace);
  const name = chosen?.name ?? form.workspace.split("/").filter(Boolean).pop() ?? form.workspace;
  const shared = workspaces.some((w) => w.root !== form.workspace && w.name === name);
  const kind = shownRunAs(workspaces, form, runAs).find((o) => o.id === form.runAs && o.id !== PLAIN.id);
  return `In ${name}${shared ? ` (${form.workspace})` : ""}${kind === undefined ? "" : `, run as ${kind.label}`}.`;
}

// choiceNeeded says a person has to choose under More options before a session
// can start: none is chosen, nothing can start in the one that is, or there is
// none yet and one has to be made.
export function choiceNeeded(workspaces: Workspaces | "failed" | null, withheld: string | null, root: string): boolean {
  return canOfferMake(workspaces) && (root === "" || withheld !== null || notFinished(workspaces, root));
}

// notFinished says whether the chosen workspace is one a task can't start
// in yet.
export function notFinished(workspaces: Workspaces | "failed" | null, root: string): boolean {
  if (workspaces === null || workspaces === "failed") {
    return false;
  }
  return workspaces.workspaces.some((w) => w.root === root && w.not_finished === true);
}

// cannotStart says why no task can start in the chosen workspace: niwa's list
// lacks it, because niwa can't read it when the session list has a problem with
// it. Null when niwa lists it, or nothing is chosen. One that's listed though its
// session records can't be read takes a start.
export function cannotStart(workspaces: Workspaces | "failed" | null, problem: string | undefined, root: string): string | null {
  if (root === "" || !unlisted(workspaces, root)) {
    return null;
  }
  return problem !== undefined ? `${problem} ${CANT_START_UNREAD}` : CANT_START_UNLISTED;
}

// unlisted says niwa's list was read and lacks root.
function unlisted(workspaces: Workspaces | "failed" | null, root: string): boolean {
  return workspaces !== null && workspaces !== "failed" && !workspaces.workspaces.some((w) => w.root === root);
}

// Form is what the person has entered.
export interface Form {
  workspace: string;
  runAs: string;
  name: string;
  text: string;
}

// StartNotice is what the box shows about the last start.
export type StartNotice =
  | { kind: "started" }
  | { kind: "refused"; sentence: string; detail: string }
  | { kind: "unreadable"; sentence: string }
  | { kind: "not-sent" };

// canStart says whether a start may be sent: not while a start runs, not
// while the connection to bunki is lost, not without a workspace, not for a
// workspace that isn't finished or that cannotStart says no to (withheld), and
// not for a request that's empty or only whitespace.
export function canStart(form: Form, starting: boolean, lost = false, withheld = false): boolean {
  return onlyTextMissing(form, starting, lost, withheld) && form.text.trim() !== "";
}

// onlyTextMissing says nothing but an empty request can still hold a start.
// Start can be pressed then, and with nothing written the press leads to the box
// for it.
function onlyTextMissing(form: Form, starting: boolean, lost: boolean, withheld: boolean): boolean {
  return !starting && !lost && !withheld && form.workspace !== "";
}

// fallbackSentence names the reason word when the core sent no sentence.
export function fallbackSentence(reason: string): string {
  return "niwa refused this request (reason: `" + reason + "`).";
}

// afterStart is the form and notice once a start has answered. Only a start
// clears the request and the name; every other answer keeps them, so nothing
// typed is lost. A refused credential returns null: the page then asks for
// the link instead.
export function afterStart(form: Form, r: StartTaskResult): { form: Form; notice: StartNotice } | null {
  switch (r.result) {
    case "started":
      return { form: { ...form, name: "", text: "" }, notice: { kind: "started" } };
    case "refused":
      return {
        form,
        notice: { kind: "refused", sentence: r.sentence !== "" ? r.sentence : fallbackSentence(r.reason), detail: r.detail },
      };
    case "unreadable":
      return { form, notice: { kind: "unreadable", sentence: r.sentence } };
    case "not-sent":
      return { form, notice: { kind: "not-sent" } };
    case "credential":
      return null;
  }
}

// Mode is what the box shows: the new-task form, the make form, the make or
// retry running now, or a workspace that isn't finished.
export type Mode = "task" | "make-form" | "making" | "record";

// keptRecord is the record a run that didn't finish left behind, if the
// core kept one: the box then shows it rather than a notice.
export function keptRecord(doc: Makes): MakeRecord | undefined {
  const last = doc.last;
  if (last === null || last.result === "finished") {
    return undefined;
  }
  return (doc.records ?? []).find((r) => r.id === last.id);
}

// recordWorkspace is the row of the listing for a record: the one carrying
// its id, then the one at its folder, then the one with its name.
export function recordWorkspace(rows: Workspace[], record: { id: string; name: string; folder: string }): Workspace | undefined {
  return rows.find((w) => w.make_id === record.id) ?? rows.find((w) => w.root === record.folder) ?? rows.find((w) => w.name === record.name);
}

// canOfferMake says whether the box offers "Make a workspace": only when
// niwa answered its list of workspaces, with or without one in it.
export function canOfferMake(workspaces: Workspaces | "failed" | null): boolean {
  return workspaces !== null && workspaces !== "failed" && (workspaces.state === "ready" || workspaces.state === "none");
}

// madeWorkspace is the row of the listing that a finished make made: the
// one at its folder, or, since niwa reports the folder's real path, the one
// with its name.
export function madeWorkspace(rows: Workspace[], last: MakeLast): Workspace | undefined {
  return rows.find((w) => w.root === last.folder) ?? rows.find((w) => w.name === last.name);
}

// afterMakeEnded is where the box goes once a make has ended: back to the
// form with a refusal, or back to the new-task box, with a notice unless the
// make finished. A finished make the person asked to trust says what bunki
// did to the workspace's config.
export function afterMakeEnded(last: MakeLast | null): { mode: Mode; notice: MakeNotice | null } {
  if (last === null) {
    return { mode: "task", notice: null };
  }
  switch (last.result) {
    case "finished": {
      const notice: Extract<MakeNotice, { kind: "made" }> = { kind: "made" };
      if (last.trust !== undefined && last.trust_sentence !== undefined && last.trust_sentence !== "") {
        notice.trust = last.trust;
        notice.sentence = last.trust_sentence;
      }
      if (last.plugin !== undefined && last.plugin_sentence !== undefined && last.plugin_sentence !== "") {
        notice.plugin = last.plugin;
        notice.pluginSentence = last.plugin_sentence;
      }
      return { mode: "task", notice: notice.sentence !== undefined || notice.pluginSentence !== undefined ? notice : null };
    }
    case "refused":
      return {
        mode: "make-form",
        notice: { kind: "refused", sentence: last.sentence !== "" ? last.sentence : fallbackSentence(last.reason), detail: last.detail },
      };
    case "not-finished":
      return {
        mode: "task",
        notice: {
          kind: "not-finished",
          sentence: last.sentence !== "" ? last.sentence : NOT_FINISHED,
          repos: last.repos.filter((r) => r.state !== "cloned"),
        },
      };
    default:
      return { mode: "task", notice: { kind: "unreadable", sentence: last.sentence !== "" ? last.sentence : UNREADABLE_END } };
  }
}

// NOT_FINISHED and UNREADABLE_END stand in when the core sent no sentence
// for a make that ended without finishing.
export const NOT_FINISHED = "niwa made the workspace, but not every repository was cloned.";
export const UNREADABLE_END = "bunki couldn't read niwa's answer. The workspace may be partly made.";

// runAsOptions puts Plain request first, whatever the core sent.
export function runAsOptions(options: RunAs[]): RunAs[] {
  return [PLAIN, ...options.filter((o) => o.id !== PLAIN.id)];
}

// NO_SKILLS says why Run as offers only a plain request in a workspace whose
// sessions don't load shirabe.
export const NO_SKILLS = "This workspace doesn't enable shirabe, so its sessions can run only a plain request.";

// offeredRunAs is what Run as offers in the chosen workspace: every choice in
// a workspace whose sessions load shirabe, and Plain request alone anywhere
// else, since a skill there stops at once on an unknown command.
export function offeredRunAs(runAs: RunAs[], chosen: Workspace | undefined): RunAs[] {
  return chosen?.skills === true ? runAs : [PLAIN];
}

// shownRunAs is what Run as lists for the form's workspace. What a workspace out
// of niwa's list enables isn't known, and nothing starts there, so the choice made
// while it was listed stays as it is.
function shownRunAs(workspaces: Workspace[], form: Form, runAs: RunAs[]): RunAs[] {
  const chosen = workspaces.find((w) => w.root === form.workspace);
  return chosen === undefined && form.workspace !== "" ? runAs : offeredRunAs(runAs, chosen);
}

// pullRequestKind is the id of the kind Run as shows for the form's workspace
// when a session run as it opens a pull request, and null for any other.
export function pullRequestKind(form: Form, runAs: RunAs[], chosen: Workspace | undefined): string | null {
  const kind = offeredRunAs(runAs, chosen).find((o) => o.id === form.runAs);
  return kind?.opensPullRequest === true ? kind.id : null;
}

// chooseWorkspace is the form once root is chosen, its run-as choice put
// back to Plain request when the new workspace doesn't offer it.
export function chooseWorkspace(form: Form, root: string, workspaces: Workspace[], runAs: RunAs[]): Form {
  const offered = offeredRunAs(runAs, workspaces.find((w) => w.root === root));
  const keep = offered.some((o) => o.id === form.runAs);
  return { ...form, workspace: root, runAs: keep ? form.runAs : PLAIN.id };
}

// Entered is what the form holds for one of the window's workspaces, and how
// its last start stands. Changing the workspace leaves it where it is.
interface Entered {
  form: Form;
  // chosen says the form's workspace is set: the window's was, once, or the
  // person chose one.
  chosen: boolean;
  starting: boolean;
  notice: StartNotice | null;
  // more says More options is open.
  more: boolean;
}

const NOTHING_ENTERED: Entered = { form: { workspace: "", runAs: PLAIN.id, name: "", text: "" }, chosen: false, starting: false, notice: null, more: false };

// AllEntered is what the form holds for each workspace the window has shown, by
// its root, and under "" while it has none. What was entered then goes with the
// window to its first workspace, movedTo.
interface AllEntered {
  of: ReadonlyMap<string, Entered>;
  movedTo: string | null;
}

interface Props {
  fetchFn: Fetch;
  onRefused?: (() => void) | undefined;
  // onStarted is called with the new session's id once niwa has started it,
  // so the list can be read again at once. App decides whether to show the
  // session: not over a view the person has gone to since.
  // The root it was started in comes with it, since it may not be the
  // window's workspace.
  onStarted?: ((id: string, root: string, warnings?: StartWarnings) => void) | undefined;
  // workspace is the root the window shows, if any: the form chooses it
  // once the workspaces document lists it. The form keeps what's entered for
  // each workspace the window shows apart.
  workspace?: string | null | undefined;
  // hidden says the page isn't showing the form. It stays mounted then, so
  // its fields, a make's progress and the workspaces it reads carry on.
  hidden?: boolean | undefined;
  // lost says the last task-list read got no answer; nothing is started
  // then.
  lost?: boolean | undefined;
  // onWorkspaces is called with each workspaces document the box reads, so
  // the rail can name workspaces from the reads the box makes anyway.
  onWorkspaces?: ((doc: Workspaces) => void) | undefined;
  // onNotRead is called when the form's first read of it got none.
  onNotRead?: (() => void) | undefined;
  // none stands in for the document's own sentence when it lists no workspace
  // and that may not be the whole truth (standing in unread.ts).
  none?: string | undefined;
  // problems are the last session list's. One naming the chosen workspace's
  // folder says niwa can't read it, or only its session records.
  problems?: Problem[] | undefined;
  // toMake goes up each time the person asks for the form to make a workspace
  // in: More options, which holds that, opens then.
  toMake?: number | undefined;
  // setupReads goes up with each of the page's own reads of the workspaces
  // (workspaceReads.ts), each time the desktop app has checked the setup
  // again, and when a workspace the document lacks can be read again: the
  // form then reads the workspaces document again, keeping what was typed.
  setupReads?: number | undefined;
  // keepsForm says nobody asked for that read. One that finds niwa not ready
  // then leaves an open form as it is.
  keepsForm?: boolean | undefined;
  // onSetupRead is called when the read setupReads asked for is over, with
  // its document, or null when it got none.
  onSetupRead?: ((doc: Workspaces | null) => void) | undefined;
  // bridge is the desktop app's, which the form asks whether gh is signed in
  // when the kind of session opens a pull request. A page outside the app has
  // none, and asks nothing.
  bridge?: Pick<Bridge, "githubSignIn"> | undefined;
}

// niwaNotReady says the last workspaces read failed or found no niwa that
// could answer. A niwa that lists no workspaces is ready; one still being
// read for the first time (null) isn't known to be anything yet.
function niwaNotReady(workspaces: Workspaces | "failed" | null): boolean {
  return workspaces === "failed" || (workspaces !== null && workspaces.state !== "ready" && workspaces.state !== "none");
}

// NewTask is the new-session form, which the page shows in its main area and
// keeps mounted while hidden: it reads the run-as choices once and the
// workspaces once, again after each setup check and again when it's opened
// while niwa wasn't ready, then starts a task with one niwa dispatch.
export function NewTask({ fetchFn, onRefused, onStarted, lost = false, onWorkspaces, onNotRead, hidden = false, workspace, none, problems = [], toMake = 0, setupReads = 0, keepsForm = false, onSetupRead, bridge }: Props) {
  // readWorkspaces reads the workspaces document. An answer older than one
  // already taken gives that one instead, so it undoes nothing. out counts the
  // reads under way.
  const out = useRef(0);
  const asked = useRef(0);
  const taken = useRef<{ at: number; answer: Awaited<ReturnType<typeof getWorkspaces>> } | null>(null);
  const readWorkspaces = useCallback(async () => {
    const at = ++asked.current;
    out.current++;
    const answer = await getWorkspaces(fetchFn);
    out.current--;
    if (taken.current !== null && taken.current.at > at) {
      return taken.current.answer;
    }
    if (answer.ok) {
      taken.current = { at, answer };
    }
    return answer;
  }, [fetchFn]);
  const [workspaces, setWorkspaces] = useState<Workspaces | "failed" | null>(null);
  useEffect(() => {
    if (workspaces === "failed") {
      onNotRead?.();
    } else if (workspaces !== null) {
      onWorkspaces?.(workspaces);
    }
  }, [workspaces, onWorkspaces, onNotRead]);
  const [runAs, setRunAs] = useState<RunAs[]>([PLAIN]);
  // here is the workspace the window shows, as the form keeps what's entered.
  // An answer that may come after the window changed it says whose it is.
  const here = workspace ?? "";
  const hereNow = useRef(here);
  hereNow.current = here;
  const [entered, setEntered] = useState<AllEntered>({ of: new Map(), movedTo: null });
  const [shownFor, setShownFor] = useState(here);
  if (shownFor !== here) {
    setShownFor(here);
    if (shownFor === "") {
      setEntered({ of: new Map(entered.of).set(here, { ...(entered.of.get("") ?? NOTHING_ENTERED), chosen: false }), movedTo: here });
    }
  }
  const { form, chosen: formChosen, starting, notice, more } = entered.of.get(here) ?? NOTHING_ENTERED;
  const change = useCallback((whose: string, to: (was: Entered) => Partial<Entered>) => {
    setEntered(({ of, movedTo }) => {
      const at = whose === "" && movedTo !== null ? movedTo : whose;
      const was = of.get(at) ?? NOTHING_ENTERED;
      return { of: new Map(of).set(at, { ...was, ...to(was) }), movedTo };
    });
  }, []);
  // chooseFirst gives a form with no workspace the first one listed.
  const chooseFirst = useCallback(
    (whose: string, first: Workspace | undefined) => {
      if (first !== undefined) {
        change(whose, ({ form: f }) => (f.workspace === "" ? { form: { ...f, workspace: first.root } } : {}));
      }
    },
    [change],
  );
  // The window's workspace is chosen once per root, as soon as the
  // workspaces document lists it. Once the open form has shown a choice that
  // waits until it's closed, so nothing changes under the person, and a choice
  // of theirs stands for as long as the page lives.
  const showed = useRef(false);
  useEffect(() => {
    if (workspaces === null || workspaces === "failed" || workspaces.workspaces.length === 0) {
      return;
    }
    const inUse = !hidden && showed.current;
    showed.current = !hidden;
    if (inUse) {
      return;
    }
    if (workspace === undefined || workspace === null || formChosen) {
      return;
    }
    if (!workspaces.workspaces.some((w) => w.root === workspace)) {
      return;
    }
    // The person didn't choose this one, so their Run as choice is kept though
    // it may not be offered here; submit sends what the form shows.
    change(workspace, ({ form: f }) => ({ form: { ...f, workspace }, chosen: true }));
  }, [workspace, workspaces, hidden, formChosen, change]);
  const changeForm = useCallback(
    (next: Form) => change(here, (was) => ({ form: next, chosen: was.chosen || next.workspace !== was.form.workspace })),
    [here, change],
  );
  // A start closes the form and shows the new session, so its "Started."
  // line would be read only when the form is next opened, about a session
  // started some time ago. It goes once the form is hidden, and the page
  // says "Started." over what opens instead (App.tsx); a refusal stays.
  useEffect(() => {
    if (hidden && notice?.kind === "started") {
      change(here, () => ({ notice: null }));
    }
  }, [hidden, notice, here, change]);
  const [mode, setMode] = useState<Mode>("task");
  // unwritten says Start was pressed with nothing written. It ends as something is
  // written, and as the person leaves the form or it shows another workspace's.
  const [unwritten, setUnwritten] = useState(false);
  const written = form.text.trim() !== "";
  const [fields, setFields] = useState<MakeFields>(EMPTY_FIELDS);
  const [makeNotice, setMakeNotice] = useState<MakeNotice | null>(null);
  const [run, setRun] = useState<MakeRun | null>(null);
  const [record, setRecord] = useState<MakeRecord | null>(null);
  const [recordNotice, setRecordNotice] = useState<RecordNotice | null>(null);
  const [asking, setAsking] = useState(false);
  const [confirming, setConfirming] = useState(false);
  const [unread, setUnread] = useState<MakeRecord[]>([]);
  const [defaultParent, setDefaultParent] = useState("");
  const live = useRef(true);
  // busy holds the workspaces whose form is starting, known at once: a second
  // submit before the form is drawn again finds it there.
  const busy = useRef(new Set<string>());
  // makingFor is whose form a finished make chooses its workspace in.
  const makingFor = useRef(here);
  const chosen = workspaces !== null && workspaces !== "failed" ? workspaces.workspaces.find((w) => w.root === form.workspace) : undefined;
  const problem = problems.find((p) => p.subject === form.workspace)?.error;
  const withheld = cannotStart(workspaces, problem, form.workspace);
  // The line about an empty box ends too as another reason turns Start off, which
  // stands above Start then.
  const stopped = lost || withheld !== null || notFinished(workspaces, form.workspace);
  useLayoutEffect(() => setUnwritten(false), [written, hidden, here, mode, stopped]);
  // More options opens by itself as a choice in it comes to be needed, as the
  // form is shown while one is, and as the person comes to make a workspace. After
  // that it's the person's to close: the reason stands above Start either way. It
  // never closes under them.
  const needed = !hidden && choiceNeeded(workspaces, withheld, form.workspace);
  useLayoutEffect(() => {
    if (needed) {
      change(here, () => ({ more: true }));
    }
  }, [needed, here, change]);
  // It closes as the person leaves the form, so New session never opens on it.
  useLayoutEffect(() => {
    if (hidden && more) {
      change(here, () => ({ more: false }));
    }
  }, [hidden, more, here, change]);
  const openedFor = useRef(toMake);
  useLayoutEffect(() => {
    if (!hidden && openedFor.current !== toMake) {
      openedFor.current = toMake;
      change(here, () => ({ more: true }));
    }
  }, [toMake, hidden, here, change]);
  // Then the button to make one is brought into view, after the page has gone to its
  // top for the new view (App.tsx). The second click of a double-click lands on
  // whatever has come under the pointer, so for a moment the form takes none.
  const makeButton = useRef<HTMLButtonElement>(null);
  const section = useRef<HTMLElement>(null);
  const broughtFor = useRef(toMake);
  useEffect(() => {
    if (hidden || !more || broughtFor.current === toMake) {
      return;
    }
    broughtFor.current = toMake;
    makeButton.current?.scrollIntoView?.({ block: "nearest" });
    const until = performance.now() + SETTLE_MS;
    const drop = (e: MouseEvent) => {
      // A key's click, and a screen reader's, counts no clicks.
      if (e.detail > 0 && e.timeStamp < until && section.current?.contains(e.target as Node | null) === true) {
        e.preventDefault();
        e.stopPropagation();
      }
    };
    document.addEventListener("mousedown", drop, true);
    document.addEventListener("click", drop, true);
    return () => {
      document.removeEventListener("mousedown", drop, true);
      document.removeEventListener("click", drop, true);
    };
  }, [toMake, hidden, more]);
  const setMore = useCallback((open: boolean) => change(here, () => ({ more: open })), [here, change]);
  const opens = pullRequestKind(form, runAs, chosen);
  const opensNow = useRef(opens);
  opensNow.current = opens;
  // github is the GitHub notice and the kind it was asked for; it's drawn
  // only while that kind is the one chosen. githubAsk goes up with each pick
  // and each Start, so an answer to an earlier question is dropped.
  const [github, setGithub] = useState<{ kind: string; problem: GithubProblem } | null>(null);
  const githubAsk = useRef(0);
  const githubShown = github !== null && github.kind === opens ? github.problem : null;

  useEffect(() => {
    setGithub(null);
    if (opens !== null && bridge !== undefined) {
      const ask = ++githubAsk.current;
      void askGithub(bridge).then((problem) => {
        if (ask === githubAsk.current && problem !== null) {
          setGithub({ kind: opens, problem });
        }
      });
    }
    return () => {
      githubAsk.current++;
    };
  }, [opens, bridge]);

  useEffect(() => {
    live.current = true;
    return () => {
      live.current = false;
    };
  }, []);

  // showRecord shows a workspace that isn't finished.
  const showRecord = useCallback((r: MakeRecord) => {
    setRecord(r);
    setConfirming(false);
    setMode("record");
  }, []);

  // reload reads the workspaces again and chooses the row pick finds, if any,
  // in whose form, then shows the new-task form.
  const reload = useCallback(
    async (whose: string, pick: (rows: Workspace[]) => Workspace | undefined) => {
      const r = await readWorkspaces();
      if (!live.current) {
        return;
      }
      if (r.ok) {
        setWorkspaces(r.value);
        const chosen = pick(r.value.workspaces);
        if (chosen !== undefined) {
          change(whose, ({ form: f }) => ({ form: { ...f, workspace: chosen.root }, chosen: true }));
        } else {
          chooseFirst(whose, r.value.workspaces[0]);
        }
      } else if (r.reason === "refused") {
        onRefused?.();
      }
      setRecord(null);
      setRecordNotice(null);
      setConfirming(false);
      setMode("task");
    },
    [readWorkspaces, onRefused, change, chooseFirst],
  );

  // ended handles a make or retry that's no longer running. One that left a
  // record shows it; a finished one reads the workspaces again and chooses
  // the new one.
  const ended = useCallback(
    async (doc: Makes) => {
      const last = doc.last;
      setRun(null);
      setUnread(unreadableRecords(doc));
      const kept = keptRecord(doc);
      if (kept !== undefined) {
        setMakeNotice(null);
        showRecord(kept);
        return;
      }
      const next = afterMakeEnded(last);
      setMakeNotice(next.notice);
      if (last !== null && last.result === "finished") {
        const r = await readWorkspaces();
        if (!live.current) {
          return;
        }
        if (r.ok) {
          setWorkspaces(r.value);
          // A made workspace niwa doesn't list yet leaves the choice as it
          // was rather than guess at another workspace.
          const made = madeWorkspace(r.value.workspaces, last);
          if (made !== undefined) {
            change(makingFor.current, ({ form: f }) => ({ form: { ...f, workspace: made.root }, chosen: true }));
          } else {
            chooseFirst(makingFor.current, r.value.workspaces[0]);
          }
        } else if (r.reason === "refused") {
          onRefused?.();
        }
      }
      setMode(next.mode);
    },
    [readWorkspaces, onRefused, showRecord, change, chooseFirst],
  );

  // showWorkspaces takes one read of the workspaces document: a good one is
  // drawn, and gives the form its first workspace unless one is chosen.
  const showWorkspaces = useCallback(
    (r: Awaited<ReturnType<typeof getWorkspaces>>) => {
      if (r.ok) {
        setWorkspaces(r.value);
        chooseFirst(hereNow.current, r.value.workspaces[0]);
      } else if (r.reason === "refused") {
        onRefused?.();
      }
    },
    [onRefused, chooseFirst],
  );

  useEffect(() => {
    let live = true;
    void readWorkspaces().then((r) => {
      if (!live) {
        return;
      }
      showWorkspaces(r);
      if (!r.ok && r.reason !== "refused") {
        setWorkspaces("failed");
      }
    });
    void getRunAs(fetchFn).then((r) => {
      if (live && r.ok) {
        setRunAs(runAsOptions(r.value.options));
      }
    });
    // A page opened while a make runs goes straight to following it.
    void getMakes(fetchFn).then((r) => {
      if (!live || !r.ok) {
        return;
      }
      setUnread(unreadableRecords(r.value));
      setDefaultParent(r.value.default_parent ?? "");
      if (r.value.current !== null) {
        setRun(r.value.current);
        setMode("making");
      }
    });
    return () => {
      live = false;
    };
  }, [fetchFn, readWorkspaces, showWorkspaces]);

  // After a new setup check, and each time the page reads them again by itself,
  // the workspaces are read again; a read that fails leaves the last document.
  // One the open form is kept from counts as failed, so it's made again.
  const keeps = useRef(false);
  keeps.current = keepsForm && !hidden && workspaces !== null && !niwaNotReady(workspaces);
  useEffect(() => {
    if (setupReads === 0) {
      return;
    }
    let current = true;
    void readWorkspaces().then((r) => {
      if (!current) {
        return;
      }
      if (r.ok && keeps.current && niwaNotReady(r.value)) {
        onSetupRead?.(null);
        return;
      }
      showWorkspaces(r);
      onSetupRead?.(r.ok ? r.value : null);
    });
    return () => {
      current = false;
    };
  }, [setupReads, readWorkspaces, showWorkspaces, onSetupRead]);

  // Opening the form after an answer that wasn't niwa ready reads the
  // workspaces again, once, so a niwa put right since is seen. The last answer
  // stays drawn until a good read replaces it, with CHECKING_AGAIN under it
  // while the read runs. A version probe slower than this read's time limit
  // goes on without it, and the next opening gets what it found.
  const wasHidden = useRef(hidden);
  const [checking, setChecking] = useState(false);
  useEffect(() => {
    const opened = wasHidden.current && !hidden;
    wasHidden.current = hidden;
    if (!opened || checking || !niwaNotReady(workspaces)) {
      return;
    }
    setChecking(true);
    void readWorkspaces().then((r) => {
      if (live.current) {
        setChecking(false);
        showWorkspaces(r);
      }
    });
  }, [hidden, checking, workspaces, readWorkspaces, showWorkspaces]);

  // While the chosen workspace is missing or has a problem, opening the form
  // reads the workspaces again unless a read is out. The reads after that, while
  // it's open, are the page's own (workspaceReads.ts).
  const wasClosed = useRef(true);
  useEffect(() => {
    const opened = wasClosed.current && !hidden;
    wasClosed.current = hidden;
    if (!opened || out.current > 0 || form.workspace === "" || niwaNotReady(workspaces) || (problem === undefined && !unlisted(workspaces, form.workspace))) {
      return;
    }
    void readWorkspaces().then((r) => {
      if (live.current) {
        showWorkspaces(r);
      }
    });
  }, [hidden, problem, workspaces, form.workspace, readWorkspaces, showWorkspaces]);

  // While a make runs, the box reads it every second until it ends.
  useEffect(() => {
    if (mode !== "making") {
      return;
    }
    let stopped = false;
    let inFlight = false;
    const timer = setInterval(() => {
      if (inFlight) {
        return;
      }
      inFlight = true;
      void getMakes(fetchFn).then((r) => {
        inFlight = false;
        if (stopped) {
          return;
        }
        if (r.ok) {
          if (r.value.current !== null) {
            setRun(r.value.current);
          } else {
            stopped = true;
            clearInterval(timer);
            void ended(r.value);
          }
        } else if (r.reason === "refused") {
          onRefused?.();
        }
      });
    }, MAKE_POLL_MS);
    return () => {
      stopped = true;
      clearInterval(timer);
    };
  }, [mode, fetchFn, ended, onRefused]);

  // openMake shows the make form and asks the core afresh for the default
  // folder, which an untouched folder takes.
  const openMake = useCallback(() => {
    change(hereNow.current, () => ({ notice: null }));
    setMakeNotice(null);
    setMode("make-form");
    void getMakes(fetchFn).then((r) => {
      if (!live.current || !r.ok) {
        return;
      }
      const parent = r.value.default_parent ?? "";
      setDefaultParent(parent);
      setFields((f) => withParent(f, parent));
    });
  }, [fetchFn, change]);

  const backToTask = useCallback(() => {
    setMakeNotice(null);
    setMode("task");
  }, []);

  // openRecord shows a kept record by its id, read afresh: the run instead if
  // one is live, or the new-task box if the record is gone.
  const openRecord = useCallback(
    async (id: string) => {
      const whose = hereNow.current;
      change(whose, () => ({ notice: null }));
      setRecordNotice(null);
      const r = await getMakes(fetchFn);
      if (!live.current) {
        return;
      }
      if (!r.ok) {
        if (r.reason === "refused") {
          onRefused?.();
        }
        return;
      }
      setUnread(unreadableRecords(r.value));
      if (r.value.current !== null) {
        setRun(r.value.current);
        setMode("making");
        return;
      }
      const found = (r.value.records ?? []).find((k) => k.id === id);
      if (found !== undefined) {
        showRecord(found);
      } else {
        await reload(whose, () => undefined);
      }
    },
    [fetchFn, onRefused, reload, showRecord, change],
  );

  const retry = useCallback(
    async (repo: string) => {
      if (record === null || asking) {
        return;
      }
      const kept = record;
      makingFor.current = hereNow.current;
      setAsking(true);
      setRecordNotice(null);
      const r = await retryRepo(fetchFn, kept.id, repo);
      setAsking(false);
      switch (r.result) {
        case "started":
          setRun({
            id: kept.id,
            kind: "retry",
            repo,
            name: kept.name,
            folder: kept.folder,
            listed: kept.listed,
            steps: [],
            repos: kept.repos,
          });
          setMode("making");
          return;
        case "refused":
          setRecordNotice({ repo, sentence: r.sentence !== "" ? r.sentence : fallbackSentence(r.reason), detail: r.detail });
          return;
        case "unreadable":
          setRecordNotice({ repo, sentence: r.sentence, detail: "" });
          return;
        case "not-sent":
          setRecordNotice({ repo, sentence: RETRY_NOT_SENT, detail: "" });
          return;
        case "credential":
          onRefused?.();
      }
    },
    [fetchFn, record, asking, onRefused],
  );

  const goOn = useCallback(() => {
    if (record === null) {
      return;
    }
    const kept = record;
    void reload(hereNow.current, (rows) => recordWorkspace(rows, kept));
  }, [record, reload]);

  const confirmDismiss = useCallback(async () => {
    if (record === null || asking) {
      return;
    }
    const kept = record;
    const whose = hereNow.current;
    setAsking(true);
    setRecordNotice(null);
    const r = await dismissMake(fetchFn, kept.id);
    setAsking(false);
    setConfirming(false);
    switch (r.result) {
      case "dismissed":
        setUnread((u) => u.filter((k) => k.id !== kept.id));
        await reload(whose, (rows) => rows.find((w) => w.root === kept.folder) ?? rows.find((w) => w.name === kept.name));
        return;
      case "refused":
        setRecordNotice({ repo: "", sentence: r.sentence !== "" ? r.sentence : fallbackSentence(r.reason), detail: r.detail });
        return;
      case "unreadable":
        setRecordNotice({ repo: "", sentence: r.sentence, detail: "" });
        return;
      case "not-sent":
        setRecordNotice({ repo: "", sentence: DISMISS_NOT_SENT, detail: "" });
        return;
      case "credential":
        onRefused?.();
    }
  }, [fetchFn, record, asking, reload, onRefused]);

  // The make form calls the one it had as its button was pressed, so here is the
  // workspace the window showed then.
  const makeStarted = useCallback(
    (id: string, sent: MakeFields) => {
      makingFor.current = here;
      setRun({ id, kind: "make", name: sent.name.trim(), folder: sent.folder.trim(), listed: false, steps: [], repos: [] });
      setMode("making");
    },
    [here],
  );

  const submit = useCallback(
    async (e: FormEvent) => {
      e.preventDefault();
      if (busy.current.has(here) || !canStart(form, starting, lost, withheld !== null || notFinished(workspaces, form.workspace))) {
        return;
      }
      // A choice Run as doesn't show for the chosen workspace isn't sent.
      const sent = offeredRunAs(runAs, chosen).some((o) => o.id === form.runAs) ? form : { ...form, runAs: PLAIN.id };
      busy.current.add(here);
      change(here, () => ({ starting: true, notice: null }));
      // The person may have signed in since the pick, so gh is asked again.
      // A case the form is already showing doesn't hold the start; a new one
      // shows first, and the next press starts. When this workspace's form has
      // another kind by the time gh answers, the press isn't sent as something
      // the person didn't choose. A window that shows another workspace by then,
      // or has been to one and back, left this form as it was.
      if (opens !== null && bridge !== undefined) {
        const ask = ++githubAsk.current;
        const problem = await askGithub(bridge);
        if (ask === githubAsk.current) {
          setGithub(problem === null ? null : { kind: opens, problem });
        }
        if ((hereNow.current === here && opensNow.current !== opens) || (problem !== null && problem !== githubShown)) {
          busy.current.delete(here);
          change(here, () => ({ starting: false }));
          return;
        }
      }
      const r = await startTask(fetchFn, { workspace: sent.workspace, run_as: sent.runAs, text: sent.text, name: sent.name.trim() });
      busy.current.delete(here);
      // The form keeps the person's own choice, not what stood in for it.
      const next = afterStart(form, r);
      // A session that started leaves More options closed for the next one. What
      // was chosen there stays, and the line under the title names it.
      change(here, () => ({ starting: false, ...next, ...(r.result === "started" ? { more: false } : {}) }));
      if (next === null) {
        onRefused?.();
        return;
      }
      if (r.result === "started") {
        onStarted?.(r.id, sent.workspace, r.warnings);
      }
      // The core refuses a start while a setup item is failing. The page
      // offers no start then, so this refusal means the setup changed after
      // the page last read it: the workspaces are read again, and the page
      // draws the band from what they say now.
      if (r.result === "refused" && r.reason === SETUP_INCOMPLETE) {
        const again = await readWorkspaces();
        if (!live.current) {
          return;
        }
        if (again.ok) {
          setWorkspaces(again.value);
        } else if (again.reason === "refused") {
          onRefused?.();
        }
      }
    },
    [fetchFn, readWorkspaces, here, change, form, starting, lost, withheld, workspaces, runAs, chosen, opens, bridge, githubShown, onRefused, onStarted],
  );

  // While a setup item is failing the form isn't drawn at all, whatever it
  // was showing. It stays mounted, so what was typed, a make's progress and
  // the workspaces it reads are still here when the setup passes.
  if (startsWithheld(workspaces)) {
    return null;
  }

  if (mode === "make-form") {
    return (
      <section ref={section} className="new-task" aria-label="New session">
        <h2>Make a workspace</h2>
        <MakeForm
          fetchFn={fetchFn}
          fields={fields}
          defaultParent={defaultParent}
          notice={makeNotice}
          lost={lost}
          onChange={setFields}
          onNotice={setMakeNotice}
          onBack={backToTask}
          onStarted={makeStarted}
          onRefused={onRefused}
          skillsInstalled={runAs.some((o) => o.id !== PLAIN.id)}
        />
      </section>
    );
  }
  if (mode === "making" && run !== null) {
    return (
      <section ref={section} className="new-task" aria-label="New session">
        <h2>Make a workspace</h2>
        <MakeView run={run} />
      </section>
    );
  }

  if (mode === "record" && record !== null) {
    return (
      <section ref={section} className="new-task" aria-label="New session">
        <h2>Workspace not finished</h2>
        <RecordView
          record={record}
          running={false}
          asking={asking || lost}
          confirming={confirming}
          notice={recordNotice}
          onRetry={(repo) => void retry(repo)}
          onGoOn={goOn}
          onDismiss={() => setConfirming(true)}
          onConfirm={() => void confirmDismiss()}
          onCancel={() => setConfirming(false)}
        />
      </section>
    );
  }

  return (
    <NewTaskView
      workspaces={workspaces}
      none={none}
      checking={checking}
      unreadable={unread}
      onRetryRecord={(id) => void openRecord(id)}
      makeNotice={makeNotice}
      onMake={openMake}
      makeButton={makeButton}
      section={section}
      withheld={withheld}
      runAs={runAs}
      form={form}
      starting={starting}
      lost={lost}
      notice={notice}
      github={githubShown}
      more={more}
      onMore={setMore}
      unwritten={unwritten}
      onUnwritten={() => setUnwritten(true)}
      onChange={changeForm}
      onSubmit={(e) => void submit(e)}
    />
  );
}

interface ViewProps {
  workspaces: Workspaces | "failed" | null;
  // none stands in for the sentence of a document that lists no workspace.
  none?: string | undefined;
  // checking says the workspaces are being read again after an answer that
  // wasn't niwa ready.
  checking?: boolean | undefined;
  // withheld says why nothing can start in the chosen workspace (cannotStart).
  withheld?: string | null | undefined;
  runAs: RunAs[];
  form: Form;
  starting: boolean;
  lost?: boolean | undefined;
  notice: StartNotice | null;
  // github is what's wrong with gh's sign-in for the chosen kind, if anything.
  github?: GithubProblem | null | undefined;
  // makeNotice is how the last make ended, when it didn't finish.
  makeNotice?: MakeNotice | null | undefined;
  // more says More options is open, and onMore is called as it opens or closes.
  more?: boolean | undefined;
  onMore?: ((open: boolean) => void) | undefined;
  // unwritten says Start was pressed with nothing written, which onUnwritten tells.
  unwritten?: boolean | undefined;
  onUnwritten?: (() => void) | undefined;
  onChange: (f: Form) => void;
  onSubmit: (e: FormEvent) => void;
  onMake?: (() => void) | undefined;
  makeButton?: RefObject<HTMLButtonElement | null> | undefined;
  section?: RefObject<HTMLElement | null> | undefined;
  // onRetryRecord opens the view of a workspace that isn't finished.
  onRetryRecord?: ((id: string) => void) | undefined;
  // unreadable are the records bunki couldn't read, each offered by its
  // file name with a way to its view, where it can only be dismissed.
  unreadable?: MakeRecord[] | undefined;
}

// NewTaskView draws the box. Starting is offered only when niwa is ready and
// lists a workspace; otherwise the box says why not.
export function NewTaskView({
  workspaces,
  none,
  checking = false,
  withheld = null,
  runAs,
  form,
  starting,
  lost = false,
  notice,
  github = null,
  makeNotice = null,
  more = false,
  onMore,
  unwritten = false,
  onUnwritten,
  onChange,
  onSubmit,
  onMake,
  makeButton,
  section,
  onRetryRecord,
  unreadable = [],
}: ViewProps) {
  const text = useRef<HTMLTextAreaElement>(null);
  const make = canOfferMake(workspaces) && (
    <button ref={makeButton} type="button" className="make-open" disabled={starting} onClick={onMake}>
      Make a workspace
    </button>
  );
  const startNotice = notice !== null && <StartNoticeView notice={notice} />;
  let body;
  if (workspaces === null) {
    body = startNotice;
  } else if (workspaces === "failed" || workspaces.state !== "ready" || workspaces.workspaces.length === 0) {
    body = (
      <>
        <p className="notice">{workspaces === "failed" ? NOT_READ : (none ?? workspaces.sentence ?? NOT_READ)}</p>
        {checking && (
          <p className="notice" role="status">
            {CHECKING_AGAIN}
          </p>
        )}
        {startNotice}
        {make !== false && (
          <MoreOptions open={more} onOpen={onMore}>
            {make}
          </MoreOptions>
        )}
      </>
    );
  } else {
    const chosen = workspaces.workspaces.find((w) => w.root === form.workspace);
    const unfinished = chosen?.not_finished === true;
    const offered = shownRunAs(workspaces.workspaces, form, runAs);
    // The ids of the reasons above Start, which describe it to a screen reader.
    const reasons = [
      ...(form.workspace === "" ? ["nothing-chosen"] : []),
      ...(withheld !== null ? ["cannot-start"] : []),
      ...(unfinished ? ["not-finished"] : []),
      ...(lost ? ["start-lost"] : []),
      ...(notice !== null && notice.kind !== "started" ? ["start-refused"] : []),
    ];
    body = (
      <form
        className="new-task-form"
        onSubmit={(e) => {
          if (form.text.trim() === "") {
            e.preventDefault();
            // The line is drawn before the focus comes, so a screen reader says it
            // with the box.
            flushSync(() => onUnwritten?.());
            text.current?.focus();
            return;
          }
          onSubmit(e);
        }}
      >
        <div className="new-task-field">
          <label className="label" htmlFor="new-task-text">
            What should it do?
          </label>
          <textarea
            ref={text}
            id="new-task-text"
            value={form.text}
            disabled={starting}
            rows={5}
            aria-invalid={unwritten ? true : undefined}
            aria-describedby={unwritten ? "unwritten" : undefined}
            onChange={(e) => onChange({ ...form, text: e.target.value })}
          />
        </div>
        <div className="new-task-field">
          <label className="label" htmlFor="new-task-name">
            Name (you can leave this empty)
          </label>
          <input
            id="new-task-name"
            type="text"
            value={form.name}
            disabled={starting}
            onChange={(e) => onChange({ ...form, name: e.target.value })}
          />
        </div>
        {github !== null && <GithubNotice problem={github} />}
        {form.workspace === "" && (
          <p id="nothing-chosen" className="notice" role="status">
            {CHOOSE_ONE}
          </p>
        )}
        {withheld !== null && (
          <p id="cannot-start" className="notice cannot-start" role="status">
            {withheld}
          </p>
        )}
        {chosen !== undefined && unfinished && (
          <div className="notice not-finished" role="status">
            <div id="not-finished">
              <p>Not cloned: {(chosen.missing ?? []).join(", ")}</p>
              <p>{CANT_START}</p>
            </div>
            {chosen.make_id !== undefined && chosen.make_id !== "" && (
              <button type="button" className="make-retry" onClick={() => onRetryRecord?.(chosen.make_id ?? "")}>
                {RETRY}
              </button>
            )}
          </div>
        )}
        {lost && (
          <p id="start-lost" className="notice" role="status">
            {CANT_START_LOST}
          </p>
        )}
        {startNotice !== false && <div id="start-refused">{startNotice}</div>}
        <div className="new-task-acts">
          {/* What comes and goes above Start moves it, so it takes no press just after. */}
          <button
            type="submit"
            className="primary"
            aria-describedby={reasons.length > 0 ? reasons.join(" ") : undefined}
            disabled={!onlyTextMissing(form, starting, lost, withheld !== null || unfinished)}
            {...settles("start")}
          >
            {starting ? STARTING : "Start"}
          </button>
          {unwritten && (
            <p id="unwritten" className="unwritten">
              {WRITE_FIRST}
            </p>
          )}
        </div>
        <MoreOptions open={more} onOpen={onMore}>
          <div className="new-task-field">
            <label className="label" htmlFor="new-task-workspace">
              Workspace
            </label>
            <select
              id="new-task-workspace"
              value={form.workspace}
              disabled={starting}
              onChange={(e) => onChange(chooseWorkspace(form, e.target.value, workspaces.workspaces, runAs))}
            >
              {/* Without its own option the browser would show the first one as chosen. */}
              {form.workspace === "" && (
                <option value="" disabled>
                  {CHOOSE}
                </option>
              )}
              {chosen === undefined && form.workspace !== "" && <option value={form.workspace}>{unlistedLabel(form.workspace)}</option>}
              {workspaces.workspaces.map((w) => (
                <option key={w.root} value={w.root}>
                  {workspaceLabel(w)}
                </option>
              ))}
            </select>
          </div>
          <div className="new-task-field">
            <label className="label" htmlFor="new-task-run-as">
              Run as
            </label>
            <select
              id="new-task-run-as"
              value={offered.some((o) => o.id === form.runAs) ? form.runAs : PLAIN.id}
              disabled={starting}
              aria-describedby={chosen !== undefined && offered.length < runAs.length ? "run-as-no-skills" : undefined}
              onChange={(e) => onChange({ ...form, runAs: e.target.value })}
            >
              {offered.map((o) => (
                <option key={o.id} value={o.id}>
                  {o.label}
                </option>
              ))}
            </select>
            {chosen !== undefined && offered.length < runAs.length && (
              <p id="run-as-no-skills" className="notice no-skills">
                {NO_SKILLS}
              </p>
            )}
          </div>
          {make}
        </MoreOptions>
      </form>
    );
  }
  const listed = workspaces !== null && workspaces !== "failed" && workspaces.state === "ready" ? workspaces.workspaces : [];
  return (
    <section ref={section} className="new-task" aria-label="New session">
      <h2>New session</h2>
      {listed.length > 0 && <p className="new-task-lead">{whereLine(listed, form, runAs)}</p>}
      {body}
      {makeNotice !== null && <MakeNoticeView notice={makeNotice} />}
      {unreadable.length > 0 && (
        <ul className="unreadable-records" aria-label="Records bunki couldn't read">
          {unreadable.map((r) => (
            <li key={r.id} className="notice not-finished">
              <span className="make-repo-name">{r.file ?? r.id}</span> - {NOT_FINISHED_MARK}
              <p>{r.no_retry_sentence !== "" ? r.no_retry_sentence : UNREADABLE_RECORD}</p>
              <button type="button" className="make-record-open" onClick={() => onRetryRecord?.(r.id)}>
                {OPEN_RECORD}
              </button>
            </li>
          ))}
        </ul>
      )}
    </section>
  );
}

// MoreOptions is the form's closed part. The browser opens and closes it, and
// says so, also when it opens the part to show a word found in it.
function MoreOptions({ open, onOpen, children }: { open: boolean; onOpen: ((open: boolean) => void) | undefined; children: ReactNode }) {
  return (
    <details className="new-task-more" open={open} onToggle={(e) => onOpen?.(e.currentTarget.open)}>
      <summary>{MORE_OPTIONS}</summary>
      <div className="new-task-more-body">{children}</div>
    </details>
  );
}

// leftOutSentence says how many of niwa's warnings aren't shown, and why.
function leftOutSentence(n: number): string {
  const [what, them] = n === 1 ? ["1 more warning, or part of one", "it"] : [`${n} more warnings, or parts of them`, "them"];
  return `niwa printed ${what}. bunki doesn't show ${them}, because a warning may hold an address or a credential, or there were too many; niwa prints its warnings in full when it runs in a terminal.`;
}

// CUT_SHORT is what a start's notice says when bunki stopped waiting for the
// rest of niwa's output.
const CUT_SHORT =
  "This session started. bunki stopped waiting for the rest of niwa's output, so some of its warnings may be missing.";

// WARNED comes before what niwa printed.
const WARNED = "niwa printed warnings as it started this session.";

// ALL_WARNINGS names the notice's whole text to a screen reader.
const ALL_WARNINGS = "All the warnings from the start";

// StartWarningsView shows what niwa warned of as it started a session, and
// that some of it may be missing, until the person dismisses it. Each line is
// a text child, so nothing in it is markup or a link. It takes the look of the
// notice a removal leaves.
//
// over says it stands over a conversation, where nothing scrolls by itself: it's
// one text there, cut to three lines, and Show all puts all of it into the
// conversation. covered says that a question lies over both.
export function StartWarningsView({ warnings, onDismiss, over = false, covered = false }: { warnings: StartWarnings; onDismiss: () => void; over?: boolean; covered?: boolean }) {
  if (over) {
    const said = [
      ...(warnings.lines.length > 0 || warnings.leftOut > 0 ? [WARNED] : []),
      ...warnings.lines,
      ...(warnings.leftOut > 0 ? [leftOutSentence(warnings.leftOut)] : []),
      ...(warnings.cutShort ? [CUT_SHORT] : []),
    ];
    return (
      <section className="remove-notice start-warnings" aria-label="Warnings from the start" inert={covered}>
        <Cut text={said.join("\n")} of={ALL_WARNINGS} words instead={said[0] ?? ""} />
        {/* Beside Show all, and drawn as that is. */}
        <div className="cut-more">
          <button type="button" onClick={onDismiss} {...settles("dismiss-start-warnings")}>
            Dismiss
          </button>
        </div>
      </section>
    );
  }
  return (
    <section className="remove-notice" aria-label="Warnings from the start">
      {(warnings.lines.length > 0 || warnings.leftOut > 0) && <p>{WARNED}</p>}
      {warnings.lines.map((line, i) => (
        <p key={i} className="detail">
          {line}
        </p>
      ))}
      {warnings.leftOut > 0 && <p>{leftOutSentence(warnings.leftOut)}</p>}
      {warnings.cutShort && <p>{CUT_SHORT}</p>}
      <button type="button" onClick={onDismiss}>
        Dismiss
      </button>
    </section>
  );
}

// StartNoticeView shows a start's notice. niwa's detail is a text child,
// which React escapes.
export function StartNoticeView({ notice }: { notice: StartNotice }) {
  switch (notice.kind) {
    case "started":
      return (
        <p className="notice sent" role="status">
          Started. The session shows in the list in a moment.
        </p>
      );
    case "refused":
      return (
        <div className="notice refused" role="alert">
          <p>{notice.sentence}</p>
          {notice.detail !== "" && <p className="detail">{notice.detail}</p>}
        </div>
      );
    case "unreadable":
      return (
        <p className="notice unreadable" role="alert">
          {notice.sentence}
        </p>
      );
    case "not-sent":
      return (
        <p className="notice" role="alert">
          bunki didn't start this session.
        </p>
      );
  }
}
