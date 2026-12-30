// Find in the bar of icons and the search field on Overview, which is there while
// the list is folded, in the whole page (framepage.tsx).
import { strict as assert } from "node:assert";
import { test, type TestContext } from "node:test";
import { act } from "react";
import { SETTLE_MS } from "../src/cardPlace";
import { FIND, FOUND_NONE } from "../src/FindField";
import { elements, FakeElement, FakeEvent } from "./dom";
import { byClass, Core, one, type Page, same, shown, task, withPage, WS } from "./framepage";

type Input = FakeElement & { value: string };

const OTHER = "/work/other";

// Family has a branch two deep, a session that doesn't run and one that's gone,
// and a second workspace to go to.
class Family extends Core {
  override tasks = [
    task("plan", "working", { name: "Plan the release", created: "2026-12-01T13:00:00Z" }),
    task("fix", "your_turn", { name: "Fix the Upload", created: "2026-12-01T12:00:00Z" }),
    task("tests", "working", { name: "upload tests", created: "2026-12-01T14:00:00Z" }),
    task("old", "not_running", { name: "old upload page", created: "2026-12-01T09:00:00Z" }),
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
  const own: Record<string, unknown> = {
    "/api/lineage?": { schema: "bunki.lineage/v1", workspace_root: WS, status: "ok", links },
    "/api/workspaces": {
      schema: "bunki.workspaces/v1",
      state: "ready",
      workspaces: [
        { name: "ws", root: WS, skills: true },
        { name: "other", root: OTHER, skills: true },
      ],
      setup: [],
    },
  };
  return Object.assign(core, {
    fetch: (async (input, init) => {
      const found = Object.keys(own).find((path) => input.startsWith(path));
      return found === undefined ? plain(input, init) : new Response(JSON.stringify(own[found]));
    }) as Core["fetch"],
  });
}

const input = (root: FakeElement) => elements(one(root, "find")).find((e) => e.localName === "input") as Input;
const main = (page: Page) => one(page.root, "main");
const field = (page: Page) => input(main(page));
const listField = (page: Page) => input(page.side);
const headings = (page: Page) => elements(main(page)).filter((e) => e.localName === "h3").map((e) => e.textContent);
const entries = (page: Page) => byClass(main(page), "overview-entry");
const names = (page: Page) => entries(page).map((e) => one(e, "overview-name").textContent);
const rows = (page: Page) => byClass(page.side, "task-name").map((e) => e.textContent);
const entry = (page: Page, name: string) => entries(page).find((e) => one(e, "overview-name").textContent === name) as FakeElement;

async function type(page: Page, text: string, into = field(page)): Promise<void> {
  into.focus();
  into.value = text;
  await page.send(into, new FakeEvent("input"));
}

async function escape(page: Page, from = page.focused, init: { repeat?: boolean } = {}): Promise<void> {
  await page.send(from, new FakeEvent("keydown", { key: "Escape", ...init }));
}

// FOLDED_AT are widths with the list folded: by the person, and for want of room.
const FOLDED_AT = [1200, 480] as const;

async function folded(width: number, body: (page: Page) => Promise<void>, more: Partial<Parameters<typeof withPage>[0]> = {}): Promise<void> {
  await withPage({ width, core: family(), ...more }, async (page) => {
    if (page.left === "list") {
      await page.click(page.fold);
    }
    assert.equal(page.left, "bar");
    await body(page);
  });
}

test("Find is the bar's last icon and isn't in the open list's menu, beside the page or over it", async () => {
  for (const width of FOLDED_AT) {
    await folded(width, async (page) => {
      const icons = byClass(page.root, "icon-item");
      const find = page.icon("Find");
      same(icons.at(-1), find, "the last icon");
      assert.deepEqual([find.getAttribute("title"), find.getAttribute("aria-label"), find.localName], [FIND, FIND, "button"]);
      await page.click(page.fold);
      assert.equal(page.left, width === 480 ? "over" : "list");
      assert.ok(byClass(page.root, "menu-label").length > 0);
      assert.ok(!byClass(page.root, "menu-label").some((e) => e.textContent.startsWith("Find")));
    });
  }
});

test("Find opens Overview with the focus in its empty field, from another screen, from a session and from Overview itself", async () => {
  for (const width of FOLDED_AT) {
    await folded(width, async (page) => {
      const pressed = async (from: string) => {
        page.icon("Find").focus();
        await page.click(page.icon("Find"));
        assert.equal(page.view, "overview", from);
        same(page.focused, field(page), `${from}: the field has the focus`);
        assert.equal(field(page).value, "", from);
        assert.equal(page.icon("Overview").getAttribute("aria-current"), "page", from);
        assert.equal(page.icon("Find").getAttribute("aria-current"), null, from);
        assert.equal(page.left, "bar", from);
      };
      await page.click(page.icon("Waiting"));
      await pressed("the Waiting screen");
      await page.click(entry(page, "Plan the release"));
      assert.equal(page.view, "conversation");
      await pressed("a session");
      await type(page, "upload");
      await pressed("Overview with something typed");
      assert.ok(headings(page).length > 0);
    });
  }
});

test("Find leaves the pane with its conversation, however it's shown, and the session found has it beside or folded again, never enlarged", async () => {
  const shapes = [
    { shape: "beside", width: 1200, presses: [], again: "pane beside" },
    { shape: "folded", width: 1200, presses: ["pane-button"], again: undefined },
    { shape: "enlarged", width: 1200, presses: ["head-button"], again: "pane beside" },
    { shape: "in the conversation's place for want of room", width: 480, presses: ["pane-button"], again: undefined },
  ] as const;
  for (const { shape, width, presses, again } of shapes) {
    await folded(width, async (page) => {
      const pane = () => byClass(page.root, "pane")[0];
      const looks = () => pane()?.getAttribute("class") ?? undefined;
      await page.click(entry(page, "Plan the release"));
      for (const press of presses) {
        await page.click(one(press === "head-button" ? one(page.root, "pane-head") : page.root, press));
      }
      const covered = shape !== "beside" && shape !== "folded";
      assert.deepEqual([looks(), main(page).hasAttribute("inert")], [shape === "beside" ? "pane beside" : covered ? "pane over sheet" : undefined, covered], shape);
      // The focus is in the pane while there's one.
      const tab = byClass(page.root, "pane-tab")[0];
      (tab ?? page.icon("Find")).focus();
      await page.click(page.icon("Find"));
      assert.equal(page.view, "overview", shape);
      assert.equal(byClass(page.root, "pane").length + byClass(page.root, "pane-button").length, 0, `${shape}: Overview has no pane and no button for it`);
      assert.equal(main(page).hasAttribute("inert"), false, `${shape}: the field can be reached`);
      same(page.focused, field(page), `${shape}: the field has the focus`);
      await type(page, "plan");
      await page.click(entry(page, "Plan the release"));
      assert.deepEqual([page.view, looks(), main(page).hasAttribute("inert")], ["conversation", again, false], shape);
    });
  }
});

test("the field is on Overview only while the list is folded, and the list's own is the one to use otherwise", async () => {
  await withPage({ width: 1200, core: family() }, async (page) => {
    const which = () => [shown(listField(page)), shown(field(page))];
    assert.deepEqual(which(), [true, false], "the list is open");
    await page.click(page.fold);
    assert.deepEqual(which(), [false, true], "the person folded it");
    await type(page, "upload");
    await page.click(page.fold);
    assert.deepEqual(which(), [true, false]);
    assert.ok(headings(page).length > 0, "a search nobody sees leaves the headings");
    await page.click(page.fold);
    assert.equal(field(page).value, "upload", "it's there again");
    assert.deepEqual(headings(page), []);
  });
  await withPage({ width: 480, core: family() }, async (page) => {
    const which = () => [shown(listField(page)), shown(field(page))];
    assert.deepEqual(which(), [false, true], "too narrow for both");
    await page.click(page.fold);
    assert.equal(page.left, "over");
    assert.deepEqual(which(), [true, false], "the list lies over the page");
  });
});

test("Overview's field stands between the counts and the headings, and its hover text names no key", async () => {
  await folded(480, async (page) => {
    const parts = one(page.root, "overview").childNodes as unknown as FakeElement[];
    const at = (name: string) => parts.findIndex((e) => e.hasClass(name));
    assert.ok(at("overview-lead") >= 0);
    assert.equal(at("overview-find"), at("overview-lead") + 1);
    assert.ok(at("overview-groups") > at("overview-find"));
    assert.deepEqual([field(page).getAttribute("title"), field(page).getAttribute("aria-label")], [FIND, FIND]);
  });
});

test("Overview finds the sessions the list finds for the same text, in the same order, with no heading", async () => {
  await folded(1200, async (page) => {
    for (const text of ["UPLOAD", "upload t", " the ", "docs", "working", "o"]) {
      await type(page, text);
      await type(page, text, listField(page));
      assert.deepEqual(names(page), rows(page), text);
      assert.deepEqual(headings(page), [], text);
    }
    await type(page, "upload");
    assert.deepEqual(names(page), ["upload tests", "Fix the Upload", "old upload page", "Upload guide"], "one under another, one that doesn't run and one that's gone among them");
    await type(page, "  ");
    assert.ok(headings(page).length > 0, "blanks alone seek nothing");
  });
});

test("a session that's found says its state's word alone, and pressing it opens it", async () => {
  await folded(480, async (page) => {
    await type(page, "e");
    const lines = Object.fromEntries(entries(page).map((e) => [one(e, "overview-name").textContent, one(e, "overview-line").textContent]));
    assert.equal(lines["Plan the release"], "Working", "not what's under it");
    assert.equal(lines["Upload guide"], "Session gone");
    assert.equal(byClass(entry(page, "Plan the release"), "mark-shape").length, 1);
    await page.click(entry(page, "Plan the release"));
    assert.equal(page.view, "conversation");
  });
});

test("a name no session has is answered in words on Overview, but not in a workspace with no sessions", async () => {
  const said = (page: Page) => elements(main(page)).filter((e) => e.getAttribute("role") === "status").map((e) => e.textContent);
  await folded(480, async (page) => {
    assert.deepEqual(said(page), []);
    await type(page, "nothing like it");
    assert.deepEqual(said(page), [FOUND_NONE]);
    assert.deepEqual([names(page), headings(page)], [[], []]);
  });
  const none = new Core();
  none.tasks = [];
  await folded(
    480,
    async (page) => {
      await type(page, "x");
      assert.deepEqual(said(page), []);
    },
    { core: none },
  );
});

test("the two searches are apart: the list's text stays, and Overview's goes with a session, another screen, Overview's own icon and another workspace", async () => {
  await withPage({ width: 1200, core: family() }, async (page) => {
    await type(page, "icons", listField(page));
    await page.click(page.fold);
    assert.equal(field(page).value, "", "the list's text isn't Overview's");
    const ways: Record<string, () => Promise<void>> = {
      "a session": () => page.click(entry(page, "upload tests")),
      "another screen": () => page.click(page.icon("Waiting")),
      "Overview's icon": () => page.click(page.icon("Overview")),
      "another workspace": async () => {
        await page.click(page.icon("Workspaces"));
        await page.click(byClass(main(page), "chooser-choice").find((e) => e.textContent.includes("other")) as FakeElement);
      },
    };
    for (const [way, go] of Object.entries(ways)) {
      await type(page, "upload");
      assert.deepEqual(headings(page), [], way);
      await go();
      if (way !== "another workspace") {
        await page.click(page.fold);
        assert.equal(listField(page).value, "icons", way);
        assert.deepEqual(rows(page), ["Draw the icons"], way);
        await page.click(page.fold);
        // Back by a row or an entry, not by an icon that would empty the field.
        await escape(page, page.root);
      }
      assert.equal(page.view, "overview", way);
      assert.equal(field(page).value, "", way);
    }
  });
});

test("Escape empties Overview's field first, and only the next press does what it did before", async () => {
  let start: (id: string) => void = () => {};
  const started = (_: string, fn: (id: string) => void) => {
    start = fn;
    return () => {};
  };
  // from is where the key is pressed: in the field, on an entry and nowhere.
  for (const from of ["field", "entry", "page"] as const) {
    await folded(
      480,
      async (page) => {
        await type(page, "icons", listField(page));
        // Overview's field is a new one after another screen, and is still asked first.
        await page.click(page.icon("Waiting"));
        await page.click(page.icon("Overview"));
        // A start's notice goes when the page goes home, so it tells whether it did.
        await act(async () => start(""));
        const notice = () => byClass(main(page), "sent").length;
        assert.equal(notice(), 1);
        await type(page, "upload");
        if (from === "entry") {
          entry(page, "upload tests").focus();
        }
        await escape(page, from === "page" ? page.root : page.focused);
        assert.equal(field(page).value, "", from);
        assert.ok(headings(page).length > 0);
        assert.equal(notice(), 1, `${from}: one press does one thing`);
        same(page.focused, field(page), `${from}: the focus is in the field`);
        await escape(page, page.root, { repeat: true });
        assert.equal(notice(), 1, `${from}: held down it does nothing more`);
        await escape(page, page.root);
        assert.equal(notice(), 0, `${from}: the next press goes home`);
        assert.equal(listField(page).value, "icons", "the list's field is hidden and keeps its text");
      },
      { started },
    );
  }
});

test("with the list laid over Overview, Escape puts it away and leaves both texts, and the next one empties Overview's", async () => {
  await folded(480, async (page) => {
    await type(page, "upload");
    await page.click(page.fold);
    await type(page, "icons", listField(page));
    const texts = () => [listField(page).value, field(page).value];
    await escape(page);
    assert.equal(page.left, "bar");
    assert.deepEqual(texts(), ["icons", "upload"]);
    await escape(page, page.root);
    assert.deepEqual(texts(), ["icons", ""]);
  });
  await folded(1200, async (page) => {
    await type(page, "upload");
    await page.click(page.fold);
    await type(page, "icons", listField(page));
    await escape(page, page.root);
    assert.deepEqual([listField(page).value, field(page).value], ["", "upload"], "Overview's is hidden beside the open list");
    await escape(page, page.root);
    assert.equal(field(page).value, "upload", "nor does the next one empty what nobody sees");
  });
});

test("when the list comes while the focus is in Overview's field, the fold button gets it, and an entry keeps it", async (t) => {
  t.mock.getter(navigator, "platform", () => "Linux x86_64");
  const byKey = (page: Page) => page.send(page.focused, new FakeEvent("keydown", { key: "b", code: "KeyB", ctrlKey: true }));
  const ways: [string, number, (page: Page) => Promise<void>, string][] = [
    ["the fold key beside the page", 1200, byKey, "list"],
    ["the fold key over the page", 480, byKey, "over"],
    ["a wider window", 480, (page) => page.resize(1200), "list"],
  ];
  for (const [way, width, come, left] of ways) {
    await folded(width, async (page) => {
      await type(page, "upload");
      await come(page);
      assert.equal(page.left, left, way);
      same(page.focused, page.fold, `${way}: the fold button has the focus`);
      assert.equal(field(page).value, "upload", way);
    });
  }
  await folded(1200, async (page) => {
    const on = entry(page, "upload tests");
    on.focus();
    await page.click(page.fold);
    assert.equal(page.left, "list");
    same(page.focused, on, "the entry keeps the focus");
  });
});

test("a workspace whose list isn't folded gives the focus to the main area, also after a resize that folded nothing", async () => {
  for (const resized of [false, true]) {
    await folded(1200, async (page) => {
      await page.click(page.icon("Workspaces"));
      const other = byClass(main(page), "chooser-choice").find((e) => e.textContent.includes("other")) as FakeElement;
      other.focus();
      if (resized) {
        await page.resize(1190);
        assert.equal(page.left, "bar");
      }
      // A browser gives the focus to the body as the line goes.
      const doc = page.root.ownerDocument as unknown as { activeElement: FakeElement; body: FakeElement };
      const { removeChild } = FakeElement.prototype;
      Reflect.set(FakeElement.prototype, "removeChild", function (this: FakeElement, child: FakeElement) {
        removeChild.call(this, child);
        if (child.contains(doc.activeElement)) {
          doc.activeElement = doc.body;
        }
        return child;
      });
      try {
        await page.click(other);
      } finally {
        Reflect.deleteProperty(FakeElement.prototype, "removeChild");
      }
      assert.equal(page.left, "list", "the other workspace's list isn't folded");
      same(page.focused, main(page), `${resized ? "after" : "without"} a resize`);
    });
  }
});

test("Control or Command with K goes to the list's field from Overview's, and brings the list back first", async (t) => {
  for (const [platform, held] of [
    ["Linux x86_64", { ctrlKey: true }],
    ["MacIntel", { metaKey: true }],
  ] as const) {
    t.mock.getter(navigator, "platform", () => platform);
    for (const width of FOLDED_AT) {
      await folded(width, async (page) => {
        Reflect.set(listField(page), "select", () => {});
        await type(page, "upload");
        await page.send(field(page), new FakeEvent("keydown", { key: "k", code: "KeyK", ...held }));
        assert.equal(page.left, width === 480 ? "over" : "list", platform);
        same(page.focused, listField(page), "the list's field has the focus");
      });
    }
    t.mock.restoreAll();
  }
});

// LINE is how high an entry or a heading is where the tests below lay them out.
const LINE = 40;

// laidOut draws Overview's headings and entries one under the other, on a clock
// the test moves.
async function laidOut(t: TestContext, body: (page: Page, clock: { now: number }) => Promise<void>): Promise<void> {
  const clock = { now: 10_000 };
  t.mock.method(performance, "now", () => clock.now);
  const proto = FakeElement.prototype as unknown as { getBoundingClientRect?: (this: FakeElement) => unknown };
  try {
    await folded(480, async (page) => {
      Object.defineProperty(proto, "parentElement", {
        configurable: true,
        get(this: FakeElement) {
          return this.parentNode instanceof FakeElement ? this.parentNode : null;
        },
      });
      proto.getBoundingClientRect = function () {
        const run = byClass(page.root, "overview-groups")[0];
        const at = run === undefined ? -1 : (run.childNodes as unknown as FakeElement[]).findIndex((e) => e === this);
        const top = at < 0 ? 0 : 200 + at * LINE;
        return { top, bottom: at < 0 ? 0 : top + LINE, left: 0, right: 400 };
      };
      try {
        await page.resize(480);
        clock.now += 5000;
        await body(page, clock);
      } finally {
        delete proto.getBoundingClientRect;
        Reflect.deleteProperty(proto, "parentElement");
      }
    });
  } finally {
    t.mock.restoreAll();
  }
}

const place = (e: FakeElement) => (e as unknown as { getBoundingClientRect(): { top: number } }).getBoundingClientRect().top;

const STRIKES = ["a click", "Enter"] as const;

async function strike(page: Page, clock: { now: number }, how: (typeof STRIKES)[number], on: FakeElement): Promise<void> {
  const at = { timeStamp: clock.now, clientX: 50, clientY: place(on) + 5 };
  for (const event of how === "a click" ? ["pointerdown", "pointerup", "click"] : ["keydown", "click", "keyup"]) {
    await page.send(on, new FakeEvent(event, how === "a click" ? at : { ...at, key: "Enter" }));
  }
}

for (const how of STRIKES) {
  test(`${how} on an entry that typing a name moved opens nothing for ${SETTLE_MS} ms, and then it does`, async (t) => {
    for (const [after, opens] of [
      [0, false],
      [SETTLE_MS - 1, false],
      [SETTLE_MS, true],
    ] as const) {
      await laidOut(t, async (page, clock) => {
        const before = place(entry(page, "Fix the Upload"));
        await type(page, "upload");
        assert.notEqual(place(entry(page, "Fix the Upload")), before, "it moved");
        clock.now += after;
        await strike(page, clock, how, entry(page, "Fix the Upload"));
        assert.equal(page.view === "conversation", opens, `${after} ms after`);
      });
    }
  });

  for (const emptied of ["typing", "Escape"] as const) {
    test(`once ${emptied} emptied Overview's field, ${how} on an entry that came back opens it at once`, async (t) => {
      // The name may have moved the entry long ago or just now.
      for (const typed of [5000, 100]) {
        await laidOut(t, async (page, clock) => {
          await type(page, "upload");
          clock.now += typed;
          const before = place(entry(page, "Fix the Upload"));
          await (emptied === "typing" ? type(page, "") : escape(page));
          assert.notEqual(place(entry(page, "Fix the Upload")), before, "it moved");
          clock.now += 30;
          await strike(page, clock, how, entry(page, "Fix the Upload"));
          assert.equal(page.view, "conversation", `${typed} ms after the name was typed`);
        });
      }
    });
  }
}
