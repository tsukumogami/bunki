// The one sheet every screen lies on, and the panel around it: which element
// has the sheet's look, that no other has it, and what the stylesheet draws.
// The fake DOM lays nothing out, so the look is read from the stylesheet.
import { strict as assert } from "node:assert";
import { readFileSync } from "node:fs";
import { test } from "node:test";
import { readStylesheet, readTokens, resolveColours, type ContrastConfig, type CssNode } from "../scripts/css.mjs";
import { GUTTER } from "../src/frameShape";
import { byClass, one, same, withPage } from "./framepage";

type Rule = Extract<CssNode, { type: "rule" }>;
const STYLES = "src/styles.css";
const TOKENS = "src/tokens.css";
const LOW = "(max-height: 420px)";
const rules = readStylesheet(readFileSync(STYLES, "utf8"), STYLES).filter((n): n is Rule => n.type === "rule");
const tokens = readTokens(readFileSync(TOKENS, "utf8"), TOKENS);
const config = JSON.parse(readFileSync("contrast.json", "utf8")) as ContrastConfig;

// of is what the rules for exactly this selector set, the last one winning.
function of(selector: string, media: string | null = null): Record<string, string> {
  const found = rules.filter((r) => r.media === media && r.selectors.includes(selector));
  return Object.fromEntries(found.flatMap((r) => r.declarations.map((d) => [d.property, d.value])));
}

test("the home view, Waiting, a conversation and the new-session form all lie on one sheet, which stays the same element", async () => {
  await withPage({ width: 1600 }, async (page) => {
    const sheet = one(page.root, "sheet");
    assert.equal(sheet.localName, "main");
    const holds = (name: string) => {
      same(one(page.root, "sheet"), sheet, `the sheet under ${name}`);
      assert.equal(page.view, name);
      assert.ok(byClass(sheet, name).length > 0, `${name} isn't on the sheet`);
    };
    holds("home");
    await page.click(page.row("one"));
    holds("conversation");
    await page.click(one(page.root, "rail-new"));
    holds("new-task");
    await page.click(page.fold);
    assert.equal(page.left, "bar");
    holds("new-task");
    await page.click(page.icon("Waiting"));
    holds("waiting-screen");
  });
});

test("nothing but the sheet has its ground, its edge or its shadow, and the form has no frame of its own", () => {
  const users = (name: string) => rules.filter((r) => r.declarations.some((d) => d.value.includes(`var(${name})`))).flatMap((r) => r.selectors);
  for (const name of ["--sheet", "--sheet-line", "--sheet-top", "--sheet-shade", "--sheet-shade-far", "--sheet-sunken", "--sheet-hover", "--sheet-press"]) {
    assert.deepEqual([...new Set(users(name))], [".sheet"], name);
  }
  assert.deepEqual(
    ["border", "border-radius", "background", "box-shadow", "padding"].filter((p) => of(".main .new-task")[p] !== undefined),
    [],
  );
});

test("the title bar and the left side show the layout's own ground, with no line at the list's edge", () => {
  assert.equal(of(".layout")["background"], "var(--rail)");
  for (const selector of [".topbar", ".tasks", ".setup-band"]) {
    const drawn = Object.keys(of(selector)).filter((p) => /^(background|border|box-shadow|outline)/.test(p));
    assert.deepEqual(drawn, [], `${selector} draws a ground or a line of its own`);
    // Over the sheet's shadow, which would fall on their words otherwise.
    assert.deepEqual([of(selector)["position"], of(selector)["z-index"]], ["relative", "1"], selector);
  }
  assert.equal(of(".tasks.over")["background"], "var(--rail)", "the page shows through the list that lies over it");
  // The sheet's edge lies a pixel above the sheet, where the list would leave it.
  // The list's own edge comes second, so its top is covered too.
  assert.equal(of(".tasks.over")["box-shadow"], "0 -2px 0 var(--rail), 0 0 0 1px var(--rail-line)");
  assert.equal(of(".tasks.over")["margin-bottom"], "var(--s-2)", "the list doesn't end where the sheet ends");
  // Its shadow is an element of its own, and has the same corners.
  assert.equal(of(".tasks.over")["border-radius"], "0 var(--r-3) var(--r-3) 0");
  assert.equal(of(".tasks.over::before")["border-radius"], "inherit");
});

test("the sheet's edge takes no room, and the panel shows beside and below it", () => {
  const { border, "border-radius": radius, "box-shadow": shadow, background, overflow } = of(".sheet");
  assert.deepEqual({ border, radius, background, overflow }, { border: undefined, radius: "var(--r-3)", background: "var(--sheet)", overflow: undefined });
  assert.ok(shadow?.includes("0 0 0 1px var(--sheet-line)"), "the sheet has no edge line");
  assert.equal(of(".main")["margin"], "0 var(--s-2) var(--s-2) 0");
  assert.equal(of(".main")["border"], undefined);
  // frameOf counts the margin when it decides whether the list has room.
  assert.equal(tokens.light.get("--s-2")?.value, `${GUTTER}px`);
});

test("in a low window the sheet and a list laid over it reach the window's lower edge, and nothing else changes", () => {
  for (const selector of [".main", ".tasks.over"]) {
    assert.deepEqual(of(selector, LOW), { "margin-bottom": "0", "border-bottom-right-radius": "0", "border-bottom-left-radius": "0" }, selector);
  }
  assert.deepEqual(
    rules.filter((r) => r.media === LOW).flatMap((r) => r.selectors),
    [".main", ".tasks.over"],
  );
});

test("a scrollbar that takes room has no track, which would cover the sheet's corners", () => {
  assert.equal(of(".layout")["scrollbar-color"], "var(--line-strong) transparent");
  assert.equal(of(".column")["overflow-y"], "auto");
  const others = rules.filter((r) => r.declarations.some((d) => d.property.startsWith("scrollbar"))).flatMap((r) => r.selectors);
  assert.deepEqual(others, [".layout"]);
});

test("the sheet and the panel are two colours in light and in dark", () => {
  for (const mode of ["light", "dark"] as const) {
    const colours = resolveColours(tokens, mode, TOKENS);
    assert.notEqual(colours.get("--sheet"), colours.get("--rail"), mode);
    assert.notEqual(colours.get("--sheet-line"), colours.get("--sheet"), mode);
    assert.notEqual(colours.get("--sheet-line"), colours.get("--rail"), mode);
  }
});

test("what lies on the sheet takes its grounds from it, and each pair of a main surface is checked on the sheet too", () => {
  const given = of(".sheet");
  const grounds: Record<string, string> = { "--canvas": "--sheet", "--surface": "--sheet", "--sunken": "--sheet-sunken", "--main-hover": "--sheet-hover", "--main-press": "--sheet-press" };
  for (const [name, own] of [["--canvas", "--sheet"], ["--surface", "--sheet"], ["--knock", "--sheet"], ["--line", "--sheet-line"], ["--sunken", "--sheet-sunken"], ["--hover", "--sheet-hover"], ["--press", "--sheet-press"]] as const) {
    assert.equal(given[name], `var(${own})`, name);
  }
  const lacking = config.pairs
    .map((p) => ({ fg: grounds[p.fg] ?? p.fg, bg: grounds[p.bg] ?? p.bg, kind: p.kind }))
    .filter((want) => !config.pairs.some((p) => p.fg === want.fg && p.bg === want.bg && p.kind === want.kind));
  assert.deepEqual(lacking, []);
});
