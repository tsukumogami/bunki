// Lints the page's stylesheets, src/styles.css and src/fonts.css, with the
// reader in css.mjs:
//
//   - no colour value: no hex, no colour function, no named colour. Every
//     colour is a var() of a token in src/tokens.css.
//   - margin, padding, gap and border-radius take a spacing or radius token
//     or zero, unless the declaration is listed in css-exceptions.json
//     ({ file, selector, property, value }, the selector as written with
//     single spaces). An exception that matches nothing is a problem too.
//   - a gold token only under the Waiting on you mark (mark-asks), a need's
//     two stop marks (mark-holding, mark-not-holding), the band or the
//     permission card, whose edge may take one; a danger token only under an
//     error, a refusal, the button that removes a session (remove-danger), the
//     menu item that asks first (more-remove) or
//     the Stuck fault mark (mark-stuck). A selector naming a mark must name
//     an allowed one: the band's class doesn't let gold onto another mark
//     drawn inside it, and an error's class doesn't let danger onto one.
//   - text is a size token with its line height: none under 12 pixels, 12
//     only on the icon bar's words and badges, a session's name in the list
//     14, conversation text 15, and an agent's text beside the conversation
//     14. Only machine values and the wordmark have a typeface other than the
//     system's (lintType in css.mjs).
//   - anything outside the reader's subset of CSS is an error naming the line.
//
//   node scripts/lint-css.mjs              lint the committed stylesheets
//   node scripts/lint-css.mjs --self-test  plant one violation of each rule
import { readFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";
import { CssError, lintSheets, lintType, readStylesheet, readTokens } from "./css.mjs";

const root = join(dirname(fileURLToPath(import.meta.url)), "..");

const SHEETS = ["src/styles.css", "src/fonts.css"];
const TOKENS = "src/tokens.css";

// typePlants are the committed sheets with one thing changed in each, so a
// rule that no longer reaches the page's own selectors is caught too.
function typePlants() {
  const read = (file) => readFileSync(join(root, file), "utf8");
  const tokens = read(TOKENS);
  const sheets = SHEETS.map((file) => ({ file, text: read(file) }));
  const add = (text) => sheets.map((s, i) => (i === 0 ? { ...s, text: s.text + text } : s));
  const swap = (text, from, to) => {
    if (!text.includes(from)) {
      throw new Error(`lint-css self-test: nothing to plant over: ${from}`);
    }
    return text.replace(from, to);
  };
  const size = (selector, name) => add(`${selector} {\n  font-size: var(--t-${name});\n  line-height: var(--lh-${name});\n}\n`);
  const face = (selector, value) => add(`${selector} {\n  font-family: ${value};\n}\n`);
  return [
    { name: "the committed type", sheets, tokens, expect: null },
    { name: "text under 12px, by a length", sheets: add(".label {\n  font-size: 11.5px;\n}\n"), tokens, expect: /"\.label" is 11\.5px, under 12px$/ },
    { name: "text under 12px, by its token", sheets, tokens: swap(tokens, "--t-word: 13px;", "--t-word: 11px;"), expect: /--t-word is 11px, under 12px$/ },
    { name: "12px text", sheets: size(".label", "bar"), tokens, expect: /"\.label" is 12px, which only the bar's words and badges are$/ },
    { name: "12px text, by a changed token", sheets, tokens: swap(tokens, "--t-word: 13px;", "--t-word: 12px;"), expect: /is 12px, which only the bar's/ },
    { name: "a size that isn't in pixels", sheets: add(".label {\n  font-size: 0.9rem;\n}\n"), tokens, expect: /font-size: 0\.9rem, which isn't a size token \(--t- and one word in letters\)$/ },
    { name: "a size without its line height", sheets: add(".label {\n  font-size: var(--t-row);\n}\n"), tokens, expect: /without its line height, --lh-row$/ },
    { name: "a session name that isn't 14", sheets: size(".task-name", "word"), tokens, expect: /makes \.task-name 13px; a session's name in the list is 14px$/ },
    { name: "a session row that isn't 14", sheets: size(".tasks .task", "talk"), tokens, expect: /makes \.tasks \.task 15px; a session's name/ },
    { name: "session names moved by their token", sheets, tokens: swap(tokens, "--t-row: 14px;", "--t-row: 13px;"), expect: /makes \.task 13px; a session's name/ },
    { name: "conversation text that isn't 15", sheets: size(".message .text", "row"), tokens, expect: /makes \.message \.text 14px; conversation text is 15px$/ },
    { name: "a paragraph of the agent's that isn't 15", sheets: size(".markdown p", "row"), tokens, expect: /makes \.markdown p 14px; conversation text/ },
    ...[".closing li p", ".markdown li li", ".markdown ol li", ".message blockquote p", ".closing td", ".held p", ".md-item > *"].map((selector) => ({
      name: `conversation text that isn't 15, at ${selector}`,
      sheets: size(selector, "word"),
      tokens,
      expect: /13px; conversation text is 15px$/,
    })),
    ...[".closing h4", ".markdown h4:first-child", ".markdown h4 strong", ".held button"].map((selector) => ({
      name: `a size of its own, at ${selector}`,
      sheets: size(selector, "name"),
      tokens,
      expect: null,
    })),
    ...[
      [".agent-view .text", "word", /makes \.agent-view \.text 13px; an agent's text beside the conversation is 14px$/],
      [".agent-view .markdown p", "talk", /makes \.agent-view \.markdown p 15px; an agent's text beside the conversation is 14px$/],
      [".pane.over .agent-view .text", "row", /makes \.pane\.over \.agent-view \.text 14px; conversation text is 15px$/],
    ].map(([selector, name, expect]) => ({ name: `an agent's text of another size, at ${selector}`, sheets: size(selector, name), tokens, expect })),
    ...["font-size", "font"].map((property) => ({
      name: `an agent's text with an inherited ${property}`,
      sheets: add(`.agent-view .message .text {\n  ${property}: inherit;\n}\n`),
      tokens,
      expect: /has \.agent-view \.message \.text inherit its size; an agent's text beside the conversation is 14px$/,
    })),
    { name: "conversation text with an inherited size", sheets: add(".message .text {\n  font: inherit;\n}\n"), tokens, expect: /has \.message \.text inherit its size; conversation text is 15px$/ },
    {
      name: "an agent's text without its size",
      sheets: sheets.map((s, i) => (i === 0 ? { ...s, text: swap(s.text, "\n.agent-view .text {", "\n.agent-view .other {") } : s)),
      tokens,
      expect: /^no rule sets the size of \.agent-view \.text; an agent's text/,
    },
    { name: "a size token given another value in a rule", sheets: add(".message {\n  --t-talk: 13px;\n}\n"), tokens, expect: /"\.message" gives --t-talk another value; type tokens are set in src\/tokens\.css alone$/ },
    { name: "conversation text moved by its token", sheets, tokens: swap(tokens, "--t-talk: 15px;", "--t-talk: 16px;"), expect: /makes \.prompt \.text 16px; conversation text/ },
    { name: "the code face on a session's name", sheets: face(".task-name", "var(--f-mono)"), tokens, expect: /draws \.task-name in var\(--f-mono\)/ },
    { name: "the display face on a title", sheets: face(".conversation h2", "var(--f-display)"), tokens, expect: /draws \.conversation h2 in var\(--f-display\)/ },
    { name: "a typeface by name", sheets: face("code", "Georgia"), tokens, expect: /draws code in Georgia/ },
    { name: "a typeface by the font shorthand", sheets: add(".label {\n  font: 14px Georgia;\n}\n"), tokens, expect: /sets font: 14px Georgia/ },
    {
      name: "the interface's typefaces with one missing",
      sheets,
      tokens: swap(tokens, "Ubuntu, Cantarell, ", "Ubuntu, "),
      expect: /--f-ui is -apple-system,BlinkMacSystemFont,"Segoe UI",Ubuntu,"Noto Sans",system-ui,sans-serif, not the systems' typefaces, /,
    },
    {
      name: "the interface's typefaces with one more",
      sheets,
      tokens: swap(tokens, "--f-ui: -apple-system,", '--f-ui: "Some Face", -apple-system,'),
      expect: /--f-ui is "Some Face",-apple-system,.*, not the systems' typefaces, /,
    },
    {
      name: "the interface's typefaces in another order",
      sheets,
      tokens: swap(tokens, "Ubuntu, Cantarell,", "Cantarell, Ubuntu,"),
      expect: /--f-ui is .*"Segoe UI",Cantarell,Ubuntu,.*, not the systems' typefaces, /,
    },
    {
      name: "a third bundled typeface",
      sheets: [...sheets, { file: "faces.css", text: '@font-face {\n  font-family: "Some Face";\n}\n' }],
      tokens,
      expect: /^faces\.css:1: @font-face brings Some Face/,
    },
  ];
}

function selfTest() {
  const tokens = new Set(["--ink", "--s-1", "--s-2", "--r-1", "--waiting", "--rail-waiting", "--danger", "--rail-danger"]);
  const one = (text) => [{ file: "plant.css", text }];
  const plants = [
    {
      name: "nothing planted",
      sheets: one(
        ".a {\n  color: var(--ink);\n  margin: 0 auto;\n  padding: var(--s-1) var(--s-2);\n  gap: var(--s-1);\n  border-radius: var(--r-1);\n" +
          "  border: 1px solid transparent;\n  background: none;\n  outline: 2px solid currentColor;\n}\n" +
          '@font-face {\n  font-family: "Some Face";\n  src: url("./fonts/red.woff2") format("woff2");\n}\n' +
          "@media (min-width: 40rem) {\n  .a {\n    padding: 0;\n  }\n}\n" +
          "@keyframes turn {\n  from {\n    opacity: 0;\n  }\n  to {\n    opacity: 1;\n  }\n}\n" +
          ".mark-asks, .tasks .rail-count, .waiting-card, .permission-card {\n  color: var(--waiting);\n  background: var(--rail-waiting);\n}\n" +
          ".waiting-screen .home-need .mark-holding .mark-shape, .home-need .mark-not-holding .mark-shape {\n  color: var(--rail-waiting);\n}\n" +
          ".problem, .tasks .refused, .field-error {\n  color: var(--danger);\n  border-color: var(--rail-danger);\n}\n",
      ),
      expect: [],
    },
    { name: "a hex colour", sheets: one(".a {\n  color: #555;\n}\n"), expect: [/^plant\.css:2: color: #555 is a colour value/] },
    {
      name: "an rgb() colour",
      sheets: one(".a {\n  margin: 0;\n  color: rgb(0 0 0);\n}\n"),
      expect: [/^plant\.css:3: color: rgb\( is a colour value/],
    },
    {
      name: "an hsl() colour",
      sheets: one(".a {\n  background: hsl(210 50% 40%);\n}\n"),
      expect: [/^plant\.css:2: background: hsl\( is a colour value/],
    },
    {
      name: "a color-mix()",
      sheets: one(".a {\n  border: 1px solid color-mix(in srgb, currentColor 30%, transparent);\n}\n"),
      expect: [/^plant\.css:2: border: color-mix\( is a colour value/],
    },
    {
      name: "a named colour",
      sheets: one(".a {\n  border-left: 3px solid rebeccapurple;\n}\n"),
      expect: [/^plant\.css:2: border-left: rebeccapurple is a colour value/],
    },
    {
      name: "a named colour in a keyframe",
      sheets: one("@keyframes turn {\n  to {\n    color: red;\n  }\n}\n"),
      expect: [/^plant\.css:3: color: red is a colour value/],
    },
    {
      name: "a margin that isn't a token",
      sheets: one(".a {\n  margin: 0 0 0.5rem;\n}\n"),
      expect: [/^plant\.css:2: margin: 0 0 0\.5rem is not a spacing token or zero/],
    },
    {
      name: "a padding that isn't a token",
      sheets: one(".a {\n  padding-left: 16px;\n}\n"),
      expect: [/^plant\.css:2: padding-left: 16px is not a spacing token or zero/],
    },
    {
      name: "a gap that isn't a token",
      sheets: one(".a {\n  gap: 1em;\n}\n"),
      expect: [/^plant\.css:2: gap: 1em is not a spacing token or zero/],
    },
    {
      name: "a radius that isn't a token",
      sheets: one(".a {\n  border-radius: 3px;\n}\n"),
      expect: [/^plant\.css:2: border-radius: 3px is not a radius token or zero/],
    },
    {
      name: "a spacing token used as a radius",
      sheets: one(".a {\n  border-radius: var(--s-1);\n}\n"),
      expect: [/^plant\.css:2: border-radius: var\(--s-1\) is not a radius token or zero/],
    },
    {
      name: "a length on the exception list",
      sheets: one(".a .b {\n  padding-left: 1rem;\n}\n"),
      exceptions: [{ file: "plant.css", selector: ".a .b", property: "padding-left", value: "1rem" }],
      expect: [],
    },
    {
      name: "an exception that matches nothing",
      sheets: one(".a .b {\n  padding-left: 0;\n}\n"),
      exceptions: [{ file: "plant.css", selector: ".a .b", property: "padding-left", value: "1rem" }],
      expect: [/^css-exceptions\.json: the exception for plant\.css "\.a \.b" padding-left: 1rem matches no declaration$/],
    },
    {
      name: "a gold token outside its selectors",
      sheets: one(".a {\n  margin: 0;\n}\n.mark {\n  color: var(--waiting);\n}\n"),
      expect: [/^plant\.css:5: --waiting is a gold token, and "\.mark" is not/],
    },
    {
      name: "a gold token under one selector of a list that isn't allowed",
      sheets: one(".mark-asks,\n.task.selected {\n  background: var(--rail-waiting);\n}\n"),
      expect: [/^plant\.css:3: --rail-waiting is a gold token, and "\.task\.selected" is not/],
    },
    {
      name: "a gold token on the Will resume mark",
      sheets: one(".mark-wait .mark-shape {\n  color: var(--waiting);\n}\n"),
      expect: [/^plant\.css:2: --waiting is a gold token, and "\.mark-wait \.mark-shape" is not/],
    },
    {
      name: "a gold token on the Will resume mark inside a card's heading",
      sheets: one(".waiting-card .mark-wait .mark-shape {\n  color: var(--rail-waiting);\n}\n"),
      expect: [/^plant\.css:2: --rail-waiting is a gold token, and "\.waiting-card \.mark-wait \.mark-shape" is not/],
    },
    {
      name: "a gold token on a question's words",
      sheets: one(".question-words {\n  border-color: var(--waiting);\n}\n"),
      expect: [/^plant\.css:2: --waiting is a gold token, and "\.question-words" is not/],
    },
    {
      name: "a gold token on the Will resume mark inside a need",
      sheets: one(".home-need .mark-wait .mark-shape {\n  color: var(--rail-waiting);\n}\n"),
      expect: [/^plant\.css:2: --rail-waiting is a gold token, and "\.home-need \.mark-wait \.mark-shape" is not/],
    },
    {
      name: "a danger token on a stop mark",
      sheets: one(".mark-holding .mark-shape {\n  color: var(--danger);\n}\n"),
      expect: [/^plant\.css:2: --danger is a danger token, and "\.mark-holding \.mark-shape" is not/],
    },
    {
      name: "a danger token outside its selectors",
      sheets: one(".mark-not-running {\n  color: var(--danger);\n}\n"),
      expect: [/^plant\.css:2: --danger is a danger token, and "\.mark-not-running" is not/],
    },
    {
      name: "a gold token on the Stuck mark",
      sheets: one(".mark-stuck .mark-shape {\n  color: var(--waiting);\n}\n"),
      expect: [/^plant\.css:2: --waiting is a gold token, and "\.mark-stuck \.mark-shape" is not/],
    },
    {
      name: "a danger token on a mark not allowed it, inside an error",
      sheets: one(".problem .mark-wait .mark-shape {\n  color: var(--danger);\n}\n"),
      expect: [/^plant\.css:2: --danger is a danger token, and "\.problem \.mark-wait \.mark-shape" is not/],
    },
    {
      name: "a rail danger token on a mark",
      sheets: one(".tasks .mark {\n  color: var(--rail-danger);\n}\n"),
      expect: [/^plant\.css:2: --rail-danger is a danger token, and "\.tasks \.mark" is not/],
    },
    {
      name: "a token tokens.css doesn't have",
      sheets: one(".a {\n  color: var(--inc);\n}\n"),
      expect: [/^plant\.css:2: --inc is not a token of tokens\.css$/],
    },
    {
      name: "an at-rule outside the subset",
      sheets: one(".a {\n  margin: 0;\n}\n@supports (display: grid) {\n  .a {\n    color: #555;\n  }\n}\n"),
      expect: [/^plant\.css:4: @supports is outside the subset this reader knows$/],
    },
    {
      name: "a rule inside a rule",
      sheets: one(".a {\n  margin: 0;\n  .b {\n    color: #555;\n  }\n}\n"),
      expect: [/^plant\.css:3: a rule inside a rule is outside the subset this reader knows$/],
    },
    {
      name: "an !important",
      sheets: one(".a {\n  margin: 0 !important;\n}\n"),
      expect: [/^plant\.css:2: margin: "!" in a value is outside the subset this reader knows$/],
    },
    {
      name: "a block that is never closed",
      sheets: one(".a {\n  margin: 0;\n"),
      expect: [/^plant\.css:1: a block is never closed$/],
    },
    {
      name: "a colour in the second sheet",
      sheets: [
        { file: "plant.css", text: ".a {\n  margin: 0;\n}\n" },
        { file: "faces.css", text: "@font-face {\n  font-family: \"Some Face\";\n  color: black;\n}\n" },
      ],
      expect: [/^faces\.css:3: color: black is a colour value/],
    },
  ];
  let bad = 0;
  for (const plant of plants) {
    const problems = lintSheets(plant.sheets, { tokens, exceptions: plant.exceptions ?? [] });
    const ok = problems.length === plant.expect.length && plant.expect.every((re, i) => re.test(problems[i]));
    if (!ok) {
      bad++;
      console.error(`lint-css self-test: ${plant.name}: expected ${plant.expect.length === 0 ? "no problem" : plant.expect.join(", ")}, got:`);
      for (const problem of problems) {
        console.error(`  ${problem}`);
      }
      if (problems.length === 0) {
        console.error("  no problem");
      }
    }
  }
  const type = typePlants();
  for (const plant of type) {
    const problems = lintType(plant.sheets, plant.tokens, TOKENS);
    if (!(plant.expect === null ? problems.length === 0 : problems.some((p) => plant.expect.test(p)))) {
      bad++;
      console.error(`lint-css self-test: ${plant.name}: expected ${plant.expect ?? "no problem"}, got:\n  ${problems.join("\n  ") || "no problem"}`);
    }
  }
  const count = plants.length + type.length;
  if (bad > 0) {
    console.error(`lint-css self-test: ${bad} of ${count} plants went wrong`);
    process.exit(1);
  }
  console.log(`lint-css self-test: ${count} plants, each reported as expected`);
}

function lint() {
  const problems = [];
  let tokens = new Set();
  try {
    tokens = new Set(readTokens(readFileSync(join(root, TOKENS), "utf8"), TOKENS).light.keys());
  } catch (err) {
    if (!(err instanceof CssError)) {
      throw err;
    }
    problems.push(err.message);
  }
  const listed = JSON.parse(readFileSync(join(root, "css-exceptions.json"), "utf8"));
  const exceptions = Array.isArray(listed?.exceptions) ? listed.exceptions : null;
  if (exceptions === null) {
    problems.push("css-exceptions.json needs an exceptions list");
  }
  const sheets = SHEETS.map((file) => ({ file, text: readFileSync(join(root, file), "utf8") }));
  problems.push(...lintSheets(sheets, { tokens, exceptions: exceptions ?? [] }));
  try {
    problems.push(...lintType(sheets, readFileSync(join(root, TOKENS), "utf8"), TOKENS));
  } catch (err) {
    // The rules above have reported what the reader refuses.
    if (!(err instanceof CssError)) {
      throw err;
    }
  }
  // A stylesheet reached by @import and not linted here would be a way round
  // every rule above.
  const known = new Set([TOKENS, ...SHEETS].map((file) => `./${file.slice("src/".length)}`));
  for (const sheet of sheets) {
    let nodes = [];
    try {
      nodes = readStylesheet(sheet.text, sheet.file);
    } catch (err) {
      if (!(err instanceof CssError)) {
        throw err;
      }
    }
    for (const node of nodes) {
      if (node.type === "import" && !known.has(node.path)) {
        problems.push(`${sheet.file}:${node.line}: @import of ${node.path}, which this lint doesn't read; add it to SHEETS in scripts/lint-css.mjs`);
      }
    }
  }
  if (problems.length > 0) {
    for (const problem of problems) {
      console.error(problem);
    }
    console.error(`lint-css: ${problems.length} problem${problems.length === 1 ? "" : "s"}`);
    process.exit(1);
  }
  console.log(`lint-css: ${SHEETS.join(" and ")} hold no colour value, no stray length or type size and no token out of place`);
}

if (process.argv.includes("--self-test")) {
  selfTest();
} else {
  lint();
}
