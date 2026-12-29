// A card that moves with a key or a mouse button still down: where the focus is
// afterwards, and which later click answers.
import { strict as assert } from "node:assert";
import { test } from "node:test";
import { act } from "react";
import { FakeEvent } from "./dom";
import { ACROSS, BUTTONS, dom, LATER, movingCard, settle, shift, withFocus } from "./misclick";

for (const name of BUTTONS) {
  for (const view of ["conversation", "Waiting screen"]) {
    const { settled } = movingCard(name, view);

    // The clicks here say what a browser says: below zero for a key's own.
    test(`Enter or Space held down since before the focus came to ${name} in the ${view}, with clicks that say a key made them, answers nothing`, async (t) => {
      for (const key of ["Enter", " "]) {
        await settled(t, 15, async (page, core) => {
          const el = page.button(name);
          for (let i = 0; i < 3; i++) {
            page.now += 40;
            const down = new FakeEvent("keydown", { timeStamp: page.now, key });
            Reflect.set(down, "repeat", true);
            await act(async () => {
              el.dispatchEvent(down);
            });
            if (key === "Enter") {
              await page.send(el, ["click"], { key });
            }
          }
          await page.send(el, key === "Enter" ? ["keyup"] : ["keyup", "click"], { key });
          assert.deepEqual(core.answers, [], `"${key}"`);
        });
      }
    });

    test(`a space held as a card moves in the ${view}, with Enter pressed too early and dropped: ${name} drops the space too`, async (t) => {
      await settled(t, 15, async (page, core) => {
        const el = page.button(name);
        await page.keydown(el, " ");
        await page.resize(1);
        await page.send(el, ["keydown", "click", "keyup"], { key: "Enter" });
        page.now += LATER;
        await page.send(el, ["keyup", "click"], { key: " " });
        assert.deepEqual(core.answers, []);
      });
    });

    test(`a mouse press held as a card moved in the ${view}: a click on ${name} by the page's script answers`, async (t) => {
      await settled(t, 15, async (page, core) => {
        const el = page.button(name);
        await page.down(page.middle(el, ACROSS[name]));
        await page.resize(1);
        page.now += LATER;
        await page.send(el, ["click"], { pointerId: -1 });
        assert.equal(core.answers.length, 1);
      });
    });

    test(`a tap just too early on a card in the ${view} that makes no click, before the card moves again: a later click on ${name} that doesn't say what made it answers`, async (t) => {
      await settled(t, 15, async (page, core) => {
        const el = page.button(name);
        await page.resize(1);
        await page.send(el, ["pointerdown", "pointercancel"], { pointerId: 5 });
        await page.resize(2);
        page.now += LATER;
        await page.press(el);
        assert.equal(core.answers.length, 1);
      });
    });

    test(`a mouse held on ${name} in the ${view}, then a key pressed on the card: the focus stays there as the card moves`, async (t) => {
      withFocus(t);
      await settled(t, 15, async (page) => {
        dom.document.activeElement = dom.document.createElement("textarea");
        const el = page.button(name);
        await page.down(page.middle(el, ACROSS[name]));
        await shift(page);
        await page.resize(1);
        assert.ok(dom.document.activeElement === el);
      });
    });

    // A script's click comes with no press before it.
    test(`a press that ended before a card moves in the ${view}: once another ends off the card, a click on ${name} that no press made answers`, async (t) => {
      await settled(t, 15, async (page, core) => {
        const el = page.button(name);
        await page.resize(1);
        // Too early, so it answers nothing.
        await page.up(await page.down(page.middle(el, ACROSS[name])));
        assert.deepEqual(core.answers, []);
        await page.resize(2);
        page.now += LATER;
        await page.send(dom.document.body, ["pointerdown", "pointerup", "click"], {});
        await page.press(el);
        assert.equal(core.answers.length, 1);
      });
    });

    test(`a key held as a card moves in the ${view}: ${name} drops it, keeps the focus and takes the next`, async (t) => {
      withFocus(t);
      await settled(t, 15, async (page, core) => {
        const el = page.button(name);
        el.focus();
        const send = async (types: string[]) => {
          await act(async () => {
            for (const type of types) {
              el.dispatchEvent(new FakeEvent(type, { timeStamp: page.now, key: " " }));
            }
          });
          await settle();
        };
        await send(["keydown"]);
        await page.resize(1);
        page.now += LATER;
        await send(["keyup", "click"]);
        assert.deepEqual(core.answers, [], "moved while the key was down");
        assert.ok(dom.document.activeElement === el, "the focus stays");
        await send(["keydown", "keyup", "click"]);
        assert.equal(core.answers.length, 1, "the next key press answers");
      });
    });

    for (const [what, types, init] of [
      ["a press the browser cancelled", ["pointerdown", "pointercancel"], {}],
      ["a key let go of", ["keydown", "keyup"], { key: "Shift" }],
    ] as const) {
      test(`${what} before a card moves in the ${view}: ${name} takes a later click that has no press of its own`, async (t) => {
        await settled(t, 15, async (page, core) => {
          const el = page.button(name);
          await page.send(el, [...types], init);
          await page.resize(1);
          page.now += LATER;
          // As a script clicks.
          await page.press(el);
          assert.equal(core.answers.length, 1);
        });
      });
    }

    test(`a press dropped as a card moves in the ${view} drops no more than itself: ${name} takes a later click that has no press of its own`, async (t) => {
      await settled(t, 15, async (page, core) => {
        await page.resize(1);
        const el = page.button(name);
        await page.up(await page.down(page.middle(el, ACROSS[name])));
        assert.deepEqual(core.answers, [], "the press comes too early");
        page.now += LATER;
        await page.press(el);
        assert.equal(core.answers.length, 1);
      });
    });

    test(`a card in the ${view} that moves by less than a pixel: ${name} takes a click at once, and none after a move of two`, async (t) => {
      for (const [lines, answers] of [
        [0.04, 1],
        [0.1, 0],
      ] as const) {
        await settled(t, 15, async (page, core) => {
          await page.resize(lines);
          await page.clickAt(page.middle(page.button(name), ACROSS[name]));
          assert.equal(core.answers.length, answers, `moved by ${20 * lines} pixels`);
        });
      }
    });

    test(`a mouse press on ${name} as a card moves in the ${view}: focus that was there before, or has gone elsewhere since, stays`, async (t) => {
      withFocus(t);
      await settled(t, 15, async (page, core) => {
        const el = page.button(name);
        el.focus();
        await page.down(page.middle(el, ACROSS[name]));
        await page.resize(1);
        assert.ok(dom.document.activeElement === el, "it was on the button already");
        page.now += LATER;
        await page.up(el);
        dom.document.activeElement = dom.document.createElement("textarea");
        await page.down(page.middle(el, ACROSS[name]));
        const elsewhere = dom.document.createElement("textarea");
        elsewhere.focus();
        await page.resize(2);
        assert.ok(dom.document.activeElement === elsewhere, "it has gone elsewhere");
        page.now += LATER;
        await page.up(el);
        assert.deepEqual(core.answers, []);
      });
    });

    test(`a mouse press on ${name} as a card moves in the ${view}: the focus goes back to a one-line field, and the page isn't scrolled to it`, async (t) => {
      withFocus(t);
      await settled(t, 15, async (page) => {
        const field = dom.document.createElement("input");
        let how: FocusOptions | undefined;
        Reflect.set(field, "focus", (options?: FocusOptions) => {
          how = options;
          dom.document.activeElement = field;
        });
        dom.document.activeElement = field;
        await page.down(page.middle(page.button(name), ACROSS[name]));
        await page.resize(1);
        assert.ok(dom.document.activeElement === field, "the focus goes back");
        assert.equal(how?.preventScroll, true);
      });
    });

    test(`a card that moves in the ${view} as Tab, still down, brings the focus to ${name}: it stays`, async (t) => {
      withFocus(t);
      await settled(t, 15, async (page) => {
        const other = page.button(name === "Deny" ? "Allow once" : "Deny");
        other.focus();
        await page.keydown(other, "Tab");
        const el = page.button(name);
        el.focus();
        await page.resize(1);
        assert.ok(dom.document.activeElement === el);
      });
    });

    test(`a card that moves in the ${view} after a finger lifts from ${name}, before the tap's click: it's dropped and moves no focus`, async (t) => {
      await settled(t, 15, async (page, core) => {
        const el = page.button(name);
        await page.send(el, ["pointerdown", "pointerup"], {});
        await page.resize(1);
        const down = new FakeEvent("mousedown", { timeStamp: page.now });
        await act(async () => {
          el.dispatchEvent(down);
        });
        assert.ok(down.defaultPrevented, "the focus stays where it was");
        await page.press(el);
        assert.deepEqual(core.answers, []);
      });
    });

    test(`another key let go of in mid-press, before a card moves in the ${view}: ${name} still drops the press`, async (t) => {
      withFocus(t);
      await settled(t, 15, async (page, core) => {
        const field = dom.document.createElement("textarea");
        const el = page.button(name);
        const send = async (types: string[], key: string) => {
          await act(async () => {
            for (const type of types) {
              el.dispatchEvent(new FakeEvent(type, { timeStamp: page.now, key }));
            }
          });
          await settle();
        };
        dom.document.activeElement = field;
        await page.down(page.middle(el, ACROSS[name]));
        assert.ok(dom.document.activeElement === el, "the press brings the focus");
        await send(["keyup"], "Shift");
        await page.resize(1);
        assert.ok(dom.document.activeElement === field, "the focus goes back to the field");
        await page.up(el);
        assert.deepEqual(core.answers, [], "a mouse press");
        page.now += LATER;
        el.focus();
        await send(["keydown"], " ");
        await send(["keyup"], "Shift");
        await page.resize(2);
        await send(["keyup", "click"], " ");
        assert.deepEqual(core.answers, [], "a space");
        page.now += LATER;
        await send(["keydown", "keyup", "click"], " ");
        assert.equal(core.answers.length, 1, "the next key press answers");
      });
    });
  }
}
