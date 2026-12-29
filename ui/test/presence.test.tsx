// The page's presence tracker: it says present while a conversation is open,
// the window has focus and the last trusted key, press, wheel or moved
// pointer is under 300 seconds old, away otherwise, and left when the
// conversation closes or the page goes away. It posts on every change and
// beats every 10 seconds while present. The tracker is driven through a fake
// host (the window's events, focus, a clock and timers) and a fake post; the
// page's wiring is driven through the fake DOM (see dom.ts) against a fake
// core, with the same fake host.
import { strict as assert } from "node:assert";
import { test } from "node:test";
import { act } from "react";
import { CREDENTIAL_HEADER, postPresence, withCredential, type Fetch, type PresenceResult, type PresenceWord } from "../src/api";
import { App } from "../src/App";
import { BEAT_MS, IDLE_MS, PRESENCE_FAILED, PresenceTracker, type InputEvent, type PresenceHost } from "../src/presence";
import type { TaskEntry } from "../src/types";
import { elements, FakeElement, FakeEvent, installDom } from "./dom";
import { withNeeds } from "./needsfake";

Reflect.set(globalThis, "IS_REACT_ACT_ENVIRONMENT", true);
const dom = installDom();
// Imported only now: react-dom decides at load time whether there's a DOM.
const { createRoot } = await import("react-dom/client");

type Fn = (event: InputEvent) => void;

// Host is a fake window and clock. Timers run only when advance passes their
// time, in order; fire sends an event to the listeners for its type.
class Host implements PresenceHost {
  time = 0;
  focus: boolean;
  private listeners: { type: string; fn: Fn; capture: boolean }[] = [];
  private timers = new Map<number, { at: number; fn: () => void }>();
  private nextTimer = 1;

  constructor(focus = true) {
    this.focus = focus;
  }

  addEventListener(type: string, fn: Fn, capture: boolean): void {
    this.listeners.push({ type, fn, capture });
  }

  removeEventListener(type: string, fn: Fn, capture: boolean): void {
    this.listeners = this.listeners.filter((l) => !(l.type === type && l.fn === fn && l.capture === capture));
  }

  hasFocus(): boolean {
    return this.focus;
  }

  isHidden = false;

  hidden(): boolean {
    return this.isHidden;
  }

  // show sets whether the page can be seen and sends visibilitychange.
  show(visible: boolean): void {
    this.isHidden = !visible;
    this.fire("visibilitychange");
  }

  now(): number {
    return this.time;
  }

  setTimeout(fn: () => void, ms: number): unknown {
    const id = this.nextTimer++;
    this.timers.set(id, { at: this.time + Math.max(0, ms), fn });
    return id;
  }

  clearTimeout(handle: unknown): void {
    this.timers.delete(handle as number);
  }

  // advance moves the clock by ms, running each timer due on the way at its
  // own time.
  advance(ms: number): void {
    const end = this.time + ms;
    for (;;) {
      let due: [number, { at: number; fn: () => void }] | undefined;
      for (const entry of this.timers) {
        if (entry[1].at <= end && (due === undefined || entry[1].at < due[1].at)) {
          due = entry;
        }
      }
      if (due === undefined) {
        break;
      }
      this.timers.delete(due[0]);
      this.time = due[1].at;
      due[1].fn();
    }
    this.time = end;
  }

  fire(type: string, init: Partial<InputEvent> = {}): void {
    const event: InputEvent = { type, isTrusted: true, ...init };
    for (const l of [...this.listeners]) {
      if (l.type === type) {
        l.fn(event);
      }
    }
  }

  focusIn(): void {
    this.focus = true;
    this.fire("focus");
  }

  blurOut(): void {
    this.focus = false;
    this.fire("blur");
  }

  listening(): number {
    return this.listeners.length;
  }
}

// Said is what a word says, without the window and the number it's stamped with.
type Said = Pick<PresenceWord, "workspace" | "task" | "state">;

