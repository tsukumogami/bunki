// What the page keeps for its sessions itself: drafts, the conversations
// opened last, handed-back messages and the ones just sent.
import { strict as assert } from "node:assert";
import { test } from "node:test";
import { Kept, OPENED_KEPT, sentShown } from "../src/kept";
import type { Notice } from "../src/MessageBox";
import { Store, type Line, type Sent, type Talk, type TalkItem } from "../src/store";
import type { Held } from "../src/types";

function talk(...ids: string[]): Talk {
  return { status: "ok", record: "r", start: 0, items: ids.map((id): TalkItem => ({ id, kind: "message", text: `text ${id}` })) };
}

function sent(id: string, state: Sent["state"] = "on_its_way"): Sent {
  return { id, text: `text ${id}`, state, sent_at: "2026-12-01T10:00:00Z" };
}

function handedBack(id: string, text: string): Held {
  return { id, state: "returned", text, sentence: "bunki couldn't send it.", detail: "busy", declined: [], created: "2026-12-01T10:00:00Z" };
}

const WARNING = { kind: "refused", sentence: "bunki couldn't send it.", detail: "busy" } as const;

// --- drafts ---

test("a draft is kept for each session: its text, its send and its warnings", () => {
  const kept = new Kept();
  assert.deepEqual(kept.draft("a"), { text: "", sending: false, warnings: [], heldWarnings: [] });
  kept.changeDraft("a", () => ({ text: "for a", warnings: [WARNING] }));
  kept.changeDraft("b", () => ({ text: "for b", sending: true }));
  kept.changeDraft("a", (d) => ({ text: `${d.text}, more` }));
  assert.deepEqual(kept.draft("a"), { text: "for a, more", sending: false, warnings: [WARNING], heldWarnings: [] });
  assert.deepEqual(kept.draft("b"), { text: "for b", sending: true, warnings: [], heldWarnings: [] });
});

test("a change tells who subscribed to its session, and an equal draft nobody", () => {
  const kept = new Kept();
  const told: string[] = [];
  const off = kept.subscribe("a", () => told.push("a"));
  kept.subscribe("b", () => told.push("b"));
  kept.changeDraft("a", () => ({ text: "x" }));
  assert.deepEqual(told.splice(0), ["a"]);
  const before = kept.draft("a");
  kept.changeDraft("a", () => ({ text: "x", warnings: [] }));
  assert.equal(kept.draft("a"), before);
  assert.deepEqual(told, []);
  off();
  kept.changeDraft("a", () => ({ text: "y" }));
  assert.deepEqual(told, []);
});

test("one that unsubscribes or subscribes while a change is told misses and repeats nothing", () => {
  const kept = new Kept();
  const told: string[] = [];
  const offs: (() => void)[] = [];
  offs.push(
    kept.subscribe("a", () => {
      told.push("first");
      offs[1]?.();
      offs[2] ??= kept.subscribe("a", () => told.push("late"));
    }),
  );
  offs.push(kept.subscribe("a", () => told.push("second")));
  kept.changeDraft("a", () => ({ text: "1" }));
  assert.deepEqual(told.splice(0), ["first"]);
  kept.changeDraft("a", () => ({ text: "2" }));
  assert.deepEqual(told, ["first", "late"]);
});

// --- handed-back messages ---

test("a handed-back message is in the draft before bunki-core is asked to take it out", () => {
  const kept = new Kept();
  kept.changeDraft("a", () => ({ text: "typed" }));
  let there: unknown;
  assert.equal(
    kept.takeBack("a", handedBack("m1", "handed back"), () => {
      there = kept.draft("a");
    }),
    true,
  );
  assert.deepEqual(there, { text: "typed\n\nhanded back", sending: false, warnings: [WARNING], heldWarnings: [] });
});

test("a message handed back during a send goes in front of what was typed since the press", () => {
  const kept = new Kept();
  kept.changeDraft("a", () => ({ text: "typed", sending: true }));
  kept.takeBack("a", handedBack("m1", "handed back"), () => {});
  assert.equal(kept.draft("a").text, "handed back\n\ntyped");
});

test("two messages handed back during a send stand in the order they came, in front of what was typed", () => {
  const kept = new Kept();
  kept.changeDraft("a", () => ({ text: "typed", sending: true, onItsWay: { text: "sent", warnings: [], late: false } }));
  kept.takeBack("a", handedBack("m1", "first"), () => {});
  kept.takeBack("a", handedBack("m2", "second"), () => {});
  assert.equal(kept.draft("a").text, "first\n\nsecond\n\ntyped");
});

