import { useRef } from "react";
import type { Rail } from "./lineage";
import { markWord } from "./Mark";

// Overview's six groups: which session is in which. A session's group follows
// from the word its entry reads, so an entry can't stand under a heading its
// own word contradicts.

export type GroupName = "waiting" | "look" | "replied" | "progress" | "stopped" | "unknown";

// GROUP_ORDER is the order the groups are drawn in: what waits on the person,
// then what goes on, what's done and what's stuck, and what's over last.
export const GROUP_ORDER: readonly GroupName[] = ["waiting", "progress", "replied", "look", "stopped", "unknown"];

export const groupHeadings: Record<GroupName, string> = {
  waiting: "Waiting on you",
  look: "Needs a look",
  replied: "Replied",
  progress: "In progress",
  stopped: "Not running",
  unknown: "Can't tell or gone",
};

// groupOfWord is the group for each word a session can read (Mark.tsx).
const groupOfWord: ReadonlyMap<string, GroupName> = new Map([
  ["Waiting on you", "waiting"],
  ["Stuck", "look"],
  ["Replied", "replied"],
  ["Working", "progress"],
  ["Will resume", "progress"],
  ["Not running", "stopped"],
  ["Can't tell", "unknown"],
  ["Session gone", "unknown"],
]);

// OverviewGroup is one group: its sessions' ids, in the list's Flat order.
export interface OverviewGroup {
  name: GroupName;
  ids: string[];
}

// groupsOf puts every listed session in one group, and leaves out a group with
// none. Waiting on you is the count's own set of sessions, so the two can't
// differ. While the connection is lost nothing says what
// a session does now, so each stays in the group that `before` has it in, and
// one that `before` doesn't hold can't be told. A session in `held` stays in its
// group too: its connection is back, but its wait hasn't been read since.
export function groupsOf({ arranged, waits, waiting }: Pick<Rail, "arranged" | "waits" | "waiting">, before: readonly OverviewGroup[] = [], held: ReadonlySet<string> = new Set()): OverviewGroup[] {
  const counted = new Set(waiting.ids);
  const was = new Map(before.flatMap((g) => g.ids.map((id): [string, GroupName] => [id, g.name])));
  const members = new Map<GroupName, string[]>(GROUP_ORDER.map((name) => [name, []]));
  for (const { task } of arranged.flat) {
    let name: GroupName | undefined;
    if (arranged.lost) {
      name = was.get(task.id);
    } else if (counted.has(task.id)) {
      name = "waiting";
    } else if (held.has(task.id) && was.has(task.id)) {
      name = was.get(task.id);
    } else {
      name = groupOfWord.get(markWord(task, false, waits?.get(task.id)?.mark));
    }
    members.get(name ?? "unknown")?.push(task.id);
  }
  return GROUP_ORDER.map((name) => ({ name, ids: members.get(name) ?? [] })).filter((g) => g.ids.length > 0);
}

// heldBack are those of the sessions kept through a loss that stopped and whose
// wait is still being read again, so nothing says yet whether they'll resume, are
// stuck or replied. One that was under Waiting on you isn't among them, since
// that group is the count's.
function heldBack(rail: Rail, kept: ReadonlySet<string>, groups: readonly OverviewGroup[]): Set<string> {
  const waited = new Set(groups.find((g) => g.name === "waiting")?.ids ?? []);
  return new Set([...kept].filter((id) => !waited.has(id) && rail.waits?.get(id)?.kind === "pending"));
}

// StateGroups is what useGroups gives: the groups, and in untold the sessions
// whose connection is back but whose state isn't known yet. Those read Can't tell,
// on Overview and in the list alike.
export interface StateGroups {
  groups: OverviewGroup[];
  untold: ReadonlySet<string>;
}

// useGroups is groupsOf with the groups from before a lost connection kept for
// it, also until each session's wait is read again after it. App calls it
// whatever screen shows, so an Overview opened after the loss
// has them too. root is the window's workspace: another one starts with none.
export function useGroups(rail: Rail, root: string | null | undefined): StateGroups {
  const kept = useRef<{ root: string | null | undefined; groups: OverviewGroup[]; held: Set<string> }>({ root, groups: [], held: new Set() });
  if (kept.current.root !== root) {
    kept.current = { root, groups: [], held: new Set() };
  }
  const before = kept.current.groups;
  if (rail.arranged.lost) {
    kept.current.held = new Set(before.flatMap((g) => g.ids));
    return { groups: groupsOf(rail, before), untold: new Set() };
  }
  const held = heldBack(rail, kept.current.held, before);
  const groups = groupsOf(rail, before, held);
  kept.current = { root, groups, held };
  // One that had replied goes on reading Replied, as any that has just stopped.
  const replied = new Set(groups.find((g) => g.name === "replied")?.ids ?? []);
  return { groups, untold: new Set([...held].filter((id) => !replied.has(id))) };
}
