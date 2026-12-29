// The card beside a session's row (RowCard.tsx): what it says, when it opens and
// goes, where it stands, and that neither it nor the place it covered takes a
// press. The page is the whole one (framepage.tsx); the tests lay its list out.
import { strict as assert } from "node:assert";
import { readFileSync } from "node:fs";
import { test, type TestContext } from "node:test";
import { act } from "react";
import { readStylesheet } from "../scripts/css.mjs";
import type { Fetch } from "../src/api";
import { SETTLE_MS } from "../src/cardPlace";
import type { Placed, Starter } from "../src/lineage";
import { cardPlace, REST_MS } from "../src/RowCard";
import { rowSentences, STUCK_ADVICE, type RowFacts } from "../src/rowSentences";
import { STALE_TITLE, type SessionWait } from "../src/waits";
import { elements, FakeElement, FakeEvent } from "./dom";
import { byClass, Core, one, type Page, same, shown, task, withPage } from "./framepage";

const NOW = Date.parse("2026-12-17T10:00:00Z");
const ago = (minutes: number) => new Date(NOW - minutes * 60_000).toISOString();

// placed is a session with who started it, or null where the page doesn't know.
function placed(starter: Starter | null = { kind: "person" }, of: Partial<Placed["task"]> = {}): Placed {
  return { task: task("one", "your_turn", { created: ago(40), ...of }), workspace: "harbor", ...(starter !== null && { starter }) };
}

function sentences(over: Partial<RowFacts> = {}, form: "short" | "full" = "short"): string {
  return rowSentences({ placed: placed(), cantTell: false, several: false, hidden: false, holds: false, stuck: 0, now: NOW, ...over }, form);
}

const wait = (over: Partial<SessionWait>): SessionWait => ({ kind: "other", mark: "wait", ...over });

test("the sentences say what a session waits for, and who started it and when", () => {
  const goesOn = "Goes on by itself when the checks finish.";
  const by = placed({ kind: "session", name: "release 2.4" } as Starter);
  assert.equal(sentences({ placed: by, wait: wait({ sentence: goesOn, line: "Waiting on checks: build" }) }), `${goesOn} Started by release 2.4, 40 min ago.`);
  assert.equal(sentences({ wait: wait({ line: "Waiting on an event" }) }), "Waiting on an event. Started by you, 40 min ago.", "a vague wait has its line");
  assert.equal(sentences(), "Started by you, 40 min ago.");
  assert.equal(sentences({ placed: placed(undefined, { created: ago(0) }) }), "Started by you, just now.");
  assert.equal(sentences({ placed: placed(undefined, { created: null }) }), "Started by you.");
  assert.equal(sentences({ placed: placed(null) }), "Started 40 min ago.");
  assert.equal(sentences({ placed: placed(null, { created: null }) }), "", "what the page doesn't know is left out");
});

test("a Stuck session's sentences say what the person can do, and a session that replied says how long ago", () => {
  assert.equal(STUCK_ADVICE, "It stopped partway, and nothing is set to start it again. Write to it to get it going.");
  assert.equal(sentences({ wait: wait({ kind: "unarmed", mark: "unarmed", line: "Stopped", sentence: "Nothing will wake it." }) }), `${STUCK_ADVICE} Started by you, 40 min ago.`);
  const next = { kind: "next", mark: "your_turn", line: "Your next message" } as const;
  assert.equal(sentences({ wait: wait({ ...next, since: ago(12) }) }), "Replied 12 min ago. Started by you, 40 min ago.");
  assert.equal(sentences({ wait: wait(next) }), "Your next message. Started by you, 40 min ago.");
});

test("the times are short in the card and in full for a screen reader", () => {
  for (const [minutes, short, full] of [
    [1, "1 min ago", "1 minute ago"],
    [40, "40 min ago", "40 minutes ago"],
    [60, "1 h ago", "1 hour ago"],
    [180, "3 h ago", "3 hours ago"],
    [2880, "2 d ago", "2 days ago"],
    [0, "just now", "just now"],
  ] as const) {
    const started = { placed: placed(undefined, { created: ago(minutes) }), wait: wait({ kind: "next", mark: "your_turn", since: ago(minutes) }) };
    assert.equal(sentences(started), `Replied ${short}. Started by you, ${short}.`);
    assert.equal(sentences(started, "full"), `Replied ${full}. Started by you, ${full}.`);
  }
  assert.equal(sentences({ placed: placed(undefined, { created: "no time" }) }), "Started by you.", "a time the page can't read is left out");
});

