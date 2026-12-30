// The search by name above the list, in the whole page (framepage.tsx).
import { strict as assert } from "node:assert";
import { test, type TestContext } from "node:test";
import { SETTLE_MS } from "../src/cardPlace";
import { FIND, FOUND_NONE } from "../src/FindField";
import { elements, FakeElement, FakeEvent } from "./dom";
import { byClass, Core, one, type Page, same, shown, task, withPage, WS } from "./framepage";

type Input = FakeElement & { value: string };
const inputs = (root: FakeElement) => elements(root).filter((e) => e.localName === "input") as Input[];

// Family is a list with a branch two deep: the upload fix under the release
// plan, and the upload tests under that.
class Family extends Core {
  override tasks = [
    task("plan", "working", { name: "Plan the release", created: "2026-12-01T13:00:00Z" }),
    task("fix", "your_turn", { name: "Fix the Upload", created: "2026-12-01T12:00:00Z" }),
    task("tests", "working", { name: "upload tests", created: "2026-12-01T14:00:00Z" }),
    task("docs", "gone", { name: "Upload guide", created: "2026-12-01T15:00:00Z" }),
    task("icons", "your_turn", { name: "Draw the icons", created: "2026-12-01T11:00:00Z" }),
  ];
}

function family(): Core {
  const core = new Family();
  const plain = core.fetch;
  const links = [
    { id: "fix", parent: "plan" },
    { id: "tests", parent: "fix" },
  ];
  return Object.assign(core, {
    fetch: (async (input, init) =>
      input.startsWith("/api/lineage?")
        ? new Response(JSON.stringify({ schema: "bunki.lineage/v1", workspace_root: WS, status: "ok", links }))
        : plain(input, init)) as Core["fetch"],
  });
}

const box = (page: Page) => inputs(one(page.side, "find"))[0] as Input;
const names = (page: Page) => byClass(page.side, "task-name").map((e) => e.textContent);
const scroller = (page: Page) => one(one(page.side, "task-list"), "rail-scroll");
const isTree = (page: Page) => byClass(page.side, "tree").length > 0;
const chosen = (page: Page) => one(page.side, "chosen").textContent;

async function type(page: Page, text: string): Promise<void> {
  const field = box(page);
  field.focus();
  field.value = text;
  await page.send(field, new FakeEvent("input"));
  assert.equal(box(page).value, text);
}

async function escape(page: Page): Promise<FakeEvent> {
  const event = new FakeEvent("keydown", { key: "Escape" });
  await page.send(page.focused, event);
  return event;
}

// ROW is how high a row is drawn where the tests below lay the list out.
const ROW = 32;

// laidOut draws the rows one under the other, scrolled as the list is, on a
// clock the test moves.
async function laidOut(t: TestContext, body: (page: Page, clock: { now: number }) => Promise<void>): Promise<void> {
  const clock = { now: 10_000 };
  t.mock.method(performance, "now", () => clock.now);
  const proto = FakeElement.prototype as unknown as { getBoundingClientRect?: (this: FakeElement) => unknown };
  await withPage({ width: 1200, core: family() }, async (page) => {
    Object.defineProperty(proto, "parentElement", {
      configurable: true,
      get(this: FakeElement) {
        return this.parentNode instanceof FakeElement ? this.parentNode : null;
      },
    });
    proto.getBoundingClientRect = function () {
      const at = byClass(page.side, "task").findIndex((e) => e === this);
      const top = at < 0 ? 0 : 200 + at * ROW - scroller(page).scrollTop;
      return { top, bottom: at < 0 ? 0 : top + ROW, left: 0, right: 280 };
    };
    try {
      await body(page, clock);
    } finally {
      delete proto.getBoundingClientRect;
      Reflect.deleteProperty(proto, "parentElement");
    }
  });
}

test("typing a name draws one flat run of the sessions that have it, those under others too, in the list's order", async () => {
  await withPage({ width: 1200, core: family() }, async (page) => {
    assert.ok(isTree(page));
    assert.equal(names(page).length, 5);
    await type(page, "UPLOAD");
    assert.deepEqual(names(page), ["upload tests", "Fix the Upload", "Upload guide"], "newest first, and the gone one last");
    assert.ok(!isTree(page));
    await type(page, "upload t");
    assert.deepEqual(names(page), ["upload tests"]);
    await type(page, "  ");
    assert.ok(isTree(page), "blanks alone seek nothing");
  });
});

test("only a session's name is searched, not its state or its id", async () => {
  await withPage({ width: 1200, core: family() }, async (page) => {
    // Two sessions are working, and "docs" is the id of the upload guide.
    for (const text of ["working", "docs"]) {
      await type(page, text);
      assert.deepEqual(names(page), [], text);
    }
  });
});