test("a handed-back message brings the warnings held about its text, after the draft's own", () => {
  const kept = new Kept();
  const arrived = { kind: "refused", sentence: "It may have arrived.", detail: "", mayHaveArrived: true } as const;
  const about = (text: string, warning: Notice) => ({ text, warning });
  const own = { kind: "not-sent" } as const;
  kept.changeDraft("a", () => ({ text: "other", warnings: [own], heldWarnings: [about("one", arrived), about("one", WARNING), about("other", arrived)] }));
  kept.takeBack("a", { ...handedBack("m1", "one\n\ntwo"), may_have_arrived: true }, () => {});
  // The message's own sentence isn't said twice, and what's about another text stays held.
  assert.deepEqual(kept.draft("a"), {
    text: "other\n\none\n\ntwo",
    sending: false,
    warnings: [own, arrived, { ...WARNING, mayHaveArrived: true }],
    heldWarnings: [about("other", arrived)],
  });
});

test("a handed-back message stays in bunki-core when the page goes away before asking", () => {
  const core = new Map([["m1", handedBack("m1", "handed back")]]);
  const message = core.get("m1") as Held;
  const gone = new Error("the page went away");
  const first = new Kept();
  // The page goes away as soon as the draft has the text.
  first.subscribe("a", () => {
    throw gone;
  });
  assert.throws(() => first.takeBack("a", message, () => core.delete("m1")), gone);
  assert.equal(core.has("m1"), true);
  const next = new Kept();
  next.takeBack("a", message, () => core.delete("m1"));
  assert.equal(next.draft("a").text, "handed back");
  assert.equal(core.has("m1"), false);
});

test("a handed-back message the feed shows again goes into the draft once", () => {
  const kept = new Kept();
  let asked = 0;
  const ask = () => asked++;
  kept.takeBack("a", handedBack("m1", "one"), ask);
  kept.changeDraft("a", () => ({ text: "", warnings: [] }));
  assert.equal(kept.takeBack("a", handedBack("m1", "one"), ask), false);
  assert.equal(kept.draft("a").text, "");
  assert.equal(asked, 1);
  // Joined with another it has a new id, and is another message.
  assert.equal(kept.takeBack("a", handedBack("m2", "one\n\ntwo"), ask), true);
  assert.equal(kept.draft("a").text, "one\n\ntwo");
});

// --- opened conversations ---

test("the ten conversations opened last are kept, and the oldest goes first", () => {
  assert.ok(OPENED_KEPT >= 10);
  const kept = new Kept();
  const ids = Array.from({ length: OPENED_KEPT }, (_, i) => `s${i}`);
  for (const id of ids) {
    kept.open(id);
    kept.changeConversation(id, { talk: talk(id), anchor: { id, top: 4 }, tools: true });
  }
  for (const id of ids) {
    assert.deepEqual(kept.conversation(id), { talk: talk(id), anchor: { id, top: 4 }, tools: true });
  }
  // Opened again, s0 is the latest, so s1 goes. A change to s2 isn't opening it.
  kept.open("s0");
  kept.changeConversation("s2", { tools: false });
  kept.open("x");
  assert.equal(kept.conversation("s1"), undefined);
  kept.open("y");
  assert.equal(kept.conversation("s2"), undefined);
  assert.deepEqual(kept.conversation("s0")?.talk, talk("s0"));
  assert.deepEqual(kept.conversation("x"), { talk: null, anchor: null, tools: false });
  // What arrives late for one that went doesn't bring it back.
  kept.changeConversation("s1", { talk: talk("s1") });
  assert.equal(kept.conversation("s1"), undefined);
});

test("who shows a conversation is told as it's opened, changed and let go", () => {
  const kept = new Kept();
  const told: string[] = [];
  kept.subscribe("a", () => told.push(kept.conversation("a") === undefined ? "gone" : "there"));
  kept.open("a");
  kept.changeConversation("a", { tools: true });
  assert.deepEqual(told.splice(0), ["there", "there"]);
  kept.open("a");
  kept.changeConversation("a", { tools: true });
  assert.deepEqual(told, []);
  for (let i = 0; i < OPENED_KEPT; i++) {
    kept.open(`s${i}`);
  }
  assert.deepEqual(told, ["gone"]);
});

