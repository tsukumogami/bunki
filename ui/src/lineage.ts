import { useEffect, useRef, useState } from "react";
import { getLineage, type Fetch } from "./api";
import type { Elsewhere, LineageLink, Need, Problem, TaskEntry, TaskList, Workspaces } from "./types";
import { raiserSource, stopRead, waitNames, type RaiserAnswers, type SessionWaits, type Stop, type WaitRead, type WaitsBySession } from "./waits";
import type { Waiting } from "./waitingCount";

// RootLineage is what the page knows of one workspace root's lineage:
// nothing yet, its links, or that the last read gave none it can trust.
export type RootLineage = { state: "pending" } | { state: "ok"; links: LineageLink[] } | { state: "unreadable" };

// LineageByRoot holds each asked root's state. A root it doesn't hold is
// pending.
export type LineageByRoot = ReadonlyMap<string, RootLineage>;

const PENDING: RootLineage = { state: "pending" };

// rootLineage is root's state in lineage, pending when it holds none.
export function rootLineage(lineage: LineageByRoot | undefined, root: string): RootLineage {
  return lineage?.get(root) ?? PENDING;
}

// lineageRoots are the listed tasks' workspace roots, each once, in list
// order. Every one is asked about, a root with a single task too: it can
// hold no link, but the page keeps each listed root's state, unreadable
// included.
export function lineageRoots(list: TaskList | null): string[] {
  return [...new Set((list?.tasks ?? []).map((t) => t.workspace_root))];
}

// useLineage reads each root's lineage once every time tick changes, and
// gives each root's state. A root it hasn't had an answer for is also asked
// as soon as it's listed, so the band, which holds what it can't place until
// a root's first answer, waits one read rather than a whole tick. Nothing is
// drawn later for it: the list never waits on lineage. It never has two
// requests for one root in flight: a root whose read hasn't answered is
// skipped until it does. Anything but an ok document (unreadable, a refusal,
// a failed request, no answer in time) makes the root unreadable until a
// later read is ok. A root that leaves roots loses its state, so it starts
// pending if it comes back.
export function useLineage(fetchFn: Fetch, roots: string[], tick: number): LineageByRoot {
  const [states, setStates] = useState<ReadonlyMap<string, RootLineage>>(new Map());
  const wanted = useRef<string[]>(roots);
  const inFlight = useRef(new Set<string>());
  // answered holds the roots a read has answered since they were listed.
  const answered = useRef(new Set<string>());
  const mounted = useRef(true);
  const key = JSON.stringify(roots);

  useEffect(() => {
    mounted.current = true;
    return () => {
      mounted.current = false;
    };
  }, []);

  // ask reads root's lineage unless a read of it is in flight. It's made
  // again on each draw, so it reads with the fetchFn of the latest one.
  const ask = (root: string) => {
    if (inFlight.current.has(root)) {
      return;
    }
    inFlight.current.add(root);
    void getLineage(fetchFn, root).then((r) => {
      inFlight.current.delete(root);
      if (!mounted.current || !wanted.current.includes(root)) {
        return;
      }
      const state: RootLineage =
        r.ok && r.value.status === "ok" && r.value.workspace_root === root
          ? { state: "ok", links: links(r.value.links) }
          : { state: "unreadable" };
      answered.current.add(root);
      setStates((prev) => new Map(prev).set(root, state));
    });
  };

  useEffect(() => {
    const now = JSON.parse(key) as string[];
    wanted.current = now;
    for (const root of [...answered.current]) {
      if (!now.includes(root)) {
        answered.current.delete(root);
      }
    }
    setStates((prev) => {
      const kept = new Map([...prev].filter(([root]) => now.includes(root)));
      return kept.size === prev.size ? prev : kept;
    });
    for (const root of now) {
      if (!answered.current.has(root)) {
        ask(root);
      }
    }
  }, [key]);

  useEffect(() => {
    if (tick === 0) {
      return;
    }
    for (const root of wanted.current) {
      ask(root);
    }
  }, [tick, fetchFn]);

  return states;
}

// links keeps the entries of v that are links, so a document with anything
// else in its list can't break a draw.
function links(v: unknown): LineageLink[] {
  if (!Array.isArray(v)) {
    return [];
  }
  return v
    .filter((l): l is LineageLink => typeof l === "object" && l !== null && typeof l.id === "string" && typeof l.parent === "string")
    .map((l) => ({ id: l.id, parent: l.parent }));
}

// WorkspaceNames maps a workspace root to the name niwa lists it under.
export type WorkspaceNames = ReadonlyMap<string, string>;

