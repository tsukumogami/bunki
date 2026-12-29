// What the menu's Chat goes back to, and the replies it counts.
import { strict as assert } from "node:assert";
import { test } from "node:test";
import { followChat, type Chat } from "../src/chat";
import type { Mark } from "../src/types";

// after gives the chat once the page has seen each look in turn: the open
// session, or none, and the mark of the session the chat is for.
function after(looks: [string | null, Mark | undefined][], from: Chat | null = null): Chat | null {
  return looks.reduce<Chat | null>((chat, [open, mark]) => followChat(chat, open, mark), from);
}

test("the chat is the session opened last, and there's none before one is", () => {
  assert.equal(after([[null, undefined]]), null);
  assert.equal(after([["a", "working"], ["b", "your_turn"], [null, "your_turn"]])?.id, "b");
});

test("each turn the session left ends is one reply, and opening it again clears the count", () => {
  const away: [string | null, Mark | undefined][] = [["a", "your_turn"], [null, "your_turn"], [null, "working"], [null, "your_turn"], [null, "your_turn"]];
  assert.equal(after(away)?.replies, 1);
  const twice: typeof away = [...away, [null, "working"], [null, "waiting"], [null, "your_turn"]];
  assert.equal(after(twice)?.replies, 2);
  assert.equal(after([...twice, ["a", "your_turn"]])?.replies, 0);
  assert.equal(after([...twice, ["b", "working"]])?.replies, 0);
});

test("a session left while it was working has replied once it stops, and one read while open hasn't", () => {
  assert.equal(after([["a", "working"], [null, "working"], [null, "your_turn"]])?.replies, 1);
  assert.equal(after([["a", "working"], ["a", "your_turn"], [null, "your_turn"]])?.replies, 0);
});

test("a session that stops to ask, that isn't running any more or that's gone has given no reply", () => {
  for (const mark of ["waiting", "not_running", "gone"] as const) {
    assert.equal(after([["a", "working"], [null, "working"], [null, mark]])?.replies, 0, mark);
  }
});

test("a look that says nothing neither counts nor hides a reply", () => {
  assert.equal(after([["a", "working"], [null, "unknown"], [null, undefined], [null, "working"]])?.replies, 0);
  assert.equal(after([["a", "working"], [null, "unknown"], [null, undefined], [null, "your_turn"]])?.replies, 1);
});

test("a look that changes nothing gives the same chat, so the page isn't drawn again for it", () => {
  const chat = after([["a", "working"], [null, "working"]]);
  assert.equal(followChat(chat, null, "working"), chat);
  assert.equal(followChat(chat, null, undefined), chat);
});
