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

test("a second press on the fold button undoes the first, however soon it comes, by pointer and by key", async (t) => {
  t.mock.method(performance, "now", () => 5000);
  await withPage({ width: 1600 }, async (page) => {
    const byKey = () => page.send(page.fold, new FakeEvent("click", { timeStamp: 5000, detail: 0 }));
    await page.click(page.fold);
    assert.equal(page.left, "bar");
    await page.click(page.fold, 5200);
    assert.equal(page.left, "list", "the second press didn't count");
    await byKey();
    assert.equal(page.left, "bar");
    await byKey();
    assert.equal(page.left, "list");
    // Where there's no room the button lays the list over the page.
    await page.resize(600);
    await page.click(page.fold, 5000 + SETTLE_MS);
    assert.equal(page.left, "over");
    await page.click(page.fold, 5200);
    assert.equal(page.left, "bar", "the second press didn't put the list away");
  });
});

test("the fold button takes no press right after the list folded or came back by itself", async (t) => {
  t.mock.method(performance, "now", () => 5000);
  await withPage({ width: 1600 }, async (page) => {
    // A press of the person's own before it changes nothing about that.
    await page.click(page.fold);
    await page.click(page.fold, 5200);
    await page.resize(600);
    assert.equal(page.left, "bar");
    await page.click(page.fold, 5000 + SETTLE_MS - 1);
    assert.equal(page.left, "bar", "a press meant for the list opened it");
    await page.resize(1600);
    await page.click(page.fold, 5000 + SETTLE_MS - 1);
    assert.equal(page.left, "list");
    await page.click(page.fold, 5000 + SETTLE_MS);
    assert.equal(page.left, "bar");
  });
});

test("a key held down on the fold button presses it once", async () => {
  await withPage({ width: 1600 }, async (page) => {
    for (const key of ["Enter", " "]) {
      const first = new FakeEvent("keydown", { key });
      await page.send(page.fold, first);
      assert.ok(!first.defaultPrevented, "the first press does nothing");
      const repeated = new FakeEvent("keydown", { key, repeat: true });
      await page.send(page.fold, repeated);
      assert.ok(repeated.defaultPrevented, "the browser presses the button again for each repeat");
    }
  });
});

test("a press on the bar just after the list folded does nothing", async (t) => {
  t.mock.method(performance, "now", () => 5000);
  await withPage({ width: 1600 }, async (page) => {
    await page.click(page.fold);
    await page.click(page.icon("New"), 5000 + SETTLE_MS - 1);
    assert.equal(page.view, "overview");
    await page.click(page.icon("New"), 5000 + SETTLE_MS);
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
      await page.click(page.icon("Waiting"));
      assert.equal(page.view, "waiting-screen");
      assert.equal(page.icon("Waiting").getAttribute("aria-current"), "page");
      await page.click(page.icon("Overview"));
      assert.equal(page.view, "overview");
      assert.equal(page.icon("Overview").getAttribute("aria-current"), "page");
      assert.equal(page.icon("New").getAttribute("aria-current"), null);
      assert.equal(page.icon("Waiting").getAttribute("aria-current"), null);
      assert.equal(page.left, "bar");
    });
  }
});