test("a wait kept from an earlier read says so, and with the connection lost no wait is told", () => {
  const stale = wait({ line: "Waiting on an event", stale: true });
  assert.equal(sentences({ wait: stale }), `Waiting on an event. ${STALE_TITLE}. Started by you, 40 min ago.`);
  assert.equal(sentences({ wait: stale, cantTell: true }), "Started by you, 40 min ago.");
});

test("the sentences say why a session takes no messages, its workspace among several, and what's under it", () => {
  const refused = placed(undefined, { can_message: false, message_sentence: "Its folder is gone." });
  assert.equal(sentences({ placed: refused }), "Its folder is gone. Started by you, 40 min ago.");
  assert.equal(sentences({ several: true }), "Started by you, 40 min ago. In harbor.");
  const working = placed(undefined, { mark: "working" });
  assert.equal(sentences({ placed: working, under: 3 }), "Started by you, 40 min ago. Three sessions under it.");
  assert.equal(sentences({ under: 3 }), "Started by you, 40 min ago.", "only a session with nothing else to say counts them");
  assert.equal(sentences({ under: 1, hidden: true }), "Started by you, 40 min ago. One session hidden under it.");
  assert.equal(sentences({ under: 12, hidden: true, holds: true, stuck: 2 }), "Started by you, 40 min ago. 12 sessions hidden under it, the selected one among them, two stuck.");
  assert.equal(sentences({ under: 12, hidden: true, stuck: 11 }), "Started by you, 40 min ago. 12 sessions hidden under it, 11 stuck.");
});

test("the card stands beside its row, and inside the window at every width from 480 up", () => {
  const row = (right: number, top: number) => ({ left: 0, right, top, bottom: top + 32 });
  assert.deepEqual(cardPlace(row(300, 200), 120, { width: 1280, height: 800 }), { left: 310, top: 194 });
  assert.deepEqual(cardPlace(row(300, 760), 120, { width: 1280, height: 800 }), { left: 310, top: 668 }, "near the lower edge it goes up");
  assert.deepEqual(cardPlace(row(300, 2), 120, { width: 1280, height: 800 }), { left: 310, top: 8 });
  // No room beside: under the row, or over it.
  assert.deepEqual(cardPlace(row(300, 200), 120, { width: 480, height: 800 }), { left: 212, top: 236 });
  assert.deepEqual(cardPlace(row(300, 700), 120, { width: 480, height: 800 }), { left: 212, top: 576 });
  for (let width = 480; width <= 1400; width += 7) {
    for (const right of [240, 304, 440]) {
      for (let top = 40; top < 560; top += 13) {
        const at = cardPlace(row(right, top), 160, { width, height: 600 });
        const what = `${width} wide, a row to ${right} at ${top}: ${at.left}, ${at.top}`;
        assert.ok(at.left >= 0 && at.left + 260 <= width && at.top >= 0 && at.top + 160 <= 600, what);
        assert.ok(at.left >= right || at.top >= top + 32 || at.top + 160 <= top, `never on its row: ${what}`);
      }
    }
  }
});

// ROW is how high a row is drawn, LIST how wide, and CARD how high a card is.
const ROW = 32;
const LIST = 300;
const TOP = 100;

interface Clock {
  now: number;
  // first is where the first row's top is.
  first: number;
  card: number;
  list: { top: number; bottom: number };
  focusVisible: boolean;
  tick: (ms: number) => Promise<void>;
}

const cards = () => byClass(document.body as unknown as FakeElement, "row-card");

