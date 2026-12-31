// The page's store: how it takes in the feed's lines, whom it tells, what
// stays the same object, and the two hooks, drawn into the fake DOM (dom.ts).
import { strict as assert } from "node:assert";
import { readFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { test, type TestContext } from "node:test";
import { fileURLToPath } from "node:url";
import { act, Component, memo, type ReactNode } from "react";
import ts from "typescript";
import { share, Store, StoreContext, useDerived, useEntry, type Derived, type Get, type Key, type Line, type Needs, type Session, type Tail, type Talk, type TalkItem } from "../src/store";
import { installDom, type FakeElement } from "./dom";

Reflect.set(globalThis, "IS_REACT_ACT_ENVIRONMENT", true);
const dom = installDom();
const { createRoot } = await import("react-dom/client");

function session(id: string, name = id): Session {
  return { id, name, created: null, agent: "claude", workspace_root: "/w", mark: "working", can_message: true };
}

function item(id: string, text = id): TalkItem {
  return { id, kind: "message", text, at: 1 };
}

function tail(keep: number, items: TalkItem[], head: Partial<Talk> = {}): Tail {
  return { head: { status: "ok", record: "r", start: 0, ...head }, keep, items };
}

// commit is a line as it arrives: parsed anew, so no object in it is one the
// store has.
function commit(line: Omit<Line, "kind">): Line {
  return JSON.parse(JSON.stringify({ kind: "commit", ...line })) as Line;
}

function sessions(...all: Session[]): Record<string, Session> {
  return Object.fromEntries(all.map((s) => [`session/${s.id}`, s]));
}

// filled is a store with the sessions a, b and c, and a's conversation.
function filled(): Store {
  const store = new Store();
  const line = commit({ whole: true, put: sessions(session("a"), session("b"), session("c")), talks: { "talk/a": tail(0, [item("1"), item("2"), item("3")]) } });
  assert.equal(store.apply(line), true);
  return store;
}

const name = (get: Get, id: string) => get(`session/${id}`)?.name;

function draw(t: TestContext, store: Store, part: ReactNode): { root: FakeElement; redraw: (part: ReactNode) => void } {
  const root = dom.document.createElement("div");
  const drawn = createRoot(root as unknown as HTMLElement);
  const redraw = (p: ReactNode) => act(() => drawn.render(<StoreContext value={store}>{p}</StoreContext>));
  redraw(part);
  t.after(() => act(() => drawn.unmount()));
  return { root, redraw };
}

// --- the names ---

const ui = join(dirname(fileURLToPath(import.meta.url)), "..");
const goSource = (path: string) => readFileSync(join(ui, "..", "core", "internal", path), "utf8");

// goStructs reads each struct's JSON names from Go source; a name ends in "?"
// when the field is left out while empty. A struct embedded in another gives
// it its fields.
function goStructs(source: string): Map<string, string[]> {
  const structs = new Map<string, string[]>();
  for (const [, type = "", body = ""] of source.matchAll(/^type (\w+) struct \{\n([\s\S]*?)^\}/gm)) {
    const names: string[] = [];
    for (const line of body.split("\n")) {
      const tag = /`json:"([^",]+)(,omitempty)?"`/.exec(line);
      const embedded = /^\t(?:pagedata\.)?([A-Z]\w*)$/.exec(line);
      if (tag !== null && tag[1] !== "-") {
        names.push(`${tag[1]}${tag[2] === undefined ? "" : "?"}`);
      } else if (embedded !== null) {
        names.push(`...${embedded[1]}`);
      }
    }
    structs.set(type, names);
  }
  return structs;
}

// pageTypes reads the interfaces a page file declares, in the same form.
function pageTypes(file: string): Map<string, string[]> {
  const parsed = ts.createSourceFile(file, readFileSync(join(ui, "src", file), "utf8"), ts.ScriptTarget.Latest, true);
  const types = new Map<string, string[]>();
  for (const s of parsed.statements) {
    if (ts.isInterfaceDeclaration(s) && s.modifiers?.some((m) => m.kind === ts.SyntaxKind.ExportKeyword) === true) {
      types.set(
        s.name.text,
        s.members.filter(ts.isPropertySignature).map((m) => `${m.name.getText(parsed)}${m.questionToken === undefined ? "" : "?"}`),
      );
    }
  }
  return types;
}

test("the feed's lines and entries have the names bunki-core gives them", () => {
  const pagedata = goStructs(goSource("pagedata/pagedata.go"));
  const store = new Map([...goStructs(goSource("store/reader.go")), ...goStructs(goSource("store/values.go"))]);
  const mine = pageTypes("store.ts");
  // Go's own: what a window asks for, and the reader itself.
  for (const inside of ["Window", "Reader", "coverage"]) {
    assert.ok(store.delete(inside), inside);
  }
  // The one status of the needs that the page's own document doesn't have.
  const reading: Needs["status"] = "reading";
  assert.ok(goSource("store/values.go").includes(`const NeedsReading = "${reading}"`));
  // The item's place is beside the fields of the page's Item.
  assert.deepEqual(store.get("TalkItem"), ["...Item", "at?"]);
  store.set("TalkItem", ["at?"]);
  const page = pageTypes("types.ts");
  for (const type of ["CallFact", "Card", "ContentOption", "Held", "Item", "ModeDoc", "NeedContent", "Problem", "Question", "QuestionOption", "QuestionPart", "ShownText", "StepEntry", "StepRun", "Wait", "WaitDoc"]) {
    assert.deepEqual(page.get(type)?.sort(), pagedata.get(type)?.sort(), type);
  }
  // A Talk's items come in its tail, and the store always has the list.
  store.set("Talk", (store.get("Talk") ?? []).map((n) => (n === "items?" ? "items" : n)));

  assert.ok(store.size > 15, `${store.size} types were read`);
  for (const [type, names] of store) {
    assert.notDeepEqual(names, [], type);
    assert.deepEqual(mine.get(type)?.sort(), names.sort(), type);
  }
});

// --- the lines ---

test("a whole line replaces every entry", () => {
  const store = filled();
  assert.equal(store.apply(commit({ whole: true, put: sessions(session("b", "new")) })), true);
  assert.equal(store.get("session/a"), undefined);
  assert.equal(store.get("talk/a"), undefined);
  assert.equal(store.get("session/b")?.name, "new");
});

test("a dropped key goes, and the others stay", () => {
  const store = filled();
  store.apply(commit({ drop: ["session/a", "talk/a", "session/never"] }));
  assert.equal(store.get("session/a"), undefined);
  assert.equal(store.get("talk/a"), undefined);
  assert.equal(store.get("session/b")?.name, "b");
});

test("a conversation keeps the first items the line names and takes the rest from it", () => {
  const cases: [string, Tail, string][] = [
    ["one more", tail(3, [item("4")]), "1 2 3 4"],
    ["one changed", tail(1, [item("2", "two"), item("3")]), "1 two 3"],
    ["the last gone", tail(2, []), "1 2"],
    ["none kept", tail(0, [item("9")]), "9"],
    ["the head alone", tail(3, [], { earlier: true }), "1 2 3"],
  ];
  for (const [what, sent, want] of cases) {
    const store = filled();
    assert.equal(store.apply(commit({ talks: { "talk/a": sent } })), true, what);
    const { items, ...head } = store.get("talk/a") as Talk;
    assert.equal(items.map((i) => i.text).join(" "), want, what);
    assert.deepEqual(head, sent.head, what);
  }
});

test("a line that keeps more items than there are changes nothing and is refused", () => {
  const more = { put: sessions(session("a", "new")), drop: ["session/b" as const] };
  const lines: [string, Line][] = [
    ["one too many", commit({ ...more, talks: { "talk/a": tail(4, []) } })],
    ["no such conversation", commit({ ...more, talks: { "talk/b": tail(1, []) } })],
    // A whole line starts over, so there's nothing it could keep.
    ["a whole line", commit({ ...more, whole: true, talks: { "talk/a": tail(1, []) } })],
  ];
  for (const [what, line] of lines) {
    const store = filled();
    const keys = ["session/a", "session/b", "session/c", "talk/a"] as const;
    const before = keys.map((k) => store.get(k));
    let told = 0;
    store.subscribe(keys, () => told++);
    assert.equal(store.apply(line), false, what);
    keys.forEach((k, i) => assert.equal(store.get(k), before[i], `${what}: ${k}`));
    assert.equal(told, 0, what);
  }
});

test("a hello and a beat change nothing", () => {
  const store = filled();
  const before = store.get("session/a");
  assert.equal(store.apply({ kind: "hello", feed: "f" }), true);
  assert.equal(store.apply({ kind: "beat" }), true);
  assert.equal(store.get("session/a"), before);
});

// --- what stays the same object ---

test("the parts of an entry that didn't change are the same objects", () => {
  const store = filled();
  const asked = { id: "q", raised_at: "t", questions: [{ header: "", text: "?", multiple: false, options: [] }] };
  store.apply(commit({ put: { "session/a": { ...session("a"), dialog_needs: ["n"], question: asked } } }));
  const before = store.get("session/a");
  store.apply(commit({ put: { "session/a": { ...session("a"), dialog_needs: ["n"], question: { ...asked, raised_at: "u" } } } }));
  const after = store.get("session/a");
  assert.notEqual(after, before);
  assert.equal(after?.dialog_needs, before?.dialog_needs);
  assert.equal(after?.question?.raised_at, "u");
  assert.equal(before?.question?.raised_at, "t", "what was given out isn't changed");
  assert.equal(after?.question?.questions, before?.question?.questions);
});

test("an item stays the same object wherever it moves to", () => {
  const store = filled();
  const [one, two, three] = store.get("talk/a")?.items ?? [];
  // One is put before them, one between them, and one of them changes.
  store.apply(commit({ whole: true, talks: { "talk/a": tail(0, [item("0"), item("1"), item("x"), item("2", "two"), item("3")]) } }));
  const items = store.get("talk/a")?.items ?? [];
  assert.deepEqual(items.map((i) => i.text), ["0", "1", "x", "two", "3"]);
  assert.equal(items[1], one);
  assert.notEqual(items[3], two);
  assert.equal(items[4], three);
});

test("an entry equal to the last one is the same object and tells nobody", () => {
  const store = filled();
  const keys = ["session/a", "session/b", "session/c", "talk/a"] as const;
  const before = keys.map((k) => store.get(k));
  let told = 0;
  store.subscribe(keys, () => told++);
  const again = [
    commit({ put: sessions(session("a")), talks: { "talk/a": tail(3, []) } }),
    commit({ talks: { "talk/a": tail(1, [item("2"), item("3")]) } }),
    // The whole of it, as after a reconnect.
    commit({ whole: true, put: sessions(session("a"), session("b"), session("c")), talks: { "talk/a": tail(0, [item("1"), item("2"), item("3")]) } }),
  ];
  for (const line of again) {
    assert.equal(store.apply(line), true);
    keys.forEach((k, i) => assert.equal(store.get(k), before[i], k));
  }
  assert.equal(told, 0);
});

test("share tells a member that's gone, new or of another kind from an equal one", () => {
  const different: [unknown, unknown][] = [
    [{ a: 1 }, {}],
    [{}, { a: 1 }],
    [{ a: undefined }, { b: undefined }],
    [{ a: null }, { a: {} }],
    [{ a: [] }, { a: {} }],
    [[1, 2], [1]],
    [[1], [1, 2]],
    [[1, 2], [2, 1]],
    [[{ id: "1" }, { id: "2" }], [{ id: "2" }, { id: "1" }]],
    [["1"], [1]],
  ];
  for (const [held, next] of different) {
    const shared = share(held, next);
    assert.notEqual(shared, held, JSON.stringify([held, next]));
    assert.deepEqual(shared, next);
  }
  // Two of one name are each compared with the one at their place.
  const twice = [{ id: "1", text: "a" }, { id: "1", text: "b" }];
  assert.equal(share(twice, structuredClone(twice)), twice);
});

// --- who is told ---

test("a commit tells who subscribed to its keys, once, and nobody else", () => {
  const store = filled();
  const told: string[] = [];
  store.subscribe(["session/a"], () => told.push("a"));
  store.subscribe(["session/b"], () => told.push("b"));
  store.subscribe(["session/a", "session/b", "session/c"], () => told.push("all"));
  store.apply(commit({ put: sessions(session("a", "new")) }));
  assert.deepEqual(told.splice(0), ["a", "all"]);
  store.apply(commit({ put: sessions(session("a", "1"), session("b", "2"), session("c", "3")) }));
  assert.deepEqual(told.splice(0).sort(), ["a", "all", "b"]);
  store.apply(commit({ drop: ["session/b"] }));
  assert.deepEqual(told.splice(0).sort(), ["all", "b"]);
  store.apply(commit({ put: sessions(session("d")) }));
  assert.deepEqual(told, []);
});

test("one that unsubscribes while a commit is told isn't told, and the rest are", () => {
  const store = filled();
  const told: string[] = [];
  const offs: (() => void)[] = [];
  const add = (who: string, then?: () => void) =>
    offs.push(
      store.subscribe(["session/a"], () => {
        told.push(who);
        then?.();
      }),
    );
  // The first takes itself out and the one after it.
  add("first", () => {
    offs[0]?.();
    offs[1]?.();
  });
  add("second");
  add("third");
  store.apply(commit({ put: sessions(session("a", "1")) }));
  assert.deepEqual(told.splice(0), ["first", "third"]);
  store.apply(commit({ put: sessions(session("a", "2")) }));
  assert.deepEqual(told, ["third"]);
});

test("one that subscribes while a commit is told hears of the next one, and not of this one", () => {
  const store = filled();
  const told: string[] = [];
  let off: (() => void) | undefined;
  store.subscribe(["session/a"], () => {
    off ??= store.subscribe(["session/a"], () => told.push(`late: ${name(store.get, "a")}`));
    told.push(`first: ${name(store.get, "a")}`);
  });
  store.apply(commit({ put: sessions(session("a", "1")) }));
  assert.deepEqual(told.splice(0), ["first: 1"]);
  store.apply(commit({ put: sessions(session("a", "2")) }));
  assert.deepEqual(told, ["first: 2", "late: 2"]);
});

test("a commit applied while another is told reaches everyone, and nobody twice for one state", () => {
  const store = filled();
  const told: string[] = [];
  store.subscribe(["session/a"], () => {
    told.push(`first: ${name(store.get, "a")} ${name(store.get, "b")}`);
    if (name(store.get, "a") === "1") {
      store.apply(commit({ put: sessions(session("a", "2"), session("b", "2")) }));
    }
  });
  store.subscribe(["session/a", "session/b"], () => told.push(`second: ${name(store.get, "a")} ${name(store.get, "b")}`));
  store.apply(commit({ put: sessions(session("a", "1")) }));
  assert.deepEqual(told, ["first: 1 b", "second: 2 2", "first: 2 2"]);
});

test("a subscriber that throws keeps nobody from being told, and its error is reported", async (t) => {
  const reported: (() => void)[] = [];
  t.mock.method(globalThis, "queueMicrotask", (fn: () => void) => reported.push(fn));
  const store = filled();
  let told = 0;
  store.subscribe(["session/a"], () => {
    throw new Error("planted");
  });
  store.subscribe(["session/a"], () => told++);
  assert.equal(store.apply(commit({ put: sessions(session("a", "1")) })), true);
  store.apply(commit({ put: sessions(session("a", "2")) }));
  assert.equal(told, 2);
  assert.equal(reported.length, 2);
  assert.throws(() => reported[0]?.(), /planted/);
});

// --- derived values ---

test("a derived value equal to the last one is the same object and tells nobody", () => {
  const store = filled();
  const marks: Derived<{ working: string[] }> = (get) => ({ working: ["a", "b"].filter((id) => get(`session/${id}`)?.mark === "working") });
  const before = store.get(marks);
  let told = 0;
  store.subscribe([marks], () => told++);
  store.apply(commit({ put: sessions(session("a", "new")) }));
  assert.equal(store.get(marks), before);
  assert.equal(told, 0);
  store.apply(commit({ put: sessions({ ...session("a"), mark: "waiting" }) }));
  assert.deepEqual(store.get(marks), { working: ["b"] });
  assert.equal(told, 1);
});

test("a derived value is worked out once for a commit that touched what it read, and never for another", () => {
  const store = filled();
  let runs = 0;
  const names: Derived<string> = (get) => {
    runs++;
    return `${name(get, "a")} ${name(get, "b")}`;
  };
  assert.equal(store.get(names), "a b");
  store.subscribe([names], () => store.get(names));
  store.subscribe([names, "session/a"], () => store.get(names));
  assert.equal(runs, 1);
  store.apply(commit({ put: sessions(session("a", "1"), session("b", "2")) }));
  assert.equal(store.get(names), "1 2");
  assert.equal(runs, 2);
  store.apply(commit({ put: sessions(session("c", "3")) }));
  assert.equal(store.get(names), "1 2");
  assert.equal(runs, 2);
});

test("a derived value nobody subscribed to is right whenever it's read", () => {
  const store = filled();
  const first: Derived<string | undefined> = (get) => name(get, "a");
  assert.equal(store.get(first), "a");
  store.apply(commit({ put: sessions(session("a", "1")) }));
  store.apply(commit({ put: sessions(session("b", "1")) }));
  assert.equal(store.get(first), "1");
});

test("derived values that read one another are told of together, in either order of subscribing", () => {
  const inner: Derived<{ name: string | undefined }> = (get) => ({ name: name(get, "a") });
  let runs = 0;
  const outer: Derived<string> = (get) => {
    runs++;
    return `${get(inner).name}!`;
  };
  for (const order of [
    [inner, outer],
    [outer, inner],
  ]) {
    const store = filled();
    const told: string[] = [];
    for (const d of order) {
      store.subscribe([d], () => told.push(d === inner ? "inner" : "outer"));
    }
    runs = 0;
    store.apply(commit({ put: sessions({ ...session("a"), agent: "other" }) }));
    assert.deepEqual(told, []);
    assert.equal(runs, 0, "what it read is equal");
    store.apply(commit({ put: sessions(session("a", "1")) }));
    assert.deepEqual(told.sort(), ["inner", "outer"]);
    assert.equal(store.get(outer), "1!");
    assert.equal(runs, 1);
  }
});

test("a derived value that throws keeps nobody from being told, and comes back when it can", () => {
  const store = filled();
  const picky: Derived<string> = (get) => {
    if (name(get, "a") === "bad") {
      throw new Error("planted");
    }
    return "fine";
  };
  const told: string[] = [];
  store.subscribe([picky], () => told.push("picky"));
  store.subscribe([(get) => name(get, "a")], () => told.push("name"));
  store.subscribe(["session/a"], () => told.push("entry"));
  assert.equal(store.apply(commit({ put: sessions(session("a", "bad")) })), true);
  assert.deepEqual(told.splice(0).sort(), ["entry", "name", "picky"]);
  assert.throws(() => store.get(picky), /planted/);
  store.apply(commit({ put: sessions(session("a", "good")) }));
  assert.deepEqual(told.sort(), ["entry", "name", "picky"]);
  assert.equal(store.get(picky), "fine");
});

// --- the hooks ---

test("a part redraws for its own key only, and once for a commit of three it reads", (t) => {
  const store = filled();
  const drawn: string[] = [];
  const Row = memo(({ id }: { id: string }) => {
    drawn.push(id);
    return <p>{useEntry(`session/${id}`)?.name}</p>;
  });
  const All = memo(() => {
    drawn.push("all");
    return <p>{[useEntry("session/a")?.name, useEntry("session/b")?.name, useEntry("session/c")?.name].join(" ")}</p>;
  });
  const { root } = draw(
    t,
    store,
    <>
      <Row id="a" />
      <Row id="b" />
      <All />
    </>,
  );
  drawn.length = 0;
  act(() => void store.apply(commit({ put: sessions(session("a", "1")) })));
  assert.deepEqual(drawn.splice(0), ["a", "all"]);
  act(() => void store.apply(commit({ put: sessions(session("a", "x"), session("b", "y"), session("c", "z")) })));
  assert.deepEqual(drawn.splice(0).sort(), ["a", "all", "b"]);
  assert.equal(root.textContent, "xyx y z");
  act(() => void store.apply(commit({ put: sessions(session("a", "x")) })));
  assert.deepEqual(drawn, []);
});

test("a part given another key reads that one at once, and is told of it and not of the old one", (t) => {
  const store = filled();
  const drawn: string[] = [];
  const Row = memo(({ id }: { id: string }) => {
    const got = useEntry(`session/${id}`)?.name ?? "none";
    drawn.push(got);
    return <p>{got}</p>;
  });
  const { root, redraw } = draw(t, store, <Row id="a" />);
  redraw(<Row id="b" />);
  assert.deepEqual(drawn.splice(0), ["a", "b"]);
  act(() => void store.apply(commit({ put: sessions(session("a", "1")) })));
  assert.deepEqual(drawn, []);
  act(() => void store.apply(commit({ put: sessions(session("b", "2")) })));
  assert.equal(root.textContent, "2");
  redraw(<Row id="gone" />);
  assert.equal(root.textContent, "none");
});

test("a part that reads a derived value redraws only when its content changes", (t) => {
  const store = filled();
  const count: Derived<{ working: number }> = (get) => ({ working: ["a", "b"].filter((id) => get(`session/${id}`)?.mark === "working").length });
  let drawn = 0;
  const Count = memo(() => {
    drawn++;
    return <p>{useDerived(count).working}</p>;
  });
  const { root } = draw(t, store, <Count />);
  act(() => void store.apply(commit({ put: sessions(session("a", "1"), session("b", "2")) })));
  assert.equal(drawn, 1);
  act(() => void store.apply(commit({ put: sessions({ ...session("a"), mark: "waiting" }) })));
  assert.equal(drawn, 2);
  assert.equal(root.textContent, "1");
});

test("no draw sees part of a commit", (t) => {
  const store = filled();
  const both: Derived<string> = (get) => `${name(get, "a")} ${name(get, "b")}`;
  const seen = new Set<string>();
  const Part = ({ of }: { of: "a" | "b" }) => {
    const own = useEntry(`session/${of}`)?.name;
    const other = useEntry(of === "a" ? "session/b" : "session/a")?.name;
    seen.add([own, other, useDerived(both)].join(" "));
    return <p>{own}</p>;
  };
  draw(
    t,
    store,
    <>
      <Part of="a" />
      <Part of="b" />
    </>,
  );
  seen.clear();
  for (const n of ["1", "2", "3"]) {
    act(() => void store.apply(commit({ put: sessions(session("a", n), session("b", n)) })));
  }
  assert.deepEqual([...seen], ["1 1 1 1", "2 2 2 2", "3 3 3 3"]);
});

test("a commit between a part's draw and its subscribing isn't missed", (t) => {
  const store = filled();
  // The parent's ref is set after the child was drawn and before it subscribes.
  const Child = () => <p>{useEntry("session/a")?.name}</p>;
  let once = true;
  const { root } = draw(
    t,
    store,
    <div
      ref={() => {
        if (once) {
          once = false;
          store.apply(commit({ put: sessions(session("a", "late")) }));
        }
      }}
    >
      <Child />
    </div>,
  );
  assert.equal(root.textContent, "late");
});

test("a derived value that throws fails the part that reads it and no other", (t) => {
  t.mock.method(console, "error", () => {});
  const store = filled();
  const picky: Derived<string> = (get) => {
    if (name(get, "a") === "bad") {
      throw new Error("planted");
    }
    return "fine";
  };
  class Around extends Component<{ children: ReactNode }, { failed: boolean }> {
    override state = { failed: false };
    static getDerivedStateFromError() {
      return { failed: true };
    }
    override render() {
      return this.state.failed ? "failed" : this.props.children;
    }
  }
  const Picky = () => useDerived(picky);
  const Name = () => useEntry("session/a")?.name;
  const { root } = draw(
    t,
    store,
    <>
      <Around>
        <Picky />
      </Around>
      {" "}
      <Name />
    </>,
  );
  assert.equal(root.textContent, "fine a");
  act(() => void store.apply(commit({ put: sessions(session("a", "bad")) })));
  assert.equal(root.textContent, "failed bad");
});

test("a part unmounted is told nothing more, and one drawn outside the store says so", (t) => {
  const store = filled();
  const subscribe = t.mock.method(store, "subscribe");
  const Name = () => useEntry("session/a")?.name;
  const { redraw } = draw(t, store, <Name />);
  const off = subscribe.mock.calls[0]?.result;
  assert.equal(typeof off, "function");
  redraw(null);
  const subscribed = Reflect.get(store, "subscriptions") as Map<Key, unknown>;
  assert.equal(subscribed.size, 0);

  t.mock.method(console, "error", () => {});
  const root = createRoot(dom.document.createElement("div") as unknown as HTMLElement);
  assert.throws(() => act(() => root.render(<Name />)), /outside StoreContext/);
});
