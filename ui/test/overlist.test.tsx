// The list laid over the conversation where the window has no room for it, and
// the clear layer that takes the presses meant for the list: the whole page in
// the fake DOM (framepage.tsx).
import { strict as assert } from "node:assert";
import { readFileSync } from "node:fs";
import { test, type TestContext } from "node:test";
import { act } from "react";
import { readStylesheet } from "../scripts/css.mjs";
import { SETTLE_MS } from "../src/cardPlace";
import { elements, FakeEvent } from "./dom";
import { byClass, Core, memory, one, type Page, same, withPage } from "./framepage";
import { ASK_REMOVE } from "../src/MoreMenu";
import { chooseIn, dots, menuItem } from "./menu";
import type { Bridge } from "../src/notify";

const veiled = (page: Page) => byClass(page.root, "veil").length === 1;

async function open(page: Page): Promise<void> {
  page.fold.focus();
  await page.click(page.fold);
  assert.equal(page.left, "over");
  assert.ok(veiled(page));
}

function clock(t: TestContext): (ms: number) => Promise<void> {
  t.mock.timers.enable({ apis: ["setTimeout"] });
  return (ms) => act(async () => t.mock.timers.tick(ms));
}

test("the button lays the list over the main area and puts it away, and nothing of it is remembered", async () => {
  const storage = memory();
  await withPage({ width: 600, storage }, async (page) => {
    assert.equal(page.left, "bar");
    const main = one(page.root, "main");
    assert.ok(!main.hasAttribute("inert"));
    await open(page);
    assert.ok(main.hasAttribute("inert"), "the keyboard reaches what the list covers");
    await page.click(page.fold);
    assert.equal(page.left, "bar");
    assert.ok(!main.hasAttribute("inert"));
    assert.equal(storage.writes, 0);
  });
});

test("a list under its usual width says so to the styles, for a finger's rows, and one under 288 for all", async () => {
  await withPage({ width: 1600 }, async (page) => {
    const [grip] = elements(page.root).filter((e) => e.getAttribute("role") === "separator");
    assert.ok(grip !== undefined);
    const known = async (key: string) => {
      await page.send(grip, new FakeEvent("keydown", { key }));
      return [page.side.style["width"], page.side.hasClass("snug"), page.side.hasClass("narrow")];
    };
    assert.deepEqual(await known("ArrowRight"), ["312px", false, false]);
    assert.deepEqual(await known("ArrowLeft"), ["304px", false, false]);
    assert.deepEqual(await known("ArrowLeft"), ["296px", true, false]);
    assert.deepEqual(await known("Home"), ["240px", true, true]);
    await page.click(page.fold);
    assert.ok(!page.side.hasClass("snug") && !page.side.hasClass("narrow"), "folded, it has no rows");
  });
});

test("a press outside puts the list away, and the layer takes the presses after it for 700 ms", async (t) => {
  const tick = clock(t);
  await withPage({ width: 600 }, async (page) => {
    await open(page);
    await page.click(one(page.root, "veil"));
    assert.equal(page.left, "bar");
    assert.ok(veiled(page), "the second press of a double-click would land on the conversation");
    await page.click(one(page.root, "veil"));
    assert.equal(page.left, "bar");
    await tick(SETTLE_MS - 1);
    assert.ok(veiled(page));
    await tick(1);
    assert.ok(!veiled(page));
  });
});

test("the layer stays while the list is there, and a list opened again keeps it", async (t) => {
  const tick = clock(t);
  await withPage({ width: 600 }, async (page) => {
    await open(page);
    await tick(10 * SETTLE_MS);
    assert.ok(veiled(page));
    await page.click(page.fold);
    await tick(SETTLE_MS / 2);
    await open(page);
    await tick(SETTLE_MS);
    assert.ok(veiled(page));
  });
});

test("Escape puts the list away first and leaves the view, and the next one does what it always did", async () => {
  await withPage({ width: 600 }, async (page) => {
    await open(page);
    await page.click(page.row("one"));
    assert.equal(page.view, "conversation");
    await open(page);
    await page.send(page.fold, new FakeEvent("keydown", { key: "Escape" }));
    assert.equal(page.left, "bar");
    assert.equal(page.view, "conversation");
    same(page.focused, page.fold, "the fold button has the focus");
    await page.send(page.fold, new FakeEvent("keydown", { key: "Escape" }));
    assert.equal(page.view, "overview");
  });
});

