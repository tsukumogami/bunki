// Which of the messages the page sent still stand beside the record's items:
// each item is one message only, and a message goes once an item or the held
// strip shows it, never by the clock.
import { strict as assert } from "node:assert";
import { test } from "node:test";
import { SentMessages, settle, standing, told, type Shown } from "../src/sent";
import type { Held, Item } from "../src/types";

const PRESSED = Date.parse("2026-12-01T10:00:00.500Z");
const MINUTE = 60_000;

function item(id: string, text: string, afterPress: number, kind: Item["kind"] = "prompt"): Item {
  return { id, kind, text, time: new Date(PRESSED + afterPress).toISOString() };
}

interface Now {
  earlier?: boolean;
  working?: boolean;
  held?: Held | undefined;
}

// shown is one read of the conversation and of the list.
function shown(items: Item[], { earlier = false, working = false, held }: Now = {}): Shown {
  return { items, earlier, task: { mark: working ? "working" : "your_turn", ...(held === undefined ? {} : { held }) } };
}

function strip(text: string, id = "m1", state: Held["state"] = "waiting"): Held {
  return { id, state, text, declined: [], created: "2026-12-01T10:00:01Z" };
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
  assert.deepEqual(ids(sent, one), [2], "the first item is the first message");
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
    item("i3", "and run the tests of the other package", 90 * MINUTE),
    item("i4", "Done.", 91 * MINUTE, "closing"),
  ];
  const busy = shown(meanwhile, { working: true, earlier: true });
  for (let i = 0; i < 9; i++) {
    sent.take("a", shown([...meanwhile], { working: true, earlier: true }));
  }
  assert.deepEqual(texts(sent, busy), ["and run the tests"]);
  sent.take("a", shown([...meanwhile, item("i5", "and run the tests", 95 * MINUTE)]));
  assert.deepEqual(sent.of("a").messages, []);
});

function ids(sent: SentMessages, now: Shown): number[] {
  return standing(settle(sent.of("a"), now)).map((m) => m.id);
}

const RESUMED = "This turn resumes your session to deliver a new message: words of another niwa.\n\n";

test("a message behind niwa's own words is the message, however long those are, and one behind other words isn't", () => {
  const sent = new SentMessages();
  for (const text of ["go on", "another"]) {
    sent.answered("a", sent.press("a", text, PRESSED, undefined), "taken");
  }
  const busy = { working: true };
  assert.deepEqual(texts(sent, shown([item("i1", `${RESUMED}go on`, 300)], busy)), ["another"]);
  assert.deepEqual(texts(sent, shown([item("i1", "first the docs\n\ngo on", 300)], busy)), ["go on", "another"]);
  assert.deepEqual(texts(sent, shown([item("i1", `${RESUMED}please go on`, 300)], busy)), ["go on", "another"]);
});

// reads takes in the same end of a conversation n times, each a read of its
// own, as the page does.
function reads(sent: SentMessages, n: number, items: Item[], over: Now = {}): Shown {
  let now = shown(items, over);
  for (let i = 0; i < n; i++) {
    now = shown([...items], over);
    sent.take("a", now);
  }
  return now;
}

const toldOf = (sent: SentMessages) => told(sent.of("a")).map((m) => m.text);

function sentTo(texts: string[]): SentMessages {
  const sent = new SentMessages();
  texts.forEach((text, i) => sent.answered("a", sent.press("a", text, PRESSED + i, undefined), "taken"));
  return sent;
}

const REWORDED = [item("p1", "quite other words", 200), item("c1", "done", 900, "closing")];

test("once the session is done, a message no item has the words of leaves, and the box says it was sent", () => {
  const sent = sentTo(["fix it"]);
  assert.deepEqual(texts(sent, reads(sent, 2, REWORDED)), ["fix it"], "two reads may both have an old mark");
  assert.deepEqual(texts(sent, reads(sent, 1, REWORDED)), []);
  assert.deepEqual(toldOf(sent), ["fix it"], "the one new prompt may have come from somewhere else");
  assert.deepEqual(sent.of("a").taken, [], "so it isn't taken for the message");
});

test("a session that works, or whose conversation goes on, isn't done", () => {
  const working = sentTo(["fix it"]);
  reads(working, 2, REWORDED);
  reads(working, 9, REWORDED, { working: true });
  assert.deepEqual(texts(working, reads(working, 2, REWORDED)), ["fix it"], "the count starts again");
  const going = sentTo(["fix it"]);
  for (let i = 0; i < 9; i++) {
    reads(going, 1, [...REWORDED, item(`m${i}`, "more", 1000 + i, "message")]);
  }
  assert.deepEqual(texts(going, shown(REWORDED)), ["fix it"]);
});

