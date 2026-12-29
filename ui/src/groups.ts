import { useRef } from "react";
import type { Rail } from "./lineage";
import { markWord } from "./Mark";

// Overview's six groups: which session is in which. A session's group follows
// from the word its entry reads, so an entry can't stand under a heading its
// own word contradicts.

export type GroupName = "waiting" | "look" | "replied" | "progress" | "stopped" | "unknown";

// GROUP_ORDER is the order the groups are drawn in: what needs the person comes
// first and what's over comes last, so a long page is read from the top.
export const GROUP_ORDER: readonly GroupName[] = ["waiting", "look", "replied", "progress", "stopped", "unknown"];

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
// none. Waiting on you is the count's own set of sessions, whatever else they
// read, so the two can't differ. While the connection is lost nothing says what
// a session does now, so each stays in the group that `before` has it in, and
// one that `before` doesn't hold can't be told.
export function groupsOf({ arranged, waits, waiting }: Pick<Rail, "arranged" | "waits" | "waiting">, before: readonly OverviewGroup[] = []): OverviewGroup[] {
  const counted = new Set(waiting.ids);
  const was = new Map(before.flatMap((g) => g.ids.map((id): [string, GroupName] => [id, g.name])));
  const members = new Map<GroupName, string[]>(GROUP_ORDER.map((name) => [name, []]));
  for (const { task } of arranged.flat) {
    let name: GroupName | undefined;
    if (arranged.lost) {
      name = was.get(task.id);
    } else if (counted.has(task.id)) {
      name = "waiting";
    } else {
      name = groupOfWord.get(markWord(task, false, waits?.get(task.id)?.mark));
    }
    members.get(name ?? "unknown")?.push(task.id);
  }
  return GROUP_ORDER.map((name) => ({ name, ids: members.get(name) ?? [] })).filter((g) => g.ids.length > 0);
}

// useGroups is groupsOf with the groups from before a lost connection kept for
// it. App calls it whatever screen shows, so an Overview opened after the loss
// has them too. root is the window's workspace: another one starts with none.
export function useGroups(rail: Rail, root: string | null | undefined): OverviewGroup[] {
  const kept = useRef<{ root: string | null | undefined; groups: OverviewGroup[] }>({ root, groups: [] });
  if (kept.current.root !== root) {
    kept.current = { root, groups: [] };
  }
  const groups = groupsOf(rail, kept.current.groups);
  if (!rail.arranged.lost) {
    kept.current = { root, groups };
  }
  return groups;
}
