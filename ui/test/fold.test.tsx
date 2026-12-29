// The list folded into the bar of icons and back, its width, and what of it is
// remembered: the whole page in the fake DOM (framepage.tsx). frameShape.test.ts
// has the widths at which the list folds.
import { strict as assert } from "node:assert";
import { readFileSync } from "node:fs";
import { test } from "node:test";
import { readStylesheet } from "../scripts/css.mjs";
import { SETTLE_MS } from "../src/cardPlace";
import { EDGE } from "../src/Frame";
import { FRAME_KEY, readFrame } from "../src/frameShape";
import { FOLD, UNFOLD } from "../src/Menu";
import { elements, FakeElement, FakeEvent } from "./dom";
import { byClass, Core, memory, one, type Page, same, shown, task, withPage, WS } from "./framepage";

const edge = (page: Page) => elements(page.side).find((e) => e.getAttribute("aria-label") === EDGE);

test("one button folds the list into the bar and brings it back, in its place in both shapes, and never both are drawn", async () => {
  await withPage({ width: 1600 }, async (page) => {
    const button = page.fold;
    assert.equal(page.left, "list");
    assert.equal(button.getAttribute("aria-label"), FOLD);
    button.focus();
    await page.click(button);
    assert.equal(page.left, "bar");
    same(page.fold, button, "it's the same button over the bar");
    assert.equal(button.getAttribute("aria-label"), UNFOLD);
    same(page.focused, button, "the button keeps the focus");
    same(elements(page.side).find((e) => e.localName === "button"), button, "it's the side's first control");
    await page.click(button);
    assert.equal(page.left, "list");
    assert.equal(byClass(one(page.root, "topbar"), "rail-fold").length, 0);
  });
});

test("the columns have the widths of the shape that's drawn", async () => {
  await withPage({ width: 1600 }, async (page) => {
    const widths = () => [one(page.root, "layout").style["gridTemplateColumns"], page.side.style["width"]];
    assert.deepEqual(widths(), ["304px minmax(0, 1fr)", "304px"]);
    await page.click(page.fold);
    assert.deepEqual(widths(), ["80px minmax(0, 1fr)", "80px"]);
    await page.resize(600);
    await page.click(page.fold);
    assert.equal(page.left, "over");
    assert.deepEqual(widths(), ["80px minmax(0, 1fr)", "304px"], "a list laid over takes no room from the main area");
  });
});

test("a double-click folds once, and two presses by key fold and unfold", async () => {
  await withPage({ width: 1600 }, async (page) => {
    await page.click(page.fold);
    await page.click(page.fold, performance.now());
    assert.equal(page.left, "bar", "the second click of a double-click unfolded the list");
    await page.send(page.fold, new FakeEvent("click", { timeStamp: performance.now(), detail: 0 }));
    assert.equal(page.left, "list");
  });
});

test("a press on the bar just after the list folded does nothing", async () => {
  await withPage({ width: 1600 }, async (page) => {
    await page.click(page.fold);
    const at = performance.now();
    await page.click(page.icon("New"), at);
    assert.equal(page.view, "home");
    await page.click(page.icon("New"), at + SETTLE_MS);
    assert.equal(page.view, "new-task");
  });
});

test("the list folds for want of room and comes back with it, but not when the person folded it", async () => {
  await withPage({ width: 1600 }, async (page) => {
    await page.resize(711);
    assert.equal(page.left, "bar");
    await page.resize(712);
    assert.equal(page.left, "list");
    await page.click(page.fold);
    await page.resize(711);
    await page.resize(1600);
    assert.equal(page.left, "bar");
  });
});

test("focus that was in the list goes to the fold button when the window folds it, and focus elsewhere stays", async () => {
  await withPage({ width: 1600 }, async (page) => {
    page.row("one").focus();
    await page.resize(600);
    same(page.focused, page.fold, "the fold button has the focus");
    await page.resize(1600);
    const refresh = one(page.root, "refresh");
    refresh.focus();
    await page.resize(600);
    same(page.focused, refresh, "the focus stayed on Refresh");
  });
});