// Posts records each word with when it was sent and answers it with answer. An
// open goes to opens and not to words, which are the ones bunki-core's presence
// table hears. stamps are the window and the number of every word.
class Posts {
  words: { word: Said; keepalive: boolean; at: number }[] = [];
  opens: { word: Said; at: number }[] = [];
  stamps: { window: string; word: number }[] = [];
  answer: (word: PresenceWord) => PresenceResult = () => ({ result: "lease", lease: "held" });

  constructor(private readonly host: Host) {}

  post = (word: PresenceWord, keepalive: boolean): Promise<PresenceResult> => {
    const { window, word: number, ...said } = word;
    this.stamps.push({ window, word: number });
    if (word.state === "open") {
      this.opens.push({ word: said, at: this.host.time });
      return Promise.resolve({ result: "unreadable" });
    }
    this.words.push({ word: said, keepalive, at: this.host.time });
    return Promise.resolve(this.answer(word));
  };

  // said lists the words as "<task> <state>".
  said(): string[] {
    return this.words.map((w) => `${w.word.task} ${w.word.state}`);
  }

  clear(): void {
    this.words = [];
  }
}

const A = { workspace: "/ws", task: "t-a" };
const B = { workspace: "/ws", task: "t-b" };

function tracker(focus = true, onRefused?: () => void): { host: Host; posts: Posts; t: PresenceTracker } {
  const host = new Host(focus);
  const posts = new Posts(host);
  const t = new PresenceTracker(host, posts.post, onRefused);
  t.start();
  return { host, posts, t };
}

// answers lets the fake post's answers reach the tracker.
async function answers(): Promise<void> {
  for (let i = 0; i < 5; i++) {
    await Promise.resolve();
  }
}

test("opening a conversation in a focused window says present with its workspace and session", () => {
  const { posts, t } = tracker(true);
  assert.deepEqual(posts.words, [], "nothing is said before a conversation opens");
  t.setOpen(A);
  assert.deepEqual(posts.words, [{ word: { workspace: "/ws", task: "t-a", state: "present" }, keepalive: false, at: 0 }]);
});

test("opening one in an unfocused window says away, and focus coming back says present", () => {
  const { host, posts, t } = tracker(false);
  t.setOpen(A);
  host.advance(1000);
  host.focusIn();
  assert.deepEqual(posts.said(), ["t-a away", "t-a present"]);
});

test("while present the page says present every 10 seconds, and not while away or after left", () => {
  const { host, posts, t } = tracker();
  t.setOpen(A);
  host.advance(3 * BEAT_MS);
  assert.deepEqual(
    posts.words.map((w) => [w.word.state, w.at]),
    [
      ["present", 0],
      ["present", 10_000],
      ["present", 20_000],
      ["present", 30_000],
    ],
  );
  posts.clear();
  host.blurOut();
  host.advance(6 * BEAT_MS);
  assert.deepEqual(posts.said(), ["t-a away"], "no beat while away");
  host.focusIn();
  posts.clear();
  t.setOpen(null);
  host.advance(6 * BEAT_MS);
  assert.deepEqual(posts.said(), ["t-a left"], "no beat after left");
});

test("a blur says away at once and stops the beat", () => {
  const { host, posts, t } = tracker();
  t.setOpen(A);
  host.advance(4000);
  host.blurOut();
  assert.deepEqual(
    posts.words.map((w) => [w.word.state, w.at]),
    [
      ["present", 0],
      ["away", 4000],
    ],
  );
  host.advance(60_000);
  assert.equal(posts.words.length, 2);
});

test("with no counted input for 300 seconds the page says away at the mark, and input says present again", () => {
  const { host, posts, t } = tracker();
  t.setOpen(A);
  host.advance(IDLE_MS - 1);
  assert.ok(posts.words.every((w) => w.word.state === "present"), posts.said().join(", "));
  host.advance(1);
  const last = posts.words[posts.words.length - 1];
  assert.deepEqual([last?.word.state, last?.at], ["away", IDLE_MS]);
  const count = posts.words.length;
  host.advance(60_000);
  assert.equal(posts.words.length, count, "no beat once idle");
  for (const [type, init] of [
    ["keydown", {}],
    ["pointerdown", {}],
    ["wheel", {}],
    ["pointermove", { screenX: 40, screenY: 50 }],
  ] as const) {
    host.blurOut();
    host.advance(IDLE_MS);
    host.focusIn();
    posts.clear();
    host.fire(type, init);
    assert.deepEqual(posts.said(), ["t-a present"], `a ${type} says present again`);
  }
});