// workspaceNames reads the names out of the workspaces document the
// new-session form already reads, so the rail asks the core for nothing more.
export function workspaceNames(doc: Workspaces | null): WorkspaceNames {
  return new Map((doc?.workspaces ?? []).map((w) => [w.root, w.name]));
}

// workspaceName is the name root is shown under: niwa's, or the last element
// of its path when the document holds none for it (not read yet, or a
// session whose workspace niwa no longer lists).
export function workspaceName(names: WorkspaceNames | undefined, root: string): string {
  const named = names?.get(root);
  if (named !== undefined && named !== "") {
    return named;
  }
  const last = root.split("/").filter((part) => part !== "").pop();
  return last ?? root;
}

// age says how long ago created was, as the conversation's header shows when a
// wait was recorded: now under a minute, then whole minutes, hours and days. It's
// empty for no time or one the page can't read, and a time ahead of now reads
// now. waitedWords (waits.ts) says every other such time, "4 min": a new step in
// how these round belongs in both.
export function age(created: string | null, now: number): string {
  const at = created === null ? NaN : Date.parse(created);
  if (Number.isNaN(at)) {
    return "";
  }
  const minutes = Math.floor((now - at) / 60_000);
  if (minutes < 1) {
    return "now";
  }
  if (minutes < 60) {
    return `${minutes}m`;
  }
  const hours = Math.floor(minutes / 60);
  return hours < 24 ? `${hours}h` : `${Math.floor(hours / 24)}d`;
}

// isHarnessWait says a session is a harness wait, an item of the band: it
// shows the Waiting on you mark, stopped on something only the person can
// answer (a permission request, a question, a dialog). A session niwa
// refused a message to never is: its row reads the refusal's word, not
// Waiting on you.
function isHarnessWait(task: TaskEntry): boolean {
  return task.mark === "waiting" && task.can_message !== false;
}

// TreeNode is one session in a workspace's tree. level is its true depth,
// from 1, however deep the page nests its lists.
export interface TreeNode {
  task: TaskEntry;
  level: number;
  children: TreeNode[];
}

// Group is one workspace's sessions as a tree. unreadable says the last read
// of its lineage gave nothing the page can trust; its nodes are then all at
// the top level.
export interface Group {
  root: string;
  name: string;
  unreadable: boolean;
  nodes: TreeNode[];
}

// Starter is who started a session: the person, or the listed session that
// dispatched it.
export type Starter = { kind: "person" } | { kind: "session"; name: string };

// Placed is a session with its workspace's name, for the band and the flat
// run, which mix workspaces. A band entry also says who started it, when its
// root's lineage is ok; while the lineage is pending or unreadable nobody
// can tell, and it says nothing.
export interface Placed {
  task: TaskEntry;
  workspace: string;
  starter?: Starter;
}

// Order compares two sibling sessions, or two top-level sessions of one
// workspace, for the tree and the flat run: negative puts a first.
export type Order = (a: TaskEntry, b: TaskEntry) => number;

// Arranged is the rail's content. working counts the sessions whose mark
// reads Working, and is null while the connection is lost, when nobody can
// tell. settled says every listed workspace root's lineage has answered
// once, so each session sits in the tree it belongs to: the band holds until
// then (needsBand reads it), so the first count drawn is the right one.
// placed holds each listed session as the band shows it, with who started it.
// lost says the last list read got no answer.
export interface Arranged {
  settled: boolean;
  working: number | null;
  groups: Group[];
  flat: Placed[];
  placed: ReadonlyMap<string, Placed>;
  lost: boolean;
}

// newestFirst orders by creation time, newest first. A session with no
// readable creation time goes last, and ties go by id, so the order is
// total and never rests on the order a read listed them in.
export function newestFirst(a: TaskEntry, b: TaskEntry): number {
  const at = (t: TaskEntry) => {
    const ms = t.created === null ? NaN : Date.parse(t.created);
    return Number.isNaN(ms) ? -Infinity : ms;
  };
  const x = at(a);
  const y = at(b);
  return x === y ? byText(a.id, b.id) : y > x ? 1 : -1;
}

// byText compares two strings by code unit, the same on every host, unlike
// localeCompare.
function byText(a: string, b: string): number {
  return a === b ? 0 : a < b ? -1 : 1;
}

// goneLast puts every session marked gone after every other, and orders each
// of the two groups by order. It changes only sibling order, so a gone
// session that dispatched others keeps them under it.
export function goneLast(order: Order): Order {
  return (a, b) => {
    const ga = a.mark === "gone";
    const gb = b.mark === "gone";
    return ga === gb ? order(a, b) : ga ? 1 : -1;
  };
}