test("a turn that goes on in calls, or a list that isn't read again, doesn't show that the session is done", () => {
  const calls = sentTo(["fix it"]);
  for (let i = 1; i < 9; i++) {
    const burst: Item = { id: "b1", kind: "burst", calls: i, tools: ["Bash"] };
    reads(calls, 1, [item("p1", "from a terminal", 200), burst, { id: "p1:no-closing", kind: "no_closing" }]);
  }
  assert.deepEqual(texts(calls, shown([])), ["fix it"]);
  const stale = sentTo(["fix it"]);
  const { task } = shown([]);
  for (let i = 0; i < 9; i++) {
    stale.take("a", { ...shown([...REWORDED]), task });
  }
  assert.deepEqual(texts(stale, shown([])), ["fix it"]);
});

test("a session that waits, or that nobody knows about, isn't done", () => {
  for (const task of [{ mark: "waiting" }, { mark: "unknown" }, { mark: "gone" }, undefined] as const) {
    const sent = sentTo(["fix it"]);
    for (let i = 0; i < 9; i++) {
      sent.take("a", { ...shown([...REWORDED]), task: task && { ...task } });
    }
    assert.deepEqual(texts(sent, shown([])), ["fix it"], task?.mark);
  }
});

test("a command the record has as it was typed is that message, and one with other arguments isn't", () => {
  const there = [item("p1", "/review the change", 200), item("c1", "done", 900, "closing")];
  const same = sentTo(["/review   the change"]);
  assert.deepEqual(texts(same, reads(same, 3, there)), []);
  assert.deepEqual(toldOf(same), []);
  const other = sentTo(["/review the docs"]);
  reads(other, 3, there);
  assert.deepEqual(toldOf(other), ["/review the docs"]);
});

test("a prompt from before the press doesn't keep a message from being told", () => {
  const sent = sentTo(["fix it"]);
  assert.deepEqual(texts(sent, reads(sent, 3, [item("p0", "older", -10), ...REWORDED])), []);
  assert.deepEqual(toldOf(sent), ["fix it"]);
});

test("a session that has stopped is done, and one conversation under new lists isn't three reads", () => {
  const stopped = sentTo(["fix it"]);
  for (let i = 0; i < 3; i++) {
    stopped.take("a", { ...shown([...REWORDED]), task: { mark: "not_running" } });
  }
  assert.deepEqual(toldOf(stopped), ["fix it"]);
  const stale = sentTo(["fix it"]);
  const items = [...REWORDED];
  for (let i = 0; i < 9; i++) {
    stale.take("a", shown(items));
  }
  assert.deepEqual(texts(stale, shown([])), ["fix it"]);
});

test("what's settled stays as it is when it's drawn again, so nothing redraws for ever", () => {
  for (const items of [[item("c0", "done", -5, "closing")], REWORDED, [item("p0", "one more", 50), ...REWORDED]]) {
    const sent = sentTo(["fix it", "and this"]);
    for (let i = 0; i < 6; i++) {
      const now = shown([...items]);
      sent.take("a", now);
      assert.equal(settle(sent.of("a"), now), sent.of("a"));
    }
  }
});

test("one read drawn again and again is one read", () => {
  const sent = sentTo(["fix it"]);
  const now = shown(REWORDED);
  for (let i = 0; i < 9; i++) {
    sent.take("a", now);
  }
  assert.deepEqual(texts(sent, now), ["fix it"]);
});

test("without a turn that began after the press a message stands, however quiet the session is", () => {
  const sent = sentTo(["fix it"]);
  const before = [item("p0", "before", -500), item("c0", "done with that", 700, "closing")];
  assert.deepEqual(texts(sent, reads(sent, 9, before)), ["fix it"]);
  assert.deepEqual(toldOf(sent), []);
});

test("every message still open is told, whatever new prompts there are", () => {
  const two = sentTo(["fix it", "and test it"]);
  assert.deepEqual(texts(two, reads(two, 3, REWORDED)), []);
  assert.deepEqual(toldOf(two), ["fix it", "and test it"]);
  const twoPrompts = sentTo(["fix it"]);
  reads(twoPrompts, 3, [item("p0", "from a terminal", 100), ...REWORDED]);
  assert.deepEqual(toldOf(twoPrompts), ["fix it"]);
  const claimed = sentTo(["fix it", "and test it"]);
  reads(claimed, 3, [item("p1", "and test it", 300), item("c1", "done", 900, "closing")]);
  assert.deepEqual(toldOf(claimed), ["fix it"], "the only new prompt is another message's");
});

