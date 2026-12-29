// A card that arrives, where nothing else about it changes: neither of its
// buttons takes what was meant for what was there before it. misclick.tsx has the
// page these tests share, and says how a click finds its element.
import { strict as assert } from "node:assert";
import { test, type TestContext } from "node:test";
import { act } from "react";
import { keepWarnings } from "../src/api";
import { FakeElement, FakeEvent } from "./dom";
import { ACROSS, AT_ONCE, type ButtonName, BUTTONS, card, FakeCore, IN_THE_WAY, LATER, longAgo, MEANT, messages, PERMISSION, type Place, PLACES, range, task, waitingCore, withPage } from "./misclick";

for (const place of PLACES) {
  for (const name of BUTTONS) {
    test(`a card arriving at the end with the pointer on ${place.name}: ${name} doesn't come there and ${MEANT}`, async (t) => {
      await arrives(t, place, name);
    });
  }
}

for (const place of IN_THE_WAY) {
  for (const name of BUTTONS) {
    test(`a card whose buttons would come under the pointer on ${place.name}: ${name} ${MEANT}`, async (t) => {
      await arrives(t, place, name);
    });
  }
}

async function arrives(t: TestContext, place: Place, name: ButtonName): Promise<void> {
  for (const { lines, below } of place.tries) {
    const core = new FakeCore();
    core.tasks = [task("alpha", 0, place.mark)];
    core.items.set("alpha", messages(place.items));
    await withPage(t, core, async (page) => {
      page.layout.below = below;
      await page.select("alpha");
      await page.scrollTo(place.scroll);
      const at = page.middle(place.target(page), ACROSS[name]);
      await page.point(at);

      core.tasks = [task("alpha", 0, PERMISSION)];
      core.cards.set("alpha", card("r1", lines));
      await page.refresh();
      page.button(name);
      const where = `a card of ${lines} lines with ${below} pixels under its buttons ${MEANT}`;
      page.now += AT_ONCE;
      await page.clickAt(at);
      assert.deepEqual(core.answers, [], `${where}, clicked at once`);
      page.now += LATER;
      if (page.find((e) => e.hasClass("permission-card")).length === 1) {
        await page.clickAt(at);
        assert.deepEqual(core.answers, [], `${where}, clicked later without moving the pointer`);
      }
    });
  }
}

// On the Waiting screen, which scrolls whole and has no conversation, a request
// that arrives in the first card moves the one under it down.
for (const name of BUTTONS) {
  test(`a card arriving at the top of the Waiting screen with the pointer on another card's button: ${name} of either ${MEANT}`, async (t) => {
    for (const lines of range(1, 8, 1)) {
      const core = waitingCore();
      core.tasks = [task("asks", 9, PERMISSION), task("other", 1, PERMISSION)];
      core.cards.set("other", card("r1", 6));
      await withPage(t, core, async (page) => {
        await page.press(page.all((e) => e.hasClass("rail-waiting"), "count"));
        page.now += LATER;
        page.all((e) => e.hasClass("waiting-screen"), "Waiting screen");
        const button = page.button(name);
        const at = page.middle(button, ACROSS[name]);
        await page.point(at);
        core.cards.set("asks", card("r2", lines));
        await page.refresh();
        assert.equal(page.find((e) => e.hasClass("permission-card")).length, 2, "both cards show");
        assert.ok(page.layout.rect(button).top > at.y, "the card that was there moved down");
        page.now += AT_ONCE;
        await page.clickAt(at);
        page.now += LATER;
        await page.clickAt(at);
        assert.deepEqual(core.answers, [], `a card of ${lines} lines above it`);
      }, longAgo);
    }
  });
}