// roleGroup is where a top-level session's role puts it: directors, then
// managers, then workers, where a session with role none, no role or one the
// page doesn't know also sits. The role comes only from dispatch_role, never
// from a session's name or its children.
function roleGroup(task: TaskEntry): number {
  switch (task.dispatch_role) {
    case "director":
      return 0;
    case "manager":
      return 1;
    default:
      return 2;
  }
}

// runGroup puts the running sessions first, then those Not running, then the
// gone ones, which sort last as goneLast has them.
function runGroup(task: TaskEntry): number {
  return task.mark === "gone" ? 2 : task.mark === "not_running" ? 1 : 0;
}

// byRole orders a workspace's top level by the role niwa reports: every
// running session first, directors, then managers, then workers; then every
// session that is Not running in the same role order; then gone sessions.
// Sessions in one group keep the order they came in, so the sort, which is
// stable, leaves each group in the caller's order.
export function byRole(a: TaskEntry, b: TaskEntry): number {
  return runGroup(a) - runGroup(b) || roleGroup(a) - roleGroup(b);
}

// parents gives each task the listed task it's drawn under. A link counts
// only when its root's lineage is ok and it joins two different listed tasks
// of that one root; the first link for a task wins. Tasks whose links form a
// loop would hang from each other and never reach the top level, so every
// task on a loop loses its link. Each walk up stops at a task already
// walked, so the whole pass visits each task once.
function parents(tasks: TaskEntry[], lineage: LineageByRoot | undefined): Map<string, string> {
  const listed = new Map(tasks.map((t) => [t.id, t]));
  const parentOf = new Map<string, string>();
  for (const t of tasks) {
    const state = rootLineage(lineage, t.workspace_root);
    if (state.state !== "ok") {
      continue;
    }
    const link = state.links.find((l) => l.id === t.id);
    const parent = link === undefined ? undefined : listed.get(link.parent);
    if (parent !== undefined && parent.id !== t.id && parent.workspace_root === t.workspace_root) {
      parentOf.set(t.id, parent.id);
    }
  }
  const walked = new Set<string>();
  for (const t of tasks) {
    const path: string[] = [];
    const onPath = new Set<string>();
    let at: string | undefined = t.id;
    while (at !== undefined && !walked.has(at) && !onPath.has(at)) {
      path.push(at);
      onPath.add(at);
      at = parentOf.get(at);
    }
    if (at !== undefined && onPath.has(at)) {
      for (const id of path.slice(path.indexOf(at))) {
        parentOf.delete(id);
      }
    }
    for (const id of path) {
      walked.add(id);
    }
  }
  return parentOf;
}

