// The hub that reads the feed for every window (ui/src/feed/hub.ts), against
// the stand-in feed.
import assert from "node:assert/strict";
import { test } from "node:test";
import { Hub, type FromHub } from "../src/feed/hub";
import { MAX_WINDOWS, type Shown } from "../src/feed/requests";
import type { Key, Tail, Line } from "../src/store";
import { FakeClock, item, session, settle, StandInCore, talk, TestWindow } from "./standinfeed";

const A = "/w/a";
const B = "/w/b";

// start gives a hub on a bunki-core that holds two sessions in workspace A and
// one in B, each with everything the feed can say about it.
function start(): { clock: FakeClock; core: StandInCore; hub: Hub; open: (workspace: string, id?: string, credential?: string) => TestWindow } {
  const clock = new FakeClock();
  const core = new StandInCore(clock);
  core.commit({
    list: { sessions: ["a1", "a2", "b1"], mode: "listing", problems: [], waiting: false, stale_workspaces: [] },
    "session/a1": session("a1", A),
    "session/a2": session("a2", A),
    "session/b1": session("b1", B),
    "talk/a1": talk([item("i1", 0), item("i2", 10)]),
    "talk/a2": talk([item("i3", 0)]),
    "talk/b1": talk([item("i4", 0)]),
    "steps/a1": { status: "none" },
    "steps/b1": { status: "none" },
    "needs/a1": { status: "ok", unread: false, needs: [] },
    "needs/b1": { status: "ok", unread: false, needs: [] },
    "raiser/a1/x/y": { wait: { status: "ok" } },
    "raiser/b1/x": { wait: { status: "ok" } },
    [`lineage/${A}`]: { status: "read" },
    [`lineage/${B}`]: { status: "read" },
  });
  const hub = new Hub(core.fetch, clock);
  const open = (workspace: string, id?: string, credential?: string): TestWindow =>
    new TestWindow(hub, clock, { workspace, ...(id !== undefined && { open: id }) }, credential);
  return { clock, core, hub, open };
}

const EVERY: Key[] = [
  "list", "session/a1", "session/a2", "session/b1", "talk/a1", "talk/a2", "talk/b1", "steps/a1", "steps/b1",
  "needs/a1", "needs/b1", "raiser/a1/x/y", "raiser/b1/x", `lineage/${A}`, `lineage/${B}`,
];

const held = (window: TestWindow): Key[] => EVERY.filter((key) => window.store.get(key) !== undefined);

const OF_A: Key[] = ["list", "session/a1", "session/a2", "needs/a1", "raiser/a1/x/y", `lineage/${A}`];
const OF_B: Key[] = ["list", "session/b1", "needs/b1", "raiser/b1/x", `lineage/${B}`];
const inOrder = (keys: Key[]): Key[] => EVERY.filter((key) => keys.includes(key));

test("three windows on one hub share one feed, and each gets what it shows and nothing of the others'", async () => {
  const { core, open } = start();
  const a1 = open(A, "a1");
  const a2 = open(A, "a2");
  await settle();
  assert.deepEqual(held(a1), inOrder([...OF_A, "talk/a1", "steps/a1"]));
  assert.deepEqual(held(a2), inOrder([...OF_A, "talk/a2"]));
  const b = open(B, "b1");
  await settle();
  assert.deepEqual(held(b), inOrder([...OF_B, "talk/b1", "steps/b1"]));
  assert.deepEqual(held(a1), inOrder([...OF_A, "talk/a1", "steps/a1"]), "the third window changed what the first holds");
  assert.equal(core.opens.length, 1);
  assert.equal(core.open, 1);

  // A commit goes to the windows that show it, and the others hear nothing.
  const lines = [a1, a2, b].map((w) => w.lines.length);
  core.commit({ "session/b1": session("b1", B, { mark: "your_turn" }) });
  await settle();
  assert.equal(b.store.get("session/b1")?.mark, "your_turn");
  assert.deepEqual([a1, a2, b].map((w, i) => w.lines.length - (lines[i] ?? 0)), [0, 0, 1]);

  // An entry that's gone goes from the windows that had it.
  core.commit({}, ["session/a2", "talk/a2"]);
  await settle();
  assert.equal(a1.store.get("session/a2"), undefined);
  assert.equal(a2.store.get("talk/a2"), undefined);
  assert.equal(b.lines.length - (lines[2] ?? 0), 1);
});

test("a window that joins late gets the entries held at once, with nothing asked of bunki-core for them", async () => {
  const { core, open } = start();
  open(A, "a1");
  await settle();
  // bunki-core answers nothing from here on, so all it gets is what's held.
  core.hangs = true;
  const late = open(A, "a1");
  await settle();
  assert.deepEqual(held(late), inOrder([...OF_A, "talk/a1", "steps/a1"]));
  assert.deepEqual(late.said, ["connected"]);
  assert.equal(late.lines.length, 1);
  assert.equal(core.opens.length, 1);

  // One that shows something new has the rest of it at once.
  const other = open(A, "a2");
  await settle();
  assert.deepEqual(held(other), inOrder(OF_A));
});

