import { useCallback, useEffect, useLayoutEffect, useMemo, useReducer, useRef, useState } from "react";
import { flushSync } from "react-dom";
import { AGENTS_TAB, AgentsHere, useAgentsHere } from "./agentsHere";
import {
  answerQuestion,
  getChanges,
  getConversation,
  getSteps,
  getTasks,
  keepWarnings,
  keptWarnings,
  type Fetch,
  type KeptWarnings,
  type QuestionReply,
  type StartWarnings,
} from "./api";
import { useAnswering } from "./answering";
import { useAskStates, useShownTrees } from "./askStates";
import { Chooser, listedState, WORKSPACES_HEADING } from "./Chooser";
import { CardPlace, usePointer } from "./cardPlace";
import { useChat } from "./chat";
import { awaitedIn, goesOn, isLost, joined, keepItems, nextConversation, samePart, type Part } from "./conversationParts";
import type { ConversationState, EarlierState } from "./Conversation";
import { Drafts } from "./drafts";
import { FIND, FindField, useFind } from "./FindField";
import { Frame, type FrameStorage } from "./Frame";
import { HandOffNotice } from "./HandOffNotice";
import { inHidden } from "./hidden";
import { arrange, concerns, lineageRoots, needsBand, needsTops, offList, placementOf, railOrder, shortFor, useLineage, whileChoosing, withoutAnswered, workspaceNames, type NeedsBand, type Placement, type Rail, type WorkspaceNames } from "./lineage";
import { useNeeds } from "./needsPoll";
import { PermissionCard } from "./PermissionCard";
import { answerable, QuestionSlot } from "./QuestionCard";
import { SetupBand, setupItems, startsWithheld } from "./SetupBand";
import { usePresence, type PresenceHost } from "./presence";
import type { MenuItem } from "./Menu";
import { MessageBox } from "./MessageBox";
import { NewTask, StartNoticeView, StartWarningsView } from "./NewTask";
import { useGroups } from "./groups";
import { AgentsPane, OpensRows, OUTPUT_TAB, OutputPane, useOutput } from "./openOutput";
import { NEW_SESSION, Overview } from "./Overview";
import { notifyBatch, sameIds, type Bridge } from "./notify";
import type { RailViewStore } from "./railView";
import { NEW_SESSION_FORM, openedSession, OVERVIEW, sameScreen, shownScreen, WAITING, WORKSPACES, type Go, type Screen } from "./screen";
import { lostLine, stepLineState, type StepLineState } from "./StepLine";
import { StepsTab } from "./StepsTab";
import { STEPS_TAB } from "./SidePane";
import { useSettle } from "./settle";
import { goneReason, TaskList } from "./TaskList";
import type { Conversation as ConversationDoc, SetupItem, Workspaces } from "./types";
import { hear, NOTHING_HEARD, standing } from "./unread";
import { modeIds, sessionWaits, useModes, useWaits, waitTargets, type SessionWaits, type WaitsBySession } from "./waits";
import { waitingItem, WaitingScreen } from "./WaitingScreen";
import { rowWaits, waitingOf } from "./waitingCount";
import type { WindowWorkspace } from "./windowWorkspace";
import { WorkspaceMenu } from "./WorkspaceMenu";
import { useReadOnceEmptied, useWorkspaceReads } from "./workspaceReads";

// The page refreshes the list and the selected conversation this often.
export const POLL_MS = 5000;

// listRest is how long the timer waits after a list read ends before it asks
// for the next: half as long as that read took, once that's long enough for a
// tick to fall inside it, and nothing for a quicker read. niwa works on a
// listing the whole time it runs, so one that takes about as long as the timer
// would otherwise start again the moment it ended and keep a processor busy
// for as long as the page is open; with the rest, the timer's listings run at
// most two thirds of the time (bunki#215).
export function listRest(tookMs: number): number {
  const rest = tookMs / 2;
  return tookMs + rest > POLL_MS ? rest : 0;
}

// CHANGE_CHECK_MS is how often the page reads bunki-core's change count
// (GET /api/changes), which moves whenever a permission request is held or
// stops being held. When it moved, the page reads the list again from the
// core's recent read, which runs no niwa, so a session it doesn't have open
// is marked Waiting on you about a second after it asks rather than at the
// next 5-second refresh (bunki#121). Each check reads one counter in the
// core; only a check that sees the count move reads the list. It's a short
// read rather than a request the core holds open until something changes:
// Chromium allows six connections per host, shared by every bunki window
// in the app, so one held request per window would leave the other reads
// too few.
export const CHANGE_CHECK_MS = 1000;

// LOST_AFTER_TIMEOUTS is how many list reads in a row may run past their
// timeout before the page shows the connection lost. A busy host can take
// longer than one read's wait to list its sessions, so one slow read keeps
// the last list on screen; a core that refuses the connection or answers an
// error shows lost at once.
export const LOST_AFTER_TIMEOUTS = 3;

// WAIT_CLOCK_MS is how often the time the wait lines are worked out at moves
// on, so a "today" time and "Recorded N min" don't go stale while the list and
// the waits stay the same.
export const WAIT_CLOCK_MS = 30_000;

// The wordmark's text, and the name assistive technology reads for it: the
// button goes home, which the two characters and the name alone don't say.
export const WORDMARK = "分岐 bunki";
export const WORDMARK_NAME = "bunki, home";

// nameless is what a start whose answer named no session is kept under: the
// workspace the window showed as it was sent. No session's id begins so.
const nameless = (root: string | null | undefined) => `started in ${root ?? ""}`;

// SESSION_GONE stands where the message box would for a session read as
// gone: its Claude Code job no longer exists, so nothing can take a message.
// When the box holds typed words, they stay above it, read-only.
// bunki-core gives the same sentence for its session-gone refusal.
export const SESSION_GONE = "This session was removed from Claude Code, so it can't be resumed or messaged.";

interface Props {
  // frameStorage keeps the list's fold and width for each workspace.
  frameStorage?: FrameStorage | undefined;
  // fetchFn sends the page's credential with every request.
  fetchFn: Fetch;
  // onRefused is called when the core no longer takes the credential.
  onRefused?: () => void;
  // viewStore keeps the rail's Tree or Flat choice across loads.
  viewStore?: RailViewStore | undefined;
  // workspace is the window's workspace: the page lists only its sessions,
  // and shows the workspaces to choose from while it has none. main.tsx
  // always passes one; without it (as in tests of other views) the page lists
  // every workspace's sessions and leads to no other workspace.
  workspace?: WindowWorkspace | undefined;
  // bridge is the desktop app's channel to its main process, which raises
  // the one desktop notification: the page sends what its band drew at the
  // end of each wait cycle and what each task list named, and hears a
  // session to select and whether notifications are off. main.tsx passes
  // the preload's; without one, as in a plain browser tab, nothing notifies.
  bridge?: Bridge | undefined;
  // presence is what the page's presence tracker reads: the window's focus
  // and input, the clock and timers. main.tsx always passes one; without it
  // (as in tests of other views) the page says nothing about presence.
  presence?: PresenceHost | undefined;
  // checkOnOpen says the page asks the desktop app for a new setup check as
  // it opens, since its window opened after the app's own check.
  checkOnOpen?: boolean | undefined;
}