test("input while the window lacks focus doesn't count", () => {
  const { host, posts, t } = tracker();
  t.setOpen(A);
  host.advance(10_000);
  host.blurOut();
  host.advance(190_000);
  // At 200 s, unfocused: a key and a press.
  host.fire("keydown");
  host.fire("pointerdown");
  host.fire("wheel");
  host.fire("pointermove", { screenX: 1, screenY: 2 });
  host.advance(50_000);
  // Focus is back at 250 s: present, but only until the load-time input
  // turns 300 seconds old.
  posts.clear();
  host.focusIn();
  assert.deepEqual(posts.said(), ["t-a present"]);
  host.advance(IDLE_MS - 250_000);
  assert.equal(posts.words[posts.words.length - 1]?.word.state, "away", "away at 300 s, not at 500 s");
  assert.equal(posts.words[posts.words.length - 1]?.at, IDLE_MS);
});

test("focus coming back past the 300-second mark after unfocused input says nothing new", () => {
  const { host, posts, t } = tracker();
  t.setOpen(A);
  host.blurOut();
  host.advance(200_000);
  host.fire("keydown");
  host.fire("pointerdown");
  host.advance(120_000);
  posts.clear();
  host.focusIn();
  assert.deepEqual(posts.said(), [], "still away, already said");
  host.advance(60_000);
  assert.deepEqual(posts.said(), []);
});

test("an agent's output streaming into a focused, untouched window doesn't keep presence", () => {
  const { host, posts, t } = tracker();
  host.fire("pointermove", { screenX: 300, screenY: 200 });
  t.setOpen(A);
  // Every 5 seconds the page scrolls itself and the pointer reports a move
  // at the same screen position; a script's events are untrusted.
  for (let s = 5; s < 300; s += 5) {
    host.advance(5000);
    host.fire("scroll");
    host.fire("pointermove", { screenX: 300, screenY: 200 });
    host.fire("keydown", { isTrusted: false });
    host.fire("pointerdown", { isTrusted: false });
    host.fire("wheel", { isTrusted: false });
    host.fire("pointermove", { screenX: s, screenY: s, isTrusted: false });
  }
  host.advance(5000);
  const away = posts.words.find((w) => w.word.state === "away");
  assert.equal(away?.at, IDLE_MS, "away on time");
});

test("selecting another session says left for the old one before present for the new one; home says left once", async () => {
  const { host, posts, t } = tracker();
  t.setOpen(A);
  host.advance(2000);
  t.setOpen(B);
  await answers();
  assert.deepEqual(posts.said(), ["t-a present", "t-a left", "t-b present"]);
  posts.clear();
  t.setOpen(null);
  host.advance(10 * BEAT_MS);
  host.blurOut();
  host.focusIn();
  host.fire("keydown");
  assert.deepEqual(posts.said(), ["t-b left"], "nothing more until a conversation opens");
  t.setOpen(A);
  await answers();
  assert.deepEqual(posts.said(), ["t-b left", "t-a present"]);
});

test("the new session's present waits for the old one's left to be answered", async () => {
  const host = new Host(true);
  const sent: string[] = [];
  const pending: (() => void)[] = [];
  // Each word is answered only when the test says so.
  const post = (word: PresenceWord): Promise<PresenceResult> => {
    sent.push(`${word.task} ${word.state}`);
    return new Promise((resolve) => pending.push(() => resolve({ result: "lease", lease: "held" })));
  };
  const t = new PresenceTracker(host, post);
  t.start();
  t.setOpen(A);
  t.setOpen(B);
  await answers();
  assert.deepEqual(sent, ["t-a present", "t-a left", "t-b open"], "no present for t-b while t-a's left is unanswered");
  // A change for t-b while the left is unanswered waits too.
  host.blurOut();
  await answers();
  assert.deepEqual(sent, ["t-a present", "t-a left", "t-b open"]);
  pending[1]?.();
  await answers();
  assert.deepEqual(sent, ["t-a present", "t-a left", "t-b open", "t-b present", "t-b away"], "the words for t-b follow, in order");
});