test("a conversation that grows reaches a window that has it as its new items alone", async () => {
  const { core, hub } = start();
  const tails: (Tail | undefined)[] = [];
  const said = hub.join((message: FromHub) => {
    if (message.kind === "line") {
      tails.push(message.line.talks?.["talk/a1"]);
    }
  });
  said({ kind: "hello", credential: "cred", shown: { workspace: A, open: "a1" } });
  await settle();
  core.commit({ "talk/a1": talk([item("i1", 0), item("i2", 10), item("i5", 20)]) });
  await settle();
  assert.deepEqual(tails.map((t) => [t?.keep, t?.items.map((i) => i.id)]), [[0, ["i1", "i2"]], [2, ["i5"]]]);
});

test("a window that selects something else gets the change alone, and bunki-core is told", async () => {
  const { core, open } = start();
  const window = open(A, "a1");
  await settle();
  window.show({ workspace: B, open: "b1" });
  await settle();
  assert.deepEqual(held(window), inOrder([...OF_B, "talk/b1", "steps/b1"]));
  assert.deepEqual(core.interests.at(-1)?.windows.map((w) => [w.workspace, w.open]), [[B, "b1"]]);
  assert.equal(core.opens.length, 1);
});

test("a window that knows its workspace by a link gets all of it, and the folder the link leads to", async () => {
  const { clock, core, open } = start();
  core.leads("/link", A);
  core.readWorkspaces();
  const link = open("/link", "a1");
  await settle();
  assert.deepEqual(held(link), inOrder([...OF_A, "talk/a1", "steps/a1"]));
  assert.deepEqual(link.folders, { "/link": A });

  // One with the folder itself beside it is told of its own name alone, and
  // the first isn't told again.
  const folder = open(A);
  await settle();
  assert.deepEqual(held(folder), inOrder(OF_A));
  assert.deepEqual(folder.folders, { [A]: A });
  const lines = link.lines.length;
  core.commit({ "session/a2": session("a2", A, { mark: "your_turn" }) });
  await settle();
  assert.deepEqual([link, folder].map((w) => w.store.get("session/a2")?.mark), ["your_turn", "your_turn"]);
  assert.deepEqual(link.lines.slice(lines).map((l) => l.folders), [undefined]);

  // Both keep it all through a break, and a commit after it.
  core.breakFeeds();
  await clock.pass(6_000);
  assert.deepEqual([link, folder].map((w) => held(w)), [inOrder([...OF_A, "talk/a1", "steps/a1"]), inOrder(OF_A)]);
  assert.deepEqual([link, folder].map((w) => w.folders), [{ "/link": A }, { [A]: A }]);
});

// Until niwa's workspaces are read, bunki-core takes a link for a folder of its
// own, and no feed sets that reading off.
test("a window that comes by a link before the workspaces were read has its open session, and the workspace at the next beat after", async () => {
  const { clock, core, open } = start();
  core.leads("/link", A);
  const link = open("/link", "a1");
  await settle();
  const early = inOrder(["list", "session/a1", "talk/a1", "steps/a1"]);
  assert.deepEqual(held(link), early);
  assert.deepEqual(link.folders, { "/link": "/link" });
  await clock.pass(11_000);
  assert.deepEqual([held(link), link.folders], [early, { "/link": "/link" }]);
  core.readWorkspaces();
  await clock.pass(3_000);
  assert.deepEqual(held(link), early);
  await clock.pass(2_000);
  assert.deepEqual(held(link), inOrder([...OF_A, "talk/a1", "steps/a1"]));
  assert.deepEqual(link.folders, { "/link": A });

  // The link leads elsewhere later on.
  core.leads("/link", B);
  core.readWorkspaces();
  await clock.pass(5_000);
  assert.deepEqual(held(link), inOrder([...OF_B, "session/a1", "talk/a1", "steps/a1"]));
  assert.deepEqual(link.folders, { "/link": B });
  assert.deepEqual([core.opens.length, link.said], [1, ["connecting", "connected"]]);
});

test("a window that comes by a link to a workspace another one shows gets it with the folder alone", async () => {
  const { core, open } = start();
  core.leads("/link", A);
  core.readWorkspaces();
  open(A);
  await settle();
  const link = open("/link");
  await settle();
  // bunki-core had nothing new to send but the folder.
  assert.deepEqual(link.lines.map((l) => [l.whole, l.folders]), [[true, undefined], [false, { "/link": A }]]);
  assert.deepEqual(held(link), inOrder(OF_A));

  // It names nothing any more, and then the link again.
  link.show({ workspace: "" });
  await settle();
  assert.deepEqual(held(link), ["list"]);
  link.show({ workspace: "/link" });
  await settle();
  assert.deepEqual(held(link), inOrder(OF_A));
  assert.deepEqual(link.folders, { "/link": A });
});

