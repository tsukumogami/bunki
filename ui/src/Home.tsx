import { BAND_EMPTY, BAND_HEADING, BAND_READING } from "./Band";
import { age, arrange, type LineageByRoot, type WorkspaceNames } from "./lineage";
import { Mark } from "./Mark";
import type { TaskList as TaskListDoc } from "./types";

// The home view's words.
export const NO_SESSIONS = "No sessions yet.";
export const NEW_SESSION = "New session";
export const OR_PICK = "or pick a session on the left to read its conversation";

// countsLine is the home view's first line. waiting is null until the band
// is settled, and the line then gives the working count alone.
export function countsLine(working: number, waiting: number | null): string {
  return waiting === null ? `${working} working` : `${working} working · ${waiting} waiting on you`;
}

interface Props {
  // list is the latest session list; null until the first read answers.
  list: TaskListDoc | null;
  lineage?: LineageByRoot | undefined;
  names?: WorkspaceNames | undefined;
  // lost says the last list read got no answer.
  lost?: boolean | undefined;
  onSelect: (id: string) => void;
  // onNew opens the new-session form.
  onNew: () => void;
  // now is the time ages are counted from, in milliseconds; the time of the
  // draw when it isn't given.
  now?: number | undefined;
}

// Home is what the main area shows while no session is selected and the
// new-session form is closed: how many sessions are working and how many
// wait on the person, those that wait, and the way to start one.
//
// Its entries and both counts come from arrange(), the function the rail's
// band reads, so the two can't disagree about who waits on the person. The
// heading here isn't gold: on this view the only gold is an entry's mark.
export function Home({ list, lineage, names, lost = false, onSelect, onNew, now }: Props) {
  const at = now ?? Date.now();
  const arranged = arrange(list?.tasks ?? [], lineage, names, lost);
  const listed = list !== null && list.tasks.length > 0;
  return (
    <section className="home" aria-label="Home">
      {list !== null && (
        <p className="home-counts">{listed ? countsLine(arranged.working, arranged.settled ? arranged.band.length : null) : NO_SESSIONS}</p>
      )}
      {listed && (
        <>
          <h2 className="home-heading">{BAND_HEADING}</h2>
          {!arranged.settled ? (
            <p className="home-empty">{BAND_READING}</p>
          ) : arranged.band.length === 0 ? (
            <p className="home-empty">{BAND_EMPTY}</p>
          ) : (
            <ul className="home-entries">
              {arranged.band.map(({ task, workspace }) => {
                const ago = age(task.created, at);
                return (
                  <li key={task.id}>
                    <button type="button" className="home-entry" onClick={() => onSelect(task.id)}>
                      <Mark task={task} /> <span className="home-name">{task.name}</span>{" "}
                      <span className="home-workspace">{workspace}</span>
                      {ago !== "" && (
                        <>
                          {" "}
                          <span className="home-age">{ago}</span>
                        </>
                      )}
                    </button>
                  </li>
                );
              })}
            </ul>
          )}
        </>
      )}
      <div className="home-new">
        <button type="button" className="primary" onClick={onNew}>
          {NEW_SESSION}
        </button>{" "}
        <span className="home-or">{OR_PICK}</span>
      </div>
    </section>
  );
}
