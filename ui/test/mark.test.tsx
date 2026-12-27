// A session's state is drawn as a shape and its word (src/Mark.tsx). These
// tests hold what the drawing promises: nine states whose shapes differ
// without colour, but for gone and refused, which share the design's m-gone,
// and are the visual design's, a word a screen reader hears once, no
// inline style, and the stylesheet's side of it, where each shape takes its
// state's token on the surface it sits on and the Working arc stops, still
// drawn, under reduced motion. A need's two stop marks (StopMark, stopped on
// this and not stopped on this) join them: all eleven drawings differ, but for gone
// and refused. The tests run from ui/, as scripts/test.mjs starts them.
import { strict as assert } from "node:assert";
import { readFileSync } from "node:fs";
import { test } from "node:test";
import { renderToStaticMarkup } from "react-dom/server";
import { checkContrast, readStylesheet, type ContrastConfig, type CssNode } from "../scripts/css.mjs";
import { Conversation } from "../src/Conversation";
import { Mark, StopMark, stopMarks, type StopValue, type WaitMarkValue } from "../src/Mark";
import { TaskList } from "../src/TaskList";
import type { Mark as MarkValue, TaskEntry, TaskList as TaskListDoc } from "../src/types";
import type { SessionWait, SessionWaits } from "../src/waits";
import { answeredRail } from "./railfor";

function entry(id: string, mark: MarkValue, over: Partial<TaskEntry> = {}): TaskEntry {
  return { id, name: id, created: null, agent: "claude", workspace_root: "/ws", mark, ...over };
}

// The nine states a session is drawn in, each with the class, the word and
// the design's symbol it should show. The refused one keeps the mark value
// the core still reports for it, your_turn. Gone is a session niwa says no
// longer exists; it shares m-gone with the refused one, whose reason says
// the same thing. Waiting is the gold diamond with
// an exclamation mark knocked out, the design's symbol for a session asking
// the person something. Waiting, the ring with a clock hand, is drawn from a
// stopped session's wait rather than its mark value: the session is at its
// turn, armed on something that isn't the person. Unarmed, the danger
// triangle, is drawn from a wait too: the session isn't interactive and
// stopped with nothing that will wake it.
const states: { state: string; task: TaskEntry; className: string; word: string; symbol: string; wait?: WaitMarkValue }[] = [
  { state: "working", task: entry("row-a", "working"), className: "mark-working", word: "Working", symbol: "m-working" },
  { state: "your turn", task: entry("row-b", "your_turn"), className: "mark-your-turn", word: "Your turn", symbol: "m-you" },
  { state: "not running", task: entry("row-c", "not_running"), className: "mark-not-running", word: "Not running", symbol: "m-off" },
  { state: "unknown", task: entry("row-d", "unknown"), className: "mark-unknown", word: "Unknown", symbol: "m-unknown" },
  {
    state: "refused",
    task: entry("row-e", "your_turn", { can_message: false, message_reason: "instance-gone" }),
    className: "mark-refused",
    word: "Instance gone",
    symbol: "m-gone",
  },
  { state: "waiting", task: entry("row-f", "waiting"), className: "mark-asks", word: "Waiting on you", symbol: "m-perm" },
  { state: "gone", task: entry("row-g", "gone"), className: "mark-gone", word: "Session gone", symbol: "m-gone" },
  { state: "wait", task: entry("row-h", "your_turn"), className: "mark-wait", word: "Waiting", symbol: "m-wait", wait: "wait" },
  { state: "unarmed", task: entry("row-i", "your_turn"), className: "mark-unarmed", word: "Unarmed", symbol: "m-unarmed", wait: "unarmed" },
];

// waitOf is what a state's wait says, for the row and the header.
function waitOf(s: (typeof states)[number]): SessionWait | undefined {
  return s.wait === undefined ? undefined : { kind: "other", mark: s.wait, line: "Waiting on checks: build" };
}

