// What a browser would otherwise paint in colours of its own: a field's example
// text, a round choice and a tick box. Each has the page's colours on every view
// of views.tsx, in pairs of contrast.json, which npm run contrast holds to
// their floors. A check of ui/src finds one that no view draws.
//
// The two round choices over the message box are left out, by name, until
// bunki#618 takes them away and this exemption with them. No other may have that
// name, and the check fails once nothing in ui/src does.
import { strict as assert } from "node:assert";
import { readdirSync, readFileSync } from "node:fs";
import { join } from "node:path";
import { test } from "node:test";
import { act, useState, type ReactElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import ts from "typescript";
import { readStylesheet, readTokens, resolveColours, type ContrastConfig } from "../scripts/css.mjs";
import { MakeForm, type MakeFields } from "../src/MakeForm";
import { QuestionSlot } from "../src/QuestionCard";
import { all, FORCED_RULES, readLive, readMarkup, readSheet, selects, type El, type Sheet, type State } from "./cascade";
import { elements, FakeEvent, installDom, type FakeElement } from "./dom";
import { fields, noFetch, noop, views, type Place } from "./views";

Reflect.set(globalThis, "IS_REACT_ACT_ENVIRONMENT", true);
const dom = installDom();
const { createRoot } = await import("react-dom/client");

const STYLES = "src/styles.css";
const TOKENS = "src/tokens.css";
const css = readFileSync(STYLES, "utf8");
const tokens = readTokens(readFileSync(TOKENS, "utf8"), TOKENS);
const colours = { light: resolveColours(tokens, "light", TOKENS), dark: resolveColours(tokens, "dark", TOKENS) };
const config = JSON.parse(readFileSync("contrast.json", "utf8")) as ContrastConfig;

// LEFT_OUT is the name of the two round choices over the message box, which
// bunki#618 removes.
const LEFT_OUT = "send-mode";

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

const pages = views.map(([name, view, place]): [string, El] => [name, drawn(view, place)]);

const isChoice = (e: El) => e.tag === "input" && ["radio", "checkbox"].includes(e.attrs.get("type") ?? "");

// Page is a stylesheet as the checks ask it: worked out, and by its rules, for
// the boxes the first leaves out (::before and ::placeholder).
interface Page {
  sheet: Sheet;
  // boxed is what the rules for one such box of e say, heavier ones over
  // lighter, then later ones over earlier.
  boxed(e: El, box: "before" | "placeholder"): Map<string, string>;
}

// weight is a selector's: 100 for each class, attribute and pseudo-class, and 1
// for each tag. The page's stylesheet has no ids.
function weight(selector: string): number {
  const plain = selector.replace(/\[[^\]]*\]/g, ".attribute");
  const heavy = plain.match(/\.[\w-]+|:(?!not\(|has\()[a-z-]+/g) ?? [];
  const tags = plain.match(/(?<![\w.:-])[a-z][\w-]*/g) ?? [];
  return heavy.length * 100 + tags.length;
}

function page(text: string): Page {
  const rules = readStylesheet(text, STYLES).flatMap((n) => (n.type === "rule" && n.media === null ? [n] : []));
  return {
    sheet: readSheet(text, STYLES),
    boxed: (e, box) => {
      const own = rules.flatMap((rule, order) => {
        const bases = rule.selectors.filter((s) => s.endsWith(`::${box}`)).map((s) => s.slice(0, -box.length - 2));
        const weights = bases.filter((s) => selects(s, e)).map(weight);
        return weights.length === 0 ? [] : [{ rule, order, weight: Math.max(...weights) }];
      });
      own.sort((a, b) => a.weight - b.weight || a.order - b.order);
      return new Map(own.flatMap(({ rule }) => rule.declarations.map((d): [string, string] => [d.property, d.value])));
    },
  };
}

const committed = page(css);

// token is the token a value comes down to on e, or null when it isn't one.
function token(on: Sheet, e: El, value: string | undefined, state: State | null): string | null {
  const name = /^var\((--[\w-]+)\)$/.exec(value ?? "")?.[1];
  if (name === undefined) {
    return null;
  }
  const next = on.inherited(e, name, state);
  return next !== undefined ? token(on, e, next, state) : colours.light.has(name) ? name : null;
}

// ground is the token of what shows behind e and in it.
function ground(on: Sheet, e: El, state: State | null): string | null {
  for (let p: El | null = e; p !== null; p = p.parent) {
    const value = on.style(p, state).get("background");
    if (value !== undefined && value !== "none") {
      return token(on, p, value, state);
    }
  }
  return null;
}

function hasPair(fg: string, bg: string, kind: "text" | "mark"): boolean {
  return config.pairs.some((p) => p.fg === fg && p.bg === bg && (p.kind === kind || kind === "mark"));
}

// hintProblems is what's wrong with a field's example text.
function hintProblems(on: Page, e: El): string[] {
  const said = on.boxed(e, "placeholder");
  const colour = token(on.sheet, e, said.get("color"), null);
  if (colour === null) {
    return ["its example text has no colour token of its own"];
  }
  const out = said.get("opacity") === "1" ? [] : ["its example text isn't at full opacity"];
  const behind = ground(on.sheet, e, null);
  return behind !== null && hasPair(colour, behind, "text") ? out : [...out, `${colour} on ${behind} (text) isn't a pair of contrast.json`];
}

interface Look {
  edge: string | null;
  fill: string | null;
  mark: string | null;
  // faded says it isn't at full opacity, so its colours aren't the tokens'.
  faded: boolean;
}

// lookOf is a choice's look when it's chosen or not, off or not, and with the
// pointer somewhere. It leaves e as it was.
function lookOf(on: Page, e: El, chosen: boolean, off: boolean, pointer: "none" | "over" | "pressed"): Look {
  const was = { checked: e.checked, off: e.attrs.get("disabled") };
  e.checked = chosen;
  if (off) {
    e.attrs.set("disabled", "");
  } else {
    e.attrs.delete("disabled");
  }
  try {
    const state = pointer === "none" ? null : { on: e, pressed: pointer === "pressed" };
    const style = on.sheet.style(e, state);
    const before = on.boxed(e, "before");
    const own = style.get("appearance") === "none";
    const mark = before.get("background") === "currentColor" && before.get("content") === '""' ? token(on.sheet, e, style.get("color"), state) : null;
    return {
      edge: own ? token(on.sheet, e, style.get("border-color") ?? /var\(--[\w-]+\)$/.exec(style.get("border") ?? "")?.[0], state) : null,
      fill: own ? token(on.sheet, e, style.get("background"), state) : null,
      mark: chosen ? mark : "",
      faded: [style, before].some((s) => (s.get("opacity") ?? "1") !== "1"),
    };
  } finally {
    e.checked = was.checked;
    if (was.off === undefined) {
      e.attrs.delete("disabled");
    } else {
      e.attrs.set("disabled", was.off);
    }
  }
}

// choiceProblems is what's wrong with a round choice's or a tick box's looks.
function choiceProblems(on: Page, e: El): string[] {
  const out: string[] = [];
  const around = e.parent === null ? null : ground(on.sheet, e.parent, null);
  assert.ok(around !== null, "nothing lies behind a choice");
  const at = (name: string, chosen: boolean, off: boolean, pointer: "none" | "over" | "pressed"): [string, Look] => {
    const look = lookOf(on, e, chosen, off, pointer);
    const { edge, fill, mark } = look;
    if (edge === null || fill === null || mark === null) {
      out.push(`${name}, the browser paints its ${[edge === null && "edge", fill === null && "ground", mark === null && "mark"].filter(Boolean).join(", ")}`);
      return [name, look];
    }
    if (look.faded) {
      out.push(`${name}, it isn't at full opacity`);
    }
    const outer = chosen ? fill : edge;
    if (!hasPair(outer, around, "mark")) {
      out.push(`${name}, ${outer} on ${around} (mark) isn't a pair of contrast.json`);
    }
    if (chosen && !hasPair(mark, fill, "mark")) {
      out.push(`${name}, ${mark} on ${fill} (mark) isn't a pair of contrast.json`);
    }
    return [name, look];
  };
  const looks = [false, true].flatMap((c) => {
    const as = c ? "chosen" : "not chosen";
    return [at(`${as}, at rest`, c, false, "none"), at(`${as}, under the pointer`, c, false, "over"), at(`${as}, pressed`, c, false, "pressed"), at(`${as}, off`, c, true, "none")];
  });
  if (out.length > 0) {
    return out;
  }
  // Every two states differ by their edge or ground, whatever the mark says.
  const pairs = looks.flatMap((a, i) => looks.slice(i + 1).map((b): [[string, Look], [string, Look]] => [a, b]));
  for (const mode of ["light", "dark"] as const) {
    const seen = ({ edge, fill }: Look) => [edge, fill].map((t) => colours[mode].get(t ?? "") ?? "none").join(" ");
    out.push(...pairs.filter(([a, b]) => seen(a[1]) === seen(b[1])).map(([a, b]) => `in ${mode}, it looks the same ${a[0]} and ${b[0]}`));
  }
  return out;
}

const hinted = pages.flatMap(([name, root]) => all(root).filter((e) => e.attrs.has("placeholder")).map((e): [string, El] => [name, e]));
const choices = pages.flatMap(([name, root]) => all(root).filter((e) => isChoice(e) && e.attrs.get("name") !== LEFT_OUT).map((e): [string, El] => [name, e]));

const problemsOf = (found: [string, El][], check: (on: Page, e: El) => string[], on: Page) => [...new Set(found.flatMap(([name, e]) => check(on, e).map((p) => `${name}: ${p}`)))];

// planted is the page's stylesheet with one piece of it changed.
function planted(from: string, to: string): Page {
  assert.ok(css.includes(from), `nothing to plant over: ${from}`);
  return page(css.replace(from, to));
}

test("a field's example text has a colour of its own, from a checked pair, at full opacity", () => {
  assert.ok(hinted.length >= 2, `only ${hinted.length} fields with example text were found`);
  assert.deepEqual(problemsOf(hinted, hintProblems, committed), []);

  const rule = ".new-task-field textarea::placeholder {\n  color: var(--ink-3);\n  opacity: 1;\n}";
  const caught = (to: string) => problemsOf(hinted, hintProblems, planted(rule, to)).join("\n");
  assert.match(caught(""), /has no colour token of its own/);
  assert.match(caught(rule.replace("var(--ink-3)", "inherit")), /has no colour token of its own/);
  assert.match(caught(rule.replace("  opacity: 1;\n", "")), /isn't at full opacity/);
  assert.match(caught(rule.replace("--ink-3", "--line")), /--sheet-line on --sheet \(text\) isn't a pair/);
  // A pair for marks is too faint for words.
  assert.match(caught(rule.replace("--ink-3", "--line-strong")), /--line-strong on --sheet \(text\) isn't a pair/);
});

test("a round choice and a tick box have the page's colours at rest, under the pointer, pressed, chosen and off, each from checked pairs and each its own look", () => {
  const types = new Set(choices.map(([, e]) => `${e.attrs.get("type")} in ${e.parent?.parent?.classes.has("question-option") === true ? "a question" : "a form"}`));
  assert.deepEqual([...types].sort(), ["checkbox in a form", "checkbox in a question", "radio in a question"]);
  assert.deepEqual(problemsOf(choices, choiceProblems, committed), []);

  const caught = (from: string, to: string) => problemsOf(choices, choiceProblems, planted(from, to)).join("\n");
  assert.match(caught("  appearance: none;\n", ""), /not chosen, at rest, the browser paints its edge, ground/);
  assert.match(caught("  background: currentColor;\n  clip-path", "  clip-path"), /chosen, at rest, the browser paints its mark/);
  assert.match(caught('78%);\n  content: "";', "78%);\n  content: none;"), /chosen, at rest, the browser paints its mark/);
  // An earlier rule with a heavier selector wins over the page's own.
  const marks = ".question-option input:checked::before,\n.make-trust input:checked::before {\n  background";
  assert.match(caught(marks, `.question-card .question-option input[type="radio"]:checked::before {\n  content: none;\n}\n\n${marks}`), /a session's question: chosen, at rest, the browser paints its mark/);
  assert.match(caught("  appearance: none;\n", "  appearance: none;\n  opacity: 0.4;\n"), /not chosen, at rest, it isn't at full opacity/);
  const over = ".question-option input:enabled:hover,\n.make-trust input:enabled:hover {\n  border-color: var(--accent);\n  background: var(--hover);\n}";
  assert.match(caught(over, ""), /in light, it looks the same not chosen, at rest and not chosen, under the pointer/);
  assert.match(caught(over, over.replace("--accent", "--line")), /not chosen, under the pointer, --sheet-line on --sheet \(mark\) isn't a pair/);
  const press = "  border-color: var(--accent-press);\n  background: var(--accent-press);\n";
  assert.match(caught(press, press.replaceAll("--accent-press", "--accent-hover")), /in dark, it looks the same chosen, under the pointer and chosen, pressed/);
  const off = "  border-color: var(--ink-3);\n  background: var(--ink-3);\n  color: var(--surface);\n";
  assert.match(caught(off, off.replace("--surface", "--line")), /chosen, off, --sheet-line on --ink-3 \(mark\) isn't a pair/);
  assert.match(caught(".question-option input:disabled,\n.make-trust input:disabled {\n  background: var(--sunken);\n}", ""), /looks the same not chosen, at rest and not chosen, off/);
});

// Written is a field of ui/src as it's written: what it says word for word,
// what it has that's worked out, whether it takes a whole object of attributes,
// and the class of what's around it.
interface Written {
  where: string;
  tag: string;
  said: Map<string, string>;
  has: string[];
  spread: boolean;
  around: string | null;
}

function written(file: string, source: string): Written[] {
  const tree = ts.createSourceFile(file, source, ts.ScriptTarget.Latest, true, ts.ScriptKind.TSX);
  const out: Written[] = [];
  const attributes = (e: ts.JsxOpeningLikeElement) => {
    const said = new Map<string, string>();
    const has: string[] = [];
    for (const a of e.attributes.properties) {
      if (ts.isJsxAttribute(a)) {
        const name = a.name.getText(tree);
        if (a.initializer !== undefined && ts.isStringLiteral(a.initializer)) {
          said.set(name, a.initializer.text);
        } else {
          has.push(name);
        }
      }
    }
    return { said, has };
  };
  const visit = (node: ts.Node, around: string | null) => {
    const opening = ts.isJsxElement(node) ? node.openingElement : ts.isJsxSelfClosingElement(node) ? node : null;
    let inside = around;
    if (opening !== null) {
      const { said, has } = attributes(opening);
      const tag = opening.tagName.getText(tree);
      const type = said.get("type");
      const spread = (tag === "input" || tag === "textarea") && opening.attributes.properties.some(ts.isJsxSpreadAttribute);
      const choice = tag === "input" && (has.includes("type") || type === "radio" || type === "checkbox");
      if (choice || spread || (/^[a-z]/.test(tag) && (said.has("placeholder") || has.includes("placeholder")))) {
        const { line } = tree.getLineAndCharacterOfPosition(opening.getStart(tree));
        out.push({ where: `${file}:${line + 1}`, tag, said, has, spread, around });
      }
      inside = said.get("className") ?? around;
    }
    ts.forEachChild(node, (child) => visit(child, inside));
  };
  visit(tree, null);
  return out;
}

// notDrawn are the written fields that no view draws, and those that can't be
// told from another: with a whole object of attributes, or with no id, name,
// example text or class around them in so many words.
function notDrawn(found: Written[]): string[] {
  const fieldsDrawn = [...hinted, ...choices].map(([, e]) => e);
  const under = (e: El, names: string) => {
    for (let p = e.parent; p !== null; p = p.parent) {
      if (names.split(/\s+/).every((n) => p?.classes.has(n))) {
        return true;
      }
    }
    return false;
  };
  const vague = (w: Written) => w.spread || (w.around === null && !["id", "name", "placeholder"].some((n) => w.said.has(n)));
  const is = (w: Written, e: El) =>
    e.tag === w.tag &&
    ["id", "type", "name", "placeholder"].every((n) => !w.said.has(n) || e.attrs.get(n) === w.said.get(n)) &&
    ["type", "name", "placeholder"].every((n) => !w.has.includes(n) || e.attrs.has(n)) &&
    (w.around === null || under(e, w.around));
  return found.flatMap((w) => (vague(w) ? [`${w.where}: this ${w.tag} can't be told from another`] : fieldsDrawn.some((e) => is(w, e)) ? [] : [`${w.where}: no view draws this ${w.tag}`]));
}

const isLeftOut = (w: Written) => w.said.get("name") === LEFT_OUT;

// leftOutProblems is what's wrong with the two that are left out: they're one
// input of MessageBox.tsx, which its option(...) draws once for each call.
function leftOutProblems(sources: [string, string][]): string[] {
  const inputs = sources.flatMap(([file, source]) => written(file, source)).filter(isLeftOut);
  if (inputs.length === 0) {
    return [`nothing is named ${LEFT_OUT} now, so take it out of this check`];
  }
  const files = inputs.map((w) => `${w.where.replace(/:\d+$/, "")} ${w.said.get("type")}`);
  const calls = sources.filter(([file]) => file === "src/MessageBox.tsx").flatMap(([, source]) => [...source.matchAll(/\boption\(([^,)]*),/g)].map((m) => m[1]));
  const is = `${files.join(", ")} for ${calls.join(", ")}`;
  return is === 'src/MessageBox.tsx radio for "hold", "interrupt"' ? [] : [`only the two over the message box may be named ${LEFT_OUT}, and these are: ${is}`];
}

test("every field with example text, round choice and tick box in ui/src is on a view, but for the two over the message box while they're there", () => {
  const sources = readdirSync("src").filter((f) => f.endsWith(".tsx")).map((f): [string, string] => [join("src", f), readFileSync(join("src", f), "utf8")]);
  const found = sources.flatMap(([file, source]) => written(file, source)).filter((w) => !isLeftOut(w));
  assert.ok(found.length >= 6, `only ${found.length} were read`);
  assert.deepEqual(notDrawn(found), []);

  assert.deepEqual(leftOutProblems(sources), []);
  const box = (from: string, to: string) => leftOutProblems(sources.map(([file, source]) => [file, file === "src/MessageBox.tsx" ? source.replace(from, to) : source])).join("\n");
  assert.match(leftOutProblems([...sources, ["src/Plant.tsx", `export const P = () => <input type="checkbox" name="${LEFT_OUT}" />;`]]).join("\n"), /only the two .*src\/Plant\.tsx checkbox/);
  assert.match(box('{option("hold",', '{option("later", "Later")}\n{option("hold",'), /only the two .*"later", "hold", "interrupt"/);
  assert.match(box(`name="${LEFT_OUT}"`, 'name="other"'), /nothing is named send-mode now/);

  const plant = (jsx: string) => notDrawn(written("src/Plant.tsx", `export const P = () => <div className="plant">${jsx}</div>;`)).length;
  assert.equal(plant('<input type="checkbox" id="planted" />'), 1);
  assert.equal(plant("<input type={type} name={id} />"), 1);
  assert.equal(plant('<textarea placeholder="planted" />'), 1);
  assert.equal(plant("<input placeholder={HINT} />"), 1);
  assert.equal(plant('<input type="text" />'), 0);
  const vague = (jsx: string) => notDrawn(written("src/Plant.tsx", `export const P = () => ${jsx};`)).join("\n");
  assert.match(vague('<input type="checkbox" checked={on} />'), /can't be told from another/);
  assert.match(vague("<input {...rest} />"), /can't be told from another/);
  assert.match(vague('<div className="make-trust"><input type="checkbox" {...rest} /></div>'), /can't be told from another/);
});

// live draws view, hands over what's on the page, and takes it away.
async function live(view: ReactElement, use: (container: FakeElement) => Promise<void>): Promise<void> {
  const container = dom.document.createElement("main");
  container.setAttribute("class", "column main sheet");
  dom.document.body.appendChild(container);
  const root = createRoot(container as unknown as Element);
  await act(async () => {
    root.render(view);
  });
  try {
    await use(container);
  } finally {
    await act(async () => {
      root.unmount();
    });
    container.remove();
  }
}

// click chooses a box as a browser does: its checked turns before the page hears.
async function click(box: FakeElement, checked: boolean): Promise<void> {
  Reflect.set(box, "checked", checked);
  await act(async () => {
    box.dispatchEvent(new FakeEvent("click"));
  });
}

// fills is the ground of each round choice and tick box on the page now.
const fills = (container: FakeElement) =>
  all(readLive(container))
    .filter(isChoice)
    .map((e) => ground(committed.sheet, e, null));

test("a click that chooses changes the look, though the element's attribute stays as it was", async () => {
  const boxes = (container: FakeElement) => elements(container).filter((e) => e.localName === "input" && ["radio", "checkbox"].includes(String(Reflect.get(e, "type"))));
  const question = { id: "q", raised_at: "2026-11-30T10:00:00Z", questions: [{ header: "", text: "Which one?", multiple: false, options: [{ label: "One", description: "" }, { label: "Two", description: "" }] }] };
  await live(<QuestionSlot question={question} onAnswer={() => Promise.reject(new Error("no answer in this test"))} />, async (container) => {
    assert.deepEqual(fills(container), ["--sheet", "--sheet", "--sheet"]);
    const attributes = boxes(container).map((b) => b.hasAttribute("checked"));
    await click(boxes(container)[1]!, true);
    assert.deepEqual(fills(container), ["--sheet", "--accent", "--sheet"]);
    assert.deepEqual(boxes(container).map((b) => b.hasAttribute("checked")), attributes);
  });
  function Form() {
    const [now, setNow] = useState<MakeFields>(fields);
    return <MakeForm fetchFn={noFetch} fields={now} notice={null} onChange={setNow} onNotice={noop} onBack={noop} onStarted={noop} />;
  }
  await live(<Form />, async (container) => {
    assert.deepEqual(fills(container), ["--accent"]);
    await click(boxes(container)[0]!, false);
    assert.deepEqual(fills(container), ["--sheet"]);
  });
});

test("under forced colours only the round choices and tick boxes go back to the browser, and any other rule there is refused", () => {
  const forced = readStylesheet(css, STYLES).flatMap((n) => (n.type === "rule" && n.media === "(forced-colors: active)" ? [`${n.selectors.join(", ")} { ${n.declarations.map((d) => `${d.property}: ${d.value}`).join("; ")} }`] : []));
  assert.deepEqual(forced, [".question-option input, .make-trust input { appearance: auto }", ".question-option input:checked::before, .make-trust input:checked::before { content: none }"]);
  // Every entry of the list is a rule the page has, so none outlives its rule.
  assert.deepEqual(Object.entries(FORCED_RULES).map(([selectors, said]) => `${selectors} { ${said} }`), forced);
  const under = (rule: string) => () => readSheet(`${css}\n@media (forced-colors: active) {\n  ${rule}\n}\n`, "plant.css");
  const refused = /under @media \(forced-colors: active\) is outside what this reads/;
  assert.throws(under(".new-task button {\n    border-color: transparent;\n  }"), refused);
  assert.throws(under(".new-task-field input {\n    appearance: auto;\n  }"), refused);
  assert.throws(under("input {\n    appearance: auto;\n  }"), refused);
  assert.throws(under(".question-option input, .make-trust input, .task {\n    appearance: auto;\n  }"), refused);
  assert.throws(under(".question-option input, .make-trust input {\n    opacity: 0;\n  }"), refused);
  assert.doesNotThrow(under(".question-option input, .make-trust input {\n    appearance: auto;\n  }"));
  const mark = ".question-option input:checked::before, .make-trust input:checked::before";
  assert.throws(under(`${mark} {\n    opacity: 0;\n  }`), refused);
  assert.throws(under(`${mark} {\n    content: none;\n    background: transparent;\n  }`), refused);
  assert.throws(under(`${mark}, .task::before {\n    content: none;\n  }`), refused);
  assert.throws(under(".question-option input::before, .make-trust input::before {\n    content: none;\n  }"), refused);
  assert.doesNotThrow(under(`${mark} {\n    content: none;\n  }`));
});
