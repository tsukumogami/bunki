// A question that goes, or that a scroll or a request above it moves; and what a
// conversation keeps in place while neither a question nor a card shows. Only two
// of the keys that scroll are tried here: misclickscroll.test.tsx tries them all.
import { strict as assert } from "node:assert";
import { test } from "node:test";
import { FakeElement } from "./dom";
import { ACROSS, asked, AT_ONCE, card, dom, LATER, messages, PERMISSION, pickAt, question, SCROLLING_KEYS, task, waitingCore, withFocus, withPage } from "./misclick";

test("the room left above a question goes once it's answered and gone", async (t) => {
  const core = waitingCore();
  await withPage(t, core, async (page) => {
    await page.select("other");
    core.questions.set("other", question(2));
    await page.refresh();
    page.now += LATER;
    await page.clickAt(page.middle(page.button("Dismiss"), ACROSS.Deny));
    assert.equal(core.answers.length, 1);
    core.questions.delete("other");
    await page.refresh();
    const left = page.all((e) => e.hasClass("question-done"), "sentence that's left");
    assert.ok(left.parentNode instanceof FakeElement && left.parentNode.hasClass("question-over"));
  });
});

test("a conversation keeps the item being read, not the message box, until a question or a card shows", async (t) => {
  const core = waitingCore();
  core.items.set("alpha", messages(12));
  core.tasks = [task("alpha", 0)];
  await withPage(t, core, async (page) => {
    await page.select("alpha");
    await page.scrollTo(-60);
    const read = () => page.layout.rect(page.all((e) => e.getAttribute("data-item") === "m11", "item")).top;
    const before = read();
    core.items.set("alpha", messages(13));
    await page.refresh();
    assert.equal(read(), before);
  });
});

for (const name of ["Send answer", "Dismiss"] as const) {
  test(`the wheel, then a key that scrolls, on a question or not, with the wheel coasting on or not: ${name} takes no click, Enter or Space for 700 ms, and then does`, async (t) => {
    // The first two, since the permission card tries them all on the same guard.
    for (const [key, by] of SCROLLING_KEYS.slice(0, 2)) {
      for (const onCard of [true, false]) {
        for (const coasting of [true, false]) {
          for (const how of ["click", "Enter", " "]) {
            await asked(t, async (page, core, radios) => {
              page.now += LATER;
              await page.scrollTo(200);
              page.now += LATER;
              await pickAt(page, page.middle(radios[1]?.parentNode as FakeElement, 50));
              const answer = async () => {
                const el = page.button(name);
                if (how === "click") {
                  await page.clickAt(page.middle(el, name === "Dismiss" ? ACROSS.Deny : ACROSS["Allow once"]));
                } else {
                  await page.type(el, how);
                }
              };
              const what = `${key} pressed on ${onCard ? "the question" : "the page"}${coasting ? " as the wheel coasts on" : ""}, then ${how === " " ? "Space" : how}`;
              await page.scrollTo(210);
              page.now += 150;
              await page.keydown(onCard ? page.button(name) : dom.document.body, key);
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
            }, 8);
          }
        }
      }
    }
  });
}

for (const name of ["Send answer", "Dismiss"] as const) {
  test(`a question moved with no change to the page's elements, in mid-press or not: ${name} takes neither that press nor one within 700 ms, and then does`, async (t) => {
    withFocus(t);
    await asked(t, async (page, core, radios) => {
      // A font that arrives wraps the text of the permission card above, at the same width.
      core.tasks = [task("asks", 9, PERMISSION), task("other", 1, PERMISSION)];
      core.cards.set("other", card("r1", 3));
      await page.refresh();
      await page.scrollTo(250);
      page.now += LATER;
      await pickAt(page, page.middle(radios[1]?.parentNode as FakeElement, 50));
      const at = () => page.middle(page.button(name), name === "Dismiss" ? ACROSS.Deny : ACROSS["Allow once"]);
      page.now += LATER;
      const field = page.all((e) => e.getAttribute("id") === "message-text", "message text field");
      dom.document.activeElement = field;
      const before = page.layout.rect(page.button(name)).top;
      const on = await page.down(at());
      assert.equal(on, page.button(name));
      await page.resize(1);
      assert.notEqual(page.layout.rect(on).top, before, "the resize moved it");
      page.now += LATER;
      await page.up(on);
      assert.ok(dom.document.activeElement === field, "the focus goes back to the message box");
      assert.deepEqual(core.answers, [], "moved in mid-press");
      await page.resize(2);
      page.now += 699;
      await page.clickAt(at());
      assert.deepEqual(core.answers, [], "699 ms after the resize");
      page.now += 1;
      await page.clickAt(at());
      assert.equal(core.answers.length, 1, "700 ms after it");
    });
  });
}

for (const choices of [4, 8]) {
  test(`a request that comes above a question of ${choices} choices, with the person scrolled up and the pointer anywhere, leaves the line being read and answers nothing`, async (t) => {
    for (const up of [20, 60, 200]) {
      for (let y = 400; y <= 690; y += 29) {
        const core = waitingCore();
        core.items.set("other", messages(12));
        core.questions.set("other", question(choices));
        await withPage(t, core, async (page) => {
          await page.select("other");
          await page.turned(-up);
          const at = { x: 50, y };
          await page.point(at);
          const line = () => page.layout.rect(page.all((e) => e.getAttribute("data-item") === "m11", "m11")).top;
          const read = line();
          core.cards.set("other", card("r1", 3));
          await page.refresh();
          assert.equal(line(), read, `scrolled up ${up}, the pointer at ${y}`);
          page.now += AT_ONCE;
          await page.clickAt(at);
          assert.deepEqual(core.answers, [], `scrolled up ${up}, the pointer at ${y}`);
        });
      }
    }
  });
}
