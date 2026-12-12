import { useCallback, useEffect, useState, type FormEvent } from "react";
import { getRunAs, getWorkspaces, startTask, type Fetch, type StartTaskResult } from "./api";
import type { RunAs, Workspaces } from "./types";

// PLAIN is the run-as choice for a plain request; the list always has it.
export const PLAIN: RunAs = { id: "plain", label: "Plain request" };

// STARTING is what the Start button says while a dispatch runs.
export const STARTING = "Starting…";

// The box's own sentences.
export const NOT_READ = "bunki couldn't read niwa's list of workspaces.";

// Form is what the person has entered.
export interface Form {
  workspace: string;
  runAs: string;
  name: string;
  text: string;
}

// StartNotice is what the box shows about the last start.
export type StartNotice =
  | { kind: "started" }
  | { kind: "refused"; sentence: string; detail: string }
  | { kind: "unreadable"; sentence: string }
  | { kind: "not-sent" };

// canStart says whether Start is enabled: not while a start runs, not
// while the connection to bunki is lost, not without a workspace, and not
// for a request that's empty or only whitespace.
export function canStart(form: Form, starting: boolean, lost = false): boolean {
  return !starting && !lost && form.workspace !== "" && form.text.trim() !== "";
}

// fallbackSentence names the reason word when the core sent no sentence.
export function fallbackSentence(reason: string): string {
  return "niwa refused this request (reason: `" + reason + "`).";
}

// afterStart is the form and notice once a start has answered. Only a start
// clears the request and the name; every other answer keeps them, so nothing
// typed is lost. A refused credential returns null: the page then asks for
// the link instead.
export function afterStart(form: Form, r: StartTaskResult): { form: Form; notice: StartNotice } | null {
  switch (r.result) {
    case "started":
      return { form: { ...form, name: "", text: "" }, notice: { kind: "started" } };
    case "refused":
      return {
        form,
        notice: { kind: "refused", sentence: r.sentence !== "" ? r.sentence : fallbackSentence(r.reason), detail: r.detail },
      };
    case "unreadable":
      return { form, notice: { kind: "unreadable", sentence: r.sentence } };
    case "not-sent":
      return { form, notice: { kind: "not-sent" } };
    case "credential":
      return null;
  }
}

// runAsOptions puts Plain request first, whatever the core sent.
export function runAsOptions(options: RunAs[]): RunAs[] {
  return [PLAIN, ...options.filter((o) => o.id !== PLAIN.id)];
}

interface Props {
  fetchFn: Fetch;
  onRefused?: (() => void) | undefined;
  // onStarted is called once niwa has started a task, so the list can be
  // read again at once.
  onStarted?: (() => void) | undefined;
  // lost says the last task-list read got no answer; nothing is started
  // then.
  lost?: boolean | undefined;
}

// NewTask is the new-task box: it reads the workspaces and run-as choices
// once, then starts a task with one niwa dispatch.
export function NewTask({ fetchFn, onRefused, onStarted, lost = false }: Props) {
  const [workspaces, setWorkspaces] = useState<Workspaces | "failed" | null>(null);
  const [runAs, setRunAs] = useState<RunAs[]>([PLAIN]);
  const [form, setForm] = useState<Form>({ workspace: "", runAs: PLAIN.id, name: "", text: "" });
  const [starting, setStarting] = useState(false);
  const [notice, setNotice] = useState<StartNotice | null>(null);

  useEffect(() => {
    let live = true;
    void getWorkspaces(fetchFn).then((r) => {
      if (!live) {
        return;
      }
      if (r.ok) {
        setWorkspaces(r.value);
        const first = r.value.workspaces[0];
        if (first !== undefined) {
          setForm((f) => (f.workspace === "" ? { ...f, workspace: first.root } : f));
        }
      } else if (r.reason === "refused") {
        onRefused?.();
      } else {
        setWorkspaces("failed");
      }
    });
    void getRunAs(fetchFn).then((r) => {
      if (live && r.ok) {
        setRunAs(runAsOptions(r.value.options));
      }
    });
    return () => {
      live = false;
    };
  }, [fetchFn, onRefused]);

  const submit = useCallback(
    async (e: FormEvent) => {
      e.preventDefault();
      if (!canStart(form, starting, lost)) {
        return;
      }
      const sent = form;
      setStarting(true);
      setNotice(null);
      const r = await startTask(fetchFn, { workspace: sent.workspace, run_as: sent.runAs, text: sent.text, name: sent.name.trim() });
      setStarting(false);
      const next = afterStart(sent, r);
      if (next === null) {
        onRefused?.();
        return;
      }
      setForm(next.form);
      setNotice(next.notice);
      if (r.result === "started") {
        onStarted?.();
      }
    },
    [fetchFn, form, starting, lost, onRefused, onStarted],
  );

  return (
    <NewTaskView
      workspaces={workspaces}
      runAs={runAs}
      form={form}
      starting={starting}
      lost={lost}
      notice={notice}
      onChange={setForm}
      onSubmit={(e) => void submit(e)}
    />
  );
}

