// A question that arrives, or that moves up into the place of a card; and a
// window made narrower or wider with the pointer on a card's or a question's
// button.
import { strict as assert } from "node:assert";
import { test } from "node:test";
import { act } from "react";
import { FakeElement, FakeEvent } from "./dom";
import { ACROSS, AT_ONCE, BUTTONS, card, FakeCore, LATER, linkFrom, MEANT, messages, Page, PERMISSION, pickAt, type Place, PLACES, question, range, task, waitingCore, withPage } from "./misclick";

const ASKS = { mark: "waiting", wait: { kind: "question", card: false } } as const;

// Where the pointer rests across: over Send answer, or over Dismiss. A choice
// is under both.
const SIDES = [ACROSS["Allow once"], ACROSS.Deny];

// untouched says nothing was sent and nothing is chosen, which would turn Send
// answer on.
function untouched(core: FakeCore, page: Page, where: string): void {
  assert.deepEqual(core.answers.filter((a) => a.startsWith("q1")), [], `${where}: nothing is sent`);
  assert.equal(page.button("Send answer").hasAttribute("disabled"), true, `${where}: nothing is chosen`);
}

for (const [kind, names] of [
  ["permission request", ["Allow once", "Deny"]],
  ["question", ["Send answer", "Dismiss"]],
] as const) {
  for (const [change, stacked] of [
    ["narrower, so that they stand one over the other", true],
    ["wider, so that they stand side by side again", false],
  ] as const) {
    for (const [where, midway] of [
      ["at the end", false],
      ["scrolled up", true],
    ] as const) {
      test(`the window made ${change}, with the pointer on a ${kind}'s button, ${where}: a press takes nothing`, async (t) => {
        for (const [nth, name] of names.entries()) {
          const core = waitingCore();
          core.items.set("asks", messages(12));
          if (kind === "question") {
            core.questions.set("asks", question(2));
          } else {
            core.cards.set("asks", card("r1", 3));
          }
          await withPage(t, core, async (page) => {
            page.layout.stacked = !stacked;
            await (midway ? page.midway("asks") : page.select("asks"));
            await page.frame();
            page.now += LATER;
            if (kind === "question") {
              // With a choice made, Send answer would send.
              await pickAt(page, page.middle(page.find((e) => e.localName === "label" && e.textContent.includes("Choice 0"))[0] as FakeElement, 50));
              assert.equal(page.button("Send answer").hasAttribute("disabled"), false, "a choice is made");
              page.now += LATER;
            }
            const at = page.middle(page.button(name), stacked ? 50 + 108 * nth : 50);
            assert.ok(page.layout.hit(at.x, at.y) === page.button(name), "the pointer rests on it");
            await page.point(at);
            page.layout.stacked = stacked;
            await page.resize(0);
            page.now += AT_ONCE;
            await page.clickAt(at);
            assert.deepEqual(core.answers, [], `${name}, clicked at once`);
            page.now += LATER;
            // Its own button may have stayed under the pointer; no other one comes there.
            const under = page.layout.hit(at.x, at.y);
            assert.ok(under.localName !== "button" || under === page.button(name), `${name}: not ${under.textContent}`);
          });
        }
      });
    }
  }
}

// A question is taller than a permission card's few lines, so its controls also
// land where the next messages' links were.
const MORE_LINKS = range(1, 4, 1).map(
  (n): Place => ({ name: `the link in message ${n + 1} from the newest`, mark: {}, items: 12, scroll: 0, target: linkFrom(n), tries: [] }),
);

for (const place of [...PLACES, ...MORE_LINKS]) {
  test(`a question arriving with the pointer on ${place.name}: it ${MEANT}`, async (t) => {
    for (const x of SIDES) {
      for (const choices of range(1, 8, 1)) {
        const core = new FakeCore();
        core.tasks = [task("alpha", 0, place.mark)];
        core.items.set("alpha", messages(place.items));
        await withPage(t, core, async (page) => {
          await page.select("alpha");
          await page.scrollTo(place.scroll);
          const at = page.middle(place.target(page), x);
          await page.point(at);
          core.tasks = [task("alpha", 0, ASKS)];
          core.questions.set("alpha", question(choices));
          await page.refresh();
          const where = `a question with ${choices} choices, the pointer at ${x}`;
          page.now += AT_ONCE;
          await pickAt(page, at);
          untouched(core, page, `${where}, clicked at once`);
          page.now += LATER;
          await pickAt(page, at);
          untouched(core, page, `${where}, clicked later without moving the pointer`);
        });
      }
    }
  });
}

