import { useEffect, useRef, useState } from "react";
import { getLineage, type Fetch } from "./api";
import type { LineageLink, TaskEntry, TaskList, Workspaces } from "./types";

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

// age says how long ago created was, as the rail shows it: now under a
// minute, then whole minutes, hours and days. It's empty for a session with
// no creation time or one the page can't read, and a time ahead of now reads
// now.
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

// waitsOnPerson is the one place that decides whether a session goes in the
// band of what waits on the person, and so in its count, the one count of
// what waits on them.
//
// A session niwa refused a message to is never in it: its row reads the
// refusal's word, not Your turn or Waiting on you, so the band would show
// under its heading a session whose own mark says nothing is waiting.
//
// A session marked Waiting is stopped on something only the person can
// answer (a permission request, a question, a dialog), so it's in the band
// whatever dispatched it. One at its turn is in it only when it isn't drawn
// under the session that dispatched it: that session is the one waiting on
// it.
export function waitsOnPerson(task: TaskEntry, underParent: boolean): boolean {
  if (task.can_message === false) {
    return false;
  }
  if (task.mark === "waiting") {
    return true;
  }
  return task.mark === "your_turn" && !underParent;
}

// placedByLineage says whether task's place in the band turns on who
// dispatched it: a session at its turn that can take messages. A Waiting
// session is in the band and a refused one out of it whatever dispatched
// them.
function placedByLineage(task: TaskEntry): boolean {
  return waitsOnPerson(task, false) !== waitsOnPerson(task, true);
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
// reads Working. settled says the band can be drawn: false while a session
// at its turn sits in a workspace whose lineage hasn't answered yet, since
// whether it waits on the person turns on who dispatched it. The band and
// its count hold until then, so the first count drawn is the right one.
export interface Arranged {
  band: Placed[];
  settled: boolean;
  working: number;
  groups: Group[];
  flat: Placed[];
}

// newestFirst orders by creation time, newest first. A session with no
// readable creation time goes last, and ties keep the order they came in
// (the sort is stable).
export function newestFirst(a: TaskEntry, b: TaskEntry): number {
  const at = (t: TaskEntry) => {
    const ms = t.created === null ? NaN : Date.parse(t.created);
    return Number.isNaN(ms) ? -Infinity : ms;
  };
  const x = at(a);
  const y = at(b);
  return x === y ? 0 : y > x ? 1 : -1;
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
// The band holds the sessions waitsOnPerson picks, newest first, and is
// settled once no session it might hold waits on a lineage answer. lost says
// the last list read got no answer: every mark then reads Unknown, so the
// band is empty and nothing counts as working.
//
// order puts siblings, each group's top level and the flat run in order;
// newest first unless the caller gives another. The band stays newest first
// whatever order says.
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
      group.nodes.sort((a, b) => byRole(a.task, b.task));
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
    band: lost
      ? []
      : [...tasks]
          .sort(newestFirst)
          .filter((t) => waitsOnPerson(t, parentOf.has(t.id)))
          .map(inBand),
    settled: lost || !tasks.some((t) => placedByLineage(t) && rootLineage(lineage, t.workspace_root).state === "pending"),
    working: lost ? 0 : tasks.filter((t) => t.mark === "working" && t.can_message !== false).length,
    groups: [...groups.values()],
    flat: sorted.map(placed),
  };
}