test("a branch folded away is searched too, and is still folded once the field is empty", async () => {
  await withPage({ width: 1200, core: family() }, async (page) => {
    const toggle = byClass(page.side, "tree-toggle")[0] as FakeElement;
    await page.click(toggle);
    const before = names(page);
    assert.ok(!before.includes("upload tests"));
    await type(page, "upload tests");
    assert.deepEqual(names(page), ["upload tests"]);
    await type(page, "");
    assert.deepEqual(names(page), before);
    assert.equal(byClass(page.side, "tree-toggle")[0]?.getAttribute("aria-expanded"), "false");
  });
});

test("a search leaves the choice of tree or flat as it was", async () => {
  await withPage({ width: 1200, core: family() }, async (page) => {
    assert.equal(chosen(page), "Tree");
    await type(page, "upload");
    assert.equal(chosen(page), "Tree");
    await page.click(byClass(page.side, "rail-view-part").find((e) => e.textContent === "Flat") as FakeElement);
    assert.equal(names(page).length, 3);
    await type(page, "");
    assert.equal(chosen(page), "Flat");
    assert.ok(!isTree(page));
    assert.equal(names(page).length, 5);
  });
});

test("a layout turned to during a search stands at its top once the field is empty, and turned back at its old place", async () => {
  await withPage({ width: 1200, core: family() }, async (page) => {
    const press = (word: string) => page.click(byClass(page.side, "rail-view-part").find((e) => e.textContent === word) as FakeElement);
    scroller(page).scrollTop = 240;
    await type(page, "u");
    scroller(page).scrollTop = 30;
    await press("Flat");
    await type(page, "");
    assert.equal(scroller(page).scrollTop, 0, "the flat run was never at the tree's place");
    scroller(page).scrollTop = 80;
    await type(page, "u");
    await press("Flat");
    await type(page, "");
    assert.equal(scroller(page).scrollTop, 80, "the one that's chosen already turns nothing");
    await type(page, "u");
    await press("Tree");
    await type(page, "up");
    await press("Flat");
    await type(page, "");
    assert.equal(scroller(page).scrollTop, 80, "there and back");
    await type(page, "u");
    await press("Tree");
    await type(page, "");
    scroller(page).scrollTop = 60;
    await type(page, "u");
    await type(page, "");
    assert.equal(scroller(page).scrollTop, 60, "the next search starts anew");
  });
});

test("the list goes back to its place though a shorter one can't be scrolled that far", async (t) => {
  await laidOut(t, async (page) => {
    // As in a browser: the place is cut to what the rows drawn leave room for.
    const list = scroller(page);
    let top = 0;
    const most = () => Math.max(0, (byClass(page.side, "task").length - 2) * ROW);
    Object.defineProperty(list, "scrollTop", {
      configurable: true,
      get: () => (top = Math.min(top, most())),
      set: (to: number) => {
        top = Math.min(to, most());
      },
    });
    list.scrollTop = 80;
    assert.equal(list.scrollTop, 80);
    await type(page, "upload t");
    assert.equal(list.scrollTop, 0);
    await type(page, "");
    assert.equal(list.scrollTop, 80);
  });
});

test("the rows that Escape in the field brings back can be opened at once", async (t) => {
  await laidOut(t, async (page, clock) => {
    await type(page, "upload");
    clock.now += 5000;
    await page.send(box(page), new FakeEvent("keydown", { key: "Escape", timeStamp: clock.now }));
    await page.click(page.row("Draw the icons"), clock.now + 10);
    assert.equal(page.view, "conversation");
  });
});

test("a name no session has is answered in words", async () => {
  await withPage({ width: 1200, core: family() }, async (page) => {
    const said = () => byClass(page.side, "notice").map((e) => e.textContent);
    assert.deepEqual(said(), []);
    await type(page, "nowhere");
    assert.deepEqual(names(page), []);
    assert.deepEqual(said(), [FOUND_NONE]);
    await type(page, "icons");
    assert.deepEqual(said(), []);
  });
});

test("the list goes back to its place once the field is empty, and what's found is read from its top", async () => {
  await withPage({ width: 1200, core: family() }, async (page) => {
    scroller(page).scrollTop = 240;
    await type(page, "u");
    assert.equal(scroller(page).scrollTop, 0);
    scroller(page).scrollTop = 30;
    await type(page, "up");
    assert.equal(scroller(page).scrollTop, 0, "other results start at their top");
    scroller(page).scrollTop = 12;
    await type(page, "");
    assert.equal(scroller(page).scrollTop, 240);
    // Blanks seek nothing, so they don't move the list, and its place is
    // taken as the search begins.
    scroller(page).scrollTop = 80;
    await type(page, " ");
    assert.equal(scroller(page).scrollTop, 80);
    scroller(page).scrollTop = 90;
    await type(page, " u");
    await type(page, " ");
    assert.equal(scroller(page).scrollTop, 90);
  });
});

