import { Icon } from "./Icon";
import { NOT_READ } from "./NewTask";
import { settles } from "./settle";
import type { Workspaces } from "./types";

// The Workspaces screen's words.
export const WORKSPACES_HEADING = "Workspaces";
export const WORKSPACES_LEAD = "This window shows one workspace at a time.";
export const OPEN_WORKSPACE = "Open";
export const OPEN_HERE = "Open in this window";
// CHOOSE_HEADING is what a window with no workspace asks.
export const CHOOSE_HEADING = "Which workspace should this window show?";
// CAME_FROM stands on the line of the workspace whose window opened this one.
export const CAME_FROM = "Shown in the window you came from";
export const READING_WORKSPACES = "Reading niwa's list of workspaces...";
// TRY_AGAIN follows NOT_READ (workspaceReads.ts reads the list again).
export const TRY_AGAIN = "It tries again by itself every few seconds.";
export const NO_WORKSPACES = "niwa lists no workspaces yet.";
// UNREAD_WORKSPACES stands in for NO_WORKSPACES while niwa has a workspace it
// can't read.
export const UNREAD_WORKSPACES = "niwa lists no workspace it can read right now.";
export const MAKE_WORKSPACE = "Make a workspace";

// goneSentence says the window's workspace isn't listed any more. CHOOSE_ANOTHER
// follows it while the screen lists one to choose.
export function goneSentence(root: string): string {
  return `niwa no longer lists the workspace at ${root}.`;
}
export const CHOOSE_ANOTHER = "Choose another.";

// listedState says what the workspaces document answers about root: listed,
// gone (niwa answered and doesn't list it) or unknown (no answer, or one
// that can't say, such as an unreadable list). niwa leaves out a workspace it
// can't read too, so gone alone doesn't show the chooser in a window that has
// a workspace: standing in unread.ts also asks the session list.
export function listedState(doc: Workspaces | null, root: string): "listed" | "gone" | "unknown" {
  if (doc === null || (doc.state !== "ready" && doc.state !== "none")) {
    return "unknown";
  }
  return doc.workspaces.some((w) => w.root === root) ? "listed" : "gone";
}

// listSentence is what stands in the workspaces' place while there are none to
// show, and null when there are.
export function listSentence(workspaces: Workspaces | null, notRead: boolean, none: string = NO_WORKSPACES): string | null {
  if (workspaces === null) {
    return notRead ? `${NOT_READ} ${TRY_AGAIN}` : READING_WORKSPACES;
  }
  if (workspaces.state !== "ready" && workspaces.state !== "none") {
    return workspaces.sentence ?? NOT_READ;
  }
  return workspaces.workspaces.length === 0 ? none : null;
}

interface Props {
  // workspaces is the latest workspaces document, null until one is read.
  workspaces: Workspaces | null;
  // notRead says the last read got none, so nothing is being read any more.
  notRead?: boolean | undefined;
  // current is the workspace the window shows, none while it has none.
  current?: string | null | undefined;
  // from is the workspace of the window this one was opened from, for as long as
  // this one has none.
  from?: string | null | undefined;
  // gone says niwa no longer lists the window's workspace.
  gone?: boolean | undefined;
  // none stands in for NO_WORKSPACES when an empty list may not be the whole
  // truth (standing in unread.ts).
  none?: string | undefined;
  onChoose: (root: string) => void;
  // onMake opens the form to make a workspace. Without it the screen
  // doesn't offer to make one, as while a setup item is failing: the form
  // that makes a workspace is the new-session form, which isn't drawn then.
  onMake?: (() => void) | undefined;
}

// Chooser is the Workspaces screen: the listed workspaces, a line each, and
// which one the window shows. A window with no workspace, at the first start,
// and one whose workspace niwa no longer lists show nothing else until one is
// chosen.
export function Chooser({ workspaces, notRead = false, current = null, from = null, gone = false, none, onChoose, onMake }: Props) {
  const sentence = listSentence(workspaces, notRead, none);
  let body;
  if (workspaces === null || sentence !== null) {
    // One element for all of them, so a screen reader hears the change.
    body = (
      <p className="notice" role="status">
        {sentence}
      </p>
    );
  } else {
    const rows = workspaces.workspaces;
    const stateOf = (root: string) => (root === current ? OPEN_HERE : current === null && root === from ? CAME_FROM : OPEN_WORKSPACE);
    body = (
      <ul className="chooser-list">
        {rows.map((w) => (
          <li key={w.root}>
            <button
              type="button"
              className="chooser-choice"
              title={w.root}
              aria-current={w.root === current ? "true" : undefined}
              onClick={() => onChoose(w.root)}
              {...settles(`workspace:${w.root}`)}
            >
              <Icon name="workspaces" />
              <span className="chooser-text">
                <span className="chooser-name">{w.name}</span>{" "}
                {/* Always in the line's name for a screen reader, and drawn
                    where the workspace's own name doesn't tell it apart. */}
                <span className={rows.some((other) => other !== w && other.name === w.name) ? "chooser-root" : "chooser-root only-heard"}>{w.root}</span>{" "}
                <span className="chooser-state">{stateOf(w.root)}</span>
              </span>
              {stateOf(w.root) === CAME_FROM && <Icon name="check" />}
            </button>
          </li>
        ))}
      </ul>
    );
  }
  return (
    <section className="chooser" aria-label={WORKSPACES_HEADING}>
      <h2>{WORKSPACES_HEADING}</h2>
      <p className="chooser-lead">{WORKSPACES_LEAD}</p>
      {current === null && <p className="notice">{CHOOSE_HEADING}</p>}
      {gone && current !== null && (
        <p className="notice chooser-gone" role="status">
          {sentence === null ? `${goneSentence(current)} ${CHOOSE_ANOTHER}` : goneSentence(current)}
        </p>
      )}
      {body}
      {/* Not while the first list is being read: the lines come where the button
          would stand, and one that comes over a button drops a press. */}
      {onMake !== undefined && (workspaces !== null || notRead) && (
        <button type="button" className="chooser-make" onClick={onMake}>
          {MAKE_WORKSPACE}
        </button>
      )}
    </section>
  );
}
