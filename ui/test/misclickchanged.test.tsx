// A card whose place is taken by the next one, or that a scroll, a longer text,
// a font or a refresh moves; the room it leaves to a pointer close by; and what
// a card that arrives does to an open one and to the message box.
import { strict as assert } from "node:assert";
import { test, type TestContext } from "node:test";
import { act } from "react";
import { FakeEvent } from "./dom";
import { ACROSS, AT_ONCE, BUTTONS, card, dom, FakeCore, LATER, longAgo, MEANT, messages, Page, PERMISSION, type Point, range, task, waitingCore, withPage } from "./misclick";

for (const name of BUTTONS) {
  for (const view of ["conversation", "Waiting screen"]) {
    test(`a second click as the next request replaces the one just answered in the ${view}: ${name} ${MEANT}`, async (t) => {
      for (const lines of range(1, 8, 1)) {
        const core = waitingCore();
        core.cards.set("asks", card("r1", 2));
        await withPage(t, core, async (page) => {
          await page.show(view);
          page.now += LATER;
          const at = page.middle(page.button(name), ACROSS[name]);
          core.cards.set("asks", card("r2", lines));
          await page.clickAt(at);
          await page.refresh();
          page.now += AT_ONCE;
          await page.clickAt(at);
          page.now += LATER;
          await page.clickAt(at);
          assert.deepEqual(core.answers.map((a) => a.split(" ")[0]), ["r1"], `the next card, of ${lines} lines, ${MEANT}`);
        });
      }
    });
  }

  test(`a card arriving above one already open on the Waiting screen: ${name} of either ${MEANT}`, async (t) => {
    for (const lines of range(1, 8, 1)) {
      const core = waitingCore();
      core.tasks = [task("asks", 9), task("other", 1, PERMISSION)];
      core.cards.set("other", card("r1", 6));
      await withPage(t, core, async (page) => {
        await page.show("Waiting screen");
        const at = page.middle(page.all((e) => e.localName === "pre", "text of the open card"), ACROSS[name]);
        await page.point(at);
        core.tasks = [task("asks", 9, PERMISSION), task("other", 1, PERMISSION)];
        core.cards.set("asks", card("r2", lines));
        await page.refresh();
        assert.equal(page.find((e) => e.hasClass("permission-card")).length, 2, "both cards show");
        page.now += AT_ONCE;
        await page.clickAt(at);
        page.now += LATER;
        await page.clickAt(at);
        assert.deepEqual(core.answers, [], `a card of ${lines} lines above it: neither ${MEANT}`);
      }, longAgo);
    }
  });

  test(`a scroll without the wheel: ${name} ${MEANT}, and the card scrolls on past the pointer`, async (t) => {
    const core = new FakeCore();
    core.tasks = [task("alpha", 0, PERMISSION)];
    core.items.set("alpha", messages(40));
    core.cards.set("alpha", card("r1", 3));
    await withPage(t, core, async (page) => {
      page.layout.under = 400;
      await page.select("alpha");
      await page.scrollTo(60);
      page.now += LATER;
      const top = () => page.layout.rect(page.button(name)).top;
      const from = top();
      const at = { x: ACROSS[name], y: from - 30 };
      await page.point(at);
      for (let by = 10; by <= 100; by += 10) {
        await page.shifted(10);
        assert.equal(top(), from - by, `the button after scrolling ${by} pixels`);
        page.now += AT_ONCE;
        await page.clickAt(at);
        assert.deepEqual(core.answers, [], `scrolled ${by} pixels, the card ${MEANT}`);
      }
    });
  });

  test(`a card that grows by a line with the pointer just under its buttons: ${name} ${MEANT}`, async (t) => {
    const core = new FakeCore();
    core.tasks = [task("alpha", 0, PERMISSION)];
    core.items.set("alpha", messages(12));
    core.cards.set("alpha", card("r1", 3));
    await withPage(t, core, async (page) => {
      await page.midway("alpha");
      page.now += LATER;
      const r = page.layout.rect(page.button(name));
      const at = { x: ACROSS[name], y: r.bottom + 5 };
      await page.point(at);
      core.cards.set("alpha", card("r1", 4));
      await page.refresh();
      assert.notEqual(page.layout.rect(page.button(name)).top, r.top, "the button moved");
      page.now += LATER;
      await page.clickAt(at);
      assert.deepEqual(core.answers, [], `the card ${MEANT}`);
    });
  });
}

