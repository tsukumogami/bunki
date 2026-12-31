// The one sheet every screen lies on, and the panel around it: which element
// has the sheet's look, that no other has it, and what the stylesheet draws.
// The fake DOM lays nothing out, so the look is read from the stylesheet.
import { strict as assert } from "node:assert";
import { readFileSync } from "node:fs";
import { test } from "node:test";
import { contrastRatio, readStylesheet, readTokens, resolveColours, type ContrastConfig, type CssNode } from "../scripts/css.mjs";
import { GUTTER } from "../src/frameShape";
import { byClass, one, same, withPage } from "./framepage";

type Rule = Extract<CssNode, { type: "rule" }>;
const STYLES = "src/styles.css";
const TOKENS = "src/tokens.css";
const LOW = "(max-height: 420px)";
const DARK = "(prefers-color-scheme: dark)";
const css = readFileSync(STYLES, "utf8");
const rulesOf = (text: string) => readStylesheet(text, STYLES).filter((n): n is Rule => n.type === "rule");
const rules = rulesOf(css);
const tokens = readTokens(readFileSync(TOKENS, "utf8"), TOKENS);
const config = JSON.parse(readFileSync("contrast.json", "utf8")) as ContrastConfig;

// of is what the rules for exactly this selector set, the last one winning.
function of(selector: string, media: string | null = null, from: Rule[] = rules): Record<string, string> {
  const found = from.filter((r) => r.media === media && r.selectors.includes(selector));
  return Object.fromEntries(found.flatMap((r) => r.declarations.map((d) => [d.property, d.value])));
}

