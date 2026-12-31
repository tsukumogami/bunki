// The pane beside a conversation in the whole page: the title bar's button, its
// width and its edge, the conversation it covers, the keyboard's focus, and what
// of it is remembered (framepage.tsx). paneShape.test.ts has the widths at which
// it folds, and sidepane.test.tsx what's in it.
import { strict as assert } from "node:assert";
import { readFileSync } from "node:fs";
import { test, type TestContext } from "node:test";
import { act } from "react";
import { readStylesheet } from "../scripts/css.mjs";
import { SETTLE_MS } from "../src/cardPlace";
import { FIND } from "../src/FindField";
import { EDGE, PANE_EDGE } from "../src/Frame";
import { FRAME_KEY, readFrame, USUAL, writeFrame } from "../src/frameShape";
import { ASK_REMOVE } from "../src/MoreMenu";
import { readPane, USUAL_PANE, writePane } from "../src/paneShape";
import type { Bridge } from "../src/notify";
import type { PresenceHost } from "../src/presence";
import { BACK, ENLARGE, FOLD_PANE, OPEN_PANE } from "../src/SidePane";
import { elements, type FakeElement, FakeEvent } from "./dom";
import { chooseIn, dots, menuItem } from "./menu";
import { byClass, Core, memory, one, type Page, same, shown, task, withPage, WS } from "./framepage";

const OTHER = "/work/other";

const run = (id: string, state: string) => ({ id, state, last_activity: "2026-12-16T22:00:00Z", history: [{ state: "entry", entered_at: "2026-12-16T21:00:00Z" }, { state, entered_at: "2026-12-16T21:10:00Z" }] });

function core(): Core {
  const made = new Core();
  made.steps.set("one", [run("first-run", "scrutiny")]);
  made.steps.set("two", [run("second-run", "analysis")]);
  return made;
}

const named = (page: Page, name: string) => elements(page.root).find((e) => e.getAttribute("aria-label") === name) as FakeElement;
const paneOf = (page: Page) => byClass(page.root, "pane")[0] as FakeElement;
const button = (page: Page) => one(page.root, "pane-button");
// size is the button that gives the pane the conversation's place, or gives it back.
const size = (page: Page) => elements(one(page.root, "pane-head")).find((e) => e.localName === "button" && !e.hasClass("pane-tab")) as FakeElement;
// wide is the button in the conversation's header that expands it, none in a
// window without room for the list.
const wide = (page: Page) => elements(one(page.root, "conversation-head")).find((e) => /^(Expand the conversation|Bring back .*)$/.test(e.getAttribute("aria-label") ?? "")) as FakeElement;
const says = (page: Page) => wide(page)?.getAttribute("aria-label");
const main = (page: Page) => one(page.root, "main");
const columns = (page: Page) => one(page.root, "layout").style["gridTemplateColumns"];
const key = (el: FakeElement, page: Page, name: string) => page.send(el, new FakeEvent("keydown", { key: name }));

// toSteps shows the steps, which aren't the first tab.
async function toSteps(page: Page): Promise<void> {
  const [steps] = byClass(page.root, "pane-tab").filter((e) => e.textContent === "Steps");
  if (steps !== undefined) {
    await page.click(steps);
  }
}

// look says how the pane is drawn, and fails when the button or the conversation
// says something else.
function look(page: Page): "none" | "folded" | "beside" | "over" {
  const [pane, ...more] = byClass(page.root, "pane");
  assert.equal(more.length, 0, "there are two panes");
  const [press] = byClass(page.root, "pane-button");
  assert.equal(press?.getAttribute("aria-pressed"), press === undefined ? undefined : String(pane !== undefined));
  assert.equal(press?.getAttribute("aria-label"), press === undefined ? undefined : pane === undefined ? OPEN_PANE : FOLD_PANE);
  assert.equal(press?.getAttribute("title"), press?.getAttribute("aria-label"));
  const over = pane?.hasClass("over") === true;
  assert.equal(main(page).hasClass("covered"), over);
  assert.equal(main(page).hasClass("paned"), pane !== undefined && !over);
  if (press === undefined) {
    assert.ok(pane === undefined, "a pane without a button");
    return "none";
  }
  return pane === undefined ? "folded" : over ? "over" : "beside";
}

async function withSession(width: number, body: (page: Page) => Promise<void>, more: { storage?: ReturnType<typeof memory>; core?: Core; presence?: PresenceHost; bridge?: Bridge } = {}): Promise<void> {
  await withPage({ width, core: more.core ?? core(), ...(more.storage === undefined ? {} : { storage: more.storage }), ...(more.presence === undefined ? {} : { presence: more.presence }), ...(more.bridge === undefined ? {} : { bridge: more.bridge }) }, async (page) => {
    if (page.left === "bar") {
      await page.click(page.fold);
    }
    await page.click(page.row("one"));
    assert.equal(page.view, "conversation");
    // A pick is stored, so a test that looks at the storage picks for itself.
    if (more.storage === undefined) {
      await toSteps(page);
    }
    await body(page);
  });
}

function clock(t: TestContext): (ms: number) => Promise<void> {
  t.mock.timers.enable({ apis: ["setTimeout"] });
  return (ms) => act(async () => t.mock.timers.tick(ms));
}

test("the pane is open beside a conversation from the start, 352 wide, with its session's steps, and no other view has it or its button", async () => {
  await withPage({ width: 1600, core: core() }, async (page) => {
    assert.equal(look(page), "none");
    assert.equal(columns(page), "304px minmax(0, 1fr)");
    await page.click(page.row("one"));
    assert.equal(look(page), "beside");
    assert.equal(columns(page), "304px minmax(0, 1fr) 352px");
    await toSteps(page);
    assert.ok(paneOf(page).textContent.includes("Scrutiny"));
    await page.click(one(page.root, "rail-new"));
    assert.equal(page.view, "new-task");
    assert.equal(look(page), "none");
    assert.equal(columns(page), "304px minmax(0, 1fr)");
  });
});

