import { useCallback, useState, type FormEvent } from "react";
import { startMake, type Fetch, type MakeStartResult } from "./api";
import type { MakeRepo } from "./types";
import { fallbackSentence } from "./NewTask";

// MAKING is what the Make button says while the core is asked.
export const MAKING = "Making…";

// MakeFields is what the person has typed into the make form. repos is the
// text box as typed, one repository per line.
export interface MakeFields {
  name: string;
  repos: string;
  folder: string;
}

export const EMPTY_FIELDS: MakeFields = { name: "", repos: "", folder: "" };

// MakeNotice is what the form shows about the last make it asked for.
export type MakeNotice =
  | { kind: "refused"; sentence: string; detail: string }
  | { kind: "unreadable"; sentence: string }
  | { kind: "not-finished"; sentence: string; repos: MakeRepo[] }
  | { kind: "not-sent" };

// repoLines is the repository lines to pass to niwa, one per non-empty line,
// each with the spaces around it trimmed: bunki-core refuses a line with
// spaces at either end.
export function repoLines(text: string): string[] {
  return text
    .split("\n")
    .map((l) => l.trim())
    .filter((l) => l !== "");
}

// canMake says whether Make is enabled: not while a make is being asked for,
// not while the connection is lost, and not without a name, a folder and at
// least one repository.
export function canMake(fields: MakeFields, making: boolean, lost = false): boolean {
  return !making && !lost && fields.name.trim() !== "" && fields.folder.trim() !== "" && repoLines(fields.repos).length > 0;
}

// afterMake is the fields and notice once the core has answered. Every
// answer keeps the fields, so nothing typed is lost if the make doesn't
// happen. A refused credential returns null: the page then asks for the link.
export function afterMake(fields: MakeFields, r: MakeStartResult): { fields: MakeFields; notice: MakeNotice | null } | null {
  switch (r.result) {
    case "started":
      return { fields, notice: null };
    case "refused":
      return {
        fields,
        notice: { kind: "refused", sentence: r.sentence !== "" ? r.sentence : fallbackSentence(r.reason), detail: r.detail },
      };
    case "unreadable":
      return { fields, notice: { kind: "unreadable", sentence: r.sentence } };
    case "not-sent":
      return { fields, notice: { kind: "not-sent" } };
    case "credential":
      return null;
  }
}

interface Props {
  fetchFn: Fetch;
  fields: MakeFields;
  notice: MakeNotice | null;
  lost?: boolean | undefined;
  onChange: (f: MakeFields) => void;
  onNotice: (n: MakeNotice | null) => void;
  onBack: () => void;
  // onStarted is called with the make's id once the core has started niwa.
  onStarted: (id: string, fields: MakeFields) => void;
  onRefused?: (() => void) | undefined;
}

// MakeForm asks the core for one make. The fields live with the new-task
// box, so they're still there when a make is refused after it started.
export function MakeForm({ fetchFn, fields, notice, lost = false, onChange, onNotice, onBack, onStarted, onRefused }: Props) {
  const [making, setMaking] = useState(false);

  const submit = useCallback(
    async (e: FormEvent) => {
      e.preventDefault();
      if (!canMake(fields, making, lost)) {
        return;
      }
      const sent = fields;
      setMaking(true);
      onNotice(null);
      const r = await startMake(fetchFn, { name: sent.name.trim(), folder: sent.folder.trim(), repos: repoLines(sent.repos) });
      setMaking(false);
      const next = afterMake(sent, r);
      if (next === null) {
        onRefused?.();
        return;
      }
      onChange(next.fields);
      onNotice(next.notice);
      if (r.result === "started") {
        onStarted(r.id, sent);
      }
    },
    [fetchFn, fields, making, lost, onChange, onNotice, onStarted, onRefused],
  );

  return (
    <MakeFormView
      fields={fields}
      making={making}
      lost={lost}
      notice={notice}
      onChange={onChange}
      onBack={onBack}
      onSubmit={(e) => void submit(e)}
    />
  );
}

interface ViewProps {
  fields: MakeFields;
  making: boolean;
  lost?: boolean | undefined;
  notice: MakeNotice | null;
  onChange: (f: MakeFields) => void;
  onBack: () => void;
  onSubmit: (e: FormEvent) => void;
}

// MakeFormView draws the form: the name, one repository per line, and the
// folder the workspace is made in.
export function MakeFormView({ fields, making, lost = false, notice, onChange, onBack, onSubmit }: ViewProps) {
  return (
    <>
      <form className="new-task-form make-form" onSubmit={onSubmit}>
        <label className="label" htmlFor="make-name">
          Workspace name
        </label>
        <input
          id="make-name"
          type="text"
          value={fields.name}
          disabled={making}
          onChange={(e) => onChange({ ...fields, name: e.target.value })}
        />
        <label className="label" htmlFor="make-repos">
          Repositories (one per line)
        </label>
        <textarea
          id="make-repos"
          value={fields.repos}
          disabled={making}
          rows={4}
          placeholder="host/owner/repo.git"
          onChange={(e) => onChange({ ...fields, repos: e.target.value })}
        />
        <label className="label" htmlFor="make-folder">
          Folder
        </label>
        <input
          id="make-folder"
          type="text"
          value={fields.folder}
          disabled={making}
          onChange={(e) => onChange({ ...fields, folder: e.target.value })}
        />
        <div className="make-buttons">
          <button type="submit" disabled={!canMake(fields, making, lost)}>
            {making ? MAKING : "Make"}
          </button>
          <button type="button" disabled={making} onClick={onBack}>
            Back
          </button>
        </div>
      </form>
      {notice !== null && <MakeNoticeView notice={notice} />}
    </>
  );
}

// MakeNoticeView shows a make's notice. niwa's detail is a text child, which
// React escapes.
export function MakeNoticeView({ notice }: { notice: MakeNotice }) {
  switch (notice.kind) {
    case "refused":
      return (
        <div className="notice refused" role="alert">
          <p>{notice.sentence}</p>
          {notice.detail !== "" && <p className="detail">{notice.detail}</p>}
        </div>
      );
    case "unreadable":
      return (
        <p className="notice unreadable" role="alert">
          {notice.sentence}
        </p>
      );
    case "not-finished":
      return (
        <div className="notice unreadable" role="alert">
          <p>{notice.sentence}</p>
          {notice.repos.length > 0 && (
            <ul className="make-repos" aria-label="Repositories not cloned">
              {notice.repos.map((r, i) => (
                <li key={`${i}-${r.name}`} className="make-repo">
                  <span className="make-repo-name">{r.name}</span> <span className="make-state">{r.state}</span>
                  {r.reason !== "" && <span className="make-reason"> ({r.reason})</span>}
                  {r.detail !== "" && <p className="detail">{r.detail}</p>}
                </li>
              ))}
            </ul>
          )}
        </div>
      );
    case "not-sent":
      return (
        <p className="notice" role="alert">
          bunki didn't make this workspace.
        </p>
      );
  }
}
