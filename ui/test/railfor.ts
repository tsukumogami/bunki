// allNeedsRead and railFor build what the rail and Overview draw from, as
// App does, for a test that renders TaskList or Overview on its own.
import { arrange, needsBand, railOrder, type BandInputs, type LineageByRoot, type NeedsByTop, type Rail, type TreeRead, type WorkspaceNames } from "../src/lineage";
import type { TaskEntry, TaskList } from "../src/types";
import { rowWaits, waitingOf } from "../src/waitingCount";
import type { SessionWaits } from "../src/waits";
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
  waits?: SessionWaits | undefined;
  // needs are the needs reads the band takes; allNeedsRead of the list's
  // sessions when not given.
  needs?: NeedsByTop | undefined;
}

// railFor arranges list in the rail's order and works out its band, as App
// does once per draw. The band inputs (the harness and
// raiser reads, the prior placement and the time) go to needsBand as given.
// Its waits are the sessions' waits as the rows draw them, once it's known who
// waits.
export function railFor(list: TaskList | null, { lineage, names, lost = false, needs, waits: said, ...inputs }: RailOptions = {}): Rail {
  const arranged = arrange(list?.tasks ?? [], lineage, names, lost, railOrder);
  const read = needs ?? allNeedsRead(list?.tasks ?? []);
  const band = needsBand(arranged, read, { listShort: (list?.problems.length ?? 0) > 0, ...inputs });
  const waiting = waitingOf(band, list !== null);
  const taskNames = new Map((list?.tasks ?? []).map((t) => [t.id, t.name]));
  const waits = said === undefined ? undefined : rowWaits(said, waiting, inputs.reads ?? new Map(), { needs: read, names: taskNames, now: inputs.now ?? 0 });
  return { arranged, waits, band, waiting };
}

// answeredRail is railFor once every root's lineage has answered with no
// link and every needs read with no need, so nothing holds the band.
export function answeredRail(list: TaskList | null, options: Omit<RailOptions, "lineage"> = {}): Rail {
  return railFor(list, { ...options, lineage: answered(list) });
}
