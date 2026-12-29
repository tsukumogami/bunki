// A settled card that something moves while the pointer rests: a window's new
// size, a font, the page above it or its end. Then what a card that goes stops
// watching, and the rules in styles.css that a card's place relies on.
import { strict as assert } from "node:assert";
import { readFileSync } from "node:fs";
import { test } from "node:test";
import { act } from "react";
import { readStylesheet, type CssNode } from "../scripts/css.mjs";
import { FakeElement, FakeEvent } from "./dom";
import { ACROSS, BUTTONS, card, dom, FakeCore, FakeResizeObserver, fonts, LATER, longAgo, messages, movingCard, Page, PERMISSION, resizes, settle, SETTLED, STILL, task, waitingCore, withPage, WS } from "./misclick";

for (const name of BUTTONS) {
  for (const view of ["conversation", "Waiting screen"]) {
    const { settled, still } = movingCard(name, view);

    test(`a window resize that moves a settled card in the ${view}: ${name} ${STILL}, and answers 700 ms on`, async (t) => {
      await settled(t, 35, async (page, core, at) => {
        await page.resize(1);
        await still(page, core, at, "a resize");
        await page.resize(4);
        page.now += SETTLED - 1;
        await page.clickAt(page.middle(page.button(name), ACROSS[name]));
        assert.deepEqual(core.answers, [], "699 ms after the resize");
        page.now += 1;
        await page.clickAt(page.middle(page.button(name), ACROSS[name]));
        assert.equal(core.answers.length, 1, "700 ms after it");
      });
    });

    test(`a font that arrives before the last one and moves a card in the ${view}: ${name} ${STILL}`, async (t) => {
      await settled(t, 35, async (page, core, at) => {
        page.layout.wrapped = 1;
        await page.frame();
        await still(page, core, at, "one font of several");
      });
    });

    test(`a font that moved a card in the ${view} takes a deliberate click 700 ms on, before the last font is there: ${name}`, async (t) => {
      await settled(t, 35, async (page, core) => {
        page.layout.wrapped = 1;
        await page.frame();
        page.now += SETTLED;
        await page.clickAt(page.middle(page.button(name), ACROSS[name]));
        assert.equal(core.answers.length, 1);
      });
    });

    test(`a font that moves a card in the ${view} as the person scrolls: ${name} ${STILL}`, async (t) => {
      await settled(t, 35, async (page, core, at) => {
        page.layout.wrapped = 1;
        await page.scrollTo(4);
        await page.frame();
        await page.fontsArrive(1);
        await still(page, core, at, "a font as the wheel turned");
      });
    });

    // The Waiting screen here is too short to scroll that far.
    if (view === "conversation") {
      test(`a scroll that makes up for a font above the buttons: ${name} takes a deliberate click at once`, async (t) => {
        await settled(t, 15, async (page, core) => {
          page.layout.under = 400;
          await page.scrollTo(100);
          page.now += LATER;
          const at = page.middle(page.button(name), ACROSS[name]);
          await page.point(at);
          const { top } = page.layout.rect(page.button(name));
          page.layout.wrapped = 1;
          await page.shifted(20);
          await page.frame();
          assert.equal(page.layout.rect(page.button(name)).top, top, "the button stays where it was");
          await page.clickAt(at);
          assert.equal(core.answers.length, 1);
        });
      });
    }

    test(`a click before the page has drawn what moved a card in the ${view}: ${name} ${STILL}`, async (t) => {
      await settled(t, 35, async (page, core, at) => {
        page.layout.wrapped = 1;
        await still(page, core, at, "a move not drawn yet");
      });
    });

    test(`a finger that taps where a card then comes in the ${view}: ${name} ${STILL}, and takes a tap on it at 700 ms`, async (t) => {
      const core = waitingCore();
      core.items.set("asks", messages(12));
      core.cards.set("asks", card("r1", 2));
      await withPage(t, core, async (page) => {
        await page.show(view);
        page.now += LATER;
        const at = page.middle(page.button(name), ACROSS[name]);
        core.cards.set("asks", card("r2", 2));
        await page.tap(at);
        assert.equal(core.answers.length, 1, "a whole tap on a settled card answers");
        await page.refresh();
        page.now += LATER;
        await page.tap(at);
        assert.equal(core.answers.length, 1, `the next card's ${name}, ${STILL} where the finger was`);
        core.cards.set("asks", card("r3", 2));
        await page.refresh();
        page.now += SETTLED;
        await page.tap(page.middle(page.button(name), ACROSS[name]));
        assert.equal(core.answers.length, 2, "a tap on the button itself, 700 ms on");
      });
    });

    test(`a mouse that has left the page leaves no room above a card in the ${view} for ${name}`, async (t) => {
      await settled(t, 15, async (page, core) => {
        await act(async () => {
          dom.document.documentElement.dispatchEvent(new FakeEvent("pointerleave"));
        });
        core.cards.set("asks", card("r2", 3));
        await page.refresh();
        assert.equal(page.room(), 0);
      });
    });

    test(`the next request's card in the ${view}: ${name} takes no press for 700 ms, and a click or a key at 700 ms`, async (t) => {
      for (const how of ["a click", "a key"]) {
        await settled(t, 15, async (page, core) => {
          core.cards.set("asks", card("r2", 3));
          await page.refresh();
          const press = async () => {
            const el = page.button(name);
            await (how === "a click" ? page.clickAt(page.middle(el, ACROSS[name])) : page.enter(el));
          };
          page.now += SETTLED - 1;
          await press();
          assert.deepEqual(core.answers, [], `${how} at 699 ms`);
          page.now += 1;
          await press();
          assert.equal(core.answers.length, 1, `${how} at 700 ms`);
        });
      }
    });

    test(`a key held down so that it repeats in the ${view}: ${name} takes nothing, and the next press answers`, async (t) => {
      await settled(t, 15, async (page, core) => {
        const el = page.button(name);
        await act(async () => {
          for (let i = 0; i < 3; i++) {
            el.dispatchEvent(new FakeEvent("keydown", { timeStamp: page.now, key: "Enter", repeat: true }));
            el.dispatchEvent(new FakeEvent("click", { timeStamp: page.now }));
          }
        });
        await settle();
        assert.deepEqual(core.answers, []);
        await page.enter(el);
        assert.equal(core.answers.length, 1);
      });
    });
  }

  test(`a refresh of a scrolled conversation after a font left room above the card: ${name} ${STILL}`, async (t) => {
    const core = waitingCore();
    core.items.set("asks", messages(40));
    core.cards.set("asks", card("r1", 40));
    await withPage(t, core, async (page) => {
      await page.midway("asks");
      await page.scrollTo(300);
      await page.frame();
      page.now += LATER;
      const at = { x: ACROSS[name], y: page.layout.rect(page.button(name)).top + 35 };
      await page.point(at);
      page.layout.wrapped = 1;
      await page.frame();
      assert.ok(page.room() > 0, "the font leaves room above the card");
      const top = page.layout.rect(page.button(name)).top;
      await page.refresh();
      assert.equal(page.layout.rect(page.button(name)).top, top, "the refresh doesn't move the button");
      page.now += LATER;
      await page.clickAt(at);
      assert.deepEqual(core.answers, []);
    });
  });

  // The first is there before the card. The second comes after it, straight into
  // the region, which stays as high as it is.
  for (const what of ["an entry", "a line added later"]) {
    test(`${what} above a card on the Waiting screen that gets taller with no change to the page: ${name} has room before anything is pressed`, async (t) => {
      const core = waitingCore();
      core.tasks = [task("asks", 9, PERMISSION), task("other", 1, PERMISSION)];
      core.cards.set("other", card("r1", 3));
      await withPage(t, core, async (page) => {
        await page.show("Waiting screen");
        await page.frame();
        const el = page.button(name);
        const { region } = page.layout;
        const line = dom.document.createElement("p");
        let above = page.find((e) => e.hasClass("waiting-card"))[0] as FakeElement;
        if (what === "a line added later") {
          await act(async () => {
            region.insertBefore(line, region.firstChild);
          });
          await page.frame();
          above = line;
        }
        assert.ok(!above.contains(el));
        page.now += LATER;
        const { top } = page.layout.rect(el);
        await page.point({ x: ACROSS[name], y: top + 35 });
        page.layout.taller.set(above, 20);
        assert.equal(page.layout.rect(el).top, top + 20, "it moves the card");
        await page.frame();
        assert.ok(page.room(el) > 0);
        line.remove();
      }, longAgo);
    });
  }

  test(`a page that gets shorter near its end leaves no more room than the pointer needs: ${name}`, async (t) => {
    const core = waitingCore();
    core.items.set("asks", messages(40));
    core.cards.set("asks", card("r1", 40));
    await withPage(t, core, async (page) => {
      await page.show("Waiting screen");
      // A new card under the pointer gets room above it.
      await page.scrollTo(9999);
      await page.point({ x: ACROSS[name], y: page.layout.rect(page.button(name)).top + 29 });
      core.cards.set("asks", card("r2", 40));
      await page.refresh();
      // The page is 20 pixels from its end, and the pointer 13 above a button,
      // as the card's text loses 4 lines and the browser scrolls back.
      await page.scrollTo(9999);
      await page.turned(-20);
      page.now += LATER;
      const at = { x: ACROSS[name], y: page.layout.rect(page.button(name)).top - 13 };
      await page.point(at);
      core.cards.set("asks", card("r2", 36));
      await page.refresh();
      assert.equal(page.layout.rect(page.button(name)).top - at.y, 9, "the 8 pixels a mouse gets, and one more");
    });
  });

  test(`a page that gets shorter near its end, with room above the card: ${name} ${STILL}`, async (t) => {
    // short is how far the page is from its end. The shorter page moves the
    // buttons up by that much and no more, since it's scrolled back, and then
    // taking the room away can't move them any further.
    for (const view of ["conversation", "Waiting screen"]) {
      for (const short of [15, 20, 30, 38]) {
        // Never as far as to where the button already is.
        for (const into of [2, 7, 14]) {
          const core = waitingCore();
          // A new card that a conversation can't hold shows from its start, with
          // its buttons out of view.
          const lines = view === "conversation" ? 20 : 40;
          core.items.set("asks", messages(40));
          core.cards.set("asks", card("r1", lines));
          await withPage(t, core, async (page) => {
            await page.show(view);
            await page.scrollTo(9999);
            // The next card takes the place of the first, with room so its
            // buttons are clear of the pointer.
            // At a conversation's end the room is under the card, and the buttons
            // go up.
            await page.point({ x: ACROSS[name], y: page.layout.rect(page.button(name)).top + (view === "conversation" ? 8 : 29) });
            core.cards.set("asks", card("r2", lines));
            await page.refresh();
            assert.ok(page.room() > 30, `room above the card, ${page.room()}`);
            await page.scrollTo(9999);
            await page.turned(-short);
            page.now += LATER;
            const at = { x: ACROSS[name], y: page.layout.rect(page.button(name)).top - short + into };
            await page.point(at);
            core.cards.set("asks", card("r2", lines - 4));
            await page.refresh();
            page.now += LATER;
            await page.clickAt(at);
            assert.deepEqual(core.answers, [], `${view}, ${short} pixels from the end, ${into} into the button: ${STILL}`);
          });
        }
      }
    }
  });

  // A conversation's column gives or takes what the page needs over it, so what
  // comes or goes there leaves the card where it is. On the Waiting screen the setup
  // band still moves it.
  test(`a header line, the "Started" notice or the setup band leaves a conversation's card in its place: ${name} takes a click at once, and on the Waiting screen the band moves it: ${name} ${STILL}`, async (t) => {
    const workspaces = (failing: boolean) => ({
      schema: "bunki.workspaces/v1",
      state: "ready",
      workspaces: [{ name: "ws", root: WS, skills: true }],
      setup: failing ? [{ id: "claude-sign-in", state: "unknown", sentence: "Claude Code may not be signed in.", fix: [] }] : [],
    });
    // Each gets the page ready and gives how to move the card once it's
    // settled.
    type Mover = (page: Page, core: FakeCore) => Promise<() => Promise<void>>;
    const started: Mover = async (page, core) => {
      core.starts = task("fresh", 10, PERMISSION);
      core.cards.set("fresh", card("r9", 3));
      await page.press(page.all((e) => e.hasClass("rail-new"), "New session"));
      const field = page.all((e) => e.getAttribute("id") === "new-task-text", "request field");
      Reflect.set(field, "value", "Tidy the notes.");
      await act(async () => {
        field.dispatchEvent(new FakeEvent("input"));
      });
      await act(async () => {
        page.all((e) => e.localName === "form" && e.contains(field), "form").dispatchEvent(new FakeEvent("submit"));
      });
      await settle();
      assert.ok(page.root.textContent.includes("Started."), "the notice shows");
      return async () => {
        core.items.set("fresh", messages(1));
        await page.refresh();
        assert.ok(!page.root.textContent.includes("Started."), "the notice is gone");
      };
    };
    const movers: Record<string, Mover> = {
      "a header line": async (page, core) => {
        await page.select("asks");
        return async () => {
          core.tasks = [task("asks", 9, PERMISSION)];
          await page.refresh();
        };
      },
      "the Started notice": started,
      "a Started notice that wraps": async (page, core) => {
        await started(page, core);
        return async () => {
          page.layout.noticed = 20;
          await page.frame();
        };
      },
      "the setup band": async (page, core) => {
        await page.select("asks");
        return bandGoes(page, core);
      },
      "the setup band over the Waiting screen": async (page, core) => {
        await page.show("Waiting screen");
        return bandGoes(page, core);
      },
    };
    const bandGoes = (page: Page, core: FakeCore) => async () => {
      core.workspaces = workspaces(false);
      await page.press(page.all((e) => e.hasClass("setup-check"), "Check again"));
      assert.equal(page.find((e) => e.hasClass("setup-band")).length, 0, "the band is gone");
    };
    const bridge = {
      observe: () => {},
      listed: () => {},
      onSelect: () => () => {},
      notificationsOff: async () => false,
      onNotificationsOff: () => () => {},
      recheck: async () => {},
      githubSignIn: async () => "signed-in" as const,
    };
    for (const [what, prepare] of Object.entries(movers)) {
      let by = 0;
      // The first pass measures how far the card goes; in the second the
      // pointer rests where the button then comes.
      for (const pass of ["measured", "pressed"]) {
        const core = waitingCore();
        const waiting = what === "the setup band over the Waiting screen";
        core.workspaces = workspaces(what.startsWith("the setup band"));
        core.tasks = [task("asks", 9, waiting ? PERMISSION : {})];
        core.cards.set("asks", card("r1", 3));
        await withPage(
          t,
          core,
          async (page) => {
            const move = await prepare(page, core);
            await page.frame();
            page.now += LATER;
            const top = page.layout.rect(page.button(name)).top;
            const at = { x: ACROSS[name], y: top + by + 15 };
            if (pass === "pressed") {
              await page.point(at);
            }
            await move();
            if (!waiting) {
              assert.equal(page.layout.rect(page.button(name)).top, top, `${what} leaves the card in its place`);
              await page.clickAt({ x: ACROSS[name], y: top + 15 });
              assert.equal(core.answers.length, 1, `${what}: a click at once`);
              return;
            }
            if (pass === "measured") {
              by = page.layout.rect(page.button(name)).top - top;
              assert.notEqual(by, 0, `${what} moves the card`);
              return;
            }
            // A press on the button itself waits too.
            page.now += SETTLED - 1;
            await page.enter(page.button(name));
            assert.deepEqual(core.answers, [], `moved by ${what}: a key 699 ms on`);
            page.now += LATER;
            await page.clickAt(at);
            assert.deepEqual(core.answers, [], `moved by ${what}: ${STILL}`);
          },
          undefined,
          { bridge },
        );
      }
    }
  });
}