for (const name of BUTTONS) {
  test(`a card arriving on the Waiting screen with the pointer on another session's name: ${name} ${MEANT}`, async (t) => {
    for (const lines of range(1, 8, 1)) {
      const core = waitingCore();
      await withPage(t, core, async (page) => {
        await page.show("Waiting screen");
        const at = page.middle(page.find((e) => e.hasClass("waiting-card-heading"))[1] as FakeElement, ACROSS[name]);
        await page.point(at);
        core.cards.set("asks", card("r1", lines));
        await page.refresh();
        page.button(name);
        page.now += AT_ONCE;
        await page.clickAt(at);
        assert.deepEqual(core.answers, [], `a card of ${lines} lines ${MEANT}, clicked at once`);
        page.now += LATER;
        if (page.find((e) => e.hasClass("waiting-screen")).length === 1) {
          await page.clickAt(at);
          assert.deepEqual(core.answers, [], `a card of ${lines} lines ${MEANT}, clicked later without moving the pointer`);
        }
      }, longAgo);
    }
  });

  test(`a second click where the Waiting screen's first card was: ${name} of the card that moves up ${MEANT}`, async (t) => {
    const core = waitingCore();
    core.tasks = [task("asks", 9, PERMISSION), task("other", 1, PERMISSION)];
    core.cards.set("asks", card("r1", 2));
    core.cards.set("other", card("r2", 2));
    await withPage(t, core, async (page) => {
      await page.show("Waiting screen");
      page.now += LATER;
      const at = page.middle(page.find((e) => e.localName === "button" && e.textContent === name)[0] as FakeElement, ACROSS[name]);
      core.tasks = [task("asks", 9), task("other", 1, PERMISSION)];
      core.cards.delete("asks");
      await page.clickAt(at);
      assert.equal(core.answers.length, 1, "the first card is answered");
      await page.refresh();
      assert.equal(page.find((e) => e.hasClass("permission-card")).length, 1, "the second card is left");
      page.now += AT_ONCE;
      await page.clickAt(at);
      page.now += LATER;
      await page.clickAt(at);
      assert.equal(core.answers.length, 1, `the second card ${MEANT}`);
    });
  });

  test(`a card arriving above others with the pointer on a button further down: ${name} ${MEANT}`, async (t) => {
    for (const lines of range(1, 8, 1)) {
      const core = waitingCore();
      core.tasks = [task("asks", 9, PERMISSION), task("other", 5, PERMISSION), task("last", 1, PERMISSION)];
      core.cards.set("other", card("r2", 2));
      core.cards.set("last", card("r3", 2));
      await withPage(t, core, async (page) => {
        await page.show("Waiting screen");
        const buttons = () => page.find((e) => e.localName === "button" && e.textContent === name);
        assert.equal(buttons().length, 2);
        page.now += LATER;
        const at = page.middle(buttons()[1] as FakeElement, ACROSS[name]);
        await page.point(at);
        core.cards.set("asks", card("r1", lines));
        await page.refresh();
        assert.equal(buttons().length, 3, "the new card is there");
        page.now += AT_ONCE;
        await page.clickAt(at);
        assert.deepEqual(core.answers, [], `with a card of ${lines} lines arrived, no card's ${name} ${MEANT}, clicked at once`);
      }, longAgo);
    }
  });

  for (const view of ["conversation", "Waiting screen"]) {
    test(`a key press as a card arrives in the ${view}: ${name} ${MEANT}, and answers a press made later`, async (t) => {
      const core = waitingCore();
      await withPage(t, core, async (page) => {
        await page.show(view);
        core.cards.set("asks", card("r1", 3));
        await page.refresh();
        // Tab, pressed for the control that was next, reached the card's
        // button instead, and Enter follows it.
        page.now += AT_ONCE;
        await page.enter(page.button(name));
        assert.deepEqual(core.answers, [], `the card ${MEANT}`);
        page.now += LATER;
        await page.enter(page.button(name));
        assert.equal(core.answers.length, 1, "the person can still answer from the keyboard");
      });
    });
  }

  test(`a second click where Dismiss was: ${name} ${MEANT}`, async (t) => {
    const kept = new Map<string, string>();
    Reflect.set(globalThis.window, "localStorage", {
      getItem: (k: string) => kept.get(k) ?? null,
      setItem: (k: string, v: string) => void kept.set(k, v),
      removeItem: (k: string) => void kept.delete(k),
    });
    t.after(() => Reflect.deleteProperty(globalThis.window, "localStorage"));
    for (const lines of range(1, 20, 1)) {
      keepWarnings("alpha", { lines: Array.from({ length: lines }, (_, i) => `niwa: warning: number ${i}`), leftOut: 0 });
      const core = new FakeCore();
      core.tasks = [task("alpha", 0, PERMISSION)];
      core.items.set("alpha", messages(12));
      core.cards.set("alpha", card("r1", 3));
      await withPage(t, core, async (page) => {
        await page.select("alpha");
        const at = page.middle(page.button("Dismiss"), ACROSS[name]);
        await page.clickAt(at);
        assert.equal(page.find((e) => e.textContent === "Dismiss").length, 0, "the warnings are gone");
        page.now += AT_ONCE;
        await page.clickAt(at);
        assert.deepEqual(core.answers, [], `the card under ${lines} warnings ${MEANT}, clicked twice`);
        page.now += LATER;
        await page.clickAt(at);
        assert.deepEqual(core.answers, [], `the card under ${lines} warnings ${MEANT}, clicked again later`);
      });
    }
  });

  test(`a click or a key press 650 milliseconds after a card arrives: ${name} ${MEANT}`, async (t) => {
    const core = waitingCore();
    await withPage(t, core, async (page) => {
      await page.select("asks");
      core.cards.set("asks", card("r1", 3));
      await page.refresh();
      page.now += 650;
      await page.clickAt(page.middle(page.button(name), ACROSS[name]));
      await page.enter(page.button(name));
      assert.deepEqual(core.answers, [], `the card ${MEANT}`);
    });
  });

  for (const [how, held] of [
    ["a dropped mouse press", 0],
    ["a dropped tap that ends once the card has settled", LATER],
  ] as const) {
    test(`${how} leaves the focus in the message box, so typing on answers nothing: ${name}`, async (t) => {
      const core = waitingCore();
      await withPage(t, core, async (page) => {
        await page.select("asks");
        const box = page.all((e) => e.localName === "textarea", "message box");
        Reflect.set(box, "value", "carry");
        await act(async () => {
          box.dispatchEvent(new FakeEvent("input"));
        });
        core.cards.set("asks", card("r1", 3));
        await page.refresh();
        page.now += AT_ONCE;
        const focused = await page.pressThenType(page.button(name), box, held, LATER);
        assert.deepEqual(core.answers, [], `the card ${MEANT}`);
        assert.equal(focused.localName, "textarea", "the press moved the focus");
        assert.equal(Reflect.get(page.all((e) => e.localName === "textarea", "message box"), "value"), "carry on", "a letter was lost");
      });
    });
  }

  test(`the person can still answer ${name} with the pointer, in the conversation and on the Waiting screen`, async (t) => {
    for (const view of ["conversation", "Waiting screen"]) {
      const core = waitingCore();
      await withPage(t, core, async (page) => {
        await page.show(view);
        core.cards.set("asks", card("r1", 3));
        await page.refresh();
        page.now += 1000;
        await page.clickAt(page.middle(page.button(name), ACROSS[name]));
        assert.equal(core.answers.length, 1, `a second after it arrived, the ${view}'s card answers`);
        assert.ok(core.answers[0]?.includes(name === "Deny" ? "deny" : "allow"), core.answers[0]);
      });
    }
  });
}
