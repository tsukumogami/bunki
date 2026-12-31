// The list of workspaces read again by itself, in the whole page: while the
// title bar's menu, the Workspaces screen or the new-session form shows it or
// something is wrong with it, as the person comes back, and when the window's
// last session has gone; how the reads rest and go on, also after a failed one,
// and what a new list does to what's on the page. The
// clock and the window's events are a fake host's, moved by hand.
import { strict as assert } from "node:assert";
import { test, type TestContext } from "node:test";
import { act } from "react";
import type { Fetch } from "../src/api";
import { POLL_MS } from "../src/App";
import { goneSentence, NO_WORKSPACES, READING_WORKSPACES, TRY_AGAIN } from "../src/Chooser";
import { NOT_READ } from "../src/NewTask";
import { SETTLE_MS } from "../src/cardPlace";
import { IDLE_MS, type InputEvent, type PresenceHost } from "../src/presence";
import { ALL_WORKSPACES, NEW_WINDOW } from "../src/WorkspaceMenu";
import { WORKSPACES_AGAIN_MS } from "../src/workspaceReads";
import { elements, FakeElement, FakeEvent } from "./dom";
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

  // events sends several before the page draws anything anew.
  async events(...types: string[]): Promise<void> {
    await act(async () => types.forEach((type) => [...this.heard].forEach(([t, fn]) => void (t === type && fn({ type, isTrusted: true })))));
    await settle();
  }

  async hide(away: boolean): Promise<void> {
    this.away = away;
    await this.event("visibilitychange");
  }
}