// waits holds each state's wait, for the rail.
const waits: SessionWaits = new Map(states.flatMap((s): [string, SessionWait][] => {
  const w = waitOf(s);
  return w === undefined ? [] : [[s.task.id, w]];
}));

// SHARED is the one pair of states allowed to draw the same shape: both say
// the session can't be resumed, and the word tells them apart.
const SHARED = "refused and gone";

const list: TaskListDoc = { schema: "bunki.task-list/v1", mode: "listing", problems: [], tasks: states.map((s) => s.task) };
const noop = () => {};

interface Drawn {
  className: string;
  svg: string; // the svg element's own attributes
  shape: string; // what the svg holds
  word: string;
}

// drawn reads the one mark in html: a span.mark holding an svg and then the
// word, and nothing else.
function drawn(html: string): Drawn {
  // A rail row's mark is compact: the same shape and word, the word kept
  // out of sight.
  const all = [
    ...html.matchAll(
      /<span class="mark (?:compact )?(mark-[a-z-]+)"><svg ([^>]*)>(.*?)<\/svg><span class="mark-word"(?: id="[^"]*")?>([^<]*)<\/span><\/span>/g,
    ),
  ];
  assert.equal(all.length, 1, `expected one mark, a shape followed by its word, in: ${html}`);
  const m = all[0] as RegExpMatchArray;
  return { className: m[1] ?? "", svg: m[2] ?? "", shape: m[3] ?? "", word: (m[4] ?? "").replace("&#x27;", "'") };
}

// rows splits the list's markup into each session's button.
function rows(html: string): Map<string, string> {
  const out = new Map<string, string>();
  for (const m of html.matchAll(/<button[^>]*>.*?<\/button>/g)) {
    const name = /class="task-name">([^<]*)</.exec(m[0])?.[1];
    if (name !== undefined) {
      out.set(name, m[0]);
    }
  }
  return out;
}

function header(task: TaskEntry, wait?: SessionWait): string {
  const gone = task.can_message === false ? { gone: task.message_reason ?? "" } : {};
  const html = renderToStaticMarkup(<Conversation name="title" mark={task.mark} {...gone} wait={wait} conversation={null} state="loading" />);
  return /<header[^>]*>.*<\/header>/.exec(html)?.[0] ?? "";
}

// geometry is a drawing with its class and colour attributes taken out, so
// two states that differ only by colour compare equal.
function geometry(shape: string): string {
  return shape.replace(/\s(class|fill|stroke|opacity)="[^"]*"/g, "");
}

// sameDrawing names each pair of states whose drawings are equal, but for
// the one pair SHARED allows.
function sameDrawing(shapes: [string, string][]): string[] {
  const same: string[] = [];
  shapes.forEach(([a, x], i) => {
    for (const [b, y] of shapes.slice(i + 1)) {
      if (geometry(x) === geometry(y) && `${a} and ${b}` !== SHARED) {
        same.push(`${a} and ${b}`);
      }
    }
  });
  return same;
}

const GEOMETRY = ["d", "cx", "cy", "r", "stroke-width", "stroke-dasharray", "stroke-linecap", "stroke-linejoin"];