test("a window that leaves its link and comes straight back is told the folder again", async () => {
  const { core, open } = start();
  core.leads("/link", A);
  core.readWorkspaces();
  open(A);
  const link = open("/link");
  await settle();
  let answer = (): void => {};
  core.atInterest = () => new Promise((resolve) => (answer = resolve));
  link.show({ workspace: B });
  await settle();
  link.show({ workspace: "/link" });
  await settle();
  // The first interest brings a whole line, which knows nothing of the link.
  const lines = link.lines.length;
  core.atInterest = undefined;
  answer();
  await settle();
  assert.deepEqual(link.lines.slice(lines).map((l) => [l.whole, l.folders]), [[true, undefined], [false, { "/link": A }]]);
  assert.deepEqual(link.folders, { "/link": A });
  assert.deepEqual(held(link), inOrder(OF_A));
});

test("interests go one at a time, and of those that waited only the latest", async () => {
  const { core, open } = start();
  const window = open(A);
  await settle();
  let answer = (): void => {};
  core.atInterest = () => new Promise((resolve) => (answer = resolve));
  window.show({ workspace: A, open: "a1" });
  await settle();
  window.show({ workspace: A, open: "a2" });
  window.show({ workspace: B, open: "b1" });
  await settle();
  assert.deepEqual(core.interests.map((a) => a.windows[0]?.open), ["a1"]);
  core.atInterest = undefined;
  answer();
  await settle();
  assert.deepEqual(core.interests.slice(0, 2).map((a) => a.windows[0]?.open), ["a1", "b1"]);
});

test("an interest that fails is sent again, one that's no use isn't, and a feed that's gone is replaced", async () => {
  const { clock, core, open } = start();
  const window = open(A);
  await settle();
  core.interestStatus = 500;
  window.show({ workspace: B });
  await clock.pass(3_000);
  assert.ok(core.interests.length >= 3 && core.interests.length <= 4, `sent ${core.interests.length} times in 3 seconds`);
  core.interestStatus = undefined;
  await clock.pass(1_000);
  assert.deepEqual(held(window), inOrder(OF_B));

  core.interestStatus = 400;
  const sent = core.interests.length;
  window.show({ workspace: A });
  await clock.pass(4_000);
  assert.equal(core.interests.length, sent + 1);
  assert.equal(core.opens.length, 1);

  core.interestStatus = 404;
  window.show({ workspace: A, open: "a1" });
  await settle();
  assert.equal(core.opens.length, 2);
  assert.deepEqual(held(window), inOrder([...OF_A, "talk/a1", "steps/a1"]));
  assert.deepEqual(window.said, ["connecting", "connected"]);
});

test("a feed that breaks is opened again at once and brings everything, and nobody is told", async () => {
  const { clock, core, open } = start();
  const window = open(A, "a1");
  await clock.pass(6_000);
  core.down = true;
  core.breakFeeds();
  await clock.pass(6_000);
  core.commit({ "session/a1": session("a1", A, { mark: "waiting" }) }, ["session/a2"]);
  core.down = false;
  const upAt = clock.now();
  await clock.pass(5_000);
  assert.equal(core.open, 1);
  const opened = core.opens.at(-1);
  assert.ok(opened !== undefined && opened.at - upAt <= 5_000);
  assert.equal(window.lines.at(-1)?.whole, true);
  assert.equal(window.store.get("session/a1")?.mark, "waiting");
  assert.equal(window.store.get("session/a2"), undefined, "an entry that went during the break is still there");
  await clock.pass(20_000);
  assert.deepEqual(window.said, ["connecting", "connected"]);
});

test("a broken connection is told 10 seconds after it broke, and one that's back by then never", async () => {
  const { clock, core, open } = start();
  const window = open(A);
  await clock.pass(6_000);
  core.down = true;
  core.breakFeeds();
  const broke = clock.now();
  await clock.pass(9_900);
  assert.deepEqual(core.opens.slice(1).map((a) => a.at - broke), [0, 1_000, 3_000, 7_000]);
  assert.deepEqual(window.said, ["connecting", "connected"]);
  await clock.pass(200);
  assert.deepEqual(window.states.at(-1), { at: broke + 10_000, state: "lost" });
  await clock.pass(30_000);
  core.down = false;
  await clock.pass(5_000);
  assert.deepEqual(window.said, ["connecting", "connected", "lost", "connected"]);

  // The next break is counted from its own start, and this one is over at the
  // fourth try.
  await clock.pass(5_000);
  core.down = true;
  core.breakFeeds();
  await clock.pass(6_900);
  core.down = false;
  await clock.pass(30_000);
  assert.deepEqual(window.said, ["connecting", "connected", "lost", "connected"]);
});

test("a feed that goes silent is broken after 12 seconds, and lost 15 after its last line", async () => {
  const { clock, core, open } = start();
  const window = open(A);
  await clock.pass(5_000);
  const last = clock.now();
  core.quiet = true;
  core.hangs = true;
  await clock.pass(11_900);
  assert.equal(core.opens.length, 1);
  await clock.pass(200);
  assert.equal(core.opens.length, 2);
  await clock.pass(10_000);
  const lost = window.states.find((s) => s.state === "lost");
  assert.equal(lost && lost.at - last, 15_000);
  // A try that isn't answered doesn't hold up the next.
  assert.ok(core.opens.length >= 3, "a try that hung was the last one");
  core.hangs = false;
  await clock.pass(10_000);
  assert.equal(window.said.at(-1), "connected");
});