test("each icon shows its screen and leaves the list folded, at 480 and 1200 wide", async () => {
  for (const width of [480, 1200]) {
    await withPage({ width }, async (page) => {
      if (page.left === "list") {
        await page.click(page.fold);
      }
      assert.ok(page.icon("Chat").hasAttribute("disabled"), "there's no conversation to go back to yet");
      await page.click(page.icon("New"));
      assert.equal(page.view, "new-task");
      assert.equal(page.icon("New").getAttribute("aria-current"), "page");
      await page.click(page.icon("Overview"));
      assert.equal(page.view, "home");
      assert.equal(page.icon("Overview").getAttribute("aria-current"), "page");
      assert.equal(page.icon("New").getAttribute("aria-current"), null);
      assert.equal(page.left, "bar");
    });
  }
});

test("New is off while no session can start", async () => {
  const core = new Core();
  core.setup = [{ id: "niwa", state: "failing", sentence: "niwa isn't there.", fix: [] }];
  await withPage({ width: 480, core }, async (page) => {
    assert.ok(page.icon("New").hasAttribute("disabled"));
  });
});

test("Chat goes back to the conversation left, says how many replies came meanwhile, and is off once its session is gone", async () => {
  const core = new Core();
  await withPage({ width: 1600, core }, async (page) => {
    await page.click(page.row("two"));
    assert.equal(page.view, "conversation");
    await page.click(page.fold);
    await page.click(page.icon("Overview"));
    assert.equal(byClass(page.icon("Chat"), "menu-badge").length, 0);
    core.tasks = [task("one", "your_turn"), task("two", "your_turn")];
    await page.click(one(page.root, "refresh"));
    assert.equal(one(page.icon("Chat"), "menu-badge").textContent, "1");
    assert.match(page.icon("Chat").getAttribute("aria-label") ?? "", /, 1 new reply$/);
    await page.click(page.icon("Chat"));
    assert.equal(page.view, "conversation");
    assert.equal(page.left, "bar");
    assert.equal(byClass(page.icon("Chat"), "menu-badge").length, 0);
    await page.click(page.icon("Overview"));
    core.tasks = [task("one", "your_turn")];
    await page.click(one(page.root, "refresh"));
    assert.ok(page.icon("Chat").hasAttribute("disabled"));
  });
});

test("the folded list stays there, hidden, so it's unfolded as it was", async () => {
  await withPage({ width: 1600 }, async (page) => {
    const row = page.row("one");
    await page.click(page.fold);
    assert.ok(!shown(row));
    await page.click(page.fold);
    same(page.row("one"), row, "it's the same row");
  });
});

test("a message half written stays in its box as the list folds, comes back and lies over the conversation", async () => {
  await withPage({ width: 1600 }, async (page) => {
    await page.click(page.row("one"));
    const find = () => elements(one(page.root, "main")).filter((e) => e.localName === "textarea" && shown(e));
    const box = find()[0] as FakeElement;
    Reflect.set(box, "value", "half a mess");
    await page.send(box, new FakeEvent("input"));
    const kept = (as: string) => {
      assert.equal(page.left, as);
      assert.equal(find().length, 1);
      same(find()[0], box, `the box is another one with the ${as}`);
      assert.equal(Reflect.get(box, "value"), "half a mess");
    };
    await page.click(page.fold);
    kept("bar");
    await page.click(page.fold);
    kept("list");
    await page.resize(600);
    kept("bar");
    await page.click(page.fold);
    kept("over");
    await page.resize(1600);
    kept("list");
  });
});

