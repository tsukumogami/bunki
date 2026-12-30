// How a few parts of the page look once every rule of the stylesheet is applied
// (cascade.ts). A test that reads one rule by its selector doesn't see a stronger or a
// later rule that overrules it. Each part is looked at where it stands on the page,
// since a rule can depend on that too. docs/notes/ui-look.md says what the pressed
// shades are for.
import { strict as assert } from "node:assert";
import { readFileSync } from "node:fs";
import { test } from "node:test";
import { renderToStaticMarkup } from "react-dom/server";
import { AgentView } from "../src/AgentView";
import type { Fetch } from "../src/api";
import { ENLARGE, SidePane } from "../src/SidePane";
import type { Talk } from "../src/agentTalk";
import { all, readLive, readMarkup, readSheet, type El, type State } from "./cascade";
import { elements, FakeElement } from "./dom";
import { byClass, Core, one, type Page, task, withPage } from "./framepage";

const STYLES = "src/styles.css";
const sheet = readSheet(readFileSync(STYLES, "utf8"), STYLES);

// drawn is every element of the page as it's drawn now, under its body.
function drawn(page: Page): El[] {
  const body = page.root.parentNode;
  assert.ok(body instanceof FakeElement && body.localName === "body");
  return all(readLive(body));
}

// find is the one drawn element that has every class named.
function find(page: Page, ...classes: string[]): El {
  const found = drawn(page).filter((e) => classes.every((c) => e.classes.has(c)));
  assert.equal(found.length, 1, `one .${classes.join(".")}`);
  return found[0] as El;
}

// token is what e's value for a property comes down to, its own or its parents', following
// the names the page's rules set (--press). A name no rule sets stays as var(--name).
function token(e: El, property: string, state: State | null = null): string | undefined {
  const value = sheet.inherited(e, property, state);
  const name = /^var\((--[\w-]+)\)$/.exec(value ?? "")?.[1];
  return name === undefined ? value : (token(e, name, state) ?? value);
}

// pressed is the fill of e, a button, while it's held down.
function pressed(e: El): string | undefined {
  const state = { on: e, pressed: true };
  assert.equal(sheet.style(e, state).get("background-color"), undefined, "background alone says the fill");
  return token(e, "background", state);
}

test("while pressed, what's chosen around the sheet has the shade --rail-current-press, and the open session's row --rail-selected-press", async () => {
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
    const check = (ink: string, grey: string, where: string) => {
      const tabs = drawn(page).filter((e) => e.classes.has("pane-tab"));
      assert.ok(tabs.length > 1, "there's a tab that isn't chosen");
      for (const e of tabs) {
        const current = e.classes.has("current");
        assert.equal(token(e, "color"), current ? ink : grey, `${current ? "the chosen tab" : "another tab"}, ${where}`);
      }
    };
    assert.ok(find(page, "pane").classes.has("beside"));
    check("var(--rail-ink)", "var(--rail-ink-2)", "beside the conversation");
    await page.click(elements(one(page.root, "pane")).find((e) => e.getAttribute("aria-label") === ENLARGE) as FakeElement);
    assert.ok(find(page, "pane").classes.has("over"));
    check("var(--ink)", "var(--ink-2)", "over it");
  });
});

test("the count of who waits, in the list and on the icon bar, and that of new replies on the bar have the same corners, weight and size and no equal-width digits, and on the bar both stand at the icon's upper right", async () => {
  const core = new Core();
  const text = ["font-weight", "font-size", "font-variant-numeric", "font-variant", "font-feature-settings"];
  // shape is what's set of a count's corners and digits. tabular-nums, by any of the last
  // three, would give every digit the same width.
  const shape = (e: El) => {
    const corners = [...sheet.style(e)].filter(([p]) => /^border-.*radius$/.test(p));
    const set = text.map((p) => [p, sheet.inherited(e, p)] as const).filter(([, value]) => value !== undefined && value !== "normal");
    return Object.fromEntries([...corners, ...set]);
  };
  const usual = { "border-radius": "var(--r-3)", "font-weight": "700", "font-size": "var(--t-bar)" };
  // place is all that's set of where a count stands in its icon's button.
  const place = (e: El) => {
    assert.equal(sheet.style(e.parent as El).get("position"), "relative", "it's placed in the icon's button");
    return Object.fromEntries([...sheet.style(e)].filter(([p]) => /^(position|top|right|bottom|left|inset.*|margin.*|transform|translate)$/.test(p)));
  };
  const upperRight = { position: "absolute", top: "2px", left: "38px" };
  await withPage({ width: 1600, core }, async (page) => {
    await page.click(page.row("two"));
    await page.click(one(page.side, "rail-waiting"));
    core.tasks = [task("one", "waiting"), task("two", "your_turn")];
    await page.poll();
    assert.deepEqual(shape(find(page, "rail-count", "someone")), usual, "who waits, in the list");
    await page.click(page.fold);
    for (const [kind, name] of [["someone", "who waits"], ["replies", "new replies"]] as const) {
      const badge = find(page, "menu-badge", kind);
      assert.ok(badge.parent?.classes.has("icon-item"));
      assert.deepEqual(shape(badge), usual, `${name}, on the bar`);
      assert.deepEqual(place(badge), upperRight, `${name}, on the bar`);
    }
  });
});

