import { useEffect, useRef, useState } from "react";
import { getLineage, type Fetch } from "./api";
import type { LineageLink, TaskEntry, TaskList } from "./types";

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

// lineageRoots are the workspace roots worth asking about: those with two or
// more listed tasks, in list order. A root with one task can hold no link
// between listed tasks, so it's never asked.
export function lineageRoots(list: TaskList | null): string[] {
  const counts = new Map<string, number>();
  for (const t of list?.tasks ?? []) {
    counts.set(t.workspace_root, (counts.get(t.workspace_root) ?? 0) + 1);
  }
  return [...counts].filter(([, n]) => n >= 2).map(([root]) => root);
}

// useLineage reads each root's lineage once every time tick changes, and
// gives each root's state. It asks nothing while tick is 0, so the page's
// first draw waits on no lineage, and it never has two requests for one root
// in flight: a root whose read hasn't answered is skipped until it does.
// Anything but an ok document (unreadable, a refusal, a failed request, no
// answer in time) makes the root unreadable until a later read is ok. A root
// that leaves roots loses its state, so it starts pending if it comes back.
export function useLineage(fetchFn: Fetch, roots: string[], tick: number): LineageByRoot {
  const [states, setStates] = useState<ReadonlyMap<string, RootLineage>>(new Map());
  const wanted = useRef<string[]>(roots);
  const inFlight = useRef(new Set<string>());
  const mounted = useRef(true);
  const key = JSON.stringify(roots);

  useEffect(() => {
    mounted.current = true;
    return () => {
      mounted.current = false;
    };
  }, []);

  useEffect(() => {
    const now = JSON.parse(key) as string[];
    wanted.current = now;
    setStates((prev) => {
      const kept = new Map([...prev].filter(([root]) => now.includes(root)));
      return kept.size === prev.size ? prev : kept;
    });
  }, [key]);

  useEffect(() => {
    if (tick === 0) {
      return;
    }
    for (const root of wanted.current) {
      if (inFlight.current.has(root)) {
        continue;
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
        setStates((prev) => new Map(prev).set(root, state));
      });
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

// Row is one top-level row of the task list and the tasks drawn under it.
export interface Row {
  task: TaskEntry;
  children: TaskEntry[];
}

// nest puts each task under the task that dispatched it, one level deep and
// in list order. A task goes under its parent only when its root's lineage
// is ok, the link's parent is a listed task of the same root, and that
// parent has no such link of its own; every other task is a top-level row.
// So a task dispatched by a nested task stays at the top level, a pair
// naming each other both do, and every listed task is drawn exactly once.
export function nest(tasks: TaskEntry[], lineage: LineageByRoot | undefined): Row[] {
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
  const rows = new Map<string, Row>();
  for (const t of tasks) {
    const parent = parentOf.get(t.id);
    if (parent === undefined || parentOf.has(parent)) {
      rows.set(t.id, { task: t, children: [] });
    }
  }
  for (const t of tasks) {
    const parent = parentOf.get(t.id);
    if (parent !== undefined && !rows.has(t.id)) {
      rows.get(parent)?.children.push(t);
    }
  }
  return [...rows.values()];
}
