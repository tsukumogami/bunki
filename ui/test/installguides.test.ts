// The install guides and the app walks quote what bunki's window shows when
// it first opens. Every text in quotes and every button in bold there is held
// to the constant the app draws it from, one page at a time, so rewording the
// app fails here until each page that quotes it says the new words.
import { strict as assert } from "node:assert";
import { readdirSync, readFileSync } from "node:fs";
import { test } from "node:test";
import { SIGN_IN_FAILING_SENTENCE, SIGN_IN_FIX } from "../../desktop/src/shared/toolcheck";
import { CHOOSE_HEADING, MAKE_WORKSPACE, NO_WORKSPACES } from "../src/Chooser";
import { CHECK_AGAIN } from "../src/SetupBand";

const GUIDES = "../docs/install";
// install-script.md doesn't describe the first window: the script's last line
// sends the reader to the README's "Start your first task" instead.
const WITHOUT_FIRST_WINDOW = ["install-script.md"];

// The guides quote the sign-in sentence up to its first full stop, then give
// its command and its button in their own words.
const SIGNED_OUT = SIGN_IN_FAILING_SENTENCE.replace(/\. .*$/, ".");
const QUOTED = [CHOOSE_HEADING, NO_WORKSPACES, SIGNED_OUT];
const BUTTONS = [MAKE_WORKSPACE, CHECK_AGAIN];

// WHERE ends each failure, to say which side to change.
const WHERE = `in the "Open bunki" part aren't the app's: reword the guide, or add a new quote to this test's lists`;

const guides = readdirSync(GUIDES)
  .filter((f) => f.endsWith(".md"))
  .map((name) => ({ name, text: readFileSync(`${GUIDES}/${name}`, "utf8") }));
const quoting = guides.filter(({ name }) => !WITHOUT_FIRST_WINDOW.includes(name));
const WALKS = readFileSync("../desktop/test/app-walks.md", "utf8");

// openBunki is the text of a guide's "Open bunki" part, or undefined when it
// has none.
function openBunki(guide: string): string | undefined {
  return guide.split(/^## (?:\d+\. )?Open bunki.*$/m)[1]?.split("\n## ")[0];
}

// firstWindow is what that part says of bunki's own window. The .dmg and
// Homebrew guides go through macOS's prompts first, whose words aren't
// bunki's, up to "bunki then opens."
function firstWindow(guide: string): string {
  const part = openBunki(guide);
  assert.ok(part !== undefined, 'the guide has no "Open bunki" part');
  return part.split("\nbunki then opens.").at(-1) ?? "";
}

// marked is each different text the pattern's group finds, on one line,
// sorted.
function marked(text: string, pattern: RegExp): string[] {
  return [...new Set([...text.matchAll(pattern)].map((m) => (m[1] ?? "").replace(/\s+/g, " ")))].sort();
}

const quoted = (text: string): string[] => marked(text, /"([^"]*)"/g);

// holdGuide fails unless the guide quotes exactly the app's words: one that's
// out of date, missing or not known here all fail.
function holdGuide(guide: string): void {
  const text = firstWindow(guide);
  assert.deepEqual(quoted(text), [...QUOTED].sort(), `the texts in quotes ${WHERE}`);
  assert.deepEqual(marked(text, /\*\*([^*]+)\*\*/g), [...BUTTONS].sort(), `the buttons in bold ${WHERE}`);
  assert.ok(marked(text, /`([^`]*)`/g).includes(SIGN_IN_FIX), `the guide's "Open bunki" part doesn't give ${SIGN_IN_FIX}`);
}

// holdWalk does the same for the first launch the app walks expect, J1a's.
function holdWalk(walks: string): void {
  const expect = walks.split("\n## J1a:")[1]?.split("\n## ")[0]?.split("\n- **Expect:**")[1]?.split("\n- ")[0];
  assert.ok(expect !== undefined, "the app walks have no J1a with an Expect item");
  assert.deepEqual(quoted(expect), [CHOOSE_HEADING], "the question J1a expects isn't the app's");
}

// without is the text with every copy of the words gone, however its lines
// wrap.
function without(text: string, words: string): string {
  const pattern = words.replace(/[.*+?^${}()|[\]\\]/g, "\\$&").replace(/ /g, "\\s+");
  const cut = text.replace(new RegExp(pattern, "g"), "");
  assert.notEqual(cut, text, `"${words}" wasn't there to take out`);
  return cut;
}

test("every guide but the install script's has a part on opening bunki", () => {
  assert.deepEqual(
    guides.filter(({ text }) => openBunki(text) === undefined).map(({ name }) => name),
    WITHOUT_FIRST_WINDOW,
  );
  assert.ok(quoting.length > 0, "no guide to read");
});

for (const { name, text } of quoting) {
  test(`${name} quotes the first window's own words`, () => holdGuide(text));

  test(`${name} fails with any of those words left out`, () => {
    holdGuide(text);
    for (const words of [...QUOTED, ...BUTTONS, SIGN_IN_FIX]) {
      const cut = without(text, words);
      assert.throws(() => holdGuide(cut), assert.AssertionError, `"${words}" can go unnoticed`);
    }
  });
}

test("the app walks expect the question the first window asks", () => {
  holdWalk(WALKS);
  const cut = without(WALKS, CHOOSE_HEADING);
  assert.throws(() => holdWalk(cut), /the question J1a expects/);
  assert.throws(() => holdWalk(WALKS.replace("\n## J1a:", "\n## J1:")), /no J1a/);
});
