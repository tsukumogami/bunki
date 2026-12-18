// The notification rule (src/shared/notify.ts), run by hand against a fake
// clock, focus and notifier: a need that becomes stopped-on while no bunki
// window has the focus raises one notification; re-reads, reads that can't
// tell and needs bunki found already there raise none; transitions close
// into one notification a second after the first, at most one every 30
// seconds; a refusal turns notifications off until the app restarts; and a
// message that fails its checks is dropped whole. It also takes the
// contract in testdata/notify, the batches ui/test/notifybatch.test.ts
// builds from a band, through the rule.
import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import {
  BATCH_EVERY_MS,
  FLOOR_MS,
  GROUP_MS,
  MAX_IDS,
  MAX_NEEDS,
  NotifyState,
  STALE_MS,
  clickWindow,
  cut,
  notifyText,
  parseBatch,
  parseListed,
} from "../src/shared/notify.ts";

const START = 1_000_000;

// rig is a NotifyState on a clock the test moves by hand.
function rig({ refuse = false, start = START } = {}) {
  let now = start;
  let next = 1;
  const timers = new Map();
  const shown = [];
  let offs = 0;
  const r = {
    focused: false,
    shown,
    get offs() {
      return offs;
    },
    get now() {
      return now;
    },
    // advance moves the clock, firing each timer that falls due in order.
    advance(ms) {
      const end = now + ms;
      for (;;) {
        const due = [...timers.entries()].filter(([, t]) => t.at <= end).sort((a, b) => a[1].at - b[1].at)[0];
        if (due === undefined) {
          break;
        }
        timers.delete(due[0]);
        now = due[1].at;
        due[1].fn();
      }
      now = end;
    },
  };
  r.state = new NotifyState({
    notifier: {
      show(n) {
        if (refuse === "throw") {
          throw new Error("no notification server");
        }
        if (refuse) {
          return false;
        }
        shown.push(n);
        return true;
      },
    },
    focused: () => r.focused,
    clock: {
      now: () => now,
      set(fn, ms) {
        const id = next++;
        timers.set(id, { fn, at: now + ms });
        return id;
      },
      clear(id) {
        timers.delete(id);
      },
    },
    onOff: () => {
      offs++;
    },
  });
  return r;
}

let seq = 0;

// need is an observation of r's need n, read now unless at says otherwise.
function need(r, n, stop, { at = r.now, raiser = "anchor-r", task = "r", age = 5, text = `need ${n}` } = {}) {
  return {
    identity: `${raiser}/${String(n).padStart(12, "0")}`,
    stop,
    readAt: at,
    raiser,
    task,
    age,
    title: task === "" ? raiser : `task ${task}`,
    body: `Ask ${text}`,
    select: task === "" ? "top" : task,
  };
}

// send hands window 1's batch to the state a second after its last one.
function send(r, needs, window = 1, root = "/ws") {
  r.advance(BATCH_EVERY_MS);
  return r.state.observe(window, root, { v: 1, needs });
}

// started is a rig whose first listing named only top, so r's first read
// isn't a baseline.
function started(opts) {
  const r = rig(opts);
  r.state.listed(1, ["top"]);
  return r;
}

test("the contract's batches, taken in order, show the one notification it names", () => {
  const contract = JSON.parse(readFileSync(new URL("../../testdata/notify/batches.json", import.meta.url), "utf8"));
  const r = rig({ start: contract.batches[0].needs[0].readAt - 1000 });
  assert.equal(r.state.listed(1, contract.listed), true);
  for (const batch of contract.batches) {
    r.advance(contract.batches[0] === batch ? 1000 : batch.needs[0].readAt - r.now);
    assert.equal(r.state.observe(1, "/ws", batch), true);
  }
  r.advance(GROUP_MS);
  assert.deepEqual(
    r.shown.map(({ title, body, select }) => ({ title, body, select })),
    contract.notifications,
  );
});

test("a need that becomes stopped-on raises one notification, a second after", () => {
  const r = started();
  send(r, [need(r, 1, "stopped_on")]);
  assert.equal(r.shown.length, 0, "the group stays open a second");
  r.advance(GROUP_MS);
  assert.deepEqual(r.shown, [{ title: "task r", body: "Ask need 1", select: "r", window: 1, root: "/ws" }]);
});