test("a left that fails or is never read still lets the next words go", async () => {
  const host = new Host(true);
  const sent: string[] = [];
  const post = (word: PresenceWord): Promise<PresenceResult> => {
    sent.push(`${word.task} ${word.state}`);
    return word.state === "left" ? Promise.reject(new Error("gone")) : Promise.resolve({ result: "unreadable" });
  };
  const t = new PresenceTracker(host, post);
  t.start();
  t.setOpen(A);
  t.setOpen(B);
  await answers();
  assert.deepEqual(sent, ["t-a present", "t-a left", "t-b open", "t-b present"]);
});

test("a hidden page says away, and shown again says present", () => {
  const { host, posts, t } = tracker();
  t.setOpen(A);
  host.show(false);
  assert.deepEqual(posts.said(), ["t-a present", "t-a away"]);
  host.advance(3 * BEAT_MS);
  assert.deepEqual(posts.said(), ["t-a present", "t-a away"], "no beat while hidden");
  host.fire("keydown");
  assert.deepEqual(posts.said(), ["t-a present", "t-a away"], "input doesn't make a hidden page present");
  host.show(true);
  assert.deepEqual(posts.said(), ["t-a present", "t-a away", "t-a present"]);
});

test("a page opened hidden says away", () => {
  const host = new Host(true);
  host.isHidden = true;
  const posts = new Posts(host);
  const t = new PresenceTracker(host, posts.post);
  t.start();
  t.setOpen(A);
  assert.deepEqual(posts.said(), ["t-a away"]);
});

test("an away window says open every 10 seconds, until its conversation closes or the page goes", async () => {
  const { host, posts, t } = tracker();
  t.setOpen(A);
  host.advance(4000);
  host.blurOut();
  host.advance(2 * BEAT_MS);
  assert.deepEqual(posts.said(), ["t-a present", "t-a away"], "away is said once");
  const open = { workspace: "/ws", task: "t-a", state: "open" };
  assert.deepEqual(posts.opens, [
    { word: open, at: 14_000 },
    { word: open, at: 24_000 },
  ]);
  host.focusIn();
  host.advance(3 * BEAT_MS);
  assert.equal(posts.opens.length, 2, "a present window says present instead");
  host.blurOut();
  t.setOpen(null);
  host.advance(6 * BEAT_MS);
  assert.equal(posts.opens.length, 2, "no open once the conversation closed");
  await answers();
  t.setOpen(A);
  await answers();
  host.advance(BEAT_MS);
  assert.equal(posts.opens.length, 3);
  host.fire("pagehide");
  host.show(false);
  host.advance(6 * BEAT_MS);
  assert.equal(posts.opens.length, 3, "no open once the page went");
});

test("an idle window goes over to open", () => {
  const { host, posts, t } = tracker();
  t.setOpen(A);
  host.advance(IDLE_MS + 2 * BEAT_MS);
  assert.equal(posts.words[posts.words.length - 1]?.word.state, "away");
  assert.deepEqual(
    posts.opens.map((o) => o.at),
    [IDLE_MS + BEAT_MS, IDLE_MS + 2 * BEAT_MS],
  );
});

// held is a tracker whose lefts are answered only when the test says so. sent
// lists the words in the order they went, with their numbers.
function held(focus: boolean): { host: Host; t: PresenceTracker; sent: string[]; release: () => void } {
  const host = new Host(focus);
  const sent: string[] = [];
  const pending: (() => void)[] = [];
  const post = (word: PresenceWord): Promise<PresenceResult> => {
    sent.push(`${word.word} ${word.task} ${word.state}`);
    return word.state === "left"
      ? new Promise((resolve) => pending.push(() => resolve({ result: "lease", lease: "none" })))
      : Promise.resolve({ result: "unreadable" });
  };
  const t = new PresenceTracker(host, post);
  t.start();
  return { host, t, sent, release: () => pending.shift()?.() };
}

