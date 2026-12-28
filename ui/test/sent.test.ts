// Which of the messages the page sent still stand beside the record's items:
// each item is one message only, and a message goes once an item or the held
// strip shows it, never by the clock.
import { strict as assert } from "node:assert";
import { test } from "node:test";
import { SentMessages, settle, standing, type Shown } from "../src/sent";
import type { Held, Item } from "../src/types";

const PRESSED = Date.parse("2026-12-01T10:00:00.500Z");
const MINUTE = 60_000;

function item(id: string, text: string, afterPress: number, kind: Item["kind"] = "prompt"): Item {
  return { id, kind, text, time: new Date(PRESSED + afterPress).toISOString() };
}

function shown(items: Item[], over: Partial<Shown> = {}): Shown {
  return { items, earlier: false, working: false, held: undefined, ...over };
}

function strip(text: string, state: Held["state"] = "waiting"): Held {
  return { id: "m1", state, text, declined: [], created: "2026-12-01T10:00:01Z" };
}

// texts are the messages a conversation that shows this still adds itself.
function texts(sent: SentMessages, now: Shown, session = "a"): string[] {
  return standing(settle(sent.of(session), now)).map((m) => m.text);
}

test("a message stands from the press, and its item takes its place in the same draw", () => {
  const sent = new SentMessages();
  const id = sent.press("a", "fix it", PRESSED, undefined);
  assert.deepEqual(texts(sent, shown([])), ["fix it"]);
  assert.deepEqual(texts(sent, shown([item("i1", "fix it", 300)])), [], "also when the item comes before niwa's answer");
  sent.answered("a", id, "taken");
  assert.deepEqual(texts(sent, shown([])), ["fix it"]);
  assert.deepEqual(texts(sent, shown([item("i1", "fix it", 0)])), []);
});

test("the same text sent twice needs two items", () => {
  const sent = new SentMessages();
  sent.answered("a", sent.press("a", "go on", PRESSED, undefined), "taken");
  sent.answered("a", sent.press("a", "go on", PRESSED + 10, undefined), "taken");
  const one = shown([item("i1", "go on", 200)]);
  assert.deepEqual(texts(sent, one), ["go on"]);
  sent.take("a", one);
  assert.deepEqual(texts(sent, one), ["go on"], "the first item isn't taken for the second message later either");
  const both = shown([item("i1", "go on", 200), item("i2", "go on", 400)]);
  sent.take("a", both);
  assert.deepEqual(sent.of("a").messages, []);
});

test("an item from before the press isn't the message", () => {
  const sent = new SentMessages();
  sent.answered("a", sent.press("a", "go on", PRESSED, undefined), "taken");
  assert.deepEqual(texts(sent, shown([item("i1", "go on", -1)])), ["go on"]);
});

test("spaces and commands are matched as the record has them", () => {
  for (const [typed, there, kind] of [
    ["  fix it \n", "fix it", "prompt"],
    ["/review   the change ", "/review the change", "prompt"],
    ["/nosuch thing", "/nosuch", "unknown_command"],
  ] as const) {
    const sent = new SentMessages();
    sent.answered("a", sent.press("a", typed, PRESSED, undefined), "taken");
    // With another one waiting, only the same words will do.
    sent.answered("a", sent.press("a", "another", PRESSED, undefined), "taken");
    assert.deepEqual(texts(sent, shown([item("i1", there, 100, kind)])), ["another"], typed);
  }
});

test("a refused message goes, and the item that looked like it is free for the next one", () => {
  const sent = new SentMessages();
  const first = sent.press("a", "go on", PRESSED, undefined);
  const now = shown([item("i1", "go on", 200)]);
  sent.take("a", now);
  sent.answered("a", first, "failed");
  assert.deepEqual(sent.of("a"), { messages: [], taken: [] });
  sent.answered("a", sent.press("a", "go on", PRESSED + 100, undefined), "taken");
  assert.deepEqual(texts(sent, now), []);
});

test("a message a busy session takes up minutes later stands until then, whatever else arrives", () => {
  const sent = new SentMessages();
  sent.answered("a", sent.press("a", "and run the tests", PRESSED, undefined), "taken");
  const meanwhile = [
    item("i1", "the build is green again", 5_000),
    item("i2", "tests", 6_000),
    item("i3", "please look at this first, and run the tests of the other package after it", 90 * MINUTE),
  ];
  const busy = shown(meanwhile, { working: true, earlier: true });
  sent.take("a", busy);
  assert.deepEqual(texts(sent, busy), ["and run the tests"]);
  sent.take("a", shown([...meanwhile, item("i4", "and run the tests", 95 * MINUTE)]));
  assert.deepEqual(sent.of("a").messages, []);
});