test("five re-reads of a need that stays stopped-on raise one notification", () => {
  const r = started();
  for (let i = 0; i < 5; i++) {
    send(r, [need(r, 1, "stopped_on")]);
    r.advance(FLOOR_MS);
  }
  assert.equal(r.shown.length, 1);
});

test("a read that can't tell between two stopped-on reads raises nothing more", () => {
  const r = started();
  send(r, [need(r, 1, "stopped_on")]);
  r.advance(FLOOR_MS);
  send(r, [], 1);
  r.advance(FLOOR_MS);
  send(r, [need(r, 1, "stopped_on")]);
  r.advance(FLOOR_MS);
  assert.equal(r.shown.length, 1, "a need left out of a batch keeps its last state");
});

test("after moved-past the need notifies again", () => {
  const r = started();
  send(r, [need(r, 1, "stopped_on")]);
  r.advance(FLOOR_MS);
  send(r, [need(r, 1, "moved_past")]);
  r.advance(FLOOR_MS);
  assert.equal(r.shown.length, 1);
  send(r, [need(r, 1, "stopped_on")]);
  r.advance(GROUP_MS);
  assert.equal(r.shown.length, 2);
});

test("while a bunki window has the focus the group counts as notified and nothing shows", () => {
  const r = started();
  r.focused = true;
  send(r, [need(r, 1, "stopped_on")]);
  r.advance(GROUP_MS);
  r.focused = false;
  send(r, [need(r, 1, "stopped_on")]);
  r.advance(FLOOR_MS);
  assert.equal(r.shown.length, 0, "it doesn't show later either");
});

test("transitions within a second make one notification naming the oldest, ending \" and 1 more\"", () => {
  const r = started();
  send(r, [need(r, 1, "stopped_on", { age: 5 })]);
  r.advance(500);
  r.state.observe(2, "/other", { v: 1, needs: [need(r, 2, "stopped_on", { raiser: "anchor-q", task: "q", age: 60, text: "x".repeat(120) })] });
  r.advance(GROUP_MS);
  assert.equal(r.shown.length, 1);
  const [n] = r.shown;
  assert.equal(n.title, "task q", "the oldest need, from the other window");
  assert.equal(n.window, 2);
  assert.equal(n.root, "/other");
  assert.ok(n.body.endsWith("... and 1 more"), n.body);
  assert.equal([...n.body].length, 100);
});

test("at most one notification every 30 seconds: a group closing sooner waits it out, taking in what arrives", () => {
  const r = started();
  send(r, [need(r, 1, "stopped_on")]);
  r.advance(GROUP_MS);
  assert.equal(r.shown.length, 1);
  send(r, [need(r, 1, "stopped_on"), need(r, 2, "stopped_on")]);
  r.advance(GROUP_MS);
  assert.equal(r.shown.length, 1, "held");
  send(r, [need(r, 1, "stopped_on"), need(r, 2, "stopped_on"), need(r, 3, "stopped_on")]);
  r.advance(FLOOR_MS);
  assert.equal(r.shown.length, 2);
  assert.ok(r.shown[1].body.endsWith(" and 1 more"), r.shown[1].body);
  const gap = FLOOR_MS;
  assert.ok(gap >= 30_000);
});

test("a need bunki found already there is a baseline: never notified until it moves past and back", () => {
  const r = rig();
  r.state.listed(1, ["top", "r"]);
  send(r, [need(r, 1, "stopped_on")]);
  r.advance(FLOOR_MS);
  assert.equal(r.shown.length, 0, "r was in the first listing");
  send(r, [need(r, 1, "moved_past")]);
  send(r, [need(r, 1, "stopped_on")]);
  r.advance(GROUP_MS);
  assert.equal(r.shown.length, 1);
});

test("a baseline holds when the raiser's first read couldn't tell", () => {
  const r = rig();
  r.state.listed(1, ["top", "r"]);
  send(r, []);
  r.advance(FLOOR_MS);
  send(r, [need(r, 1, "stopped_on")]);
  r.advance(GROUP_MS);
  assert.equal(r.shown.length, 0, "its first read that could tell is still its first");
});

