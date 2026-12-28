// What the notification rule (src/shared/notify.ts) does with macOS's answer,
// run by hand against a fake clock, focus, notifier and gate. The gate stands
// for what bunki read from macOS just before a notification is shown: show it,
// drop it, or keep it while macOS's own question is still open. On Linux there
// is no gate, which test/notify.test.mjs covers.
import { test } from "node:test";
import assert from "node:assert/strict";
import { GROUP_MS, NotifyState } from "../src/shared/notify.ts";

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
    gate: { check: (fn) => fn(r.verdict), failed: () => r.handled },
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