test("Escape empties the field and does nothing else, and in an empty field it does what it did", async () => {
  await withPage({ width: 1200, core: family() }, async (page) => {
    await page.click(page.row("Draw the icons"));
    assert.equal(page.view, "conversation");
    const field = box(page);
    await type(page, "upload");
    const first = await escape(page);
    assert.ok(first.defaultPrevented);
    assert.equal(box(page).value, "");
    assert.equal(names(page).length, 5);
    same(page.focused, field, "the field keeps the focus");
    assert.equal(page.view, "conversation");
    const second = await escape(page);
    assert.ok(!second.defaultPrevented, "the field takes an Escape it has no use for");
    assert.equal(page.view, "conversation", "the page's own Escape leaves a field alone");
    assert.equal(page.left, "list");
  });
});

test("with the list laid over the page, Escape puts the list away and leaves what's typed", async () => {
  await withPage({ width: 600, core: family() }, async (page) => {
    await page.click(page.fold);
    assert.equal(page.left, "over");
    await type(page, "upload");
    await escape(page);
    assert.equal(page.left, "bar");
    assert.equal(box(page).value, "upload");
    assert.ok(!shown(box(page)), "the bar has no field");
    await page.click(page.fold);
    assert.ok(shown(box(page)));
    assert.equal(names(page).length, 3);
  });
});

test("what's typed stays after a session is picked and through a fold, in one field", async () => {
  await withPage({ width: 1200, core: family() }, async (page) => {
    const field = box(page);
    await type(page, "upload");
    await page.click(page.row("upload tests"));
    assert.equal(page.view, "conversation");
    assert.equal(names(page).length, 3);
    await page.click(page.fold);
    assert.equal(page.left, "bar");
    await page.click(page.fold);
    same(box(page), field, "the field is another one after the fold");
    assert.equal(field.value, "upload");
    assert.equal(names(page).length, 3);
  });
});

test("the field has its name and stands outside what scrolls", async () => {
  await withPage({ width: 1200, core: family() }, async (page) => {
    assert.equal(box(page).getAttribute("aria-label"), FIND);
    assert.equal(box(page).getAttribute("placeholder"), FIND);
    assert.ok(!elements(scroller(page)).some((e) => e === box(page)), "the field scrolls with the list");
  });
});

test("a window that moves to another workspace starts with an empty field", async () => {
  // niwa no longer lists the window's workspace, so the page offers others.
  await withPage({ width: 1200, core: family(), root: "/work/gone" }, async (page) => {
    await type(page, "upload");
    const pick = byClass(page.root, "chooser-choice")[0];
    assert.ok(pick, "the chooser offers a workspace");
    await page.click(pick);
    assert.equal(names(page).length, 5);
    assert.equal(box(page).value, "");
  });
});

test("a window with no workspace has no search field", async () => {
  await withPage({ width: 1200, core: family(), root: null }, async (page) => {
    assert.equal(byClass(page.root, "find").length, 0);
  });
});

test("the count of waiting sessions is the same while something is sought", async () => {
  const core = family();
  core.tasks = [...core.tasks, task("asks", "waiting", { name: "Name the release" })];
  await withPage({ width: 1200, core }, async (page) => {
    const count = () => one(page.side, "rail-waiting").getAttribute("aria-label");
    const before = count();
    assert.match(before ?? "", /1 session/);
    for (const text of ["upload", "nowhere"]) {
      await type(page, text);
      assert.ok(!names(page).includes("Name the release"));
      assert.equal(count(), before);
    }
  });
});

test("an Escape that ends the composing of a letter leaves the field alone", async () => {
  await withPage({ width: 1200, core: family() }, async (page) => {
    await type(page, "upload");
    const event = new FakeEvent("keydown", { key: "Escape" });
    Reflect.set(event, "isComposing", true);
    await page.send(box(page), event);
    assert.equal(box(page).value, "upload");
  });
});

test("an Escape that ends the composing of a letter leaves a list laid over the page where it is", async () => {
  await withPage({ width: 600, core: family() }, async (page) => {
    await page.click(page.fold);
    assert.equal(page.left, "over");
    await type(page, "upload");
    const event = new FakeEvent("keydown", { key: "Escape" });
    Reflect.set(event, "isComposing", true);
    await page.send(box(page), event);
    assert.equal(page.left, "over");
    assert.equal(box(page).value, "upload");
    await escape(page);
    assert.equal(page.left, "bar", "the next Escape is the person's");
  });
});