test("the button stands last in the title bar, folds the pane away and opens it again, and keeps the focus", async () => {
  await withSession(1600, async (page) => {
    const press = button(page);
    const bar = elements(one(page.root, "topbar")).filter((e) => e.localName === "button");
    same(bar.at(-1), press, "a control stands right of the pane's");
    press.focus();
    await page.click(press);
    assert.equal(look(page), "folded");
    assert.equal(columns(page), "304px minmax(0, 1fr)");
    same(page.focused, press, "the button lost the focus");
    await page.click(press);
    assert.equal(look(page), "beside");
    same(page.focused, press, "the button lost the focus");
    const held = new FakeEvent("keydown", { key: "Enter", repeat: true });
    await page.send(press, held);
    assert.ok(held.defaultPrevented, "a key held down presses the button again and again");
  });
});

test("a narrower window narrows the pane to 320, folds it, and folds the list last, and room brings all of it back", async () => {
  const storage = memory();
  await withSession(
    1056,
    async (page) => {
      assert.equal(columns(page), "304px minmax(0, 1fr) 352px");
      await page.resize(1024);
      assert.equal(columns(page), "304px minmax(0, 1fr) 320px");
      await page.resize(1023);
      assert.deepEqual([look(page), page.left], ["folded", "list"]);
      await page.resize(700);
      assert.deepEqual([look(page), page.left], ["folded", "bar"]);
      await page.resize(1056);
      assert.deepEqual([look(page), page.left], ["beside", "list"]);
      assert.equal(columns(page), "304px minmax(0, 1fr) 352px");
      assert.equal(storage.writes, 0, "a width of the window's changed the choice");
    },
    { storage },
  );
});

test("opened without room the pane covers the conversation until it's left, and is beside it once there's room", async () => {
  const storage = memory();
  await withSession(
    900,
    async (page) => {
      assert.equal(look(page), "folded");
      await page.click(button(page));
      assert.equal(look(page), "over");
      assert.equal(size(page).textContent, BACK);
      await page.click(size(page));
      assert.equal(look(page), "folded");
      assert.equal(storage.writes, 0, "going back was kept as a choice");
      await page.click(button(page));
      await page.resize(1600);
      assert.equal(look(page), "beside");
      await page.resize(900);
      assert.equal(look(page), "folded", "the wish to see it there outlived the room it got");
    },
    { storage },
  );
});

test("the pane enlarged stays so at every width, and its button leads back beside the conversation", async () => {
  await withSession(1600, async (page) => {
    assert.equal(size(page).getAttribute("aria-label"), ENLARGE);
    size(page).focus();
    await page.click(size(page));
    assert.equal(look(page), "over");
    assert.equal(columns(page), "304px minmax(0, 1fr)");
    same(page.focused, size(page), "the button that leads back has the focus");
    await page.resize(480);
    assert.equal(look(page), "over");
    await page.resize(1600);
    assert.equal(look(page), "over");
    await page.click(size(page));
    assert.equal(look(page), "beside");
    same(page.focused, size(page), "the button that enlarges has the focus");
  });
});

test("the conversation under the pane can't be reached, keeps what's typed in it, and is the same one afterwards", async () => {
  await withSession(1600, async (page) => {
    const boxes = () => elements(main(page)).filter((e) => e.localName === "textarea" && shown(e));
    const box = boxes()[0] as FakeElement;
    Reflect.set(box, "value", "half a mess");
    await page.send(box, new FakeEvent("input"));
    assert.ok(!main(page).hasAttribute("inert"));
    await page.click(size(page));
    assert.ok(main(page).hasAttribute("inert"), "the keyboard reaches the conversation under the pane");
    await page.click(size(page));
    assert.ok(!main(page).hasAttribute("inert"));
    same(boxes()[0], box, "the message box is another one");
    assert.equal(Reflect.get(box, "value"), "half a mess");
  });
});

test("the person counts as present while the pane covers the conversation", async () => {
  const here: PresenceHost = { addEventListener() {}, removeEventListener() {}, hasFocus: () => true, hidden: () => false, now: () => 0, setTimeout: () => null, clearTimeout() {} };
  const said = core();
  await withSession(
    1600,
    async (page) => {
      assert.deepEqual(said.present, ["one present"]);
      await page.click(size(page));
      assert.equal(look(page), "over");
      assert.deepEqual(said.present, ["one present"]);
    },
    { core: said, presence: here },
  );
});

test("the focus never stays on something gone: it goes from a folded pane, and from the conversation a pane covers, to the button", async () => {
  await withSession(1600, async (page) => {
    const step = byClass(paneOf(page), "step-row")[0] as FakeElement;
    step.focus();
    await page.resize(900);
    assert.equal(look(page), "folded");
    same(page.focused, button(page), "the pane that folded took the focus with it");
    // The button that leads back goes with the pane, too.
    await page.click(button(page));
    size(page).focus();
    await page.click(size(page));
    assert.equal(look(page), "folded");
    same(page.focused, button(page), "going back lost the focus");
    main(page).focus();
    await page.click(button(page));
    assert.equal(look(page), "over");
    same(page.focused, button(page), "the focus is in the conversation under the pane");
    await page.click(button(page));
    // What has the focus elsewhere keeps it.
    page.fold.focus();
    await page.resize(1600);
    await page.resize(900);
    same(page.focused, page.fold, "a pane that went without the focus took it from the fold button");
  });
});

