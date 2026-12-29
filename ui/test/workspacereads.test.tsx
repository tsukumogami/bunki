// The list of workspaces read again by itself, in the whole page: only while the
// title bar's menu or the Workspaces screen shows it, how it rests and goes on,
// after a failed read, and what a new list does to what's on the page. The
// clock and the window's events are a fake host's, moved by hand.
import { strict as assert } from "node:assert";
import { test } from "node:test";
import { act } from "react";
import type { Fetch } from "../src/api";
import { goneSentence, NO_WORKSPACES, READING_WORKSPACES, TRY_AGAIN } from "../src/Chooser";
import { NOT_READ } from "../src/NewTask";
import { SETTLE_MS } from "../src/cardPlace";
import { IDLE_MS, type InputEvent, type PresenceHost } from "../src/presence";
import { ALL_WORKSPACES } from "../src/WorkspaceMenu";
import { WORKSPACES_AGAIN_MS } from "../src/workspaceReads";
import { FakeElement, FakeEvent } from "./dom";
import { byClass, Core, one, settle, withPage, WS, type Page } from "./framepage";

const WREN = "/work/wren";

class Host implements PresenceHost {
  at = 1_000_000;
  focus = true;
  away = false;
  private readonly heard: [string, (event: InputEvent) => void][] = [];
  private timers: { due: number; fn: () => void }[] = [];

  addEventListener(type: string, fn: (event: InputEvent) => void): void {
    this.heard.push([type, fn]);
  }
  removeEventListener(type: string, fn: (event: InputEvent) => void): void {
    const at = this.heard.findIndex(([t, f]) => t === type && f === fn);
    if (at >= 0) {
      this.heard.splice(at, 1);
    }
  }
  hasFocus(): boolean {
    return this.focus;
  }
  hidden(): boolean {
    return this.away;
  }
  now(): number {
    return this.at;
  }
  setTimeout(fn: () => void, ms: number): unknown {
    const timer = { due: this.at + ms, fn };
    this.timers.push(timer);
    return timer;
  }
  clearTimeout(handle: unknown): void {
    this.timers = this.timers.filter((t) => t !== handle);
  }

  // pass lets time go by, a second at a time, each timer at its turn.
  async pass(ms: number): Promise<void> {
    for (const end = this.at + ms; this.at < end; ) {
      this.at = Math.min(end, this.at + 1000);
      const due = this.timers.filter((t) => t.due <= this.at);
      if (due.length > 0) {
        this.timers = this.timers.filter((t) => !due.includes(t));
        await act(async () => due.forEach((t) => t.fn()));
        await settle();
      }
    }
  }

  async event(type: string, init: Partial<InputEvent> = {}): Promise<void> {
    const event = { type, isTrusted: true, ...init };
    await act(async () => [...this.heard].forEach(([t, fn]) => void (t === type && fn(event))));
    await settle();
  }

  async hide(away: boolean): Promise<void> {
    this.away = away;
    await this.event("visibilitychange");
  }
}

// Counting is the fake core that counts its reads of the workspaces, and can
// fail them.
class Counting extends Core {
  reads = 0;
  failing = false;
  state = "";
  constructor() {
    super();
    this.workspaces.push({ name: "wren", root: WREN, skills: true });
    const given = this.fetch;
    const counted: Fetch = async (input, init) => {
      if (input === "/api/workspaces") {
        this.reads++;
        if (this.failing) {
          return new Response("{}", { status: 500 });
        }
      }
      return given(input, init);
    };
    Reflect.set(this, "fetch", counted);
  }
}

const name = (page: Page) => one(page.root, "topbar-workspace");
const entry = (page: Page, words: string): FakeElement => {
  const found = byClass(one(page.root, "workspace-menu"), "more-item").find((e) => e.textContent === words);
  assert.ok(found, `an entry ${words}`);
  return found;
};
const entries = (page: Page) => byClass(page.root, "more-item").map((e) => e.textContent);