test("Escape held down puts the list away and does nothing more", async () => {
  await withPage({ width: 600 }, async (page) => {
    await open(page);
    await page.click(page.row("one"));
    await open(page);
    await page.send(page.fold, new FakeEvent("keydown", { key: "Escape" }));
    await page.send(page.fold, new FakeEvent("keydown", { key: "Escape", repeat: true }));
    assert.equal(page.left, "bar");
    assert.equal(page.view, "conversation", "the key's repeats left the conversation");
  });
});

test("Escape puts the list away before it answers the question whether to remove a session", async () => {
  await withPage({ width: 600 }, async (page) => {
    await open(page);
    await page.click(page.row("one"));
    const main = one(page.root, "main");
    await chooseIn(main, ASK_REMOVE, (el) => page.click(el));
    const asks = () => byClass(main, "remove-danger").length;
    assert.equal(asks(), 1);
    await open(page);
    await page.send(page.fold, new FakeEvent("keydown", { key: "Escape" }));
    assert.equal(page.left, "bar");
    assert.equal(asks(), 1, "one press put the list away and called the removal off");
    await page.send(page.fold, new FakeEvent("keydown", { key: "Escape" }));
    assert.equal(asks(), 0);
    assert.equal(page.view, "conversation");
  });
});

test("a list laid over the header's menu closes it, so one Escape puts the list away and the next goes home", async () => {
  await withPage({ width: 600 }, async (page) => {
    await open(page);
    await page.click(page.row("one"));
    const main = one(page.root, "main");
    const opener = dots(main);
    assert.ok(opener);
    await page.click(opener);
    assert.ok(menuItem(main, ASK_REMOVE) !== undefined);
    // A screen reader's press is a click alone, without the pointer's press and
    // the move of the focus that close a menu too.
    await page.click(page.fold);
    assert.equal(page.left, "over");
    assert.ok(menuItem(main, ASK_REMOVE) === undefined, "the menu closed as the list came over it");
    assert.equal(opener.getAttribute("aria-expanded"), "false");
    await page.send(page.fold, new FakeEvent("keydown", { key: "Escape" }));
    assert.equal(page.left, "bar");
    assert.equal(page.view, "conversation");
    assert.ok(menuItem(main, ASK_REMOVE) === undefined, "and it doesn't come back");
    await page.send(page.fold, new FakeEvent("keyup", { key: "Escape" }));
    await page.send(page.fold, new FakeEvent("keydown", { key: "Escape" }));
    assert.equal(page.view, "overview");
  });
});

test("the setup band under the list takes no focus while the list lies over it", async () => {
  const core = new Core();
  core.setup = [{ id: "niwa", state: "failing", sentence: "niwa isn't there.", fix: [] }];
  await withPage({ width: 600, core }, async (page) => {
    const band = one(page.root, "setup-band");
    assert.ok(!band.hasAttribute("inert"));
    await open(page);
    assert.ok(band.hasAttribute("inert"));
    await page.click(page.fold);
    assert.ok(!band.hasAttribute("inert"));
  });
});

test("a press beside the list leaves the focus where the keyboard can go on from", async () => {
  await withPage({ width: 600 }, async (page) => {
    await open(page);
    page.row("one").focus();
    const down = new FakeEvent("mousedown");
    await page.send(one(page.root, "veil"), down);
    assert.ok(down.defaultPrevented, "the browser takes the focus from the list");
    await page.click(one(page.root, "veil"));
    same(page.focused, page.fold, "the fold button has the focus");
  });
});

test("the list goes when something else changes what it lies over, and with a press on the title bar", async () => {
  let select: (id: string) => void = () => {};
  const bridge: Bridge = {
    onSelect: (fn: (id: string) => void) => {
      select = fn;
      return () => {};
    },
    onNotificationsOff: () => () => {},
    observe: () => {},
    listed: () => {},
    notificationsOff: async () => false,
    recheck: async () => {},
    githubSignIn: async () => null,
  };
  await withPage({ width: 600, bridge }, async (page) => {
    await open(page);
    await act(async () => select("one"));
    assert.equal(page.view, "conversation");
    assert.equal(page.left, "bar", "a notification was pressed");
    await open(page);
    await page.click(one(page.root, "refresh"));
    assert.equal(page.left, "bar", "Refresh was pressed");
    assert.equal(page.view, "conversation");
    await open(page);
    await page.click(one(page.root, "wordmark"));
    assert.equal(page.left, "bar", "the wordmark was pressed");
    assert.equal(page.view, "overview");
    await open(page);
    await page.click(one(page.root, "topbar-fill"));
    assert.equal(page.left, "bar", "the empty part was pressed");
  });
});

