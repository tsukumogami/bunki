// The permission card, the count and the Waiting screen's cards against the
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

test("a tree's card on the Waiting screen takes the permission card's edges and fill", () => {
  same(".waiting-screen .home-tree", designRule(".card"), ["border", "border-top", "background"]);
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
  const gold = /var\(--(waiting(-[a-z0-9-]+)?|on-waiting-fill|rail-waiting(-[a-z0-9-]+)?)\)/;
  const golden = rules
    .filter((r) => r.selectors.some((s) => s.includes(".permission-card")))
    .flatMap((r) => r.declarations.filter((d) => gold.test(d.value)).map((d) => `${r.selectors.join(", ")} { ${d.property}: ${d.value} }`));
  assert.deepEqual(golden, [".permission-card { border-top: 4px solid var(--waiting-fill) }"]);
});
