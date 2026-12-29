// A card in a low window, where the conversation scrolls as one with the message
// box.
import { strict as assert } from "node:assert";
import { test } from "node:test";
import type { Card } from "../src/types";
import { ACROSS, AT_ONCE, BUTTONS, card, dom, FakeCore, LATER, messages, Page, type Point, question, roomLeft, twoWait, VIEW_HEIGHT, withFocus, withPage } from "./misclick";

// On a low window the conversation scrolls as one. LOW_VIEW is such a window's height.
const LOW_VIEW = 320;

// low opens a conversation in a low window, by pixels further down than its newest
// end, or at the message box.
async function low(page: Page, by: number | "box"): Promise<void> {
  Object.assign(page.layout, { low: true, view: LOW_VIEW });
  await page.select("alpha");
  await (by === "box" ? page.turned(9999) : page.scrollTo(by));
  page.now += LATER;
}

const messageField = (page: Page) => page.all((e) => e.getAttribute("id") === "message-text", "message text field");

// Each thing that can move a waiting card there, by itself.
const CHANGES: [string, (core: FakeCore) => void, (core: FakeCore, page: Page) => void | Promise<void>][] = [
  ["a request coming", (core) => core.cards.clear(), (core) => void core.cards.set("alpha", card("r2", 3))],
  ["a request's text getting longer", () => {}, (core) => void core.cards.set("alpha", card("r1", 7))],
  ["messages coming", () => {}, (core) => void core.items.set("alpha", messages(15))],
  ["a question under the request going", (core) => void core.questions.set("alpha", question(5)), (core) => void core.questions.delete("alpha")],
];

for (const [what, before, change] of CHANGES) {
  for (const by of [0, -30, "box"] as const) {
    const where = by === "box" ? "at the message box" : by === 0 ? "at the end" : "scrolled up";
    test(`on a low window ${where}, ${what} with the pointer anywhere: a press without moving it answers only a button it was on already`, async (t) => {
      let shown = 0;
      for (const [i, name] of BUTTONS.entries()) {
        for (let y = 6 + 23 * i; y < LOW_VIEW; y += 46) {
          const core = twoWait();
          core.questions.clear();
          core.cards.set("alpha", card("r1", 3));
          before(core);
          await withPage(t, core, async (page) => {
            await low(page, by);
            const at = { x: ACROSS[name], y };
            await page.point(at);
            const on = page.layout.hit(at.x, at.y);
            const box = () => page.layout.rect(page.all((e) => e.hasClass("conversation-foot"), "the message box")).top;
            const stood = box();
            await change(core, page);
            await page.refresh();
            await page.frame();
            const says = `${name}, the pointer at ${y}`;
            if (by === "box") {
              assert.equal(box(), stood, `the box stays: ${says}`);
            }
            const card = page.button(name);
            const inView = page.layout.rect(card);
            shown += inView.bottom > 0 && inView.top < page.layout.seen ? 1 : 0;
            for (const later of [AT_ONCE, LATER]) {
              page.now += later;
              await page.clickAt(at);
              if (!BUTTONS.some((own) => own === on.textContent)) {
                assert.deepEqual(core.answers, [], `${later} ms later: ${says}`);
              }
            }
          });
        }
      }
      // One that comes while the person is scrolled up, or at the box, may be out of view.
      if (by === 0) {
        assert.ok(shown > 0, "the card shows");
      }
    });
  }
}