test("the list's edge follows the arrow keys between 288 and 400, and stops where the main area would get too narrow", async () => {
  await withPage({ width: 1600 }, async (page) => {
    const grip = edge(page);
    assert.ok(grip !== undefined);
    const press = async (key: string) => {
      await page.send(grip, new FakeEvent("keydown", { key }));
      return page.side.style["width"];
    };
    assert.equal(await press("ArrowRight"), "312px");
    assert.equal(await press("ArrowLeft"), "304px");
    assert.equal(await press("End"), "400px");
    assert.equal(await press("ArrowRight"), "400px");
    assert.equal(grip.getAttribute("aria-valuenow"), "400");
    assert.equal(await press("Home"), "288px");
    assert.equal(await press("ArrowLeft"), "288px");
    await page.resize(720);
    assert.equal(await press("End"), "312px");
    assert.equal(page.left, "list");
  });
});

test("a drag moves the edge as it goes, is written once at its end, and leaves the old width when it's called off", async () => {
  const storage = memory();
  await withPage({ width: 1600, storage }, async (page) => {
    const grip = edge(page) as FakeElement;
    Reflect.set(grip, "setPointerCapture", () => {});
    const send = async (type: string, clientX: number) => {
      await page.send(grip, new FakeEvent(type, { clientX }));
      return page.side.style["width"];
    };
    await send("pointerdown", 304);
    assert.equal(await send("pointermove", 350), "350px");
    assert.equal(await send("pointermove", 900), "400px");
    assert.equal(storage.writes, 0);
    assert.equal(await send("pointerup", 330), "330px");
    await send("lostpointercapture", 0);
    assert.equal(storage.writes, 1);
    assert.equal(await send("pointermove", 390), "330px", "the pointer moving on without a press");
    await send("pointerdown", 330);
    assert.equal(await send("pointermove", 300), "300px");
    assert.equal(await send("pointermove", 100), "288px");
    assert.equal(await send("pointercancel", 0), "330px");
    assert.equal(storage.writes, 1);
  });
});

test("the bar has no edge to drag", async () => {
  await withPage({ width: 480 }, async (page) => {
    assert.ok(edge(page) === undefined);
    await page.click(page.fold);
    assert.ok(edge(page) === undefined);
  });
});

test("a workspace's fold and width come back at the next start, and another's are its own", async () => {
  const storage = memory();
  await withPage({ width: 1600, storage }, async (page) => {
    await page.send(edge(page) as FakeElement, new FakeEvent("keydown", { key: "End" }));
    await page.click(page.fold);
  });
  assert.deepEqual(readFrame(storage, WS), { folded: true, width: 400 });
  await withPage({ width: 1600, storage }, async (page) => {
    assert.equal(page.left, "bar");
    await page.click(page.fold);
    assert.equal(page.side.style["width"], "400px");
  });
  await withPage({ width: 1600, storage, root: "/work/other" }, async (page) => {
    assert.equal(page.left, "list");
    assert.equal(page.side.style["width"], "304px");
  });
});

test("a list folded for want of room is open again at the next start with room, and a window with no workspace keeps nothing", async () => {
  const storage = memory();
  await withPage({ width: 480, storage }, async (page) => {
    await page.click(page.fold);
    await page.click(page.fold);
  });
  assert.equal(storage.writes, 0);
  await withPage({ width: 1600, storage, root: null }, async (page) => {
    await page.click(page.fold);
    assert.equal(page.left, "bar");
  });
  assert.equal(storage.kept.has(FRAME_KEY), false);
});

test("the stylesheet: the fold button is 64 by 34, and an icon with its word 52 high", () => {
  const rules = readStylesheet(readFileSync("src/styles.css", "utf8"), "src/styles.css");
  const value = (selector: string, property: string) => {
    for (const rule of rules) {
      if (rule.type === "rule" && rule.media === null && rule.selectors.includes(selector)) {
        for (const d of rule.declarations) {
          if (d.property === property) {
            return d.value;
          }
        }
      }
    }
    return undefined;
  };
  assert.deepEqual([value(".rail-fold", "width"), value(".rail-fold", "height"), value(".icon-item", "height")], ["64px", "34px", "52px"]);
  // A taller button beside it would push the fold button down.
  assert.equal(value(".rail-new", "height"), "34px");
  // The row it's in has the same rule over the list and over the bar.
  assert.equal(value(".fold-row", "padding"), "var(--s-1) var(--s-2)");
});