for (const name of BUTTONS) {
  test(`a second click on ${name} as the question under the card moves up into its place: the question ${MEANT}`, async (t) => {
    for (const lines of range(1, 16, 1)) {
      const core = new FakeCore();
      core.tasks = [task("alpha", 0, PERMISSION)];
      core.items.set("alpha", messages(1));
      core.cards.set("alpha", card("r1", lines));
      core.questions.set("alpha", question(5));
      await withPage(t, core, async (page) => {
        await page.select("alpha");
        const at = page.middle(page.button(name), ACROSS[name]);
        core.cards.delete("alpha");
        await page.clickAt(at);
        assert.equal(core.answers.length, 1, "the permission request is answered");
        await page.refresh();
        assert.equal(page.find((e) => e.hasClass("permission-card")).length, 0, "its card is gone");
        const where = `the question that was under a card of ${lines} lines`;
        page.now += AT_ONCE;
        await pickAt(page, at);
        untouched(core, page, `${where}, clicked at once`);
        page.now += LATER;
        await pickAt(page, at);
        untouched(core, page, `${where}, clicked later without moving the pointer`);
      });
    }
  });
}

test("a click or a key press 650 milliseconds after a question arrives or moves does nothing, and a later one answers it", async (t) => {
  const core = waitingCore();
  core.items.set("other", messages(12));
  await withPage(t, core, async (page) => {
    await page.midway("other");
    core.questions.set("other", question(2));
    await page.refresh();
    await page.scrollTo(100);
    const dismiss = () => page.button("Dismiss");
    const early = async (when: string) => {
      page.now += 650;
      await page.clickAt(page.middle(dismiss(), ACROSS.Deny));
      await page.enter(dismiss());
      untouched(core, page, when);
    };
    await early("just arrived");
    page.now += LATER;
    core.tasks = [task("asks", 9, PERMISSION), task("other", 1, PERMISSION)];
    core.cards.set("other", card("r1", 3));
    const before = page.layout.rect(dismiss()).top;
    await page.refresh();
    assert.notEqual(page.layout.rect(dismiss()).top, before, "the card above moved it");
    // The line being read stayed, which left the buttons under the column's edge.
    // The question shows cut off there, and the button says that it waits. The
    // person scrolls to them, and the click comes 650 milliseconds after the move.
    const [asked, column] = [page.layout.rect(page.all((e) => e.hasClass("question-card"), "question card")), page.layout.rect(page.layout.region)];
    assert.ok(asked.top < column.bottom && page.layout.rect(page.button("Send answer")).bottom > column.bottom);
    assert.equal(page.all((e) => e.hasClass("to-newest"), "newest button").textContent, "Waiting on you");
    await page.turned(100);
    const on = page.middle(dismiss(), ACROSS.Deny);
    assert.ok(page.layout.hit(on.x, on.y) === dismiss(), "the click lands on Dismiss");
    await early("just moved");
    page.now += LATER;
    await pickAt(page, page.middle(page.all((e) => e.localName === "label" && e.textContent === "Choice 1", "Choice 1"), 50));
    await page.clickAt(page.middle(page.button("Send answer"), ACROSS["Allow once"]));
    assert.deepEqual(core.answers, ['q1 {"answer":"choose","picks":[{"question":0,"options":[1],"text":""}]}']);
  });
});

for (const [how, held] of [
  ["a dropped mouse press", 0],
  ["a dropped tap that ends once the question has settled", LATER],
] as const) {
  for (const name of ["Dismiss", "Choice 0"]) {
    test(`${how} on a question's ${name} leaves the focus in the message box, so typing on answers nothing`, async (t) => {
      const core = waitingCore();
      await withPage(t, core, async (page) => {
        await page.select("other");
        const box = page.all((e) => e.getAttribute("id") === "message-text", "message text field");
        Reflect.set(box, "value", "carry");
        await act(async () => {
          box.dispatchEvent(new FakeEvent("input"));
        });
        core.questions.set("other", question(2));
        await page.refresh();
        page.now += AT_ONCE;
        const pressed = page.all((e) => (e.localName === "button" || e.localName === "label") && e.textContent === name, name);
        const focused = await page.pressThenType(pressed, box, held, LATER);
        untouched(core, page, name);
        assert.ok(focused === box, "the press moved the focus");
        assert.equal(Reflect.get(page.all((e) => e.getAttribute("id") === "message-text", "message text field"), "value"), "carry on", "a letter was lost");
      });
    });
  }
}

test("typing in a question's own answer goes on as a permission card arrives above it, and no letter is lost", async (t) => {
  const core = waitingCore();
  core.items.set("other", messages(12));
  await withPage(t, core, async (page) => {
    await page.midway("other");
    core.questions.set("other", question(2));
    await page.refresh();
    page.now += LATER;
    const field = page.all((e) => e.localName === "textarea" && e.getAttribute("id") !== "message-text", "own answer");
    Reflect.set(field, "value", "carry");
    await act(async () => {
      field.dispatchEvent(new FakeEvent("input"));
    });
    core.tasks = [task("asks", 9, PERMISSION), task("other", 1, PERMISSION)];
    core.cards.set("other", card("r1", 3));
    await page.refresh();
    page.now += AT_ONCE;
    const focused = await page.pressThenType(page.button("Dismiss"), field, 0, AT_ONCE);
    assert.ok(focused === field, "the press moved the focus");
    assert.deepEqual(core.answers, []);
    const now = page.all((e) => e.localName === "textarea" && e.getAttribute("id") !== "message-text", "own answer");
    assert.ok(now === field, "it's still the same field");
    assert.equal(Reflect.get(now, "value"), "carry on");
  });
});
