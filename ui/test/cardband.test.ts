// The permission card, the question card, the count and the Waiting screen's cards against the
// visual design's own rules (docs/wireframes/visual-design/index.html): the
// card's gold top edge, surface fill and buttons, and the count's gold pill. Both sides are read as declarations, so a rule passes on its values,
// not on how it's written.
import { strict as assert } from "node:assert";
import { readFileSync } from "node:fs";
import { test } from "node:test";
import { readStylesheet, type CssNode } from "../scripts/css.mjs";

const DESIGN = readFileSync("../docs/wireframes/visual-design/index.html", "utf8");
const STYLES = "src/styles.css";

type Rule = Extract<CssNode, { type: "rule" }>;
const rules = readStylesheet(readFileSync(STYLES, "utf8"), STYLES).filter((n): n is Rule => n.type === "rule");

// designRule is the design's one-line rule for selector, as property to value.
function designRule(selector: string): Map<string, string> {
  const at = DESIGN.indexOf(`\n${selector}{`);
  assert.ok(at >= 0, `the design has no ${selector} rule`);
  const body = DESIGN.slice(at + selector.length + 2, DESIGN.indexOf("}", at));
  return new Map(
    body
      .split(";")
      .filter((d) => d.includes(":"))
      .map((d) => [d.slice(0, d.indexOf(":")).trim(), d.slice(d.indexOf(":") + 1).trim()]),
  );
}

// ours is the page's declarations for selector, the last one winning.
function ours(selector: string): Map<string, string> {
  const found = rules.filter((r) => r.selectors.includes(selector));
  assert.ok(found.length > 0, `styles.css has no ${selector} rule`);
  return new Map(found.flatMap((r) => r.declarations.map((d): [string, string] => [d.property, d.value])));
}

// same asserts that ours holds each of the design's properties named, with
// the design's value. Spaces inside a value don't count.
function same(selector: string, design: Map<string, string>, properties: string[]): void {
  const page = ours(selector);
  const flat = (v: string | undefined) => v?.replace(/\s+/g, " ").replace(/\s*,\s*/g, ",");
  for (const p of properties) {
    assert.equal(flat(page.get(p)), flat(design.get(p)), `${selector} ${p} isn't the design's`);
  }
}

test("the count is the design's gold pill while a session waits", () => {
  same(".rail-count.someone", designRule(".pill"), ["background", "color"]);
});

test("a session's card on the Waiting screen takes the permission card's edges and fill", () => {
  same(".waiting-card", designRule(".card"), ["border", "border-top", "border-radius", "background", "padding", "box-shadow"]);
});

test("the hand-off notice has the cards' plain line and corners, without the gold edge", () => {
  same(".hand-off", designRule(".card"), ["border", "border-radius"]);
  assert.equal(ours(".hand-off").get("border-top"), undefined);
});

test("the permission card and the question card take the design's gold top edge, surface fill, border, corners and buttons", () => {
  const card = designRule(".card");
  assert.equal(card.get("border-top"), "3px solid var(--waiting-fill)");
  for (const asks of [".permission-card", ".question-card"]) {
    same(asks, card, ["border", "border-top", "border-radius", "background", "padding", "max-width", "box-shadow"]);
    assert.equal(ours(asks).get("box-sizing"), "border-box", `${asks}'s width holds its edges, as the design's does`);
  }

  const cmd = designRule(".card .cmd");
  same(".permission-card .text", cmd, ["background", "border", "border-radius", "padding", "font-family", "color"]);
  same(".question-words", cmd, ["background", "border", "border-radius", "padding"]);

  const button = designRule(".b");
  same(".permission-card .actions button", button, ["border", "border-radius", "padding", "background", "color", "font-weight"]);
  for (const other of [".question-actions button", ".cut-more button", ".to-newest button", ".waiting-open"]) {
    same(other, button, ["border-radius", "padding", "font-weight"]);
  }
  const allow = designRule(".b.allow");
  same(".permission-card .actions .permission-allow", allow, ["background", "color", "border-color"]);
});

test("the buttons that answer a question and the box of a command to run take the design's buttons and command box", () => {
  same(".ask-options button", designRule(".b"), ["border", "border-radius", "padding", "background", "color", "font-weight"]);
  same(".ask-options .primary", designRule(".b.allow"), ["background", "color", "border-color"]);
  same(".ask-run code", designRule(".card .cmd"), ["background", "border", "border-radius", "padding"]);
  assert.equal(ours(".answered-card").get("padding"), ours(".waiting-card").get("padding"), "nothing moves as a card stops waiting");
});

test("a question's words are text like the messages, in their shaded block, and only a choice's preview is in the code font", () => {
  const face = (selector: string) => ["font-family", "font-size", "line-height"].map((p) => ours(selector).get(p));
  const small = [undefined, "var(--t-word)", "var(--lh-word)"];
  assert.deepEqual(face(".question-words"), [undefined, "var(--t-talk)", "var(--lh-talk)"]);
  assert.deepEqual(face(".question-header"), small);
  assert.deepEqual(face(".question-card .question-about"), small);
  assert.deepEqual(face(".question-card .question-preview"), ["var(--f-mono)", "var(--t-mono)", "var(--lh-mono)"]);
  assert.equal(ours(".question-label").get("font-weight"), "700");
  assert.equal(ours(".question-words").get("white-space"), "pre-wrap", "spaces and line breaks show as the session wrote them");
});

// The lint lets a selector take gold for the card's class in it, so this holds
// that no rule for a part of a card does.
test("on a card only its top edge is gold", () => {
  const gold = /var\(--(waiting(-[a-z0-9-]+)?|on-waiting-fill|rail-waiting(-[a-z0-9-]+)?)\)/;
  const golden = (card: string) =>
    rules
      .filter((r) => r.selectors.some((s) => s.includes(card)))
      .flatMap((r) => r.declarations.filter((d) => gold.test(d.value)).map((d) => `${r.selectors.join(", ")} { ${d.property}: ${d.value} }`));
  for (const card of [".permission-card", ".question-card"]) {
    assert.deepEqual(golden(card), [`${card} { border-top: 3px solid var(--waiting-fill) }`]);
  }
});