test("a list laid over the pane by key takes the focus to the fold button, where it stays once the list is away", async () => {
  await withSession(600, async (page) => {
    const press = () => page.send(page.root, new FakeEvent("keydown", { key: "b", ctrlKey: true }));
    await page.click(button(page));
    size(page).focus();
    await press();
    assert.deepEqual([page.left, look(page)], ["over", "over"]);
    same(page.focused, page.fold, "the focus is in the pane under the list");
    await press();
    assert.deepEqual([page.left, look(page)], ["bar", "over"]);
    same(page.focused, page.fold, "the focus went with the list");
  });
});

test("a view that takes the pane and its button away gives the focus to the main area", async () => {
  await withSession(1600, async (page) => {
    button(page).focus();
    await key(button(page), page, "Escape");
    assert.equal(page.view, "overview");
    same(page.focused, main(page), "the focus stayed on the button that's gone");
  });
});

test("Escape puts away a list, then goes back from the pane, then leaves the conversation", async () => {
  await withSession(600, async (page) => {
    await page.click(button(page));
    assert.equal(look(page), "over");
    await page.click(page.fold);
    assert.equal(page.left, "over");
    assert.ok(paneOf(page).hasAttribute("inert"), "the keyboard reaches the pane under the list");
    await key(page.fold, page, "Escape");
    assert.deepEqual([page.left, look(page)], ["bar", "over"]);
    assert.ok(!paneOf(page).hasAttribute("inert"));
    await key(size(page), page, "Escape");
    assert.deepEqual([look(page), page.view], ["folded", "conversation"]);
    same(page.focused, button(page), "the focus went with the pane");
    await key(button(page), page, "Escape");
    assert.equal(page.view, "overview");
  });
});

test("Escape gives the focus back to what opened the covering pane, wherever it went since", async () => {
  await withSession(480, async (page) => {
    await page.click(button(page));
    assert.equal(look(page), "over");
    page.fold.focus();
    await key(page.fold, page, "Escape");
    assert.equal(look(page), "folded");
    same(page.focused, button(page), "the focus isn't where the pane was opened from");
    // It's the way back of one Escape: a pane that goes by itself leaves the
    // focus where it is, and so does Escape from one that nothing opened.
    await page.click(button(page));
    page.fold.focus();
    await page.resize(1600);
    assert.equal(look(page), "beside");
    same(page.focused, page.fold, "a pane that got its room took the focus");
    await page.click(size(page));
    page.fold.focus();
    await key(page.fold, page, "Escape");
    assert.equal(look(page), "beside");
    same(page.focused, page.fold, "the way back from the enlarged pane took the focus");
  });
});

test("Escape closes the title bar's menu before it goes back from the enlarged pane", async () => {
  await withSession(1600, async (page) => {
    await page.click(size(page));
    assert.equal(look(page), "over");
    const name = one(page.root, "topbar-workspace");
    await page.click(name);
    const menus = () => byClass(page.root, "workspace-menu").length;
    assert.equal(menus(), 1);
    await key(name, page, "Escape");
    assert.deepEqual([menus(), look(page)], [0, "over"]);
    await key(name, page, "Escape");
    assert.deepEqual([look(page), page.view], ["beside", "conversation"]);
  });
});

test("Escape closes the title bar's menu alone, with the conversation expanded and under a list laid over it", async () => {
  const menus = (page: Page) => byClass(page.root, "workspace-menu").length;
  await withSession(1280, async (page) => {
    await page.click(wide(page));
    const name = one(page.root, "topbar-workspace");
    await page.click(name);
    assert.equal(menus(page), 1);
    await key(name, page, "Escape");
    assert.deepEqual([menus(page), page.left, look(page), says(page), page.view], [0, "bar", "folded", "Bring back the list and the pane", "conversation"]);
    same(page.focused, name, "the focus isn't back on the name");
    await key(name, page, "Escape");
    assert.equal(page.view, "overview");
  });
  await withSession(480, async (page) => {
    const name = one(page.root, "topbar-workspace");
    await page.click(name);
    // A press on the title bar puts the list away, so only the key lays it over
    // the page while the menu is open.
    await page.send(name, new FakeEvent("keydown", { key: "b", ctrlKey: true }));
    assert.deepEqual([menus(page), page.left], [1, "over"]);
    await key(name, page, "Escape");
    assert.deepEqual([menus(page), page.left, page.view], [0, "over", "conversation"]);
    await key(name, page, "Escape");
    assert.deepEqual([page.left, page.view], ["bar", "conversation"], "the next one is the list's");
  });
});

test("Escape closes the title bar's menu before it answers the question whether to remove the session, and while the session is being removed", async () => {
  const made = new Core();
  const usual = made.fetch;
  const answers: ((response: Response) => void)[] = [];
  Reflect.set(made, "fetch", (input: string, init?: RequestInit) => (input.endsWith("/remove") ? new Promise<Response>((done) => void answers.push(done)) : usual(input, init)));
  await withSession(1600, async (page) => {
    const name = one(page.root, "topbar-workspace");
    // The menus open, the question's answers and its card.
    const there = () => ["workspace-menu", "remove-danger", "remove-card"].map((c) => byClass(page.root, c).length);
    const up = () => page.send(name, new FakeEvent("keyup", { key: "Escape" }));
    const closes = async (asking: number) => {
      await page.click(name);
      assert.deepEqual(there(), [1, asking, 1]);
      await key(name, page, "Escape");
      assert.deepEqual(there(), [0, asking, 1]);
      await page.send(name, new FakeEvent("keydown", { key: "Escape", repeat: true }));
      assert.deepEqual(there(), [0, asking, 1], "held down it does nothing more");
      await up();
    };
    try {
      await chooseIn(page.root, ASK_REMOVE, (el) => page.click(el));
      await closes(1);
      await key(name, page, "Escape");
      await up();
      assert.deepEqual(there(), [0, 0, 0], "the next one is the question's");
      assert.equal(answers.length, 0, "no removal was sent");
      await chooseIn(page.root, ASK_REMOVE, (el) => page.click(el));
      await page.click(one(page.root, "remove-danger"));
      await closes(0);
      await key(name, page, "Escape");
      assert.deepEqual([...there(), page.view], [0, 0, 1, "conversation"], "the removal goes on");
      assert.equal(answers.length, 1);
    } finally {
      // Unanswered, it would keep the test's process there until its time limit,
      // also when the test fails.
      await act(async () => answers.forEach((answer) => answer(new Response("{}", { status: 500 }))));
    }
  }, { core: made });
});