test("open goes ahead of an unanswered left, at the switch and on the beat, and the words for the lease follow the left", async () => {
  const { host, t, sent, release } = held(false);
  t.setOpen(A);
  t.setOpen(B);
  const atOnce = ["1 t-a away", "2 t-a left", "3 t-b open"];
  assert.deepEqual(sent, atOnce, "open goes at once");
  host.advance(BEAT_MS);
  await answers();
  assert.deepEqual(sent, [...atOnce, "5 t-b open"]);
  release();
  await answers();
  assert.deepEqual(sent, [...atOnce, "5 t-b open", "4 t-b away"], "the away still goes, for the lease");
});

test("a quick switch says open for each session at once, and its number is above every word for the one before", async () => {
  const { t, sent, release } = held(true);
  t.setOpen(A);
  t.setOpen(B);
  t.setOpen({ workspace: "/ws", task: "t-c" });
  const atOnce = ["1 t-a present", "2 t-a left", "3 t-b open", "6 t-c open"];
  assert.deepEqual(sent, atOnce);
  release();
  await answers();
  assert.deepEqual(sent, [...atOnce, "4 t-b present", "5 t-b left"], "t-c's present waits for t-b's left");
  release();
  await answers();
  assert.deepEqual(sent, [...atOnce, "4 t-b present", "5 t-b left", "7 t-c present"]);
});

test("going home while a left is unanswered says open for nothing", async () => {
  const { t, sent, release } = held(true);
  t.setOpen(A);
  t.setOpen(null);
  release();
  await answers();
  t.setOpen(B);
  assert.deepEqual(sent, ["1 t-a present", "2 t-a left", "3 t-b present"], "nor once the left is answered");
});

test("two windows on one workspace, one in front and one behind, add no word but one away for bunki-core's table", () => {
  const front = tracker(true);
  const behind = tracker(false);
  front.t.setOpen(A);
  behind.t.setOpen(B);
  front.host.advance(6 * BEAT_MS);
  behind.host.advance(6 * BEAT_MS);
  assert.equal(front.posts.words.length, 7);
  assert.equal(front.posts.opens.length, 0);
  assert.deepEqual(behind.posts.said(), ["t-b away"]);
  assert.equal(behind.posts.opens.length, 6);
});

test("every word has its window's id and the next number, and each window an id of its own", () => {
  const { host, posts, t } = tracker();
  t.setOpen(A);
  host.blurOut();
  host.advance(BEAT_MS);
  t.setOpen(null);
  assert.deepEqual(
    posts.stamps.map((s) => s.word),
    [1, 2, 3, 4],
  );
  const ids = new Set(posts.stamps.map((s) => s.window));
  assert.equal(ids.size, 1);
  const other = tracker();
  other.t.setOpen(A);
  assert.equal(other.posts.stamps[0]?.word, 1);
  assert.ok(!ids.has(other.posts.stamps[0]?.window ?? ""), "a page loaded again is another window");
});

test("a page that went says nothing when the browser hides it, and speaks again once it's shown", () => {
  const { host, posts, t } = tracker();
  t.setOpen(A);
  host.fire("pagehide");
  host.show(false);
  assert.deepEqual(posts.said(), ["t-a present", "t-a left"]);
  host.show(true);
  assert.deepEqual(posts.said(), ["t-a present", "t-a left", "t-a present"]);
});

test("pagehide says left for the open session with keepalive", () => {
  const { host, posts, t } = tracker();
  t.setOpen(A);
  posts.clear();
  host.fire("pagehide");
  assert.deepEqual(posts.words, [{ word: { workspace: "/ws", task: "t-a", state: "left" }, keepalive: true, at: 0 }]);
  host.advance(6 * BEAT_MS);
  assert.equal(posts.words.length, 1, "no beat after the page goes");
});