// Each is a feed on which a line of the test's own comes in pieces: the first
// commit, or one after it.
for (const which of ["first commit", "later line"]) {
  const pieces = (): { clock: FakeClock; core: StandInCore; window: TestWindow; parts: string[] } => {
    const { clock, core, open } = start();
    core.quiet = true;
    core.withheld = which === "first commit";
    const window = open(A, "a1");
    const line = { kind: "commit", seq: 9, whole: true, put: { "session/a1": session("a1", A) }, talks: { "talk/a1": { head: talk([]), keep: 0, items: [item("long", 0)] } }, drop: [] };
    const text = `${JSON.stringify(line)}\n`;
    const size = Math.ceil(text.length / 6);
    return { clock, core, window, parts: Array.from({ length: 6 }, (_, i) => text.slice(i * size, (i + 1) * size)) };
  };

  test(`a ${which} that comes slowly keeps the feed, however long it takes`, async () => {
    const { clock, core, window, parts } = pieces();
    await settle();
    for (const part of parts) {
      await clock.pass(11_000);
      core.sayText(part);
    }
    await settle();
    assert.equal(core.opens.length, 1);
    assert.deepEqual(window.store.get("talk/a1")?.items.map((i) => i.text), ["long"]);
    assert.equal(window.said.at(-1), "connected");
  });

  test(`a ${which} that stops halfway is a break after 12 seconds`, async () => {
    const { clock, core, parts } = pieces();
    await clock.pass(4_000);
    core.sayText(parts.slice(0, 3).join(""));
    await clock.pass(11_900);
    assert.equal(core.opens.length, 1);
    await clock.pass(200);
    assert.equal(core.opens.length, 2);
  });
}

test("a feed that breaks as soon as it opens isn't asked for without pause", async () => {
  const { clock, core, open } = start();
  open(A);
  await settle();
  const before = core.opens.length;
  for (let i = 0; i < 200; i++) {
    core.breakFeeds();
    await clock.pass(100);
  }
  assert.ok(core.opens.length - before <= 7, `${core.opens.length - before} tries in 20 seconds`);
});

test("a window that stops answering is named with its seconds of silence, dropped after 30, and taken back", async () => {
  const { clock, core, open } = start();
  const stays = open(A, "a1");
  const crashes = open(B, "b1");
  await clock.pass(5_000);
  const last = clock.now();
  crashes.crashed = true;
  await clock.pass(9_900);
  const quiet = core.interests.length;
  assert.equal(core.interests.at(-1)?.windows.some((w) => w.silent !== undefined), false);
  await clock.pass(200);
  assert.equal(core.interests.length, quiet + 1);
  const named = core.interests.at(-1);
  assert.deepEqual(named?.windows.map((w) => [w.open, w.silent]).sort(), [["a1", undefined], ["b1", 10]]);
  assert.equal(named?.at, last + 10_000);

  // It's named once: bunki-core counts on from there. A new feed says how long
  // it has been by then.
  await clock.pass(7_000);
  assert.equal(core.interests.length, quiet + 1);
  core.breakFeeds();
  await settle();
  assert.equal(core.opens.at(-1)?.windows.find((w) => w.open === "b1")?.silent, 17);

  await clock.pass(last + 30_000 - clock.now());
  assert.deepEqual(core.interests.at(-1)?.windows.map((w) => w.open), ["a1"]);
  assert.deepEqual(stays.said, ["connecting", "connected"]);

  core.commit({ "session/b1": session("b1", B, { mark: "your_turn" }) });
  crashes.crashed = false;
  crashes.show({ workspace: B, open: "b1" });
  await settle();
  assert.deepEqual(core.interests.at(-1)?.windows.map((w) => w.open).sort(), ["a1", "b1"]);
  assert.equal(crashes.store.get("session/b1")?.mark, "your_turn");
});

test("a window taken back is told how the feed is by then, whichever way it changed", async () => {
  for (const back of ["here", "show"]) {
    const { clock, core, open } = start();
    open(A);
    const window = open(B);
    const answer = (): void => (back === "here" ? window.hears({ kind: "ask" }) : window.show({ workspace: B }));
    await clock.pass(6_000);
    window.crashed = true;
    await clock.pass(31_000);
    core.down = true;
    core.breakFeeds();
    await clock.pass(12_000);
    window.crashed = false;
    answer();
    await settle();
    assert.equal(window.said.at(-1), "lost", back);
    window.crashed = true;
    await clock.pass(31_000);
    core.down = false;
    await clock.pass(6_000);
    window.crashed = false;
    answer();
    await settle();
    assert.equal(window.said.at(-1), "connected", back);
  }
});

test("a line that can't be read is a break, and the windows are told the kind of error and nothing of the line", async () => {
  const { core, hub } = start();
  const errors: string[] = [];
  hub.join((message) => {
    if (message.kind === "error") {
      errors.push(message.text);
    }
  })({ kind: "hello", credential: "cred", shown: { workspace: A } });
  await settle();
  core.sayText("said in confidence\n");
  await settle();
  assert.deepEqual(errors, ["SyntaxError"]);
  assert.equal(core.opens.length, 2);
  assert.equal(core.open, 1);
});