// laidOut draws the page with its rows one under the other, on a clock the test
// moves, in a window 800 high.
async function laidOut(t: TestContext, body: (page: Page, clock: Clock) => Promise<void>, { width = 1200, core = new Core() } = {}): Promise<void> {
  const clock: Clock = {
    now: 10_000,
    first: TOP,
    card: 120,
    list: { top: 0, bottom: 800 },
    focusVisible: true,
    tick: async (ms) => {
      clock.now += ms;
      await act(async () => t.mock.timers.tick(ms));
    },
  };
  const proto = FakeElement.prototype as unknown as { getBoundingClientRect?: (this: FakeElement) => unknown; matches?: (s: string) => boolean };
  await withPage({ width, core }, async (page) => {
    t.mock.method(performance, "now", () => clock.now);
    t.mock.timers.enable({ apis: ["setTimeout"] });
    Reflect.set(window, "innerHeight", 800);
    Object.defineProperty(proto, "parentElement", {
      configurable: true,
      get(this: FakeElement) {
        return this.parentNode instanceof FakeElement ? this.parentNode : null;
      },
    });
    proto.matches = (s) => s === ":focus-visible" && clock.focusVisible;
    proto.getBoundingClientRect = function () {
      const boxed = (left: number, top: number, w: number, h: number) => ({ left, top, right: left + w, bottom: top + h, width: w, height: h });
      if (this.hasClass("row-card")) {
        const style = Reflect.get(this, "style") as { left?: string; top?: string };
        return boxed(Number.parseFloat(style.left ?? "0"), Number.parseFloat(style.top ?? "0"), 260, clock.card);
      }
      if (this.hasClass("rail-scroll")) {
        return boxed(0, clock.list.top, LIST, clock.list.bottom - clock.list.top);
      }
      const at = byClass(page.side, "task").findIndex((e) => e === this);
      return at < 0 ? boxed(0, 0, 0, 0) : boxed(0, clock.first + at * ROW, LIST, ROW);
    };
    try {
      await body(page, clock);
    } finally {
      delete proto.getBoundingClientRect;
      delete proto.matches;
      Reflect.deleteProperty(proto, "parentElement");
      Reflect.deleteProperty(window, "innerHeight");
      t.mock.timers.reset();
    }
  });
}

// send dispatches and lets React finish, with the timers standing still.
async function send(el: FakeElement, type: string, init: Record<string, unknown> = {}): Promise<FakeEvent> {
  const event = new FakeEvent(type, init);
  for (const name of ["pointerType", "relatedTarget"]) {
    if (init[name] !== undefined) {
      Reflect.set(event, name, init[name]);
    }
  }
  await act(async () => {
    el.dispatchEvent(event);
  });
  return event;
}

const enter = (el: FakeElement, pointerType = "mouse") => send(el, "pointerover", { pointerType });
const leave = (el: FakeElement) => send(el, "pointerout", { pointerType: "mouse" });
const focus = async (el: FakeElement) => {
  el.focus();
  await send(el, "focusin");
};
const key = (el: FakeElement, name: string, init = {}) => send(el, "keydown", { key: name, ...init });

// press is a whole press by mouse at a place, on an element. It answers whether
// it was let through.
async function press(el: FakeElement, x: number, y: number, now: number): Promise<boolean> {
  const at = { clientX: x, clientY: y, timeStamp: now, detail: 1 };
  await send(el, "pointerdown", at);
  await send(el, "mousedown", at);
  return !(await send(el, "click", at)).defaultPrevented;
}

const cardOf = () => {
  const found = cards();
  assert.equal(found.length, 1, "one card");
  return found[0] as FakeElement;
};

test("a card opens after the pointer rested on a row for 500 ms, and goes with it", async (t) => {
  assert.equal(REST_MS, 500);
  await laidOut(t, async (page, clock) => {
    await enter(page.row("one"));
    await clock.tick(499);
    assert.equal(cards().length, 0, "not before");
    await clock.tick(1);
    assert.equal(one(cardOf(), "row-card-name").textContent, "one");
    assert.equal(one(cardOf(), "row-card-state").textContent.trim(), one(page.row("one"), "state-word").textContent.trim(), "the state's word, as on the row");
    assert.ok(byClass(cardOf(), "mark").length === 1, "and its shape");
    await leave(page.row("one"));
    assert.equal(cards().length, 0);
    // A pointer that only passes over a row opens nothing, and neither does a
    // finger.
    await enter(page.row("two"));
    await clock.tick(300);
    await leave(page.row("two"));
    await clock.tick(1000);
    assert.equal(cards().length, 0);
    await enter(page.row("two"), "touch");
    await clock.tick(1000);
    assert.equal(cards().length, 0, "a finger");
    // A press before the time is over is the end of it.
    await enter(page.row("one"));
    await clock.tick(300);
    await press(page.row("one"), 20, 5, clock.now);
    await clock.tick(1000);
    assert.equal(cards().length, 0, "a press on the row meanwhile");
  });
});