// withReads opens the page and shows the workspaces in the menu or on the
// screen; a test then reads core.reads from there.
async function withReads(where: "menu" | "screen", body: (page: Page, core: Counting, host: Host) => Promise<void>): Promise<void> {
  const [core, host] = [new Counting(), new Host()];
  await withPage({ width: 1280, core, presence: host }, async (page) => {
    await page.click(name(page));
    if (where === "screen") {
      await page.click(entry(page, ALL_WORKSPACES));
    }
    core.reads = 0;
    await body(page, core, host);
  });
}

test("the menu reads the workspaces as it opens and every few seconds while it's open, and nothing does once it's closed", async () => {
  const [core, host] = [new Counting(), new Host()];
  await withPage({ width: 1280, core, presence: host }, async (page) => {
    core.reads = 0;
    await host.pass(6 * WORKSPACES_AGAIN_MS);
    assert.equal(core.reads, 0, "with neither open");
    await page.click(name(page));
    assert.equal(core.reads, 1, "as it opens");
    await host.pass(3 * WORKSPACES_AGAIN_MS);
    assert.equal(core.reads, 4);
    await page.click(name(page));
    assert.equal(byClass(page.root, "workspace-menu").length, 0);
    await host.pass(6 * WORKSPACES_AGAIN_MS);
    assert.equal(core.reads, 4, "once it's closed");
  });
});

test("the Workspaces screen reads them every few seconds, and a workspace made elsewhere comes by itself", async () => {
  await withReads("screen", async (page, core, host) => {
    core.workspaces.push({ name: "robin", root: "/work/robin", skills: true });
    await host.pass(WORKSPACES_AGAIN_MS);
    assert.equal(core.reads, 1);
    assert.deepEqual(byClass(page.root, "chooser-choice").map((e) => e.getAttribute("title")), [WS, WREN, "/work/robin"]);
    await page.click(one(page.root, "wordmark"));
    await host.pass(6 * WORKSPACES_AGAIN_MS);
    assert.equal(core.reads, 1, "Overview shows none");
  });
});

test("the reads go on in a window that's in sight without the focus", async () => {
  await withReads("screen", async (_, core, host) => {
    host.focus = false;
    await host.event("blur");
    await host.pass(4 * WORKSPACES_AGAIN_MS);
    assert.equal(core.reads, 4);
  });
});

test("the reads stop while the page is hidden, and start again at once when it's in sight", async () => {
  await withReads("screen", async (_, core, host) => {
    await host.hide(true);
    await host.pass(6 * WORKSPACES_AGAIN_MS);
    assert.equal(core.reads, 0);
    await host.hide(false);
    assert.equal(core.reads, 1, "straight away");
    await host.pass(WORKSPACES_AGAIN_MS);
    assert.equal(core.reads, 2, "and they go on");
  });
});

test("the reads stop five minutes after the last input or focus, and start again at once with either", async () => {
  for (const where of ["screen", "menu"] as const) {
    await withReads(where, async (_, core, host) => {
      await host.pass(IDLE_MS - 1000);
      const last = core.reads;
      assert.ok(last > 0 && last <= IDLE_MS / WORKSPACES_AGAIN_MS);
      await host.pass(IDLE_MS);
      const stopped = core.reads;
      assert.ok(stopped - last <= 1, `${stopped - last} more reads`);
      await host.event("pointermove", { screenX: 5, screenY: 5 });
      await host.event("pointermove", { screenX: 5, screenY: 5 });
      await host.event("keydown", { isTrusted: false });
      assert.equal(core.reads, stopped, "a pointer at rest and a script's key aren't an input");
      let expected = stopped;
      for (const back of [["focus"], ["keydown"], ["pointerdown"], ["wheel"], ["pointermove", { screenX: 6, screenY: 5 }]] as [string, Partial<InputEvent>?][]) {
        await host.event(...back);
        assert.equal(core.reads, ++expected, `straight away on ${back[0]}`);
        await host.pass(WORKSPACES_AGAIN_MS);
        assert.equal(core.reads, ++expected, "and they go on");
        await host.pass(IDLE_MS + WORKSPACES_AGAIN_MS);
        expected = core.reads;
        await host.pass(IDLE_MS);
        assert.equal(core.reads, expected, "and stop again");
      }
    });
  }
});