test("a window that says goodbye is gone at once, and is there again when its page comes back", async () => {
  const { clock, core, open } = start();
  open(A, "a1");
  const goes = open(B, "b1");
  await settle();
  goes.leave();
  await settle();
  assert.deepEqual(core.interests.at(-1)?.windows.map((w) => w.open), ["a1"]);
  const lines = goes.lines.length;
  await clock.pass(6_000);
  assert.equal(goes.lines.length, lines);
  assert.deepEqual(core.interests.at(-1)?.windows.map((w) => w.open), ["a1"], "an answer took it back");

  goes.comeBack();
  await settle();
  assert.deepEqual(core.interests.at(-1)?.windows.map((w) => w.open).sort(), ["a1", "b1"]);
  assert.equal(goes.lines[lines]?.whole, true);
});

test("a window dropped as silent keeps what it shows when it's taken back, until the feed has brought it", async () => {
  const { clock, core, open } = start();
  open(A, "a1");
  const goes = open(B, "b1");
  await clock.pass(6_000);
  const shows = held(goes);
  goes.crashed = true;
  await clock.pass(60_000);
  assert.deepEqual(core.interests.at(-1)?.windows.map((w) => w.open), ["a1"]);
  const lines = goes.lines.length;
  goes.crashed = false;
  core.interestStatus = 500;
  goes.hears({ kind: "ask" });
  goes.hears({ kind: "ask" });
  await clock.pass(10_000);
  assert.equal(goes.lines.length, lines, "it was given a line without its entries");
  assert.deepEqual(held(goes), shows);
  core.interestStatus = undefined;
  core.rereads = 1_500;
  for (let i = 0; i < 6; i++) {
    await clock.pass(500);
    assert.deepEqual(held(goes), shows);
  }
  assert.equal(goes.lines[lines]?.whole, true);
});

// joined is a window that already shows entries, workspace B's and its session
// b1's unless told otherwise. It gives the lines the window was sent.
function joined(hub: Hub, shown: Shown = { workspace: B, open: "b1" }): () => Line[] {
  const got: FromHub[] = [];
  hub.join((message) => got.push(message))({ kind: "hello", credential: "cred", shown, keeps: true });
  return () => got.flatMap((message) => (message.kind === "line" ? [message.line] : []));
}

test("a whole line for one interest isn't taken for the next one's", async () => {
  const { clock, core, hub, open } = start();
  open(A);
  await settle();
  core.withheld = true;
  open("/w/c");
  await settle();
  assert.equal(core.interests.length, 1);
  // The answer to that one is in, and its line isn't.
  const lines = joined(hub, { workspace: B });
  await settle();
  core.sayAll({ kind: "commit", seq: 1, whole: true, folders: { [A]: A, "/w/c": "/w/c" }, put: { "session/a1": session("a1", A) } });
  await settle();
  assert.equal(lines().length, 0, "the window was given a line without its entries");
  assert.equal(core.interests.length, 2);
  core.withheld = false;
  core.catchUp();
  await clock.pass(100);
  assert.equal(lines().length, 1);
});

test("a whole line that comes of a link's new folder isn't taken for an interest on its way", async () => {
  const { clock, core, open } = start();
  const link = open("/link");
  const goes = open(B);
  await clock.pass(3_000);
  goes.leave();
  await clock.pass(3_000);
  const shows = held(goes);
  const lines = goes.lines.length;
  let answer = (): void => {};
  core.atInterest = () => new Promise((resolve) => (answer = resolve));
  goes.comeBack();
  await settle();
  // niwa lists the link's workspace, and a beat comes, before bunki-core has
  // taken the interest.
  core.leads("/link", A);
  core.readWorkspaces();
  await clock.pass(5_000);
  assert.deepEqual(held(link), inOrder(OF_A));
  assert.equal(goes.lines.length, lines, "it was given a line without its entries");
  core.atInterest = undefined;
  answer();
  await settle();
  assert.deepEqual(goes.lines.slice(lines).map((l) => l.whole), [true]);
  assert.deepEqual(held(goes), shows);
});

// The feed's first line comes while the interest that names the window hasn't
// reached bunki-core.
for (const interest of ["fails once", "takes 3 seconds"]) {
  test(`a window that comes back keeps what it shows when its interest ${interest}`, async () => {
    const { clock, core, hub, open } = start();
    if (interest === "fails once") {
      core.interestStatus = 500;
    } else {
      core.atInterest = () => new Promise((resolve) => clock.after(3_000, resolve));
    }
    core.withheld = true;
    open(A);
    await settle();
    const lines = joined(hub, { workspace: B });
    await settle();
    assert.deepEqual([core.opens, core.interests].map((asked) => asked.map((a) => a.windows.map((w) => w.workspace).sort())), [[[A]], [[A, B]]]);
    core.withheld = false;
    core.catchUp();
    await settle();
    core.interestStatus = undefined;
    for (let i = 0; i < 12; i++) {
      await clock.pass(500);
      const [first] = lines();
      assert.ok(first === undefined || "session/b1" in (first.put ?? {}), `a line without its entries after ${(i + 1) / 2} seconds`);
    }
    assert.equal(lines()[0]?.whole, true, "it went on waiting");
  });
}

