// A card under the button to the newest end, as that button comes, changes or
// goes.
import { strict as assert } from "node:assert";
import { test } from "node:test";
import { FakeElement } from "./dom";
import { ACROSS, AT_ONCE, type ButtonName, BUTTONS, dom, FakeCore, LATER, Page, type Point, question, roomLeft, SETTLED, twoWait, withFocus, withPage } from "./misclick";

// lidOver has a request's button stand under the button to the newest end, as in a
// narrow window, and the pointer rest on that one, over the request's.
async function lidOver(page: Page, name: ButtonName, says: string, x: number = ACROSS[name], end = name === "Deny" ? 210 : 100): Promise<Point> {
  page.layout.lidEnd = end;
  const edge = page.layout.rect(page.layout.region).bottom;
  await page.turned(page.layout.rect(page.button(name)).bottom - (edge - 8));
  page.now += LATER;
  const at = page.middle(page.button(name), x);
  assert.ok(page.layout.hit(at.x, at.y) === page.button(says), `the pointer rests on ${says}`);
  await page.point(at);
  return at;
}

const lidOf = (page: Page) => page.find((e) => e.hasClass("to-newest"))[0];

// overIt types an answer and has the question end, which leaves a card that only
// keeps the words.
async function overIt(core: FakeCore, page: Page): Promise<void> {
  const answer = page.find((e) => e.localName === "textarea" && e.getAttribute("id") !== "message-text")[0] as FakeElement;
  Reflect.set(answer, "value", "MariaDB, please");
  await page.send(answer, ["input"], {});
  core.questions.delete("alpha");
  await page.refresh();
}

for (const says of ["Waiting on you", "Newest messages"]) {
  for (const name of BUTTONS) {
    test(`${says} going away by itself from over ${name}: a press meant for it answers nothing`, async (t) => {
      const core = twoWait();
      await withPage(t, core, async (page) => {
        await page.select("alpha");
        if (says === "Newest messages") {
          await overIt(core, page);
        }
        const at = await lidOver(page, name, says);
        if (says === "Waiting on you") {
          core.questions.delete("alpha");
          await page.refresh();
        } else {
          await page.enter(page.button("Close"));
        }
        // The room lowers the request's button, partly out of view, so the button to
        // the newest end comes back over it and a press does what it was meant for.
        assert.ok(roomLeft(page) > 0, "room is left");
        assert.ok(page.layout.hit(at.x, at.y) !== page.button(name), `${name} isn't under the pointer`);
        page.now += AT_ONCE;
        await page.clickAt(at);
        assert.deepEqual(core.answers, [], "clicked at once");
        page.now += LATER;
        await page.clickAt(at);
        assert.deepEqual(core.answers, [], "clicked later without moving the pointer");
        page.now += LATER;
        await page.clickAt(page.middle(page.button(name), ACROSS[name]));
        assert.equal(core.answers.length, 1, "a press on the button itself answers");
      });
    });
  }
}

// The part of Allow once is narrower than a finger's room, so the button still
// stands close to all of it.
for (const [name, end, x] of [["Deny", 250, 130], ["Allow once", 125, 3]] as const) {
  test(`Newest messages turning into the narrower Waiting on you uncovers a part of ${name}: a press there answers nothing`, async (t) => {
    const core = twoWait();
    await withPage(t, core, async (page) => {
      await page.select("alpha");
      await overIt(core, page);
      const at = await lidOver(page, name, "Newest messages", x, end);
      core.questions.set("alpha", { ...question(5), id: "q2" });
      await page.refresh();
      assert.equal(lidOf(page)?.textContent, "Waiting on you");
      page.now += AT_ONCE;
      await page.clickAt(at);
      assert.deepEqual(core.answers, [], "clicked at once");
      page.now += LATER;
      await page.clickAt(at);
      assert.deepEqual(core.answers, [], "clicked later without moving the pointer");
    });
  });
}

test("Waiting on you going away by itself with the mouse beside it and beside Deny leaves the card in its place", async (t) => {
  const core = twoWait();
  await withPage(t, core, async (page) => {
    page.layout.under = 60;
    await page.select("alpha");
    const deny = () => page.layout.rect(page.button("Deny"));
    page.layout.lidEnd = deny().right + 10 + 110;
    await page.turned(deny().bottom - (page.layout.rect(page.layout.region).bottom - 8));
    page.now += LATER;
    await page.point({ x: deny().right + 5, y: page.middle(page.button("Deny"), 0).y });
    const before = deny().top;
    core.questions.delete("alpha");
    await page.refresh();
    assert.ok(lidOf(page) === undefined, "it's gone");
    assert.equal(deny().top, before, "Deny stays where it was");
    assert.equal(roomLeft(page), 0, "no room is left");
  });
});

