import type { MakeRun } from "./types";

// STARTING_SENTENCE is shown until niwa prints its first line.
export const STARTING_SENTENCE = "Starting: niwa is preparing the workspace.";

const STEP_LABELS = new Map<string, string>([
  ["config", "Writing the configuration"],
  ["register", "Registering the workspace"],
  ["clone", "Cloning the repositories"],
  ["content", "Installing content"],
]);

// stepLabel names a step niwa reports; a word bunki doesn't know shows as
// itself.
export function stepLabel(name: string): string {
  return STEP_LABELS.get(name) ?? name;
}

// MakeView shows the make running now: each step niwa has reported with its
// state, then each repository with its state. Everything is text.
export function MakeView({ run }: { run: MakeRun }) {
  return (
    <div className="make-view">
      <p className="make-title">Making {run.name}</p>
      <p className="make-folder">{run.folder}</p>
      {run.steps.length === 0 ? (
        <p className="notice" role="status">
          {STARTING_SENTENCE}
        </p>
      ) : (
        <>
          <ul className="make-steps" aria-label="Steps">
            {run.steps.map((s, i) => (
              <li key={`${i}-${s.name}`} className="make-step">
                <span className="make-step-name">{stepLabel(s.name)}</span>{" "}
                <span className="make-state">{s.state}</span>
              </li>
            ))}
          </ul>
          {run.repos.length > 0 && (
            <ul className="make-repos" aria-label="Repositories">
              {run.repos.map((r, i) => (
                <li key={`${i}-${r.name}`} className="make-repo">
                  <span className="make-repo-name">{r.name}</span> <span className="make-state">{r.state}</span>
                  {r.detail !== "" && <p className="detail">{r.detail}</p>}
                </li>
              ))}
            </ul>
          )}
        </>
      )}
    </div>
  );
}
