import { age, type Placed } from "./lineage";
import { Mark, markWord } from "./Mark";

// bandLine is an entry's second line, the design's: its state's word, who
// started it and its age, for example "Your turn · started by you · 2d".
// Who started it is left out while its workspace's lineage can't say, and
// the age when the session has no readable creation time.
export function bandLine(entry: Placed, now: number): string {
  const ago = age(entry.task.created, now);
  return ago === "" ? bandLead(entry) : `${bandLead(entry)} · ${ago}`;
}

// bandLead is the second line before its age.
function bandLead({ task, starter }: Placed): string {
  if (starter === undefined) {
    return markWord(task);
  }
  return `${markWord(task)} · ${starter.kind === "person" ? "started by you" : `started by ${starter.name}`}`;
}

// BandLine draws bandLine, its age in a span of its own as a row's is.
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

interface Props {
  // entries are the sessions waiting on the person, newest first.
  entries: Placed[];
  // settled is false while an entry's place turns on a lineage read that
  // hasn't answered; the band then shows no entry and no count.
  settled: boolean;
  selected: string | null;
  // onSelect is called on every click, the selected entry's included.
  onSelect: (id: string) => void;
  // now is the time ages are counted from, in milliseconds.
  now: number;
}

// Band opens the rail with what waits on the person: a heading with the
// count, then one entry per session: its mark's shape, name and workspace on
// the first line, and bandLine's state, starter and age on the second.
// With nothing waiting it says so and shows no count. Until it's settled it
// says it's reading and shows neither entries nor count, so the first count
// it draws is the one the lineage read leaves.
//
// Gold is for what waits on the person, so the heading, its count and the
// entries' edge take it only while the band holds an entry (the band-waiting
// class); an empty or unsettled band has nothing gold in it. An entry is a button of its own class, not the
// session's row: a session with no parent is drawn here and again below, and
// the rows stay one per listed session.
export function Band({ entries, settled, selected, onSelect, now }: Props) {
  const waiting = settled && entries.length > 0;
  return (
    <section className={waiting ? "band band-waiting" : "band"} aria-label={BAND_HEADING}>
      <h2 className="band-heading">
        {BAND_HEADING}
        {waiting && (
          <>
            {" "}
            <span className="band-count">{entries.length}</span>
          </>
        )}
      </h2>
      {!settled && <p className="band-empty">{BAND_READING}</p>}
      {settled && !waiting && <p className="band-empty">{BAND_EMPTY}</p>}
      {waiting && (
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