test("a raiser listed only later, or never listed and raising after the start, notifies", () => {
  const r = rig();
  r.state.listed(1, ["top"]);
  r.state.listed(1, ["top", "r"]);
  send(r, [need(r, 1, "stopped_on")]);
  r.advance(GROUP_MS);
  assert.equal(r.shown.length, 1, "r came after the first listing");
  r.advance(FLOOR_MS);
  send(r, [need(r, 2, "stopped_on", { raiser: "anchor-u", task: "", age: 1 })]);
  r.advance(GROUP_MS);
  assert.equal(r.shown.length, 2, "raised a second before the read, after the start");
  assert.equal(r.shown[1].title, "anchor-u");
  r.advance(FLOOR_MS);
  send(r, [need(r, 3, "stopped_on", { raiser: "anchor-v", task: "", age: 3600 })]);
  r.advance(GROUP_MS);
  assert.equal(r.shown.length, 2, "raised before the start: a baseline");
});

test("a window opened later neither replaces the first listing nor re-raises what another window's read already applied", () => {
  const r = rig();
  r.state.listed(1, ["top", "r"]);
  send(r, [need(r, 1, "stopped_on")]);
  r.state.listed(2, ["top"]);
  assert.deepEqual([...r.state.listing(2)], ["top"], "its own listing is kept for its clicks");
  r.advance(FLOOR_MS);
  send(r, [need(r, 1, "stopped_on")], 2);
  r.advance(GROUP_MS);
  assert.equal(r.shown.length, 0, "r's need was a baseline from window 1, and stays stopped-on");
  send(r, [need(r, 2, "stopped_on")], 2);
  r.advance(GROUP_MS);
  assert.equal(r.shown.length, 1, "a new need of a raiser already seen notifies from the new window");
  assert.equal(r.shown[0].window, 2);
  r.state.closed(2);
  assert.equal(r.state.listing(2), undefined, "a closed window is forgotten");
});

test("nothing is taken before the first listing", () => {
  const r = rig();
  assert.equal(send(r, [need(r, 1, "stopped_on")]), true);
  r.state.listed(1, ["top"]);
  send(r, [need(r, 1, "stopped_on")]);
  r.advance(GROUP_MS);
  assert.equal(r.shown.length, 1, "the batch before the listing left no record");
});

test("a refusal turns notifications off once, until the app restarts", () => {
  for (const refuse of [true, "throw"]) {
    const r = started({ refuse });
    send(r, [need(r, 1, "stopped_on")]);
    r.advance(GROUP_MS);
    assert.equal(r.state.off, true, String(refuse));
    assert.equal(r.offs, 1);
    send(r, [need(r, 1, "moved_past")]);
    send(r, [need(r, 1, "stopped_on")]);
    r.advance(FLOOR_MS);
    r.state.refused();
    assert.equal(r.offs, 1, "told once");
  }
});

test("observations apply in readAt order; an older one, from a slow window, can't flap a need", () => {
  const r = started();
  const at = r.now + BATCH_EVERY_MS;
  send(r, [need(r, 1, "moved_past", { at: at - 2000 }), need(r, 1, "stopped_on", { at: at - 4000 })]);
  r.advance(GROUP_MS);
  assert.equal(r.shown.length, 0, "the later read says moved past");
  r.advance(FLOOR_MS);
  const late = r.now + BATCH_EVERY_MS - 8000;
  r.advance(BATCH_EVERY_MS);
  r.state.observe(2, "/ws", { v: 1, needs: [need(r, 2, "stopped_on", { at: r.now })] });
  r.state.observe(3, "/ws", { v: 1, needs: [need(r, 2, "moved_past", { at: late })] });
  r.advance(GROUP_MS);
  assert.equal(r.shown.length, 1, "the slow window's older read is ignored");
  const stale = started();
  send(stale, [need(stale, 1, "stopped_on", { at: stale.now + BATCH_EVERY_MS - STALE_MS - 1 })]);
  stale.advance(GROUP_MS);
  assert.equal(stale.shown.length, 0, "older than ten seconds is dropped");
});

test("a window's batches are taken at most once a second", () => {
  const r = started();
  assert.equal(send(r, []), true);
  r.advance(BATCH_EVERY_MS - 1);
  assert.equal(r.state.observe(1, "/ws", { v: 1, needs: [need(r, 1, "stopped_on")] }), false);
  assert.equal(r.state.observe(2, "/ws", { v: 1, needs: [] }), true, "another window has its own");
});