// A window gets low as it's made lower, and stops being low as it's made wider, with
// its height as it was.
for (const [getting, from, to] of [
  ["getting low", { low: false, view: VIEW_HEIGHT }, { low: true, view: LOW_VIEW }],
  ["no longer low", { low: true, view: 630 }, { low: false, view: 630 }],
] as const) {
  for (const typing of [false, true]) {
    for (const name of BUTTONS) {
      test(`on a window ${getting}, ${typing ? "typing, " : ""}the pointer where ${name} comes: a press there answers nothing, and one on the button does`, async (t) => {
        withFocus(t);
        // Where the button comes with the pointer out of the way.
        let at: Point = { x: ACROSS[name], y: 0 };
        for (const pointed of [false, true]) {
          const core = twoWait();
          core.questions.clear();
          core.cards.set("alpha", card("r1", 3));
          await withPage(t, core, async (page) => {
            Object.assign(page.layout, from);
            await page.select("alpha");
            if (typing) {
              await page.turned(9999);
              messageField(page).focus();
            }
            page.now += LATER;
            if (pointed) {
              await page.point(at);
              assert.ok(page.layout.hit(at.x, at.y) !== page.button(name), `${name} isn't there yet`);
            }
            Object.assign(page.layout, to);
            await page.refresh();
            await page.frame();
            const r = page.layout.rect(page.button(name));
            if (!pointed) {
              at = { x: ACROSS[name], y: (r.top + r.bottom) / 2 };
              assert.ok(page.layout.hit(at.x, at.y) === page.button(name), `${name} comes into view, at ${at.y}`);
              return;
            }
            assert.ok(roomLeft(page) > 0 && (r.bottom < at.y || r.top > at.y), "the button keeps clear of the pointer");
            for (const later of [AT_ONCE, LATER]) {
              page.now += later;
              await page.clickAt(at);
              assert.deepEqual(core.answers, [], `${later} ms later`);
            }
            page.now += LATER;
            await page.clickAt(page.middle(page.button(name), ACROSS[name]));
            assert.equal(core.answers.length, 1, "a press on the button answers");
          });
        }
      });
    }
  }
}

for (const name of BUTTONS) {
  test(`on a low window a request that comes while the person types, with the pointer where ${name} would come: the field stays, a press there answers nothing, and one on the button does`, async (t) => {
    withFocus(t);
    const core = twoWait();
    core.questions.clear();
    const request = core.cards.get("alpha") as Card;
    // Where the button comes with the pointer out of the way.
    let at: Point = { x: ACROSS[name], y: 0 };
    for (const pointed of [false, true]) {
      core.cards.clear();
      await withPage(t, core, async (page) => {
        await low(page, "box");
        messageField(page).focus();
        const top = page.layout.rect(messageField(page)).top;
        if (pointed) {
          await page.point(at);
        }
        core.cards.set("alpha", request);
        await page.refresh();
        assert.equal(page.layout.rect(messageField(page)).top, top, "the field stays");
        assert.ok(dom.document.activeElement === messageField(page), "and keeps the focus");
        const r = page.layout.rect(page.button(name));
        if (!pointed) {
          at = { x: ACROSS[name], y: (r.top + r.bottom) / 2 };
          assert.ok(at.y > 0, `${name} comes into view, at ${at.y}`);
          return;
        }
        assert.ok(roomLeft(page) > 0 && r.bottom < at.y, "the button went up, clear of the pointer");
        for (const later of [AT_ONCE, LATER]) {
          page.now += later;
          await page.clickAt(at);
        }
        assert.deepEqual(core.answers, []);
        await page.scrollTo(0);
        page.now += LATER;
        await page.clickAt(page.middle(page.button(name), ACROSS[name]));
        assert.equal(core.answers.length, 1, "a press on the button answers");
      });
    }
  });

  test(`on a low window with ${name} under the strip, a question under the request going: the strip stays, and a press on it answers nothing`, async (t) => {
    const core = twoWait();
    await withPage(t, core, async (page) => {
      // Something under the cards, so the request stays where it is as the question goes.
      page.layout.under = 60;
      await low(page, 0);
      await page.turned(page.layout.rect(page.button(name)).bottom - (LOW_VIEW - 2));
      page.now += LATER;
      const at = { x: ACROSS[name], y: LOW_VIEW - 15 };
      assert.ok(page.layout.hit(at.x, at.y).hasClass("to-newest"), "the pointer rests on the strip");
      await page.point(at);
      const stood = page.layout.rect(page.button(name)).top;
      core.questions.delete("alpha");
      await page.refresh();
      assert.ok(page.layout.hit(at.x, at.y).hasClass("to-newest"), "it's still there");
      assert.equal(page.layout.rect(page.button(name)).top, stood, "and the button stays under it");
      page.now += AT_ONCE;
      await page.clickAt(at);
      page.now += LATER;
      await page.clickAt(at);
      assert.deepEqual(core.answers, []);
    });
  });
}
