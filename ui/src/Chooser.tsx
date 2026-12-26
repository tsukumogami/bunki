import { NOT_READ } from "./NewTask";
import type { Workspaces } from "./types";

// The chooser's words.
export const CHOOSE_HEADING = "Which workspace should this window show?";
export const CHOOSE_LEAD = "bunki opens it in this window from now on. Another workspace can have a window of its own.";
export const READING_WORKSPACES = "Reading niwa's list of workspaces...";
export const NO_WORKSPACES = "niwa lists no workspaces yet.";
// UNREAD_WORKSPACES stands in for NO_WORKSPACES while niwa has a workspace it
// can't read.
export const UNREAD_WORKSPACES = "niwa lists no workspace it can read right now.";
export const MAKE_WORKSPACE = "Make a workspace";

// goneSentence says the window's workspace isn't listed any more.
export function goneSentence(root: string): string {
  return `niwa no longer lists the workspace at ${root}. Choose another.`;
}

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

interface Props {
  // workspaces is the latest workspaces document, null until one is read.
  workspaces: Workspaces | null;
  // gone is the window's workspace when niwa no longer lists it.
  gone?: string | null | undefined;
  // none stands in for NO_WORKSPACES when an empty list may not be the whole
  // truth (standing in unread.ts).
  none?: string | undefined;
  onChoose: (root: string) => void;
  // onMake opens the form to make a workspace. Without it the chooser
  // doesn't offer to make one, as while a setup item is failing: the form
  // that makes a workspace is the new-session form, which isn't drawn then.
  onMake?: (() => void) | undefined;
}

// Chooser is what a window with no workspace shows in its main area, at the
// first start and when niwa no longer lists the window's workspace: the
// listed workspaces, one button each.
export function Chooser({ workspaces, gone, none = NO_WORKSPACES, onChoose, onMake }: Props) {
  let body;
  if (workspaces === null) {
    body = <p className="notice">{READING_WORKSPACES}</p>;
  } else if (workspaces.state !== "ready" && workspaces.state !== "none") {
    body = <p className="notice">{workspaces.sentence ?? NOT_READ}</p>;
  } else if (workspaces.workspaces.length === 0) {
    body = <p className="notice">{none}</p>;
  } else {
    body = (
      <ul className="chooser-list">
        {workspaces.workspaces.map((w) => (
          <li key={w.root}>
            <button type="button" className="chooser-choice" onClick={() => onChoose(w.root)}>
              <span className="chooser-name">{w.name}</span>
              <span className="chooser-root">{w.root}</span>
            </button>
          </li>
        ))}
      </ul>
    );
  }
  return (
    <section className="chooser" aria-label="Choose a workspace">
      <h2>{CHOOSE_HEADING}</h2>
      {gone !== undefined && gone !== null && (
        <p className="notice chooser-gone" role="status">
          {goneSentence(gone)}
        </p>
      )}
      <p className="chooser-lead">{CHOOSE_LEAD}</p>
      {body}
      {onMake !== undefined && (
        <button type="button" className="chooser-make" onClick={onMake}>
          {MAKE_WORKSPACE}
        </button>
      )}
    </section>
  );
}