// A finger's tap that lands on no button goes to one close by.
for (const [name, where] of [["Deny", "beside"], ["Deny", "under"], ["Allow once", "under"]] as const) {
  test(`Waiting on you going away from close ${where} ${name}: a tap meant for it answers nothing`, async (t) => {
    const core = twoWait();
    await withPage(t, core, async (page) => {
      // Something under the cards, so the request stays where it is as the question goes.
      page.layout.under = 60;
      await page.select("alpha");
      const button = () => page.layout.rect(page.button(name));
      const edge = page.layout.rect(page.layout.region).bottom;
      const lid = () => page.layout.rect(lidOf(page)?.childNodes[0] as FakeElement);
      page.layout.lidEnd = where === "beside" ? button().right + 4 + 110 : button().right;
      await page.turned(button().bottom - (edge - (where === "beside" ? 8 : 8 + 30 + 4)));
      page.now += LATER;
      const at = where === "beside" ? { x: lid().left + 3, y: page.middle(page.button(name), 0).y } : { x: ACROSS[name], y: lid().top + 3 };
      assert.ok(page.layout.hit(at.x, at.y) === page.button("Waiting on you"), "it's there");
      core.questions.delete("alpha");
      await page.refresh();
      assert.ok(lidOf(page) === undefined, "it's gone");
      page.now += SETTLED - 50;
      await page.tap(at);
      assert.deepEqual(core.answers, [], "tapped at once");
      page.now += LATER;
      await page.tap(page.middle(page.button(name), ACROSS[name]));
      assert.equal(core.answers.length, 1, "a tap on the button itself answers");
    });
  });
}

for (const name of BUTTONS) {
  for (const how of ["pressed", "scrolled away with the wheel"]) {
    test(`Waiting on you ${how} from over ${name}: the card takes no press for 700 ms and stays where that put it`, async (t) => {
      const core = twoWait();
      core.questions.clear();
      await withPage(t, core, async (page) => {
        await page.select("alpha");
        await page.scrollTo(-60);
        page.layout.lidEnd = name === "Deny" ? 210 : 100;
        page.now += LATER;
        const at = page.middle(lidOf(page)?.childNodes[0] as FakeElement, ACROSS[name]);
        await page.point(at);
        await (how === "pressed" ? page.clickAt(at) : page.turned(60));
        assert.ok(lidOf(page) === undefined, "it's gone");
        assert.ok(page.layout.hit(at.x, at.y) === page.button(name), `${name} is under the pointer`);
        assert.equal(roomLeft(page), 0, "no room is left");
        page.now += SETTLED - 10;
        await page.clickAt(at);
        assert.deepEqual(core.answers, [], "clicked too soon");
        page.now += LATER;
        await page.clickAt(at);
        assert.equal(core.answers.length, 1, "clicked later");
      });
    });
  }
}

test("the button to the newest end takes no press for 700 ms after it comes", async (t) => {
  const core = twoWait();
  core.questions.clear();
  await withPage(t, core, async (page) => {
    await page.select("alpha");
    await page.scrollTo(-60);
    const at = page.middle(lidOf(page)?.childNodes[0] as FakeElement, 750);
    page.now += SETTLED - 10;
    await page.clickAt(at);
    assert.ok(lidOf(page) !== undefined, "too soon: the view stays");
    page.now += 20;
    await page.clickAt(at);
    assert.ok(lidOf(page) === undefined, "it went to the end");
  });
});

test("the button to the newest end going away with the focus gives it to the conversation's column, where Enter answers nothing", async (t) => {
  withFocus(t);
  const core = twoWait();
  core.questions.clear();
  await withPage(t, core, async (page) => {
    await page.select("alpha");
    await page.scrollTo(-60);
    (lidOf(page)?.childNodes[0] as FakeElement).focus();
    await page.shifted(60);
    assert.ok(lidOf(page) === undefined, "the End key took the view there");
    const on = dom.document.activeElement;
    assert.ok(on === page.layout.region, `the focus is on ${on?.localName}.${on?.className}`);
    page.now += LATER;
    await page.enter(on as FakeElement);
    assert.deepEqual(core.answers, []);
    // Without the focus on it, nothing takes the focus from where it is.
    await page.scrollTo(-60);
    const field = page.all((e) => e.getAttribute("id") === "message-text", "message text field");
    field.focus();
    await page.shifted(60);
    assert.ok(lidOf(page) === undefined && dom.document.activeElement === field, "the focus stays in the message box");
  });
});

test("a key that scrolls, pressed on the main area, goes to the conversation's column, and any other doesn't", async (t) => {
  withFocus(t);
  const core = twoWait();
  await withPage(t, core, async (page) => {
    await page.select("alpha");
    for (const [key, goes] of [["PageUp", true], ["End", true], [" ", true], ["a", false], ["Enter", false]] as const) {
      page.layout.main.focus();
      await page.keydown(page.layout.main, key);
      assert.ok(dom.document.activeElement === (goes ? page.layout.region : page.layout.main), key);
    }
    const field = page.all((e) => e.getAttribute("id") === "message-text", "message text field");
    field.focus();
    await page.keydown(field, "End");
    assert.ok(dom.document.activeElement === field, "a key in the message box stays there");
  });
});