test("a pane in the conversation's place closes the header's menu, and Escape goes back from it before it answers the question whether to remove the session", async () => {
  await withSession(1600, async (page) => {
    const opener = dots(main(page));
    assert.ok(opener);
    await page.click(opener);
    assert.ok(menuItem(main(page), ASK_REMOVE) !== undefined);
    // A click alone, as a screen reader's, which doesn't close a menu itself.
    await page.click(size(page));
    assert.equal(look(page), "over");
    assert.ok(menuItem(main(page), ASK_REMOVE) === undefined, "the menu stayed open under the pane");
    await key(size(page), page, "Escape");
    assert.deepEqual([look(page), page.view], ["beside", "conversation"]);

    await chooseIn(main(page), ASK_REMOVE, (el) => page.click(el));
    const asks = () => byClass(main(page), "remove-danger").length;
    assert.equal(asks(), 1);
    await page.click(size(page));
    await key(size(page), page, "Escape");
    assert.deepEqual([look(page), asks()], ["beside", 1], "one press gave the place back and called the removal off");
    await key(button(page), page, "Escape");
    assert.deepEqual([asks(), page.view], [0, "conversation"]);
  });
});

test("with the question under a pane Escape in the search empties that, and the question takes the Escape after the pane's", async () => {
  await withSession(1600, async (page) => {
    await chooseIn(main(page), ASK_REMOVE, (el) => page.click(el));
    const asks = () => byClass(main(page), "remove-danger").length;
    await page.click(size(page));
    assert.deepEqual([look(page), asks()], ["over", 1]);
    const field = elements(page.side).find((e) => e.localName === "input" && (e.getAttribute("aria-label") === FIND || e.getAttribute("placeholder") === FIND)) as FakeElement;
    Reflect.set(field, "value", "on");
    await page.send(field, new FakeEvent("input"));
    await key(field, page, "Escape");
    assert.equal(Reflect.get(field, "value"), "", "the search kept its word");
    assert.deepEqual([look(page), asks()], ["over", 1], "a question nobody sees was called off");
    await key(field, page, "Escape");
    assert.deepEqual([look(page), asks()], ["beside", 1]);
    await key(field, page, "Escape");
    assert.deepEqual([asks(), page.view], [0, "conversation"]);
  });
});

test("Escape held down goes back from the pane and does nothing more", async () => {
  await withSession(1600, async (page) => {
    await page.click(size(page));
    await key(size(page), page, "Escape");
    await page.send(button(page), new FakeEvent("keydown", { key: "Escape", repeat: true }));
    assert.deepEqual([look(page), page.view], ["beside", "conversation"]);
  });
  // The key that put away a list over the pane leaves the pane there.
  await withSession(600, async (page) => {
    await page.click(button(page));
    await page.click(page.fold);
    assert.deepEqual([page.left, look(page)], ["over", "over"]);
    await key(page.fold, page, "Escape");
    await page.send(page.fold, new FakeEvent("keydown", { key: "Escape", repeat: true }));
    assert.deepEqual([page.left, look(page)], ["bar", "over"]);
  });
});

test("Escape in a search field with a word in it empties that before it goes back from the pane", async () => {
  await withSession(1600, async (page) => {
    await page.click(size(page));
    const field = elements(page.side).find((e) => e.localName === "input" && (e.getAttribute("aria-label") === FIND || e.getAttribute("placeholder") === FIND)) as FakeElement;
    assert.ok(field, "the list has a search field");
    Reflect.set(field, "value", "on");
    await page.send(field, new FakeEvent("input"));
    await key(field, page, "Escape");
    assert.equal(look(page), "over");
    Reflect.set(field, "value", "");
    await key(field, page, "Escape");
    assert.deepEqual([look(page), page.view], ["beside", "conversation"]);
  });
});

test("a session picked brings the conversation back from under the pane, and a pane beside it stays with that session's steps alone", async () => {
  await withSession(1600, async (page) => {
    await page.click(size(page));
    await page.click(page.row("two"));
    assert.equal(look(page), "beside");
    assert.ok(paneOf(page).textContent.includes("Analysis"));
    assert.ok(!paneOf(page).textContent.includes("Scrutiny"), "a step of the session before");
    await page.click(size(page));
    await page.click(one(page.side, "rail-waiting"));
    assert.equal(look(page), "none");
    await page.click(page.row("one"));
    assert.equal(look(page), "beside", "the pane came back enlarged");
    // A folded pane stays folded for the next session.
    await page.click(button(page));
    await page.click(page.row("two"));
    assert.equal(look(page), "folded");
  });
});

test("Chat in the bar brings the conversation back from under the pane", async () => {
  await withSession(600, async (page) => {
    await page.click(button(page));
    assert.equal(look(page), "over");
    await page.click(page.icon("Chat"));
    assert.deepEqual([look(page), page.view], ["folded", "conversation"]);
  });
});

test("a pressed notification brings that session's conversation from under the pane", async () => {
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
  await withSession(
    1600,
    async (page) => {
      await page.click(size(page));
      assert.equal(look(page), "over");
      await act(async () => select("two"));
      assert.equal(look(page), "beside");
      assert.ok(paneOf(page).textContent.includes("Analysis"), "it's the other session's pane");
    },
    { bridge },
  );
});