test("the card has the shape, the word and the time of its session's wait, and with the connection lost what its row says", async (t) => {
  const core = new Core();
  core.tasks = [task("stopped", "your_turn"), task("later", "your_turn"), task("done", "your_turn")];
  const recorded = new Date(Date.now() - 12.5 * 60_000).toISOString();
  const doc = (armed: boolean, item: object) => ({ status: "ok", armed, reason: "koto", session: "anchor-x", wait: { recorded_at: recorded, activity_hook: "seen", items: [item], ended_at: null }, needs: [] });
  const checks = { kind: "checks", checks: ["build"], met: false };
  const waits: Record<string, object> = { stopped: doc(false, checks), later: doc(true, checks), done: doc(true, { kind: "next-instruction", met: false }) };
  const rest = core.fetch;
  const fetchFn: Fetch = async (input, init) => {
    const m = /^\/api\/tasks\/([^/]+)\/(wait|mode)$/.exec(input);
    return m === null || core.gone ? rest(input, init) : new Response(JSON.stringify(m[2] === "wait" ? waits[m[1] ?? ""] : { status: "not_interactive" }), { status: 200 });
  };
  Reflect.set(core, "fetch", fetchFn);
  await laidOut(
    t,
    async (page) => {
      const reads = async (id: string, word: string, shape: string) => {
        await focus(page.row(id));
        const card = cardOf();
        assert.equal(one(card, "row-card-state").textContent.trim(), word, id);
        assert.equal(byClass(card, shape).length, 1, `${id}: ${shape}`);
        assert.equal(one(page.row(id), "state-word").textContent.trim(), word, `${id}: the row`);
        await send(page.row(id), "focusout");
        return card.textContent;
      };
      assert.ok((await reads("stopped", "Stuck", "mark-stuck")).includes(STUCK_ADVICE));
      assert.ok((await reads("later", "Will resume", "mark-wait")).includes("Goes on by itself when the checks finish."));
      assert.ok((await reads("done", "Replied", "mark-replied")).includes("Replied 12 min ago."), "how long ago is the wait's own time");
      core.gone = true;
      await page.click(one(page.root, "refresh"));
      assert.ok(!(await reads("stopped", "Can't tell", "mark-unknown")).includes(STUCK_ADVICE));
    },
    { core },
  );
});

test("a card opens at once when a row gets the keyboard's focus, and goes when the focus leaves", async (t) => {
  await laidOut(t, async (page, clock) => {
    await focus(page.row("one"));
    assert.equal(cards().length, 1);
    // A pointer that passes over the row and leaves takes nothing away.
    await enter(page.row("one"));
    await leave(page.row("one"));
    assert.equal(cards().length, 1, "the focus still holds it open");
    await send(page.row("one"), "focusout");
    assert.equal(cards().length, 0);
    // The focus a press brings isn't the keyboard's.
    clock.focusVisible = false;
    await focus(page.row("two"));
    assert.equal(cards().length, 0);
  });
});

const placeOf = (card: FakeElement) => {
  const { left, top } = Reflect.get(card, "style") as { left: string; top: string };
  return [left, top];
};
const indexOf = (page: Page, id: string) => byClass(page.side, "task").findIndex((e) => e === page.row(id));