for (const past of ["the card's buttons in view", "the view at the conversation's end"]) {
  test(`a refresh after Show all leaves the card's buttons where they are, with ${past}`, async (t) => {
    const core = new FakeCore();
    core.tasks = [task("alpha", 0, PERMISSION)];
    core.items.set("alpha", messages(40));
    core.cards.set("alpha", { ...card("r1", 3), shortened: true, full_text: card("r1", 18).text });
    await withPage(t, core, async (page) => {
      await page.select("alpha");
      const top = page.layout.rect(page.all((e) => e.hasClass("permission-card"), "card")).top;
      await page.scrollTo(past === "the card's buttons in view" ? -5 : top + 10);
      await page.clickAt(page.middle(page.button("Show all"), ACROSS.Deny));
      const opened = page.layout.rect(page.button("Deny")).top;
      for (let i = 0; i < 2; i++) {
        await page.refresh();
        assert.equal(page.layout.rect(page.button("Deny")).top, opened, "Deny stays where Show all left it");
      }
    });
  });
}

for (const [size, lines] of [
  ["short", 2],
  ["tall", 60],
] as const) {
  for (const up of [0, 60, 150]) {
    test(`the message box keeps its place, text and focus as a ${size} card arrives and leaves, scrolled up by ${up}`, async (t) => {
      const core = new FakeCore();
      core.tasks = [task("alpha", 0)];
      core.items.set("alpha", messages(12));
      await withPage(t, core, async (page) => {
        await page.select("alpha");
        await page.scrollTo(-up);
        const box = page.all((e) => e.getAttribute("id") === "message-text", "message text field");
        Reflect.set(box, "value", "half a sentence");
        await act(async () => {
          box.dispatchEvent(new FakeEvent("input"));
        });
        dom.document.activeElement = box;
        const top = page.layout.rect(box).top;

        const holds = (when: string) => {
          assert.ok(page.all((e) => e.getAttribute("id") === "message-text", "message text field") === box, `the same field ${when}`);
          assert.equal(Reflect.get(box, "value"), "half a sentence", `its text ${when}`);
          assert.ok(dom.document.activeElement === box, `its focus ${when}`);
          assert.equal(page.layout.rect(box).top, top, `its place ${when}`);
        };
        core.tasks = [task("alpha", 0, PERMISSION)];
        core.cards.set("alpha", card("r1", lines));
        await page.refresh();
        page.button("Deny");
        holds("once the card is there");
        core.tasks = [task("alpha", 0)];
        core.cards.delete("alpha");
        await page.refresh();
        assert.equal(page.find((e) => e.hasClass("permission-card")).length, 0);
        holds("once the card is gone");
        dom.document.activeElement = dom.document.body;
      });
    });
  }
}