test("Overview, Waiting, a conversation and the new-session form all lie on one sheet, which stays the same element", async () => {
  await withPage({ width: 1600 }, async (page) => {
    const sheet = one(page.root, "sheet");
    assert.equal(sheet.localName, "main");
    const holds = (name: string) => {
      same(one(page.root, "sheet"), sheet, `the sheet under ${name}`);
      assert.equal(page.view, name);
      assert.ok(byClass(sheet, name).length > 0, `${name} isn't on the sheet`);
    };
    holds("overview");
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

test("nothing but the sheet has its ground, its edge or its shadow, but for the card beside a row, the title bar's menu and a box in the Output tab, and the form has no frame of its own", () => {
  const users = (name: string) => rules.filter((r) => r.declarations.some((d) => d.value.includes(`var(${name})`))).flatMap((r) => r.selectors);
  // The card beside a row lies on the page as a small sheet: it has the sheet's
  // ground, which its state's shape is knocked out in too, and its edge.
  // The drawing gives the Output tab's boxes, which lie on the panel, the sheet's sunken ground.
  const others: Record<string, string[]> = { "--sheet": [".row-card", ".row-card .mark-knock"], "--sheet-line": [".row-card"], "--sheet-sunken": [".output-text", ".output-calls"] };
  // The menu under the workspace's name takes the sheet's grounds, edge and
  // fills by the sheet's own rule, and none of its shadows.
  const menu = ["--sheet", "--sheet-line", "--sheet-sunken", "--sheet-hover", "--sheet-press"];
  for (const name of ["--sheet", "--sheet-line", "--sheet-top", "--sheet-shade", "--sheet-shade-far", "--sheet-sunken", "--sheet-hover", "--sheet-press"]) {
    assert.deepEqual([...new Set(users(name))], [".sheet", ...(menu.includes(name) ? [".workspace-menu"] : []), ...(others[name] ?? [])], name);
  }
  // The one ground that lies on the sheet is under what was sent to a session, or
  // waits to be.
  assert.deepEqual(users("--sheet-bubble"), [".prompt > .text", ".conversation-own > .held > .text"]);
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
  // It has an edge where it isn't the window's own, down to the window's lower end.
  assert.deepEqual([of(".tasks.over")["border"], of(".tasks.over")["border-left"]], ["1px solid var(--rail-line)", "0"]);
  assert.equal(of(".tasks.over")["margin-bottom"], undefined, "the list ends before the window does");
  // Its shadow is an element of its own, and has the same corners.
  assert.equal(of(".tasks.over")["border-radius"], "0 var(--r-3) var(--r-3) 0");
  assert.equal(of(".tasks.over::before")["border-radius"], "inherit");
});

test("the sheet's edge takes a pixel of room, so nothing on the sheet covers it, and the panel shows beside and below it", () => {
  const { border, "border-radius": radius, background, overflow } = of(".sheet");
  assert.deepEqual({ border, radius, background, overflow }, { border: "1px solid var(--sheet-line)", radius: "var(--r-3)", background: "var(--sheet)", overflow: undefined });
  assert.equal(of(".main")["margin"], "0 var(--s-2) var(--s-2) 0");
  assert.equal(of(".main")["border"], undefined);
  // frameOf counts the margin when it decides whether the list has room.
  assert.equal(tokens.light.get("--s-2")?.value, `${GUTTER}px`);
});

test("in dark the sheet's near shadow is 3 pixels soft, and its light upper line and its far shadow are there too", () => {
  const holds = (from: Rule[]) =>
    assert.deepEqual(of(".sheet", DARK, from), { "box-shadow": "inset 0 1px 0 var(--sheet-top), 0 1px 3px var(--sheet-shade), 0 10px 28px var(--sheet-shade-far)" });
  holds(rules);
  assert.throws(() => holds(rulesOf(`${css}\n@media ${DARK} {\n .sheet {\n box-shadow: none;\n }\n}`)), "a sheet without a shadow passes");
});

test("in a low window the sheet, the pane in its place and a list laid over it reach the window's lower edge, and nothing else changes", () => {
  for (const selector of [".main", ".pane.over", ".tasks.over"]) {
    assert.deepEqual(of(selector, LOW), { "margin-bottom": "0", "border-bottom-width": "0", "border-bottom-right-radius": "0", "border-bottom-left-radius": "0" }, selector);
  }
  assert.deepEqual(
    rules.filter((r) => r.media === LOW).flatMap((r) => r.selectors),
    [".main", ".pane.over", ".tasks.over"],
  );
  // The pane's own rules come later in the file, so an edge there would win.
  assert.deepEqual(of(".pane.over"), { "--picked": "var(--accent-tint)", "grid-column": "2", margin: "0 var(--s-2) var(--s-2) 0", overflow: "hidden" });
});

test("a scrollbar that takes room has no track, which would cover the sheet's corners", () => {
  assert.equal(of(".layout")["scrollbar-color"], "var(--line-strong) transparent");
  assert.equal(of(".column")["overflow-y"], "auto");
  const others = rules.filter((r) => r.declarations.some((d) => d.property.startsWith("scrollbar"))).flatMap((r) => r.selectors);
  // The list's own bar lies beside its rows, on the left side's ground. The
  // conversation's, the setup band's over one and the pane's are thin, and so is each
  // box in them that scrolls.
  // What lies under the conversation would take the colour from it, so it has the window's.
  const talk = [".conversation", ".conversation-column", ".conversation-column .markdown pre", ".conversation-column .table-scroll", ".conversation-column .question-preview", ".conversation-column textarea"];
  const pane = [".pane-body"];
  const band = [".layout:has(.conversation) > .setup-band"];
  assert.deepEqual(others, [".layout", ".rail-scroll", ".task-list .rail-scroll", ...talk, ".conversation-foot", ...band, ...pane]);
  assert.deepEqual([of(".conversation-foot")["scrollbar-width"], of(".conversation-foot")["scrollbar-color"]], [undefined, of(".layout")["scrollbar-color"]]);
  assert.equal(of(".rail-scroll")["scrollbar-color"], "var(--rail-line) transparent");
  // On the sheet --line is the sheet's own.
  for (const [selectors, colour] of [[talk, "--line"], [band, "--rail-line"], [pane, "--rail-line"]] as const) {
    for (const s of selectors) {
      assert.deepEqual([of(s)["scrollbar-width"], of(s)["scrollbar-color"]], ["thin", `var(${colour}) transparent`], s);
    }
  }
  assert.deepEqual(rules.flatMap((r) => r.selectors.filter((s) => s.includes("::-webkit-scrollbar"))), [
    ".task-list .rail-scroll::-webkit-scrollbar",
    ".task-list .rail-scroll::-webkit-scrollbar-thumb",
  ], "nothing draws a track");
});

// An edge or a corner that some other rule gives one of the window's regions, in
// any window, would undo the ones above without changing them.
test("no other rule gives a region of the window an edge, corners, a shadow or another way to scroll", () => {
  const regions = /\.(layout|topbar|setup-band|column|tasks|main|sheet)(?![\w-])[^\s>+~]*$/;
  const drawn = /^(border|outline|box-shadow|overflow)/;
  const found = rules.flatMap((r) =>
    r.selectors.filter((s) => regions.test(s)).flatMap((s) => r.declarations.filter((d) => drawn.test(d.property)).map((d) => `${r.media ?? ""}${s} ${d.property}`)),
  );
  assert.deepEqual(found.sort(), [
    ...[".main", ".tasks.over"].flatMap((s) => [`${LOW}${s} border-bottom-left-radius`, `${LOW}${s} border-bottom-right-radius`, `${LOW}${s} border-bottom-width`]),
    // Over a conversation the setup band scrolls when the window is too low for both.
    ".layout:has(.conversation) > .setup-band overflow-y",
    ".column overflow-y",
    ".main:focus outline",
    // A conversation's own parts scroll, and the sheet still cuts them off at its corners.
    ".main:has(.conversation) overflow-y",
    ".sheet border",
    ".sheet border-radius",
    ".sheet box-shadow",
    "(prefers-color-scheme: dark).sheet box-shadow",
    ".tasks overflow",
    ".tasks.over border",
    ".tasks.over border-left",
    ".tasks.over border-radius",
    ".tasks.over::before border-radius",
    ".tasks.over::before box-shadow",
  ].sort());
});

test("the sheet stands apart from the panel in light and in dark, and its edge from both", () => {
  for (const mode of ["light", "dark"] as const) {
    const colours = resolveColours(tokens, mode, TOKENS);
    const apart = (a: string, b: string) => contrastRatio(colours.get(a) ?? "", colours.get(b) ?? "");
    // The two grounds were 1.01 to 1 in dark before the sheet.
    for (const [a, b] of [["--sheet", "--rail"], ["--sheet-line", "--sheet"], ["--sheet-line", "--rail"]] as const) {
      assert.ok(apart(a, b) >= 1.15, `${a} on ${b} is ${apart(a, b).toFixed(2)} to 1 in ${mode}`);
    }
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

test("the pane's words have the conversation's size at its largest, an agent's head and who asked it have whole lines, and a mark that says finished is grey", () => {
  const size = (selector: string) => [of(selector)["font-size"], of(selector)["line-height"]];
  for (const selector of [".pane.over .agent-row", ".pane.over .agent-head", ".pane.over .asked", ".pane.over .output-title"]) {
    assert.deepEqual(size(selector), ["var(--t-talk)", "var(--lh-talk)"], selector);
  }
  assert.equal(of(".agent-head")["margin"], "2px 0 10px");
  assert.equal(of(".agent-head .agent-state")["line-height"], "inherit");
  assert.equal(of(".asked-by")["display"], undefined, "who asked is no longer in a line of the text's height");
  assert.equal(of(".asked")["border"], "1px solid var(--rail-line)");
  assert.equal(of(".agent-finished .mark-shape")["color"], "var(--off)");
});

test("what is chosen around the sheet turns further in dark than a selected row while pressed", () => {
  assert.equal(of(".tasks .selected")["--press"], "var(--rail-selected-press)");
  assert.equal(of(".tasks .rail-waiting.selected")["--press"], "var(--rail-current-press)");
  for (const selector of [".tasks .current", ".rail-view-part.chosen", ".pane.beside .current"]) {
    const { "--hover": hover, "--press": press } = of(selector);
    assert.deepEqual([hover, press], ["var(--rail-selected-hover)", "var(--rail-current-press)"], selector);
  }
});

test("the Output tab's texts wrap in their box, and what is left out of one is seen", () => {
  const text = of(".output-text");
  assert.equal(text["white-space"], "pre-wrap");
  assert.equal(text["overflow-wrap"], "anywhere");
  assert.equal(text["unicode-bidi"], "isolate");
  assert.equal(of(".output-text code")["display"], "block");
  const { display, color, visibility, opacity } = of(".output-gap");
  assert.deepEqual({ display, color, visibility, opacity }, { display: "block", color: "var(--ink-2)", visibility: undefined, opacity: undefined });
  // Those are the page's own words, in a box of the program's.
  assert.equal(of(".output-gap")["font-family"], "var(--f-ui)");
  // A screen reader says nothing of what isn't displayed.
  assert.equal(of(".output-arrived")["display"], undefined);
  for (const words of [".output-title-words", ".output-call-name"]) {
    assert.equal(of(words)["overflow-wrap"], "anywhere", words);
  }
});
