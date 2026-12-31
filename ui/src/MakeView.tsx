import type { MakeRecord, MakeRepo, MakeRun, MakeTrust } from "./types";

// STARTING_SENTENCE is shown until niwa prints its first line.
export const STARTING_SENTENCE = "Starting: niwa is preparing the workspace.";

// CLEANING_SENTENCE is shown once bunki has told niwa to end the run.
export const CLEANING_SENTENCE = "bunki has stopped this, and niwa is cleaning up. That can take a few seconds.";

// The not-finished view's words.
export const RETRY = "Retry";
export const GO_ON = "Go on without them";
export const DISMISS = "Dismiss";
export const FORGET = "Forget the record";
export const CANCEL = "Cancel";
export const DISMISS_CONFIRM =
  "Forget bunki's record of this workspace? It will then show like any other workspace niwa lists, and nothing niwa made is changed or removed.";
export const RECORD_SENTENCE = "niwa made the workspace, but not every repository was cloned.";
export const INSTANCE_UNKNOWN = "niwa didn't record this workspace before it was cut off, so it can't be retried from here.";
export const NOT_LISTED = "bunki ended before niwa listed the repositories, so they can't be retried from here.";
export const UNREADABLE_RECORD = "bunki couldn't read its record of this workspace.";
export const CUT_OFF = "bunki ended before this run finished. The workspace may be partly made.";

// noRetrySentence is why a record can't be retried: the core's sentence, or
// bunki's own for the words it knows.
export function noRetrySentence(r: MakeRecord): string {
  if (r.no_retry_sentence !== "") {
    return r.no_retry_sentence;
  }
  switch (r.no_retry) {
    case "instance-unknown":
      return INSTANCE_UNKNOWN;
    case "not-listed":
      return NOT_LISTED;
    case "unreadable":
      return UNREADABLE_RECORD;
  }
  return "";
}

// headline is the record view's first sentence: that bunki ended mid-run,
// for a record it found cut off, else that not every repository cloned.
export function headline(r: MakeRecord): string {
  if (!cutOff(r)) {
    return RECORD_SENTENCE;
  }
  return r.last !== null && r.last.sentence !== "" ? r.last.sentence : CUT_OFF;
}

// cutOff says whether a record's last run was cut off by bunki ending.
export function cutOff(r: MakeRecord): boolean {
  return r.last !== null && r.last.result === "unreadable" && r.last.reason === "cut-off";
}

// folderLine names the folder of a workspace no retry can finish.
export function folderLine(folder: string): string {
  return `Its folder, ${folder}, has to be removed with niwa before a workspace can be made there again.`;
}

// cloneSentence is bunki's sentence for a repository that didn't clone: the
// core's, or the fallback naming niwa's reason word.
export function cloneSentence(r: MakeRepo): string {
  if (r.sentence !== undefined && r.sentence !== "") {
    return r.sentence;
  }
  return r.reason !== "" ? "This repository didn't clone (reason: `" + r.reason + "`)." : "";
}

const STEP_LABELS = new Map<string, string>([
  ["config", "Writing the configuration"],
  ["register", "Registering the workspace"],
  ["clone", "Cloning the repositories"],
  ["content", "Installing content"],
  ["state", "Saving the workspace's state"],
]);

// stepLabel names a step niwa reports; a word bunki doesn't know shows as
// itself.
export function stepLabel(name: string): string {
  return STEP_LABELS.get(name) ?? name;
}

// canRetryRepo says whether a repository's state is one a retry is for:
// failed, not tried or unknown.
export function canRetryRepo(r: MakeRepo): boolean {
  return r.state === "failed" || r.state === "not-tried" || r.state === "unknown";
}

// repoStateWord is a repository's state as the page says it.
export function repoStateWord(state: MakeRepo["state"]): string {
  return state === "not-tried" ? "not tried" : state;
}

// RepoState shows one repository's state and, when it failed, bunki's
// sentence for niwa's reason and niwa's detail, all as text.
function RepoState({ repo }: { repo: MakeRepo }) {
  const sentence = repo.state === "failed" ? cloneSentence(repo) : "";
  return (
    <>
      <span className="make-repo-name">{repo.name}</span> <span className="make-state">{repoStateWord(repo.state)}</span>
      {sentence !== "" && <p className="make-sentence">{sentence}</p>}
      {repo.detail !== "" && <p className="detail">{repo.detail}</p>}
    </>
  );
}

// MakeView shows the make or retry running now: each step niwa has reported
// with its state, then each repository with its state. Everything is text.
export function MakeView({ run }: { run: MakeRun }) {
  return (
    <div className="make-view">
      <p className="make-title">{run.kind === "retry" ? `Retrying ${run.repo ?? ""} in ${run.name}` : `Making ${run.name}`}</p>
      <p className="make-folder">{run.folder}</p>
      {(run.cleaning === true || run.steps.length === 0) && (
        <p className="notice" role="status">
          {run.cleaning === true ? CLEANING_SENTENCE : STARTING_SENTENCE}
        </p>
      )}
      {run.steps.length > 0 && (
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
                  <RepoState repo={r} />
                </li>
              ))}
            </ul>
          )}
        </>
      )}
    </div>
  );
}

// Refusal shows a sentence and niwa's detail as text.
function Refusal({ n }: { n: { sentence: string; detail: string } }) {
  return (
    <div className="notice refused" role="alert">
      <p>{n.sentence}</p>
      {n.detail !== "" && <p className="detail">{n.detail}</p>}
    </div>
  );
}