// arrange puts the listed sessions where the rail draws them, from the list,
// each root's lineage and the workspaces' names. It's the one function the
// rail and anything counting what it shows read from.
//
// The tree has one group per workspace, in the order the list first names
// each, and in it every session sits under the session that dispatched it,
// to any depth; siblings and top-level sessions are in order. A group
// whose lineage is pending, unreadable or holds no usable link has every
// session at the top level. Every listed session is in exactly one group
// once, and once in the flat run, which is all of them in order.
//
// It's settled once every listed root's lineage has answered once. lost says
// the last list read got no answer: every mark then reads Can't tell, so
// there's no count of working sessions and needsBand's state is lost.
//
// order puts siblings, each group's top level and the flat run in order;
// newest first unless the caller gives another. The band's trees stay
// newest first whatever order says.
//
// When niwa reports a dispatch_role for any listed session, each group's top
// level is grouped by role (byRole), in order within each role group: a
// director and its tree, then a manager drawn under no director, then the
// workers and sessions with no role, then every top-level session that is Not
// running in the same role order. Siblings and the flat run aren't grouped.
// With a niwa that reports no role the tree is as it was before roles.
export function arrange(
  tasks: TaskEntry[],
  lineage: LineageByRoot | undefined,
  names: WorkspaceNames | undefined,
  lost = false,
  order: Order = newestFirst,
): Arranged {
  const parentOf = parents(tasks, lineage);
  const sorted = [...tasks].sort(order);
  const listed = new Map(tasks.map((t) => [t.id, t]));
  const placed = (task: TaskEntry): Placed => ({ task, workspace: workspaceName(names, task.workspace_root) });
  // starter is who started task, when its root's lineage can say.
  const starter = (task: TaskEntry): Starter | undefined => {
    if (rootLineage(lineage, task.workspace_root).state !== "ok") {
      return undefined;
    }
    const parent = listed.get(parentOf.get(task.id) ?? "");
    return parent === undefined ? { kind: "person" } : { kind: "session", name: parent.name };
  };
  const inBand = (task: TaskEntry): Placed => {
    const who = starter(task);
    return who === undefined ? placed(task) : { ...placed(task), starter: who };
  };

  const nodes = new Map<string, TreeNode>(sorted.map((t) => [t.id, { task: t, level: 1, children: [] }]));
  const groups = new Map<string, Group>();
  for (const t of tasks) {
    if (!groups.has(t.workspace_root)) {
      groups.set(t.workspace_root, {
        root: t.workspace_root,
        name: workspaceName(names, t.workspace_root),
        unreadable: rootLineage(lineage, t.workspace_root).state === "unreadable",
        nodes: [],
      });
    }
  }
  // sorted is in order, so each list of children and each group's top level
  // fill in that order.
  for (const t of sorted) {
    const node = nodes.get(t.id) as TreeNode;
    const parent = parentOf.get(t.id);
    const under = parent === undefined ? undefined : nodes.get(parent);
    if (under !== undefined) {
      under.children.push(node);
    } else {
      groups.get(t.workspace_root)?.nodes.push(node);
    }
  }
  if (tasks.some((t) => t.dispatch_role !== undefined)) {
    for (const group of groups.values()) {
      group.nodes.sort((a, b) => byRole(a.task, b.task) || order(a.task, b.task));
    }
  }
  // Levels are set from the top down with a list of nodes still to visit
  // rather than by recursion, so a long chain costs no call depth.
  const pending = [...groups.values()].flatMap((g) => g.nodes);
  for (let node = pending.pop(); node !== undefined; node = pending.pop()) {
    for (const child of node.children) {
      child.level = node.level + 1;
      pending.push(child);
    }
  }

  return {
    settled: lost || !tasks.some((t) => rootLineage(lineage, t.workspace_root).state === "pending"),
    working: lost ? null : tasks.filter((t) => t.mark === "working" && t.can_message !== false).length,
    groups: [...groups.values()],
    flat: sorted.map(placed),
    placed: new Map(tasks.map((t) => [t.id, inBand(t)])),
    lost,
  };
}

// TreeRead is what the page holds of one top session's needs: the open
// needs, whether koto left some unread and whether it read only the
// session's own tree, leaving out the needs raised after the session was
// continued (familyUnread); a koto too old to read the tree at all; or a
// read that failed (refused, unreadable or a failed request). An ok read
// with held set is the last good answer, kept because the latest read
// failed (or said update koto): the tree keeps the place that answer gave
// it, and the failure is only a note. One held slow is old, and the read
// after it isn't done. reading is a first read that isn't done. elsewhere and
// settled are the document's, only for the words of a wait: nothing counts them.
export type TreeRead =
  | { state: "ok"; needs: Need[]; elsewhere?: Elsewhere[]; settled?: string[]; unread: boolean; familyUnread: boolean; held?: "failed" | "update_koto" | "slow" }
  | { state: "reading" }
  | { state: "update_koto" }
  | { state: "failed" };

// NeedsByTop holds each top session's latest needs read, by its id. A top
// session it doesn't hold hasn't had an answer yet.
export type NeedsByTop = ReadonlyMap<string, TreeRead>;

// BandItem is one thing the band counts: a harness wait (a session showing
// Waiting on you), or a need. A need carries the question wait it was merged
// with, when the session that raised it is stopped on a dialog tagged with
// it, so the two count once, and the listed session that raised it, when
// koto's raiser is one; selecting the item selects that session, or the
// tree's top session when there is none. stop is the need's stop mark as
// drawn, from its raiser's read now; group is where it's placed, which a
// read that can't tell leaves where the last good read put it. The two
// differ only while a read can't tell: stop is then none. read is the
// answer stop was told from, when one was: when it arrived and which read it
// was (the raiser's harness read in the tree, or its read by name), so
// notifyBatch carries the band's own read and never works the source out
// again.
export type BandItem = { kind: "wait"; entry: Placed } | { kind: "need"; need: Need; stop: Stop; group: Stop; wait?: Placed; raiser?: Placed; read?: BandRead; gone?: true };

// gone, on a need, says that it's no longer in the list and is drawn only for what
// came of the person's answer to it (useShownTrees). The band itself has none.

// BandRead is the answer a need's stop was told from: when it arrived (the
// page's clock, in milliseconds), its source, and whether a wait in effect
// named the need in it.
export interface BandRead {
  at: number;
  source: "harness" | "raiser";
  named: boolean;
}

