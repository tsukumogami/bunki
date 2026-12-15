import { useCallback, useState, type FormEvent } from "react";
import { startMake, type Fetch, type MakeStartResult } from "./api";
import type { MakeRepo, MakeTrust } from "./types";
import { fallbackSentence } from "./NewTask";
import { TrustNotice } from "./MakeView";

// MAKING is what the Make button says while the core is asked.
export const MAKING = "Making…";

// MakeFields is what the person has typed into the make form. repos is the
// text box as typed, one repository per line. folderEdited says the person
// has typed into the folder, which then stops following the name. trust is
// the trust box; only false leaves it unticked.
export interface MakeFields {
  name: string;
  repos: string;
  folder: string;
  folderEdited?: boolean | undefined;
  trust?: boolean | undefined;
}

export const EMPTY_FIELDS: MakeFields = { name: "", repos: "", folder: "", folderEdited: false, trust: true };

// trusts says whether the trust box is ticked.
export function trusts(fields: MakeFields): boolean {
  return fields.trust !== false;
}

// The trust box's label and what it says trusting means, shown before the
// make runs.
export const TRUST_LABEL = "Let sessions start in this workspace";
export const TRUST_HELP =
  "Claude Code won't start a session in a folder it hasn't been told to trust, and niwa makes a new folder for each session. " +
  "With this ticked, once niwa has made the workspace bunki adds [claude] trust_instances = true to its .niwa/workspace.toml, " +
  "so niwa marks each folder it makes for a session here as trusted, and Claude Code works in it without asking first. " +
  "No other workspace is changed. Untick it to start sessions only after you trust the workspace yourself.";

// The sentences shown next to a field the form refuses before niwa runs.
// bunki-core holds the same text and answers it for the cases the page
// can't check, such as a folder whose parent doesn't exist.
export const NAME_EMPTY = "Give the workspace a name.";
export const NAME_RULE = "Use letters, digits, '.', '_' and '-', starting with a letter or digit.";
export const REPO_COUNT = "List between 1 and 20 repositories.";
export const REPO_LINE = "This repository line can't be used.";
export const FOLDER_ABS = "Give the full path of the folder.";

// MAX_REPOS is the most repository lines one make takes.
export const MAX_REPOS = 20;

// nameRe is niwa's name rule: letters, digits, '.', '_' and '-', starting
// with a letter or digit, at most 128 characters. ".git" and ".niwa" start
// with a dot, so the rule refuses them too.
const nameRe = /^[A-Za-z0-9][A-Za-z0-9._-]{0,127}$/;

// controlRe matches a control character.
const controlRe = /[\u0000-\u001f\u007f-\u009f]/;

// followFolder is the folder the form suggests for name: <parent>/<name>.
// Without a parent it suggests nothing.
export function followFolder(parent: string, name: string): string {
  if (parent === "") {
    return "";
  }
  return (parent.endsWith("/") ? parent : parent + "/") + name.trim();
}

// withName is the fields once the name is typed: the folder follows it
// until the person has edited the folder.
export function withName(fields: MakeFields, name: string, parent: string): MakeFields {
  if (fields.folderEdited === true || parent === "") {
    return { ...fields, name };
  }
  return { ...fields, name, folder: followFolder(parent, name) };
}

// withParent is the fields once the default parent is known: an untouched
// folder takes it.
export function withParent(fields: MakeFields, parent: string): MakeFields {
  if (fields.folderEdited === true || parent === "") {
    return fields;
  }
  return { ...fields, folder: followFolder(parent, fields.name) };
}

// LineError is a repository line the form refuses: its line number in the
// box, counting from 1, and the sentence.
export interface LineError {
  line: number;
  sentence: string;
}

// FieldErrors are the sentences shown next to each field; "" is none.
export interface FieldErrors {
  name: string;
  repos: string;
  lines: LineError[];
  folder: string;
}

export const NO_ERRORS: FieldErrors = { name: "", repos: "", lines: [], folder: "" };

// numberedLines are the box's repository lines, each trimmed, with its line
// number. A blank line isn't a repository line.
export function numberedLines(text: string): { line: number; text: string }[] {
  return text
    .split("\n")
    .map((l, i) => ({ line: i + 1, text: l.trim() }))
    .filter((l) => l.text !== "");
}

