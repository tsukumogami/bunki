// A permission card that the wheel or a key scrolls.
import { strict as assert } from "node:assert";
import { test, type TestContext } from "node:test";
import { ACROSS, AT_ONCE, BUTTONS, card, dom, FakeCore, LATER, MEANT, messages, Page, PERMISSION, SCROLLING_KEYS, SETTLED, task, waitingCore, withPage } from "./misclick";

for (const name of BUTTONS) {
  // scrolled shows a settled card in a conversation that scrolls, part of the way down.
  const scrolled = async (t: TestContext, body: (page: Page, core: FakeCore) => Promise<void>) => {
    const core = new FakeCore();
    core.tasks = [task("alpha", 0, PERMISSION)];
    core.items.set("alpha", messages(8));
    core.cards.set("alpha", card("r1", 30));
    await withPage(t, core, async (page) => {
      page.layout.under = 400;
      await page.select("alpha");
      await page.scrollTo(200);
      page.now += LATER;
      await body(page, core);
    });
  };

  test(`the wheel, then a key that scrolls, on the card or not, with the wheel coasting on or not: ${name} takes no click, Enter or Space for 700 ms, and then does`, async (t) => {
    for (const [key, by] of SCROLLING_KEYS) {
      for (const [where, coasting] of [
        ["the card", false],
        ["the card", true],
        ["elsewhere", false],
        ["elsewhere", true],
      ] as const) {
        for (const how of ["click", "Enter", " "]) {
          await scrolled(t, async (page, core) => {
            const answer = async () => {
              const el = page.button(name);
              if (how === "click") {
                await page.clickAt(page.middle(el, ACROSS[name]));
              } else {
                await page.type(el, how);
              }
            };
            const what = `${key} pressed on ${where}${coasting ? " as the wheel coasts on" : ""}, then ${how === " " ? "Space" : how}`;
            await page.scrollTo(210);
            page.now += 150;
            await page.keydown(where === "the card" ? page.button(name) : dom.document.body, key);
            page.now += 8;
            if (coasting) {
              await page.coast();
            }
            page.now += 8;
            await page.shifted(by);
            for (const wait of [300, 399]) {
              page.now += wait;
              await answer();
              assert.deepEqual(core.answers, [], what);
            }
            page.now += 1;
            await answer();
            assert.equal(core.answers.length, 1, `${what}, 700 ms on`);
          });
        }
      }
    }
  });

  // Each turns the wheel and presses a key, in some order, and the page then
  // scrolls.
  const ORDERS: Record<string, (page: Page) => Promise<void>> = {
    "a key's scroll that comes 450 ms after it": async (page) => {
      await page.scrollTo(210);
      page.now += 20;
      await page.keydown(dom.document.body, "PageDown");
      page.now += 430;
      await page.coast();
      page.now += 20;
    },
    "a key just before the wheel turns": async (page) => {
      await page.keydown(dom.document.body, "PageDown");
      page.now += 50;
      await page.coast();
      page.now += 16;
    },
    "a key held down so that it repeats": async (page) => {
      await page.scrollTo(210);
      for (let i = 0; i < 25; i++) {
        await page.send(dom.document.body, ["keydown"], { key: "ArrowDown", repeat: i > 0 });
        page.now += 33;
      }
      await page.coast();
      page.now += 16;
    },
    "a key the page was too busy to hear of for 600 ms": async (page) => {
      const pressed = page.now;
      page.now += 600;
      await page.send(dom.document.body, ["keydown"], { key: "End", timeStamp: pressed });
      await page.coast();
      page.now += 16;
    },
  };
  for (const [what, before] of Object.entries(ORDERS)) {
    test(`${what}, with the wheel turned too: ${name} takes nothing for 700 ms, and then does`, async (t) => {
      for (const how of ["click", "Enter", " "]) {
        await scrolled(t, async (page, core) => {
          const answer = () => {
            const el = page.button(name);
            return how === "click" ? page.clickAt(page.middle(el, ACROSS[name])) : page.type(el, how);
          };
          await before(page);
          await page.shifted(60);
          page.now += SETTLED - 1;
          await answer();
          assert.deepEqual(core.answers, [], `${how} at 699 ms`);
          page.now += 1;
          await answer();
          assert.equal(core.answers.length, 1, `${how} at 700 ms`);
        });
      }
    });
  }

  test(`a scroll half a second after the wheel turned isn't the wheel's: ${name} takes no click right after it, and does after one a millisecond sooner`, async (t) => {
    for (const [after, answers] of [
      [499, 1],
      [500, 0],
    ] as const) {
      await scrolled(t, async (page, core) => {
        await page.scrollTo(210);
        page.now += after;
        await page.shifted(20);
        await page.clickAt(page.middle(page.button(name), ACROSS[name]));
        assert.equal(core.answers.length, answers, `${after} ms after the wheel`);
      });
    }
  });

  test(`the wheel alone: ${name} takes a click right after it`, async (t) => {
    await scrolled(t, async (page, core) => {
      // A key pressed before the wheel turned has no part in its scroll.
      await page.keydown(dom.document.body, "PageDown");
      page.now += LATER;
      await page.scrollTo(260);
      page.now += AT_ONCE;
      await page.clickAt(page.middle(page.button(name), ACROSS[name]));
      assert.equal(core.answers.length, 1);
    });
  });
}