test("a message that fails a check is dropped whole", () => {
  const r = rig();
  const ok = need(r, 1, "stopped_on");
  assert.notEqual(parseBatch({ v: 1, needs: [ok] }), null);
  const bad = [
    null,
    [],
    { v: 2, needs: [] },
    { v: 1, needs: [], extra: 1 },
    { v: 1, needs: {} },
    { v: 1, needs: Array.from({ length: MAX_NEEDS + 1 }, () => ok) },
    { v: 1, needs: [ok, { ...ok, extra: true }] },
    { v: 1, needs: [{ ...ok, stop: "stopped" }] },
    { v: 1, needs: [{ ...ok, identity: "../etc/000000000001" }] },
    { v: 1, needs: [{ ...ok, identity: "anchor-r/1" }] },
    { v: 1, needs: [{ ...ok, raiser: "9anchor" }] },
    { v: 1, needs: [{ ...ok, task: "a/b" }] },
    { v: 1, needs: [{ ...ok, select: ".." }] },
    { v: 1, needs: [{ ...ok, select: "" }] },
    { v: 1, needs: [{ ...ok, readAt: Number.NaN }] },
    { v: 1, needs: [{ ...ok, age: Number.POSITIVE_INFINITY }] },
    { v: 1, needs: [{ ...ok, age: -1 }] },
    { v: 1, needs: [{ ...ok, body: "x".repeat(401) }] },
    { v: 1, needs: [{ ...ok, title: 7 }] },
    { v: 1, needs: [Object.assign(Object.create({ polluted: true }), ok)] },
  ];
  for (const b of bad) {
    assert.equal(parseBatch(b), null, JSON.stringify(b)?.slice(0, 80));
  }
  assert.deepEqual(parseListed(["a", "b.c", "d_e-1"]), ["a", "b.c", "d_e-1"]);
  for (const l of [null, "a", ["a/b"], [".."], [""], [1], Array.from({ length: MAX_IDS + 1 }, () => "a")]) {
    assert.equal(parseListed(l), null, JSON.stringify(l)?.slice(0, 40));
  }
  r.state.listed(1, ["top"]);
  assert.equal(r.state.listed(1, ["a/b"]), false);
  assert.deepEqual([...r.state.listing(1)], ["top"], "a bad listing changes nothing");
  assert.equal(send(r, [ok, { ...ok, identity: "bad" }]), false);
  r.advance(GROUP_MS);
  assert.equal(r.shown.length, 0);
});

test("markup, control and invisible characters never reach the notifier", () => {
  const r = started();
  const text = 'Merge <a href="https://x.example">this</a> <img src=x onerror=alert(1)> &amp; go\u202e\u200b\u0007\n';
  send(r, [{ ...need(r, 1, "stopped_on"), title: "<b>task</b>\u2066", body: text }]);
  r.advance(GROUP_MS);
  const [n] = r.shown;
  for (const s of [n.title, n.body]) {
    assert.doesNotMatch(s, /[<>&\u202e\u200b\u0007\n\u2066]/u, s);
  }
  assert.equal(n.title, "btask/b");
  assert.equal(notifyText("a\uFE0Fb\u2800c\uFFFD"), "abc");
  assert.equal(cut("x".repeat(101), 100), "x".repeat(97) + "...");
  assert.equal(cut("x".repeat(100), 100), "x".repeat(100));
});

test("a click goes to the window that sent it while it still shows that workspace, else the one on it, else a new one", () => {
  const roots = new Map([
    [1, "/ws"],
    [2, "/other"],
    [3, "/ws"],
  ]);
  const rootOf = (w) => roots.get(w);
  const on = (root) => [...roots].find(([, r]) => r === root)?.[0];
  assert.equal(clickWindow({ window: 3, root: "/ws" }, rootOf, on), 3);
  assert.equal(clickWindow({ window: 2, root: "/ws" }, rootOf, on), 1, "window 2 moved to another workspace");
  assert.equal(clickWindow({ window: 9, root: "/ws" }, rootOf, on), 1, "window 9 closed");
  assert.equal(clickWindow({ window: 9, root: "/gone" }, rootOf, on), "open");
  assert.equal(clickWindow({ window: 9, root: null }, rootOf, on), "open");
});