test("a word is sent only on a change, plus the beat: a second focus while present sends nothing", () => {
  const { host, posts, t } = tracker();
  t.setOpen(A);
  host.focusIn();
  host.focusIn();
  host.fire("keydown");
  host.fire("pointerdown");
  t.setOpen({ ...A });
  assert.deepEqual(posts.said(), ["t-a present"]);
  host.advance(BEAT_MS);
  assert.deepEqual(posts.said(), ["t-a present", "t-a present"]);
});

test("a failed lease for the open session shows; held clears it; pending and none never show it", async () => {
  const { host, posts, t } = tracker();
  posts.answer = () => ({ result: "lease", lease: "failed" });
  t.setOpen(A);
  await answers();
  assert.equal(t.failed(), true);
  posts.answer = () => ({ result: "lease", lease: "held" });
  host.advance(BEAT_MS);
  await answers();
  assert.equal(t.failed(), false, "a later held removes it");
  for (const lease of ["pending", "none"] as const) {
    posts.answer = () => ({ result: "lease", lease });
    host.advance(BEAT_MS);
    await answers();
    assert.equal(t.failed(), false, `${lease} doesn't show it`);
  }
});

test("a failed answer for a session no longer open doesn't show on the open one", async () => {
  // The answer to the old session's present arrives after the switch.
  let release: (r: PresenceResult) => void = () => {};
  const post = (word: PresenceWord): Promise<PresenceResult> =>
    word.task === "t-a" && word.state === "present"
      ? new Promise((resolve) => {
          release = resolve;
        })
      : Promise.resolve({ result: "lease", lease: word.state === "left" ? "none" : "held" });
  const t = new PresenceTracker(new Host(true), post);
  t.start();
  t.setOpen(A);
  t.setOpen(B);
  await answers();
  release({ result: "lease", lease: "failed" });
  await answers();
  assert.equal(t.failed(), false);
});

test("a refused or unreadable answer neither shows nor clears the notice, and the beat goes on", async () => {
  const refused: number[] = [];
  const { host, posts, t } = tracker(true, () => refused.push(1));
  posts.answer = () => ({ result: "unreadable" });
  t.setOpen(A);
  await answers();
  assert.equal(t.failed(), false, "an unreadable answer doesn't show it");
  posts.answer = () => ({ result: "lease", lease: "failed" });
  host.advance(BEAT_MS);
  await answers();
  assert.equal(t.failed(), true);
  posts.answer = () => ({ result: "unreadable" });
  host.advance(BEAT_MS);
  await answers();
  assert.equal(t.failed(), true, "an unreadable answer doesn't clear it");
  host.advance(BEAT_MS);
  assert.equal(posts.words.length, 4, "the beat goes on after a refusal");
  assert.deepEqual(refused, []);
  posts.answer = () => ({ result: "credential" });
  host.advance(BEAT_MS);
  await answers();
  assert.deepEqual(refused, [1], "a refused credential takes the page's credential path");
  assert.equal(t.failed(), true);
});

test("stop says left with keepalive for the open session and takes the listeners and timers away", () => {
  const { host, posts, t } = tracker();
  t.setOpen(A);
  t.stop();
  assert.equal(host.listening(), 0);
  host.advance(IDLE_MS * 2);
  assert.deepEqual(posts.said(), ["t-a present", "t-a left"]);
  assert.equal(posts.words[1]?.keepalive, true);
});

test("stop with no session open, or after left, says nothing", () => {
  const { posts, t } = tracker();
  t.stop();
  assert.deepEqual(posts.said(), []);
  const second = tracker();
  second.t.setOpen(A);
  second.host.fire("pagehide");
  second.t.stop();
  assert.deepEqual(second.posts.said(), ["t-a present", "t-a left"]);
});

function json(doc: unknown, status = 200): Response {
  return new Response(JSON.stringify(doc), { status, headers: { "Content-Type": "application/json" } });
}