test("the pane's edge follows the arrow keys from 320 to where the conversation has 400", async () => {
  await withSession(1200, async (page) => {
    const edge = () => named(page, PANE_EDGE);
    const width = () => /(\d+)px$/.exec(columns(page) ?? "")?.[1];
    assert.deepEqual([edge().getAttribute("role"), edge().getAttribute("aria-valuemin"), edge().getAttribute("aria-valuemax"), edge().getAttribute("aria-valuenow")], ["separator", "320", "496", "352"]);
    await key(edge(), page, "ArrowLeft");
    assert.equal(width(), "360", "the pane grows to the left");
    await key(edge(), page, "ArrowRight");
    assert.equal(width(), "352");
    await key(edge(), page, "End");
    assert.equal(width(), "496");
    await key(edge(), page, "ArrowLeft");
    assert.equal(width(), "496");
    await key(edge(), page, "Home");
    assert.equal(width(), "320");
    await key(edge(), page, "ArrowRight");
    assert.equal(width(), "320");
    await page.click(size(page));
    assert.ok(named(page, PANE_EDGE) === undefined, "the enlarged pane has an edge to drag");
  });
});

test("a drag of the pane's edge moves it as it goes and is written once at its end", async () => {
  const storage = memory();
  await withSession(
    1200,
    async (page) => {
      const edge = named(page, PANE_EDGE);
      Reflect.set(edge, "setPointerCapture", () => {});
      const send = async (type: string, clientX: number) => {
        await page.send(edge, new FakeEvent(type, { clientX }));
        return columns(page);
      };
      await send("pointerdown", 848);
      assert.equal(await send("pointermove", 800), "304px minmax(0, 1fr) 400px");
      assert.equal(await send("pointermove", 100), "304px minmax(0, 1fr) 496px");
      assert.equal(await send("pointermove", 1190), "304px minmax(0, 1fr) 320px");
      assert.equal(storage.writes, 0);
      assert.equal(await send("pointerup", 780), "304px minmax(0, 1fr) 420px");
      assert.equal(storage.writes, 1);
      await send("pointerdown", 780);
      await send("pointermove", 700);
      assert.equal(await send("pointercancel", 0), "304px minmax(0, 1fr) 420px");
      assert.equal(storage.writes, 1);
    },
    { storage },
  );
  assert.deepEqual(readPane(storage, WS), { paneOpen: true, paneWidth: 420 });
});

// listEdge is the list's edge, for a drag: each step gives the columns after it.
function listEdge(page: Page): (type: string, clientX: number) => Promise<unknown> {
  const edge = named(page, EDGE);
  Reflect.set(edge, "setPointerCapture", () => {});
  return async (type, clientX) => {
    await page.send(edge, new FakeEvent(type, { clientX }));
    return columns(page);
  };
}

test("the list dragged wider stops where the conversation has 400, and the pane keeps its width", async () => {
  const storage = memory();
  await withSession(
    1100,
    async (page) => {
      const drag = listEdge(page);
      assert.equal(await drag("pointerdown", 304), "304px minmax(0, 1fr) 352px");
      assert.equal(await drag("pointermove", 330), "330px minmax(0, 1fr) 352px");
      assert.equal(await drag("pointermove", 600), "348px minmax(0, 1fr) 352px");
      assert.equal(await drag("pointerup", 600), "348px minmax(0, 1fr) 352px");
      assert.equal(named(page, EDGE).getAttribute("aria-valuemax"), "348");
      await page.click(button(page));
      assert.equal(named(page, EDGE).getAttribute("aria-valuemax"), "400", "a folded pane holds the list back");
    },
    { storage },
  );
  assert.equal(readPane(storage, WS).paneWidth, 352);
});

// Each window leaves the pane less than the person chose for it.
for (const [width, chosen, shown] of [
  [1040, 352, 336],
  [1280, 700, 576],
] as const) {
  test(`${width} wide, a pane chosen ${chosen} wide stays at ${shown} while the list goes to 280, and a second drag brings the list back`, async () => {
    const storage = memory();
    writePane(storage, WS, { ...USUAL_PANE, paneWidth: chosen });
    await withSession(
      width,
      async (page) => {
        const drag = listEdge(page);
        assert.equal(await drag("pointerdown", 304), `304px minmax(0, 1fr) ${shown}px`);
        assert.equal(await drag("pointermove", 290), `290px minmax(0, 1fr) ${shown}px`);
        assert.equal(await drag("pointermove", 280), `280px minmax(0, 1fr) ${shown}px`);
        assert.equal(await drag("pointerup", 280), `280px minmax(0, 1fr) ${shown}px`);
        assert.equal(await drag("pointerdown", 280), `280px minmax(0, 1fr) ${shown}px`);
        assert.equal(await drag("pointermove", 304), `304px minmax(0, 1fr) ${shown}px`);
        assert.equal(await drag("pointerup", 304), `304px minmax(0, 1fr) ${shown}px`);
      },
      { storage },
    );
    assert.deepEqual([readFrame(storage, WS).width, readPane(storage, WS).paneWidth], [304, shown]);
  });
}

test("a press on the list's edge that doesn't move it, and a drag that's called off, leave the pane the width that was chosen", async () => {
  const storage = memory();
  await withSession(
    1040,
    async (page) => {
      const drag = listEdge(page);
      await drag("pointerdown", 304);
      await drag("pointerup", 304);
      await drag("pointerdown", 304);
      await drag("pointermove", 280);
      await drag("pointermove", 304);
      await drag("pointerup", 304);
      await drag("pointerdown", 304);
      assert.equal(await drag("pointermove", 280), "280px minmax(0, 1fr) 336px");
      assert.equal(await drag("pointercancel", 280), "304px minmax(0, 1fr) 336px");
      // The list is as wide as it can be, so these two keys move nothing either.
      await key(named(page, EDGE), page, "ArrowRight");
      await key(named(page, EDGE), page, "End");
      await page.resize(1600);
      assert.equal(columns(page), "304px minmax(0, 1fr) 352px");
    },
    { storage },
  );
  assert.equal(storage.getItem(FRAME_KEY), null, "nothing was chosen, so nothing is stored");
});