// checkFields checks the form as bunki-core will, before anything is sent.
// Whether the folder's parent exists only the core can tell.
export function checkFields(fields: MakeFields): FieldErrors {
  const errors: FieldErrors = { name: "", repos: "", lines: [], folder: "" };
  const name = fields.name.trim();
  if (name === "") {
    errors.name = NAME_EMPTY;
  } else if (!nameRe.test(name)) {
    errors.name = NAME_RULE;
  }
  const lines = numberedLines(fields.repos);
  if (lines.length === 0 || lines.length > MAX_REPOS) {
    errors.repos = REPO_COUNT;
  }
  for (const l of lines) {
    if (l.text.startsWith("-") || controlRe.test(l.text)) {
      errors.lines.push({ line: l.line, sentence: REPO_LINE });
    }
  }
  const folder = fields.folder.trim();
  if (!folder.startsWith("/") || controlRe.test(folder) || folder.replace(/\/+$/, "") === "") {
    errors.folder = FOLDER_ABS;
  }
  return errors;
}

// hasErrors says whether any field is refused.
export function hasErrors(e: FieldErrors): boolean {
  return e.name !== "" || e.repos !== "" || e.lines.length > 0 || e.folder !== "";
}

// coreErrors places bunki-core's answer for a field next to that field. The
// core numbers repository lines as sent, which leaves out blank lines; the
// box numbers them as shown.
export function coreErrors(fields: MakeFields, r: { field: string; line: number | null; sentence: string }): FieldErrors {
  switch (r.field) {
    case "name":
      return { ...NO_ERRORS, name: r.sentence };
    case "folder":
      return { ...NO_ERRORS, folder: r.sentence };
    default: {
      const shown = r.line !== null ? numberedLines(fields.repos)[r.line] : undefined;
      if (shown !== undefined) {
        return { ...NO_ERRORS, lines: [{ line: shown.line, sentence: r.sentence }] };
      }
      return { ...NO_ERRORS, repos: r.sentence };
    }
  }
}

// MakeNotice is what the form shows about the last make it asked for.
export type MakeNotice =
  | { kind: "refused"; sentence: string; detail: string }
  | { kind: "unreadable"; sentence: string }
  | { kind: "not-finished"; sentence: string; repos: MakeRepo[] }
  | { kind: "not-sent" }
  | { kind: "made"; trust: MakeTrust; sentence: string };

// repoLines is the repository lines to pass to niwa, one per non-empty line,
// each with the spaces around it trimmed: bunki-core refuses a line with
// spaces at either end.
export function repoLines(text: string): string[] {
  return text
    .split("\n")
    .map((l) => l.trim())
    .filter((l) => l !== "");
}

// canMake says whether Make is enabled: not while a make is being asked for
// and not while the connection is lost. A field the form refuses shows its
// sentence when Make is pressed.
export function canMake(making: boolean, lost = false): boolean {
  return !making && !lost;
}