// itemTarget is the session selecting an item selects: a wait's own session,
// or a need's listed raiser, or else the tree's top session.
export function itemTarget(tree: BandTree, item: BandItem): Placed {
  return item.kind === "wait" ? item.entry : (item.raiser ?? tree.top);
}

// BandTree is one tree in the band: its top session and its items, harness
// waits first, then needs by group (holding, not_holding, none),
// each group oldest first. failed says the tree's needs can't be
// read this cycle; updateKoto says why, koto too old to read them, and is
// never set without failed. unread says koto read some of them but not all.
// familyUnread says koto read the session's own tree but not the needs
// raised after it was continued; it's a note, not a failure, so it neither
// draws a tree nor ends the count.
export interface BandTree {
  top: Placed;
  items: BandItem[];
  failed: boolean;
  updateKoto: boolean;
  unread: boolean;
  familyUnread: boolean;
}

// concerns says whether a problem of the list is the window's: any but one
// whose subject is another workspace's folder. root is the window's workspace;
// a window with none keeps them all. The rail names the ones it's true of.
export function concerns(problem: Problem, root: string | null | undefined): boolean {
  return typeof root !== "string" || problem.subject === root || !problem.subject.startsWith("/");
}

// shortFor says whether the list's problems can leave a session of the window
// out: whether any concerns it.
export function shortFor(problems: readonly Problem[], root: string | null | undefined): boolean {
  return problems.some((p) => concerns(p, root));
}

// BandState is how far the band's reads have got: lost while the connection
// is, when what waits can't be told; reading until each root's
// lineage has answered once and every top session has had a needs answer or
// is known to be slow; then the first that holds of some_unreadable, while any
// tree is failed or unread, some_reading, while any tree's first read isn't
// done, and some_old, while any tree's answer is held slow; else read.
export type BandState = "lost" | "reading" | "some_unreadable" | "some_reading" | "some_old" | "read";

// ReadTrouble is what the page can't rely on in a top session's needs: the
// read failed, or needs a newer koto, whether or not an answer before it is
// still shown; the first answer hasn't come; the answer is old, and the next
// hasn't come; some of them, or those raised after the session was continued,
// couldn't be read.
export type ReadTrouble = "failed" | "update_koto" | "reading" | "slow" | "unread" | "family_unread";

// troublesOf is the trouble with a top session's read: the first that holds in
// ReadTrouble's order, and family_unread beside any other, since it's about
// other needs. None for one that was read whole.
function troublesOf(read: TreeRead | undefined): ReadTrouble[] {
  if (read === undefined) {
    return ["reading"];
  }
  if (read.state !== "ok") {
    return [read.state];
  }
  const troubles: ReadTrouble[] = read.held !== undefined ? [read.held] : read.unread ? ["unread"] : [];
  return read.familyUnread ? [...troubles, "family_unread"] : troubles;
}

// NeedsBand is what waits on the person: the trees with items, newest
// first; the one count, the number of
// items; and the read state. listShort says the session list came with a
// problem that matters to the window (shortFor), so a session that waits may be missing from it, whatever the state
// of the trees it does hold. counted says the count shows: there's an item.
// empty says the whole list and every tree were read and there's none, so the
// Waiting screen says nothing waits. With neither, no item was found
// but something isn't read, and a sentence says that rather than a count of 0.
// inWorkspace says the window shows one workspace, so that nothing waits is
// said of that workspace only, and choosing that the window has yet to choose
// one; App sets both. troubles are the top sessions whose needs weren't read
// whole, with an item or without, each with why: a tree without an item is in
// no other list here, and the count can't say nobody waits while there's one. named is
// what a partial answer names as settled or as waiting on somebody else, where it does.
export interface NeedsBand {
  inWorkspace?: boolean;
  choosing?: boolean;
  trees: BandTree[];
  troubles: { top: Placed; trouble: ReadTrouble; named?: string[] }[];
  count: number;
  state: BandState;
  listShort: boolean;
  counted: boolean;
  empty: boolean;
}

// whileChoosing is band in a window that has yet to choose a workspace: it
// holds and counts nothing, whatever the list has.
export function whileChoosing(band: NeedsBand): NeedsBand {
  return { ...band, trees: [], troubles: [], count: 0, counted: false, empty: false, choosing: true };
}

// bandOf finishes a NeedsBand from its trees and reads,
// working out the count and what it shows.
function bandOf(trees: BandTree[], troubles: NeedsBand["troubles"], state: BandState, listShort: boolean): NeedsBand {
  const count = trees.reduce((n, t) => n + t.items.length, 0);
  return { trees, troubles, count, state, listShort, counted: state !== "reading" && count > 0, empty: state === "read" && !listShort && count === 0 };
}