test("a kept conversation sent whole again keeps the items that are the same", () => {
  const kept = new Kept();
  kept.open("a");
  kept.changeConversation("a", { talk: talk("1", "2"), anchor: { id: "1", top: 0 } });
  const before = kept.conversation("a");
  kept.changeConversation("a", { talk: talk("1", "2") });
  assert.equal(kept.conversation("a"), before);
  kept.changeConversation("a", { talk: talk("0", "1", "2", "3") });
  const after = kept.conversation("a");
  assert.equal(after?.talk?.items[1], before?.talk?.items[0]);
  assert.equal(after?.talk?.items[2], before?.talk?.items[1]);
  assert.equal(after?.anchor, before?.anchor);
});

// --- sent messages ---

test("a message shown at the press shows once at every step until the record holds it", () => {
  // Each step is a commit: the sent messages it has, and those its items stand
  // for. A feed that fell behind can skip the ones between.
  const steps: Record<string, { feed: Sent[]; landed: string[]; shown: string[] }[]> = {
    "every step": [
      { feed: [], landed: [], shown: ["on_its_way"] },
      { feed: [sent("m")], landed: [], shown: ["on_its_way"] },
      { feed: [sent("m", "taken")], landed: [], shown: ["taken"] },
      { feed: [], landed: ["m"], shown: ["item"] },
      { feed: [], landed: ["m"], shown: ["item"] },
    ],
    "straight into the record": [{ feed: [], landed: ["m"], shown: ["item"] }],
    "refused and dismissed": [
      { feed: [sent("m", "refused")], landed: [], shown: ["refused"] },
      { feed: [], landed: [], shown: [] },
    ],
  };
  for (const [what, commits] of Object.entries(steps)) {
    const kept = new Kept();
    kept.press("a", sent("m"));
    const shows = (feed: Sent[], landed: string[]) => [...sentShown(feed, kept.pressed("a"), landed).map((m) => m.state), ...landed.map(() => "item")];
    assert.deepEqual(shows([], []), ["on_its_way"], what);
    for (const { feed, landed, shown } of commits) {
      // Drawn before the page has forgotten its own copy, and after. One
      // that's gone from both had to be forgotten at an earlier commit.
      assert.deepEqual(shows(feed, landed), shown, what);
      kept.brought("a", [...feed.map((m) => m.id), ...landed]);
      assert.deepEqual(shows(feed, landed), shown, what);
    }
  }
});

test("messages are matched by id, not by text, and each session has its own", () => {
  const kept = new Kept();
  const same = (id: string): Sent => ({ ...sent(id), text: "again" });
  kept.press("a", same("m1"));
  kept.press("a", same("m2"));
  kept.press("a", same("m2"));
  kept.press("b", same("m3"));
  assert.deepEqual(kept.pressed("a").map((m) => m.id), ["m1", "m2"]);
  const shown = sentShown([same("m0"), same("m1")], kept.pressed("a"), []);
  assert.deepEqual(shown.map((m) => m.id), ["m0", "m1", "m2"]);
  let told = 0;
  kept.subscribe("a", () => told++);
  kept.brought("a", ["m0", "m1", "m3"]);
  assert.deepEqual(kept.pressed("a").map((m) => m.id), ["m2"]);
  assert.deepEqual(kept.pressed("b").map((m) => m.id), ["m3"]);
  const before = kept.pressed("a");
  kept.brought("a", ["m1"]);
  assert.equal(kept.pressed("a"), before);
  assert.equal(told, 1);
});

// --- a reconnect ---

test("a whole line after a reconnect touches no draft, no opened conversation and no message just sent", () => {
  const store = new Store();
  const kept = new Kept();
  kept.open("a");
  kept.changeConversation("a", { talk: talk("1"), anchor: { id: "1", top: 9 }, tools: true });
  kept.changeDraft("a", () => ({ text: "half typed" }));
  kept.press("a", sent("m"));
  const read = () => [kept.draft("a"), kept.conversation("a"), kept.pressed("a")];
  const before = read();
  let told = 0;
  kept.subscribe("a", () => told++);
  const whole: Line = { kind: "commit", whole: true, talks: { "talk/b": { head: { status: "ok" }, keep: 0, items: [] } } };
  assert.equal(store.apply(whole), true);
  read().forEach((now, i) => assert.equal(now, before[i]));
  assert.equal(told, 0);
});