test("an input while the reads go on starts none of its own, and puts the end off", async () => {
  await withReads("screen", async (_, core, host) => {
    for (let i = 0; i < 4; i++) {
      await host.pass(IDLE_MS / 2);
      const reads = core.reads;
      await host.event("keydown");
      assert.equal(core.reads, reads);
    }
    const reads = core.reads;
    await host.pass(WORKSPACES_AGAIN_MS);
    assert.equal(core.reads, reads + 1);
  });
});

test("after a failed read the menu and the screen say the page tries again by itself, and it does", async () => {
  for (const where of ["menu", "screen"] as const) {
    const [core, host] = [new Counting(), new Host()];
    core.failing = true;
    // The window's name comes from the list, or from its folder without one.
    await withPage({ width: 1280, core, presence: host }, async (page) => {
      await page.click(name(page));
      if (where === "screen") {
        await page.click(entry(page, ALL_WORKSPACES));
      }
      const says = `${NOT_READ} ${TRY_AGAIN}`;
      assert.ok(page.root.textContent.includes(says), where);
      assert.doesNotMatch(says, /refresh/i, "it names a control instead");
      await host.pass(2* WORKSPACES_AGAIN_MS);
      assert.ok(page.root.textContent.includes(says), `${where}: it stands while the next read is out`);
      core.failing = false;
      await host.pass(WORKSPACES_AGAIN_MS);
      assert.ok(!page.root.textContent.includes(says), where);
      if (where === "menu") {
        assert.deepEqual(entries(page).slice(0, 2), ["ws", "wren"]);
      } else {
        assert.equal(byClass(page.root, "chooser-choice").length, 2);
      }
    });
  }
});

test("a workspace that's gone, and an empty list, are said once and stand through the reads", async () => {
  await withReads("screen", async (page, core, host) => {
    const seen = async (words: string) => {
      core.reads = 0;
      for (let i = 0; i < 4; i++) {
        await host.pass(WORKSPACES_AGAIN_MS);
        assert.ok(page.root.textContent.includes(words), `read ${i + 1}: ${words}`);
        assert.ok(!page.root.textContent.includes(READING_WORKSPACES), `read ${i + 1}`);
      }
      assert.equal(core.reads, 4);
    };
    core.workspaces = core.workspaces.filter((w) => w.root !== WS);
    await host.pass(WORKSPACES_AGAIN_MS);
    await seen(goneSentence(WS));
    core.workspaces = [];
    await host.pass(WORKSPACES_AGAIN_MS);
    await seen(NO_WORKSPACES);
  });
});

test("an entry a new list has just moved takes no press for a moment", async (t) => {
  let now = 10_000;
  t.mock.method(performance, "now", () => now);
  const proto = FakeElement.prototype as unknown as { getBoundingClientRect?: (this: FakeElement) => unknown };
  try {
    await withReads("menu", async (page, core, host) => {
      const all = () => byClass(page.root, "more-item");
      // The entries lie 30 apart; nothing else has a place.
      proto.getBoundingClientRect = function () {
        const at = all().findIndex((e) => (e as unknown) === this);
        return at < 0 ? { top: 0, bottom: 0, left: 0, right: 0 } : { top: 100 + at * 30, bottom: 130 + at * 30, left: 100, right: 300 };
      };
      const press = async (el: FakeElement) => {
        const y = 115 + (all() as unknown[]).indexOf(el) * 30;
        await act(async () => {
          for (const type of ["pointerdown", "pointerup", "click"]) {
            el.dispatchEvent(new FakeEvent(type, { timeStamp: now, clientX: 200, clientY: y }));
          }
        });
        await settle();
      };
      // A read with nothing new gives the entries their places.
      await host.pass(WORKSPACES_AGAIN_MS);
      now += 5000;
      core.workspaces = [{ name: "robin", root: "/work/robin", skills: true }, ...core.workspaces];
      await host.pass(WORKSPACES_AGAIN_MS);
      assert.equal(all().length, 5);
      now += SETTLE_MS - 100;
      await press(entry(page, "wren"));
      assert.equal(byClass(page.root, "workspace-menu").length, 1, "a press meant for another entry counted");
      assert.equal(name(page).textContent, "ws");
      now += 200;
      await press(entry(page, "wren"));
      assert.equal(name(page).textContent, "wren");
    });
  } finally {
    delete proto.getBoundingClientRect;
  }
});