for (const name of BUTTONS) {
  for (const view of ["conversation", "Waiting screen"]) {
    // opened shows the first card after the page opened, whose text takes
    // a line more until its font is there.
    const opened = async (t: TestContext, rest: (page: Page) => Promise<Point | null>, body: (page: Page, core: FakeCore, at: Point | null) => Promise<void>) => {
      const core = waitingCore();
      core.items.set("asks", messages(12));
      await withPage(t, core, async (page) => {
        page.layout.wrapped = 1;
        if (view === "conversation") {
          await page.midway("asks");
        } else {
          await page.show(view);
        }
        core.cards.set("asks", card("r1", 3));
        await page.refresh();
        if (view === "conversation") {
          await page.scrollTo(100);
        }
        await body(page, core, await rest(page));
      });
    };
    const nowhere = async () => null;

    test(`a card whose text wraps differently once its font is there, in the ${view}: ${name} ${MEANT}`, async (t) => {
      for (const into of [1, 3, 6, 11]) {
        await opened(
          t,
          async (page) => {
            // Where the button comes once the text takes a line less.
            const at = { x: ACROSS[name], y: page.layout.rect(page.button(name)).top - 20 + into };
            await page.point(at);
            return at;
          },
          async (page, core, at) => {
            assert.ok(at !== null);
            page.now += LATER;
            // The first fonts to load change nothing here, the next ones do.
            await page.fontsArrive(1);
            page.now += LATER;
            const text = page.all((e) => e.localName === "pre", "text of the card");
            const before = page.layout.height(text);
            await page.fontsArrive();
            assert.equal(page.layout.height(text), before - 20, "the text takes a line less");
            page.now += AT_ONCE;
            await page.clickAt(at);
            assert.deepEqual(core.answers, [], `the pointer ${into} pixels inside, clicked at once`);
            page.now += LATER;
            await page.clickAt(at);
            assert.deepEqual(core.answers, [], `the pointer ${into} pixels inside, clicked later without moving the pointer`);
          },
        );
      }
    });

    test(`a card its fonts moved, in the ${view}: ${name} takes a deliberate click right after the page's next change`, async (t) => {
      await opened(t, nowhere, async (page, core) => {
        page.now += AT_ONCE;
        await page.fontsArrive();
        const was = page.layout.rect(page.button(name)).top;
        core.tasks = core.tasks.map((e) => (e.id === "other" ? { ...e, name: "renamed" } : e));
        await page.refresh();
        assert.equal(page.layout.rect(page.button(name)).top, was, "the change moves nothing");
        page.now += 150;
        await page.clickAt(page.middle(page.button(name), ACROSS[name]));
        assert.equal(core.answers.length, 1, "the card hadn't moved since its fonts came");
      });
    });

    test(`a card its fonts moved, and that moves again later, in the ${view}: ${name} takes no click for 700 milliseconds`, async (t) => {
      await opened(t, nowhere, async (page, core) => {
        page.now += LATER;
        await page.fontsArrive();
        page.now += 650;
        await page.clickAt(page.middle(page.button(name), ACROSS[name]));
        assert.deepEqual(core.answers, [], "moved by the fonts");
        core.cards.set("asks", card("r1", 5));
        await page.refresh();
        page.now += 650;
        await page.clickAt(page.middle(page.button(name), ACROSS[name]));
        assert.deepEqual(core.answers, [], "moved by a longer text");
        page.now += 100;
        await page.clickAt(page.middle(page.button(name), ACROSS[name]));
        assert.equal(core.answers.length, 1, "750 milliseconds after the move it answers");
      });
    });

    test(`a card that moves 100 milliseconds after it opened, while it waits after its fonts, in the ${view}: ${name} takes no click for 700 milliseconds more`, async (t) => {
      await opened(t, nowhere, async (page, core) => {
        page.now += AT_ONCE;
        await page.fontsArrive();
        core.cards.set("asks", card("r1", 5));
        const was = page.layout.rect(page.button(name)).top;
        await page.refresh(100 - AT_ONCE);
        assert.notEqual(page.layout.rect(page.button(name)).top, was, "the longer text moves the button");
        // The fonts' own wait is over by then.
        page.now += 690;
        await page.clickAt(page.middle(page.button(name), ACROSS[name]));
        assert.deepEqual(core.answers, [], "690 milliseconds after the move");
        page.now += 60;
        await page.clickAt(page.middle(page.button(name), ACROSS[name]));
        assert.equal(core.answers.length, 1, "750 milliseconds after the move it answers");
      });
    });

    test(`fonts that move nothing, in the ${view}: ${name} takes a deliberate click at once`, async (t) => {
      await opened(t, nowhere, async (page, core) => {
        page.now += LATER;
        await page.fontsArrive();
        page.now += LATER;
        await page.fontsArrive();
        await page.clickAt(page.middle(page.button(name), ACROSS[name]));
        assert.equal(core.answers.length, 1);
      });
    });
  }
}