// withoutAnswered is band without the needs settled holds, which a press answered
// or found closed: koto's list may hold one for a few seconds more (offList). A wait that
// was merged with one stands on its own again.
export function withoutAnswered(band: NeedsBand, settled: ReadonlySet<string>): NeedsBand {
  const isSettled = (i: BandItem) => i.kind === "need" && settled.has(i.need.identity);
  if (!band.trees.some((t) => t.items.some(isSettled))) {
    return band;
  }
  const trees = band.trees.flatMap((tree) => {
    const items = tree.items.flatMap((i): BandItem[] => (i.kind === "wait" || !isSettled(i) ? [i] : i.wait === undefined ? [] : [{ kind: "wait", entry: i.wait }]));
    return items.length === 0 ? [] : [{ ...tree, items }];
  });
  return { ...band, ...bandOf(trees, band.troubles, band.state, band.listShort) };
}

// Tree is a top session and every session drawn below it, top first, in
// the order the rail draws them.
export interface Tree {
  top: TaskEntry;
  members: TaskEntry[];
}

// treesOf finds the trees in the arranged rail. A tree is a listed session
// with no listed session above it, and everything below it. A gone session is
// never a tree: the sessions drawn under a gone top session top trees of
// their own. Both walks use a list of nodes still to visit rather than
// recursion, so a long chain costs no call depth.
function treesOf(arranged: Arranged): Tree[] {
  const trees: Tree[] = [];
  const tops = arranged.groups.flatMap((g) => g.nodes).reverse();
  for (let node = tops.pop(); node !== undefined; node = tops.pop()) {
    if (node.task.mark === "gone") {
      tops.push(...[...node.children].reverse());
      continue;
    }
    const members: TaskEntry[] = [];
    const below = [node];
    for (let n = below.pop(); n !== undefined; n = below.pop()) {
      members.push(n.task);
      below.push(...[...n.children].reverse());
    }
    trees.push({ top: node.task, members });
  }
  return trees;
}

// needsTops are the top sessions whose needs the page reads, by id, once
// the rail is settled: none before, so reads don't fan out per session
// before lineage places them, and none while the connection is lost. App
// keeps handing the poller the last settled rail's tops in those times.
export function needsTops(arranged: Arranged): string[] {
  if (arranged.lost || !arranged.settled) {
    return [];
  }
  return treesOf(arranged).map((t) => t.top.id);
}

// offList are the asks of settled that have left koto's list, so that one it lists later is
// open again. It's none while a tree has no answer yet, since any may hold the ask. After a
// failed or partial read the poller keeps the asks it had, so they count as listed. A tree
// whose reads have only failed holds nothing up: it may go on so, and a question that shows a
// moment too long does less harm than one that never shows.
export function offList(arranged: Arranged, needs: NeedsByTop, settled: ReadonlySet<string>): string[] {
  const reads = needsTops(arranged).map((id) => needs.get(id));
  if (settled.size === 0 || arranged.lost || !arranged.settled || reads.some((r) => r === undefined || r.state === "reading")) {
    return [];
  }
  const listed = new Set(reads.flatMap((r) => (r?.state === "ok" ? r.needs.map((n) => n.identity) : [])));
  return [...settled].filter((identity) => !listed.has(identity));
}

// OwnedTree is a tree with the needs drawn under it: the open needs of its
// top session's ok read that needOwners gives it, in koto's order, and its
// members' ids.
export interface OwnedTree extends Tree {
  ids: ReadonlySet<string>;
  read: TreeRead | undefined;
  needs: Need[];
}

// ownedNeeds finds the trees, newest first, each with the needs it owns. It
// is the one owner rule: needsBand draws each need under its tree, and
// waitTargets reads each need's raiser under that same tree, so a need's
// mark never comes from a read made for another tree.
export function ownedNeeds(arranged: Arranged, needs: NeedsByTop): OwnedTree[] {
  const trees = treesOf(arranged).sort((a, b) => newestFirst(a.top, b.top));
  const owners = needOwners(trees, needs);
  return trees.map((tree, at) => {
    const read = needs.get(tree.top.id);
    const open: Need[] = [];
    for (const need of read?.state === "ok" ? read.needs : []) {
      if (owners.get(need.identity) === at) {
        owners.delete(need.identity);
        open.push(need);
      }
    }
    return { ...tree, ids: new Set(tree.members.map((m) => m.id)), read, needs: open };
  });
}

