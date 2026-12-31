// The list laid over the conversation where the window has no room for it, and
// the clear layer that takes the presses meant for the list: the whole page in
// the fake DOM (framepage.tsx).
import { strict as assert } from "node:assert";
import { readFileSync } from "node:fs";
import { test, type TestContext } from "node:test";
import { act } from "react";
import { readStylesheet } from "../scripts/css.mjs";
import { SETTLE_MS } from "../src/cardPlace";
import { SPOT } from "../src/Frame";
import { elements, FakeElement, FakeEvent } from "./dom";
import { byClass, Core, memory, one, type Page, same, shown, withPage } from "./framepage";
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

test("focus in what the list is laid over goes to the fold button, and stays there once the list is put away", async () => {
  const box = (page: Page) => elements(one(page.root, "main")).find((e) => e.localName === "textarea" && shown(e)) as FakeElement;
  const places: Record<string, (page: Page) => Promise<FakeElement>> = {
    "an entry": async (page) => byClass(page.root, "overview-entry")[0] as FakeElement,
    "a message": async (page) => {
      await page.click(byClass(page.root, "overview-entry")[0] as FakeElement);
      assert.equal(page.view, "conversation");
      return box(page);
    },
    "the new-session form": async (page) => {
      await page.click(page.icon("New"));
      assert.equal(page.view, "new-task");
      return box(page);
    },
  };
  for (const [where, at] of Object.entries(places)) {
    await withPage({ width: 600 }, async (page) => {
      const on = await at(page);
      on.focus();
      // The keys fold the list without a press that takes the focus itself.
      const fold = () => page.send(page.root, new FakeEvent("keydown", { key: "b", code: "KeyB", ctrlKey: true }));
      await fold();
      assert.equal(page.left, "over", where);
      same(page.focused, page.fold, `${where}: the fold button has the focus`);
      await fold();
      assert.equal(page.left, "bar", where);
      same(page.focused, page.fold, `${where}: it still has it`);
    });
  }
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

// covers says what the layer lies over: all of the main area, or a square, by
// its left and top edges, its width and its height.
function covers(page: Page): string[] | "all" | "nothing" {
  const [layer] = byClass(page.root, "veil");
  return layer === undefined ? "nothing" : layer.hasClass("spot") ? ["left", "top", "width", "height"].map((side) => layer.style[side] ?? "") : "all";
}
const at = (x: number, y: number) => new FakeEvent("click", { clientX: x, clientY: y });
const HALF = SPOT / 2;

const PRESSES: Record<string, (page: Page) => FakeElement> = {
  "a press beside the list": (page) => one(page.root, "veil"),
  "a session picked in it": (page) => page.row("one"),
  "an item of its menu": (page) => one(page.side, "rail-waiting"),
};

for (const [what, press] of Object.entries(PRESSES)) {
  test(`${what} puts the list away, and only the spot that was pressed takes no press for 700 ms`, async (t) => {
    const tick = clock(t);
    await withPage({ width: 600 }, async (page) => {
      await open(page);
      assert.equal(covers(page), "all");
      await page.send(press(page), at(200, 300));
      assert.equal(page.left, "bar");
      const spot = [`${200 - HALF}px`, `${300 - HALF}px`, `${SPOT}px`, `${SPOT}px`];
      assert.deepEqual(covers(page), spot, "the main area waits elsewhere too, or the second click of a double-click lands on it");
      const view = page.view;
      const down = new FakeEvent("mousedown");
      await page.send(one(page.root, "veil"), down);
      assert.ok(down.defaultPrevented, "the second press of a double-click takes the focus");
      await page.send(one(page.root, "veil"), at(200, 300));
      assert.equal(page.left, "bar");
      assert.equal(page.view, view);
      await tick(SETTLE_MS - 1);
      assert.deepEqual(covers(page), spot);
      await tick(1);
      assert.equal(covers(page), "nothing");
    });
  });
}

test("a list put away by a key, or by what stays where it was, leaves nothing over the main area", async () => {
  await withPage({ width: 600 }, async (page) => {
    const ways: Record<string, () => Promise<void>> = {
      Escape: () => page.send(page.fold, new FakeEvent("keydown", { key: "Escape" })),
      "Control+B": () => page.send(page.fold, new FakeEvent("keydown", { key: "b", ctrlKey: true })),
      "Enter on a row": () => page.send(page.row("one"), new FakeEvent("click", { detail: 0 })),
      "the fold button": () => page.click(page.fold),
      "the title bar": () => page.click(one(page.root, "topbar-fill")),
    };
    for (const [what, away] of Object.entries(ways)) {
      await open(page);
      await away();
      assert.equal(page.left, "bar", what);
      assert.equal(covers(page), "nothing", what);
      // The icons that came under the list take a press at once too.
      await page.click(page.icon("New"), performance.now());
      assert.equal(page.view, "new-task", what);
      await page.click(page.icon("Overview"));
    }
  });
});

test("the fold button leaves nothing where it was pressed while it keeps its place, and the square when folding moved it", async (t) => {
  const tick = clock(t);
  // Zoomed in on a low window the page scrolls under the list, and the bar's
  // width, once it's set, ends that.
  let scrolled = 0;
  let side: FakeElement | undefined;
  Reflect.set(FakeElement.prototype, "getBoundingClientRect", () => ({ top: side?.style["width"] === "304px" ? 48 - scrolled : 48 }));
  try {
    for (const width of [600, 1600]) {
      await withPage({ width }, async (page) => {
        side = page.side;
        for (const from of [0, 34]) {
          if (page.left === "bar") {
            await page.click(page.fold);
          }
          assert.equal(page.side.style["width"], "304px");
          scrolled = from;
          await page.send(page.fold, at(40, 31));
          assert.equal(page.left, "bar");
          assert.deepEqual(covers(page), from === 0 ? "nothing" : [`${40 - HALF}px`, `${31 - HALF}px`, `${SPOT}px`, `${SPOT}px`], `${width} wide, scrolled ${from}`);
          await tick(SETTLE_MS);
          assert.equal(covers(page), "nothing");
        }
      });
    }
  } finally {
    Reflect.deleteProperty(FakeElement.prototype, "getBoundingClientRect");
  }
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
    // Opened again while the square was still there, the layer is another one.
    await page.send(one(page.root, "veil"), at(200, 300));
    assert.notEqual(covers(page), "nothing");
    await open(page);
    assert.equal(covers(page), "all");
    const down = new FakeEvent("mousedown");
    await page.send(one(page.root, "veil"), down);
    assert.ok(down.defaultPrevented, "a press beside the list opened again takes the focus from it");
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

// notified is a bridge, and select what a press on a session's notification does.
let select: (id: string) => void = () => {};
const notified: Bridge = {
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

test("a list that goes by itself leaves the layer over the whole main area for 700 ms", async (t) => {
  const tick = clock(t);
  await withPage({ width: 600, bridge: notified }, async (page) => {
    await open(page);
    await tick(5000);
    await act(async () => select("one"));
    assert.equal(page.left, "bar");
    await tick(SETTLE_MS - 1);
    assert.equal(covers(page), "all");
    await tick(1);
    assert.equal(covers(page), "nothing");
  });
});

test("the list goes when something else changes what it lies over, and with a press on the title bar", async () => {
  const bridge = notified;
  await withPage({ width: 600, bridge }, async (page) => {
    await open(page);
    await act(async () => select("one"));
    assert.equal(page.view, "conversation");
    assert.equal(page.left, "bar", "a notification was pressed");
    await open(page);
    await page.click(one(page.root, "topbar-workspace"));
    assert.equal(page.left, "bar", "the workspace's name was pressed");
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
    for (const again of [false, true, true]) {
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
  assert.equal(of(".veil")["grid-column"], "2 / -1", "the layer covers the main area, and the pane where there is one");
  assert.equal(of(".veil")["grid-row"], "2 / -1");
  // What's left of it is placed in the window, where the person pressed.
  assert.equal(of(".veil.spot")["position"], "fixed");
  // Without a column of its own the main area goes beside the layer, in a
  // third column, and the layer is left with no width.
  assert.equal(of(".main")["grid-column"], "2");
  assert.ok(Number(of(".tasks.over")["z-index"]) > Number(of(".veil")["z-index"]));
  assert.deepEqual([of(".veil")["pointer-events"], of(".veil")["display"]], [undefined, undefined], "the layer takes no press");
  // A row's card lies over the list too, and it isn't in the main area.
  // The title bar's menu, while it's open, lies over all of them.
  const over = [".veil", ".tasks.over", ".row-card", ".topbar:has(.workspace-menu)"];
  assert.ok(Number(of(".row-card")["z-index"]) > Number(of(".tasks.over")["z-index"]));
  const bar = Number(of(".topbar:has(.workspace-menu)")["z-index"]);
  assert.ok(bar > Number(of(".row-card")["z-index"]));
  // The pane, its fold button and the sheet are there too: whatever has a level
  // of its own, the bar's open menu has a higher one.
  const levels = rules.flatMap((r) => (r.type === "rule" ? r.declarations.filter((d) => d.property === "z-index").map((d) => [r.selectors.join(", "), Number(d.value)] as const) : []));
  assert.deepEqual(levels.filter(([selector, level]) => level >= bar && selector !== ".topbar:has(.workspace-menu)"), []);
  assert.equal(of(".topbar")["position"], "relative", "without it the bar's level counts for nothing");
  assert.equal(of(".topbar")["overflow"], undefined, "the bar cuts its menu off");
  // Nothing in the main area is drawn over the layer.
  const others = rules.flatMap((r) => (r.type === "rule" && !r.selectors.some((s) => over.includes(s)) ? r.declarations.filter((d) => d.property === "z-index").map((d) => Number(d.value)) : []));
  assert.ok(Math.max(...others) < Number(of(".veil")["z-index"]));
});