// afterMake is the fields and notice once the core has answered. Every
// answer keeps the fields, so nothing typed is lost if the make doesn't
// happen. A refused credential returns null: the page then asks for the link.
export function afterMake(fields: MakeFields, r: MakeStartResult): { fields: MakeFields; notice: MakeNotice | null } | null {
  switch (r.result) {
    case "started":
    case "field":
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
  // defaultParent is the folder a new workspace goes in by default, or ""
  // when bunki-core didn't say.
  defaultParent?: string | undefined;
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
export function MakeForm({ fetchFn, fields, defaultParent = "", notice, lost = false, onChange, onNotice, onBack, onStarted, onRefused }: Props) {
  const [making, setMaking] = useState(false);
  // errors are shown once Make has been pressed, and checked again as the
  // person types.
  const [errors, setErrors] = useState<FieldErrors | null>(null);

  const change = useCallback(
    (next: MakeFields) => {
      onChange(next);
      if (errors !== null) {
        setErrors(checkFields(next));
      }
    },
    [errors, onChange],
  );

  const submit = useCallback(
    async (e: FormEvent) => {
      e.preventDefault();
      if (!canMake(making, lost)) {
        return;
      }
      const sent = fields;
      const found = checkFields(sent);
      setErrors(found);
      if (hasErrors(found)) {
        return;
      }
      setMaking(true);
      onNotice(null);
      const r = await startMake(fetchFn, {
        name: sent.name.trim(),
        folder: sent.folder.trim(),
        repos: repoLines(sent.repos),
        trust: trusts(sent),
      });
      setMaking(false);
      if (r.result === "field") {
        setErrors(coreErrors(sent, r));
      }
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
      defaultParent={defaultParent}
      errors={errors ?? NO_ERRORS}
      making={making}
      lost={lost}
      notice={notice}
      onChange={change}
      onBack={onBack}
      onSubmit={(e) => void submit(e)}
    />
  );
}

// FieldError is a sentence next to a field, as text.
function FieldError({ id, sentence }: { id: string; sentence: string }) {
  if (sentence === "") {
    return null;
  }
  return (
    <p className="field-error" id={id} role="alert">
      {sentence}
    </p>
  );
}

interface ViewProps {
  fields: MakeFields;
  defaultParent?: string | undefined;
  errors?: FieldErrors | undefined;
  making: boolean;
  lost?: boolean | undefined;
  notice: MakeNotice | null;
  onChange: (f: MakeFields) => void;
  onBack: () => void;
  onSubmit: (e: FormEvent) => void;
}

// MakeFormView draws the form: the name, one repository per line, and the
// folder the workspace is made in.
export function MakeFormView({
  fields,
  defaultParent = "",
  errors = NO_ERRORS,
  making,
  lost = false,
  notice,
  onChange,
  onBack,
  onSubmit,
}: ViewProps) {
  const reposError = errors.repos !== "" || errors.lines.length > 0;
  return (
    <>
      <form className="new-task-form make-form" onSubmit={onSubmit} noValidate>
        <label className="label" htmlFor="make-name">
          Workspace name
        </label>
        <input
          id="make-name"
          type="text"
          value={fields.name}
          disabled={making}
          aria-invalid={errors.name !== ""}
          aria-describedby={errors.name !== "" ? "make-name-error" : undefined}
          onChange={(e) => onChange(withName(fields, e.target.value, defaultParent))}
        />
        <FieldError id="make-name-error" sentence={errors.name} />
        <label className="label" htmlFor="make-repos">
          Repositories (one per line)
        </label>
        <textarea
          id="make-repos"
          value={fields.repos}
          disabled={making}
          rows={4}
          placeholder="host/owner/repo.git"
          aria-invalid={reposError}
          aria-describedby={reposError ? "make-repos-error" : undefined}
          onChange={(e) => onChange({ ...fields, repos: e.target.value })}
        />
        {reposError && (
          <div id="make-repos-error">
            <FieldError id="make-repos-count" sentence={errors.repos} />
            {errors.lines.map((l) => (
              <p key={l.line} className="field-error make-line-error" role="alert">
                Line {l.line}: {l.sentence}
              </p>
            ))}
          </div>
        )}
        <label className="label" htmlFor="make-folder">
          Folder
        </label>
        <input
          id="make-folder"
          type="text"
          value={fields.folder}
          disabled={making}
          aria-invalid={errors.folder !== ""}
          aria-describedby={errors.folder !== "" ? "make-folder-error" : undefined}
          onChange={(e) => onChange({ ...fields, folder: e.target.value, folderEdited: true })}
        />
        <FieldError id="make-folder-error" sentence={errors.folder} />
        <div className="make-trust">
          <input
            id="make-trust"
            type="checkbox"
            checked={trusts(fields)}
            disabled={making}
            aria-describedby="make-trust-help"
            onChange={(e) => onChange({ ...fields, trust: e.target.checked })}
          />
          <label htmlFor="make-trust">{TRUST_LABEL}</label>
        </div>
        <p className="make-trust-help" id="make-trust-help">
          {TRUST_HELP}
        </p>
        <div className="make-buttons">
          <button type="submit" disabled={!canMake(making, lost)}>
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
    case "made":
      return <TrustNotice trust={notice.trust} sentence={notice.sentence} />;
  }
}