test("postPresence posts the word with the credential header and reads each answer", async () => {
  const calls: { input: string; init: RequestInit | undefined }[] = [];
  const answering =
    (resp: () => Response | Promise<Response>): Fetch =>
    async (input, init) => {
      calls.push({ input, init });
      return resp();
    };
  const word: PresenceWord = { workspace: "/ws", task: "t-a", state: "present", window: "w", word: 7 };
  assert.deepEqual(await postPresence(withCredential(answering(() => json({ lease: "held" })), "cred"), word), { result: "lease", lease: "held" });
  const first = calls[0];
  assert.equal(first?.input, "/api/presence");
  assert.equal(first?.init?.method, "POST");
  assert.equal(first?.init?.body, JSON.stringify({ workspace: "/ws", task: "t-a", state: "present", window: "w", word: 7 }));
  assert.equal(new Headers(first?.init?.headers).get(CREDENTIAL_HEADER), "cred");
  assert.notEqual(first?.init?.keepalive, true);
  await postPresence(withCredential(answering(() => json({ lease: "none" })), "cred"), { ...word, state: "left" }, true);
  assert.equal(calls[1]?.init?.keepalive, true);
  assert.equal(new Headers(calls[1]?.init?.headers).get(CREDENTIAL_HEADER), "cred");
  for (const lease of ["held", "pending", "failed", "none"]) {
    assert.deepEqual(await postPresence(answering(() => json({ lease })), word), { result: "lease", lease });
  }
  for (const [status, reason] of [
    [400, "bad-request"],
    [404, "workspace-unknown"],
    [404, "session-unknown"],
    [503, "workspaces-unreadable"],
    [503, "sessions-unreadable"],
    [503, "presence-unavailable"],
    [401, ""],
    [403, "host-refused"],
    [403, "origin-refused"],
    [403, "link-used"],
    [403, ""],
    [500, ""],
  ] as const) {
    assert.deepEqual(await postPresence(answering(() => json({ reason }, status)), word), { result: "unreadable" }, `${status} ${reason}`);
  }
  assert.deepEqual(await postPresence(answering(() => new Response(null, { status: 204 })), { ...word, state: "open" }), { result: "unreadable" });
  assert.deepEqual(await postPresence(answering(() => json({ reason: "credential-refused" }, 403)), word), { result: "credential" });
  assert.deepEqual(await postPresence(answering(() => json({ lease: "maybe" })), word), { result: "unreadable" });
  assert.deepEqual(await postPresence(answering(() => new Response("not json", { status: 200 })), word), { result: "unreadable" });
  assert.deepEqual(
    await postPresence(async () => {
      throw new Error("network");
    }, word),
    { result: "unreadable" },
  );
});

// Core is a fake bunki-core listing two sessions in /ws. It records each
// presence request and answers it with lease.
class Core {
  presence: { body: Said; credential: string | null; keepalive: boolean }[] = [];
  stamps: { window: string; word: number }[] = [];
  lease = "held";

  constructor(readonly tasks: TaskEntry[]) {}

  fetch: Fetch = async (input, init) => {
    if (input === "/api/tasks") {
      return json({ schema: "bunki.task-list/v1", mode: "listing", problems: [], tasks: this.tasks });
    }
    if (input === "/api/workspaces") {
      return json({ schema: "bunki.workspaces/v1", state: "none", sentence: "No workspaces.", workspaces: [] });
    }
    if (input === "/api/run-as") {
      return json({ schema: "bunki.run-as/v1", options: [] });
    }
    if (input === "/api/presence") {
      const { window, word, ...body } = JSON.parse(String(init?.body)) as PresenceWord;
      this.stamps.push({ window, word });
      this.presence.push({
        body,
        credential: new Headers(init?.headers).get(CREDENTIAL_HEADER),
        keepalive: init?.keepalive === true,
      });
      return json({ lease: this.lease });
    }
    const m = /^\/api\/tasks\/([^/]+)\/conversation(?:\?questions=1)?$/.exec(input);
    if (m !== null && m[1] !== undefined) {
      const id = decodeURIComponent(m[1]);
      return json({ schema: "bunki.conversation/v1", task: { id, name: id }, status: "ok", items: [] });
    }
    return new Response("not found", { status: 404 });
  };

