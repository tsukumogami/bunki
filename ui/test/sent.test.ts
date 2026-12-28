// Which of the messages the page sent still stand beside the record's items:
// each item is one message only, and a message goes once an item or the held
// strip shows it, never by the clock.
import { strict as assert } from "node:assert";
import { test } from "node:test";
import { SentMessages, settle, standing, timesIn, told, type Shown } from "../src/sent";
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
  assert.deepEqual(sent.of("a"), { messages: [], taken: [], withdrawn: [] });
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

test("with no record to read, a message is told once niwa has it, and not while it's on its way", () => {
  const sent = new SentMessages();
  const id = sent.press("a", "fix it", PRESSED, undefined);
  const now: Shown = { ...shown([]), unrecorded: true };
  assert.equal(settle(sent.of("a"), now), sent.of("a"), "nothing redraws for ever");
  assert.deepEqual(texts(sent, now), ["fix it"]);
  sent.answered("a", id, "taken");
  sent.take("a", now);
  assert.deepEqual(toldOf(sent), ["fix it"]);
  assert.equal(settle(sent.of("a"), now), sent.of("a"));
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
  assert.deepEqual(texts(sent, shown([])), [], "nor when the strip is gone and nothing says where to");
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
  sent.back("a", "m1", "then deploy");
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
  sent.back("a", "m1", "go on");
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
  sent.take("a", shown([], { working: true, held: strip("go on", "m1", "sending") }));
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

test("an item is the message that went to the session, not one with the same words that bunki still holds or another window took back", () => {
  for (const later of [{ held: strip("go on") }, {}]) {
    const sent = new SentMessages();
    const first = sent.press("a", "go on", PRESSED, undefined);
    sent.answered("a", first, "held");
    sent.take("a", shown([], { working: true, held: strip("go on") }));
    const second = sent.press("a", "go on", PRESSED + 10, later.held);
    sent.answered("a", second, "taken");
    const now = shown([item("i1", "go on", 20)], { working: true, ...later });
    assert.deepEqual(texts(sent, now), []);
    sent.take("a", now);
    assert.deepEqual(sent.of("a").messages.map((m) => m.id), [first], "it still has an item to come");
  }
});

test("a message sent to interrupt is never in the strip, whatever that shows", () => {
  const sent = new SentMessages();
  sent.answered("a", sent.press("a", "go on", PRESSED, undefined), "held");
  const old = shown([], { working: true, held: strip("go on") });
  sent.take("a", old);
  const second = sent.press("a", "go on", PRESSED + 10, strip("go on"), false);
  sent.back("a", "m1", "go on");
  assert.deepEqual(ids(sent, old), [second], "the first one was withdrawn, and the list is from before");
  assert.deepEqual(ids(sent, shown([], { working: true, held: strip("go on", "m2") })), [second], "another strip has another's words");
});

test("a list from before a withdrawal doesn't have the text that is held again", () => {
  const sent = new SentMessages();
  sent.answered("a", sent.press("a", "go on", PRESSED, undefined), "held");
  const old = shown([], { working: true, held: strip("go on") });
  sent.take("a", old);
  const second = sent.press("a", "go on", PRESSED + 10, strip("go on"));
  sent.back("a", "m1", "go on");
  assert.deepEqual(ids(sent, old), [second]);
  sent.take("a", old);
  const third = sent.press("a", "go on", PRESSED + 20, strip("go on"));
  assert.deepEqual(ids(sent, old), [second, third]);
  assert.deepEqual(texts(sent, shown([], { working: true, held: strip("go on\n\ngo on", "m2") })), []);
});

test("a withdrawal that answers before the hold takes that message out too, but not for words it didn't put there", () => {
  const sent = new SentMessages();
  sent.answered("a", sent.press("a", "heron", PRESSED, undefined), "held");
  sent.take("a", shown([], { working: true, held: strip("heron") }));
  const late = sent.press("a", "kestrel", PRESSED + 10, strip("heron"));
  sent.back("a", "m1", "heron\n\nkestrel");
  assert.deepEqual(sent.of("a").messages, []);
  sent.answered("a", late, "held");
  assert.deepEqual(sent.of("a").messages, []);
  const other = new SentMessages();
  const mine = other.press("a", "go on", PRESSED, strip("go on"));
  other.back("a", "m1", "go on");
  assert.deepEqual(ids(other, shown([], { working: true })), [mine], "the words were there before the press");
  const now = new SentMessages();
  const direct = now.press("a", "go on", PRESSED, undefined, false);
  now.back("a", "m1", "go on");
  assert.deepEqual(ids(now, shown([])), [direct]);
});

// heldThen holds text, shows the strip as it's sent, and takes in now.
function heldThen(text: string, now: Shown): SentMessages {
  const sent = new SentMessages();
  sent.answered("a", sent.press("a", text, PRESSED, undefined), "held");
  sent.take("a", shown([], { held: strip(text) }));
  sent.take("a", shown([], { held: strip(text, "m1", "sending") }));
  assert.deepEqual(texts(sent, shown([], { held: strip(text, "m1", "sending") })), []);
  sent.take("a", now);
  return sent;
}

test("a held message that reached the session stands from the strip's end to its item", () => {
  for (const [now, says] of [
    [{ held: strip("heron", "m1", "delivered") }, []],
    [{ held: strip("wren", "m2") }, ["heron"]],
  ] as const) {
    const sent = heldThen("heron", shown([], now));
    assert.deepEqual(texts(sent, shown([], now)), ["heron"]);
    assert.deepEqual(texts(sent, shown([])), ["heron"], "also once the strip is gone");
    assert.deepEqual(texts(sent, shown([item("i1", "heron", 100)], now)), []);
    reads(sent, 3, REWORDED);
    assert.deepEqual(texts(sent, shown(REWORDED)), []);
    assert.deepEqual(toldOf(sent), says, "of a delivered one the box tells itself");
    const unread = heldThen("heron", { ...shown([], now), unrecorded: true });
    assert.deepEqual(texts(unread, shown([], now)), []);
    assert.deepEqual(toldOf(unread), says);
  }
});

test("a held message that bunki couldn't send yet, or gives back, doesn't stand", () => {
  for (const now of [{ held: strip("heron") }, { held: strip("heron", "m1", "returned") }, {}]) {
    assert.deepEqual(texts(heldThen("heron", shown([], now)), shown([], now)), []);
  }
  const again = heldThen("heron", shown([], { held: strip("heron") }));
  assert.deepEqual(texts(again, shown([], { held: strip("wren", "m2") })), [], "it was taken back, and another one held");
});

test("an item isn't a held message's while the strip shows it on its way, but is once the strip is gone", () => {
  for (const [state, left] of [["sending", 0], ["", 1]] as const) {
    const sent = heldThen("go on", shown([], { held: strip("go on", "m1", "sending") }));
    const second = sent.press("a", "go on", PRESSED + 10, undefined, false);
    sent.answered("a", second, "taken");
    const now = shown([item("i1", "go on", 20)], state === "" ? {} : { held: strip("go on", "m1", state) });
    assert.equal(texts(sent, now).length, left);
  }
});

test("a message on its way is not in a strip whose text is an older one's", () => {
  const sent = heldThen("heron", shown([], { held: strip("heron", "m1", "sending") }));
  sent.answered("a", sent.press("a", "go on", PRESSED + 1, strip("heron", "m1", "sending")), "held");
  sent.take("a", shown([], { held: strip("heron\n\ngo on", "m1", "sending") }));
  const direct = sent.press("a", "go on", PRESSED + 10, strip("heron\n\ngo on", "m1", "sending"));
  const now = shown([item("i1", "heron", 20)], { held: strip("go on", "m2") });
  assert.deepEqual(ids(sent, now), [direct]);
  assert.deepEqual(texts(sent, shown([], { held: strip("heron\n\ngo on\n\ngo on", "m1", "sending") })), [], "bunki can hold it, before niwa's answer");
});

test("a held message keeps what the strip said of it when niwa answers after", () => {
  for (const [last, stand] of [[{ held: strip("wren", "m2") }, ["heron"]], [{ held: strip("heron", "m1", "sending") }, []]] as const) {
    const sent = new SentMessages();
    const id = sent.press("a", "heron", PRESSED, undefined);
    sent.take("a", shown([], { held: strip("heron", "m1", "sending") }));
    sent.take("a", shown([], last));
    sent.answered("a", id, "held");
    assert.deepEqual(texts(sent, shown([])), stand);
    assert.deepEqual(texts(sent, shown([], { held: strip("wren", "m2") })), ["heron"]);
  }
});

test("a withdrawal takes out no message that has gone to the session", () => {
  const sent = heldThen("go on", shown([], { held: strip("wren", "m2") }));
  sent.back("a", "m2", "wren\n\ngo on");
  assert.deepEqual(texts(sent, shown([])), ["go on"], "another window added those words");
});

test("a message sent to interrupt that is held after all goes to the strip", () => {
  const sent = new SentMessages();
  const id = sent.press("a", "go on", PRESSED, undefined, false);
  const now = shown([], { held: strip("go on") });
  assert.deepEqual(ids(sent, now), [id]);
  sent.holding("a", id);
  assert.deepEqual(ids(sent, now), []);
});

test("a text is found among joined ones with the space at its ends, and with any sign in it", () => {
  for (const [joined, text, times] of [
    ["heron\n\n  kestrel", "  kestrel", 1],
    ["heron \n\nkestrel", "heron ", 1],
    ["heron\n\nkestrel", "  kestrel\n", 1],
    ["heron\n\n\nkestrel", "heron\n", 1],
    ["go on\n\ngo on\n\ngo on", "go on", 3],
    ["a (b) [c] $1 *.go? \\d\n\nx", "a (b) [c] $1 *.go? \\d", 1],
    ["a then b\n\nab", "a.*b", 0],
    ["heron kestrel", "kestrel", 0],
    ["heron\nkestrel", "kestrel", 0],
  ] as const) {
    assert.equal(timesIn(joined, text), times, JSON.stringify([joined, text]));
  }
});

test("a text as long as the core takes is found, and long white space doesn't slow it", () => {
  const long = "heron. ".repeat(9000).trim();
  assert.equal(timesIn(`kestrel\n\n ${long} \n\nwren`, long), 1);
  assert.equal(timesIn(`x${long}`, long), 0);
  const breaks = "\n".repeat(64000);
  const began = performance.now();
  assert.equal(timesIn(`${breaks}heron${breaks}`, "heron"), 1);
  assert.equal(timesIn(`x${breaks}y`, "heron"), 0);
  assert.ok(performance.now() - began < 500, "a second or more with a pattern that starts anew at each break");
  const sent = heldThen(long, shown([], { held: strip(`kestrel\n\n${long}`) }));
  assert.deepEqual(texts(sent, shown([], { held: strip(`kestrel\n\n${long}`) })), []);
});

test("an item with a held text among others isn't the held message while the strip shows that, or when it's another message", () => {
  const interrupted = "stop that\n\ngo on";
  const sent = heldThen("go on", shown([], { held: strip("go on") }));
  sent.answered("a", sent.press("a", interrupted, PRESSED + 10, strip("go on"), false), "taken");
  const now = shown([item("i1", interrupted, 20)], { held: strip("go on") });
  sent.take("a", now);
  sent.take("a", shown([item("i1", interrupted, 20)], { held: strip("go on", "m1", "delivered") }));
  assert.deepEqual(texts(sent, shown([item("i1", interrupted, 20)])), ["go on"]);
  const other = heldThen("go on", shown([], { held: strip("go on") }));
  other.take("a", shown([item("i1", interrupted, 20)], { held: strip("go on") }));
  other.take("a", shown([], { held: strip("go on", "m1", "delivered") }));
  assert.deepEqual(texts(other, shown([])), ["go on"], "typed in a terminal, while bunki still holds the text");
  const unseen = new SentMessages();
  unseen.answered("a", unseen.press("a", "go on", PRESSED, undefined), "held");
  unseen.answered("a", unseen.press("a", interrupted, PRESSED + 10, undefined, false), "taken");
  assert.deepEqual(texts(unseen, shown([item("i1", interrupted, 20)])), ["go on"]);
});

test("what was added while bunki sent a held message is in the strip that follows", () => {
  const sent = new SentMessages();
  const hold = (text: string, now: Shown) => {
    const id = sent.press("a", text, PRESSED + id0++, undefined);
    sent.answered("a", id, "held");
    sent.take("a", now);
    return id;
  };
  let id0 = 0;
  const first = hold("go on", shown([], { held: strip("go on", "m1", "sending") }));
  hold("go on", shown([], { held: strip("go on\n\ngo on", "m1", "sending") }));
  const next = shown([], { held: strip("go on", "m2") });
  assert.deepEqual(ids(sent, next), [first], "the strip has the second one");
  sent.take("a", next);
  assert.deepEqual(ids(sent, next), [first]);
  sent.take("a", shown([item("i1", "go on", 100)], { held: strip("go on", "m2") }));
  assert.deepEqual(texts(sent, next), []);
  sent.take("a", shown([], { held: strip("go on", "m2", "sending") }));
  assert.deepEqual(texts(sent, shown([], { held: strip("go on", "m2", "delivered") })), ["go on"]);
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
  const again = new SentMessages();
  again.answered("a", again.press("a", "fix it", PRESSED, undefined), "held");
  reads(again, 5, REWORDED, { held: strip("fix it", "m1", "sending") });
  again.answered("a", again.press("a", "fix it", PRESSED + 5000, undefined), "taken");
  assert.deepEqual(texts(again, shown([...REWORDED, item("p2", "fix it", 6000)])), ["fix it"], "the first item is the held one's");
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
  sent.back("a", "m1", "something\n\ngo on");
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