test("the card is drawn outside the list, moves no row, and is placed beside its row", async (t) => {
  // Out of the page's flow, it can move nothing, and it's as wide as its place
  // is worked out for.
  const own = readStylesheet(readFileSync("src/styles.css", "utf8"), "src/styles.css").flatMap((n) => (n.type === "rule" && n.selectors.includes(".row-card") ? n.declarations : []));
  const value = (property: string) => own.filter((d) => d.property === property).map((d) => d.value);
  assert.deepEqual([value("position"), value("width"), value("box-sizing")], [["fixed"], ["260px"], ["border-box"]]);
  await laidOut(t, async (page) => {
    await focus(page.row("two"));
    const card = cardOf();
    assert.ok(byClass(page.root, "row-card").length === 0, "outside the page's own parts, so nothing cuts it off");
    assert.deepEqual(placeOf(card), [`${LIST + 10}px`, `${TOP + indexOf(page, "two") * ROW - 6}px`]);
  });
});

test("the card stays inside the window it's in: with the list laid over at 480, and when the window gets lower", async (t) => {
  await laidOut(
    t,
    async (page) => {
      await page.send(page.fold, new FakeEvent("click"));
      assert.equal(page.left, "over");
      await focus(page.row("one"));
      assert.deepEqual(placeOf(cardOf()), [`${480 - 260 - 8}px`, `${TOP + indexOf(page, "one") * ROW + ROW + 4}px`]);
    },
    { width: 480 },
  );
  await laidOut(t, async (page) => {
    await focus(page.row("one"));
    Reflect.set(window, "innerHeight", 200);
    await page.resize(1200);
    assert.deepEqual(placeOf(cardOf()), [`${LIST + 10}px`, `${200 - 120 - 12}px`]);
  });
});

test("a screen reader has the card's sentences once, as the row's description, and no row has a title", async (t) => {
  await laidOut(t, async (page) => {
    const row = page.row("one");
    await focus(row);
    const card = cardOf();
    assert.equal(card.getAttribute("aria-hidden"), "true");
    const said = row.getAttribute("aria-description") ?? "";
    assert.match(said, / days ago\.$/, "its times in full");
    assert.ok(card.textContent.endsWith(said.replace(/ days ago\.$/, " d ago.")), said);
    const titled = [row, ...elements(row)].filter((e) => e.hasAttribute("title"));
    assert.equal(titled.length, 0, "a title on the row or in it");
    assert.equal(row.getAttribute("aria-describedby"), null);
  });
});

test("Escape closes the card alone, leaves the focus on the row, and held down closes nothing more", async (t) => {
  await laidOut(
    t,
    async (page) => {
      // The list lies over the main area, so there's a second thing to close.
      await page.send(page.fold, new FakeEvent("click"));
      assert.equal(page.left, "over");
      const row = page.row("one");
      await focus(row);
      assert.equal(cards().length, 1);
      const first = await key(row, "Escape");
      assert.ok(first.defaultPrevented);
      assert.equal(cards().length, 0);
      assert.equal(page.left, "over", "the list stays");
      same(page.focused, row, "the focus stays on the row");
      const held = await key(row, "Escape", { repeat: true });
      assert.equal(page.left, "over", "held down");
      assert.ok(held.defaultPrevented, "and nothing else on the page or in the browser has it");
      await key(row, "Escape");
      assert.equal(page.left, "bar", "the next press is the list's");
    },
    { width: 480 },
  );
});

test("Escape closes a card the pointer opened too, and only that", async (t) => {
  await laidOut(t, async (page, clock) => {
    await page.click(page.row("two"));
    await enter(page.row("one"));
    await clock.tick(REST_MS);
    assert.equal(cards().length, 1);
    assert.ok((await key(page.root, "Escape")).defaultPrevented);
    assert.equal(cards().length, 0);
    assert.equal(page.view, "conversation", "the session stays");
    await key(page.root, "Escape");
    assert.equal(page.view, "overview", "the next press goes home");
  });
});

test("any press closes the card, and one elsewhere does what it's for", async (t) => {
  await laidOut(t, async (page, clock) => {
    await focus(page.row("one"));
    assert.ok(await press(page.row("two"), 20, TOP + ROW + 5, clock.now), "a press on another row");
    assert.equal(cards().length, 0);
    assert.ok(page.row("two").hasClass("selected"), "opens it");
    // A press by key too: Enter on the row itself.
    await focus(page.row("one"));
    assert.equal(cards().length, 1);
    await key(page.row("one"), "Shift");
    assert.equal(cards().length, 1, "a key that presses nothing");
    await key(page.row("one"), "Enter");
    assert.equal(cards().length, 0);
    assert.ok(!(await send(page.row("one"), "click", { detail: 0 })).defaultPrevented, "a click that a key made");
    assert.ok(page.row("one").hasClass("selected"));
  });
});