test("a window that keeps what it shows waits for a line that comes slowly", async () => {
  const { clock, core, hub, open } = start();
  open(A);
  await settle();
  core.withheld = true;
  const lines = joined(hub);
  await settle();
  const line = JSON.stringify({ kind: "commit", seq: 1, whole: true, folders: { [A]: A, [B]: B }, put: { "session/b1": session("b1", B) }, talks: { "talk/b1": { head: { status: "ok" }, keep: 0, items: [] } } });
  for (let i = 0; i < 5; i++) {
    core.quiet = true;
    core.sayText(line.slice(i * 20, (i + 1) * 20));
    await clock.pass(1_500);
  }
  assert.equal(lines().length, 0, "it was given a line while its own was coming in");
  core.sayText(`${line.slice(100)}\n`);
  await settle();
  assert.equal(lines().length, 1);
  assert.equal(core.open, 1);
});

test("a window that keeps what it shows waits for a line that began in the same piece as the last one ended", async () => {
  const { clock, core, hub, open } = start();
  open(A);
  await settle();
  core.withheld = true;
  core.quiet = true;
  const lines = joined(hub, { workspace: B });
  await settle();
  const line = JSON.stringify({ kind: "commit", seq: 1, whole: true, folders: { [A]: A, [B]: B }, put: { "session/b1": session("b1", B) } });
  core.sayText(`{"kind":"beat"}\n${line.slice(0, 20)}`);
  await clock.pass(5_000);
  assert.equal(lines().length, 0, "it was given a line while its own was coming in");
  core.sayText(`${line.slice(20)}\n`);
  await settle();
  assert.deepEqual(lines().map((l) => "session/b1" in (l.put ?? {})), [true]);
});

test("a window whose conversation never comes gets the rest", async () => {
  const { clock, core, hub, open } = start();
  open(A);
  await settle();
  const lines = joined(hub, { workspace: B, open: "gone" });
  await clock.pass(1_000);
  assert.equal(lines().length, 0);
  await clock.pass(2_000);
  assert.equal(lines().length, 1);
  assert.equal(core.open, 1);
});

// bunki-core has done what an interest asks before its answer arrives, and the
// answer can be lost.
for (const answer of ["late", "lost"]) {
  test(`a window that leaves and comes back keeps what it shows when the answer to its leaving is ${answer}`, async () => {
    const { clock, core } = start();
    let arrive: (() => void) | undefined;
    let leaves = false;
    const hub = new Hub(async (path, init) => {
      const response = await core.fetch(path, init);
      if (!leaves || init?.method !== "PUT") {
        return response;
      }
      leaves = false;
      if (answer === "lost") {
        return Response.json({}, { status: 500 });
      }
      await new Promise<void>((resolve) => (arrive = resolve));
      return response;
    }, clock);
    new TestWindow(hub, clock, { workspace: A, open: "a1" });
    const goes = new TestWindow(hub, clock, { workspace: B, open: "b1" });
    await clock.pass(6_000);
    const shows = held(goes);
    const lines = goes.lines.length;
    leaves = true;
    goes.leave();
    await settle();
    assert.deepEqual(core.interests.at(-1)?.windows.map((w) => w.open), ["a1"]);
    goes.comeBack();
    await settle();
    assert.equal(goes.lines.length, lines, "it was given a line without its entries");
    arrive?.();
    await clock.pass(3_000);
    assert.deepEqual(core.interests.at(-1)?.windows.map((w) => w.open).sort(), ["a1", "b1"]);
    assert.equal(goes.lines[lines]?.whole, true);
    assert.deepEqual(held(goes), shows);
  });
}

test("a window that shows something nobody knows of gets its line once the interest is taken", async () => {
  const { clock, core, hub, open } = start();
  open(A);
  await settle();
  const got: FromHub[] = [];
  const say = hub.join((message) => got.push(message));
  say({ kind: "hello", credential: "cred", shown: { workspace: "/w/none" }, keeps: true });
  await settle();
  const lines = (): number => got.filter((message) => message.kind === "line").length;
  assert.equal(lines(), 0);
  await clock.pass(2_500);
  assert.equal(lines(), 1, "nothing new came, and the window went on waiting");
  assert.equal(core.open, 1);
});

test("a refused credential is no lost connection, isn't tried again, and gives way to the next window's", async () => {
  const { clock, core, open } = start();
  const window = open(A);
  await clock.pass(6_000);
  core.restart("new");
  await clock.pass(60_000);
  assert.deepEqual(window.said, ["connecting", "connected", "refused"]);
  assert.equal(core.opens.length, 2, "the refused credential was tried again");

  // Another window with the refused one is told, and nothing is asked.
  const same = open(A);
  await settle();
  assert.equal(same.said.at(-1), "refused");
  assert.equal(core.opens.length, 2);

  const next = open(A, "a1", "new");
  await settle();
  assert.equal(core.opens.at(-1)?.credential, "new");
  // The good credential is never said to be refused on account of the old one.
  assert.deepEqual(next.said, ["connecting", "connected"]);
  assert.deepEqual([window, same].map((w) => w.said.slice(-3)), [["refused", "connecting", "connected"], ["refused", "connecting", "connected"]]);
});

