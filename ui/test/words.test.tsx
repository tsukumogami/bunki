// The page says "session" wherever a person reads or hears a word for one
// unit of work. Two checks hold that, each with planted violations so a check
// that stops catching things fails too:
//
//   - every view, rendered from fixtures, has no "task" in its text or in an
//     attribute a screen reader speaks
//   - no file under src/ has "task" in JSX text or in a string a person could
//     read, so a sentence shown only after a click, and a component added
//     later, are covered without a fixture
//
// The second check also looks for "refresh", which no control is called.
//
// The names that aren't read keep the word: file and component names, class
// names, ids, the /api/tasks routes, the bunki.task-list/v1 schema, and the
// new-session box's mode value. One phrase a person reads keeps it too: the
// wait line "Waiting on a background task", koto's word for what a session
// waits on, and only as that whole phrase.
import { strict as assert } from "node:assert";
import { readdirSync, readFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { test } from "node:test";
import { fileURLToPath } from "node:url";
import type { ReactElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import ts from "typescript";
import { App } from "../src/App";
import { Conversation } from "../src/Conversation";
import { NoticeView } from "../src/MessageBox";
import { NewTaskView, PLAIN, StartNoticeView } from "../src/NewTask";
import { TaskList } from "../src/TaskList";
import { WAIT_TASK } from "../src/waits";
import { Overview } from "./homeview";
import { railFor } from "./railfor";
import { empty, form, list, noFetch, noop, views, workspaces } from "./views";

const WORD = /task/i;

// BACKGROUND_TASK is the one phrase a person may read "task" in, as a whole
// phrase: one that goes on into another word isn't it.
const BACKGROUND_TASK = /Waiting on a background task(?![\w-])/g;

// unexcused is text with each whole "Waiting on a background task" taken out.
function unexcused(text: string): string {
  return text.replace(BACKGROUND_TASK, " ");
}

// SPOKEN are the attributes whose value a screen reader speaks or a person
// sees.
const SPOKEN = ["aria-label", "aria-description", "aria-placeholder", "aria-roledescription", "aria-valuetext", "placeholder", "title", "alt"];

// readWords is what a person reads or hears in html: the text between the
// tags and the value of each spoken attribute.
function readWords(html: string): string[] {
  const words = [html.replace(/<[^>]*>/g, " ")];
  for (const name of SPOKEN) {
    for (const m of html.matchAll(new RegExp(`\\s${name}="([^"]*)"`, "g"))) {
      words.push(m[1] ?? "");
    }
  }
  return words;
}

// inWords are the pieces of html's words that hold the word, but for the
// background task phrase.
function inWords(html: string): string[] {
  return readWords(html).filter((w) => WORD.test(unexcused(w)));
}

test("no view says \"task\" in its text or in an attribute a screen reader speaks", () => {
  for (const [name, view] of views) {
    const html = renderToStaticMarkup(view);
    assert.deepEqual(inWords(html), [], `${name}: ${html}`);
  }
});

test("\"Waiting on a background task\" is rendered, and is the only \"task\" a person reads", () => {
  for (const [name, view] of views.filter(([n]) => n.includes("background task") || n.includes("whole wait"))) {
    const html = renderToStaticMarkup(view);
    assert.ok(html.includes(WAIT_TASK), `${name} draws the line: ${html}`);
    assert.deepEqual(inWords(html), [], name);
  }
  assert.ok(sourceFiles(src).some((f) => readFileSync(f, "utf8").includes(`"${WAIT_TASK}"`)), "the line is a string in src/");
});

test("the views say \"session\" where they name one", () => {
  const said = (view: ReactElement) => readWords(renderToStaticMarkup(view)).join("\n");
  assert.match(said(<TaskList list={empty} rail={railFor(empty)} selected={null} failed={false} onSelect={noop} />), /No sessions yet\./);
  assert.match(said(<TaskList list={empty} rail={railFor(empty)} selected={null} failed={false} onSelect={noop} />), /\nSessions(\n|$)/);
  assert.match(said(<TaskList list={null} rail={railFor(null)} selected={null} failed={false} onSelect={noop} />), /Loading sessions\.\.\./);
  assert.match(said(<Conversation name="x" conversation={null} state="gone" />), /This session is no longer listed\./);
  assert.match(said(<Conversation name="x" conversation={null} state="shown" presenceFailed />), /this session may be treated as unattended/);
  assert.match(renderToStaticMarkup(<NoticeView notice={{ kind: "held", waits: false }} />), /The session is still working/);
  assert.match(said(<StartNoticeView notice={{ kind: "started" }} />), /The session shows in the list/);
  const box = said(<NewTaskView workspaces={workspaces("ready")} runAs={[PLAIN]} form={form} starting={false} notice={null} onChange={noop} onSubmit={noop} />);
  assert.equal(box.split("New session").length - 1, 2, "the box's heading and its spoken name");
  // Overview and the page around it: with no session it says so and offers one.
  const none = said(<Overview list={empty} rail={railFor(empty)} onSelect={noop} onNew={noop} />);
  assert.match(none, /No sessions yet\./);
  assert.match(none, /New session/);
  assert.match(said(<Overview list={list} rail={railFor(list)} onSelect={noop} />), /In progress/);
  // The page before its first read draws the top bar, the rail's button and the
  // form, hidden but in the markup: none says the word.
  const page = said(<App fetchFn={noFetch} />);
  assert.equal(page.split("New session").length - 1, 3, "the rail's button, the form's heading and its spoken name");
  assert.match(page, /bunki, home/);
});

test("a planted \"task\" in a view's text or in a spoken attribute is caught", () => {
  const plants: [string, ReactElement][] = [
    ["text", <p>One task is running.</p>],
    ["upper case", <h2>TASKS</h2>],
    ["inside a word", <p>Multitasking</p>],
    ["aria-label", <nav aria-label="Tasks" />],
    ["placeholder", <input placeholder="Name the task" />],
    ["title", <button title="Start a task">Start</button>],
    ["alt", <img alt="A task" />],
    ["text beside the background task line", <p>Waiting on a background task. One task is running.</p>],
    ["the background task line going on into another word", <p>Waiting on a background tasks</p>],
    ["the background task line in a label", <button aria-label="Waiting on a background task-list">Open</button>],
    ["a value passed in", <TaskList list={{ ...empty, problems: [{ subject: "niwa", error: "no task" }] }} rail={railFor(empty)} selected={null} failed={false} onSelect={noop} />],
  ];
  for (const [name, view] of plants) {
    assert.notDeepEqual(inWords(renderToStaticMarkup(view)), [], `the ${name} plant wasn't caught`);
  }
  // What isn't read is left alone.
  const clean = <nav className="task-list" id="new-task" data-task="1"><button className="task selected">fix-report</button></nav>;
  assert.deepEqual(inWords(renderToStaticMarkup(clean)), []);
});

// WIRE are the names inside a string that the page sends or matches and no
// person reads.
const WIRE = ["bunki.task-list/v1", "/api/tasks"];

// UNREAD are the attributes whose value is a name for the stylesheet or the
// page's own wiring, never read out.
const UNREAD = new Set(["className", "id", "htmlFor", "key"]);

// scan lists the places in one source file where a person could read the
// word: JSX text and every string that isn't an import path, a type, a class
// name or id, or a wire name. The mode value "task" is excused as a whole
// string outside JSX, and the background task line as a whole string.
// word is the word looked for, "task" unless another is given.
export function scan(fileName: string, text: string, word = WORD): string[] {
  const kind = fileName.endsWith(".tsx") ? ts.ScriptKind.TSX : ts.ScriptKind.TS;
  const sf = ts.createSourceFile(fileName, text, ts.ScriptTarget.Latest, true, kind);
  const found: string[] = [];
  const report = (node: ts.Node, what: string) => {
    const { line } = sf.getLineAndCharacterOfPosition(node.getStart(sf));
    found.push(`${fileName}:${line + 1}: ${what.trim()}`);
  };
  const inJsx = (node: ts.Node): "unread" | "read" | "none" => {
    for (let p: ts.Node | undefined = node.parent; p !== undefined; p = p.parent) {
      if (ts.isJsxAttribute(p)) {
        return UNREAD.has(p.name.getText(sf)) ? "unread" : "read";
      }
      if (ts.isJsxExpression(p) && !ts.isJsxAttribute(p.parent)) {
        return "read";
      }
      if (ts.isFunctionLike(p)) {
        return "none";
      }
    }
    return "none";
  };
  const visit = (node: ts.Node) => {
    if (ts.isJsxText(node)) {
      if (word.test(node.text)) {
        report(node, node.text);
      }
      return;
    }
    if (ts.isStringLiteralLike(node) || ts.isTemplateHead(node) || ts.isTemplateMiddle(node) || ts.isTemplateTail(node)) {
      const parent = node.parent;
      const where = inJsx(node);
      const skipped =
        ts.isImportDeclaration(parent) || ts.isExportDeclaration(parent) || ts.isLiteralTypeNode(parent) || where === "unread";
      let rest = node.text;
      for (const name of WIRE) {
        rest = rest.split(name).join(" ");
      }
      const modeValue = node.text === "task" && where === "none";
      // The background task line is excused as the whole string it is.
      const phrase = node.text === WAIT_TASK;
      if (!skipped && !modeValue && !phrase && word.test(rest)) {
        report(node, node.text);
      }
      return;
    }
    ts.forEachChild(node, visit);
  };
  visit(sf);
  return found;
}

const src = join(dirname(fileURLToPath(import.meta.url)), "..", "src");

function sourceFiles(dir: string): string[] {
  return readdirSync(dir, { withFileTypes: true }).flatMap((e) =>
    e.isDirectory() ? sourceFiles(join(dir, e.name)) : /\.(ts|tsx)$/.test(e.name) ? [join(dir, e.name)] : [],
  );
}

test("no source file has \"task\" where a person could read it", () => {
  const files = sourceFiles(src);
  // A scan that found no files would pass saying nothing.
  for (const name of ["App.tsx", "TaskList.tsx", "NewTask.tsx", "MessageBox.tsx", "Conversation.tsx", "api.ts"]) {
    assert.ok(files.includes(join(src, name)), `${name} wasn't scanned`);
  }
  assert.deepEqual(files.flatMap((f) => scan(f, readFileSync(f, "utf8"))), []);
});

test("no source file has \"refresh\" where a person could read it, since the window has no control of that name", () => {
  const files = sourceFiles(src);
  assert.ok(files.includes(join(src, "Chooser.tsx")), "Chooser.tsx wasn't scanned");
  assert.deepEqual(files.flatMap((f) => scan(f, readFileSync(f, "utf8"), /refresh/i)), []);
  const plants: [string, string][] = [
    ["sentence.ts", `export const NONE = "niwa lists no workspaces yet. Press Refresh.";`],
    ["text.tsx", `export const A = () => <p>Press Refresh to try again.</p>;`],
    ["label.tsx", `export const A = () => <button aria-label="Refresh" />;`],
  ];
  for (const [name, text] of plants) {
    assert.notDeepEqual(scan(`planted/${name}`, text, /refresh/i), [], `the ${name} plant wasn't caught`);
  }
});

test("the stylesheet puts no \"task\" on the page", () => {
  // Class selectors keep the word; text a rule's content adds would be read.
  const css = readFileSync(join(src, "styles.css"), "utf8");
  assert.deepEqual(css.match(/content\s*:[^;}]*task[^;}]*/gi) ?? [], []);
});