// under is what lies beneath the card in these tests: the fold button stands in
// for it, since a press on it shows.
test("a press on the card does nothing to what lies under it, however long it's held", async (t) => {
  await laidOut(t, async (page, clock) => {
    await focus(page.row("one"));
    const card = cardOf();
    const at = { clientX: LIST + 20, clientY: TOP + 10, detail: 1 };
    assert.ok((await send(card, "pointerdown", { ...at, timeStamp: clock.now })).defaultPrevented);
    assert.equal(cards().length, 0, "the card goes");
    assert.ok((await send(page.fold, "mousedown", { ...at, timeStamp: clock.now })).defaultPrevented);
    // The button comes up after the place is free again: still the same press,
    // also with a key struck meanwhile.
    clock.now += SETTLE_MS + 200;
    await key(page.row("one"), "Shift");
    assert.ok((await send(page.fold, "click", { ...at, timeStamp: clock.now })).defaultPrevented);
    assert.equal(page.left, "list");
    assert.ok(await press(page.fold, at.clientX, at.clientY, clock.now), "and the next press counts");
    assert.equal(page.left, "bar");
  });
});

// point has the pointer at a place, over an element.
const point = (el: FakeElement, x: number, y: number) => send(el, "pointermove", { pointerType: "mouse", clientX: x, clientY: y });

test("a second press where a card was pressed does nothing, by mouse or finger", async (t) => {
  for (const pointerType of ["mouse", "touch"]) {
    await laidOut(t, async (page, clock) => {
      await focus(page.row("one"));
      const at = { clientX: LIST + 20, clientY: TOP + 10, detail: 1, pointerType };
      await send(cardOf(), "pointerdown", { ...at, timeStamp: clock.now });
      assert.equal(cards().length, 0, "the card goes");
      await send(page.fold, "pointerup", { ...at, timeStamp: clock.now + 60 });
      await send(page.fold, "click", { ...at, timeStamp: clock.now + 60 });
      assert.ok(!(await press(page.fold, at.clientX, at.clientY, clock.now + 250)), pointerType);
      assert.equal(page.left, "list");
    });
  }
});

// corner is the card's upper left corner in the window.
const corner = () => (cardOf() as unknown as { getBoundingClientRect: () => { left: number; top: number } }).getBoundingClientRect();

// jump takes the pointer from a row straight to a place, in one step, as a fast
// mouse does: the page draws only after it's there.
async function jump(from: FakeElement, to: FakeElement, x: number, y: number): Promise<void> {
  await act(async () => {
    for (const [el, type] of [[from, "pointerout"], [to, "pointerover"], [to, "pointermove"]] as const) {
      const event = new FakeEvent(type, { clientX: x, clientY: y });
      Reflect.set(event, "pointerType", "mouse");
      el.dispatchEvent(event);
    }
  });
}

test("a pointer that leaves the row straight into the card's place can press there at once", async (t) => {
  await laidOut(t, async (page, clock) => {
    await enter(page.row("one"));
    await clock.tick(REST_MS);
    const [x, y] = [LIST + 20, TOP + 10];
    const { left, top } = corner();
    assert.ok(x > left && y > top, "it's the card's place");
    await jump(page.row("one"), page.fold, x, y);
    assert.equal(cards().length, 0, "the card went with the row");
    assert.ok(await press(page.fold, x, y, clock.now), "the first press");
    assert.equal(page.left, "bar");
  });
});

test("a card's place still waits after the pointer left another row, or the row of a card the keyboard opened", async (t) => {
  const inside: [number, number] = [LIST + 20, TOP + 10];
  await laidOut(t, async (page, clock) => {
    await enter(page.row("two"));
    await clock.tick(REST_MS);
    await leave(page.row("two"));
    assert.equal(cards().length, 0, "the first card went with the pointer");
    await focus(page.row("one"));
    await point(cardOf(), ...inside);
    await key(page.row("one"), "Escape");
    assert.ok(!(await press(page.fold, ...inside, clock.now + 1)), "a second card");
  });
  await laidOut(t, async (page, clock) => {
    await focus(page.row("one"));
    await enter(page.row("one"));
    await leave(page.row("one"));
    await point(cardOf(), ...inside);
    await key(page.row("one"), "Escape");
    assert.ok(!(await press(page.fold, ...inside, clock.now + 1)), "the keyboard's card");
  });
});