// Placement is each need's group from the last band drawn, keyed by
// placementKey, so a read that can't tell leaves the need where it was.
export type Placement = ReadonlyMap<string, Stop>;

// placementKey names a need under its tree. A need is drawn under one tree
// only, but the key holds the top too, so a need that moves to another tree
// starts afresh there.
export function placementKey(top: string, identity: string): string {
  return `${top}\u0000${identity}`;
}

// placementOf reads a band's placement back, for the next draw's prior.
export function placementOf(band: NeedsBand): Placement {
  const out = new Map<string, Stop>();
  for (const tree of band.trees) {
    for (const item of tree.items) {
      if (item.kind === "need") {
        out.set(placementKey(tree.top.task.id, item.need.identity), item.group);
      }
    }
  }
  return out;
}

// BandInputs are what needsBand reads beyond the rail and the needs: each
// stopped session's harness read and each raiser read by name (for the stop marks), the placement the
// last band left, the time a raiser answer's age is counted at, and whether
// the session list may lack a session of the window's (listShort). Each is optional: with
// none, every need reads none, unmarked, and
// the list is whole.
export interface BandInputs {
  reads?: WaitsBySession | undefined;
  raisers?: RaiserAnswers | undefined;
  prior?: Placement | undefined;
  now?: number | undefined;
  listShort?: boolean | undefined;
}

// GROUP_RANK orders a tree's needs by group: holding, then not_holding,
// then none, which has no mark.
const GROUP_RANK: Record<Stop, number> = { holding: 0, not_holding: 1, none: 2 };

