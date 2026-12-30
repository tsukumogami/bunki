// Every button and row answers the pointer and a press: its fill changes
// under the pointer and again while it's pressed, in light and in dark, and
// nothing else about it does, so nothing moves or resizes. Only the
// controls named below, each with its reason, change a colour or a part of
// theirs as well, and none of that takes room. The views of
// views.tsx are rendered, every control on them is found, and the stylesheet
// is worked out on each at rest, under the pointer and pressed (cascade.ts).
// The colours a control then shows together have to be pairs of
// contrast.json, which npm run contrast holds to their floors.
//
// Two kinds answer in another way. A link in running text takes no fill, and
// its underline and colour answer instead. A row for what a session ran and a
// button in the conversation's header (head-button) are grey at rest, and their
// words or icon turn to the ink with the fill.
//
// The rail's selected row and a row whose call is open answer with fills of
// their own, so they still read as selected and as open.
//
// A second check reads src/ for the page's controls, so one that no view
// draws, or that isn't a button, a link or a summary, fails too.
//
// The same rendered views hold the two sizes the design fixes: a session's
// name in the list and conversation text, an agent's beside it included.
import { strict as assert } from "node:assert";
import { readdirSync, readFileSync } from "node:fs";
import { join } from "node:path";
import { test } from "node:test";
import type { ReactElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import ts from "typescript";
import { MACHINE, readTokens, resolveColours, type ContrastConfig } from "../scripts/css.mjs";
import { AgentText } from "../src/markdown";
import { SidePane } from "../src/SidePane";
import { all, isOff, readMarkup, readSheet, selects, type El, type Sheet, type State } from "./cascade";
import { views, type Place } from "./views";

const STYLES = "src/styles.css";
const TOKENS = "src/tokens.css";
const css = readFileSync(STYLES, "utf8");
const sheet = readSheet(css, STYLES);
const tokens = readTokens(readFileSync(TOKENS, "utf8"), TOKENS);
const colours = { light: resolveColours(tokens, "light", TOKENS), dark: resolveColours(tokens, "dark", TOKENS) };
const config = JSON.parse(readFileSync("contrast.json", "utf8")) as ContrastConfig;

// drawn is a view where the window draws it, so it takes its region's colours.
function drawn(view: ReactElement, place: Place = "main"): El {
  const inPlace =
    place === "page" ? (
      view
    ) : place === "rail" ? (
      <div className="layout">
        <aside className="column tasks">{view}</aside>
      </div>
    ) : place === "panel" ? (
      <div className="layout">{view}</div>
    ) : (
      <main className="column main sheet">{view}</main>
    );
  return readMarkup(renderToStaticMarkup(<body>{inPlace}</body>));
}

// A tree row folded over the selected session shows only after a click on its
// toggle, which static markup can't have, so its button is written out here.
const FOLDED = (
  <button type="button" className="task holds-selected">
    <span className="task-name">lead</span> <span className="task-folded">+1</span>
  </button>
);

// Send answer turns on only once something is chosen, which static markup
// can't do either.
const SENDABLE = (
  <div className="question-card">
    <div className="question-actions">
      <button type="button" className="question-send">
        Send answer
      </button>
    </div>
  </div>
);

const WRITTEN_OUT: [string, ReactElement, Place][] = [
  ["a folded row that hides the selected session", FOLDED, "rail"],
  ["a question with an answer chosen", SENDABLE, "main"],
];

const pages = [...views, ...WRITTEN_OUT].map(
  ([name, view, place]): [string, El] => [name, drawn(view, place)],
);

// controls are the things a person clicks: fields, which take typing and the
// system's own menus, aren't.
const ROLES = new Set(["button", "link", "tab", "option", "menuitem", "switch", "treeitem"]);
function controls(root: El): El[] {
  return all(root).filter((e) => ["button", "summary", "a"].includes(e.tag) || ROLES.has(e.attrs.get("role") ?? ""));
}

function describe(e: El): string {
  const up = e.parent !== null && e.classes.size === 0 ? `${describe(e.parent)} > ` : "";
  return `${up}${[e.tag, ...e.classes].join(".")}`;
}

// token is the token a value comes down to, following the page's own custom
// properties (--hover and --press, and the grounds the sheet gives what lies
// on it) up from e.
function token(on: Sheet, e: El, value: string, state: State | null): string {
  const name = /^var\((--[\w-]+)\)$/.exec(value)?.[1];
  if (name === undefined) {
    return value;
  }
  const next = on.inherited(e, name, state);
  if (next === undefined && colours.light.has(name)) {
    return name;
  }
  assert.ok(next !== undefined, `${name} has no value on ${describe(e)}`);
  return token(on, e, next, state);
}

// fill is the token of what shows behind e: its own background, or that of
// the nearest element around it that has one.
function fill(on: Sheet, e: El, state: State | null): string {
  for (let p: El | null = e; p !== null; p = p.parent) {
    const value = on.style(p, state).get("background");
    if (value !== undefined && value !== "none" && value !== "inherit") {
      return token(on, p, value, state);
    }
  }
  throw new Error(`nothing is behind ${describe(e)}`);
}

// What an answer may change: the fill, and the parts of a mark that are cut
// out of it.
const MAY_CHANGE = new Set(["background", "fill"]);
// The controls on the sheet drawn in grey that turn to the text's ink as well.
// Those around the sheet are in TO_INK; a branch's toggle and Tree and Flat have
// lists of their own below.
const TURNS_TO_INK = ["head-button", "call-row", "pane-tab", "message-copy"];

function inked(e: El, property: string, from: string | undefined, to: string | undefined): boolean {
  return TURNS_TO_INK.some((c) => e.classes.has(c)) && property === "color" && from === "var(--ink-2)" && to === "var(--ink)";
}
// What a link in running text may change. Neither takes room.
const LINK_MAY_CHANGE = new Set(["color", "text-decoration-thickness"]);
// The looks that go with the fill, each from and to the one colour: two around the
// sheet, and the words of the button that removes a session while it's held down.
// The workspace's name has only the fill.
const TO_INK = new Set(["rail-fold", "icon-item", "pane-button"]);
function goesWithFill(e: El, property: string, from: string | undefined, to: string | undefined): boolean {
  const has = (classes: Set<string>) => [...classes].some((c) => e.classes.has(c));
  return (
    (property === "color" && has(TO_INK) && from === "var(--rail-ink-2)" && to === "var(--rail-ink)") ||
    (property === "border-color" && has(new Set(["rail-new"])) && from === undefined && to === "var(--accent)") ||
    (property === "color" && has(new Set(["remove-danger"])) && from === "var(--on-danger)" && to === "var(--on-danger-press)")
  );
}
// The grey number of Waiting on you, chosen, turns to ink while that's pressed.
function numbered(e: El, part: El, property: string, from: string | undefined, to: string | undefined): boolean {
  const chosen = (e.classes.has("rail-waiting") && e.classes.has("selected")) || (e.classes.has("icon-item") && e.classes.has("current"));
  return chosen && part.classes.has("rail-count") && !part.classes.has("someone") && property === "color" && from === "var(--rail-ink-2)" && to === "var(--rail-ink)";
}
// A tree node's toggle appears under the pointer, and its arrow is then larger,
// in the middle of its button and in full ink, which takes no room either.
const TOGGLE_MAY_CHANGE = new Set([...MAY_CHANGE, "opacity", "--arrow", "justify-items", "color"]);
// The arrow lies over the end of the state's word, which goes out of sight on a
// row that has one.
const COVERED_MAY_CHANGE = new Set([...MAY_CHANGE, "opacity"]);
const isCovered = (part: El) => part.classes.has("state-word") && part.parent?.classes.has("task") === true && part.parent.parent?.classes.has("branch") === true;
// The word Stuck gets a lighter red on a selected row's fills, to stay readable.
const STUCK_MAY_CHANGE = new Set([...MAY_CHANGE, "color"]);
// Tree or Flat, whichever isn't chosen, answers the pointer with its word's ink.
const isView = (e: El) => e.classes.has("rail-view-part");
const VIEW_MAY_CHANGE = new Set([...MAY_CHANGE, "color"]);

function inRunningText(e: El): boolean {
  let p = e.parent;
  while (p !== null && !p.classes.has("markdown")) {
    p = p.parent;
  }
  return e.tag === "a" && p !== null;
}

// The name and the question of a card on the Waiting screen read as its words and
// answer nothing: they look the same under the pointer and pressed, and so do those
// of a card that stays for what came of an answer.
function isStill(e: El): boolean {
  let p = e.parent;
  while (p !== null && !p.classes.has("waiting-card") && !p.classes.has("answered-card")) {
    p = p.parent;
  }
  return p !== null && (e.classes.has("waiting-card-heading") || e.classes.has("ask-toggle"));
}

function hasPair(fg: string, bg: string, kind: "text" | "mark"): boolean {
  return config.pairs.some((p) => p.fg === fg && p.bg === bg && (p.kind === kind || (kind === "mark" && p.kind === "text")));
}

// problems is everything wrong with how one control answers.
function problems(on: Sheet, e: El): string[] {
  const out: string[] = [];
  const looks: [string, State][] = [
    ["under the pointer", { on: e, pressed: false }],
    ["pressed", { on: e, pressed: true }],
  ];
  const parts = [e, ...all(e)];
  const link = inRunningText(e);
  const mayChange = link ? LINK_MAY_CHANGE : e.classes.has("tree-toggle") ? TOGGLE_MAY_CHANGE : isView(e) ? VIEW_MAY_CHANGE : MAY_CHANGE;
  for (const [when, state] of looks) {
    for (const part of parts) {
      const rest = on.style(part);
      const now = on.style(part, state);
      for (const property of new Set([...rest.keys(), ...now.keys()])) {
        const stuck = e.classes.has("selected") && part.classes.has("state-word") && part.classes.has("mark-stuck");
        const may = stuck && STUCK_MAY_CHANGE.has(property) ? STUCK_MAY_CHANGE : isCovered(part) ? COVERED_MAY_CHANGE : mayChange;
        const [from, to] = [rest.get(property), now.get(property)];
        const allowed = may.has(property) || inked(part, property, from, to) || (part === e && goesWithFill(e, property, from, to)) || (state.pressed && numbered(e, part, property, from, to));
        if (from !== to && (isOff(e) || !allowed)) {
          out.push(`${when}, its ${property} goes from ${rest.get(property) ?? "unset"} to ${now.get(property) ?? "unset"}`);
        }
      }
    }
  }
  if (isOff(e)) {
    return out;
  }
  // One that answers nothing keeps its fill. What lies on that is checked below, as
  // for any other.
  const still = isStill(e);
  if (still) {
    for (const [when, state] of looks) {
      if (fill(on, e, state) !== fill(on, e, null)) {
        out.push(`${when}, it takes a fill`);
      }
    }
  }
  // look is what answers: the fill, or a link's colour and its underline. New
  // session's edge answers with its fill, which only a press changes.
  const edge = e.classes.has("rail-new");
  const look = (state: State | null) => (link ? token(on, e, on.inherited(e, "color", state) ?? "", state) : fill(on, e, state));
  const line = (state: State | null) =>
    isView(e)
      ? (on.inherited(e, "color", state) ?? "")
      : link
        ? (on.style(e, state).get("text-decoration-thickness") ?? "auto")
        : edge
          ? (on.style(e, state).get("border-color") ?? "")
          : "";
  const states = [null, looks[0]![1], looks[1]![1]] as const;
  const [rest, hover, press] = [look(states[0]), look(states[1]), look(states[2])];
  const [restLine, hoverLine, pressLine] = [line(states[0]), line(states[1]), line(states[2])];
  for (const mode of still ? [] : (["light", "dark"] as const)) {
    const of = (name: string) => colours[mode].get(name);
    if (of(hover) === of(rest) && hoverLine === restLine) {
      out.push(`in ${mode}, it looks the same under the pointer`);
    }
    if ((of(press) === of(hover) && pressLine === hoverLine) || (of(press) === of(rest) && pressLine === restLine)) {
      out.push(`in ${mode}, it has no pressed look`);
    }
  }
  if (!still && !link && !edge && !isView(e) && (hover === rest || press === rest || press === hover)) {
    return out;
  }
  for (const [when, state] of looks) {
    for (const part of parts) {
      const bg = fill(on, part, state);
      // Knocked-out parts take the fill, or a square of another colour shows.
      if (part.classes.has("mark-knock") && token(on, part, on.style(part, state).get("fill") ?? "", state) !== bg) {
        out.push(`${when}, a mark's knocked-out part isn't the fill under it`);
      }
      const colour = on.inherited(part, "color", state);
      if (colour === undefined || on.style(part, state).get("fill") !== undefined) {
        continue;
      }
      const fg = token(on, part, colour, state);
      const kind = part.text ? "text" : part.classes.has("mark-shape") ? "mark" : null;
      if (kind !== null && !hasPair(fg, bg, kind)) {
        out.push(`${when}, ${fg} on ${bg} (${kind}) isn't a pair of contrast.json`);
      }
    }
  }
  return out;
}

test("every button, row and link on every view changes its fill under the pointer, Tree and Flat their word's ink, and its fill while pressed, and nothing else, and a Waiting card's name and question stay as they are", () => {
  let on = 0;
  let off = 0;
  const wrong = new Set<string>();
  for (const [name, page] of pages) {
    for (const e of controls(page)) {
      for (const p of problems(sheet, e)) {
        wrong.add(`${name}: ${describe(e)}: ${p}`);
      }
      if (isOff(e)) {
        off++;
      } else {
        on++;
      }
    }
  }
  assert.deepEqual([...wrong], []);
  assert.ok(on > 100, `only ${on} controls were found`);
  assert.ok(off > 5, `only ${off} controls that are off were found`);
  const still = pages.flatMap(([, page]) => controls(page).filter(isStill));
  for (const kind of ["waiting-card-heading", "ask-toggle"]) {
    const e = still.find((c) => c.classes.has(kind));
    assert.ok(e !== undefined, `no card's ${kind} was found`);
    const own = kind === "ask-toggle" ? ".waiting-card .ask-toggle" : ".waiting-card-heading";
    assert.deepEqual(problems(readSheet(`${css}\n:root ${own}:enabled:hover {\n background: var(--hover);\n}`, "plant.css"), e), ["under the pointer, it takes a fill", "pressed, it takes a fill"]);
    assert.deepEqual(problems(readSheet(`${css}\n:root ${own}:enabled:active {\n background: var(--press);\n}`, "plant.css"), e), ["pressed, it takes a fill"]);
    // Its words have to be readable on that fill, as anywhere else.
    const words = kind === "ask-toggle" ? own : `${own} .home-name`;
    assert.deepEqual(problems(readSheet(`${css}\n:root ${words} {\n color: var(--line);\n}`, "plant.css"), e), ["under the pointer, --sheet-line on --sheet (text) isn't a pair of contrast.json", "pressed, --sheet-line on --sheet (text) isn't a pair of contrast.json"]);
    // No card's button holds a mark with a part cut out today, so one is drawn.
    const cut = controls(
      drawn(
        <div className="waiting-card">
          <button className={kind}>
            <svg className="mark-shape">
              <rect className="mark-knock" />
            </svg>
          </button>
        </div>,
      ),
    )[0]!;
    assert.ok(isStill(cut), `the drawn ${kind} isn't one that answers nothing`);
    assert.deepEqual(problems(sheet, cut), []);
    assert.deepEqual(problems(readSheet(`${css}\n:root ${own} .mark-knock {\n fill: var(--line);\n}`, "plant.css"), cut), ["under the pointer, a mark's knocked-out part isn't the fill under it", "pressed, a mark's knocked-out part isn't the fill under it"]);
  }
  // No view above keeps a card for what came of an answer, so its heading and question are drawn.
  for (const kind of ["waiting-card-heading", "ask-toggle"]) {
    const kept = controls(
      drawn(
        <div className="answered-card">
          <button className={kind} />
        </div>,
      ),
    )[0]!;
    assert.deepEqual(problems(sheet, kept), []);
    assert.deepEqual(problems(readSheet(`${css}\n:root .answered-card .${kind}:enabled:hover {\n background: var(--hover);\n}`, "plant.css"), kept), ["under the pointer, it takes a fill", "pressed, it takes a fill"], kind);
  }
});

test("the rail's, the main area's, the filled and the removing button's looks are each their own pair", () => {
  const found = new Map<string, string>();
  for (const [, page] of pages) {
    for (const e of controls(page).filter((c) => !isOff(c))) {
      found.set(describe(e), `${fill(sheet, e, { on: e, pressed: false })} ${fill(sheet, e, { on: e, pressed: true })}`);
    }
  }
  const want: [string, string][] = [
    ["button.task", "--rail-hover --rail-press"],
    ["button.task.selected", "--rail-selected-hover --rail-selected-press"],
    ["button.tree-toggle", "--rail-hover --rail-press"],
    ["button.rail-new", "--accent-tint --rail-press"],
    ["button.pane-button", "--rail-hover --rail-press"],
    ["button.topbar-workspace", "--rail-hover --rail-press"],
    ["button.wordmark", "--rail-hover --rail-press"],
    ["button.setup-check", "--main-hover --main-press"],
    ["button.overview-entry", "--sheet-hover --sheet-press"],
    ["button.chooser-choice", "--sheet-hover --sheet-press"],
    ["button.agent-row", "--sheet-hover --sheet-press"],
    ["button.permission-deny", "--sheet-hover --sheet-press"],
    ["button.permission-allow", "--accent-hover --accent-press"],
    ["button.question-send", "--accent-hover --accent-press"],
    ["button.primary", "--accent-hover --accent-press"],
    ["button.call-row", "--sheet-hover --sheet-press"],
    ["button.call-row.call-earlier", "--sheet-hover --sheet-press"],
    ["button.call-row.call-open", "--open-hover --open-press"],
    ["button.remove-danger", "--danger-hover --danger-press"],
  ];
  for (const [control, pair] of want) {
    assert.equal(found.get(control), pair, control);
  }
});

// The looks come from the shared rules alone.
test("one rule paints the pointer's look and one the press, a grey icon and New session's edge take a colour under the pointer, Remove session's words one while pressed, and only a tree node's toggle, the two grey controls, a selected row's Stuck, Tree and Flat, the edges of the list and the pane, the icon bar's number, Overview's search field, a question's choices, the make form's tick boxes, a Waiting card's name and question and a link in running text have rules of their own", () => {
  const answering = [...css.replace(/\/\*[\s\S]*?\*\//g, "").matchAll(/([^{}]+)\{([^{}]*)\}/g)]
    .filter((m) => /:(hover|active)\b/.test(m[1] ?? ""))
    .map((m) => `${(m[1] ?? "").trim().replace(/\s+/g, " ")} { ${(m[2] ?? "").trim().replace(/\s+/g, " ")} }`);
  assert.deepEqual(answering, [
    // The line in the edge of the list or the pane, also while it's dragged.
    ".list-edge:hover::after, .list-edge:active::after, .pane-edge:hover::after, .pane-edge:active::after { background: var(--accent); }",
    // The icon bar's number has its button's own fill, whatever that is.
    ".icon-item:hover .rail-count:not(.someone), .icon-item.current .rail-count:not(.someone) { background: inherit; }",
    ".task.selected:hover .state-word.mark-stuck, .task.selected:active .state-word.mark-stuck { color: var(--rail-danger-lit); }",
    '.tree-node:hover > .tree-toggle, .task:focus-visible ~ .tree-toggle, .tree-toggle:focus-visible, .tree-toggle[aria-expanded="false"] { opacity: 1; }',
    ".tree-node:hover > .tree-toggle, .task:focus-visible ~ .tree-toggle, .tree-toggle:focus-visible { --arrow: 14px; justify-items: center; color: var(--rail-ink); }",
    ".branch:hover .state-word, .branch:has(:focus-visible) .state-word { opacity: 0; }",
    // Where a finger can press, the arrow has room of its own and the word stays.
    ".branch:hover .state-word, .branch:has(:focus-visible) .state-word { opacity: 1; }",
    // These paint nothing on what they're on: they show what lies under a
    // message, and a tool's own name. The message field, which is no button, has
    // a darker edge.
    ".prompt:hover > .message-tools, .prompt:focus-within > .message-tools, .message:hover > .message-tools, .message:focus-within > .message-tools, .closing:hover > .message-tools, .closing:focus-within > .message-tools { opacity: 1; }",
    ".permission-line:hover > time, .permission-line:focus > time { opacity: 1; }",
    ".message-box > .message-field:hover { border-color: var(--ink-3); }",
    ".tool-name:hover > .tool-raw, .tool-name:focus > .tool-raw { opacity: 1; }",
    ".rail-view-part:hover { color: var(--rail-ink); }",
    ".overview-find .find input:hover { border-color: var(--ink-3); }",
    // A question's choices and the tick boxes, which fieldlooks.test.tsx checks.
    ".question-option input:enabled:hover, .make-trust input:enabled:hover { border-color: var(--accent); background: var(--hover); }",
    ".question-option input:enabled:active, .make-trust input:enabled:active { border-color: var(--accent); background: var(--press); }",
    ".question-option input:checked:enabled:hover, .make-trust input:checked:enabled:hover { border-color: var(--accent-hover); background: var(--accent-hover); }",
    ".question-option input:checked:enabled:active, .make-trust input:checked:enabled:active { border-color: var(--accent-press); background: var(--accent-press); }",
    ":root button:enabled:hover, :root summary:hover, :root a:hover { background: var(--hover); }",
    ":root .head-button:enabled:hover, :root .pane-tab:enabled:hover, :root .message-copy:enabled:hover { color: var(--ink); }",
    ":root .call-row:enabled:hover { color: var(--ink); }",
    ":root button:enabled:active, :root summary:active, :root a:active { background: var(--press); }",
    ":root .rail-fold:enabled:hover, :root .icon-item:enabled:hover, :root .pane-button[aria-pressed=\"false\"]:enabled:hover { color: var(--rail-ink); }",
    ":root .rail-new:enabled:hover { border-color: var(--accent); }",
    ":root .rail-waiting.selected:enabled:active .rail-count:not(.someone), :root .icon-item.current:enabled:active .rail-count:not(.someone) { color: var(--rail-ink); }",
    ":root .waiting-card-heading:enabled:hover, :root .waiting-card-heading:enabled:active, :root .waiting-card .ask-toggle:enabled:hover, :root .waiting-card .ask-toggle:enabled:active, :root .answered-card .ask-toggle:enabled:hover, :root .answered-card .ask-toggle:enabled:active { background: none; }",
    ":root .remove-danger:enabled:active { color: var(--on-danger-press); }",
    ":root .markdown a:hover { background: none; text-decoration-thickness: 2px; }",
    ":root .markdown a:active { background: none; color: var(--ink); }",
  ]);
});

// without is the page's stylesheet less one of its rules, by its selector.
function without(selector: string): Sheet {
  const at = css.indexOf(`\n${selector} {\n`);
  assert.ok(at >= 0, `the stylesheet has no rule for ${selector}`);
  return readSheet(css.slice(0, at) + css.slice(css.indexOf("\n}\n", at) + 2), "without.css");
}

test("a link in running text takes no fill: its underline thickens under the pointer and it turns to the text's ink while pressed", () => {
  const links = pages.flatMap(([, page]) => all(page).filter(inRunningText));
  assert.ok(links.length >= 3, `only ${links.length} links were found`);
  for (const e of links) {
    const [hovered, pressed] = [false, true].map((p) => ({ on: e, pressed: p }));
    const at = (state: State | null) => [fill(sheet, e, state), sheet.inherited(e, "color", state), sheet.style(e, state).get("text-decoration-thickness") ?? "auto"];
    assert.deepEqual(at(null), ["--sheet", "var(--accent)", "auto"]);
    assert.deepEqual(at(hovered!), ["--sheet", "var(--accent)", "2px"]);
    assert.deepEqual(at(pressed!), ["--sheet", "var(--ink)", "2px"]);
  }
  // Without the first the shared fill comes back, and without the second a
  // press looks like the pointer alone.
  assert.match(problems(without(":root .markdown a:hover"), links[0]!).join("\n"), /under the pointer, its background goes from none to var\(--hover\)/);
  assert.match(problems(without(":root .markdown a:active"), links[0]!).join("\n"), /in light, it has no pressed look\nin dark, it has no pressed look/);
});

test("a grey icon or word around the sheet turns to ink under the pointer and New session's edge to the accent, and no other control may", () => {
  const seen = new Set<string>();
  for (const [, page] of pages) {
    for (const e of controls(page).filter((c) => !isOff(c) && !c.classes.has("current"))) {
      const at = (property: string) => [null, { on: e, pressed: false }, { on: e, pressed: true }].map((state) => sheet.style(e, state).get(property));
      const kind = [...TO_INK].find((c) => e.classes.has(c));
      // The pane's button is accent blue only while the pane is open, and stays
      // so then. The button of a folded pane is a grey icon like the others.
      if (e.classes.has("pane-button") && e.attrs.get("aria-pressed") === "true") {
        assert.deepEqual(at("color"), ["var(--rail-working)", "var(--rail-working)", "var(--rail-working)"]);
        seen.add("pane-button, pressed");
      } else if (kind !== undefined) {
        seen.add(kind);
        assert.deepEqual(at("color"), ["var(--rail-ink-2)", "var(--rail-ink)", "var(--rail-ink)"], describe(e));
      }
      if (e.classes.has("rail-new")) {
        seen.add("rail-new");
        assert.deepEqual(at("border-color"), [undefined, "var(--accent)", "var(--accent)"]);
        assert.equal(fill(sheet, e, null), "--accent-tint", "its own fill, which the pointer leaves as it is");
        // Without its edge nothing would answer the pointer.
        assert.match(problems(without(":root .rail-new:enabled:hover"), e).join("\n"), /in light, it looks the same under the pointer\nin dark, it looks the same under the pointer/);
      }
    }
  }
  assert.deepEqual([...seen].sort(), ["rail-new", "pane-button, pressed", ...TO_INK].sort());
  const row = controls(drawn(<button className="task">a</button>, "rail"))[0]!;
  const planted = (rule: string) => problems(readSheet(css + rule, "plant.css"), row).join("\n");
  assert.match(planted(".task:hover {\n color: var(--rail-ink);\n}"), /under the pointer, its color goes from/);
  assert.match(planted(".task:hover {\n border-color: var(--accent);\n}"), /under the pointer, its border-color goes from/);
});

// restingMenu is what's wrong with the workspace's menu while nothing is under
// the pointer, and with the ring of the entry that has the focus.
function restingMenu(extra = ""): string[] {
  const wrong: string[] = [];
  const [on, focused] = [css + extra, (css + extra).replaceAll(":focus-visible", ":enabled")].map((text) => readSheet(text, "menu.css")) as [Sheet, Sheet];
  const menu = pages.flatMap(([, page]) => all(page)).find((e) => e.classes.has("workspace-menu"));
  assert.ok(menu, "no view draws the menu");
  const seen: Record<string, number> = { "more-item": 0, "menu-text": 0, "menu-root": 0, "menu-sentence": 0, icon: 0 };
  for (const e of [menu, ...all(menu)]) {
    if (fill(on, e, null) !== "--sheet") {
      wrong.push(`${describe(e)} lies on ${fill(on, e, null)}`);
    }
    const kind = Object.keys(seen).find((c) => e.classes.has(c));
    if (kind === undefined) {
      continue;
    }
    seen[kind] = (seen[kind] ?? 0) + 1;
    const ink = token(on, e, on.inherited(e, "color") ?? "", null);
    if (ink !== (kind === "menu-root" || kind === "menu-sentence" ? "--ink-2" : "--ink") || !hasPair(ink, "--sheet", kind === "icon" ? "mark" : "text")) {
      wrong.push(`${describe(e)} is ${ink}`);
    }
    const ring = focused.style(e).get("outline-color") ?? "";
    if (kind === "more-item" && !(ring === "var(--accent)" && ["--sheet", "--sheet-hover", "--sheet-press"].every((bg) => hasPair("--accent", bg, "mark")))) {
      wrong.push(`${describe(e)} has a ring of ${ring}`);
    }
  }
  assert.deepEqual(seen, { "more-item": 4, "menu-text": 4, "menu-root": 1, "menu-sentence": 1, icon: 1 });
  return wrong;
}

test("the workspace's menu, every entry of it, its mark, its sentence and the ring of the focus have their colours at rest, each a checked pair", () => {
  assert.deepEqual(restingMenu(), []);
  for (const [rule, found] of [
    [".topbar .workspace-menu {\n background: var(--rail);\n}", /lies on --rail/],
    [".workspace-menu .more-item:last-child {\n background: var(--rail);\n}", /more-item lies on --rail/],
    [".workspace-menu .more-item:last-child {\n color: var(--rail);\n}", /more-item is --rail/],
    [".menu-sentence {\n color: var(--rail);\n}", /menu-sentence is --rail/],
    [".menu-check .icon {\n color: var(--rail);\n}", /icon is --rail/],
    [".menu-root {\n color: var(--rail);\n}", /menu-root is --rail/],
    [".workspace-menu .more-item:focus-visible {\n outline-color: var(--rail);\n}", /has a ring of var\(--rail\)/],
  ] as const) {
    assert.match(restingMenu(`\n${rule}`).join("\n"), found, rule);
  }
});

// steps is how far two colours are apart, over the three channels.
function steps(mode: "light" | "dark", a: string, b: string): number {
  const channels = (name: string) => [1, 3, 5].map((i) => parseInt((colours[mode].get(name) ?? "").slice(i, i + 2), 16));
  const [x, y] = [channels(a), channels(b)];
  return x.reduce((sum, v, i) => sum + Math.abs(v - (y[i] ?? 0)), 0);
}

// lined says whether a selected row's line stands clearly around the fill it
// has. No other row has one.
function lined(on: Sheet, e: El, mode: "light" | "dark", state: State, own: string): boolean {
  const line = /^0 0 0 1px (var\(--[\w-]+\))$/.exec(on.style(e, state).get("box-shadow") ?? "")?.[1];
  return line !== undefined && steps(mode, token(on, e, line, state), own) >= 60;
}

// unlike is every way a selected row under the pointer or pressed could be
// taken for a row that isn't selected, or for itself at rest. Its fill alone
// tells it from itself at rest. It tells it from the others too, and where its
// line helps with that it may be nearer to theirs, but never the same.
function unlike(on: Sheet, e: El): string[] {
  const plain: El = { ...e, classes: new Set([...e.classes].filter((c) => c !== "selected")) };
  const fills = (row: El) => [null, { on: row, pressed: false }, { on: row, pressed: true }].map((state) => fill(on, row, state));
  const [rest, ...mine] = fills(e);
  const others = fills(plain);
  return (["light", "dark"] as const).flatMap((mode) =>
    mine.flatMap((a, i) => {
      const least = lined(on, e, mode, { on: e, pressed: i === 1 }, a) ? 12 : 30;
      const close = [...others.filter((b) => steps(mode, a, b) < least), ...(steps(mode, a, rest ?? "") < 30 ? [rest] : [])];
      return close.map((b) => `in ${mode}, ${i === 0 ? "hovered" : "pressed"} it's ${a}, too close to ${b}`);
    }),
  );
}

test("the selected row keeps fills of its own under the pointer and while pressed, in the tree, the flat list and the count", () => {
  const seen = new Set<string>();
  const wrong = new Set<string>();
  const unruled = without(".tasks .selected");
  for (const [name, page] of pages) {
    for (const e of controls(page).filter((c) => c.classes.has("selected"))) {
      seen.add([...e.classes].join(" "));
      if (e.classes.has("task")) {
        seen.add(name.startsWith("the list, flat") ? "flat" : "tree");
      }
      for (const p of unlike(sheet, e)) {
        wrong.add(`${name}: ${describe(e)}: ${p}`);
      }
      assert.ok(unlike(unruled, e).length > 0, `${name}: ${describe(e)} passes without its rule`);
    }
  }
  assert.deepEqual([...wrong], []);
  assert.deepEqual([...seen].sort(), ["flat", "rail-waiting selected", "task selected", "tree"]);
});

test("the grey number of Waiting on you turns to ink while the chosen entry is pressed, in the list and in the icon bar, and the gold one keeps its own", () => {
  const number = (someone: boolean) => <span className={someone ? "rail-count someone" : "rail-count"}>1</span>;
  for (const [kind, entry] of [
    ["the list", (n: ReactElement) => <button className="rail-waiting selected">{n}</button>],
    ["the icon bar", (n: ReactElement) => <button className="icon-item current">{n}</button>],
  ] as const) {
    const inks = (someone: boolean) => {
      const e = controls(drawn(entry(number(someone)), "rail"))[0]!;
      const n = all(e).find((c) => c.classes.has("rail-count"))!;
      assert.deepEqual(problems(sheet, e), [], kind);
      assert.equal(fill(sheet, e, { on: e, pressed: true }), "--rail-current-press", kind);
      return [null, { on: e, pressed: false }, { on: e, pressed: true }].map((state) => sheet.style(n, state).get("color"));
    };
    assert.deepEqual(inks(false), ["var(--rail-ink-2)", "var(--rail-ink-2)", "var(--rail-ink)"], kind);
    assert.deepEqual(new Set(inks(true)), new Set(["var(--on-waiting-fill)"]), kind);
  }
});

test("a control with a look missing, one that never answers, and a look that changes more than the fill are each reported", () => {
  const row = (extra: string, view: ReactElement = <button className="task">a</button>, place: Place = "rail") => {
    const e = controls(drawn(view, place))[0];
    assert.ok(e !== undefined, "the planted control wasn't found");
    return problems(readSheet(css + extra, "plant.css"), e).join("\n");
  };
  assert.equal(row(""), "");
  assert.match(row(":root .tasks .task:hover {\n background: none;\n}"), /looks the same under the pointer/);
  assert.match(row(":root .tasks .task:active {\n background: var(--rail-hover);\n}"), /has no pressed look/);
  assert.match(row(":root .tasks .task:enabled:active {\n background: none;\n}"), /has no pressed look/);
  for (const [property, value] of [
    ["padding", "var(--s-3)"],
    ["font-weight", "700"],
    ["border", "2px solid var(--rail-line)"],
    ["border-width", "2px"],
    ["transform", "translateY(1px)"],
    ["top", "1px"],
    ["margin-top", "var(--s-1)"],
    ["width", "50%"],
  ]) {
    assert.match(row(`.task:hover {\n ${property}: ${value};\n}`), new RegExp(`under the pointer, its ${property} goes from`), property);
    assert.match(row(`.task:active {\n ${property}: ${value};\n}`), new RegExp(`pressed, its ${property} goes from`), property);
  }
  // Only the listed grey controls turn to the text's ink, and to nothing else.
  assert.match(row(".task:hover {\n color: var(--ink);\n}"), /under the pointer, its color goes from/);
  const grey = (on: string) => row(`.other {\n color: var(--ink-2);\n}\n.other:${on} {\n color: var(--ink);\n}`, <button className="other">a</button>, "main");
  assert.match(grey("hover"), /under the pointer, its color goes from var\(--ink-2\) to var\(--ink\)/);
  assert.match(grey("active"), /pressed, its color goes from var\(--ink-2\) to var\(--ink\)/);
  const dots = (extra: string) => row(extra, <button className="head-button">a</button>, "main");
  assert.equal(dots(""), "");
  assert.match(dots(":root .head-button:enabled:hover {\n color: var(--accent);\n}"), /under the pointer, its color goes from/);
  const ran = (extra: string) => row(extra, <button className="call-row">a</button>, "main");
  assert.equal(ran(""), "");
  assert.match(ran(":root .call-row:enabled:hover {\n color: var(--accent);\n}"), /under the pointer, its color goes from/);
  // A part cut out of a mark inside a control has to follow the fill, or it
  // shows as a square. No control holds such a mark today, so the stylesheet
  // has no rule for it, and one drawn without its rules is reported.
  const cut = (
    <button className="task">
      <svg className="mark-shape">
        <rect className="mark-knock" />
      </svg>
    </button>
  );
  const hover = "\n:root button:enabled:hover .mark-knock {\n fill: var(--hover);\n}";
  const press = "\n:root button:enabled:active .mark-knock {\n fill: var(--press);\n}";
  assert.match(row("", cut), /^under the pointer, a mark's knocked-out part isn't the fill under it\npressed, a mark's knocked-out part isn't the fill under it$/);
  assert.equal(row(hover + press, cut), "");
  assert.match(row(hover + press + "\n:root .tasks button:enabled:hover .mark-knock {\n fill: var(--rail);\n}", cut), /^under the pointer, a mark's knocked-out part isn't the fill under it\npressed, a mark's knocked-out part isn't the fill under it$/);
  assert.match(row(hover + press + "\n:root .tasks button:enabled:active .mark-knock {\n fill: var(--rail);\n}", cut), /^pressed, a mark's knocked-out part isn't the fill under it$/);
  // A part inside the control counts too.
  const named = (
    <button className="task">
      <span className="task-name">a</span>
    </button>
  );
  assert.match(row(".task:hover .task-name {\n font-size: var(--t-talk);\n}", named), /its font-size goes from/);
  // A control the shared rule doesn't reach.
  assert.match(row("", <div role="button">a</div>), /looks the same under the pointer[\s\S]*has no pressed look/);
  // One that's off and answers all the same.
  assert.equal(row("", <button disabled>a</button>, "main"), "");
  assert.match(row("button:hover {\n background: var(--main-hover);\n}", <button disabled>a</button>, "main"), /its background goes from/);
  // A colour nothing has checked on the fill.
  assert.match(row(".task {\n color: var(--rail-line);\n}"), /--rail-line on --rail-hover \(text\) isn't a pair/);
});

// A control in the source: its place, its tag, and what finds it on a page,
// its own classes or the nearest class around it in its component.
interface Written {
  where: string;
  tag: string;
  // Each is one way its className comes out: a conditional has several.
  classes: string[][];
  around: string[][];
}

function classWords(node: ts.JsxOpeningLikeElement, sf: ts.SourceFile): string[][] {
  const ways: string[][] = [];
  for (const a of node.attributes.properties) {
    if (ts.isJsxAttribute(a) && a.name.getText(sf) === "className" && a.initializer !== undefined) {
      const visit = (n: ts.Node): void => {
        if (ts.isStringLiteralLike(n)) {
          ways.push(n.text.split(/\s+/).filter((w) => w !== ""));
        } else if (ts.isConditionalExpression(n)) {
          visit(n.whenTrue);
          visit(n.whenFalse);
        } else if (ts.isTemplateExpression(n)) {
          // Only its whole fixed words: a part it fills in isn't known here.
          const fixed = n.head.text + n.templateSpans.map((span) => `\0${span.literal.text}`).join("");
          ways.push(fixed.split(/\s+/).filter((w) => w !== "" && !w.includes("\0")));
        } else {
          ts.forEachChild(n, visit);
        }
      };
      visit(a.initializer);
    }
  }
  return ways;
}

function written(file: string, text: string): Written[] {
  const sf = ts.createSourceFile(file, text, ts.ScriptTarget.Latest, true, ts.ScriptKind.TSX);
  const out: Written[] = [];
  const visit = (node: ts.Node): void => {
    if (ts.isJsxOpeningElement(node) || ts.isJsxSelfClosingElement(node)) {
      const tag = node.tagName.getText(sf);
      const clicks = node.attributes.properties.some((a) => ts.isJsxAttribute(a) && a.name.getText(sf) === "onClick");
      if (["button", "summary", "a"].includes(tag) || (/^[a-z]/.test(tag) && clicks)) {
        let around: string[][] = [];
        for (let p: ts.Node | undefined = node.parent.parent; p !== undefined && around.length === 0; p = p.parent) {
          if (ts.isJsxElement(p)) {
            around = classWords(p.openingElement, sf);
          }
        }
        const { line } = sf.getLineAndCharacterOfPosition(node.getStart(sf));
        out.push({ where: `${file}:${line + 1}`, tag, classes: classWords(node, sf), around });
      }
    }
    ts.forEachChild(node, visit);
  };
  visit(sf);
  return out;
}

function notDrawn(found: Written[]): string[] {
  const seen = pages.flatMap(([, page]) => controls(page));
  return found
    .filter((w) => {
      const like = seen.filter((e) => e.tag === w.tag);
      if (w.classes.length > 0) {
        return !w.classes.every((way) => like.some((e) => way.every((c) => e.classes.has(c))));
      }
      return !like.some((e) => {
        for (let p = e.parent; p !== null; p = p.parent) {
          if (w.around.length === 0 || w.around.some((way) => way.every((c) => p?.classes.has(c) === true))) {
            return true;
          }
        }
        return false;
      });
    })
    .map((w) => `${w.where}: no view draws this ${w.tag}${w.classes.length > 0 ? ` (${w.classes.map((way) => way.join(" ")).join(", ")})` : ""}`);
}

test("in a low window only the page's own listed rules are let through: any other rule, property or value is refused", () => {
  const other = "(max-height: 30rem)";
  const scrolls = "(max-height: 39.99rem) and (max-width: 56.24rem), (max-height: 34.99rem)";
  const read = (media: string, selector: string, declarations: string): Sheet =>
    readSheet(`${css}\n@media ${media} {\n  ${selector} {\n    ${declarations};\n  }\n}\n`, "plant.css");
  const refused = (media: string, selector: string, declarations: string): void => {
    assert.throws(() => read(media, selector, declarations), /is outside what this reads/, `${selector} { ${declarations} }`);
  };
  const hides = [
    "display: none", "display: contents", "visibility: hidden", "opacity: 0",
    "position: absolute", "left: -9999px", "transform: scale(0)", "z-index: -1", "margin-left: -200vw",
    "width: 0", "width: 1px", "max-width: 0", "height: 0", "height: 1px", "max-height: 0", "flex: 0 1 0",
    "overflow: hidden", "overflow-y: hidden", "overflow-x: hidden", "clip-path: inset(50%)",
    "font-size: 0", "line-height: 0", "text-indent: -9999px", "color: transparent", "some-new-property: 1",
  ];
  for (const media of [other, scrolls]) {
    for (const hide of hides) {
      for (const selector of [".permission-deny", ".conversation-foot", ".message-box"]) {
        refused(media, selector, hide);
      }
    }
  }
  // A listed rule passes whole, under its own condition and selector, and no other way.
  const field = ".message-field textarea";
  const fewer = "max-height: calc(45vh - 112px)";
  assert.doesNotThrow(() => read(scrolls, field, fewer));
  refused(other, field, fewer);
  refused(scrolls, ".message-box textarea", fewer);
  refused(scrolls, `${field},\n  .permission-deny`, fewer);
  refused(scrolls, field, `${fewer};\n    color: transparent`);
  refused(scrolls, field, "max-height: calc(5vh - 112px)");
  const room = "flex: none;\n    height: 2.5rem;\n    content: \"\"";
  assert.doesNotThrow(() => read(scrolls, ".conversation-foot::after", room));
  refused(other, ".conversation-foot::after", room);
});

test("in the dark setting only the sheet's shadow and that of a box before or after what floats may change", () => {
  const read = (selector: string, declarations: string, setting = "(prefers-color-scheme: dark)"): Sheet =>
    readSheet(`${css}\n@media ${setting} {\n  ${selector} {\n    ${declarations};\n  }\n}\n`, "plant.css");
  assert.doesNotThrow(() => read(".more-menu::before", "box-shadow: none"));
  assert.throws(() => read(".more-menu::before", "box-shadow: none", "(min-width: 1px)"), /is outside what this reads/);
  assert.doesNotThrow(() => read(".more-menu::after", "opacity: 0.5"));
  assert.doesNotThrow(() => read(".sheet", "box-shadow: none"));
  assert.throws(() => read(".sheet", "box-shadow: none", "(min-width: 1px)"), /is outside what this reads/);
  for (const [selector, declarations] of [
    [".more-menu", "box-shadow: none"],
    [".more-menu", "opacity: 0.5"],
    [".more-menu::before", "background: none"],
    [".more-menu::before", "box-shadow: none;\n    display: none"],
    [".more-menu::before,\n  .more-menu", "opacity: 0"],
    [".main::before", "box-shadow: none"],
    [".conversation-foot::after", "opacity: 0"],
    [".main .more-menu::before", "opacity: 0"],
    [".more-menu::before,\n  .main::before", "opacity: 0"],
    [".sheet", "opacity: 0.5"],
    [".sheet", "box-shadow: none;\n    background: none"],
    [".more-menu::before,\n  .sheet", "opacity: 0"],
    [".sheet::before", "box-shadow: none"],
    [".main", "box-shadow: none"],
  ] as const) {
    assert.throws(() => read(selector, declarations), /is outside what this reads/, `${selector} { ${declarations} }`);
  }
});

test("every control written in src/ is a button, a link or a summary, and some view draws it", () => {
  const found = readdirSync("src")
    .filter((f) => f.endsWith(".tsx"))
    .flatMap((f) => written(join("src", f), readFileSync(join("src", f), "utf8")));
  assert.ok(found.length > 40, `only ${found.length} controls were read`);
  assert.deepEqual(
    found.filter((w) => !["button", "summary", "a"].includes(w.tag)).map((w) => `${w.where}: a ${w.tag} takes clicks`),
    [],
  );
  assert.deepEqual(notDrawn(found), []);
  const plant = written("src/Plant.tsx", `export const P = () => <p className="plant"><button onClick={go}>a</button><button className="planted">b</button><div onClick={go} /></p>;`);
  assert.deepEqual(plant.map((w) => w.tag), ["button", "button", "div"]);
  assert.equal(notDrawn(plant.slice(0, 2)).length, 2);
  const filled = written("src/Plant.tsx", "export const P = () => <button className={`planted is-${state} ${more}`}>a</button>;");
  assert.deepEqual(filled.map((w) => w.classes), [[["planted"]]]);
  assert.equal(notDrawn(filled).length, 1);
});

// The items of a conversation, whose text is all one size: every part of it,
// a list's paragraphs and a table's cells included. Only code, which has the
// machine values' size, and a heading, which has its own rule, may differ. An
// agent's text is 14 beside the conversation, and 15 in its place.
const TALK = ["prompt", "message", "closing", "held"];
const OWN_SIZE = new Set(["code", "pre", "h3", "h4", "h5", "h6"]);

function talkSizes(page: El, using: Sheet): { parts: number; wrong: string[] } {
  const out = { parts: 0, wrong: [] as string[] };
  for (const e of all(page)) {
    const chain: El[] = [];
    for (let p: El | null = e; p !== null; p = p.parent) {
      chain.push(p);
    }
    const inside = (c: string) => chain.some((p) => p.classes.has(c));
    if (!inside("text") || inside("permission-card") || !TALK.some(inside) || chain.some((p) => OWN_SIZE.has(p.tag))) {
      continue;
    }
    out.parts++;
    const size = using.inherited(e, "font-size");
    const over = chain.some((p) => p.classes.has("pane") && p.classes.has("over"));
    if (size !== (inside("agent-view") && !over ? "var(--t-row)" : "var(--t-talk)")) {
      out.wrong.push(`${describe(e)} is ${size}`);
    }
  }
  return out;
}

test("conversation text of another size is found wherever it's set, on a paragraph, a list, a table or a quote", () => {
  // Everything the reader draws, in each kind of item that draws it.
  const talk = "One *a* **b** ~~c~~ [d](https://example.com)\n\n- two\n\n  more\n  - inner\n- three\n\n1. first\n2. second\n\n> four\n\n| a | b |\n|---|---|\n| **c** | `d` |\n\n## five";
  for (const kind of ["message", "closing"]) {
    const page = drawn(
      <section className="conversation">
        <ol className="items">
          <li className={kind}>
            <AgentText text={talk} />
          </li>
        </ol>
      </section>,
    );
    const right = talkSizes(page, sheet);
    assert.deepEqual(right.wrong, []);
    const tags = new Set(all(page).map((e) => e.tag));
    for (const tag of ["p", "em", "strong", "del", "a", "ul", "ol", "li", "blockquote", "table", "th", "td", "code", "h4"]) {
      assert.ok(tags.has(tag), `the ${kind} draws no ${tag}`);
    }
    for (const inner of ["p", "li p", "li li", "ol li", "td", "th", "blockquote", "blockquote p", "strong", "em", "del", "a", ".md-item", ".text"]) {
      for (const selector of [`.${kind} ${inner}`, ...(inner === ".text" ? [] : [`.markdown ${inner}`, `.conversation .items ${inner}`])]) {
        const planted = readSheet(`${css}\n${selector} {\n  font-size: var(--t-word);\n  line-height: var(--lh-word);\n}`, STYLES);
        assert.notDeepEqual(talkSizes(page, planted).wrong, [], selector);
      }
    }
  }
});

test("an agent's text is 14 pixels beside the conversation and 15 in its place, and another size is found in both", () => {
  const agent = views.find(([name]) => name === "agent a2 opened")![1];
  const pane = (over: boolean) => drawn(<SidePane tabs={[{ name: "agents", label: "Agents", draw: () => agent }]} session="x" over={over} onSize={() => {}} />, "panel");
  const talk = drawn(
    <ol className="items">
      <li className="message">
        <AgentText text="One" />
      </li>
    </ol>,
  );
  const [beside, over] = [pane(false), pane(true)];
  for (const page of [beside, over, talk]) {
    const sizes = talkSizes(page, sheet);
    assert.ok(sizes.parts > 0);
    assert.deepEqual(sizes.wrong, []);
  }
  const planted = (selector: string, name: string) => readSheet(`${css}\n${selector} {\n  font-size: var(--t-${name});\n  line-height: var(--lh-${name});\n}`, STYLES);
  for (const [page, selector, name] of [
    [beside, ".agent-view .text", "word"],
    [beside, ".agent-view .text", "talk"],
    [over, ".pane.over .agent-view .text", "row"],
    [talk, ".message .text", "row"],
  ] as const) {
    assert.notDeepEqual(talkSizes(page, planted(selector, name)).wrong, [], `${selector} at --t-${name}`);
  }
});

test("as rendered, a session's name in the list is 14 pixels, conversation text 15, and only machine values and the wordmark have a face of their own", () => {
  const seen = { names: 0, talk: 0, plain: 0 };
  for (const [name, page] of pages) {
    const talk = talkSizes(page, sheet);
    seen.talk += talk.parts;
    assert.deepEqual(talk.wrong, [], name);
    for (const e of all(page)) {
      const size = sheet.inherited(e, "font-size");
      const family = sheet.inherited(e, "font-family");
      const chain: El[] = [];
      for (let p: El | null = e; p !== null; p = p.parent) {
        chain.push(p);
      }
      const inside = (c: string) => chain.some((p) => p.classes.has(c));
      if (inside("tasks") && (e.classes.has("task-name") || e.classes.has("band-name"))) {
        seen.names++;
        assert.equal(size, "var(--t-row)", `${name}: ${describe(e)}`);
      }
      if (family === "var(--f-display)") {
        assert.ok(inside("wordmark"), `${name}: ${describe(e)} is in the display face`);
      } else if (family === "var(--f-mono)") {
        assert.ok(chain.some((p) => [...MACHINE].some((s) => selects(s, p))), `${name}: ${describe(e)} is in the code face, and no selector of MACHINE in scripts/css.mjs draws it`);
      } else {
        seen.plain++;
        assert.equal(family, "var(--f-ui)", `${name}: ${describe(e)}`);
      }
    }
  }
  assert.ok(seen.names > 10 && seen.talk > 5 && seen.plain > 100, JSON.stringify(seen));
});