test("the keys on the list's edge leave the pane its width too, so each way can be gone back", async () => {
  const storage = memory();
  await withSession(
    1040,
    async (page) => {
      for (const [name, list] of [
        ["ArrowLeft", 296],
        ["ArrowRight", 304],
        ["Home", 240],
        ["End", 304],
      ] as const) {
        await key(named(page, EDGE), page, name);
        assert.equal(columns(page), `${list}px minmax(0, 1fr) 336px`, name);
      }
    },
    { storage },
  );
  assert.equal(readPane(storage, WS).paneWidth, 336);
});

test("one drag of the list's edge that brings the pane back can go to where it began", async () => {
  // A list as wide as it gets leaves the pane no room.
  const storage = memory();
  writeFrame(storage, WS, { ...USUAL, width: 400 });
  await withSession(
    1056,
    async (page) => {
      assert.equal(look(page), "folded");
      const edge = named(page, EDGE);
      Reflect.set(edge, "setPointerCapture", () => {});
      await page.send(edge, new FakeEvent("pointerdown", { clientX: 400 }));
      await page.send(edge, new FakeEvent("pointermove", { clientX: 330 }));
      assert.deepEqual([look(page), columns(page)], ["beside", "330px minmax(0, 1fr) 326px"]);
      await page.send(edge, new FakeEvent("pointermove", { clientX: 304 }));
      assert.deepEqual([look(page), columns(page)], ["beside", "304px minmax(0, 1fr) 352px"]);
      await page.send(edge, new FakeEvent("pointermove", { clientX: 400 }));
      assert.equal(look(page), "folded");
      assert.equal(edge.getAttribute("aria-valuenow"), "400");
    },
    { storage },
  );
});

test("on the page a step has its time in the computer's zone, with the day when that isn't today", async (t) => {
  const iso = (month: number, day: number, hour: number, minute: number) => new Date(2026, month, day, hour, minute).toISOString();
  t.mock.timers.enable({ apis: ["Date"] });
  for (const [hour, said] of [[9, "9:05"], [21, "21:05"]] as const) {
    t.mock.timers.setTime(new Date(2026, 11, 30, hour, 6).getTime());
    const made = core();
    const history = [
      { state: "entry", entered_at: iso(0, 5, 9, 12) },
      { state: "scrutiny", entered_at: iso(11, 29, 23, 59) },
      { state: "review", entered_at: iso(11, 30, hour, 5) },
    ];
    made.steps.set("one", [{ ...run("first-run", "review"), history }]);
    await withSession(
      1280,
      async (page) => {
        const times = byClass(paneOf(page), "step-time").map((e) => e.textContent);
        assert.deepEqual(times, ["5 Jan 9:12", "29 Dec 23:59", said]);
      },
      { core: made },
    );
  }
});

test("the button in the conversation's header expands it: the pane and the list fold, and a second press brings both back", async () => {
  const storage = memory();
  await withSession(
    1280,
    async (page) => {
      const press = wide(page);
      assert.deepEqual([page.left, look(page), says(page)], ["list", "beside", "Expand the conversation"]);
      press.focus();
      await page.click(press);
      assert.deepEqual([page.left, look(page), says(page)], ["bar", "folded", "Bring back the list and the pane"]);
      assert.equal(columns(page), "80px minmax(0, 1fr)");
      same(wide(page), press, "another button took its place");
      same(page.focused, press, "the button lost the focus");
      assert.equal(press.getAttribute("title"), says(page), "the tip says something else");
      assert.deepEqual([readFrame(storage, WS).folded, readPane(storage, WS).paneOpen], [true, false], "the next start has another arrangement");
      await page.click(press);
      assert.deepEqual([page.left, look(page), says(page)], ["list", "beside", "Expand the conversation"]);
      assert.equal(columns(page), "304px minmax(0, 1fr) 352px");
      const held = new FakeEvent("keydown", { key: "Enter", repeat: true });
      await page.send(press, held);
      assert.ok(held.defaultPrevented, "a key held down presses the button again and again");
    },
    { storage },
  );
});

test("a pane opened while the conversation is expanded ends that, and the way back from the next press is the pane alone", async () => {
  await withSession(1280, async (page) => {
    await page.click(wide(page));
    await page.click(button(page));
    assert.deepEqual([page.left, look(page), says(page)], ["bar", "beside", "Expand the conversation"]);
    await page.click(wide(page));
    assert.deepEqual([page.left, look(page), says(page)], ["bar", "folded", "Bring back the pane"]);
    await page.click(wide(page));
    assert.deepEqual([page.left, look(page)], ["bar", "beside"]);
  });
});

test("a list the person folded before expanding stays folded: only the pane comes back, and the tip says so", async () => {
  await withSession(1280, async (page) => {
    await page.click(page.fold);
    assert.deepEqual([page.left, look(page), says(page)], ["bar", "beside", "Expand the conversation"]);
    await page.click(wide(page));
    assert.deepEqual([page.left, look(page)], ["bar", "folded"]);
    assert.equal(wide(page).getAttribute("title"), "Bring back the pane");
    await page.click(wide(page));
    assert.deepEqual([page.left, look(page)], ["bar", "beside"]);
    assert.equal(wide(page).getAttribute("title"), "Expand the conversation");
  });
});