// Counting is the fake core that counts its reads of the workspaces, and can
// fail them, or answer once late has come. lists counts those of the sessions.
class Counting extends Core {
  reads = 0;
  lists = 0;
  failing = false;
  // unready has bunki-core answer that niwa gave it no list it can read.
  unready = false;
  late: Promise<void> | null = null;
  constructor() {
    super();
    this.workspaces.push({ name: "wren", root: WREN, skills: true });
    const given = this.fetch;
    const counted: Fetch = async (input, init) => {
      if (input === "/api/workspaces") {
        this.reads++;
        await this.late;
        if (this.failing) {
          return new Response("{}", { status: 500 });
        }
        if (this.unready) {
          return new Response(JSON.stringify({ schema: "bunki.workspaces/v1", state: "unreadable", sentence: "niwa's list can't be read.", workspaces: [] }));
        }
      }
      this.lists += input === "/api/tasks" ? 1 : 0;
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

const form = (page: Page) => one(page.root, "form-view");
const choices = (page: Page) => elements(form(page)).filter((e) => e.localName === "option" && e.textContent.includes("/work/")).map((e) => e.textContent);
const home = (page: Page) => page.click(one(page.root, "wordmark"));

test("the open form reads the workspaces every few seconds, and at once as it opens after a while, and one made elsewhere can be chosen", async () => {
  const [core, host] = [new Counting(), new Host()];
  await withPage({ width: 1280, core, presence: host }, async (page) => {
    await host.pass(60_000);
    core.workspaces.push({ name: "robin", root: "/work/robin", skills: true });
    core.reads = 0;
    await page.click(one(page.root, "rail-new"));
    await host.pass(1000);
    assert.equal(core.reads, 1, "as it opens");
    assert.equal(choices(page).length, 3);
    core.workspaces.push({ name: "tern", root: "/work/tern", skills: true });
    await host.pass(WORKSPACES_AGAIN_MS);
    assert.equal(core.reads, 2);
    assert.equal(choices(page).length, 4, "while it's open");
    await home(page);
    await host.pass(60_000);
    assert.equal(core.reads, 2, "once it's closed");
  });
});

test("a read nobody asked for that finds niwa not ready leaves the open form as it is, and is made again", async () => {
  const [core, host] = [new Counting(), new Host()];
  await withPage({ width: 1280, core, presence: host }, async (page) => {
    await page.click(one(page.root, "rail-new"));
    const text = elements(form(page)).find((e) => e.localName === "textarea") as FakeElement;
    core.unready = true;
    await host.pass(3 * WORKSPACES_AGAIN_MS);
    assert.ok(elements(form(page)).some((e) => e === text), "the field being typed in went");
    assert.equal(choices(page).length, 2);
    core.unready = false;
    core.workspaces.push({ name: "robin", root: "/work/robin", skills: true });
    await host.pass(WORKSPACES_AGAIN_MS);
    assert.equal(choices(page).length, 3);
  });
});

test("the read made for a workspace that can be read again leaves the open form too when it finds niwa not ready", async () => {
  const [core, host] = [new Counting(), new Host()];
  await withPage({ width: 1280, core, presence: host }, async (page) => {
    await page.click(one(page.root, "rail-new"));
    core.problems = [{ subject: WREN, error: "couldn't read it" }];
    core.workspaces = core.workspaces.filter((w) => w.root !== WREN);
    await page.poll();
    await host.pass(WORKSPACES_AGAIN_MS);
    const text = elements(form(page)).find((e) => e.localName === "textarea") as FakeElement;
    core.reads = 0;
    core.problems = [];
    core.unready = true;
    await page.poll();
    assert.equal(core.reads, 1, "for the new session list");
    assert.ok(elements(form(page)).some((e) => e === text), "the field being typed in went");
  });
});

test("the read made for a workspace that can be read again waits while the window is hidden, and rests as any other once it failed", async () => {
  await withSessions(async (page, core, host) => {
    const all = core.workspaces;
    core.problems = [{ subject: WREN, error: "couldn't read it" }];
    core.workspaces = all.filter((w) => w.root !== WREN);
    await page.poll();
    await host.event("focus");
    core.reads = 0;
    core.problems = [];
    core.failing = true;
    await host.hide(true);
    await page.poll();
    await page.poll();
    assert.equal(core.reads, 0, "hidden");
    await host.hide(false);
    await page.poll();
    assert.equal(core.reads, 1, "in sight");
    await page.poll();
    await page.poll();
    assert.equal(core.reads, 1, "not with each session list");
    await host.pass(WORKSPACES_AGAIN_MS);
    assert.equal(core.reads, 2, "five seconds after it failed");
    await host.hide(true);
    for (let i = 0; i < 3; i++) {
      await page.poll();
      await host.pass(WORKSPACES_AGAIN_MS);
    }
    assert.equal(core.reads, 2, "hidden again");
    core.failing = false;
    core.workspaces = all;
    await host.hide(false);
    await page.poll();
    await host.pass(3 * WORKSPACES_AGAIN_MS);
    assert.equal(core.reads, 3, "and done once it's right");
  });
});

test("a workspace that can't be read once more, and then can, has the workspaces read again each time", async () => {
  await withSessions(async (page, core, host) => {
    const all = core.workspaces;
    const unread = [{ subject: WREN, error: "couldn't read it" }];
    core.problems = unread;
    core.workspaces = all.filter((w) => w.root !== WREN);
    await page.poll();
    await host.event("focus");
    core.reads = 0;
    // The read made for it is still out as the workspace can't be read again.
    let come = () => {};
    core.late = new Promise((resolve) => (come = resolve));
    core.problems = [];
    await page.poll();
    assert.equal(core.reads, 1);
    core.problems = unread;
    await page.poll();
    core.late = null;
    await act(async () => come());
    await settle();
    core.problems = [];
    core.workspaces = all;
    await page.poll();
    assert.equal(core.reads, 2);
    await page.poll();
    await host.pass(3 * WORKSPACES_AGAIN_MS);
    assert.equal(core.reads, 2, "and no more");
    await page.click(name(page));
    entry(page, "wren");
  });
});

test("after a read that brought no list the workspaces are read every few seconds on any screen, until one does", async () => {
  for (const what of ["failing", "unready"] as const) {
    const [core, host] = [new Counting(), new Host()];
    core[what] = true;
    core.workspaces = [{ name: "heron", root: WS, skills: true }, ...core.workspaces.slice(1)];
    await withPage({ width: 1280, core, presence: host }, async (page) => {
      assert.equal(page.view, "overview");
      assert.equal(name(page).textContent, "ws", "its folder's name");
      core.reads = 0;
      await host.pass(3 * WORKSPACES_AGAIN_MS);
      assert.equal(core.reads, 3, what);
      core[what] = false;
      await host.pass(WORKSPACES_AGAIN_MS);
      assert.equal(name(page).textContent, "heron", what);
      core.reads = 0;
      await host.pass(IDLE_MS);
      assert.equal(core.reads, 0, "with a list there");
    });
  }
});

test("a window with no workspace whose first read failed shows the workspaces by itself", async () => {
  const [core, host] = [new Counting(), new Host()];
  core.failing = true;
  await withPage({ width: 1280, core, root: null, presence: host }, async (page) => {
    assert.equal(byClass(page.root, "chooser-choice").length, 0);
    core.failing = false;
    await host.pass(WORKSPACES_AGAIN_MS);
    assert.equal(byClass(page.root, "chooser-choice").length, 2);
  });
});

test("while niwa doesn't list the window's workspace they're read on any screen, and the window is right by itself once it's back", async (t) => {
  t.mock.timers.enable({ apis: ["setInterval"] });
  const [core, host] = [new Counting(), new Host()];
  const all = core.workspaces;
  await withPage({ width: 1280, core, presence: host }, async (page) => {
    // The session list still says it can't be read, so the window stays where it is.
    core.problems = [{ subject: WS, error: "couldn't read it" }];
    core.workspaces = all.filter((w) => w.root !== WS);
    await page.click(name(page));
    await page.click(name(page));
    assert.equal(page.view, "overview");
    core.reads = 0;
    await host.pass(3 * WORKSPACES_AGAIN_MS);
    assert.equal(core.reads, 3, "on Overview");
    core.problems = [];
    await act(async () => t.mock.timers.tick(POLL_MS));
    await settle();
    await host.pass(WORKSPACES_AGAIN_MS);
    assert.ok(page.root.textContent.includes(goneSentence(WS)), page.root.textContent);
    core.workspaces = all;
    await host.pass(WORKSPACES_AGAIN_MS);
    assert.ok(!page.root.textContent.includes(goneSentence(WS)));
    assert.equal(page.view, "overview");
    core.reads = 0;
    await host.pass(IDLE_MS);
    assert.equal(core.reads, 0, "with it listed again");
  });
});

// withSessions opens the page on Overview with sessions listed, a minute after
// its first read of the workspaces.
async function withSessions(body: (page: Page, core: Counting, host: Host) => Promise<void>): Promise<void> {
  const [core, host] = [new Counting(), new Host()];
  await withPage({ width: 1280, core, presence: host }, async (page) => {
    await host.pass(60_000);
    core.reads = 0;
    await page.poll();
    assert.equal(core.reads, 0, "with sessions listed");
    await body(page, core, host);
  });
}

test("a window says without a press that niwa no longer lists its workspace, once the sessions have left the list", async () => {
  await withSessions(async (page, core) => {
    core.tasks = [];
    core.workspaces = core.workspaces.filter((w) => w.root !== WS);
    await page.poll();
    assert.ok(page.root.textContent.includes(goneSentence(WS)), page.root.textContent);
    assert.equal(core.reads, 1);
  });
});

test("the last session of a workspace that's still listed has the workspaces read once, and nothing on the screen changes", async () => {
  await withSessions(async (page, core) => {
    const tasks = core.tasks;
    let come = () => {};
    core.late = new Promise((resolve) => (come = resolve));
    core.tasks = [];
    await page.poll();
    assert.equal(core.reads, 1);
    const [text, view] = [page.root.textContent, page.view];
    core.late = null;
    await act(async () => come());
    await settle();
    assert.equal(page.root.textContent, text);
    assert.equal(page.view, view);
    for (let i = 0; i < 3; i++) {
      await page.poll();
    }
    assert.equal(core.reads, 1, "the empty lists after it");
    core.tasks = tasks;
    await page.poll();
    assert.equal(core.reads, 1, "with sessions again");
    core.tasks = [];
    await page.poll();
    assert.equal(core.reads, 2, "and with none again");
  });
});

test("an empty list that came with a problem doesn't have the workspaces read, and the first good one after it does", async () => {
  for (const subject of [WS, "niwa"]) {
    await withSessions(async (page, core) => {
      core.tasks = [];
      core.problems = [{ subject, error: "couldn't read it" }];
      await page.poll();
      await page.poll();
      assert.equal(core.reads, 0, subject);
      core.problems = [];
      await page.poll();
      assert.equal(core.reads, 1, subject);
    });
  }
});

test("when the read after the last session fails, the page tries again by itself", async () => {
  await withSessions(async (page, core, host) => {
    core.failing = true;
    core.tasks = [];
    core.workspaces = core.workspaces.filter((w) => w.root !== WS);
    await page.poll();
    assert.equal(core.reads, 1);
    await host.pass(WORKSPACES_AGAIN_MS);
    assert.equal(core.reads, 2);
    assert.ok(!page.root.textContent.includes(goneSentence(WS)));
    core.failing = false;
    await host.pass(WORKSPACES_AGAIN_MS);
    assert.equal(core.reads, 3);
    assert.ok(page.root.textContent.includes(goneSentence(WS)), page.root.textContent);
  });
});

test("a hidden window whose sessions have gone reads the workspaces only once it's in sight, and once", async () => {
  // The last read is old as the window comes back, or it's from just before.
  for (const since of [60_000, 1000]) {
    await withSessions(async (page, core, host) => {
      await host.event("focus");
      core.reads = 0;
      await host.hide(true);
      core.tasks = [];
      await page.poll();
      await page.poll();
      await host.pass(since);
      assert.equal(core.reads, 0, "hidden");
      await host.hide(false);
      await page.poll();
      assert.equal(core.reads, 1, "in sight");
      await page.poll();
      await host.pass(60_000);
      assert.equal(core.reads, 1, "and no more");
    });
  }
});

test("sessions that come back while the window is hidden leave no read owed", async () => {
  await withSessions(async (page, core, host) => {
    await host.event("focus");
    core.reads = 0;
    const tasks = core.tasks;
    await host.hide(true);
    core.tasks = [];
    await page.poll();
    core.tasks = tasks;
    await page.poll();
    await host.hide(false);
    await page.poll();
    assert.equal(core.reads, 0);
  });
});

test("a read that was out when the last session went is followed by another", async () => {
  await withSessions(async (page, core, host) => {
    let come = () => {};
    core.late = new Promise((resolve) => (come = resolve));
    await host.event("focus");
    core.tasks = [];
    await page.poll();
    assert.equal(core.reads, 1, "one is out at a time");
    core.late = null;
    await act(async () => come());
    await settle();
    assert.equal(core.reads, 2);
    await page.poll();
    assert.equal(core.reads, 2);
  });
});

test("a window that changes to a workspace with no sessions reads nothing for that", async () => {
  await withSessions(async (page, core) => {
    await page.click(name(page));
    core.reads = 0;
    await page.click(entry(page, "wren"));
    assert.equal(name(page).textContent, "wren");
    await page.poll();
    await page.poll();
    assert.equal(core.reads, 0);
  });
});

test("coming back to the window reads the workspaces once, unless they were read just now, and a rename shows", async () => {
  const [core, host] = [new Counting(), new Host()];
  await withPage({ width: 1280, core, presence: host }, async (page) => {
    core.reads = 0;
    await host.pass(WORKSPACES_AGAIN_MS - 1000);
    await host.event("focus");
    assert.equal(core.reads, 0, "read less than five seconds ago");
    core.workspaces = [{ name: "heron", root: WS, skills: true }, ...core.workspaces.slice(1)];
    await host.pass(1000);
    await host.event("focus");
    assert.equal(core.reads, 1, "with the focus");
    assert.equal(name(page).textContent, "heron");
    await host.pass(60_000);
    assert.equal(core.reads, 1, "and once only");
    await host.hide(true);
    assert.equal(core.reads, 1, "as it goes out of sight");
    await host.event("focus");
    assert.equal(core.reads, 1, "still out of sight");
    // Both come at once, as when a minimized window is opened again.
    host.away = false;
    await host.events("visibilitychange", "focus");
    assert.equal(core.reads, 2, "in sight again");
    await host.pass(60_000);
    assert.equal(core.reads, 2);
    await host.hide(true);
    await host.hide(false);
    assert.equal(core.reads, 3, "in sight again without the focus");
  });
});

test("a window with nothing wrong reads no workspaces in ten minutes, whatever is pressed in it", async () => {
  const [core, host] = [new Counting(), new Host()];
  await withPage({ width: 1280, core, presence: host }, async (page) => {
    core.reads = 0;
    await host.pass(5 * 60_000);
    await host.event("keydown");
    await host.event("pointerdown");
    await page.click(page.row("one"));
    await home(page);
    await host.pass(5 * 60_000);
    assert.equal(core.reads, 0);
  });
});

test("one read is out at a time, whatever is opened meanwhile", async () => {
  const [core, host] = [new Counting(), new Host()];
  await withPage({ width: 1280, core, presence: host }, async (page) => {
    await host.pass(60_000);
    core.reads = 0;
    let come = () => {};
    core.late = new Promise((resolve) => (come = resolve));
    await host.event("focus");
    assert.equal(core.reads, 1, "coming back");
    await host.pass(WORKSPACES_AGAIN_MS);
    await host.event("focus");
    assert.equal(core.reads, 1, "coming back again");
    await page.click(name(page));
    assert.equal(core.reads, 1, "the menu opened");
    await page.click(entry(page, ALL_WORKSPACES));
    assert.equal(core.reads, 1, "the Workspaces screen opened");
    await host.pass(60_000);
    assert.equal(core.reads, 1, "it's still out");
    core.late = null;
    await act(async () => come());
    await settle();
    await host.pass(WORKSPACES_AGAIN_MS);
    assert.equal(core.reads, 2, "the next one, five seconds after its end");
  });
});

test("a read that ends while the page is hidden starts no other, until the page is in sight", async () => {
  await withReads("screen", async (_, core, host) => {
    let come = () => {};
    core.late = new Promise((resolve) => (come = resolve));
    await host.pass(WORKSPACES_AGAIN_MS);
    assert.equal(core.reads, 1);
    await host.hide(true);
    core.late = null;
    await act(async () => come());
    await settle();
    await host.pass(60_000);
    assert.equal(core.reads, 1, "hidden");
    await host.hide(false);
    assert.equal(core.reads, 2, "in sight again");
  });
});

test("the open form reads no more often while its workspace is missing", async (t) => {
  t.mock.timers.enable({ apis: ["setInterval"] });
  const [core, host] = [new Counting(), new Host()];
  await withPage({ width: 1280, core, presence: host }, async (page) => {
    await page.click(one(page.root, "rail-new"));
    core.problems = [{ subject: WS, error: "couldn't read it" }];
    core.workspaces = core.workspaces.filter((w) => w.root !== WS);
    await host.pass(WORKSPACES_AGAIN_MS);
    core.reads = 0;
    for (let i = 0; i < 12; i++) {
      await act(async () => t.mock.timers.tick(POLL_MS));
      await settle();
      await host.pass(POLL_MS);
    }
    assert.equal(core.reads, 12, "in a minute");
  });
});

test("the reads go on after the clock was set back", async () => {
  await withReads("screen", async (page, core, host) => {
    await host.pass(WORKSPACES_AGAIN_MS);
    const before = core.reads;
    // The screen is left while the last read's end still lies ahead.
    await home(page);
    host.at -= 60 * 60_000;
    await page.click(one(page.root, "rail-new"));
    await host.pass(WORKSPACES_AGAIN_MS);
    assert.equal(core.reads, before + 1, "the form's");
    await home(page);
    host.at -= 60 * 60_000;
    await host.event("focus");
    assert.equal(core.reads, before + 2, "coming back");
  });
});

test("a hidden window reads no workspaces, whatever is wrong or open", async (t) => {
  t.mock.timers.enable({ apis: ["setInterval"] });
  const cases: Record<string, (page: Page, core: Counting, host: Host) => Promise<void>> = {
    "nothing wrong": async () => {},
    "a failed read": async (_, core, host) => {
      core.failing = true;
      await host.pass(WORKSPACES_AGAIN_MS);
      await host.event("focus");
    },
    "the form open, its workspace missing": async (page, core, host) => {
      await page.click(one(page.root, "rail-new"));
      core.problems = [{ subject: WS, error: "couldn't read it" }];
      core.workspaces = core.workspaces.filter((w) => w.root !== WS);
      await host.pass(WORKSPACES_AGAIN_MS);
      assert.ok(choices(page)[0]?.includes("not in niwa's list"), choices(page).join());
    },
  };
  for (const [what, before] of Object.entries(cases)) {
    const [core, host] = [new Counting(), new Host()];
    await withPage({ width: 1280, core, presence: host }, async (page) => {
      await before(page, core, host);
      await host.hide(true);
      core.reads = 0;
      for (let i = 0; i < 12; i++) {
        await host.pass(POLL_MS);
        await act(async () => t.mock.timers.tick(POLL_MS));
        await settle();
      }
      assert.equal(core.reads, 0, what);
    });
  }
});

interface Laid {
  page: Page;
  host: Host;
  // asks has the workspaces chosen and the windows opened.
  asks: string[];
  press: (el: FakeElement) => Promise<void>;
  later: (ms: number) => void;
}

// laid opens the page with a place on the screen for the name and the menu's
// entries, 30 apart under it, and a clock moved by hand. Its press is a whole
// one, at the middle of what it's on.
async function laid(t: TestContext, core: Counting, body: (at: Laid) => Promise<void>): Promise<void> {
  let now = 10_000;
  t.mock.method(performance, "now", () => now);
  const proto = FakeElement.prototype as unknown as { getBoundingClientRect?: (this: FakeElement) => unknown };
  const [host, asks] = [new Host(), [] as string[]];
  try {
    await withPage({ width: 1280, core, presence: host, asked: (what, root) => void asks.push(`${what} ${root ?? "the chooser"}`) }, async (page) => {
      const top = (el: FakeElement) => {
        const at = byClass(page.root, "more-item").findIndex((e) => e === el);
        return at >= 0 ? 100 + at * 30 : el === name(page) ? 60 : null;
      };
      proto.getBoundingClientRect = function () {
        const y = top(this);
        return y === null ? { top: 0, bottom: 0, left: 0, right: 0 } : { top: y, bottom: y + 30, left: 100, right: 300 };
      };
      const press = async (el: FakeElement) => {
        const at = { timeStamp: now, clientX: 200, clientY: (top(el) ?? 0) + 15 };
        await act(async () => {
          for (const type of ["pointerdown", "pointerup", "click"]) {
            el.dispatchEvent(new FakeEvent(type, at));
          }
        });
        await settle();
      };
      await body({ page, host, asks, press, later: (ms) => void (now += ms) });
    });
  } finally {
    delete proto.getBoundingClientRect;
  }
}

const isOpen = (page: Page) => byClass(page.root, "workspace-menu").length === 1;

test("an entry takes a press at once in a menu the person has just opened, by pointer or by key", async (t) => {
  await laid(t, new Counting(), async ({ page, asks, press, later }) => {
    await press(name(page));
    later(100);
    await press(entry(page, NEW_WINDOW));
    assert.deepEqual(asks.splice(0), ["open the chooser"]);
    later(5000);
    for (const key of ["ArrowDown", "ArrowUp"]) {
      await page.send(name(page), new FakeEvent("keydown", { key, timeStamp: performance.now() }));
      assert.ok(isOpen(page), key);
      later(100);
      // Enter is a keydown, and the click the browser makes of it.
      const on = entry(page, NEW_WINDOW);
      await page.send(on, new FakeEvent("keydown", { key: "Enter", timeStamp: performance.now() }));
      await page.send(on, new FakeEvent("click", { key: "Enter", detail: 0, timeStamp: performance.now() }));
      assert.deepEqual(asks.splice(0), ["open the chooser"], key);
      assert.ok(!isOpen(page), key);
      later(5000);
    }
  });
});

test("a double-click on the name opens no window and changes no workspace", async (t) => {
  await laid(t, new Counting(), async ({ page, asks, press, later }) => {
    await press(name(page));
    assert.ok(isOpen(page));
    later(150);
    // The menu hangs under the name, so the second click lands on the name again.
    await press(name(page));
    assert.ok(!isOpen(page));
    assert.deepEqual(asks, []);
  });
});

test("a list that comes late to an open menu takes no press where it puts the entries, for a moment", async (t) => {
  const core = new Counting();
  let come = () => {};
  core.late = new Promise<void>((resolve) => (come = resolve));
  await laid(t, core, async ({ page, asks, press, later }) => {
    await press(name(page));
    assert.deepEqual(entries(page), [NEW_WINDOW, ALL_WORKSPACES]);
    later(5000);
    await act(async () => come());
    await settle();
    assert.deepEqual(entries(page), ["ws", "wren", NEW_WINDOW, ALL_WORKSPACES]);
    later(SETTLE_MS - 100);
    // The list pushed New window down, and wren came to where All workspaces was.
    for (const words of [NEW_WINDOW, "wren"]) {
      await press(entry(page, words));
      assert.deepEqual(asks, [], words);
      assert.ok(isOpen(page), words);
    }
    later(200);
    await press(entry(page, NEW_WINDOW));
    assert.deepEqual(asks, ["open the chooser"]);
  });
});

test("an entry a new list has just moved takes no press for a moment", async (t) => {
  const core = new Counting();
  await laid(t, core, async ({ page, host, asks, press, later }) => {
    await press(name(page));
    later(5000);
    core.workspaces = [{ name: "robin", root: "/work/robin", skills: true }, ...core.workspaces];
    await host.pass(WORKSPACES_AGAIN_MS);
    assert.equal(entries(page).length, 5);
    later(SETTLE_MS - 100);
    await press(entry(page, "wren"));
    assert.ok(isOpen(page), "a press meant for another entry counted");
    assert.deepEqual(asks, []);
    later(200);
    await press(entry(page, "wren"));
    assert.deepEqual(asks, [`choose ${WREN}`]);
    assert.equal(name(page).textContent, "wren");
  });
});

test("choosing the window's own workspace in the menu only closes it", async () => {
  const [core, asks] = [new Counting(), [] as string[]];
  await withPage({ width: 1280, core, presence: new Host(), asked: (what) => void asks.push(what) }, async (page) => {
    await page.click(name(page));
    await page.click(entry(page, ALL_WORKSPACES));
    await page.click(name(page));
    const before = core.lists;
    assert.ok(before > 0);
    await page.click(entry(page, "ws"));
    assert.ok(!isOpen(page));
    assert.equal(byClass(page.root, "chooser-choice").length, 2, "the screen it was opened over still shows");
    assert.equal(core.lists, before, "the sessions were read again");
    assert.deepEqual(asks, []);
  });
});