test("with no session at all, a search doesn't say that none has the name", async () => {
  const core = family();
  core.tasks = [];
  await withPage({ width: 1200, core }, async (page) => {
    await type(page, "upload");
    assert.ok(!page.side.textContent.includes(FOUND_NONE));
  });
});

test("a blank after what was typed leaves the results where they are", async () => {
  await withPage({ width: 1200, core: family() }, async (page) => {
    await type(page, "upload");
    scroller(page).scrollTop = 30;
    await type(page, "upload ");
    assert.equal(scroller(page).scrollTop, 30);
  });
});

const STRIKES: Record<string, string[]> = { "a click": ["pointerdown", "pointerup", "click"], Enter: ["keydown", "click", "keyup"] };

for (const [strike, events] of Object.entries(STRIKES)) {
  const hit = async (page: Page, clock: { now: number }, name: string) => {
    for (const type of events) {
      await page.send(page.row(name), new FakeEvent(type, { timeStamp: clock.now, clientX: 50, clientY: 210, ...(type.startsWith("key") ? { key: "Enter" } : {}) }));
    }
  };

  test(`${strike} on a result that came where another was as the name was typed opens nothing for ${SETTLE_MS} ms, and then it does`, async (t) => {
    for (const [after, opens] of [
      [0, false],
      [SETTLE_MS - 1, false],
      [SETTLE_MS, true],
    ] as const) {
      await laidOut(t, async (page, clock) => {
        await type(page, "u");
        clock.now += 5000;
        // Under the first place stood another session until the name was typed.
        const first = names(page)[0];
        await type(page, "upload guide");
        assert.notEqual(first, "Upload guide");
        clock.now += after;
        await hit(page, clock, "Upload guide");
        assert.equal(page.view === "conversation", opens, `${after} ms after`);
      });
      t.mock.restoreAll();
    }
  });

  test(`${strike} on a result that words typed with a space moved under the pointer opens nothing`, async (t) => {
    await laidOut(t, async (page, clock) => {
      await type(page, "upload");
      scroller(page).scrollTop = ROW;
      await page.send(scroller(page), new FakeEvent("wheel", { timeStamp: clock.now }));
      await page.send(scroller(page), new FakeEvent("scroll", { timeStamp: clock.now }));
      clock.now += 5000;
      await page.send(box(page), new FakeEvent("keydown", { key: " ", timeStamp: clock.now }));
      await type(page, "upload t");
      await page.send(box(page), new FakeEvent("keyup", { key: " ", timeStamp: clock.now }));
      assert.equal(scroller(page).scrollTop, 0);
      clock.now += 100;
      await hit(page, clock, "upload tests");
      assert.equal(page.view, "overview");
      clock.now += SETTLE_MS;
      await hit(page, clock, "upload tests");
      assert.equal(page.view, "conversation");
    });
  });
}

for (const blank of ["", " "]) {
  test(`once the field is emptied by typing${blank === "" ? "" : ", but for a blank"}, the rows that come back take a press at once, and a double click reaches no other`, async (t) => {
    // The name was typed long ago or just now.
    for (const [presses, typed] of [
      [1, 5000],
      [2, 5000],
      [1, 100],
      [2, 100],
    ] as const) {
      await laidOut(t, async (page, clock) => {
        // The guard sees where the rows are before the name moves them.
        await page.resize(1200);
        clock.now += 5000;
        await type(page, "upload");
        const before = names(page).indexOf("upload tests");
        clock.now += typed;
        await type(page, blank);
        assert.notEqual(names(page).indexOf("upload tests"), before, "the row moved");
        for (let i = 1; i <= presses; i++) {
          clock.now += 30;
          const click = new FakeEvent("click", { timeStamp: clock.now, clientX: 50, clientY: 210, detail: i });
          await page.send(page.row("upload tests"), click);
          assert.ok(!click.defaultPrevented && !click.stopped, `press ${i} was dropped`);
        }
        // A second click on an open session's row changes nothing.
        const open = byClass(page.side, "task").find((e) => e.getAttribute("aria-current") === "true")?.getAttribute("data-settles");
        assert.equal(open, "row:tests", `${presses} presses, ${typed} ms after the name was typed`);
        assert.equal(page.view, "conversation");
      });
      t.mock.restoreAll();
    }
  });
}

test("a result that stays where it was can be opened at once", async (t) => {
  await laidOut(t, async (page, clock) => {
    await type(page, "upload");
    clock.now += 5000;
    await type(page, "upload t");
    await page.click(page.row("upload tests"), clock.now);
    assert.equal(page.view, "conversation");
  });
});
