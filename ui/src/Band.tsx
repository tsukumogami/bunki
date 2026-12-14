import { age, type Placed } from "./lineage";
import { Mark } from "./Mark";

// The band's words.
export const BAND_HEADING = "Waiting on you";
export const BAND_EMPTY = "Nothing is waiting on you.";

interface Props {
  // entries are the sessions waiting on the person, newest first.
  entries: Placed[];
  selected: string | null;
  // onSelect is called on every click, the selected entry's included.
  onSelect: (id: string) => void;
  // now is the time ages are counted from, in milliseconds.
  now: number;
}

// Band opens the rail with what waits on the person: a heading with the
// count, then one entry per session with its mark (Your turn or Waiting on
// you), name, workspace and age.
// With nothing waiting it says so and shows no count.
//
// Gold is for what waits on the person, so the heading and its count take it
// only while the band holds an entry (the band-waiting class); an empty band
// has nothing gold in it. An entry is a button of its own class, not the
// session's row: a session with no parent is drawn here and again below, and
// the rows stay one per listed session.
export function Band({ entries, selected, onSelect, now }: Props) {
  const waiting = entries.length > 0;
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
      {!waiting && <p className="band-empty">{BAND_EMPTY}</p>}
      {waiting && (
        <ul className="band-entries">
          {entries.map(({ task, workspace }) => {
            const ago = age(task.created, now);
            return (
              <li key={task.id}>
                <button
                  type="button"
                  className={task.id === selected ? "band-entry selected" : "band-entry"}
                  aria-current={task.id === selected ? "true" : undefined}
                  onClick={() => onSelect(task.id)}
                >
                  <span className="band-name">{task.name}</span> <Mark task={task} />{" "}
                  <span className="band-workspace">{workspace}</span>
                  {ago !== "" && (
                    <>
                      {" "}
                      <span className="age">{ago}</span>
                    </>
                  )}
                </button>
              </li>
            );
          })}
        </ul>
      )}
    </section>
  );
}