test("the box stops saying so at the next press, and when the item comes after all", () => {
  const sent = sentTo(["fix it", "and test it"]);
  reads(sent, 3, REWORDED);
  reads(sent, 1, [...REWORDED, item("p2", "fix it", 2000)]);
  assert.deepEqual(toldOf(sent), ["and test it"]);
  sent.press("a", "next", PRESSED + 3000, undefined);
  assert.deepEqual(toldOf(sent), []);
});

test("nothing is settled while another message is on its way, nor one pressed since", () => {
  const sent = sentTo(["fix it"]);
  const id = sent.press("a", "next", PRESSED + 5000, undefined);
  assert.deepEqual(texts(sent, reads(sent, 9, REWORDED)), ["fix it", "next"]);
  sent.answered("a", id, "taken");
  assert.deepEqual(texts(sent, reads(sent, 2, REWORDED)), ["fix it", "next"], "reads from before its answer don't count");
  assert.deepEqual(texts(sent, reads(sent, 1, REWORDED)), ["next"]);
  assert.deepEqual(toldOf(sent), ["fix it"]);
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
  assert.deepEqual(texts(sent, shown([])), [], "nor when bunki has sent it and the strip is gone");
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
  sent.back("a", "then deploy");
  assert.deepEqual(sent.of("a").messages, []);
  sent.answered("a", id, "held");
  assert.deepEqual(sent.of("a").messages, [], "its answer comes too late to bring it back");
});

test("of two sent with the same words, the first taken and the second held, the strip shows the second", () => {
  const sent = new SentMessages();
  const first = sent.press("a", "go on", PRESSED, undefined);
  const second = sent.press("a", "go on", PRESSED + 1, undefined);
  sent.answered("a", first, "taken");
  sent.answered("a", second, "held");
  const now = shown([], { working: true, held: strip("go on") });
  assert.deepEqual(ids(sent, now), [first]);
  sent.take("a", now);
  sent.back("a", "go on");
  assert.deepEqual(sent.of("a").messages.map((m) => m.id), [first], "withdrawn, it's in the box only");
});

test("a text sent again right after it was withdrawn is in the new strip, whatever the list still showed", () => {
  const sent = new SentMessages();
  const old = strip("go on", "m1");
  sent.answered("a", sent.press("a", "go on", PRESSED, old), "held");
  assert.deepEqual(texts(sent, shown([], { held: old })), ["go on"]);
  assert.deepEqual(texts(sent, shown([], { held: strip("go on", "m2") })), []);
  const returned = new SentMessages();
  returned.answered("a", returned.press("a", "go on", PRESSED, strip("go on", "m1", "returned")), "held");
  assert.deepEqual(texts(returned, shown([], { held: strip("go on", "m1", "delivered") })), ["go on"], "the strip shows neither");
  assert.deepEqual(texts(returned, shown([], { held: strip("go on", "m1") })), []);
});

test("a message whose words end an earlier held one waits for the strip to hold both", () => {
  const sent = new SentMessages();
  sent.answered("a", sent.press("a", "first this\n\ngo on", PRESSED, undefined), "held");
  sent.answered("a", sent.press("a", "go on", PRESSED + 1, undefined), "held");
  assert.deepEqual(texts(sent, shown([], { held: strip("first this\n\ngo on") })), ["go on"]);
  assert.deepEqual(texts(sent, shown([], { held: strip("first this\n\ngo on\n\ngo on") })), []);
});

test("a message sent after the strip had an earlier one of the page isn't counted twice", () => {
  const sent = new SentMessages();
  sent.answered("a", sent.press("a", "go on", PRESSED, undefined), "held");
  const one = strip("go on");
  sent.take("a", shown([], { held: one }));
  sent.answered("a", sent.press("a", "go on", PRESSED + 1, one), "held");
  assert.deepEqual(texts(sent, shown([], { held: one })), ["go on"]);
  assert.deepEqual(texts(sent, shown([], { held: strip("go on\n\ngo on") })), []);
  assert.deepEqual(texts(sent, shown([], { held: strip("go on", "m2") })), [], "the first was delivered, the second waits");
});