  said(): string[] {
    return this.presence.map((p) => `${p.body.task} ${p.body.state}`);
  }
}

function task(id: string): TaskEntry {
  return { id, name: id, created: "2026-11-30T10:00:00Z", agent: "claude", workspace_root: "/ws", mark: "your_turn" };
}

async function settle(): Promise<void> {
  await act(async () => {
    for (let i = 0; i < 20; i++) {
      await new Promise<void>((resolve) => setImmediate(resolve));
    }
  });
}

async function click(el: FakeElement | undefined): Promise<void> {
  assert.ok(el, "the control is there");
  await act(async () => {
    el.dispatchEvent(new FakeEvent("click"));
  });
  await settle();
}

function row(container: FakeElement, id: string): FakeElement | undefined {
  return elements(container).find((e) => e.localName === "button" && e.hasClass("task") && e.textContent.includes(id));
}

function wordmark(container: FakeElement): FakeElement | undefined {
  return elements(container).find((e) => e.localName === "button" && e.hasClass("wordmark"));
}

function notice(container: FakeElement): boolean {
  return container.textContent.includes(PRESENCE_FAILED);
}

async function page(core: Core, host: Host, run: (container: FakeElement) => Promise<void>): Promise<void> {
  const container = dom.document.createElement("div");
  dom.document.body.appendChild(container);
  const root = createRoot(container as unknown as Element);
  await act(async () => {
    root.render(<App fetchFn={withCredential(withNeeds(core.fetch), "cred")} onRefused={() => {}} presence={host} />);
  });
  await settle();
  try {
    await run(container);
  } finally {
    await act(async () => {
      root.unmount();
    });
    container.remove();
  }
}

test("the page says present for the conversation the rail opens, left when another opens or it goes home", async () => {
  const core = new Core([task("t-a"), task("t-b")]);
  const host = new Host(true);
  await page(core, host, async (container) => {
    assert.deepEqual(core.said(), [], "the home view opens no session");
    await click(row(container, "t-a"));
    assert.deepEqual(core.presence[0], { body: { workspace: "/ws", task: "t-a", state: "present" }, credential: "cred", keepalive: false });
    await click(row(container, "t-b"));
    assert.deepEqual(core.said(), ["t-a present", "t-a left", "t-b open", "t-b present"]);
    assert.deepEqual(
      core.stamps.map((s) => s.word),
      [1, 2, 3, 4],
    );
    assert.ok(core.stamps[0]?.window !== undefined && core.stamps.every((s) => s.window === core.stamps[0]?.window));
    await click(wordmark(container));
    assert.deepEqual(core.said(), ["t-a present", "t-a left", "t-b open", "t-b present", "t-b left"]);
    await act(async () => {
      host.advance(3 * BEAT_MS);
    });
    await settle();
    assert.equal(core.presence.length, 5, "nothing more from the home view");
    await click(row(container, "t-a"));
    await act(async () => {
      host.fire("pagehide");
    });
    await settle();
    assert.deepEqual(core.presence[core.presence.length - 1], { body: { workspace: "/ws", task: "t-a", state: "left" }, credential: "cred", keepalive: true });
  });
});

test("the conversation shows the notice while the open session's lease failed", async () => {
  const core = new Core([task("t-a"), task("t-b")]);
  const host = new Host(true);
  await page(core, host, async (container) => {
    core.lease = "failed";
    await click(row(container, "t-a"));
    assert.ok(notice(container), container.textContent);
    core.lease = "held";
    await act(async () => {
      host.advance(BEAT_MS);
    });
    await settle();
    assert.ok(!notice(container), "a held answer removes it");
    core.lease = "pending";
    await act(async () => {
      host.blurOut();
    });
    await settle();
    assert.ok(!notice(container), "pending doesn't show it");
    core.lease = "failed";
    await act(async () => {
      host.focusIn();
    });
    await settle();
    assert.ok(notice(container));
    // The other session opens; the old one's failed answer doesn't follow it.
    core.lease = "none";
    await click(row(container, "t-b"));
    assert.ok(!notice(container), "none for the new session doesn't show it");
  });
});