// A key that scrolls the page makes a permission card settle again, wherever
// the focus is, so a Space meant to scroll on allows nothing.
for (const name of BUTTONS) {
  const other = name === "Deny" ? "Allow once" : "Deny";

  const withSettled = async (t: TestContext, body: (page: Page, core: FakeCore) => Promise<void>) => {
    const core = waitingCore();
    core.items.set("asks", messages(40));
    core.cards.set("asks", card("r1", 3));
    await withPage(t, core, async (page) => {
      await page.midway("asks");
      page.now += LATER;
      await body(page, core);
    });
  };

  for (const key of ["PageDown", "ArrowDown", "Tab"]) {
    const scrolls = (page: Page) => page.move(key, page.button(key === "Tab" ? other : name), page.button(name), 40);

    test(`${key} scrolls a settled permission card, then Enter and Space on ${name}: the card ${MEANT}, and answers a later one`, async (t) => {
      await withSettled(t, async (page, core) => {
        await scrolls(page);
        for (const press of ["Enter", " "] as const) {
          page.now += 300;
          await page.strike(press, page.button(name));
          assert.deepEqual(core.answers, [], `"${press}" within 700 milliseconds`);
        }
        page.now += LATER;
        await page.strike("Enter", page.button(name));
        assert.equal(core.answers.length, 1);
      });
    });

    test(`${key} scrolls a permission card as another request or a longer text comes, then Enter and Space on ${name}: the card ${MEANT}`, async (t) => {
      for (const next of [card("r2", 5), card("r1", 5)]) {
        await withSettled(t, async (page, core) => {
          await scrolls(page);
          core.cards.set("asks", next);
          await page.refresh(500);
          // The scroll's own wait is over by the first of these.
          for (const press of ["Enter", " "] as const) {
            page.now += 300;
            await page.strike(press, page.button(name));
            assert.deepEqual(core.answers, [], `"${press}" within 700 milliseconds of ${next.id}`);
          }
        });
      }
    });
  }

  test(`Enter or Space held down since before the focus came to ${name} on a permission card answers nothing`, async (t) => {
    for (const press of ["Enter", " "] as const) {
      await withSettled(t, async (page, core) => {
        for (let i = 0; i < 30; i++) {
          page.now += 40;
          await page.strike(press, page.button(name), true);
        }
        assert.deepEqual(core.answers, [], `"${press}"`);
      });
    }
  });
}

test("a turn of the wheel by a few pixels scrolls a card at the conversation's end, and its buttons still take a click", async (t) => {
  const core = waitingCore();
  core.items.set("other", messages(12));
  core.cards.set("other", card("r1", 3));
  await withPage(t, core, async (page) => {
    await page.select("other");
    page.now += LATER;
    const from = page.layout.region.scrollTop;
    await page.turned(-3);
    assert.equal(page.layout.region.scrollTop, from - 3);
    page.now += AT_ONCE;
    await page.clickAt(page.middle(page.button("Deny"), ACROSS.Deny));
    assert.equal(core.answers.length, 1);
  });
});
