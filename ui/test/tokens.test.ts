// The token file against the visual design, and contrast.json against the
// design's contrast table. Both sides of the first comparison are read by
// the same code (scripts/css.mjs), so a value can't pass by being read two
// ways. The tests run from ui/, as scripts/test.mjs starts them.
import { strict as assert } from "node:assert";
import { readFileSync } from "node:fs";
import { test } from "node:test";
import { checkContrast, compareTokens, readDesignTokens, readTokens, type ContrastConfig, type ContrastPair } from "../scripts/css.mjs";

const DESIGN = "../docs/wireframes/visual-design/index.html";
const TOKENS = "src/tokens.css";

const html = readFileSync(DESIGN, "utf8");
const css = readFileSync(TOKENS, "utf8");
const config = JSON.parse(readFileSync("contrast.json", "utf8")) as ContrastConfig;
const design = readDesignTokens(html, DESIGN);

// The design's own table: [foreground, background, floor], where a floor of
// 4.5 is text and 3 is a mark.
function designPairs(): ContrastPair[] {
  const table = /const PAIRS=\[([\s\S]*?)\n\];/.exec(html);
  assert.ok(table !== null && table[1] !== undefined, "the design has no PAIRS table");
  const pairs: ContrastPair[] = [];
  for (const m of table[1].matchAll(/\['([a-z0-9-]+)','([a-z0-9-]+)',(4\.5|3)\]/g)) {
    pairs.push({ fg: `--${m[1]}`, bg: `--${m[2]}`, kind: m[3] === "3" ? "mark" : "text" });
  }
  // Every entry must have been understood: count the opening brackets.
  assert.equal(pairs.length, (table[1].match(/\[/g) ?? []).length, "an entry of the design's PAIRS table wasn't read");
  return pairs;
}

function has(pair: ContrastPair): boolean {
  return config.pairs.some((p) => p.fg === pair.fg && p.bg === pair.bg && p.kind === pair.kind);
}

test("the design's token blocks are read in full", () => {
  assert.equal(design.dark.size, 65);
  assert.equal(design.light.get("--canvas")?.value, "#F1F3F7");
  assert.equal(design.dark.get("--canvas")?.value, "#0C1222");
  assert.equal(design.light.get("--knock")?.value, "var(--surface)");
  assert.equal(design.light.get("--s-4")?.value, "16px");
  assert.equal(design.light.get("--r-3")?.value, "12px");
  assert.match(design.light.get("--f-mono")?.value ?? "", /^"M PLUS 1 Code",/);
});

test("the token file holds every token of the design, with the design's value, light and dark", () => {
  assert.deepEqual(compareTokens(design, readTokens(css, TOKENS)), []);
});

test("one changed hex in the token file fails the comparison", () => {
  const light = css.replace("--canvas: #F1F3F7;", "--canvas: #F1F3F8;");
  assert.notEqual(light, css);
  assert.deepEqual(compareTokens(design, readTokens(light, TOKENS)), [
    "light: --canvas is #F1F3F8 in the token file and #F1F3F7 in the design",
  ]);
  const dark = css.replace("--rail: #0A1022;", "--rail: #0A1023;");
  assert.notEqual(dark, css);
  assert.deepEqual(compareTokens(design, readTokens(dark, TOKENS)), ["dark: --rail is #0A1023 in the token file and #0A1022 in the design"]);
});

test("a token missing from the token file fails the comparison", () => {
  const without = css.replace("    --rail-off: #A3AEC8;\n", "");
  assert.notEqual(without, css);
  assert.deepEqual(compareTokens(design, readTokens(without, TOKENS)), ["dark: --rail-off is in the design and missing from the token file"]);
  const noSpacing = css.replace("  --s-3: 12px;\n", "");
  assert.notEqual(noSpacing, css);
  assert.deepEqual(compareTokens(design, readTokens(noSpacing, TOKENS)), ["light: --s-3 is in the design and missing from the token file"]);
});

test("a colour the design doesn't have fails the comparison", () => {
  const extra = css.replace("  --knock: var(--surface);", "  --knock: var(--surface);\n  --extra: #123456;");
  assert.notEqual(extra, css);
  assert.deepEqual(compareTokens(design, readTokens(extra, TOKENS)), ["light: --extra is a colour in the token file that the design doesn't have"]);
});

test("contrast.json holds every pair of the design's contrast table", () => {
  const pairs = designPairs();
  assert.equal(pairs.length, 126);
  for (const pair of pairs) {
    assert.ok(has(pair), `contrast.json lacks the design's ${pair.kind} pair ${pair.fg} on ${pair.bg}`);
  }
});

test("contrast.json holds each mark colour on every surface it shows on", () => {
  for (const fg of ["--working", "--waiting-mark", "--idle", "--off"]) {
    for (const bg of ["--surface", "--canvas", "--sheet"]) {
      assert.ok(has({ fg, bg, kind: "mark" }), `contrast.json lacks the mark pair ${fg} on ${bg}`);
    }
  }
  for (const fg of ["--rail-working", "--rail-waiting-mark", "--rail-idle", "--rail-off"]) {
    for (const bg of ["--rail", "--rail-selected"]) {
      assert.ok(has({ fg, bg, kind: "mark" }), `contrast.json lacks the mark pair ${fg} on ${bg}`);
    }
  }
});

test("contrast.json holds the focus outline on the rail and on each main surface", () => {
  const main = ["--canvas", "--surface", "--sunken", "--sheet", "--sheet-sunken"];
  const rail = ["--rail", "--rail-hover", "--rail-press", "--rail-selected", "--rail-selected-hover", "--rail-selected-press", "--rail-current-press"];
  for (const bg of [...main, ...rail]) {
    assert.ok(has({ fg: "--accent", bg, kind: "mark" }), `contrast.json lacks the focus pair --accent on ${bg}`);
  }
});

test("contrast.json holds the list's search hint on the rail", () => {
  assert.ok(has({ fg: "--ink-3", bg: "--rail", kind: "text" }), "contrast.json lacks the text pair --ink-3 on --rail");
});

test("the committed tokens pass every pair, and a colour taken out of every pair is reported", () => {
  assert.deepEqual(checkContrast(css, config, TOKENS).failures, []);
  const without: ContrastConfig = { ...config, pairs: config.pairs.filter((p) => p.fg !== "--rail-off") };
  assert.deepEqual(checkContrast(css, without, TOKENS).failures, [
    "--rail-off is a colour token in no pair of contrast.json and not on its decorative list",
  ]);
});