test("a finger that was lifted is no longer in a card's place", async (t) => {
  await laidOut(t, async (page, clock) => {
    const at = { clientX: LIST + 20, clientY: TOP + 10, detail: 1, pointerType: "touch" };
    await send(page.root, "pointerdown", { ...at, timeStamp: clock.now });
    await send(page.root, "pointerup", { ...at, timeStamp: clock.now });
    await focus(page.row("one"));
    await key(page.row("one"), "Escape");
    assert.ok(await press(page.fold, at.clientX, at.clientY, clock.now + 1));
    assert.equal(page.left, "bar");
  });
});

test("the message box gets the focus with the first press after a row whose card lay over it was pressed", async (t) => {
  await laidOut(t, async (page, clock) => {
    await enter(page.row("two"));
    await clock.tick(REST_MS);
    const { left, top } = corner();
    assert.ok(left > LIST && top > 0, "the card is beside the list");
    assert.ok(await press(page.row("two"), 20, TOP + ROW + 5, clock.now), "the row opens its session");
    assert.equal(cards().length, 0);
    const box = elements(page.root).find((e) => e.localName === "textarea");
    assert.ok(box !== undefined, "the message box is there");
    const at = { clientX: left + 20, clientY: top + 20, detail: 1, timeStamp: clock.now + 200 };
    await jump(page.row("two"), box, at.clientX, at.clientY);
    await send(box, "pointerdown", at);
    // The browser gives the focus on mousedown, unless it's stopped.
    if (!(await send(box, "mousedown", at)).defaultPrevented) {
      box.focus();
    }
    same(page.focused, box, "it has the focus");
  });
});

test("a card that goes, moves or gets smaller away from the pointer leaves no wait", async (t) => {
  await laidOut(t, async (page, clock) => {
    const inside: [number, number] = [LIST + 20, TOP + 100];
    await point(page.fold, LIST + 20, TOP + 500);
    await focus(page.row("one"));
    clock.card = 40;
    await act(async () => document.dispatchEvent(new FakeEvent("scroll") as unknown as Event));
    assert.ok(await press(page.fold, ...inside, clock.now + 1), "the part it gave up");
    assert.equal(page.left, "bar");
  });
  await laidOut(t, async (page, clock) => {
    await point(page.fold, LIST + 20, TOP + 500);
    await focus(page.row("one"));
    await key(page.row("one"), "Escape");
    assert.ok(await press(page.fold, LIST + 20, TOP + 10, clock.now + 1), "gone with Escape");
    assert.equal(page.left, "bar");
  });
});

test("for 700 ms after a card went from under the pointer, its place takes no press, and other places do", async (t) => {
  assert.equal(SETTLE_MS, 700);
  await laidOut(t, async (page, clock) => {
    const inside: [number, number] = [LIST + 20, TOP + 10];
    await focus(page.row("one"));
    await point(cardOf(), ...inside);
    await key(page.row("one"), "Escape");
    assert.equal(cards().length, 0);
    assert.ok(!(await press(page.fold, ...inside, clock.now + 699)), "at 699 ms");
    assert.equal(page.left, "list");
    for (const type of ["dblclick", "auxclick", "contextmenu"]) {
      const at = { clientX: inside[0], clientY: inside[1], timeStamp: clock.now + 699, detail: 1 };
      assert.ok((await send(page.fold, type, at)).defaultPrevented, `${type} at 699 ms`);
    }
    assert.ok(await press(page.row("two"), 20, TOP + ROW + 5, clock.now + 699), "a press beside the place");
    assert.ok(page.row("two").hasClass("selected"));
    assert.ok(await press(page.fold, ...inside, clock.now + 700), "at 700 ms");
    assert.equal(page.left, "bar");
  });
});