test("the windows keep what they show while bunki-core starts again, and until it has read that anew", async () => {
  const { clock, core, open } = start();
  const windows = [open(A, "a1"), open(B, "b1")];
  await clock.pass(6_000);
  const shows = windows.map(held);
  assert.deepEqual(shows, [inOrder([...OF_A, "talk/a1", "steps/a1"]), inOrder([...OF_B, "talk/b1", "steps/b1"])]);
  // niwa takes longer than the wait for what doesn't come.
  core.restart("new", 9_000);
  await clock.pass(3_000);
  assert.deepEqual(windows.map((w) => w.said.at(-1)), ["refused", "refused"]);
  assert.deepEqual(windows.map(held), shows);

  // One of them has the new credential, and says so on a port of its own.
  open(A, "a1", "new");
  const lines = windows.map((w) => w.lines.length);
  for (let i = 0; i < 90; i++) {
    await clock.pass(100);
    windows.forEach((w, n) => w.lines.slice(lines[n]).forEach((l) => assert.deepEqual(l.drop, [], "something went")));
    assert.deepEqual(windows.map(held), shows, `something went after ${(i + 1) / 10} seconds`);
  }
  assert.deepEqual(windows.map((w) => w.lines[lines[windows.indexOf(w)] ?? 0]?.whole), [true, true]);
  assert.deepEqual(windows.map((w, n) => w.store.get(n === 0 ? "talk/a1" : "talk/b1")?.record), ["r1 of new", "r1 of new"]);
  assert.deepEqual(windows.map((w) => w.said), windows.map(() => ["connecting", "connected", "refused", "connecting", "connected"]));

  // What a new bunki-core doesn't bring goes all the same, and what it had of a
  // session that's gone holds nothing up.
  core.commit({}, ["raiser/b1/x", "session/a1", "needs/a1", "raiser/a1/x/y", "talk/a1", "steps/a1"]);
  await settle();
  assert.deepEqual(windows.map((w) => [w.store.get("raiser/b1/x"), w.store.get("session/a1")]), [[undefined, undefined], [undefined, undefined]]);
});

test("what ended while the feed was broken goes from a window within 3 seconds, and with its session at once", async () => {
  const { clock, core, open } = start();
  const window = open(A);
  const other = open(B, "b1");
  await clock.pass(6_000);
  core.behind = true;
  core.commit({}, ["raiser/a1/x/y", "session/b1", "needs/b1", "raiser/b1/x", "talk/b1", "steps/b1"]);
  core.behind = false;
  core.breakFeeds();
  await settle();
  assert.deepEqual(held(other), inOrder(["list", `lineage/${B}`]));
  await clock.pass(3_000);
  assert.deepEqual(held(window), inOrder(OF_A.filter((key) => key !== "raiser/a1/x/y")));
});

// Each window says a new start once its conversation has another record.
for (const interests of ["taken", "failing"]) {
  test(`what other windows say meanwhile, ${interests}, doesn't lengthen the wait for what ended`, async () => {
    const { clock, core, open } = start();
    const window = open(B);
    const other = open(A, "a1");
    await clock.pass(6_000);
    core.behind = true;
    core.commit({}, ["raiser/b1/x"]);
    core.behind = false;
    core.breakFeeds();
    core.interestStatus = interests === "failing" ? 500 : undefined;
    for (let i = 0; i < 4; i++) {
      other.show({ workspace: A, open: "a1", start: i, record: "r1" });
      await clock.pass(700);
    }
    assert.equal(window.store.get("raiser/b1/x"), undefined);
  });
}

test("a page that comes back as that wait ends keeps its rows until its interest is taken", async () => {
  const { clock, core, open } = start();
  open(A);
  const goes = open(B);
  await clock.pass(6_000);
  const shows = held(goes);
  core.behind = true;
  core.commit({}, ["raiser/b1/x"]);
  core.behind = false;
  core.breakFeeds();
  await clock.pass(500);
  goes.leave();
  await clock.pass(700);
  assert.deepEqual(core.asked.at(-1)?.windows.map((w) => w.workspace), [A]);
  core.interestStatus = 500;
  goes.comeBack();
  await clock.pass(3_000);
  assert.deepEqual(held(goes), shows);
  core.interestStatus = undefined;
  await clock.pass(8_000);
  assert.deepEqual(held(goes), inOrder(OF_B.filter((key) => key !== "raiser/b1/x")));
});

test("a page that comes back shortly before that wait ends keeps its conversation until bunki-core has read it again", async () => {
  const { clock, core, open } = start();
  open(A);
  const goes = open(B, "b1");
  await clock.pass(6_000);
  const shows = held(goes);
  core.behind = true;
  core.commit({}, ["raiser/b1/x"]);
  core.behind = false;
  core.breakFeeds();
  await clock.pass(500);
  goes.leave();
  await clock.pass(700);
  assert.deepEqual(core.asked.at(-1)?.windows.map((w) => w.workspace), [A]);
  // Its interest is taken at once, and the conversation is there again only
  // after that wait's end.
  core.rereads = 1_500;
  goes.comeBack();
  await clock.pass(1_400);
  assert.deepEqual(core.asked.at(-1)?.windows.map((w) => w.workspace).sort(), [A, B]);
  assert.deepEqual(held(goes), shows);
  await clock.pass(3_000);
  assert.deepEqual(held(goes), shows.filter((key) => key !== "raiser/b1/x"));
  assert.ok(goes.lines.every((line) => line.drop?.includes("talk/b1") !== true));
});