test("with the list and the pane folded by hand the header's button leads back, and after a new start to the list", async () => {
  const storage = memory();
  await withSession(
    1280,
    async (page) => {
      await page.click(button(page));
      assert.equal(says(page), "Expand the conversation");
      await page.click(page.fold);
      assert.equal(says(page), "Bring back the list");
    },
    { storage },
  );
  await withPage({ width: 1280, core: core(), storage }, async (page) => {
    await page.send(page.root, new FakeEvent("keydown", { key: "b", ctrlKey: true }));
    await page.click(page.row("one"));
    await page.click(page.fold);
    assert.equal(says(page), "Bring back the list");
  });
});

test("where the list has no room the header has no such button, and its focus goes to the conversation", async () => {
  await withSession(712, async (page) => {
    await page.click(wide(page));
    assert.equal(says(page), "Bring back the list");
    wide(page).focus();
    await page.resize(711);
    assert.ok(wide(page) === undefined, "the button is there");
    same(page.focused, main(page), "the focus of the button that's gone went elsewhere");
    await page.resize(1280);
    assert.deepEqual([page.left, look(page), says(page)], ["bar", "folded", "Bring back the list and the pane"], "it's no longer expanded");
  });
  for (const width of [712, 1280]) {
    await withSession(width, async (page) => {
      assert.equal(page.left, "list");
      wide(page).focus();
      await page.resize(711);
      assert.ok(wide(page) === undefined, "the button is there");
      same(page.focused, main(page), `from ${width} with the list showing, the focus went elsewhere`);
    });
  }
});

test("a control in the conversation that has the focus keeps it as the expand button goes", async () => {
  for (const expanded of [false, true]) {
    await withSession(1280, async (page) => {
      if (expanded) {
        await page.click(wide(page));
      }
      const menu = dots(page.root) as FakeElement;
      menu.focus();
      await page.resize(711);
      assert.ok(wide(page) === undefined, "the button is there");
      same(page.focused, menu, "the focus left the three dots");
    });
  }
});

test("the pane and its width come back at the next start, and neither the list's choice nor the pane's writes over the other", async () => {
  const storage = memory();
  await withSession(
    1600,
    async (page) => {
      await key(named(page, PANE_EDGE), page, "ArrowLeft");
      await key(named(page, EDGE), page, "End");
      await page.click(button(page));
      await page.click(page.fold);
    },
    { storage },
  );
  assert.deepEqual([readFrame(storage, WS), readPane(storage, WS)], [{ folded: true, width: 400 }, { paneOpen: false, paneWidth: 360 }]);
  await withPage({ width: 1600, core: core(), storage }, async (page) => {
    assert.equal(page.left, "bar");
    await page.click(page.fold);
    await page.click(page.row("one"));
    assert.equal(look(page), "folded");
    await page.click(button(page));
    assert.equal(columns(page), "400px minmax(0, 1fr) 360px");
  });
});

// current is the tab the pane shows.
const current = (page: Page) => byClass(page.root, "pane-tab").find((e) => e.hasClass("current"))?.textContent;
const press = (page: Page, tab: string) => page.click(byClass(page.root, "pane-tab").find((e) => e.textContent === tab) as FakeElement);

test("the tab last picked comes back at the next start, for each workspace, and the first one shows until then", async () => {
  const storage = memory();
  const both = core();
  both.workspaces.push({ name: "other", root: OTHER, skills: true });
  both.tasks.push(task("three", "your_turn", { workspace_root: OTHER }));
  await withPage({ width: 1600, core: both, storage }, async (page) => {
    await page.click(page.row("one"));
    assert.equal(current(page), "Agents");
    await press(page, "Steps");
    await key(named(page, PANE_EDGE), page, "ArrowLeft");
    await page.click(one(page.root, "topbar-workspace"));
    await page.click(byClass(one(page.root, "workspace-menu"), "more-item").find((e) => e.getAttribute("title") === OTHER) as FakeElement);
    await page.click(page.row("three"));
    assert.equal(current(page), "Agents", "the tab picked in the other workspace");
  });
  assert.deepEqual(readPane(storage, WS), { paneOpen: true, paneWidth: 360, paneTab: "steps" });
  await withPage({ width: 1600, core: core(), storage }, async (page) => {
    await page.click(page.row("one"));
    assert.equal(current(page), "Steps");
    await press(page, "Agents");
  });
  assert.equal(readPane(storage, WS).paneTab, "agents");
});

test("a remembered tab that isn't there falls back to Steps, and stays remembered", async () => {
  const storage = memory();
  writePane(storage, WS, { ...USUAL_PANE, paneTab: "later" });
  await withPage({ width: 1600, core: core(), storage }, async (page) => {
    await page.click(page.row("one"));
    assert.equal(current(page), "Steps");
    await key(named(page, PANE_EDGE), page, "ArrowLeft");
  });
  assert.deepEqual(readPane(storage, WS), { paneOpen: true, paneWidth: 360, paneTab: "later" });
  storage.setItem(FRAME_KEY, JSON.stringify({ v: 1, roots: { [WS]: { paneTab: 3 } } }));
  assert.deepEqual(readPane(storage, WS), USUAL_PANE);
});

test("what's stored for the pane stays when the list's choice is written, the reverse too, and fields nobody knows stay with both", () => {
  const storage = memory();
  storage.setItem(FRAME_KEY, JSON.stringify({ v: 1, roots: { [WS]: { later: 7 } } }));
  assert.deepEqual([readFrame(storage, WS), readPane(storage, WS)], [USUAL, USUAL_PANE]);
  writePane(storage, WS, { paneOpen: false, paneWidth: 500 });
  writeFrame(storage, WS, { folded: true, width: 320 });
  assert.deepEqual(readPane(storage, WS), { paneOpen: false, paneWidth: 500 });
  writePane(storage, WS, { paneOpen: true, paneWidth: 340 });
  assert.deepEqual(readFrame(storage, WS), { folded: true, width: 320 });
  const held = JSON.parse(storage.kept.get(FRAME_KEY) ?? "") as { roots: Record<string, unknown> };
  assert.deepEqual(held.roots[WS], { later: 7, folded: true, width: 320, paneOpen: true, paneWidth: 340 });
  assert.deepEqual(readPane(storage, OTHER), USUAL_PANE);
  storage.setItem(FRAME_KEY, JSON.stringify({ v: 1, roots: { [WS]: { paneOpen: "yes", paneWidth: "wide" } } }));
  assert.deepEqual(readPane(storage, WS), USUAL_PANE);
});