test("the only message waiting is a prompt that has nearly its words", () => {
  const sent = new SentMessages();
  sent.answered("a", sent.press("a", "look at the picture", PRESSED, undefined), "taken");
  const now = shown([item("i1", "[image]\nlook at the  picture", 300)]);
  assert.deepEqual(texts(sent, now), []);
  sent.press("a", "look at the picture, please", PRESSED + 1, undefined);
  assert.equal(texts(sent, now).length, 2, "with a second one it could be either");
});

test("one nobody can tell about isn't shown, and takes its own item and not the next message's", () => {
  const sent = new SentMessages();
  sent.answered("a", sent.press("a", "go on", PRESSED, undefined), "unknown");
  assert.deepEqual(texts(sent, shown([])), []);
  sent.answered("a", sent.press("a", "go on", PRESSED + 10, undefined), "taken");
  assert.deepEqual(texts(sent, shown([item("i1", "go on", 20)])), []);
  assert.deepEqual(texts(sent, shown([item("i1", "go on", 5)])), ["go on"], "an item from before the second press is the first's");
});

test("a held message changes to the strip in one draw, before niwa's answer or after it", () => {
  const sent = new SentMessages();
  const id = sent.press("a", "then deploy", PRESSED, undefined);
  assert.deepEqual(texts(sent, shown([], { held: strip("then deploy") })), []);
  sent.answered("a", id, "held");
  assert.deepEqual(texts(sent, shown([])), ["then deploy"], "it stands until the strip is there");
  sent.take("a", shown([], { held: strip("then deploy") }));
  assert.deepEqual(sent.of("a").messages, []);
});

test("a second held message with the same words waits for the strip to hold both", () => {
  const sent = new SentMessages();
  const earlier = strip("go on");
  sent.answered("a", sent.press("a", "go on", PRESSED, earlier), "held");
  assert.deepEqual(texts(sent, shown([], { held: earlier })), ["go on"]);
  assert.deepEqual(texts(sent, shown([], { held: strip("go on\n\ngo on") })), []);
  const fresh = new SentMessages();
  fresh.answered("a", fresh.press("a", "go on", PRESSED, undefined), "held");
  fresh.answered("a", fresh.press("a", "go on", PRESSED + 1, undefined), "held");
  assert.deepEqual(texts(fresh, shown([], { held: earlier })), ["go on"]);
  assert.deepEqual(texts(fresh, shown([], { held: strip("go on again") })), ["go on", "go on"], "other words aren't it");
});

test("a held message withdrawn before niwa's answer is in the box only", () => {
  const sent = new SentMessages();
  const id = sent.press("a", "then deploy", PRESSED, undefined);
  sent.take("a", shown([], { held: strip("then deploy") }));
  assert.deepEqual(texts(sent, shown([])), []);
  sent.answered("a", id, "held");
  assert.deepEqual(sent.of("a").messages, []);
});

test("held messages sent as one before the strip was seen go with that prompt", () => {
  const sent = new SentMessages();
  sent.answered("a", sent.press("a", "first", PRESSED, undefined), "held");
  sent.answered("a", sent.press("a", "second", PRESSED + 1, undefined), "held");
  assert.deepEqual(texts(sent, shown([item("i1", "first\n\nsecond", -1)])), ["first", "second"], "not one from before");
  assert.deepEqual(texts(sent, shown([item("i1", "first\n\nsecond", 100)])), []);
});

test("a message the shown part of the record starts after goes once the session is done, not while it works", () => {
  const sent = new SentMessages();
  sent.answered("a", sent.press("a", "old one", PRESSED, undefined), "taken");
  const later = [item("i1", "something new", 30 * MINUTE)];
  assert.deepEqual(texts(sent, shown(later, { earlier: true, working: true })), ["old one"]);
  assert.deepEqual(texts(sent, shown(later, { earlier: false })), ["old one"], "the whole record is there and it isn't in it");
  assert.deepEqual(texts(sent, shown(later, { earlier: true })), []);
});

test("messages stay with their session", () => {
  const sent = new SentMessages();
  const id = sent.press("a", "for a", PRESSED, undefined);
  sent.press("b", "for b", PRESSED, undefined);
  sent.take("b", shown([item("i1", "for a", 100)]));
  sent.answered("b", id, "failed");
  assert.deepEqual(texts(sent, shown([])), ["for a"]);
  assert.deepEqual(texts(sent, shown([]), "b"), ["for b"]);
});

test("sends of a session go one after the other, and those of another don't wait", async () => {
  const sent = new SentMessages();
  const asked: string[] = [];
  let fail = (_: Error) => {};
  const first = sent.inTurn("a", () => {
    asked.push("a1");
    return new Promise<void>((_, reject) => {
      fail = reject;
    });
  });
  const second = sent.inTurn("a", async () => void asked.push("a2"));
  await sent.inTurn("b", async () => void asked.push("b1"));
  assert.deepEqual(asked, ["a1", "b1"]);
  fail(new Error("lost"));
  await assert.rejects(first);
  await second;
  assert.deepEqual(asked, ["a1", "b1", "a2"]);
});