// parts lists a drawing's circles and paths with the attributes that place
// and shape them, in order.
function parts(shape: string): string[] {
  return [...shape.matchAll(/<(circle|path|rect|line|polygon|ellipse)\b([^>]*?)\/?>/g)].map((m) => {
    const attrs = new Map([...(m[2] ?? "").matchAll(/([a-z-]+)="([^"]*)"/g)].map((a) => [a[1] ?? "", a[2] ?? ""]));
    return `${m[1]} ${GEOMETRY.filter((name) => attrs.has(name)).map((name) => `${name}=${attrs.get(name)}`).join(" ")}`;
  });
}

// spoken is what assistive technology reads from html: its text outside
// anything hidden from it, and each label put on an element.
function spoken(html: string): string {
  const shown = html.replace(/<svg[^>]*aria-hidden="true"[^>]*>.*?<\/svg>/g, " ");
  const labels = [...shown.matchAll(/\s(?:aria-label|title|alt)="([^"]*)"/g)].map((m) => m[1] ?? "");
  return [shown.replace(/<title>.*?<\/title>/g, (t) => ` ${t.replace(/<[^>]*>/g, "")} `).replace(/<[^>]*>/g, " "), ...labels].join(" ").replace(/&#x27;/g, "'");
}

function times(text: string, word: string): number {
  return text.split(word).length - 1;
}

test("each state shows its shape followed by its word, in the rail's rows and in the conversation's header", () => {
  const b = rows(renderToStaticMarkup(<TaskList list={list} rail={answeredRail(list)} waits={waits} selected={null} failed={false} onSelect={noop} />));
  for (const s of states) {
    const row = drawn(b.get(s.task.name) ?? "");
    assert.equal(row.className, s.className, `${s.state}, in its row`);
    assert.equal(row.word, s.word, `${s.state}, in its row`);
    const head = drawn(header(s.task, waitOf(s)));
    assert.equal(head.className, s.className, `${s.state}, in the header`);
    assert.equal(head.word, s.word, `${s.state}, in the header`);
    assert.equal(head.shape, row.shape, `${s.state} is drawn the same in both places`);
  }
});

test("the nine shapes differ with their classes and colours taken away, but for gone and refused", () => {
  const shapes = states.map((s): [string, string] => [s.state, drawn(renderToStaticMarkup(<Mark task={s.task} wait={s.wait} />)).shape]);
  assert.deepEqual(sameDrawing(shapes), []);
  for (const [state, shape] of shapes) {
    assert.notEqual(geometry(shape), "", `${state} draws nothing`);
  }
  const shape = (state: string) => geometry(shapes.find(([s]) => s === state)?.[1] ?? "");
  assert.equal(shape("gone"), shape("refused"), "gone and refused share m-gone");
});

test("one state's drawing copied onto another is caught, whatever its class and colour", () => {
  const shapes = states.map((s): [string, string] => [s.state, drawn(renderToStaticMarkup(<Mark task={s.task} wait={s.wait} />)).shape]);
  const [, hollow] = shapes[2] as [string, string];
  const copied = shapes.map(([state, shape]): [string, string] =>
    state === "unknown" ? [state, hollow.replace('fill="none"', 'fill="none" class="other"').replace("currentColor", "red")] : [state, shape],
  );
  assert.deepEqual(sameDrawing(copied), ["not running and unknown"]);
  // Gone matching any state but refused is caught too.
  for (const [target] of shapes.filter(([state]) => state !== "gone" && state !== "refused")) {
    const [, slashed] = shapes.find(([state]) => state === "gone") as [string, string];
    const onto = shapes.map(([state, shape]): [string, string] => [state, state === target ? slashed : shape]);
    const caught = sameDrawing(onto);
    assert.ok(caught.includes(`${target} and gone`) || caught.includes(`gone and ${target}`), `${target}: ${caught.join(", ")}`);
  }
});

test("each shape is the visual design's symbol for its state", () => {
  const design = readFileSync("../docs/wireframes/visual-design/index.html", "utf8");
  const symbols = new Map([...design.matchAll(/<symbol id="(m-[a-z]+)"[^>]*>(.*?)<\/symbol>/g)].map((m) => [m[1] ?? "", m[2] ?? ""]));
  for (const s of states) {
    const symbol = symbols.get(s.symbol);
    assert.ok(symbol !== undefined, `the design has no ${s.symbol} symbol`);
    const want = parts(symbol);
    assert.ok(want.length > 0, `the design's ${s.symbol} symbol wasn't read`);
    assert.deepEqual(parts(drawn(renderToStaticMarkup(<Mark task={s.task} wait={s.wait} />)).shape), want, s.state);
  }
});

test("the Working arc is in a group of its own and the ring is outside it", () => {
  const { shape } = drawn(renderToStaticMarkup(<Mark task={entry("w", "working")} />));
  const arc = /<g class="mark-arc">(.*?)<\/g>/.exec(shape);
  assert.ok(arc !== null, shape);
  assert.match(arc[1] ?? "", /^<path [^>]*><\/path>$/, "the group holds the arc alone");
  assert.match(shape.replace(arc[0], ""), /^<circle class="mark-ring" [^>]*><\/circle>$/, "the ring sits outside the group");
  for (const s of states.slice(1)) {
    assert.ok(!drawn(renderToStaticMarkup(<Mark task={s.task} wait={s.wait} />)).shape.includes("mark-arc"), `${s.state} has a turning part`);
  }
});

test("each shape is 14 pixels square and hidden from assistive technology", () => {
  for (const s of states) {
    const { svg } = drawn(renderToStaticMarkup(<Mark task={s.task} wait={s.wait} />));
    const attrs = new Map([...svg.matchAll(/([a-zA-Z-]+)="([^"]*)"/g)].map((a) => [a[1] ?? "", a[2] ?? ""]));
    for (const [name, want] of [
      ["width", "14"],
      ["height", "14"],
      ["viewBox", "0 0 16 16"],
      ["aria-hidden", "true"],
      ["focusable", "false"],
    ] as const) {
      assert.equal(attrs.get(name), want, `${s.state}: the svg's ${name}`);
    }
  }
});

test("a row's and the header's accessible text holds the state's word exactly once", () => {
  const b = rows(renderToStaticMarkup(<TaskList list={list} rail={answeredRail(list)} waits={waits} selected={null} failed={false} onSelect={noop} />));
  for (const s of states) {
    // A wait's line is heard too, and says "Waiting on" itself: the mark's
    // word is counted without it.
    const unlined = (text: string) => text.replace(waitOf(s)?.line ?? "\0", " ");
    assert.equal(times(unlined(spoken(b.get(s.task.name) ?? "")), s.word), 1, `${s.state}, in its row`);
    assert.equal(times(unlined(spoken(header(s.task, waitOf(s)))), s.word), 1, `${s.state}, in the header`);
  }
  // The count sees a word that only the hidden shape holds, and one said twice.
  assert.equal(times(spoken('<span class="mark"><svg aria-hidden="true"><title>Working</title></svg></span>'), "Working"), 0);
  assert.equal(times(spoken('<span class="mark"><svg><title>Working</title></svg><span>Working</span></span>'), "Working"), 2);
  assert.equal(times(spoken('<span class="mark" aria-label="Working"><span>Working</span></span>'), "Working"), 2);
});

test("a session that can't take messages shows the dashed circle with a slash and its reason's word, never the diamond", () => {
  const diamond = drawn(renderToStaticMarkup(<Mark task={entry("y", "your_turn")} />)).shape;
  const slashed = drawn(renderToStaticMarkup(<Mark task={(states[4] as (typeof states)[number]).task} />)).shape;
  for (const [reason, word] of [
    ["instance-gone", "Instance gone"],
    ["job-entry-gone", "Session gone"],
    ["transcript-gone", "Record gone"],
    ["unknown-target", "Unknown to niwa"],
    ["some-later-reason", "Can't take messages"],
    ["", "Can't take messages"],
    // A reason that is a name every object has still reads as no word of its own.
    ["toString", "Can't take messages"],
  ] as const) {
    for (const mark of ["your_turn", "waiting", "working", "not_running", "unknown"] as const) {
      const d = drawn(renderToStaticMarkup(<Mark task={entry("g", mark, { can_message: false, message_reason: reason })} />));
      assert.equal(d.word, word, `${reason} on ${mark}`);
      assert.equal(d.className, "mark-refused", `${reason} on ${mark}`);
      assert.equal(d.shape, slashed, `${reason} on ${mark}`);
      assert.notEqual(d.shape, diamond);
    }
  }
  // A gone session reads Session gone whatever niwa refused it with.
  const gone = drawn(renderToStaticMarkup(<Mark task={entry("g", "gone", { can_message: false, message_reason: "instance-gone" })} />));
  assert.equal(gone.className, "mark-gone");
  assert.equal(gone.word, "Session gone");
  // No reason at all still counts as refused; can_message true or absent doesn't.
  assert.equal(drawn(renderToStaticMarkup(<Mark task={entry("g", "your_turn", { can_message: false })} />)).word, "Can't take messages");
  assert.equal(drawn(renderToStaticMarkup(<Mark task={entry("g", "your_turn", { can_message: true, message_reason: "instance-gone" })} />)).word, "Your turn");
});

test("a mark value the page doesn't know draws the Unknown shape and word", () => {
  const unknown = drawn(renderToStaticMarkup(<Mark task={entry("u", "unknown")} />));
  for (const value of ["thinking", "", "toString", "constructor"]) {
    assert.deepEqual(drawn(renderToStaticMarkup(<Mark task={entry("o", value as MarkValue)} />)), unknown, value);
  }
});

test("while the connection is lost every row draws the Unknown shape and word, a refused session's included", () => {
  const unknown = drawn(renderToStaticMarkup(<Mark task={entry("u", "unknown")} />));
  const b = rows(renderToStaticMarkup(<TaskList list={list} rail={answeredRail(list, { lost: true })} selected={null} failed={false} lost onSelect={noop} />));
  assert.equal(b.size, states.length);
  for (const s of states) {
    assert.deepEqual(drawn(b.get(s.task.name) ?? ""), unknown, s.state);
  }
});

test("no mark carries a style attribute", () => {
  const html =
    renderToStaticMarkup(<TaskList list={list} rail={answeredRail(list)} waits={waits} selected="row-a" failed={false} onSelect={noop} />) + states.map((s) => header(s.task, waitOf(s))).join("");
  // Each state's row and header, and the band's: the Waiting session's tree
  // heading and its wait, and the three at their turn under Turn ended.
  assert.equal(times(html, '<span class="mark '), states.length * 2 + 5);
  assert.deepEqual(html.match(/\sstyle=/g) ?? [], []);
});

const STYLES = "src/styles.css";
const sheet = readStylesheet(readFileSync(STYLES, "utf8"), STYLES);
type Rule = Extract<CssNode, { type: "rule" }>;
const rules = sheet.filter((n): n is Rule => n.type === "rule");

// value is what the rules for exactly this selector, outside any @media
// unless one is named, give a property.
function value(selector: string, property: string, media: string | null = null): string | undefined {
  return rules
    .filter((r) => r.media === media && r.selectors.includes(selector))
    .flatMap((r) => r.declarations)
    .filter((d) => d.property === property)
    .at(-1)?.value;
}

// The token each state's shape takes on the main area and on the rail.
const colours: Record<string, [string, string]> = {
  "mark-working": ["--working", "--rail-working"],
  "mark-your-turn": ["--waiting-mark", "--rail-waiting"],
  "mark-asks": ["--waiting-mark", "--rail-waiting"],
  "mark-not-running": ["--off", "--rail-off"],
  "mark-unknown": ["--off", "--rail-off"],
  "mark-refused": ["--off", "--rail-off"],
  "mark-gone": ["--off", "--rail-off"],
  "mark-wait": ["--idle", "--rail-idle"],
  "mark-unarmed": ["--danger", "--rail-danger"],
};

test("each shape takes its state's token on the main area and the rail's variant on the rail", () => {
  for (const s of states) {
    const [main, rail] = colours[s.className] ?? ["", ""];
    assert.equal(value(`.${s.className} .mark-shape`, "color"), `var(${main})`, s.state);
    assert.equal(value(`.tasks .${s.className} .mark-shape`, "color"), `var(${rail})`, `${s.state}, on the rail`);
  }
  // The word keeps a text colour: the mark tokens are held to 3:1 only.
  assert.equal(value(".mark", "color"), "var(--ink-3)");
  assert.equal(value(".tasks .mark", "color"), "var(--rail-ink-2)");
});

test("the parts knocked out of the Waiting diamond take the surface the mark sits on", () => {
  assert.equal(value(".mark-knock", "fill"), "var(--canvas)", "in the header, on the canvas");
  assert.equal(value(".tasks .mark-knock", "fill"), "var(--rail)", "in a row on the rail");
  assert.equal(value(".tasks .task.selected .mark-knock", "fill"), "var(--rail-selected)", "in the selected row");
  // Only Waiting has knocked-out parts.
  for (const s of states) {
    const { shape } = drawn(renderToStaticMarkup(<Mark task={s.task} wait={s.wait} />));
    assert.equal(shape.includes("mark-knock"), s.state === "waiting", s.state);
  }
});

test("contrast.json holds every mark colour as a mark pair on each surface it is drawn on", () => {
  const config = JSON.parse(readFileSync("contrast.json", "utf8")) as ContrastConfig;
  const has = (fg: string, bg: string, kind: string) => config.pairs.some((p) => p.fg === fg && p.bg === bg && p.kind === kind);
  for (const [main, rail] of Object.values(colours)) {
    for (const bg of ["--surface", "--canvas"]) {
      assert.ok(has(main, bg, "mark"), `${main} on ${bg} isn't a mark pair`);
    }
    for (const bg of ["--rail", "--rail-selected"]) {
      assert.ok(has(rail, bg, "mark"), `${rail} on ${bg} isn't a mark pair`);
    }
  }
  for (const bg of ["--surface", "--canvas"]) {
    assert.ok(has("--ink-3", bg, "text"), `the word's --ink-3 on ${bg} isn't a text pair`);
  }
  for (const bg of ["--rail", "--rail-selected"]) {
    assert.ok(has("--rail-ink-2", bg, "text"), `the word's --rail-ink-2 on ${bg} isn't a text pair`);
  }

  // A mark token lowered under 3:1 fails the check, naming the pair and the mode.
  const tokens = readFileSync("src/tokens.css", "utf8");
  assert.deepEqual(checkContrast(tokens, config, "src/tokens.css").failures, []);
  const lowered = tokens.replace("--rail-off: #A3AEC8;", "--rail-off: #4A5A86;");
  assert.notEqual(lowered, tokens);
  const failures = checkContrast(lowered, config, "src/tokens.css").failures;
  assert.ok(failures.some((f) => f.startsWith("light: --rail-off on --rail is ") && f.endsWith("too low")), failures.join("\n"));
});

test("the Working arc turns, the ring doesn't, and under reduced motion the arc stops and stays drawn", () => {
  const animation = value(".mark-arc", "animation") ?? "";
  const name = animation.split(" ")[0] ?? "";
  assert.ok(sheet.some((n) => n.type === "keyframes" && n.name === name), `.mark-arc's animation "${animation}" names no @keyframes of the sheet`);
  assert.match(animation, /\binfinite\b/);
  assert.equal(value(".mark-arc", "animation", "(prefers-reduced-motion: reduce)"), "none");

  // Nothing else of a mark moves, and no rule hides any part of one, in any
  // @media: the design's own page hides its arc under reduced motion.
  for (const r of rules) {
    for (const selector of r.selectors.filter((s) => /\.mark\b/.test(s))) {
      for (const d of r.declarations) {
        const where = `${STYLES}:${d.line}: ${selector}`;
        assert.ok(!["display", "visibility", "opacity", "content-visibility"].includes(d.property), `${where} sets ${d.property}`);
        if (d.property.startsWith("animation") || d.property === "transition") {
          assert.equal(selector, ".mark-arc", `${where} moves something other than the arc`);
        }
      }
    }
  }
});

// The two need marks, drawn by StopMark from the stopMarks table: whether a
// need's raiser is stopped on it.
const stops: { stop: StopValue; className: string; word: string; symbol: string }[] = [
  { stop: "holding", className: "mark-holding", word: "Session is stopped on this", symbol: "m-holding" },
  { stop: "not_holding", className: "mark-not-holding", word: "Session isn't stopped on this", symbol: "m-notholding" },
];

function stopDrawn(stop: StopValue): Drawn {
  return drawn(renderToStaticMarkup(<StopMark stop={stop} />));
}

test("the eleven drawings, the nine states' and the two need marks', all differ, but for gone and refused", () => {
  const shapes: [string, string][] = [
    ...states.map((s): [string, string] => [s.state, drawn(renderToStaticMarkup(<Mark task={s.task} wait={s.wait} />)).shape]),
    ...stops.map((s): [string, string] => [s.word, stopDrawn(s.stop).shape]),
  ];
  assert.equal(shapes.length, 11);
  assert.deepEqual(sameDrawing(shapes), []);
  // A need mark copied onto a state is caught.
  const copied = shapes.map(([name, shape]): [string, string] => [name, name === "your turn" ? (shapes[9] as [string, string])[1] : shape]);
  assert.deepEqual(sameDrawing(copied), ["your turn and Session is stopped on this"]);
});

test("a need mark is a shape followed by its word, the visual design's symbol, 14 pixels square and hidden, its word heard once", () => {
  const design = readFileSync("../docs/wireframes/visual-design/index.html", "utf8");
  const symbols = new Map([...design.matchAll(/<symbol id="(m-[a-z]+)"[^>]*>(.*?)<\/symbol>/g)].map((m) => [m[1] ?? "", m[2] ?? ""]));
  for (const s of stops) {
    const d = stopDrawn(s.stop);
    assert.equal(d.className, s.className);
    assert.equal(d.word, s.word);
    assert.equal(stopMarks[s.stop].word, s.word);
    const symbol = symbols.get(s.symbol);
    assert.ok(symbol !== undefined, `the design has no ${s.symbol} symbol`);
    assert.deepEqual(parts(d.shape), parts(symbol), s.word);
    assert.ok(design.includes(`<use href="#${s.symbol}"/></svg><b>${s.word}</b>`), `the design's legend shows ${s.word}`);
    const attrs = new Map([...d.svg.matchAll(/([a-zA-Z-]+)="([^"]*)"/g)].map((a) => [a[1] ?? "", a[2] ?? ""]));
    assert.equal(attrs.get("width"), "14");
    assert.equal(attrs.get("aria-hidden"), "true");
    assert.equal(times(spoken(renderToStaticMarkup(<StopMark stop={s.stop} />)), s.word), 1);
  }
  assert.equal(renderToStaticMarkup(<StopMark stop="none" />), "", "no mark when the read can't tell");
  assert.ok(stopDrawn("holding").shape.includes("mark-knock"), "holding has its bars knocked out");
});

test("the need marks are gold, on the main area and on a need in the band, where the knocked-out bars take the need's tint", () => {
  for (const s of stops) {
    assert.equal(value(`.${s.className} .mark-shape`, "color"), "var(--waiting-mark)", s.word);
    assert.equal(value(`.tasks .band-need .${s.className} .mark-shape`, "color"), "var(--rail-waiting)", `${s.word}, in the band`);
  }
  assert.equal(value(".tasks .band-need .mark-knock", "fill"), "var(--rail-waiting-tint)");
  const config = JSON.parse(readFileSync("contrast.json", "utf8")) as ContrastConfig;
  const has = (fg: string, bg: string) => config.pairs.some((p) => p.fg === fg && p.bg === bg && p.kind === "mark");
  for (const bg of ["--canvas", "--surface"]) {
    assert.ok(has("--waiting-mark", bg), `--waiting-mark on ${bg}`);
  }
  assert.ok(has("--rail-waiting", "--rail-waiting-tint"), "--rail-waiting on the band need's tint");
});