test("a planted \"task\" in a source file is caught where it could be read", () => {
  const plants: [string, string][] = [
    ["text.tsx", `export const A = () => <p>No tasks yet.</p>;`],
    ["label.tsx", `export const A = () => <nav aria-label="Tasks" />;`],
    ["title.tsx", `export const A = () => <button title={"Start a task"}>Start</button>;`],
    ["placeholder.tsx", `export const A = () => <input placeholder="Name the task" />;`],
    ["sentence.ts", `export const GONE = "This task is no longer listed.";`],
    ["upper.ts", `export const HEAD = "TASKS";`],
    ["template.ts", "export const line = (n: number) => `${n} tasks are running`;"],
    ["plain-template.ts", "export const line = `No tasks yet.`;"],
    ["labels.ts", `export const labels = { gone: "Task gone" };`],
    ["choice.tsx", `export const A = ({ n }: { n: number }) => <p>{n === 1 ? "task" : "tasks"}</p>;`],
    ["after-route.ts", `export const line = "/api/tasks answers each task";`],
    ["label-choice.tsx", `export const A = ({ on }: { on: boolean }) => <nav aria-label={on ? "task" : "none"} />;`],
    ["background-more.ts", `export const LINE = "Waiting on a background task list";`],
    ["background-other.ts", `export const LINE = "A background task";`],
    ["background-jsx.tsx", `export const A = () => <p>Waiting on a background task</p>;`],
  ];
  for (const [name, text] of plants) {
    assert.notDeepEqual(scan(`planted/${name}`, text), [], `the ${name} plant wasn't caught`);
  }
  const clean: [string, string][] = [
    ["names.tsx", `import { TaskList } from "./TaskList"; export const A = () => <TaskList className="task-list" id="new-task" />;`],
    ["class-choice.tsx", `export const A = ({ on }: { on: boolean }) => <button className={on ? "task selected" : "task"}>Open</button>;`],
    ["label-for.tsx", `export const A = () => <label htmlFor="new-task-name">Name (optional)</label>;`],
    ["routes.ts", "export const a = \"/api/tasks\"; export const b = (id: string) => `/api/tasks/${id}/held`; export const c = \"bunki.task-list/v1\";"],
    ["mode.ts", `export type Mode = "task" | "make-form"; export const first: Mode = "task"; export const isFirst = (m: Mode) => m === "task";`],
    ["handler.tsx", `export const A = ({ go }: { go: (m: string) => void }) => <button onClick={() => go("task")}>Back</button>;`],
    ["comment.ts", `// the selected task\nexport const a = 1;`],
    ["field.ts", `export const tasks = (list: { tasks: string[] }) => list.tasks;`],
  ];
  for (const [name, text] of clean) {
    assert.deepEqual(scan(`planted/${name}`, text), [], `the ${name} plant is a name nobody reads`);
  }
});