test("a key presses a button in the place a card left at once", async (t) => {
  await laidOut(t, async (page, clock) => {
    await focus(page.row("one"));
    await point(cardOf(), LIST + 20, TOP + 10);
    await key(page.row("one"), "Escape");
    // The browser gives a click that a key made the button's own place.
    const click = await send(page.fold, "click", { clientX: LIST + 20, clientY: TOP + 10, timeStamp: clock.now + 1, detail: 0 });
    assert.ok(!click.defaultPrevented);
    assert.equal(page.left, "bar");
  });
});

test("a card that moves or gets smaller under the pointer leaves a place that takes no press", async (t) => {
  await laidOut(t, async (page, clock) => {
    // Smaller: the lower part it gave up.
    await focus(page.row("one"));
    const lower: [number, number] = [LIST + 20, TOP + 100];
    await point(cardOf(), ...lower);
    clock.card = 40;
    await act(async () => document.dispatchEvent(new FakeEvent("scroll") as unknown as Event));
    assert.equal(cards().length, 1);
    assert.ok(!(await press(page.fold, ...lower, clock.now + 100)), "the part it gave up");
    clock.now += 2000;
    // Moved: it's still there, beside its row, which the list scrolled down.
    clock.card = 120;
    await focus(page.row("one"));
    const was = placeOf(cardOf());
    clock.first += 300;
    await act(async () => document.dispatchEvent(new FakeEvent("scroll") as unknown as Event));
    assert.notDeepEqual(placeOf(cardOf()), was, "the same card, elsewhere");
    assert.ok(!(await press(page.fold, ...lower, clock.now + 699)), "the place it left");
    assert.equal(page.left, "list");
    assert.ok(await press(page.fold, ...lower, clock.now + 700));
    assert.equal(page.left, "bar");
  });
});

test("a card goes with its row: scrolled out of sight, or gone from the list", async (t) => {
  await laidOut(t, async (page, clock) => {
    await focus(page.row("one"));
    clock.list = { top: 600, bottom: 800 };
    await act(async () => document.dispatchEvent(new FakeEvent("scroll") as unknown as Event));
    assert.equal(cards().length, 0, "scrolled out of sight");
    clock.list = { top: 0, bottom: 800 };
    await act(async () => document.dispatchEvent(new FakeEvent("scroll") as unknown as Event));
    await focus(page.row("two"));
    assert.equal(cards().length, 1);
    // Folding the list hides the row; the press on the button closes the card.
    await press(page.fold, 5, 5, clock.now);
    assert.equal(page.left, "bar");
    assert.equal(cards().length, 0);
    assert.ok(!shown(page.row("two")));
  });
});

test("a session that leaves the list before its card opens has none, and leaves the next Escape alone", async (t) => {
  const core = new Core();
  await laidOut(
    t,
    async (page, clock) => {
      const all = core.tasks;
      await page.click(page.row("two"));
      await enter(page.row("one"));
      core.tasks = all.filter((one) => one.id !== "one");
      await page.click(one(page.root, "refresh"));
      await clock.tick(REST_MS);
      await key(page.root, "Escape");
      assert.equal(page.view, "overview", "Escape goes home, as with no card");
      core.tasks = all;
      await page.click(one(page.root, "refresh"));
      assert.equal(byClass(page.side, "task").length, all.length, "the row is back");
      assert.equal(cards().length, 0, "with no card, since no pointer is on it");
    },
    { core },
  );
});

test("a session that leaves the list takes its card along, and comes back without it", async (t) => {
  const core = new Core();
  await laidOut(
    t,
    async (page) => {
      const refresh = () => page.click(one(page.root, "refresh"));
      const all = core.tasks;
      await focus(page.row("one"));
      assert.equal(cards().length, 1);
      core.tasks = all.filter((one) => one.id !== "one");
      await refresh();
      assert.equal(byClass(page.side, "task").length, all.length - 1, "the row went");
      assert.equal(cards().length, 0, "with its card");
      core.tasks = all;
      await refresh();
      assert.equal(byClass(page.side, "task").length, all.length, "the row is back");
      assert.equal(cards().length, 0, "without a card");
    },
    { core },
  );
});
