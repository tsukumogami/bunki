// The list laid over the conversation where the window has no room for it, and
// the clear layer that takes the presses meant for the list: the whole page in
// the fake DOM (framepage.tsx).
import { strict as assert } from "node:assert";
import { readFileSync } from "node:fs";
import { test, type TestContext } from "node:test";
import { act } from "react";
import { readStylesheet } from "../scripts/css.mjs";
import { SETTLE_MS } from "../src/cardPlace";
import { FakeEvent } from "./dom";
import { byClass, memory, one, type Page, same, withPage } from "./framepage";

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
    assert.equal(page.view, "home");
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
    assert.equal(page.view, "home");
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
  // Nothing in the main area is drawn over the layer.
  const others = rules.flatMap((r) => (r.type === "rule" && !r.selectors.some((s) => s === ".veil" || s === ".tasks.over") ? r.declarations.filter((d) => d.property === "z-index").map((d) => Number(d.value)) : []));
  assert.ok(Math.max(...others) < Number(of(".veil")["z-index"]));
});