test("a window that changes its workspace takes that one's pane, and leaves nothing of the enlarged one behind", async () => {
  const storage = memory();
  writePane(storage, OTHER, { paneOpen: true, paneWidth: 480, paneTab: "steps" });
  const both = core();
  both.workspaces.push({ name: "other", root: OTHER, skills: true });
  both.tasks.push(task("three", "your_turn", { workspace_root: OTHER }));
  await withSession(
    1600,
    async (page) => {
      await toSteps(page);
      await page.click(size(page));
      assert.equal(look(page), "over");
      const change = async (root: string) => {
        await page.click(one(page.root, "topbar-workspace"));
        await page.click(byClass(one(page.root, "workspace-menu"), "more-item").find((e) => e.getAttribute("title") === root) as FakeElement);
        assert.equal(look(page), "none");
      };
      await change(OTHER);
      await page.click(page.row("three"));
      assert.equal(look(page), "beside", "the pane came enlarged into the next workspace");
      assert.equal(columns(page), "304px minmax(0, 1fr) 480px");
      assert.equal(current(page), "Steps");
      assert.ok(!paneOf(page).textContent.includes("Scrutiny"), "steps of the workspace before");
      await page.click(button(page));
      await page.click(page.fold);
      assert.equal(says(page), "Bring back the list");
      await change(WS);
      await page.click(page.row("one"));
      assert.equal(look(page), "beside", "folded in the other workspace");
      assert.equal(columns(page), "304px minmax(0, 1fr) 352px");
      await change(OTHER);
      await page.click(page.row("three"));
      assert.equal(says(page), "Bring back the list", "the way back is the other workspace's");
    },
    { storage, core: both },
  );
  assert.deepEqual(readPane(storage, OTHER), { paneOpen: false, paneWidth: 480, paneTab: "steps" });
});

test("where the pane was, the conversation takes no press for 700 ms, and all of it none when the pane went by itself", async (t) => {
  const tick = clock(t);
  const layer = (page: Page) => {
    const [veil] = byClass(page.root, "veil");
    return veil === undefined ? "none" : veil.hasClass("spot") ? "spot" : "all";
  };
  await withSession(900, async (page) => {
    await tick(SETTLE_MS);
    await page.click(button(page));
    assert.equal(layer(page), "none");
    await page.send(size(page), new FakeEvent("click", { clientX: 800, clientY: 60 }));
    assert.equal(look(page), "folded");
    assert.equal(layer(page), "spot");
    await tick(SETTLE_MS - 1);
    assert.equal(layer(page), "spot");
    await tick(1);
    assert.equal(layer(page), "none");
    // A key and the title bar's button leave nothing under the pointer.
    await page.click(button(page));
    await key(size(page), page, "Escape");
    assert.equal(layer(page), "none");
    await page.click(button(page));
    await page.click(button(page));
    assert.equal(look(page), "folded");
    assert.equal(layer(page), "none");
    await page.click(button(page));
    await tick(SETTLE_MS);
    await page.resize(1600);
    assert.equal(look(page), "beside");
    assert.equal(layer(page), "all");
  });
});

test("the stylesheet: the covered conversation is hidden but still laid out, and the pane starts under the title bar", () => {
  const rules = readStylesheet(readFileSync("src/styles.css", "utf8"), "src/styles.css");
  const value = (selector: string, property: string) =>
    rules
      .flatMap((rule) => (rule.type === "rule" && rule.media === null && rule.selectors.includes(selector) ? rule.declarations : []))
      .filter((d) => d.property === property)
      .at(-1)?.value;
  // display: none would lose the place it was scrolled to.
  assert.deepEqual([value(".main.covered", "visibility"), value(".main.covered", "display")], ["hidden", undefined]);
  assert.deepEqual([value(".pane.beside", "grid-row"), value(".pane.beside", "grid-column")], ["2 / -1", "3"]);
  assert.equal(value(".main.paned", "margin-right"), "0");
  assert.deepEqual([value(".pane-button", "width"), value(".pane-button", "height")], ["32px", "32px"]);
  assert.equal(value('.pane-button[aria-pressed="true"]', "color"), "var(--rail-working)");
});

test("the stylesheet: the list's edge and the pane's share one line in the accent, there under the pointer and through a drag", () => {
  const rules = readStylesheet(readFileSync("src/styles.css", "utf8"), "src/styles.css");
  const drawn = rules.flatMap((rule) => (rule.type === "rule" && rule.selectors.some((s) => /-edge.*::after$/.test(s)) ? [{ selectors: rule.selectors, look: rule.declarations.map((d) => `${d.property}: ${d.value}`) }] : []));
  assert.deepEqual(drawn, [
    { selectors: [".list-edge::after", ".pane-edge::after"], look: ['content: ""', "position: absolute", "top: var(--s-3)", "bottom: var(--s-3)", "left: 4px", "width: 2px", "border-radius: var(--r-1)"] },
    { selectors: [".list-edge:hover::after", ".list-edge:active::after", ".pane-edge:hover::after", ".pane-edge:active::after"], look: ["background: var(--accent)"] },
    // The list's strip begins further right, clear of its scrollbar, so its line is nearer the strip's side.
    { selectors: [".list-edge::after"], look: ["left: 1px"] },
  ]);
});
