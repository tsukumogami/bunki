// allNeedsRead and railFor build what the rail and the home view draw from,
// as App does, for a test that renders TaskList or Home on its own.
import { arrange, needsBand, railOrder, type BandInputs, type LineageByRoot, type NeedsByTop, type Rail, type TreeRead, type WorkspaceNames } from "../src/lineage";
import type { TaskEntry, TaskList } from "../src/types";
import { answered } from "./answered";

// allNeedsRead answers every session's needs read with no need, so a test
// about something else isn't held by the band's wait for every tree's first
// needs answer, and no tree reads as one whose needs can't be read.
export function allNeedsRead(tasks: readonly TaskEntry[]): NeedsByTop {
  return new Map(tasks.map((t): [string, TreeRead] => [t.id, { state: "ok", needs: [], unread: false, familyUnread: false }]));
}

interface RailOptions extends BandInputs {
  lineage?: LineageByRoot | undefined;
  names?: WorkspaceNames | undefined;
  lost?: boolean | undefined;
  // needs are the needs reads the band takes; allNeedsRead of the list's
  // sessions when not given.
  needs?: NeedsByTop | undefined;
}

// railFor arranges list in the rail's order and works out its band, as App
// does once per draw. The band inputs (the sessions' waits, the harness and
// raiser reads, the prior placement and the time) go to needsBand as given.
export function railFor(list: TaskList | null, { lineage, names, lost = false, needs, ...inputs }: RailOptions = {}): Rail {
  const arranged = arrange(list?.tasks ?? [], lineage, names, lost, railOrder);
  return { arranged, waits: inputs.waits, band: needsBand(arranged, needs ?? allNeedsRead(list?.tasks ?? []), { listShort: (list?.problems.length ?? 0) > 0, ...inputs }) };
}

// answeredRail is railFor once every root's lineage has answered with no
// link and every needs read with no need, so nothing holds the band.
export function answeredRail(list: TaskList | null, options: Omit<RailOptions, "lineage"> = {}): Rail {
  return railFor(list, { ...options, lineage: answered(list) });
}