test("the bar says how many sessions wait on the person, in the open list's number, colour and words", async () => {
  const core = new Core();
  const said = (at: FakeElement) => {
    const number = byClass(at, "rail-count")[0];
    return [number?.textContent ?? "", number?.hasClass("someone") ?? false, at.getAttribute("aria-label")];
  };
  await withPage({ width: 1600, core }, async (page) => {
    const both = async () => {
      const list = said(one(page.side, "rail-waiting"));
      await page.click(page.fold);
      assert.equal(byClass(page.root, "rail-waiting").length, 0, "the list's own button goes with the list");
      assert.deepEqual(said(page.icon("Waiting")), list);
      await page.click(page.fold);
      return list;
    };
    assert.deepEqual(await both(), ["", false, "Waiting on you: No sessions."]);
    core.tasks = [task("one", "waiting"), task("two", "waiting"), task("three", "working")];
    await page.click(one(page.root, "refresh"));
    assert.deepEqual(await both(), ["2", true, "Waiting on you: 2 sessions."]);
    core.problems = [{ subject: "niwa", error: "couldn't run niwa" }];
    await page.click(one(page.root, "refresh"));
    assert.deepEqual(await both(), ["2+", true, "Waiting on you: At least 2 sessions. Some sessions may be missing."]);
    core.tasks = [task("three", "working")];
    await page.click(one(page.root, "refresh"));
    assert.deepEqual(await both(), ["0+", false, "Waiting on you: None found so far. Some sessions may be missing."]);
    core.gone = true;
    await page.click(one(page.root, "refresh"));
    assert.deepEqual(await both(), ["", false, "Waiting on you. Can't be read: connection lost."]);
  });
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

test("Overview and Chat are off while the window has no workspace, and nothing counts who waits", async () => {
  await withPage({ width: 480, root: null }, async (page) => {
    assert.ok(page.icon("Overview").hasAttribute("disabled"));
    assert.ok(page.icon("Chat").hasAttribute("disabled"));
    assert.deepEqual(byClass(page.root, "icon-word").map((e) => e.textContent), ["New", "Chat", "Overview"]);
  });
});

test("each icon's name for a screen reader holds the word under it", async () => {
  await withPage({ width: 480 }, async (page) => {
    for (const word of ["New", "Chat", "Overview"]) {
      assert.ok((page.icon(word).getAttribute("aria-label") ?? "").includes(word), word);
    }
  });
});

// The items are laid out as a browser would: narrower beside the list, where
// their text takes more lines.
// Laid lays out the open conversation's items, one under the other in a view 300
// high. height says how high each is beside a column of the given width, and
// head what stands above them.
class Laid {
  readonly main: FakeElement;
  readonly items: FakeElement[];

  constructor(
    private readonly page: Page,
    height: (i: number, column: number) => number,
    head: (column: number) => number = () => 0,
  ) {
    this.main = one(page.root, "main");
    this.items = elements(this.main).filter((e) => e.localName === "li" && e.getAttribute("data-item") !== null);
    this.place = (i) => this.items.slice(0, i).reduce((sum, _, k) => sum + height(k, this.column), head(this.column) - this.main.scrollTop);
    Reflect.set(this.main, "getBoundingClientRect", () => ({ top: 0, bottom: 300, height: 300 }));
    this.items.forEach((e, i) => Reflect.set(e, "getBoundingClientRect", () => ({ top: this.place(i), bottom: this.place(i + 1) })));
    // The message box stands over the items, scrolled out of view.
    Reflect.set(one(this.main, "message-box"), "getBoundingClientRect", () => ({ top: -50 - this.main.scrollTop, bottom: -this.main.scrollTop }));
  }

  // place is where an item's top is, from the view's upper edge.
  readonly place: (i: number) => number;

  get column(): number {
    return Number.parseInt(one(this.page.root, "layout").style["gridTemplateColumns"] ?? "", 10);
  }

  async scroll(to: number): Promise<void> {
    this.main.scrollTop = to;
    await this.page.send(this.main, new FakeEvent("scroll"));
  }

  // told is the browser saying that the page scrolled, and then the next read
  // of the conversation.
  async told(): Promise<void> {
    await this.scroll(this.main.scrollTop);
    await this.page.click(one(this.page.root, "refresh"));
  }
}

const messages = (n: number) => Array.from({ length: n }, (_, i) => ({ id: `i${i}`, kind: "closing", text: `message ${i}`, time: "2026-12-01T10:00:00Z" }));
const press = (page: Page, key: string) => page.send(edge(page) as FakeElement, new FakeEvent("keydown", { key }));

test("the first item whose top is in view stays in place as the list folds, comes back and gets wider", async () => {
  const core = new Core();
  core.items = messages(6);
  await withPage({ width: 1600, core }, async (page) => {
    await page.click(page.row("one"));
    const laid = new Laid(page, (_, column) => 100 + column / 4);
    assert.equal(laid.items.length, 6);
    await laid.scroll(240);
    assert.equal(laid.place(1), -64, "the upper edge cuts the second item");
    const read = laid.place(2);
    assert.equal(read, 112);
    const kept = async (what: string) => {
      assert.equal(laid.place(2), read, what);
      await laid.told();
      assert.equal(laid.place(2), read, `${what}, and the next read`);
    };
    await page.click(page.fold);
    assert.equal(laid.column, 80);
    await kept("folded");
    await page.click(page.fold);
    await kept("unfolded");
    assert.equal(laid.main.scrollTop, 240);
    await press(page, "End");
    assert.equal(laid.column, 400);
    await kept("wider");
  });
  await withPage({ width: 1600, core }, async (page) => {
    await page.click(page.row("one"));
    const laid = new Laid(page, (_, column) => 100 + column / 4, (column) => column / 4);
    await laid.scroll(0);
    await page.click(page.fold);
    assert.equal(laid.place(0), 20);
    assert.equal(laid.main.scrollTop, 0, "at the top the page stays there");
  });
});

test("the line at the upper edge stays in place when one item fills the view, and doesn't creep over many changes", async (t) => {
  const core = new Core();
  const long = "a word ".repeat(600).trim();
  core.items = messages(4);
  // The newest is drawn first, so this one is the second on the page.
  (core.items[2] as { text: string }).text = long;
  await withPage({ width: 1600, core }, async (page) => {
    await page.click(page.row("one"));
    // The long item's lines are 20 high and hold fewer characters the wider
    // the list is.
    const holds = (column: number) => 56 - Math.floor(column / 19);
    const laid = new Laid(page, (i, column) => (i === 1 ? Math.ceil(long.length / holds(column)) * 20 : 100));
    const lineOf = (at: number) => laid.place(1) + Math.floor(at / holds(laid.column)) * 20;
    class Range {
      private text: unknown;
      private from = 0;
      private to = 0;
      setStart(node: { nodeValue: string }, at: number) {
        [this.text, this.from] = [node.nodeValue, at];
      }
      setEnd(_: unknown, at: number) {
        this.to = at;
      }
      getBoundingClientRect() {
        if (this.text !== long || this.to <= this.from) {
          return { top: 0, bottom: 0, height: 0 };
        }
        const [top, bottom] = [lineOf(this.from), lineOf(this.to - 1) + 20];
        return { top, bottom, height: bottom - top };
      }
    }
    Reflect.set(document, "createRange", () => new Range());
    t.after(() => void Reflect.deleteProperty(document, "createRange"));
    await laid.scroll(1110);
    assert.ok(laid.place(1) < 0 && laid.place(2) > 300, "the long item fills the view");
    const first = 50 * holds(304);
    assert.equal(lineOf(first), -10, "the upper edge cuts this line");
    const kept = async (what: string) => {
      assert.equal(lineOf(first), -10, what);
      await laid.told();
      assert.equal(lineOf(first), -10, `${what}, and the next read`);
    };
    await page.click(page.fold);
    await kept("folded");
    await page.click(page.fold);
    await kept("unfolded");
    for (const key of ["End", "Home", ...Array<string>(8).fill("ArrowRight")]) {
      await press(page, key);
      await kept(`${key} on the edge`);
    }
    assert.equal(laid.column, 304);
    assert.equal(laid.main.scrollTop, 1110, "back at the first width the view is where it was");
  });
});

test("a view that was scrolled in between keeps what's read now, not what was", async () => {
  const core = new Core();
  core.items = messages(6);
  await withPage({ width: 1600, core }, async (page) => {
    await page.click(page.row("one"));
    const laid = new Laid(page, (_, column) => 100 + column / 4);
    await laid.scroll(240);
    await page.click(page.fold);
    await laid.scroll(400);
    const read = laid.place(4);
    assert.ok(read >= 0 && read < 300 && laid.place(3) < 0);
    await page.click(page.fold);
    assert.equal(laid.place(4), read);
  });
});

test("the end of the scroll can keep the view from its place, and it's back there once there's room", async () => {
  const core = new Core();
  core.items = messages(6);
  await withPage({ width: 1600, core }, async (page) => {
    await page.click(page.row("one"));
    let more = 0;
    const laid = new Laid(page, (i, column) => 100 + column / 4 + (i === 5 ? more : 0));
    let at = 0;
    const most = () => laid.place(6) + at - 300;
    Object.defineProperty(laid.main, "scrollTop", { get: () => at, set: (to: number) => (at = Math.min(to, most())) });
    await laid.scroll(5000);
    const end = at;
    const read = laid.place(5);
    await page.click(page.fold);
    assert.equal(at, most(), "the folded view stands at its end");
    assert.ok(laid.place(5) > read, "there was room to keep the last item in place");
    await page.click(page.fold);
    assert.equal(at, end);
    assert.equal(laid.place(5), read);
    await page.click(page.fold);
    const left = laid.place(5);
    more = 400;
    await laid.told();
    assert.equal(laid.place(5), left, "at the same width room below moves nothing");
  });
});

test("while the main area keeps its width, an item that grows keeps its own top, also under the upper edge", async () => {
  const core = new Core();
  core.items = messages(6);
  await withPage({ width: 1600, core }, async (page) => {
    await page.click(page.row("one"));
    let more = 0;
    const laid = new Laid(page, (i, column) => 100 + column / 4 + (i === 1 ? more : 0));
    await laid.scroll(240);
    await page.click(page.fold);
    await page.click(page.fold);
    await laid.told();
    more = 90;
    await laid.told();
    assert.equal(laid.place(1), -64, "what the person opened in the cut item moved");
    assert.equal(laid.place(2), 112 + 90);
  });
});

test("a list laid over the main area changes no width and moves nothing", async () => {
  const core = new Core();
  core.items = messages(6);
  await withPage({ width: 600, core }, async (page) => {
    await page.click(page.icon("Overview"));
    await page.click(page.fold);
    await page.click(page.row("one"));
    const laid = new Laid(page, () => 176);
    await laid.scroll(240);
    await page.click(page.fold);
    assert.equal(page.left, "over");
    assert.equal(laid.main.scrollTop, 240);
    await page.click(page.fold);
    assert.equal(laid.main.scrollTop, 240);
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

test("the list's edge follows the arrow keys between 240 and 400, and stops where the main area would get too narrow", async () => {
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
    const narrow = () => page.side.hasClass("narrow");
    assert.equal(await press("Home"), "240px");
    assert.equal(await press("ArrowLeft"), "240px");
    assert.ok(narrow(), "a collapsed row that counts Stuck sessions leaves its word to its sign");
    for (let i = 0; i < 5; i++) {
      await press("ArrowRight");
    }
    assert.equal(page.side.style["width"], "280px");
    assert.ok(narrow());
    assert.equal(await press("ArrowRight"), "288px");
    assert.ok(!narrow(), "from 288 on there's room for the word");
    await page.resize(720);
    assert.equal(await press("End"), "312px");
    assert.equal(page.left, "list");
  });
});

test("a drag moves the edge as it goes, is written once at its end, and leaves the old width when it's called off", async () => {
  const storage = memory();
  await withPage({ width: 1600, storage }, async (page) => {
    const grip = edge(page) as FakeElement;
    const captured: unknown[] = [];
    Reflect.set(grip, "setPointerCapture", (id: unknown) => captured.push(id));
    const send = async (type: string, clientX: number) => {
      await page.send(grip, new FakeEvent(type, { clientX }));
      return page.side.style["width"];
    };
    await send("pointerdown", 304);
    assert.equal(await send("pointermove", 350), "350px");
    assert.equal(await send("pointermove", 900), "400px");
    assert.equal(storage.writes, 0);
    assert.deepEqual(captured, [1], "without the capture a fast pointer leaves the edge behind");
    assert.equal(await send("pointerup", 330), "330px");
    await send("lostpointercapture", 0);
    assert.equal(storage.writes, 1);
    assert.equal(await send("pointermove", 390), "330px", "the pointer moving on without a press");
    await send("pointerdown", 330);
    assert.equal(await send("pointermove", 300), "300px");
    assert.equal(await send("pointermove", 100), "240px");
    assert.equal(await send("pointercancel", 0), "330px");
    assert.equal(storage.writes, 1);
  });
});

test("a drag stops where the main area would get too narrow, and one the window cuts short leaves no width behind", async () => {
  const storage = memory();
  await withPage({ width: 720, storage }, async (page) => {
    const grip = edge(page) as FakeElement;
    Reflect.set(grip, "setPointerCapture", () => {});
    await page.send(grip, new FakeEvent("pointerdown", { clientX: 304 }));
    await page.send(grip, new FakeEvent("pointermove", { clientX: 390 }));
    assert.equal(page.side.style["width"], "312px");
    await page.resize(600);
    assert.equal(page.left, "bar");
    await page.resize(1600);
    assert.equal(page.side.style["width"], "304px");
    assert.equal(storage.writes, 0);
  });
});

test("two windows on one workspace each write what was changed in them", async () => {
  const storage = memory();
  await withPage({ width: 1600, storage }, async (page) => {
    // The other window makes its list wider while this one is open.
    storage.setItem(FRAME_KEY, JSON.stringify({ v: 1, roots: { [WS]: { folded: false, width: 360 } } }));
    await page.click(page.fold);
    assert.deepEqual(readFrame(storage, WS), { folded: true, width: 360 });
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
  // The last one counts, as in a browser.
  const value = (selector: string, property: string) =>
    rules
      .flatMap((rule) => (rule.type === "rule" && rule.media === null && rule.selectors.includes(selector) ? rule.declarations : []))
      .filter((d) => d.property === property)
      .at(-1)?.value;
  assert.deepEqual([value(".rail-fold", "width"), value(".rail-fold", "height"), value(".icon-item", "height")], ["64px", "34px", "52px"]);
  // A taller button beside it would push the fold button down.
  assert.equal(value(".rail-new", "height"), "34px");
  // The row it's in has the same rule over the list and over the bar.
  assert.equal(value(".fold-row", "padding"), "var(--s-1) var(--s-2) var(--s-2)");
  const others = rules.flatMap((rule) => (rule.type === "rule" ? rule.selectors : [])).filter((s) => /\.(fold-row|rail-fold)/.test(s) && s !== ".fold-row" && s !== ".rail-fold");
  assert.deepEqual(others, [], "a rule for one shape alone could move the button");
  // The hidden attribute hides the folded list unless a rule gives it a display.
  assert.equal(value(".rail-list", "display"), undefined);
  assert.deepEqual([value(".menu-badge.replies", "background"), value(".menu-badge.replies", "color")], ["var(--accent)", "var(--on-accent)"]);
});