test("a card that goes takes every listener it added with it", async (t) => {
  // on counts the listeners there are, by the kind of event.
  const on = new Map<string, number>();
  for (const [where, target] of Object.entries({ document: dom.document, fonts, window: resizes })) {
    for (const [how, by] of [
      ["addEventListener", 1],
      ["removeEventListener", -1],
    ] as const) {
      const real = (target as unknown as EventTarget)[how];
      t.mock.method(target as unknown as EventTarget, how, function (this: EventTarget, ...args: Parameters<EventTarget["addEventListener"]>) {
        const kind = `${where} ${args[0]}`;
        on.set(kind, (on.get(kind) ?? 0) + by);
        real.apply(this, args);
      });
    }
  }
  const core = waitingCore();
  await withPage(t, core, async (page) => {
    await page.select("asks");
    const before = new Map(on);
    const observers = FakeResizeObserver.all.size;
    core.cards.set("asks", card("r1", 3));
    await page.refresh();
    for (const kind of ["document wheel", "document keydown", "document scroll", "document pointerup", "fonts loadingdone", "window resize"]) {
      assert.equal(on.get(kind), (before.get(kind) ?? 0) + 1, `the card listens for ${kind}`);
    }
    assert.equal(FakeResizeObserver.all.size, observers + 1);
    core.cards.delete("asks");
    await page.refresh();
    assert.equal(page.find((e) => e.hasClass("permission-card")).length, 0, "the card is gone");
    for (const [kind, n] of on) {
      assert.equal(n, before.get(kind) ?? 0, `listeners left for ${kind}`);
    }
    assert.equal(FakeResizeObserver.all.size, observers);
  });
});

