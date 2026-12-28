// What the notification rule (src/shared/notify.ts) does with macOS's answer,
// run by hand against a fake clock, focus, notifier and gate. The gate stands
// for what bunki read from macOS just before a notification is shown: show it,
// drop it, or keep it while macOS's own question is still open. On Linux there
// is no gate, which test/notify.test.mjs covers.
import { test } from "node:test";
import assert from "node:assert/strict";
import { GROUP_MS, NotifyState, STALE_MS } from "../src/shared/notify.ts";

const START = 1_000_000;

// rig is a NotifyState on a clock the test moves by hand, with a gate that
// answers r.verdict at once.
function rig() {
  let now = START;
  let next = 1;
  const timers = new Map();
  const r = {
    focused: false,
    verdict: "show",
    handled: true,
    shown: [],
    offs: 0,
    check: (fn) => fn(r.verdict),
    get now() {
      return now;
    },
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
    // send sends one window's snapshot: each need as [raiser, number, stop, age].
    send(...needs) {
      const sent = r.state.observe(1, "/w", {
        v: 1,
        needs: needs.map(([raiser, n, stop = "stopped_on", age = 0]) => ({
          identity: `${raiser}/${String(n).padStart(12, "0")}`,
          stop,
          readAt: now,
          raiser,
          task: raiser,
          age,
          title: raiser,
          body: `question ${n}`,
          select: raiser,
        })),
      });
      assert.ok(sent, "the snapshot was taken");
    },
  };
  r.state = new NotifyState({
    notifier: {
      show(n) {
        r.shown.push(n);
        return true;
      },
    },
    focused: () => r.focused,
    clock: {
      now: () => now,
      set(fn, ms) {
        const id = next++;
        timers.set(id, { at: now + ms, fn });
        return id;
      },
      clear: (id) => timers.delete(id),
    },
    onOff: () => r.offs++,
    gate: { check: (fn) => r.check(fn), failed: () => r.handled },
  });
  assert.ok(r.state.listed(1, []));
  return r;
}

test("when macOS says no, no notification is handed to it, and the next one shows once it's allowed", () => {
  const r = rig();
  r.verdict = "drop";
  r.send(["a", 1]);
  r.advance(GROUP_MS);
  assert.equal(r.shown.length, 0, 'macOS said "Notifications are not allowed for this application", and bunki still counted one as shown');
  assert.equal(r.offs, 0, "nothing is off until a restart");
  r.verdict = "show";
  r.advance(5000);
  r.send(["a", 1], ["b", 1]);
  r.advance(GROUP_MS);
  assert.deepEqual(
    r.shown.map((n) => n.title),
    ["b"],
  );
});

test("a notification due while macOS is asking shows after Allow, if its session still waits on it", () => {
  const r = rig();
  r.verdict = "keep";
  r.send(["a", 1]);
  r.advance(GROUP_MS);
  assert.equal(r.shown.length, 0);
  r.advance(60_000);
  r.send(["a", 1]);
  r.verdict = "show";
  r.state.answered(true);
  r.advance(GROUP_MS);
  assert.deepEqual(r.shown.map((n) => n.body), ["question 1"]);
  r.state.answered(true);
  r.advance(GROUP_MS);
  assert.equal(r.shown.length, 1, "it shows once");
});

test("after Allow nothing shows for a question that moved past, or that no read of the last 10 seconds found", () => {
  for (const [name, then] of [
    ["moved past", (r) => r.send(["a", 1, "moved_past"])],
    ["gone from the snapshots", (r) => (r.send(), r.advance(STALE_MS + 1 - 5000))],
  ]) {
    const r = rig();
    r.verdict = "keep";
    r.send(["a", 1]);
    r.advance(5000);
    then(r);
    r.verdict = "show";
    r.state.answered(true);
    r.advance(GROUP_MS);
    assert.equal(r.shown.length, 0, name);
  }
});

test("after Allow at most one question per session shows, its newest", () => {
  const r = rig();
  r.verdict = "keep";
  r.send(["a", 1, "stopped_on", 9]);
  r.advance(GROUP_MS);
  r.send(["a", 1, "stopped_on", 10], ["a", 2, "stopped_on", 0]);
  r.advance(GROUP_MS);
  r.verdict = "show";
  r.state.answered(true);
  r.advance(GROUP_MS);
  assert.deepEqual(r.shown.map((n) => n.body), ["question 2"]);
});

test("after Allow nothing shows while a bunki window has the focus, and after Don't Allow nothing at all", () => {
  for (const [allowed, focused] of [
    [true, true],
    [false, false],
  ]) {
    const r = rig();
    r.verdict = "keep";
    r.send(["a", 1]);
    r.advance(GROUP_MS);
    r.verdict = allowed ? "show" : "drop";
    r.focused = focused;
    r.state.answered(allowed);
    r.advance(GROUP_MS);
    r.focused = false;
    r.state.answered(true);
    r.advance(GROUP_MS);
    assert.equal(r.shown.length, 0);
  }
});

test("a gate that takes its time holds the group open, taking in what arrives", () => {
  const r = rig();
  let tell = () => {};
  r.check = (fn) => {
    tell = fn;
  };
  r.send(["a", 1, "stopped_on", 5]);
  r.advance(GROUP_MS);
  r.advance(500);
  r.send(["a", 1, "stopped_on", 6], ["b", 1]);
  r.advance(3000);
  assert.equal(r.shown.length, 0);
  assert.equal(r.state.off, false);
  tell("show");
  assert.deepEqual(r.shown.map((n) => [n.title, n.body]), [["a", "question 1 and 1 more"]]);
});

test("when the reading before a notification finds the question answered, what was kept shows with it", () => {
  const r = rig();
  r.verdict = "keep";
  r.send(["a", 1]);
  r.advance(GROUP_MS);
  r.check = (fn) => {
    r.state.answered(true);
    fn("show");
  };
  r.advance(5000);
  r.send(["a", 1, "stopped_on", 9], ["b", 1]);
  r.advance(GROUP_MS);
  assert.deepEqual(r.shown.map((n) => n.body), ["question 1 and 1 more"]);
});

test("a failed notification the gate takes care of turns nothing off, and one it can't does", () => {
  const r = rig();
  r.state.refused();
  assert.equal(r.offs, 0);
  r.send(["a", 1]);
  r.advance(GROUP_MS);
  assert.equal(r.shown.length, 1);
  r.handled = false;
  r.state.refused();
  assert.equal(r.offs, 1);
  assert.equal(r.state.off, true);
});