interface ViewProps {
  workspaces: Workspaces | "failed" | null;
  runAs: RunAs[];
  form: Form;
  starting: boolean;
  lost?: boolean | undefined;
  notice: StartNotice | null;
  onChange: (f: Form) => void;
  onSubmit: (e: FormEvent) => void;
}

// NewTaskView draws the box. Starting is offered only when niwa is ready and
// lists a workspace; otherwise the box says why not.
export function NewTaskView({ workspaces, runAs, form, starting, lost = false, notice, onChange, onSubmit }: ViewProps) {
  let body;
  if (workspaces === null) {
    body = null;
  } else if (workspaces === "failed") {
    body = <p className="notice">{NOT_READ}</p>;
  } else if (workspaces.state !== "ready" || workspaces.workspaces.length === 0) {
    body = <p className="notice">{workspaces.sentence ?? NOT_READ}</p>;
  } else {
    body = (
      <form className="new-task-form" onSubmit={onSubmit}>
        <label className="label" htmlFor="new-task-workspace">
          Workspace
        </label>
        <select
          id="new-task-workspace"
          value={form.workspace}
          disabled={starting}
          onChange={(e) => onChange({ ...form, workspace: e.target.value })}
        >
          {workspaces.workspaces.map((w) => (
            <option key={w.root} value={w.root}>
              {w.name} ({w.root})
            </option>
          ))}
        </select>
        <label className="label" htmlFor="new-task-run-as">
          Run as
        </label>
        <select
          id="new-task-run-as"
          value={form.runAs}
          disabled={starting}
          onChange={(e) => onChange({ ...form, runAs: e.target.value })}
        >
          {runAs.map((o) => (
            <option key={o.id} value={o.id}>
              {o.label}
            </option>
          ))}
        </select>
        <label className="label" htmlFor="new-task-name">
          Name (optional)
        </label>
        <input
          id="new-task-name"
          type="text"
          value={form.name}
          disabled={starting}
          onChange={(e) => onChange({ ...form, name: e.target.value })}
        />
        <label className="label" htmlFor="new-task-text">
          Request
        </label>
        <textarea
          id="new-task-text"
          value={form.text}
          disabled={starting}
          rows={3}
          onChange={(e) => onChange({ ...form, text: e.target.value })}
        />
        <button type="submit" disabled={!canStart(form, starting, lost)}>
          {starting ? STARTING : "Start"}
        </button>
      </form>
    );
  }
  return (
    <section className="new-task" aria-label="New task">
      <h2>New task</h2>
      {body}
      {notice !== null && <StartNoticeView notice={notice} />}
    </section>
  );
}

// StartNoticeView shows a start's notice. niwa's detail is a text child,
// which React escapes.
export function StartNoticeView({ notice }: { notice: StartNotice }) {
  switch (notice.kind) {
    case "started":
      return (
        <p className="notice sent" role="status">
          Started. The task shows in the list in a moment.
        </p>
      );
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
    case "not-sent":
      return (
        <p className="notice" role="alert">
          bunki didn't start this task.
        </p>
      );
  }
}