test("the title bar drags the window, but not while the list lies over the main area", async () => {
  const rules = readStylesheet(readFileSync("src/styles.css", "utf8"), "src/styles.css");
  const drags = (selector: string) =>
    rules.flatMap((r) => (r.type === "rule" && r.selectors.includes(selector) ? r.declarations.filter((d) => d.property === "-webkit-app-region").map((d) => d.value) : []));
  assert.deepEqual(drags(".topbar"), ["drag"]);
  assert.deepEqual(drags(".topbar.over"), ["no-drag"]);
  await withPage({ width: 600 }, async (page) => {
    const bar = one(page.root, "topbar");
    assert.ok(!bar.hasClass("over"));
    await open(page);
    assert.ok(bar.hasClass("over"));
    await page.click(one(page.root, "topbar-fill"));
    assert.ok(!bar.hasClass("over"));
    await page.resize(1600);
    assert.equal(page.left, "list");
    assert.ok(!bar.hasClass("over"));
  });
});

test("picking a session puts the list away and the focus on the main area, also when it's the open one", async () => {
  await withPage({ width: 600 }, async (page) => {
    for (const again of [false, true]) {
      await open(page);
      page.row("one").focus();
      await page.click(page.row("one"));
      assert.equal(page.left, "bar");
      assert.equal(page.view, "conversation", again ? "picking the open session left it" : "picking a session");
      same(page.focused, one(page.root, "main"), "the main area has the focus");
      assert.ok(veiled(page));
    }
  });
});

test("a menu item puts the list away and shows its screen", async () => {
  await withPage({ width: 600 }, async (page) => {
    await open(page);
    await page.click(page.row("one"));
    await open(page);
    await page.click(byClass(page.side, "menu-item").find((e) => e.textContent.includes("Overview")) ?? page.fold);
    assert.equal(page.left, "bar");
    assert.equal(page.view, "overview");
    // The count has a row of its own. It puts the list away too when its screen
    // is there already, so nothing but the press can.
    for (const before of ["overview", "waiting-screen"]) {
      assert.equal(page.view, before);
      await open(page);
      await page.click(one(page.side, "rail-waiting"));
      assert.equal(page.left, "bar", `from ${before}`);
      assert.equal(page.view, "waiting-screen");
    }
  });
});

test("New session in the laid-over list puts it away", async () => {
  await withPage({ width: 600 }, async (page) => {
    await open(page);
    await page.click(one(page.root, "rail-new"));
    assert.equal(page.left, "bar");
    assert.equal(page.view, "new-task");
  });
});

test("with room again the list is beside the main area, and the layer goes", async (t) => {
  const tick = clock(t);
  await withPage({ width: 600 }, async (page) => {
    await open(page);
    await page.resize(1200);
    assert.equal(page.left, "list");
    await tick(SETTLE_MS);
    assert.ok(!veiled(page));
    await page.resize(600);
    assert.equal(page.left, "bar", "the wish to see the list outlived the window that had no room");
  });
});

test("the stylesheet: the layer lies over the main area's column and under the list", () => {
  const rules = readStylesheet(readFileSync("src/styles.css", "utf8"), "src/styles.css");
  const of = (selector: string) =>
    Object.fromEntries(rules.flatMap((r) => (r.type === "rule" && r.selectors.includes(selector) ? r.declarations.map((d) => [d.property, d.value]) : [])));
  assert.equal(of(".veil")["grid-column"], "2");
  assert.equal(of(".veil")["grid-row"], "2 / -1");
  // Without a column of its own the main area goes beside the layer, in a
  // third column, and the layer is left with no width.
  assert.equal(of(".main")["grid-column"], "2");
  assert.ok(Number(of(".tasks.over")["z-index"]) > Number(of(".veil")["z-index"]));
  assert.deepEqual([of(".veil")["pointer-events"], of(".veil")["display"]], [undefined, undefined], "the layer takes no press");
  // A row's card lies over the list too, and it isn't in the main area.
  const over = [".veil", ".tasks.over", ".row-card"];
  assert.ok(Number(of(".row-card")["z-index"]) > Number(of(".tasks.over")["z-index"]));
  // Nothing in the main area is drawn over the layer.
  const others = rules.flatMap((r) => (r.type === "rule" && !r.selectors.some((s) => over.includes(s)) ? r.declarations.filter((d) => d.property === "z-index").map((d) => Number(d.value)) : []));
  assert.ok(Math.max(...others) < Number(of(".veil")["z-index"]));
});