for (const view of ["conversation", "Waiting screen"]) {
  // resting shows a settled card and leaves a finger, or a mouse, at x, by
  // pixels under the top of its buttons.
  const resting = async (t: TestContext, x: number, by: number, body: (page: Page, core: FakeCore, at: Point) => Promise<void>, pointerType = "touch") => {
    const core = waitingCore();
    core.items.set("asks", messages(12));
    core.cards.set("asks", card("r1", 3));
    await withPage(t, core, async (page) => {
      if (view === "conversation") {
        await page.midway("asks");
      } else {
        await page.show(view);
      }
      await page.frame();
      page.now += LATER;
      const at = { x, y: page.layout.rect(page.button("Deny")).top + by };
      const event = new FakeEvent("pointermove", { timeStamp: page.now, clientX: at.x, clientY: at.y });
      Reflect.set(event, "pointerType", pointerType);
      await act(async () => {
        page.layout.hit(at.x, at.y).dispatchEvent(event);
      });
      await body(page, core, at);
    });
  };

  test(`a card that moves sideways in the ${view}: Deny, brought to where a finger was on Allow once, takes nothing`, async (t) => {
    await resting(t, 50, 15, async (page, core, at) => {
      page.layout.aside = -60;
      await page.resize(0);
      page.now += LATER;
      await page.tap(at);
      assert.deepEqual(core.answers, []);
    });
  });

  test(`a card that moves down and sideways in the ${view}: Deny, brought near where a finger was on Allow once, takes nothing`, async (t) => {
    await resting(t, 50, 5, async (page, core, at) => {
      page.layout.aside = -57;
      await page.resize(1);
      page.now += LATER;
      await page.tap(at);
      assert.deepEqual(core.answers, []);
    });
  });

  for (const [where, x, aside] of [
    ["on Allow once", 95, -10],
    ["on Deny", 110, 6],
    ["already there", 104, 0],
  ] as const) {
    test(`a card in the ${view} that moves so that a mouse ${where} rests between the two buttons gets room, and a click there answers nothing`, async (t) => {
      await resting(
        t,
        x,
        15,
        async (page, core, at) => {
          page.layout.aside = aside;
          // Down a little, so that it moved however far aside it went.
          await page.resize(0.25);
          assert.ok(page.room() > 0, "room above the card");
          page.now += LATER;
          await page.clickAt(at);
          assert.deepEqual(core.answers, []);
        },
        "mouse",
      );
    });
  }

  for (const [kind, clear] of [
    ["mouse", 8],
    ["touch", 24],
  ] as const) {
    test(`a card in the ${view} that moves to ${clear} pixels from a ${kind} pointer gets room, one pixel further off none`, async (t) => {
      for (const off of [clear, clear + 1]) {
        for (const [side, by, lines] of [
          ["above", -20 - off, -1],
          ["under", 50 + off, 1],
        ] as const) {
          await resting(
            t,
            50,
            by,
            async (page, _core, at) => {
              const before = page.layout.rect(page.button("Deny")).top;
              await page.resize(lines);
              const { top } = page.layout.rect(page.button("Deny"));
              if (off > clear) {
                assert.equal(page.room(), 0, `${off} pixels ${side} the buttons`);
                assert.equal(top - before, 20 * lines, "the card moved");
              } else {
                assert.ok(page.room() > 0, `${off} pixels ${side} the buttons`);
                assert.equal(top - at.y, clear + 1, "the buttons start just clear of the pointer");
              }
            },
            kind,
          );
        }
      }
    });
  }

  test(`the room above a card in the ${view} goes when the card moves to where it needs none`, async (t) => {
    await resting(
      t,
      50,
      39,
      async (page) => {
        await page.resize(1);
        assert.ok(page.room() > 0, "room above the card");
        // Without the room, the buttons now end 9 pixels above the pointer.
        await page.resize(0);
        assert.equal(page.room(), 0);
      },
      "mouse",
    );
  });

  test(`the room above a card in the ${view} stays once the mouse has left the page, though the card moves again`, async (t) => {
    await resting(
      t,
      50,
      35,
      async (page) => {
        await page.resize(1);
        const room = page.room();
        assert.ok(room > 0, "room above the card");
        await page.send(dom.document.documentElement, ["pointerleave"], {});
        await page.resize(2);
        assert.equal(page.room(), room);
      },
      "mouse",
    );
  });

  test(`a card that moves a little under a finger on Deny in the ${view} gets no room, though Allow once is near`, async (t) => {
    await resting(t, 115, 25, async (page) => {
      await page.resize(1);
      assert.equal(page.room(), 0);
    });
  });
}
