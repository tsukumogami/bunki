// A card that moves during a press of a key, a finger or a mouse, or just after
// one: the press answers nothing, and the next one does.
import { strict as assert } from "node:assert";
import { test } from "node:test";
import { FakeElement } from "./dom";
import { ACROSS, BUTTONS, dom, LATER, movingCard, Page, type Point, shift, withFocus } from "./misclick";

for (const name of BUTTONS) {
  for (const view of ["conversation", "Waiting screen"]) {
    const { settled } = movingCard(name, view);

    test(`a card that something moves in mid-press in the ${view}: ${name} takes neither the press nor a space typed later`, async (t) => {
      withFocus(t);
      await settled(t, 15, async (page, core) => {
        for (const from of ["textarea", "button"]) {
          const field = dom.document.createElement(from);
          dom.document.activeElement = field;
          const on = await page.down(page.middle(page.button(name), ACROSS[name]));
          assert.ok(on === page.button(name), "the press reached the button");
          assert.ok(dom.document.activeElement === on, "the press brought the focus to the button");
          await page.resize(page.layout.wrapped + 1);
          page.now += LATER;
          await page.up(on);
          assert.ok(dom.document.activeElement === (from === "textarea" ? field : dom.document.body), `the focus, once in a ${from}`);
          await page.space();
          assert.deepEqual(core.answers, [], "moved in mid-press");
        }
        await page.clickAt(page.middle(page.button(name), ACROSS[name]));
        assert.equal(core.answers.length, 1, "the next press answers");
      });
    });

    test(`a press that ended before a card moves in the ${view}: focus that Tab then brings to ${name} stays`, async (t) => {
      withFocus(t);
      await settled(t, 15, async (page, core) => {
        const field = dom.document.createElement("textarea");
        dom.document.activeElement = field;
        await page.resize(1);
        const el = page.button(name);
        // Too early, so it answers nothing.
        await page.up(await page.down(page.middle(el, ACROSS[name])));
        assert.deepEqual(core.answers, []);
        assert.ok(dom.document.activeElement === field, "the focus stays in the field");
        el.focus();
        page.now += LATER;
        await page.resize(2);
        assert.ok(dom.document.activeElement === el, "the focus stays on the button");
      });
    });

    for (const [what, happens] of [
      ["the mouse moves with its button still down", (page: Page, at: Point) => page.hover(at, 1)],
      ["another pointer moves with no button down", (page: Page, at: Point) => page.hover(at, 0, 2)],
      // The keys go to the page's body here. A browser sends a key to the
      // button that has the focus, and there any key says the focus isn't the
      // press's doing, so a browser may never get to this case.
      [
        "Tab with Ctrl, Alt or Meta held",
        async (page: Page) => {
          for (const held of ["ctrlKey", "altKey", "metaKey"]) {
            await page.send(dom.document.body, ["keydown"], { key: "Tab", [held]: true });
          }
        },
      ],
    ] as const) {
      test(`${what} in mid-press, before a card moves in the ${view}: ${name} still drops the press and gives the focus back`, async (t) => {
        withFocus(t);
        await settled(t, 15, async (page, core) => {
          const field = dom.document.createElement("textarea");
          dom.document.activeElement = field;
          const at = page.middle(page.button(name), ACROSS[name]);
          const on = await page.down(at);
          await happens(page, at);
          await page.resize(1);
          assert.ok(dom.document.activeElement === field, "the focus goes back to the field");
          page.now += LATER;
          await page.up(on);
          assert.deepEqual(core.answers, []);
        });
      });
    }

    // The release is left out here; nobody has shown a browser losing one.
    for (const [then, moves] of [
      ["Tab alone", false],
      ["Tab with Shift held", false],
      ["the mouse moved with no button down", true],
    ] as const) {
      test(`a press that never ends, then ${then}, in the ${view}: focus that then comes to ${name} stays as the card moves`, async (t) => {
        withFocus(t);
        await settled(t, 15, async (page, core) => {
          dom.document.activeElement = dom.document.createElement("textarea");
          const text = page.middle(page.all((e) => e.localName === "pre", "text of the card"), ACROSS[name]);
          await page.down(text);
          const el = page.button(name);
          if (moves) {
            await page.hover(text);
          } else {
            await page.send(dom.document.body, ["keydown"], { key: "Tab", shiftKey: then === "Tab with Shift held" });
          }
          el.focus();
          await page.resize(1);
          assert.ok(dom.document.activeElement === el, "the focus stays on the button");
          page.now += LATER;
          await page.space();
          assert.equal(core.answers.length, 1, "a space pressed later answers");
        });
      });
    }

    // A press stays as early as it was, whatever else is pressed while it's
    // held. Each case moves the card at least once in between. A key goes to
    // what has the focus, but Tab to the body: the field here is on no page.

    for (const [held, what, happens] of [
      [
        "mouse",
        "a key pressed and let go before the card moves",
        async (page: Page) => {
          await shift(page);
          await page.resize(1);
        },
      ],
      [
        "mouse",
        "Tab pressed and let go on it before the card moves",
        async (page: Page, el: FakeElement) => {
          await page.send(el, ["keydown", "keyup"], { key: "Tab" });
          await page.resize(1);
        },
      ],
      [
        "mouse",
        "Tab to the button between two moves, then another key",
        async (page: Page, el: FakeElement) => {
          await page.resize(1);
          await page.keydown(dom.document.body, "Tab");
          el.focus();
          await page.resize(2);
          page.now += LATER;
          await shift(page);
        },
      ],
      [
        "finger",
        "Tab to the button before the card moves, then another key",
        async (page: Page, el: FakeElement) => {
          await page.keydown(dom.document.body, "Tab");
          el.focus();
          await page.resize(1);
          page.now += LATER;
          await shift(page);
        },
      ],
      [
        "finger",
        "a mouse pressed there whose release never comes",
        async (page: Page, el: FakeElement) => {
          const at = page.middle(el, ACROSS[name]);
          await page.down(at);
          await page.hover(at);
          await page.resize(1);
        },
      ],
      [
        "finger",
        "a mouse pressed there and let go",
        async (page: Page, el: FakeElement) => {
          await page.send(await page.down(page.middle(el, ACROSS[name])), ["pointerup"], {});
          await page.resize(1);
        },
      ],
    ] as const) {
      test(`a ${held} held on a card that moves in the ${view}, with ${what}: ${name} drops the press and takes the next`, async (t) => {
        withFocus(t);
        await settled(t, 15, async (page, core) => {
          dom.document.activeElement = dom.document.createElement("textarea");
          const el = page.button(name);
          const at = page.middle(el, ACROSS[name]);
          // A finger moves the focus only as it lifts. The mouse is pointer 1.
          const pointerId = held === "finger" ? 5 : 1;
          if (held === "finger") {
            await page.send(el, ["pointerdown"], { clientX: at.x, clientY: at.y, pointerId });
          } else {
            assert.equal(await page.down(at), el);
          }
          await happens(page, el);
          page.now += LATER;
          await page.send(el, ["pointerup", "click"], { pointerId });
          assert.deepEqual(core.answers, [], "the held press answers nothing");
          await page.clickAt(page.middle(el, ACROSS[name]));
          assert.equal(core.answers.length, 1, "the next press answers");
        });
      });
    }

    test(`a space held as a card moves in the ${view}, with another key pressed and let go: ${name} drops it and takes the next`, async (t) => {
      withFocus(t);
      await settled(t, 15, async (page, core) => {
        const el = page.button(name);
        el.focus();
        await page.keydown(el, " ");
        await page.resize(1);
        page.now += LATER;
        await page.send(el, ["keydown", "keyup"], { key: "Shift" });
        await page.send(el, ["keyup", "click"], { key: " " });
        assert.deepEqual(core.answers, [], "the held space answers nothing");
        await page.space();
        assert.equal(core.answers.length, 1, "the next one answers");
      });
    });

    // A press the page never heard the end of doesn't hold up an honest one.
    for (const [by, press] of [
      ["the mouse", (page: Page, el: FakeElement) => page.clickAt(page.middle(el, ACROSS[name]))],
      ["a finger", (page: Page, el: FakeElement) => page.send(el, ["pointerdown", "pointerup", "click"], { pointerId: 2 })],
      ["Enter", (page: Page, el: FakeElement) => page.type(el, "Enter")],
      ["a space", (page: Page, el: FakeElement) => page.type(el, " ")],
    ] as const) {
      test(`a press whose release never comes as a card moves in the ${view}: ${name} pressed later with ${by} answers`, async (t) => {
        withFocus(t);
        await settled(t, 15, async (page, core) => {
          const el = page.button(name);
          await page.down(page.middle(el, ACROSS[name]));
          await page.resize(1);
          page.now += LATER;
          await press(page, el);
          assert.equal(core.answers.length, 1);
        });
      });
    }

    test(`a press held as a card moves in the ${view}, whose click comes with no release heard: ${name} drops it`, async (t) => {
      await settled(t, 15, async (page, core) => {
        const el = page.button(name);
        await page.down(page.middle(el, ACROSS[name]));
        await page.resize(1);
        page.now += LATER;
        await page.press(el);
        assert.deepEqual(core.answers, []);
      });
    });

    // Firefox numbers the mouse 0.
    test(`a mouse with the number 0 held on a card that moves in the ${view}: ${name} drops the press and takes the next`, async (t) => {
      await settled(t, 15, async (page, core) => {
        const el = page.button(name);
        await page.send(el, ["pointerdown"], { pointerId: 0 });
        await page.resize(1);
        page.now += LATER;
        await page.send(el, ["pointerup", "click"], { pointerId: 0 });
        assert.deepEqual(core.answers, [], "the held press answers nothing");
        await page.send(el, ["pointerdown", "pointerup", "click"], { pointerId: 0 });
        assert.equal(core.answers.length, 1, "the next press answers");
      });
    });

    // With another button of the mouse still down, letting one go is a move, not
    // a release.
    test(`a mouse button let go with another still down, after a card moved in mid-press in the ${view}: ${name} drops the click and takes the next`, async (t) => {
      withFocus(t);
      await settled(t, 15, async (page, core) => {
        const el = page.button(name);
        const at = page.middle(el, ACROSS[name]);
        await page.down(at);
        await shift(page);
        await page.resize(1);
        page.now += LATER;
        const leftUp = async () => {
          await page.hover(at, 3);
          await page.hover(at, 2);
          await page.send(el, ["click"], { pointerId: 1 });
        };
        await leftUp();
        assert.deepEqual(core.answers, [], "the held press answers nothing");
        await leftUp();
        assert.equal(core.answers.length, 1, "the next click answers");
      });
    });

    test(`a mouse button pressed on ${name} in the ${view}, let go with another still down and pressed again before the card moves: its click answers nothing`, async (t) => {
      await settled(t, 15, async (page, core) => {
        const el = page.button(name);
        const at = page.middle(el, ACROSS[name]);
        await page.down(at);
        await page.hover(at, 3);
        await page.hover(at, 2);
        await page.hover(at, 3);
        await page.resize(1);
        page.now += LATER;
        await page.send(el, ["pointerup", "click"], { pointerId: 1 });
        assert.deepEqual(core.answers, []);
      });
    });

    for (const [what, between, clickId] of [
      ["a key goes down", (page: Page, el: FakeElement) => page.send(el, ["keydown"], { key: "Shift" }), 5],
      ["another finger comes down", (page: Page, el: FakeElement) => page.send(el, ["pointerdown"], { pointerId: 6 }), 5],
      ["nothing happens, but the click names a pointer that never pressed", async () => {}, 9],
    ] as const) {
      test(`a tap just too early on a card in the ${view}, where ${what} before its click comes: ${name} drops it`, async (t) => {
        await settled(t, 15, async (page, core) => {
          const el = page.button(name);
          await page.resize(1);
          page.now += 650;
          await page.send(el, ["pointerdown"], { pointerId: 5 });
          page.now += 90;
          await page.send(el, ["pointerup"], { pointerId: 5 });
          page.now += 5;
          await between(page, el);
          page.now += 5;
          await page.send(el, ["click"], { pointerId: clickId });
          assert.deepEqual(core.answers, []);
          page.now += LATER;
          await page.send(el, ["pointerdown", "pointerup", "click"], { pointerId: 7 });
          assert.equal(core.answers.length, 1, "a later tap answers");
        });
      });
    }

    test(`a key whose release goes elsewhere, after a card moved in the ${view}: a click on ${name} by the page's script answers`, async (t) => {
      await settled(t, 15, async (page, core) => {
        const el = page.button(name);
        await page.keydown(el, "c");
        await page.resize(1);
        page.now += LATER;
        await page.send(dom.document.body, ["keydown", "keyup"], { key: "c" });
        await page.send(el, ["click"], { pointerId: -1 });
        assert.equal(core.answers.length, 1);
      });
    });

    test(`a click that doesn't say what made it, with a mouse press held as a card moved in the ${view}: ${name} drops it and the held one, and takes the next`, async (t) => {
      await settled(t, 15, async (page, core) => {
        const el = page.button(name);
        const at = page.middle(el, ACROSS[name]);
        await page.down(at);
        await page.resize(1);
        page.now += LATER;
        await page.send(el, ["keydown"], { key: "Enter" });
        await page.press(el);
        await page.send(el, ["keyup"], { key: "Enter" });
        assert.deepEqual(core.answers, [], "it may be the held press's");
        await page.up(el);
        assert.deepEqual(core.answers, [], "the held press answers nothing");
        await page.clickAt(page.middle(el, ACROSS[name]));
        assert.equal(core.answers.length, 1, "the next press answers");
      });
    });

    for (const [what, pointerId] of [
      ["says no pointer made it", -1],
      ["doesn't say what made it", undefined],
    ] as const) {
      test(`a click with no press on a card that moved and settled in the ${view}, that ${what}: ${name} takes it`, async (t) => {
        await settled(t, 15, async (page, core) => {
          await page.resize(1);
          page.now += LATER;
          await page.send(page.button(name), ["click"], pointerId === undefined ? {} : { pointerId });
          assert.equal(core.answers.length, 1);
        });
      });
    }
  }
}