// needsBand works out what waits on the person from the arranged rail, each
// session's mark and dialog_needs, each top session's needs read, and the
// wait reads. It's the one place that decides what the count and the
// Waiting screen show.
//
// Each tree's items are its harness waits, in the rail's order, then its
// needs: holding, then not_holding, then unmarked, each group oldest
// first, ties in koto's order and then by identity, so the sort is total
// and the same answers draw the same order. A question wait whose
// dialog_needs names an open need of the same tree raised by that same
// session is merged into the need and counts once, carrying the need's
// mark; a tag naming another session's need, another tree's need or no open
// need leaves the wait its own item, so a session can't make its dialog
// read as another's need. A koto identity in two trees' answers counts once,
// under the one of them that holds the session that raised it, or, when
// none does, under the first of them, newest first.
//
// A need's mark comes from its raiser's read under its own tree
// (raiserSource, stopRead). Its group is that mark when the read can tell;
// when it can't (failed, not ok, stale, or not answered yet) the need keeps
// the group prior gave it, or goes unmarked when it has none, and draws no
// mark. Marks never add or take away an item, so the count is the one the
// harness marks and the needs reads give.
//
// A tree is in the band when it has an item, and only then: a read that
// failed, said update koto or left needs unread never puts a tree in the
// band or takes one out (bunki#178). It puts a plus after the count
// and is a note under a tree that is in the band; a failed tree keeps
// its harness waits, and a held read its last good needs. A top session needs holds no answer for keeps the
// band reading.
//
// While the connection is lost the band holds nothing and its state is lost,
// never read: what waits can't be told. The views then keep the asks the
// person had open, as they do while it's reading (useShownTrees).
export function needsBand(arranged: Arranged, needs: NeedsByTop, inputs: BandInputs = {}): NeedsBand {
  const listShort = inputs.listShort === true;
  if (arranged.lost) {
    return bandOf([], [], "lost", listShort);
  }
  const place = (task: TaskEntry): Placed => arranged.placed.get(task.id) ?? { task, workspace: "" };
  const tasks = new Map([...arranged.placed.values()].map((p) => [p.task.id, p.task]));
  const reads = inputs.reads ?? new Map<string, WaitRead>();
  const now = inputs.now ?? Date.now();
  const shown: BandTree[] = [];
  const troubles: NeedsBand["troubles"] = [];
  let reading = !arranged.settled;
  let troubled = false;
  let first = false;
  let old = false;
  for (const tree of ownedNeeds(arranged, needs)) {
    const read = tree.read;
    if (read === undefined) {
      reading = true;
    }
    const named = read?.state === "ok" ? [...(read.settled ?? []), ...(read.elsewhere ?? []).map((q) => q.identity)] : [];
    troubles.push(...troublesOf(read).map((trouble) => ({ top: place(tree.top), trouble, ...(trouble === "unread" && named.length > 0 ? { named } : {}) })));
    const open = tree.needs;
    const mergedWith = new Map<string, TaskEntry>();
    const waits: BandItem[] = [];
    for (const task of tree.members.filter(isHarnessWait)) {
      const tags = task.wait?.kind === "question" ? (task.dialog_needs ?? []) : [];
      const need = open.find((n) => tags.includes(n.identity) && n.raised_by.task_id === task.id && !mergedWith.has(n.identity));
      if (need === undefined) {
        waits.push({ kind: "wait", entry: place(task) });
      } else {
        mergedWith.set(need.identity, task);
      }
    }
    const asked: BandItem[] = open
      .map((need, i) => {
        const raiserTask = need.raised_by.task_id === undefined ? undefined : tasks.get(need.raised_by.task_id);
        const source = raiserSource(need, tree.top.id, tree.ids, tasks, reads);
        const answer = source.kind === "harness" ? reads.get(source.id) : source.kind === "raiser" ? inputs.raisers?.get(source.key) : undefined;
        const told = stopRead(need, raiserTask, answer, now, false);
        const group = told.told ? told.stop : (inputs.prior?.get(placementKey(tree.top.id, need.identity)) ?? "none");
        const read: BandRead | undefined =
          told.told && answer?.state === "read" && answer.at !== undefined && (source.kind === "harness" || source.kind === "raiser")
            ? { at: answer.at, source: source.kind, named: waitNames(answer.doc, need.identity) }
            : undefined;
        return { need, i, stop: told.stop, group, read };
      })
      .sort(
        (a, b) =>
          GROUP_RANK[a.group] - GROUP_RANK[b.group] ||
          b.need.age_seconds - a.need.age_seconds ||
          a.i - b.i ||
          byText(a.need.identity, b.need.identity),
      )
      .map(({ need, stop, group, read }) => {
        const wait = mergedWith.get(need.identity);
        const raiser = need.raised_by.task_id === undefined ? undefined : arranged.placed.get(need.raised_by.task_id);
        const item: BandItem = { kind: "need", need, stop, group };
        if (read !== undefined) {
          item.read = read;
        }
        if (wait !== undefined) {
          item.wait = place(wait);
        }
        if (raiser !== undefined) {
          item.raiser = raiser;
        }
        return item;
      });
    const items = [...waits, ...asked];
    const trouble = read?.state === "ok" ? read.held : read?.state;
    first ||= trouble === "reading";
    old ||= trouble === "slow";
    const failure = trouble === "reading" || trouble === "slow" ? undefined : trouble;
    const failed = failure !== undefined;
    const unread = read?.state === "ok" && read.unread;
    const familyUnread = read?.state === "ok" && read.familyUnread;
    if (failed || unread) {
      troubled = true;
    }
    // Only items place a tree: a read that failed or was partial is a note
    // under a tree that has items, never a reason to show one.
    if (items.length > 0) {
      shown.push({ top: place(tree.top), items, failed, updateKoto: failure === "update_koto", unread, familyUnread });
    }
  }
  const state: BandState = reading ? "reading" : troubled ? "some_unreadable" : first ? "some_reading" : old ? "some_old" : "read";
  return bandOf(shown, troubles, state, listShort);
}

// needOwners picks, for each koto identity in the trees' answers, the one
// tree it's drawn under, by its index in trees (newest first): the first
// tree whose members include the listed session that raised it, else the
// first tree whose answer holds it.
function needOwners(trees: Tree[], needs: NeedsByTop): Map<string, number> {
  const owners = new Map<string, number>();
  const answered = trees.map((tree) => {
    const read = needs.get(tree.top.id);
    return read?.state === "ok" ? read.needs : [];
  });
  answered.forEach((open, at) => {
    const members = new Set(trees[at]?.members.map((m) => m.id));
    for (const need of open) {
      const raiser = need.raised_by.task_id;
      if (!owners.has(need.identity) && raiser !== undefined && members.has(raiser)) {
        owners.set(need.identity, at);
      }
    }
  });
  answered.forEach((open, at) => {
    for (const need of open) {
      if (!owners.has(need.identity)) {
        owners.set(need.identity, at);
      }
    }
  });
  return owners;
}

// Rail is what the rail, the Waiting screen and Overview draw from: the arranged rail,
// what each listed session's wait draws (rowWaits), what waits on the person,
// and the count of the sessions that do, worked out once per draw.
export interface Rail {
  arranged: Arranged;
  waits?: SessionWaits | undefined;
  band: NeedsBand;
  waiting: Waiting;
}

// railOrder is the rail's order: newest first, a gone session after its
// live siblings, since it can't be resumed.
export const railOrder: Order = goneLast(newestFirst);

