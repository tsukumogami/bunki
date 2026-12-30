// How a few parts of the page look with every rule of the stylesheet in place
// (cascade.ts), on the whole page where it matters what they lie in: a rule read by
// its own selector alone says nothing of a stronger or a later one that overrules it.
import { strict as assert } from "node:assert";
import { readFileSync } from "node:fs";
import { test } from "node:test";
import { renderToStaticMarkup } from "react-dom/server";
import type { Fetch } from "../src/api";
import { AskedBox } from "../src/Asked";
import { ENLARGE } from "../src/SidePane";
import { all, readLive, readMarkup, readSheet, type El, type State } from "./cascade";
import { elements, type FakeElement } from "./dom";
import { byClass, Core, one, type Page, task, withPage } from "./framepage";

const STYLES = "src/styles.css";
const sheet = readSheet(readFileSync(STYLES, "utf8"), STYLES);

// find is the one element of the page as it's drawn now that has every class named.
function find(page: Page, ...classes: string[]): El {
  const found = all(readLive(page.root)).filter((e) => classes.every((c) => e.classes.has(c)));
  assert.equal(found.length, 1, `one .${classes.join(".")}`);
  return found[0] as El;
}

// valueOf is what e has for a property, its own or its parents', with the names a rule on
// the way gives a value of its own (--press) followed to that value.
function valueOf(e: El, property: string, state: State | null = null): string | undefined {
  const value = sheet.inherited(e, property, state);
  const name = /^var\((--[\w-]+)\)$/.exec(value ?? "")?.[1];
  return name === undefined ? value : (valueOf(e, name, state) ?? value);
}

// pressed is the fill of e, a button or one that holds e, while it's held down.
const pressed = (e: El) => valueOf(e, "background", { on: e, pressed: true });

test("what's chosen around the sheet has its own shade while it's pressed, and a selected row the row's", async () => {
  await withPage({ width: 1600 }, async (page) => {
    const chosen = "var(--rail-current-press)";
    assert.equal(pressed(find(page, "menu-item", "current")), chosen, "Overview, in the list's upper part");
    assert.equal(pressed(find(page, "rail-view-part", "chosen")), chosen, "Tree or Flat");
    await page.click(one(page.side, "rail-waiting"));
    assert.equal(pressed(find(page, "rail-waiting", "selected")), chosen, "Waiting on you");
    await page.click(page.row("two"));
    assert.equal(pressed(find(page, "task", "selected")), "var(--rail-selected-press)", "the row of the open session");
    assert.equal(pressed(find(page, "pane-tab", "current")), chosen, "the pane's tab");
    await page.click(page.fold);
    assert.equal(pressed(find(page, "icon-item", "current")), chosen, "the icon bar's entry");
  });
});

test("the pane's chosen tab is in full ink and the others are grey at rest, beside the conversation and over it", async () => {
  await withPage({ width: 1600 }, async (page) => {
    await page.click(page.row("two"));
    const inks = () => {
      const tabs = all(readLive(page.root)).filter((e) => e.classes.has("pane-tab"));
      assert.ok(tabs.length > 1, "there's a tab that isn't chosen");
      return tabs.map((e) => [e.classes.has("current"), sheet.inherited(e, "color")]);
    };
    const right = () => inks().map(([current]) => [current, current === true ? "var(--ink)" : "var(--ink-2)"]);
    assert.ok(find(page, "pane").classes.has("beside"));
    assert.deepEqual(inks(), right());
    await page.click(elements(one(page.root, "pane")).find((e) => e.getAttribute("aria-label") === ENLARGE) as FakeElement);
    assert.ok(find(page, "pane").classes.has("over"));
    assert.deepEqual(inks(), right());
  });
});

test("the counts of who waits and of new replies have one shape in the list and on the icon bar, with digits of their own widths", async () => {
  const core = new Core();
  const digits = ["font-weight", "font-size", "font-variant-numeric", "font-variant", "font-feature-settings"];
  const shape = (e: El) => [sheet.style(e).get("border-radius"), ...digits.map((p) => sheet.inherited(e, p))];
  const usual = ["var(--r-3)", "700", "var(--t-bar)", undefined, undefined, undefined];
  const place = (e: El) => ["position", "top", "right", "bottom", "left"].map((p) => sheet.style(e).get(p));
  const overIcon = ["absolute", "2px", undefined, undefined, "38px"];
  await withPage({ width: 1600, core }, async (page) => {
    await page.click(page.row("two"));
    await page.click(one(page.side, "rail-waiting"));
    core.tasks = [task("one", "waiting"), task("two", "your_turn")];
    await page.poll();
    assert.deepEqual(shape(find(page, "rail-count", "someone")), usual, "who waits, in the list");
    await page.click(page.fold);
    for (const kind of ["someone", "replies"]) {
      assert.deepEqual(shape(find(page, "menu-badge", kind)), usual, `${kind}, on the bar`);
      assert.deepEqual(place(find(page, "menu-badge", kind)), overIcon, `${kind}, at the icon's upper right`);
    }
  });
});

test("the notice that sends a person to a terminal has the plain edge all round, on a Waiting card as in the conversation", async () => {
  const core = new Core();
  core.tasks = [task("one", "waiting", { wait: { kind: "question", card: false } })];
  const { fetch } = core;
  const withNotice: Fetch = async (input, init) => {
    const answer = await fetch(input, init);
    return /\/conversation(\?|$)/.test(input) ? new Response(JSON.stringify({ ...((await answer.json()) as object), notice: { kind: "question", attach: "claude attach one" } })) : answer;
  };
  Object.assign(core, { fetch: withNotice });
  await withPage({ width: 1600, core }, async (page) => {
    const edge = () => new Map([...sheet.style(find(page, "hand-off"))].filter(([p]) => /^(border|outline|box-shadow)/.test(p)));
    const plain = new Map([["border", "1px solid var(--line)"], ["border-radius", "var(--r-3)"]]);
    await page.click(one(page.side, "rail-waiting"));
    assert.equal(byClass(one(page.root, "waiting-card"), "hand-off").length, 1);
    assert.deepEqual(edge(), plain, "on the card");
    await page.click(page.row("one"));
    assert.equal(page.view, "conversation");
    assert.deepEqual(edge(), plain, "in the conversation");
  });
});

test("the small words over and under what an agent was asked stand in lines as high as the text's", () => {
  // lineOf is the height of the line e's words stand in: that of the block that holds them,
  // since words lower than its line don't make it lower.
  const lineOf = (e: El): string | undefined => {
    const inline = e.tag === "span" && [undefined, "inline"].includes(sheet.style(e).get("display"));
    return inline && e.parent !== null ? lineOf(e.parent) : sheet.inherited(e, "line-height");
  };
  for (const pane of ["pane beside", "pane over sheet"]) {
    const root = readMarkup(
      renderToStaticMarkup(
        <body>
          <aside className={pane}>
            <AskedBox by="Asked by fix-report" text="Read the notes." note="This is further back." />
          </aside>
        </body>,
      ),
    );
    const words = all(root).filter((e) => e.text);
    assert.equal(words.length, 3, "who asked, the text and the note");
    const text = words.find((e) => e.classes.has("asked-text")) as El;
    assert.deepEqual(words.map(lineOf), words.map(() => lineOf(text)), pane);
    assert.equal(lineOf(text), pane === "pane beside" ? "var(--lh-row)" : "var(--lh-talk)");
  }
});