test("the notice that sends a person to a terminal has the plain edge all round, on a Waiting card as in the conversation", async () => {
  const core = new Core();
  core.tasks = [task("one", "waiting", { wait: { kind: "question", card: false } })];
  const { fetch } = core;
  const withNotice: Fetch = async (input, init) => {
    const answer = await fetch(input, init);
    if (!/\/conversation(\?|$)/.test(input)) {
      return answer;
    }
    const doc = (await answer.json()) as object;
    return new Response(JSON.stringify({ ...doc, notice: { kind: "question", attach: "claude attach one" } }));
  };
  Object.assign(core, { fetch: withNotice });
  await withPage({ width: 1600, core }, async (page) => {
    const edge = () => Object.fromEntries([...sheet.style(find(page, "hand-off"))].filter(([p]) => /^(border|outline|box-shadow)/.test(p)));
    const plain = { border: "1px solid var(--line)", "border-radius": "var(--r-3)" };
    await page.click(one(page.side, "rail-waiting"));
    assert.equal(byClass(one(page.root, "waiting-card"), "hand-off").length, 1);
    assert.deepEqual(edge(), plain, "on the card");
    await page.click(page.row("one"));
    assert.equal(page.view, "conversation");
    assert.deepEqual(edge(), plain, "in the conversation");
  });
});

test("the small words over and under what an agent was asked stand in lines as high as the text's, beside the conversation and over it", () => {
  // lineOf is the height of the line e's words stand in. A span's own smaller line height
  // doesn't make its block's lines lower, so for a span it's the block's. A span with a
  // taller one would raise the line, which this doesn't see.
  const lineOf = (e: El): string | undefined => {
    const inline = e.tag === "span" && [undefined, "inline"].includes(sheet.style(e).get("display"));
    return inline && e.parent !== null ? lineOf(e.parent) : sheet.inherited(e, "line-height");
  };
  const read = { kind: "list" as const, agents: [{ id: "a", name: "a", call: "c", state: "finished" as const }], more: 0 };
  const later = [{ id: "i1", kind: "asked" as const, text: "And the others." }];
  const linesOf = (first: Talk["first"], over: boolean) => {
    const talk: Talk = { items: later, first, earlier: false, earlierState: "idle", trouble: null };
    const reads = { watch: () => () => {}, get: () => talk, loadEarlier: () => {}, again: () => Promise.resolve({ ok: false, items: [] }) };
    const agent = <AgentView opened={{ id: "a" }} session="fix-report" read={read} talk={reads} onBack={() => {}} />;
    const root = readMarkup(
      renderToStaticMarkup(
        <body>
          <div className="layout">
            <SidePane tabs={[{ name: "agents", label: "Agents", draw: () => agent }]} session="one" over={over} onSize={() => {}} />
          </div>
        </body>,
      ),
    );
    const words = all(root).filter((e) => e.classes.has("asked")).flatMap((e) => all(e).filter((w) => w.text));
    return words.map((e) => `${[...e.classes].join(".")} ${lineOf(e)}`);
  };
  for (const [over, line] of [[false, "var(--lh-row)"], [true, "var(--lh-talk)"]] as const) {
    const where = over ? "over it" : "beside the conversation";
    const by = `asked-by ${line}`;
    const text = `asked-text ${line}`;
    assert.deepEqual(linesOf({ kind: "known", text: "Check the readers." }, over), [by, text, by, text], `who asked, the text and a later ask, ${where}`);
    assert.deepEqual(linesOf({ kind: "further" }, over), [by, by, by, text], `who asked, the note and a later ask, ${where}`);
  }
});