test("a card that goes stops watching the page for changes", async (t) => {
  // The tests' DOM keeps the observers that are watching.
  const { watching } = MutationObserver as unknown as { watching: ReadonlySet<unknown> };
  const core = waitingCore();
  await withPage(t, core, async (page) => {
    await page.select("asks");
    const before = watching.size;
    core.cards.set("asks", card("r1", 3));
    await page.refresh();
    assert.equal(watching.size, before + 1, "the card watches");
    core.cards.delete("asks");
    await page.refresh();
    assert.equal(page.find((e) => e.hasClass("permission-card")).length, 0, "the card is gone");
    assert.equal(watching.size, before);
  });
});

test("the browser's own scroll anchoring, which could bring a button under a still pointer, is off wherever a card shows", () => {
  const rules = readStylesheet(readFileSync("src/styles.css", "utf8"), "src/styles.css").filter(
    (n): n is Extract<CssNode, { type: "rule" }> => n.type === "rule" && n.media === null,
  );
  for (const view of [".conversation", ".home"]) {
    const set = rules.filter((r) => r.selectors.includes(view)).flatMap((r) => r.declarations.filter((d) => d.property === "overflow-anchor"));
    assert.equal(set.at(-1)?.value, "none", view);
  }
});

test("a card's two buttons wrap in a conversation and on the Waiting screen, in their order, and only there", () => {
  const rules = readStylesheet(readFileSync("src/styles.css", "utf8"), "src/styles.css").filter((n): n is Extract<CssNode, { type: "rule" }> => n.type === "rule");
  const wrapping = rules.filter((r) => r.selectors.some((s) => /actions$/.test(s)) && r.declarations.some((d) => d.property === "flex-wrap"));
  assert.deepEqual(
    wrapping.map((r) => [r.media, r.selectors, r.declarations.map((d) => [d.property, d.value])]),
    [
      [null, [".conversation-cards .actions", ".conversation-cards .question-actions"], [["flex-wrap", "wrap"]]],
      [null, [".waiting-card .permission-card .actions"], [["flex-wrap", "wrap"]]],
    ],
  );
});