test("the item of a message the strip showed is its own, and not a later message's", () => {
  const sent = new SentMessages();
  const first = sent.press("a", "go on", PRESSED, undefined);
  sent.answered("a", first, "held");
  sent.take("a", shown([], { working: true, held: strip("go on") }));
  const second = sent.press("a", "go on", PRESSED + 10, undefined);
  sent.answered("a", second, "taken");
  assert.deepEqual(ids(sent, shown([item("i1", "go on", 20)], { working: true })), [second]);
  const other = new SentMessages();
  other.answered("a", other.press("a", "then deploy", PRESSED, undefined), "held");
  other.take("a", shown([], { held: strip("then deploy") }));
  other.answered("a", other.press("a", "fix it", PRESSED + 1, undefined), "taken");
  reads(other, 3, [item("i1", "then deploy", 100), item("c1", "deployed", 200, "closing")]);
  assert.deepEqual(toldOf(other), ["fix it"]);
});

test("a strip that is being sent shows the message too", () => {
  const sent = new SentMessages();
  sent.answered("a", sent.press("a", "go on", PRESSED, undefined), "held");
  assert.deepEqual(texts(sent, shown([], { held: strip("go on", "m1", "sending") })), []);
});

test("what a message on its way looked like doesn't outlast an answer that says otherwise", () => {
  const taken = new SentMessages();
  const one = taken.press("a", "go on", PRESSED, undefined);
  const now = shown([], { working: true, held: strip("go on") });
  taken.take("a", now);
  assert.deepEqual(texts(taken, now), []);
  taken.answered("a", one, "taken");
  assert.deepEqual(texts(taken, now), ["go on"], "the strip has another's words");
  const held = new SentMessages();
  const two = held.press("a", "go on", PRESSED, undefined);
  held.take("a", now);
  held.answered("a", two, "held");
  assert.deepEqual(texts(held, shown([], { working: true })), [], "the strip had it and is gone");
  const other = new SentMessages();
  const three = other.press("a", "go on", PRESSED, undefined);
  other.take("a", shown([item("i1", "go on", 1)]));
  other.answered("a", three, "held");
  assert.deepEqual(ids(other, shown([])), [three], "bunki has it, so the item was another's");
  assert.deepEqual(other.of("a").taken, []);
});

test("a message in the strip isn't settled, and one that was there isn't told", () => {
  const sent = new SentMessages();
  sent.answered("a", sent.press("a", "fix it", PRESSED, undefined), "held");
  reads(sent, 5, REWORDED, { held: strip("fix it") });
  assert.equal(sent.of("a").messages.length, 1, "the prompt there is another's");
  reads(sent, 5, [item("p0", "one more", 50), ...REWORDED]);
  assert.deepEqual(toldOf(sent), []);
  assert.deepEqual(texts(sent, shown([])), []);
});

test("back takes the newest of two with the same words, since the older one has gone to the session", () => {
  const sent = new SentMessages();
  const [first, second] = [0, 1].map((i) => {
    const id = sent.press("a", "go on", PRESSED + i, undefined);
    sent.answered("a", id, "held");
    sent.take("a", shown([], { working: true, held: strip("go on", `m${i}`) }));
    return id;
  });
  sent.press("a", "go on", PRESSED + 2, undefined);
  sent.back("a", "something\n\ngo on");
  assert.ok(!sent.of("a").messages.some((m) => m.id === second));
  assert.deepEqual(sent.of("a").messages.map((m) => m.id), [first, (second ?? 0) + 1], "one on its way stays");
});

test("held messages sent as one before the strip was seen go with that prompt", () => {
  const sent = new SentMessages();
  sent.answered("a", sent.press("a", "first", PRESSED, undefined), "held");
  sent.answered("a", sent.press("a", "second", PRESSED + 1, undefined), "held");
  assert.deepEqual(texts(sent, shown([item("i1", "first\n\nsecond", -1)])), ["first", "second"], "not one from before");
  assert.deepEqual(texts(sent, shown([item("i1", "first\n\nsecond", 100)])), []);
});

test("a message the shown part of the record starts after goes once the session is done, and the box says it was sent", () => {
  const later = [item("i1", "something new", 30 * MINUTE)];
  const sent = sentTo(["old one"]);
  assert.deepEqual(texts(sent, reads(sent, 9, later, { earlier: true, working: true })), ["old one"]);
  assert.deepEqual(texts(sent, reads(sent, 3, later, { earlier: true })), []);
  assert.deepEqual(toldOf(sent), ["old one"], "the prompt there may not be it");
  const reply = sentTo(["old one"]);
  reads(reply, 3, [item("c1", "done", 30 * MINUTE, "closing")], { earlier: true });
  assert.deepEqual(toldOf(reply), ["old one"]);
  const whole = sentTo(["old one"]);
  assert.deepEqual(texts(whole, reads(whole, 9, [item("c1", "done", 30 * MINUTE, "closing")])), ["old one"], "all of the record is there");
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
