// The permission card and the band's entries against the visual design's
// own rules for them (docs/wireframes/visual-design/index.html): the card's
// gold top edge, surface fill and buttons, and an entry's gold left edge and
// fill. Both sides are read as declarations, so a rule passes on its values,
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

test("a band entry takes the design's gold left edge, its fill, its corners and its spacing", () => {
  const att = designRule(".att");
  assert.equal(att.get("background"), "var(--rail-waiting-tint)", "the design's entry fill is the token");
  same(".band-entry", att, ["border-left", "background", "border-radius", "padding"]);
  assert.equal(ours(".band-entry").get("border"), "0", "an entry has no edge but the gold one");
  same(".band-entry.selected", designRule(".att.sel"), ["background"]);
  // The Waiting diamond's knocked-out parts take the fill they sit on.
  assert.equal(ours(".tasks .band-entry .mark-knock").get("fill"), "var(--rail-waiting-tint)");
  assert.equal(ours(".tasks .band-entry.selected .mark-knock").get("fill"), "var(--rail-selected)");
});

test("the band's count is the design's gold pill", () => {
  const pill = designRule(".pill");
  same(".band-waiting .band-count", pill, ["background", "color", "border-radius"]);
});

test("the permission card takes the design's gold top edge, surface fill, border, corners and buttons", () => {
  const card = designRule(".card");
  assert.equal(card.get("border-top"), "4px solid var(--waiting-fill)");
  same(".permission-card", card, ["border", "border-top", "border-radius", "background", "padding", "max-width", "box-shadow"]);

  const cmd = designRule(".card .cmd");
  same(".permission-card .text", cmd, ["background", "border-radius", "font-family", "color"]);

  const button = designRule(".b");
  same(".permission-card .actions button", button, ["border", "border-radius", "background", "color", "font-weight"]);
  const allow = designRule(".b.allow");
  same(".permission-card .actions .permission-allow", allow, ["background", "color", "border-color"]);
});

test("on the card only its top edge is gold", () => {
  const gold = /var\(--(waiting(-[a-z0-9-]+)?|on-waiting-fill|rail-waiting(-tint)?)\)/;
  const golden = rules
    .filter((r) => r.selectors.some((s) => s.includes(".permission-card")))
    .flatMap((r) => r.declarations.filter((d) => gold.test(d.value)).map((d) => `${r.selectors.join(", ")} { ${d.property}: ${d.value} }`));
  assert.deepEqual(golden, [".permission-card { border-top: 4px solid var(--waiting-fill) }"]);
});