// RecordNotice is a sentence the view shows about a request it made: a
// retry's refusal names its repository, a dismiss's doesn't.
export interface RecordNotice {
  repo: string;
  sentence: string;
  detail: string;
}

interface RecordProps {
  record: MakeRecord;
  // running says a make or retry runs now; nothing is offered then.
  running: boolean;
  // asking says a retry or dismiss is being asked for.
  asking: boolean;
  confirming: boolean;
  notice: RecordNotice | null;
  onRetry: (repo: string) => void;
  onGoOn: () => void;
  onDismiss: () => void;
  onConfirm: () => void;
  onCancel: () => void;
}

// RecordView shows a workspace that isn't finished: its name and folder,
// each repository with its state (or, for a make cut off before niwa named
// them, the repository lines, each unknown), a Retry for each one not cloned
// (unless no retry can work), the last retry's refusal under its
// repository, "Go on without them", and dismissing bunki's record after a
// confirmation. A record bunki couldn't read shows by its file name with
// only dismiss.
export function RecordView({ record, running, asking, confirming, notice, onRetry, onGoOn, onDismiss, onConfirm, onCancel }: RecordProps) {
  const live = running || record.running !== "";
  const offer = !live && record.no_retry === "";
  const last = record.last;
  const lastShown =
    last !== null && !cutOff(record) && (last.result === "refused" || last.result === "unreadable") && (last.sentence !== "" || last.detail !== "")
      ? last
      : null;
  const dismissing = confirming ? (
    <div className="make-dismiss" role="alertdialog">
      <p>{DISMISS_CONFIRM}</p>
      <button type="button" className="make-forget" disabled={asking} onClick={onConfirm}>
        {FORGET}
      </button>
      <button type="button" className="make-keep" disabled={asking} onClick={onCancel}>
        {CANCEL}
      </button>
    </div>
  ) : null;
  if (record.unreadable === true) {
    // A record bunki couldn't read: its file name, the sentence, and only
    // dismiss.
    return (
      <div className="make-view record-view">
        <p className="make-title">{record.file ?? record.id}</p>
        <p className="notice refused" role="alert">
          {noRetrySentence(record)}
        </p>
        {notice !== null && <Refusal n={notice} />}
        {!live &&
          (dismissing ?? (
            <button type="button" className="make-dismiss-open" disabled={asking} onClick={onDismiss}>
              {DISMISS}
            </button>
          ))}
      </div>
    );
  }
  const lines = record.repos.length === 0 ? (record.lines ?? []) : [];
  const under = (repo: string) => {
    const shown: { sentence: string; detail: string }[] = [];
    if (lastShown !== null && lastShown.repo === repo) {
      shown.push(lastShown);
    }
    if (notice !== null && notice.repo === repo) {
      shown.push(notice);
    }
    return shown.map((n, i) => <Refusal key={i} n={n} />);
  };
  const repoNames = new Set(record.repos.map((r) => r.name));
  return (
    <div className="make-view record-view">
      <p className="make-title">{record.name}</p>
      <p className="make-folder">{record.folder}</p>
      <p className="notice">{headline(record)}</p>
      {last !== null && last.trust !== undefined && last.trust_sentence !== undefined && last.trust_sentence !== "" && (
        <TrustNotice trust={last.trust} sentence={last.trust_sentence} />
      )}
      {last !== null && last.plugin !== undefined && last.plugin_sentence !== undefined && last.plugin_sentence !== "" && (
        <TrustNotice trust={last.plugin} sentence={last.plugin_sentence} />
      )}
      {record.no_retry !== "" && (
        <div className="notice refused" role="alert">
          <p>{noRetrySentence(record)}</p>
          <p>{folderLine(record.folder)}</p>
        </div>
      )}
      {lines.length > 0 && (
        <ul className="make-repos" aria-label="Repositories">
          {lines.map((line, i) => (
            <li key={`${i}-${line}`} className="make-repo">
              <span className="make-repo-name">{line}</span> <span className="make-state">unknown</span>
            </li>
          ))}
        </ul>
      )}
      {record.repos.length > 0 && (
        <ul className="make-repos" aria-label="Repositories">
          {record.repos.map((r, i) => (
            <li key={`${i}-${r.name}`} className="make-repo">
              <RepoState repo={r} />
              {offer && canRetryRepo(r) && (
                <button type="button" className="make-retry" disabled={asking} onClick={() => onRetry(r.name)}>
                  {RETRY}
                </button>
              )}
              {under(r.name)}
            </li>
          ))}
        </ul>
      )}
      {lastShown !== null && !repoNames.has(lastShown.repo) && <Refusal n={lastShown} />}
      {notice !== null && !repoNames.has(notice.repo) && <Refusal n={notice} />}
      {!live &&
        (dismissing ?? (
          <>
            <button type="button" className="make-go-on" disabled={asking} onClick={onGoOn}>
              {GO_ON}
            </button>
            <button type="button" className="make-dismiss-open" disabled={asking} onClick={onDismiss}>
              {DISMISS}
            </button>
          </>
        ))}
    </div>
  );
}

// TrustNotice says what bunki did to a made workspace's config when the
// trust box was ticked; a failed write is an alert, since a session may be
// refused there.
export function TrustNotice({ trust, sentence }: { trust: MakeTrust; sentence: string }) {
  if (trust === "failed") {
    return (
      <p className="notice unreadable make-trust-notice" role="alert">
        {sentence}
      </p>
    );
  }
  return (
    <p className="notice make-trust-notice" role="status">
      {sentence}
    </p>
  );
}
