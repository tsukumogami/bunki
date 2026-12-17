import { age, type NeedsBand, type Placed } from "./lineage";
import { Mark, markWord } from "./Mark";

// bandLead is an entry's second line before its age: its state's word and
// who started it, for example "Your turn · started by you". Who started it
// is left out while its workspace's lineage can't say.
function bandLead({ task, starter }: Placed): string {
  if (starter === undefined) {
    return markWord(task);
  }
  return `${markWord(task)} · ${starter.kind === "person" ? "started by you" : `started by ${starter.name}`}`;
}

// BandLine draws an entry's second line, the design's: bandLead, then the
// age in a span of its own as a row's is, so a long starter name is cut
// before the age is. The age is left out when the session has no readable
// creation time.
function BandLine({ entry, now }: { entry: Placed; now: number }) {
  const ago = age(entry.task.created, now);
  return (
    <span className="band-line">
      <span className="band-lead">{bandLead(entry)}</span>
      {ago !== "" && (
        <span className="band-tail">
          {" · "}
          <span className="age">{ago}</span>
        </span>
      )}
    </span>
  );
}

// The band's words.
export const BAND_HEADING = "Waiting on you";
export const BAND_EMPTY = "Nothing is waiting on you.";
// BAND_READING stands in for the band's entries until it's settled.
export const BAND_READING = "Reading who dispatched whom...";

// bandEntries are the sessions the band and the home view draw an entry for
// until they draw needsBand's trees and items themselves: each tree's harness
// waits (a merged need's wait among them), its top session once when the tree
// has a need with no wait or, at its turn, its read failed or left needs
// unread, and then the "Turn ended" sessions. Each session is drawn once.
// Only the items are counted. A tree's can't-be-read lines aren't drawn here
// yet.
export function bandEntries(band: NeedsBand): Placed[] {
  const out: Placed[] = [];
  const drawn = new Set<string>();
  const add = (entry: Placed) => {
    if (!drawn.has(entry.task.id)) {
      drawn.add(entry.task.id);
      out.push(entry);
    }
  };
  for (const tree of band.trees) {
    for (const item of tree.items) {
      if (item.kind === "wait") {
        add(item.entry);
      } else if (item.wait !== undefined) {
        add(item.wait);
      }
    }
    const top = tree.top.task;
    const atTurn = top.mark === "your_turn" && top.can_message !== false;
    if (tree.items.some((item) => item.kind === "need" && item.wait === undefined) || (atTurn && (tree.failed || tree.unread))) {
      add(tree.top);
    }
  }
  for (const entry of band.turnEnded) {
    add(entry);
  }
  return out;
}

interface Props {
  // band is what waits on the person, from needsBand.
  band: NeedsBand;
  selected: string | null;
  // onSelect is called on every click, the selected entry's included.
  onSelect: (id: string) => void;
  // now is the time ages are counted from, in milliseconds.
  now: number;
}

// Band opens the rail with what waits on the person: a heading with the
// count of items, then bandEntries' sessions: each one's mark's shape, name
// and workspace on the first line, and BandLine's state, starter and age on
// the second. With nothing to draw it says nothing waits and shows no count.
// Until needsBand's reads are in it says it's reading and shows neither
// entries nor count, so the first count it draws is the one the reads leave.
//
// Gold is for what waits on the person, so the heading and its count take it
// only while the band counts an item (the band-waiting class); an unsettled
// band, or one with no entry, has nothing gold in it. An entry is a button of its own class, not the
// session's row: a session with no parent is drawn here and again below, and
// the rows stay one per listed session.
export function Band({ band, selected, onSelect, now }: Props) {
  const settled = band.state !== "reading";
  const entries = settled ? bandEntries(band) : [];
  const waiting = settled && band.count > 0;
  return (
    <section className={waiting ? "band band-waiting" : "band"} aria-label={BAND_HEADING}>
      <h2 className="band-heading">
        {BAND_HEADING}
        {waiting && (
          <>
            {" "}
            <span className="band-count">{band.count}</span>
          </>
        )}
      </h2>
      {!settled && <p className="band-empty">{BAND_READING}</p>}
      {settled && !waiting && <p className="band-empty">{BAND_EMPTY}</p>}
      {entries.length > 0 && (
        <ul className="band-entries">
          {entries.map((entry) => (
            <li key={entry.task.id}>
              <button
                type="button"
                className={entry.task.id === selected ? "band-entry selected" : "band-entry"}
                aria-current={entry.task.id === selected ? "true" : undefined}
                onClick={() => onSelect(entry.task.id)}
              >
                <span className="band-title">
                  <Mark task={entry.task} compact wordless />
                  <span className="band-name">{entry.task.name}</span>{" "}
                  <span className="band-workspace">{entry.workspace}</span>
                </span>{" "}
                <BandLine entry={entry} now={now} />
              </button>
            </li>
          ))}
        </ul>
      )}
    </section>
  );
}