// Selection is the selected task as the fetches see it. generation goes up on
// every switch; a conversation answer is shown only while the generation it
// was asked under is current, so a late answer for the task selected before
// is dropped instead of shown under the new one.
interface Selection {
  id: string | null;
  generation: number;
}

// Held is where the selected session's conversation stands as the reads see
// it, under the generation it belongs to: the latest window's start, which
// each poll reads from, and the older windows, the earliest first.
interface Held {
  generation: number;
  start: string | undefined;
  parts: Part[];
}

// unasked is a conversation without what its session waited on.
function unasked(conversation: ConversationDoc): ConversationDoc {
  const { card: _card, question: _question, notice: _notice, ...rest } = conversation;
  return rest;
}

export function App({ fetchFn, onRefused, viewStore, frameStorage, workspace, bridge, presence, checkOnOpen = false }: Props) {
  usePointer();
  useSettle();
  // The last session list and the last workspaces document, with the order they
  // came in: order goes up as a list is asked for and as a document arrives.
  const [heard, tell] = useReducer(hear, NOTHING_HEARD);
  const { list: fullList, workspaces } = heard;
  const order = useRef(0);
  // The window's workspace root; undefined when the page has no window
  // workspace and lists every workspace's sessions.
  const [root, setRoot] = useState<string | null | undefined>(workspace?.root);
  // rootNow is root for an answer that comes after the workspace changed.
  const rootNow = useRef(root);
  // The window's sessions: those of its workspace, none while it has none. Its
  // problems are the window's too, so it says nothing of another workspace's.
  const list = useMemo(
    () =>
      fullList === null || root === undefined
        ? fullList
        : { ...fullList, tasks: fullList.tasks.filter((t) => t.workspace_root === root), problems: fullList.problems.filter((p) => concerns(p, root)) },
    [fullList, root],
  );
  // The screen last asked for (screen.ts), which `go` alone sets. A
  // window opens on Overview.
  const [asked, setAsked] = useState<Screen>(OVERVIEW);
  // What's typed in Overview's search field. The list's is another (useFind).
  const [sought, setSought] = useState("");
  const selected = openedSession(asked);
  // Each session's unsent text, kept while another view shows.
  const [drafts] = useState(() => new Drafts());
  const [conversation, setConversation] = useState<ConversationDoc | null>(null);
  const [conversationState, setConversationState] = useState<ConversationState>("loading");
  // The conversation is read a window at a time: the latest window, which
  // each poll reads again from its start so new items append, and the
  // windows Earlier messages loads before it (parts).
  const [parts, setParts] = useState<Part[]>([]);
  const [earlierState, setEarlierState] = useState<EarlierState>("idle");
  const held = useRef<Held>({ generation: 0, start: undefined, parts: [] });
  // readingParts is the generation whose older windows are being read again.
  const readingParts = useRef<number | undefined>(undefined);
  // startedNotice is the start the main area still says "Started." for: the
  // form hides the moment niwa answers, so its own notice would go unread.
  // It holds the session the start opened ("" when the answer named none)
  // and goes with the first update read for that session or the person's
  // next move. niwa answers a start once the session runs, so the first
  // read may already hold its prompt: that read's item count is the notice's
  // baseline (seen), and only a later read holding more items ends it. With
  // no session named, nothing is read for it, and the notice stays until
  // the person moves.
  const [startedNotice, setStartedNotice] = useState<{ id: string; seen: number | null } | null>(null);
  // What niwa warned of as it started sessions, shown over each session's
  // conversation until dismissed. The browser's storage keeps them across
  // loads. A start whose answer named no session has its warnings under
  // nameless, over that workspace's Overview, and only in this load.
  const [warned, setWarned] = useState<KeptWarnings[]>(keptWarnings);
  const setWarnings = useCallback((id: string, warnings: StartWarnings | null) => {
    if (!id.startsWith(nameless(null))) {
      keepWarnings(id, warnings);
    }
    setWarned((old) => [...(warnings === null ? [] : [{ id, ...warnings }]), ...old.filter((w) => w.id !== id)]);
  }, []);
  // Each flag says the last read of its resource got no answer from the core.
  // A failed list read means the connection is lost: every mark shows as
  // Can't tell and nothing is started or sent until a list read answers. A
  // failed conversation read alone says "bunki isn't responding.".
  // conversationFailed is "busy" when the core only said it's busy, which leaves
  // a call at work as it was, and "failed" for any other read without a
  // conversation, a second busy answer in a row included: then no call reads as
  // running.
  const [listFailed, setListFailed] = useState(false);
  const [conversationFailed, setConversationFailed] = useState<false | "busy" | "failed">(false);
  // steps is the selected task's workflow step, undefined until a read answers.
  const [steps, setSteps] = useState<StepLineState | undefined>(undefined);
  // listFailedNow is listFailed as the step read sees it when its answer
  // arrives, which may be before React has rendered the list's answer.
  const listFailedNow = useRef(false);
  // listTimeouts counts the list reads in a row that ran past their timeout.
  const listTimeouts = useRef(0);

  // tick counts the timer's refreshes. Lineage is read once per tick and
  // apart from refresh(), so a lineage read that's slow or never answers
  // holds back neither the list nor the conversation; a root is also asked
  // once as soon as the list names it.
  const [tick, setTick] = useState(0);
  const lineage = useLineage(fetchFn, lineageRoots(list), tick);

  // The workspaces' names, from the document the new-session form reads. The
  // rail asks for none itself; until the form has read one, and for a root it
  // doesn't name, the rail shows the last element of the root's path.
  const [names, setNames] = useState<WorkspaceNames>(new Map());
  const gotWorkspaces = useCallback((doc: Workspaces) => {
    const named = workspaceNames(doc);
    setNames((old) => (old.size === named.size && [...named].every(([at, name]) => old.get(at) === name) ? old : named));
    tell({ workspaces: doc, at: ++order.current });
  }, []);
  // What the page may say of a workspace that document doesn't hold: niwa may
  // only be unable to read it.
  const { gone, none, askList, askWorkspaces } = useMemo(() => standing(heard, root), [heard, root]);
  // The workspaces show in place of the other screens while the window has no
  // workspace, and when niwa no longer lists the window's, which one it can't
  // read doesn't count as.
  const choosing = root === null || gone;
  // What the desktop app's setup check found failing or couldn't tell about,
  // from the same document: the band under the top bar draws it. While an
  // item is failing no session can start, so the page offers no way to the
  // new-session form (the rail's button, Overview's, the chooser's
  // Make a workspace, which opens the same form) and doesn't draw the form;
  // one that was open gives way to Overview. An item that can't be told
  // withholds nothing. The list, a conversation and its message box never
  // look at this.
  const setup = useMemo(() => setupItems(workspaces), [workspaces]);
  const withheld = startsWithheld(workspaces);
  const screen = shownScreen(asked, { choosing, withheld });
  const formOpen = screen.name === "new-session";
  // checkAgain has the desktop app check the setup again, then the form read
  // the workspaces document again (setupReads), which carries the result. A
  // check the app refuses or fails changes nothing, and the document read
  // then says what bunki-core was last told. It settles once that read is
  // over, with the items it found, or null when there's no new answer: the
  // app refused or failed the check, or the read got no document. Only that
  // read settles it (gotSetup), not another one that was under way.
  // The page's own reads of the workspaces (readByItself) raise setupReads too,
  // and keepsForm marks them as reads nobody asked for.
  const [{ setupReads, keepsForm }, setSetupReads] = useState({ setupReads: 0, keepsForm: false });
  // setupOut says that read is out.
  const [setupOut, setSetupOut] = useState(false);
  const askSetup = useCallback((byItself = false) => {
    setSetupOut(true);
    setSetupReads((was) => ({ setupReads: was.setupReads + 1, keepsForm: byItself }));
  }, []);
  const readByItself = useCallback(() => askSetup(true), [askSetup]);
  const awaitingSetup = useRef<((items: SetupItem[] | null) => void)[]>([]);
  // askedAgainOver is the document a workspace that reads again has had the
  // form read once more for. A read that got none is made again as any other
  // (workspaceReads.ts). In a hidden page it waits for the first session list
  // once the page is in sight.
  const askedAgainOver = useRef<Workspaces | null>(null);
  useEffect(() => {
    if (!askWorkspaces) {
      // The next one that can be read again is another matter, also over the
      // same document.
      askedAgainOver.current = null;
    } else if (askedAgainOver.current !== workspaces && presence?.hidden() !== true) {
      askedAgainOver.current = workspaces;
      readByItself();
    }
  }, [askWorkspaces, workspaces, fullList, readByItself, presence]);
  // notRead says the last read of the workspaces got no document. The
  // Workspaces screen says so while the page has none at all.
  const [notRead, setNotRead] = useState(false);
  const gotNoWorkspaces = useCallback(() => setNotRead(true), []);
  const gotSetup = useCallback((doc: Workspaces | null) => {
    setSetupOut(false);
    setNotRead(doc === null);
    awaitingSetup.current.splice(0).forEach((settle) => settle(doc === null ? null : setupItems(doc)));
  }, []);
  const checkAgain = useMemo(
    () =>
      bridge === undefined
        ? undefined
        : async () => {
            const finished = await bridge.recheck().then(
              () => true,
              () => false,
            );
            const read = new Promise<SetupItem[] | null>((resolve) => awaitingSetup.current.push(resolve));
            askSetup();
            const items = await read;
            return finished ? items : null;
          },
    [bridge, askSetup],
  );
  // The workspaces are read again and again by themselves (workspaceReads.ts)
  // while the title bar's menu, the Workspaces screen or the new-session form
  // shows them, and while something is wrong: the last read brought no list, or
  // a list without the window's workspace. That says nothing unless the answer
  // does. The page's first read is out until it has one.
  const [menuShown, setMenuShown] = useState(false);
  const reading = setupOut || (workspaces === null && !notRead);
  const own = listedState(workspaces, root ?? "");
  const amiss = notRead || (workspaces !== null && (own === "unknown" || (own === "gone" && typeof root === "string")));
  useWorkspaceReads(presence, menuShown || screen.name === "workspaces" || formOpen || amiss, reading, readByItself);
  useReadOnceEmptied(presence, list, root, reading, readByItself);
  const readingNow = useRef(reading);
  readingNow.current = reading;
  const showMenu = useCallback(
    (shown: boolean) => {
      setMenuShown(shown);
      if (shown && !readingNow.current) {
        readByItself();
      }
    },
    [readByItself],
  );
  const askedOnOpen = useRef(false);
  useEffect(() => {
    if (checkOnOpen && checkAgain !== undefined && !askedOnOpen.current) {
      askedOnOpen.current = true;
      void checkAgain();
    }
  }, [checkOnOpen, checkAgain]);
  useEffect(() => {
    if (withheld) {
      setAsked((was) => (was.name === "new-session" ? OVERVIEW : was));
    }
  }, [withheld]);

  // The rail arranged once per draw, in the rail's order, for the rail and
  // Overview alike.
  const arranged = useMemo(() => arrange(list?.tasks ?? [], lineage, names, listFailed, railOrder), [list, lineage, names, listFailed]);
  // Each top session's needs, read on the needs poller's own cycle
  // of 5 to 7 seconds, two at a time, once the rail is settled. While the connection is
  // lost or a root's lineage hasn't answered, the poller keeps the last
  // settled rail's top sessions, so a tree keeps its last answer rather
  // than losing it until the rail settles again.
  const settledTops = useRef<string[]>([]);
  if (arranged.settled && !arranged.lost) {
    settledTops.current = needsTops(arranged);
  }
  const needs = useNeeds(fetchFn, settledTops.current, onRefused);
  // Each stopped session's wait and each need's raiser, read on the wait
  // poller's own 5-second cycle, four at a time in all. Only a session
  // marked your_turn or waiting has its harness read; a need's raiser is
  // read by koto's name under the tree that owns the need, unless its mark
  // rules a read out or the tree's harness read of it already names the
  // same koto session (waitTargets). The targets lean on the poller's own
  // harness answers, so useWaits works them out from each answer it holds.
  // While the connection is lost nothing is read, and no row draws a line.
  const targetsFor = useCallback((held: WaitsBySession) => waitTargets(arranged, needs, held), [arranged, needs]);
  // At the end of each wait cycle the bridge, when there is one, gets a
  // snapshot of the band last drawn (notifyBatch).
  const drawnBand = useRef<NeedsBand | null>(null);
  const latestBridge = useRef(bridge);
  latestBridge.current = bridge;
  const sendBatch = useCallback(() => {
    if (drawnBand.current !== null) {
      latestBridge.current?.observe(notifyBatch(drawnBand.current));
    }
  }, []);
  const { waits, raisers } = useWaits(fetchFn, targetsFor, onRefused, sendBatch);
  // Each session whose wait answer has nothing armed is asked whether it's
  // interactive, on the mode poller's 5-second cycle, two at a time: a
  // session at its turn with no hold whose wait is ok and not armed, null
  // or ended. No other session's mode is read.
  const modeSessions = useMemo(() => (listFailed ? [] : modeIds(list?.tasks ?? [], waits)), [list, listFailed, waits]);
  const modes = useModes(fetchFn, modeSessions, onRefused);
  // The time the wait lines are worked out at, moved on every
  // WAIT_CLOCK_MS.
  const [clock, setClock] = useState(() => Date.now());
  useEffect(() => {
    const timer = setInterval(() => setClock(Date.now()), WAIT_CLOCK_MS);
    return () => clearInterval(timer);
  }, []);
  // What each listed session's wait says, worked out once per draw: its
  // mark, its line and, for the header, the whole wait. The line's words
  // name a session by its listed name and a need by the text the needs
  // reads hold.
  const saidWaits = useMemo((): SessionWaits => {
    const tasks = list?.tasks ?? [];
    const names = new Map(tasks.map((t) => [t.id, t.name]));
    return sessionWaits(tasks, waits, { needs, names, now: clock, lost: listFailed }, modes);
  }, [list, listFailed, waits, needs, modes, clock]);
  // What waits on the person, worked out once for the count and the
  // Waiting screen. Each need's stop mark comes from its raiser's read; placement
  // holds where the last band put each need, so a read that can't tell
  // leaves it there and only its mark goes. The time is read afresh here
  // rather than from clock: the memo runs again on every answer, and a
  // 30-second clock would let a raiser answer pass its 10 seconds unseen.
  const placement = useRef<Placement>(new Map());
  // Which questions the person has open and has answered, kept here so that it
  // outlives the screen that shows them. One that's answered waits no more, though
  // koto's list may hold it for a few seconds yet.
  // Once the list lacks it that's over: koto can open a question again, and it waits then.
  const asks = useAskStates(root);
  const { settled, change: changeAsk } = asks;
  useEffect(() => {
    if (list !== null && !choosing) {
      offList(arranged, needs, settled).forEach((identity) => changeAsk(identity, { settled: undefined }));
    }
  }, [list, choosing, arranged, needs, settled, changeAsk]);
  // A list that came with a problem may lack a session that waits, unless the
  // problem is another workspace's.
  const listShort = list !== null && shortFor(list.problems, root);
  const rail = useMemo((): Rail => {
    const now = Date.now();
    const read = withoutAnswered(needsBand(arranged, needs, { reads: waits, raisers, prior: placement.current, now, listShort }), settled);
    const band = choosing ? whileChoosing(read) : { ...read, inWorkspace: typeof root === "string" };
    const waiting = waitingOf(band, list !== null);
    const names = new Map([...arranged.placed.values()].map((p) => [p.task.id, p.task.name]));
    return { arranged, waits: rowWaits(saidWaits, waiting, waits, { needs, names, now }), band, waiting };
  }, [arranged, needs, saidWaits, waits, raisers, listShort, root, choosing, list, settled]);
  // Overview's groups, worked out whatever screen shows: one opened after the
  // connection is lost then still has the groups from before.
  const { groups, untold } = useGroups(rail, root);
  // The trees as drawn, kept here so that they outlive the screen that shows them.
  const trees = useShownTrees(rail.band, asks, root);
  // Placement is kept from the band that was drawn, never from one
  // abandoned mid-render, so it's stored after the draw commits.
  useEffect(() => {
    placement.current = placementOf(rail.band);
    drawnBand.current = rail.band;
  }, [rail]);

  const selection = useRef<Selection>({ id: null, generation: 0 });
  // The refresh in flight, if any. One asked for while another runs joins it
  // rather than starting a second pair of fetches.
  const inFlight = useRef<Promise<void> | null>(null);
  // When the timer may next ask for niwa's list (see listRest), on the clock
  // of performance.now, which setting the system's clock doesn't move. Only
  // the timer keeps to it: a start and a change of the change count read at
  // once. A read bunki-core never answered sets no rest, so a lost connection
  // shows as soon as it would without one.
  const listDue = useRef(0);
  // The selection generation of the step read in flight, if any. It runs
  // beside the list and conversation reads, not inside their refresh, so a
  // slow koto never holds up their next poll; a step read asked for while
  // one for the same selection runs is skipped.
  const stepsInFlight = useRef<number | null>(null);
  const region = useRef<HTMLElement>(null);

  // The ids last sent to the bridge, unfiltered, so each list read whose ids
  // changed sends them once.
  const sentIds = useRef<string[] | null>(null);
  const loadList = useCallback(async (recent: boolean) => {
    const asked = performance.now();
    // A recent list may be from before it was asked for (see Answer).
    const at = recent ? 0 : ++order.current;
    const r = await getTasks(fetchFn, recent);
    if (!r.ok && r.reason === "timeout" && ++listTimeouts.current < LOST_AFTER_TIMEOUTS) {
      // A slow read keeps whatever the page shows: the last list, or the
      // first read's wait.
      return;
    }
    if (r.ok || r.reason !== "timeout") {
      listTimeouts.current = 0;
      if (!recent) {
        const ended = performance.now();
        listDue.current = ended + listRest(ended - asked);
      }
    }
    if (r.ok) {
      listFailedNow.current = false;
      tell({ list: r.value, at });
      setListFailed(false);
      const ids = r.value.tasks.map((t) => t.id);
      if (latestBridge.current !== undefined && !sameIds(sentIds.current, ids)) {
        sentIds.current = ids;
        latestBridge.current.listed(ids);
      }
    } else if (r.reason === "refused") {
      onRefused?.();
    } else {
      listFailedNow.current = true;
      tell({ failed: true, at });
      setListFailed(true);
      setSteps((was) => was && lostLine(was));
    }
  }, [fetchFn, onRefused]);

  // keepParts sets the older windows, as the reads and the page see them.
  const keepParts = useCallback((generation: number, next: Part[]) => {
    held.current = { ...held.current, generation, parts: next };
    setParts(next);
  }, []);

  // forget drops the windows the page held for the session it leaves.
  const forget = useCallback((generation: number) => {
    held.current = { generation, start: undefined, parts: [] };
    setParts([]);
    setEarlierState("idle");
  }, []);

  // readParts reads each older window that holds a call at work again, since
  // the call's end shows in the window it began in. It reads one after another, as
  // bunki-core takes two conversation reads at once from all its windows together,
  // and not while an earlier round is still under way, so no older answer comes
  // after a newer one. A window read again keeps
  // its edges. When one can't be read, or comes with other edges, its calls
  // can't be told to run any more, until a later read says more. One busy answer
  // leaves it as it was, a second in a row doesn't.
  const readParts = useCallback(
    async (id: string, generation: number) => {
      if (readingParts.current === generation) {
        return;
      }
      readingParts.current = generation;
      // read answers whether the round goes on.
      const read = async (part: Part): Promise<boolean> => {
        const r = await getConversation(fetchFn, id, { before: part.end });
        const all = held.current.generation === generation ? held.current.parts : [];
        const at = samePart(all, part);
        const now = all[at];
        // The page may have dropped the window meanwhile, or loaded it anew.
        if (now === undefined || !goesOn(now)) {
          return true;
        }
        if (!r.ok && r.reason === "refused") {
          onRefused?.();
          return false;
        }
        const same = r.ok && r.value.status === "ok" && r.value.start === part.start && r.value.end === part.end;
        const next = same
          ? { ...now, items: keepItems(now.items, r.value.items), ...awaitedIn(r.value.items, now), busy: false, untold: false }
          : !r.ok && r.reason === "busy"
            ? { ...now, busy: true, untold: now.untold || now.busy }
            : { ...now, busy: false, untold: true };
        if (next.items !== now.items || next.untold !== now.untold || next.busy !== now.busy || next.unsure !== now.unsure) {
          keepParts(generation, all.map((p, i) => (i === at ? next : p)));
        }
        return true;
      };
      try {
        for (const part of held.current.parts.filter(goesOn)) {
          if (held.current.generation !== generation || !(await read(part))) {
            break;
          }
        }
      } finally {
        if (readingParts.current === generation) {
          readingParts.current = undefined;
        }
      }
    },
    [fetchFn, onRefused, keepParts],
  );

  const loadConversation = useCallback(
    async (id: string, generation: number) => {
      const from = held.current.generation === generation ? held.current.start : undefined;
      const r = await getConversation(fetchFn, id, from === undefined ? { open: true } : { from, open: true });
      if (selection.current.generation !== generation) {
        return;
      }
      if (r.ok) {
        if (from !== undefined && !isLost(r.value) && r.value.start !== from) {
          // The core couldn't read from the window's start (the record was
          // replaced or cut) and answered its latest window: that replaces
          // what the page holds.
          keepParts(generation, []);
          setEarlierState("idle");
        }
        // A lost record's answer has no start. The old one stays, so a record that
        // comes back is read on from there and joins the parts still held.
        held.current = { ...held.current, generation, start: isLost(r.value) ? from : r.value.start };
        setConversation((was) => nextConversation(was, r.value));
        void readParts(id, generation);
        setConversationState("shown");
        const count = r.value.items.length;
        setStartedNotice((n) => {
          if (n === null || n.id !== id) {
            return n;
          }
          if (n.seen === null) {
            return { id, seen: count };
          }
          return count > n.seen ? null : n;
        });
        setConversationFailed(false);
      } else if (r.reason === "refused") {
        onRefused?.();
      } else if (r.reason === "gone") {
        // The core answered: the task left the list. What's shown stays, but
        // for what it waited on, which nothing here can answer any more.
        setConversation((was) => (was === null ? null : unasked(was)));
        setConversationState("gone");
        setConversationFailed(false);
      } else {
        // One busy answer loses nothing. A second in a row may, as may one after
        // a read that failed.
        const { reason } = r;
        setConversationFailed((was) => (was === false ? reason : "failed"));
      }
    },
    [fetchFn, onRefused, keepParts, readParts],
  );

  // loadEarlier reads the window before the earliest one the page holds and
  // puts its items before the others. An answer that doesn't end where that
  // window starts is the core's latest window, its cursor stale, and
  // replaces what the page holds; one for a view that changed while it was
  // read is dropped.
  const loadEarlier = useCallback(async () => {
    const { id, generation } = selection.current;
    if (id === null || held.current.generation !== generation) {
      return;
    }
    const before = held.current.parts[0]?.start ?? held.current.start;
    if (before === undefined) {
      return;
    }
    setEarlierState("loading");
    const r = await getConversation(fetchFn, id, { before });
    const now = held.current;
    if (selection.current.generation !== generation || now.generation !== generation || (now.parts[0]?.start ?? now.start) !== before) {
      return;
    }
    if (!r.ok) {
      if (r.reason === "refused") {
        onRefused?.();
      }
      setEarlierState("failed");
      return;
    }
    if (r.value.status !== "ok") {
      setEarlierState("failed");
      return;
    }
    setEarlierState("idle");
    if (r.value.end === before && r.value.start !== undefined) {
      const { items, start } = r.value;
      keepParts(generation, [{ items, start, end: before, earlier: r.value.earlier === true, ...awaitedIn(items), busy: false, untold: false }, ...now.parts]);
      return;
    }
    keepParts(generation, []);
    held.current = { ...held.current, start: r.value.start };
    setConversation((was) => nextConversation(was, r.value));
  }, [fetchFn, onRefused, keepParts]);

  // loadSteps reads the selected task's step. listRead, when given, ends
  // once the same poll's list read has: the list read itself, or the whole
  // refresh in flight when the poll joined one. A step read that fails waits
  // for it before it's shown, so a failure that comes first can't put its sentence
  // in the Steps tab when the page is about to show it lost its
  // connection. Only the steps wait; the list and the conversation
  // never wait on the step read.
  const loadSteps = useCallback(
    async (id: string, generation: number, listRead?: Promise<unknown>) => {
      if (stepsInFlight.current === generation) {
        return;
      }
      stepsInFlight.current = generation;
      try {
        const r = await getSteps(fetchFn, id);
        if (!r.ok && r.reason === "failed" && listRead !== undefined) {
          await listRead;
        }
        if (selection.current.generation !== generation) {
          return;
        }
        if (r.ok) {
          // The core answered for this session, so its state is kept even
          // while the list read fails. The pane says that the connection is
          // lost until the list is read again, and then has this answer.
          setSteps(stepLineState(r.value.status, r.value.runs));
        } else if (r.reason === "refused") {
          onRefused?.();
        } else if (r.reason === "gone") {
          setSteps({ status: "none" });
        } else if (listFailedNow.current) {
          // With the connection lost, a failed read says no more than the
          // list's does. Runs may no longer be true, so they give way to
          // unreadable, and every other state stays.
          setSteps((was) => was && lostLine(was));
        } else {
          setSteps({ status: "unreadable" });
        }
      } finally {
        if (stepsInFlight.current === generation) {
          stepsInFlight.current = null;
        }
      }
    },
    [fetchFn, onRefused],
  );

  // refresh starts a step read for the selected task on every call, beside
  // the list and conversation reads rather than inside them, so a refresh
  // that joins one in flight still reads the step, unless a step read for
  // this selection is still running.
  // With recent, the list comes from the core's recent read with its marks
  // read afresh (see CHANGE_CHECK_MS); the timer reads niwa's list.
  const refresh = useCallback((recent = false): Promise<void> => {
    const { id, generation } = selection.current;
    const running = inFlight.current;
    if (running !== null) {
      if (id !== null) {
        void loadSteps(id, generation, running);
      }
      return running;
    }
    const listRead = loadList(recent);
    if (id !== null) {
      void loadSteps(id, generation, listRead);
    }
    const done = () => {
      inFlight.current = null;
    };
    const started = Promise.all([listRead, id === null ? null : loadConversation(id, generation)]).then(done, done);
    inFlight.current = started;
    return started;
  }, [loadList, loadConversation, loadSteps]);

  // started reads the list again once a task has started, so it shows
  // without waiting for the timer. A refresh already in flight began before
  // the start, so a fresh one follows it.
  const started = useCallback(() => {
    const running = inFlight.current ?? Promise.resolve();
    void running.then(() => refresh());
  }, [refresh]);

  // replyTo posts the person's reply to a session's question, and reads the
  // conversation again when the question is or may be over, so its card goes.
  const replyTo = useCallback(
    async (id: string, questionId: string, reply: QuestionReply) => {
      const r = await answerQuestion(fetchFn, id, questionId, reply);
      if (r.ok || r.reason === "ended" || r.reason === "not_delivered" || r.reason === "not_known") {
        started();
      } else if (r.reason === "credential") {
        onRefused?.();
      }
      return r;
    },
    [fetchFn, onRefused, started],
  );

  const answering = useAnswering(asks, { fetchFn, lost: rail.arranged.lost, root, onRefused, onAnswered: started });

  // When the workspaces document lacks the window's workspace, or any at all,
  // only a session list asked for since says whether niwa just can't read it.
  // It's asked for at once, once a document, rather than at the timer's next
  // turn.
  useEffect(() => {
    if (askList) {
      started();
    }
  }, [askList, workspaces, started]);

  useEffect(() => {
    void refresh();
    const poll = () => {
      void refresh();
      setTick((n) => n + 1);
    };
    let resting: ReturnType<typeof setTimeout> | undefined;
    const timer = setInterval(() => {
      clearTimeout(resting);
      const rest = listDue.current - performance.now();
      if (rest > 0) {
        resting = setTimeout(poll, rest);
      } else {
        poll();
      }
    }, POLL_MS);
    return () => {
      clearInterval(timer);
      clearTimeout(resting);
    };
  }, [refresh]);

  // changed reads the marks again once the change count moved. A refresh in
  // flight may have been answered before the change, so the read follows
  // it rather than joining it; changes seen while one waits share it.
  const changeQueued = useRef(false);
  const changed = useCallback(() => {
    const running = inFlight.current;
    if (running === null) {
      void refresh(true);
      return;
    }
    if (changeQueued.current) {
      return;
    }
    changeQueued.current = true;
    void running.then(() => {
      changeQueued.current = false;
      void refresh(true);
    });
  }, [refresh]);
  const changedNow = useRef(changed);
  changedNow.current = changed;

  // The change count is read every CHANGE_CHECK_MS, one read at a time. The
  // first answer only sets where the count stands; a failed read changes
  // nothing, and the 5-second refresh goes on whatever this check sees.
  useEffect(() => {
    let live = true;
    let seen: number | null = null;
    let checking = false;
    const check = async () => {
      if (checking) {
        return;
      }
      checking = true;
      const r = await getChanges(fetchFn);
      checking = false;
      if (!live || !r.ok) {
        return;
      }
      if (seen !== null && r.value.seq !== seen) {
        changedNow.current();
      }
      seen = r.value.seq;
    };
    void check();
    const timer = setInterval(() => void check(), CHANGE_CHECK_MS);
    return () => {
      live = false;
      clearInterval(timer);
    };
  }, [fetchFn]);

  // A newly shown view is read from the top, but for a conversation, whose own
  // column opens at its end (useReadingPlace). Only a switch moves the main
  // area; a refresh never does.
  useLayoutEffect(() => {
    if (region.current !== null) {
      region.current.scrollTop = 0;
    }
  }, [asked, formOpen]);

  // movedOn says another view was picked since the form was last opened, by
  // the person or by a start another window handed over, so a start answered
  // after that leaves the view alone. A form a failing setup item closes
  // isn't a pick, so the start's session still opens. It's a ref
  // because a start's answer calls the handler of the draw it was asked in.
  const movedOn = useRef(false);

  // go shows a screen, and is the only way the page changes the one it's on.
  // Leaving a conversation unmounts it: the text typed and not sent in its
  // message box stays in drafts, and a late read of it is dropped by the
  // generation. Going to the conversation that's open reads nothing again.
  // Overview's search ends with any of them, one that leads to Overview itself
  // included.
  const go: Go = useCallback(
    (to) => {
      movedOn.current = to.name !== "new-session";
      setStartedNotice(null);
      setSought("");
      setAsked((was) => (sameScreen(was, to) ? was : to));
      const id = openedSession(to);
      if (id === selection.current.id) {
        return;
      }
      const generation = selection.current.generation + 1;
      selection.current = { id, generation };
      setConversation(null);
      forget(generation);
      setConversationFailed(false);
      setSteps(undefined);
      if (id !== null) {
        setConversationState("loading");
        void loadConversation(id, generation);
        void loadSteps(id, generation);
      }
    },
    [loadConversation, loadSteps, forget],
  );
  const goHome = useCallback(() => go(OVERVIEW), [go]);
  // findSession is the bar's Find: Overview, with the focus in its search field.
  // Overview is drawn first, so the field is there to take it.
  const overviewField = useRef<HTMLInputElement>(null);
  const findSession = () => {
    flushSync(goHome);
    overviewField.current?.focus();
  };
  const openForm = useCallback(() => go(NEW_SESSION_FORM), [go]);
  const show = useCallback((id: string) => go({ name: "conversation", id }), [go]);
  // The ways to the form are handed out only while a session can start.
  const offerForm = withheld ? undefined : openForm;
  // The Workspaces screen's Make a workspace leads to the form's own, which is
  // under More options: each press has the form open that part.
  const [toMake, setToMake] = useState(0);
  const openToMake = useCallback(() => {
    setToMake((n) => n + 1);
    openForm();
  }, [openForm]);

  // select is a click on a row or a band entry: on the selected session it
  // goes home, on any other it shows that session.
  const select = (id: string) => {
    if (id === selection.current.id) {
      goHome();
    } else {
      show(id);
    }
  };

  // A start closes the form and shows the new session, whose row is selected
  // as soon as the list read that follows names it, with the start's
  // "Started." notice over it. An answer that names no session still closes
  // the form, to Overview with the notice: the list read shows what
  // was started. The notice is set after goHome and show, which clear it.
  const openStarted = useCallback(
    (id: string) => {
      started();
      if (id !== "") {
        show(id);
      } else {
        goHome();
      }
      setStartedNotice({ id, seen: null });
    },
    [started, show, goHome],
  );

  // A session started in another workspace is handed to that workspace's
  // window, which opens, or comes forward, for it and opens the session
  // there with the notice (openStarted, through the subscription below).
  // Unless the person has moved on, this window goes home, so the start shows
  // in one window only.
  //
  // Whatever the person went to while the start waited for its answer stays:
  // the list read shows what was started. A start that named no session has
  // only its notice to show for it, so that still shows, over their view.
  //
  // root here is the workspace the window showed as the start was sent. Once
  // the window shows another, a start in the one it left opens nothing: its
  // session is in that workspace's list.
  const startedSession = useCallback(
    (id: string, startedIn: string, warnings?: StartWarnings) => {
      // Kept before the other window opens, which reads them as it does. A
      // start that named no session replaces the notice of the one before it,
      // with none when it has no warnings.
      if (warnings !== undefined || id === "") {
        // One sent before the window had a workspace belongs to its first.
        setWarnings(id === "" ? nameless(root ?? rootNow.current) : id, warnings ?? null);
      }
      const now = rootNow.current;
      const left = now !== root;
      if (left && startedIn === root) {
        started();
        return;
      }
      const stay = movedOn.current || left;
      if (now !== undefined && startedIn !== now) {
        started();
        if (!stay) {
          goHome();
        }
        workspace?.open(startedIn, id);
        return;
      }
      if (stay) {
        started();
        if (id === "") {
          setStartedNotice({ id, seen: null });
        }
        return;
      }
      openStarted(id);
    },
    [started, openStarted, goHome, root, workspace, setWarnings],
  );

  // A start another window handed to this window's workspace opens here,
  // whatever this window showed: it was opened, or brought forward, for it.
  useEffect(() => {
    if (typeof root !== "string" || workspace?.started === undefined) {
      return;
    }
    return workspace.started(root, (id) => {
      setWarned((old) => [...keptWarnings().filter((w) => w.id === id), ...old.filter((w) => w.id !== id)]);
      openStarted(id);
    });
  }, [workspace, root, openStarted]);

  // A click on a notification selects the session it names, which the main
  // process checked is in this window's latest list. Notifications turned
  // off by a refusal say so as the band's last line; a window opened after
  // the refusal asks as it mounts. A click that comes as the window changes its
  // workspace may name a session of the one it left, which gets its own window.
  const [notifyOff, setNotifyOff] = useState(false);
  const selectNotified = (id: string) => {
    const now = rootNow.current;
    const its = fullList?.tasks.find((t) => t.id === id)?.workspace_root;
    if (typeof now === "string" && its !== undefined && its !== now) {
      workspace?.open(its);
    } else {
      show(id);
    }
  };
  const latestSelect = useRef(selectNotified);
  latestSelect.current = selectNotified;
  useEffect(() => {
    if (bridge === undefined) {
      return;
    }
    let mounted = true;
    const offSelect = bridge.onSelect((id) => latestSelect.current(id));
    const offOff = bridge.onNotificationsOff(() => setNotifyOff(true));
    bridge.notificationsOff().then(
      (off) => {
        if (off && mounted) {
          setNotifyOff(true);
        }
      },
      () => {},
    );
    return () => {
      mounted = false;
      offSelect();
      offOff();
    };
  }, [bridge]);

  // choose makes picked the window's workspace, and leads to its Overview. The
  // one the window shows already only leads there.
  const choose = useCallback(
    (picked: string) => {
      if (picked !== rootNow.current) {
        // What a start without a session's name warned of while the window had
        // no workspace goes with it to its first.
        setWarned((old) => old.map((w) => (w.id === nameless(null) ? { ...w, id: nameless(picked) } : w)));
        rootNow.current = picked;
        workspace?.choose(picked);
        setRoot(picked);
      }
      goHome();
    },
    [workspace, goHome],
  );

  // openWorkspaces shows the workspaces. The page may have read them long ago,
  // so they're read again, unless a read is out.
  const openWorkspaces = useCallback(() => {
    go(WORKSPACES);
    setNotRead(false);
    if (!readingNow.current) {
      askSetup();
    }
  }, [go, askSetup]);

  const rootName = root === undefined || root === null ? null : (names.get(root) ?? root.split("/").filter(Boolean).pop() ?? root);

  // Esc goes home from anywhere but a field: in a text box or a select it's
  // the person's way out of typing or of an open list, not of the view. Held
  // down after it closed something else, it does nothing more. It's asked after
  // the search fields, so it listens anew once one may have come: the list's
  // comes with the workspace, and Overview's with its screen. A text that's
  // still in Overview's field then is hidden beside the open list, and stays:
  // going home empties it, so it's put back.
  const onOverview = screen.name === "overview";
  useEffect(() => {
    const onKey = (event: KeyboardEvent) => {
      if (event.key !== "Escape" || event.repeat || event.defaultPrevented) {
        return;
      }
      const tag = (event.target as { localName?: unknown } | null)?.localName;
      if (tag === "input" || tag === "textarea" || tag === "select") {
        return;
      }
      goHome();
      if (onOverview) {
        setSought(sought);
      }
    };
    document.addEventListener("keydown", onKey);
    return () => document.removeEventListener("keydown", onKey);
  }, [goHome, root, onOverview, sought]);

  // A change of view can take the focused control with it (a home entry, a
  // card's button, the form's Start). Focus then goes to the main area, so
  // the next Tab lands on the new view's first control and not back at the
  // top of the page. A control that's still there, a row or the wordmark,
  // keeps focus.
  const viewed = useRef({ asked, formOpen, choosing });
  useEffect(() => {
    if (viewed.current.asked === asked && viewed.current.formOpen === formOpen && viewed.current.choosing === choosing) {
      return;
    }
    viewed.current = { asked, formOpen, choosing };
    const active = document.activeElement;
    if (active === null || active === document.body || !document.body.contains(active) || inHidden(active)) {
      region.current?.focus();
    }
  }, [asked, formOpen, choosing]);

  const lost = listFailed;
  // The places the list's menu and its icons lead to.
  const find = useFind(root ?? null);
  const chat = useChat(selected, lost ? undefined : list?.tasks, root);
  const items: MenuItem[] = [
    { name: "new", label: NEW_SESSION, short: "New", tip: NEW_SESSION, onSelect: openForm, current: formOpen, disabled: withheld, barOnly: true },
    // A window with no workspace has no Waiting screen to open.
    ...(choosing ? [] : [waitingItem(rail.waiting, lost, screen.name === "waiting", () => go(WAITING))]),
    {
      name: "chat",
      label: "Chat",
      short: "Chat",
      tip: "Chat, back to the conversation",
      onSelect: () => chat !== null && show(chat.id),
      current: screen.name === "conversation",
      disabled: chat === null || choosing || (list !== null && !list.tasks.some((t) => t.id === chat.id)),
      barOnly: true,
      badge: chat === null || chat.replies === 0 ? undefined : { text: String(chat.replies), says: chat.replies === 1 ? "1 new reply" : `${chat.replies} new replies`, kind: "replies" },
    },
    { name: "overview", label: "Overview", short: "Overview", tip: "Overview of the sessions", onSelect: goHome, current: screen.name === "overview", disabled: choosing },
    ...(workspace === undefined
      ? []
      : [{ name: "workspaces", label: WORKSPACES_HEADING, short: WORKSPACES_HEADING, tip: WORKSPACES_HEADING, onSelect: openWorkspaces, current: screen.name === "workspaces" } as const]),
    // The open list has a search field of its own.
    { name: "find", label: FIND, short: "Find", tip: FIND, onSelect: findSession, disabled: choosing, barOnly: true },
  ];

  const shownConversation = useMemo(() => joined(conversation, parts), [conversation, parts]);
  const question = conversation?.question;
  const asking = question !== undefined && answerable(question);
  // askedIn is the open session once it has asked a question here. The slot
  // then stays, since it may hold what the person typed after the question went.
  const [askedIn, setAskedIn] = useState<string | null>(null);
  const slotFor = question !== undefined || askedIn === selected ? selected : null;
  if (slotFor !== askedIn) {
    setAskedIn(slotFor);
  }
  const selectedTask = list?.tasks.find((t) => t.id === selected);
  const noticed = conversation?.card === undefined && !asking && !lost ? conversation?.notice : undefined;
  // With nothing to show, the conversation gets no card at all rather than an
  // empty one. Once the session has asked a question, its slot counts as one,
  // empty or not.
  const carded = conversation?.card !== undefined || slotFor !== null || noticed !== undefined;
  // While niwa can't read the window's workspace, a conversation read fails for
  // that, not because bunki doesn't respond. The list's own line says so. A page
  // with no window workspace can't tell whose session failed, so it says both.
  const workspaceUnread = typeof root === "string" && (list?.problems.some((p) => p.subject === root) ?? false);
  const shownWarnings = warned.find((w) => w.id === (selected ?? nameless(root)));
  const selectedMark = lost ? "unknown" : selectedTask?.mark;
  const selectedGone = lost ? undefined : goneReason(selectedTask);
  // unheard says that no call of the conversation reads as running.
  const unheard = conversationFailed === "failed";
  // The open row of the conversation, for the pane's Output tab. Its calls can be
  // told to run as the conversation tells it, once that has been read. This has to
  // match live in Conversation.tsx, or the tab and the row say different things of one
  // call. A session in untold needs no look here: its wait is pending, so its mark is
  // your_turn.
  const atWork = selectedGone === undefined && conversationState !== "gone" && !unheard && (conversation === null || conversation.status === "ok") && (selectedMark === "working" || selectedMark === "waiting");
  const output = useOutput(fetchFn, selected, shownConversation, atWork, held);
  const selectedName = selectedTask?.name ?? conversation?.task.name ?? "";
  // The person can be present only in a conversation the window shows, and
  // only once the list names its workspace: Overview, the form and the
  // chooser open none.
  const openSession = useMemo(
    () => (choosing || selectedTask === undefined ? null : { workspace: selectedTask.workspace_root, task: selectedTask.id }),
    [choosing, selectedTask],
  );
  const presenceFailed = usePresence(presence, fetchFn, openSession, onRefused);
  // A listed session can be removed, a gone one included, unless the
  // connection is lost. A removal goes home and reads the list at once.
  const removal =
    selectedTask === undefined || lost
      ? undefined
      : {
          taskId: selectedTask.id,
          railName: selectedTask.name,
          fetchFn,
          onRemoved: () => {
            goHome();
            started();
          },
          onReadList: started,
          onRefused,
        };

  const agents = useAgentsHere(choosing ? null : selected, selectedName, lost, fetchFn, onRefused);

  return (
    <AgentsHere value={agents}>
    <Frame
      root={root ?? null}
      menuOpen={menuShown}
      storage={frameStorage}
      main={region}
      // The pane beside the open conversation, which other views don't have.
      pane={
        choosing || selected === null
          ? undefined
          : { session: selected, tabs: [
                { name: AGENTS_TAB, label: "Agents", draw: (onGone) => <AgentsPane output={output} onGone={onGone} /> },
                { name: OUTPUT_TAB, label: "Output", draw: (onGone) => <OutputPane output={output} lost={lost} onGone={onGone} /> },
                { name: STEPS_TAB, label: "Steps", draw: (onGone) => <StepsTab steps={steps} lost={lost} onGone={onGone} /> },
              ],
            }
      }
      items={items}
      top={
        <>
          <h1 className="wordmark-heading">
            <button type="button" className="wordmark" aria-label={WORDMARK_NAME} onClick={goHome}>
              {WORDMARK}
            </button>
          </h1>
          {rootName !== null && typeof root === "string" && (
            <WorkspaceMenu
              name={rootName}
              root={root}
              workspaces={workspaces}
              notRead={notRead}
              none={none}
              onShown={showMenu}
              onChoose={choose}
              onNewWindow={workspace === undefined ? undefined : () => workspace.open(null)}
              onAll={openWorkspaces}
            />
          )}
          <span className="topbar-fill" />
        </>
      }
      band={(covered) => <SetupBand items={setup} covered={covered} onCheckAgain={checkAgain} />}
      place={`${screen.name} ${selected ?? ""}`}
      find={root === null ? undefined : <FindField text={find.text} onText={find.onText} byKey />}
      list={(picked) => (
        <TaskList
          list={list}
          selected={selected}
          failed={conversationFailed !== false && !workspaceUnread}
          lost={lost}
          onSelect={(id) => {
            // The open session's row, in a list laid over its conversation,
            // goes back to the conversation.
            if (!picked() || id !== selected) {
              select(id);
            }
          }}
          fetchFn={fetchFn}
          onRefused={onRefused}
          onChanged={started}
          rail={rail}
          waits={rail.waits}
          untold={untold}
          notificationsOff={notifyOff}
          mayLack={(fullList?.problems.length ?? 0) > 0}
          viewStore={viewStore}
          find={find}
        />
      )}
    >
      {startedNotice !== null && !formOpen && <StartNoticeView notice={{ kind: "started" }} />}
      {/* Over a conversation the conversation draws them. */}
      {shownWarnings !== undefined && !choosing && !formOpen && selected === null && (
        <StartWarningsView warnings={shownWarnings} onDismiss={() => setWarnings(shownWarnings.id, null)} />
      )}
      {/* Overview shows only while nothing is selected, so an entry
          always shows its session: there's no second click to send home. */}
      {screen.name === "workspaces" && (
        <Chooser workspaces={workspaces} notRead={notRead} current={root} from={workspace?.from} gone={gone} none={none} onChoose={choose} onMake={withheld ? undefined : openToMake} />
      )}
      {screen.name === "waiting" && (
        <WaitingScreen rail={rail} trees={trees} asks={asks} answering={answering} onSelect={show} fetchFn={fetchFn} tick={tick} onRefused={onRefused} onAnswered={started} />
      )}
      {screen.name === "overview" && (
        <Overview list={list} rail={rail} groups={groups} untold={untold} onSelect={show} onNew={offerForm} notificationsOff={notifyOff} fetchFn={fetchFn} tick={tick} onRefused={onRefused} find={{ text: sought, onText: setSought, input: overviewField }} />
      )}
      {!choosing && selected !== null && (
        <OpensRows
          key={selected}
          output={output}
          open={output.call}
          name={selectedName}
          mark={selectedMark}
          cantTell={lost || untold.has(selected)}
          gone={selectedGone}
          wait={selected === null ? undefined : rail.waits?.get(selected)}
          conversation={shownConversation}
          state={conversationState}
          earlier={{ state: earlierState, onLoad: () => void loadEarlier() }}
          steps={steps}
          onToolsShown={agents?.shown.setRanShown}
          scroller={region}
          removal={removal}
          presenceFailed={presenceFailed}
          unheard={unheard}
          over={
            shownWarnings === undefined || formOpen
              ? undefined
              : (covered) => <StartWarningsView warnings={shownWarnings} onDismiss={() => setWarnings(shownWarnings.id, null)} over covered={covered} />
          }
          card={
            carded ? (
              <>
                {/* First, so a question that comes or goes can't put Allow once under the pointer. */}
                {conversation?.card !== undefined && (
                  <CardPlace key={conversation.card.id}>
                    <PermissionCard
                      taskId={selected}
                      card={conversation.card}
                      fetchFn={fetchFn}
                      onRefused={onRefused}
                      onAnswered={started}
                    />
                  </CardPlace>
                )}
                <QuestionSlot question={question} items={conversation?.items} onAnswer={(id, reply) => replyTo(selected, id, reply)} />
                {noticed !== undefined && <HandOffNotice notice={noticed} />}
              </>
            ) : undefined
          }
          footer={
            <MessageBox
              taskId={selected}
              fetchFn={fetchFn}
              onRefused={onRefused}
              mark={selectedMark}
              held={selectedMark === "gone" ? undefined : selectedTask?.held}
              lost={lost}
              blocked={selectedMark === "gone" ? SESSION_GONE : selectedTask?.can_message === false ? (selectedTask.message_sentence ?? "") : null}
              gone={selectedMark === "gone"}
              onChanged={started}
              drafts={drafts}
              waits={conversation?.card !== undefined ? "permission" : asking ? "question" : undefined}
              waitsId={conversation?.card?.id ?? question?.id}
              items={conversation?.items}
            />
          }
        />
      )}
      {/*
        The form stays mounted while another view shows: its fields, a
        make's progress and the workspaces document the rail names its
        workspaces from all live in it. hidden takes it out of the tab
        order and away from assistive technology. While a setup item is
        failing it draws nothing (NewTask.tsx).
      */}
      <div className="form-view" hidden={!formOpen}>
        <NewTask
          fetchFn={fetchFn}
          onRefused={onRefused}
          onStarted={startedSession}
          lost={lost}
          onWorkspaces={gotWorkspaces}
          onNotRead={gotNoWorkspaces}
          hidden={!formOpen}
          workspace={root}
          none={none}
          problems={fullList?.problems}
          toMake={toMake}
          setupReads={setupReads}
          keepsForm={keepsForm}
          onSetupRead={gotSetup}
          bridge={bridge}
        />
      </div>
    </Frame>
    </AgentsHere>
  );
}