test("a credential refused with an interest is told too, and one handed over meanwhile is used at once", async () => {
  const { core, open } = start();
  const window = open(A);
  await settle();
  core.credential = "new";
  window.show({ workspace: B });
  await settle();
  assert.deepEqual(window.said, ["connecting", "connected", "refused"]);

  const second = start();
  const old = second.open(A);
  await settle();
  second.core.credential = "new";
  second.open(B, undefined, "new");
  await settle();
  assert.equal(second.core.opens.at(-1)?.credential, "new");
  assert.deepEqual(old.said, ["connecting", "connected"]);
});

test("a line that keeps more of a conversation than is held changes nothing and opens a new feed", async () => {
  const { clock, core, open } = start();
  const window = open(A, "a1");
  await clock.pass(6_000);
  const lines = window.lines.length;
  core.sayAll({
    kind: "commit",
    seq: 9,
    put: { "session/a1": session("a1", A, { mark: "gone" }) },
    talks: { "talk/a1": { head: { status: "ok", record: "r1", start: 0 }, keep: 3, items: [] } },
  });
  await settle();
  assert.equal(core.opens.length, 2);
  assert.equal(core.open, 1);
  assert.deepEqual(window.lines.slice(lines).map((l) => l.whole), [true]);
  assert.equal(window.store.get("session/a1")?.mark, "working");
  assert.equal(window.store.get("talk/a1")?.items.length, 2);
  await clock.pass(20_000);
  assert.deepEqual(window.said, ["connecting", "connected"]);
});

test("after the computer slept the feed is opened again first, and every count starts there", async () => {
  const { clock, core, open } = start();
  const window = open(A, "a1");
  const other = open(B, "b1");
  await clock.pass(6_000);
  clock.sleep(3_600_000);
  await clock.pass(1_000);
  assert.equal(core.opens.length, 2);
  assert.deepEqual(core.opens.at(-1)?.windows.map((w) => w.silent), [undefined, undefined]);
  await clock.pass(20_000);
  assert.deepEqual([window.said, other.said], [["connecting", "connected"], ["connecting", "connected"]]);

  // When bunki-core is gone by then, the windows are told 10 seconds after.
  core.down = true;
  clock.sleep(3_600_000);
  core.breakFeeds();
  const woke = clock.now();
  await clock.pass(20_000);
  const lost = window.states.find((s) => s.state === "lost");
  assert.ok(lost !== undefined && lost.at - woke >= 10_000 && lost.at - woke <= 15_000, `told ${lost && lost.at - woke} ms after`);
});

test("a timer that was only late leaves a feed that has just been heard alone", async () => {
  const { clock, core, open } = start();
  const window = open(A);
  await clock.pass(5_000);
  clock.sleep(6_500);
  await clock.pass(20_000);
  assert.equal(core.opens.length, 1);
  assert.deepEqual(window.said, ["connecting", "connected"]);
});

test("a clock set back is like a sleep", async () => {
  const { clock, core, open } = start();
  const window = open(A);
  await clock.pass(6_000);
  clock.sleep(-3_600_000);
  await clock.pass(30_000);
  assert.equal(core.opens.length, 2);
  assert.deepEqual(window.said, ["connecting", "connected"]);
});

test("a clock set back opens the feed again even when a line comes before the hub's timer", async () => {
  const { clock, core, open } = start();
  open(A);
  await clock.pass(6_000);
  clock.sleep(-3_600_000);
  core.commit({ "session/a2": session("a2", A) });
  await clock.pass(1_000);
  assert.equal(core.opens.length, 2);
});

test("no more windows are named than bunki-core takes, those that answer and the latest first", async () => {
  const { clock, core, hub } = start();
  const all = Array.from({ length: MAX_WINDOWS + 2 }, (_, i) => new TestWindow(hub, clock, { workspace: `/w/${i}` }));
  await settle();
  const named = (): string[] => core.interests.at(-1)?.windows.map((w) => w.workspace) ?? [];
  assert.equal(named().length, MAX_WINDOWS);
  assert.ok(!named().includes("/w/0") && !named().includes("/w/1"));
  for (const window of all.slice(-2)) {
    window.crashed = true;
  }
  await clock.pass(12_000);
  assert.equal(named().length, MAX_WINDOWS);
  assert.ok(named().includes("/w/0") && named().includes("/w/1"));
});

test("windows are told when there's no bunki-core from the start", async () => {
  const { clock, core, open } = start();
  core.down = true;
  const window = open(A);
  await clock.pass(12_000);
  assert.deepEqual(window.said, ["connecting", "lost"]);
  core.down = false;
  await clock.pass(5_000);
  assert.deepEqual(held(window), inOrder(OF_A));
  assert.equal(window.said.at(-1), "connected");
});
