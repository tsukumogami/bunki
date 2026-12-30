// The page's start: taking the code from the address, exchanging it for the
// credential, keeping the credential, and sending a message with it.
import { strict as assert } from "node:assert";
import { test, type TestContext } from "node:test";
import { act } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import {
  CREDENTIAL_HEADER,
  CREDENTIAL_KEY,
  getTasks,
  sendMessage,
  startSession,
  storedCredentials,
  takeCode,
  UNREADABLE,
  withCredential,
  type CredentialStore,
  type Fetch,
} from "../src/api";
import { afterSend, canSend, NoticeView } from "../src/MessageBox";
import { CREDENTIAL_WAIT_MS, LINK_USED, NOT_RESPONDING, OPEN_THE_LINK, Start } from "../src/Start";
import type { LaterCodes } from "../src/startLink";
import type { TaskList as TaskListDoc } from "../src/types";
import { installDom } from "./dom";

Reflect.set(globalThis, "IS_REACT_ACT_ENVIRONMENT", true);
const dom = installDom();
const { createRoot } = await import("react-dom/client");

// FakeCore is the core's start-code exchange and task list. It takes one
// credential, issued for one code that can be spent once.
class FakeCore {
  spent = false;
  calls: { method: string; path: string; credential: string | null; body: string }[] = [];

  constructor(
    readonly code: string,
    readonly credential: string,
  ) {}

  readonly fetch: Fetch = async (input, init) => {
    const headers = new Headers(init?.headers);
    const credential = headers.get(CREDENTIAL_HEADER);
    const body = typeof init?.body === "string" ? init.body : "";
    this.calls.push({ method: init?.method ?? "GET", path: input, credential, body });
    if (this.calls.length > 200) {
      // A page that asks again and again: its test fails instead of never ending.
      return new Promise<Response>(() => {});
    }
    if (input === "/api/session") {
      const { code } = JSON.parse(body) as { code: string };
      if (this.spent || code !== this.code) {
        return reply(403, { reason: "link-used" });
      }
      this.spent = true;
      return reply(200, { credential: this.credential });
    }
    if (credential !== this.credential) {
      return reply(403, { reason: "credential-refused" });
    }
    if (input === "/api/tasks") {
      const doc: TaskListDoc = {
        schema: "bunki.task-list/v1",
        mode: "listing",
        problems: [],
        tasks: [{ id: "t1", name: "fix-report-export", created: null, agent: "claude", workspace_root: "/ws", mark: "working" }],
      };
      return reply(200, doc);
    }
    return reply(404, "not found");
  };
}

function reply(status: number, body: unknown): Response {
  return new Response(JSON.stringify(body), { status, headers: { "Content-Type": "application/json" } });
}

function memoryStore(initial: string | null = null): CredentialStore & { value: string | null } {
  return {
    value: initial,
    get() {
      return this.value;
    },
    set(v) {
      this.value = v;
    },
  };
}

test("takeCode reads the fragment's code and nothing else", () => {
  assert.equal(takeCode("#abc_DEF-123"), "abc_DEF-123");
  assert.equal(takeCode(""), null);
  assert.equal(takeCode("#"), null);
  assert.equal(takeCode("#a b"), null);
  assert.equal(takeCode("#a/b"), null);
});

test("withCredential sends the header on every request and keeps the others", async () => {
  let seen: Headers | null = null;
  const fetchFn: Fetch = async (_input, init) => {
    seen = new Headers(init?.headers);
    return reply(200, {});
  };
  await withCredential(fetchFn, "cred-1")("/api/tasks", { headers: { Accept: "application/json" } });
  const headers = seen as Headers | null;
  assert.equal(headers?.get(CREDENTIAL_HEADER), "cred-1");
  assert.equal(headers?.get("Accept"), "application/json");
});

test("a fresh code is exchanged and its credential kept", async () => {
  const core = new FakeCore("code-1", "cred-1");
  const store = memoryStore();
  assert.deepEqual(await startSession(core.fetch, store, "code-1"), { ok: true, credential: "cred-1" });
  assert.equal(store.value, "cred-1");
  assert.deepEqual(core.calls[0], { method: "POST", path: "/api/session", credential: null, body: '{"code":"code-1"}' });
});

test("a fresh code replaces a stale stored credential, which is never tried", async () => {
  const core = new FakeCore("code-2", "cred-2");
  const store = memoryStore("cred-from-an-earlier-start");
  assert.deepEqual(await startSession(core.fetch, store, "code-2"), { ok: true, credential: "cred-2" });
  assert.equal(store.value, "cred-2");
  assert.deepEqual(
    core.calls.map((c) => c.path),
    ["/api/session"],
    "only the exchange was made",
  );
});

test("a spent code falls back to a stored credential the core takes", async () => {
  const core = new FakeCore("code-1", "cred-1");
  core.spent = true;
  const store = memoryStore("cred-1");
  assert.deepEqual(await startSession(core.fetch, store, "code-1"), { ok: true, credential: "cred-1" });
  assert.equal(store.value, "cred-1");
});

test("a spent code with no working credential is link-used, and a refused credential stays stored", async () => {
  const core = new FakeCore("code-1", "cred-1");
  core.spent = true;
  const stale = memoryStore("stale");
  assert.deepEqual(await startSession(core.fetch, stale, "code-1"), { ok: false, reason: "link-used", turnedDown: "stale" });
  assert.equal(stale.value, "stale", "removing it could take a newer one along");
  assert.deepEqual(await startSession(core.fetch, memoryStore(), "code-1"), { ok: false, reason: "link-used" });
});

test("a spent code takes a credential another window stored while the exchange ran", async () => {
  const core = new FakeCore("code-1", "cred-1");
  core.spent = true;
  const store = memoryStore("stale");
  const fetchFn: Fetch = async (input, init) => {
    const answer = await core.fetch(input, init);
    if (input === "/api/session") {
      store.set("cred-1");
    }
    return answer;
  };
  assert.deepEqual(await startSession(fetchFn, store, "code-1"), { ok: true, credential: "cred-1" });
});

test("a stored credential the core couldn't be asked about isn't turned down", async () => {
  const core = new FakeCore("code-1", "cred-1");
  core.spent = true;
  const noTasks: Fetch = async (input, init) => {
    if (input === "/api/tasks") {
      throw new TypeError("fetch failed");
    }
    return core.fetch(input, init);
  };
  assert.deepEqual(await startSession(noTasks, memoryStore("cred-1"), "code-1"), { ok: false, reason: "link-used" });
});

test("without a code the stored credential is used as it is, and none means no link", async () => {
  const core = new FakeCore("code-1", "cred-1");
  assert.deepEqual(await startSession(core.fetch, memoryStore("cred-1"), null), { ok: true, credential: "cred-1" });
  assert.deepEqual(await startSession(core.fetch, memoryStore(), null), { ok: false, reason: "no-link" });
  assert.equal(core.calls.length, 0);
});

test("a core that doesn't answer the exchange is a failed start", async () => {
  const broken: Fetch = async () => {
    throw new TypeError("fetch failed");
  };
  assert.deepEqual(await startSession(broken, memoryStore(), "code-1"), { ok: false, reason: "failed" });
});

test("storedCredentials keeps the credential under one key and survives a throwing storage", () => {
  const data = new Map<string, string>();
  const store = storedCredentials({
    getItem: (k) => data.get(k) ?? null,
    setItem: (k, v) => void data.set(k, v),
  });
  store.set("cred-1");
  assert.equal(data.get(CREDENTIAL_KEY), "cred-1");
  assert.equal(store.get(), "cred-1");
  const blocked = storedCredentials({
    getItem: () => {
      throw new Error("blocked");
    },
    setItem: () => {
      throw new Error("blocked");
    },
  });
  blocked.set("x");
  assert.equal(blocked.get(), null);
});

test("a read the core refuses for its credential is a refused read", async () => {
  assert.deepEqual(await getTasks(async () => reply(403, { reason: "credential-refused" })), {
    ok: false,
    reason: "refused",
  });
  assert.deepEqual(await getTasks(async () => reply(403, { reason: "origin-refused" })), {
    ok: false,
    reason: "failed",
  });
});

test("sendMessage posts the text now to the task's own path", async () => {
  let asked: { path: string; method: string; body: string } | null = null;
  const fetchFn: Fetch = async (input, init) => {
    asked = { path: input, method: init?.method ?? "", body: String(init?.body) };
    return reply(200, { result: "delivered", declined: [{ tool: "Bash", label: "run tests" }] });
  };
  const r = await sendMessage(fetchFn, "a/b", "heron");
  assert.deepEqual(asked, { path: "/api/tasks/a%2Fb/messages", method: "POST", body: '{"text":"heron","mode":"now"}' });
  assert.deepEqual(r, { result: "delivered", declined: [{ tool: "Bash", label: "run tests" }] });
});

test("sendMessage reads refusals, unreadable answers and a refused credential", async () => {
  const refused = await sendMessage(
    async () =>
      reply(200, { result: "refused", reason: "unknown-target", sentence: "niwa no longer knows this session.", detail: "<b>x</b>" }),
    "t1",
    "heron",
  );
  assert.deepEqual(refused, {
    result: "refused",
    reason: "unknown-target",
    sentence: "niwa no longer knows this session.",
    detail: "<b>x</b>",
  });
  assert.deepEqual(await sendMessage(async () => reply(200, { result: "unreadable" }), "t1", "x"), {
    result: "unreadable",
    sentence: UNREADABLE,
  });
  assert.equal(UNREADABLE, "bunki couldn't read niwa's answer. Check the session list before trying again.");
  const network: Fetch = async () => {
    throw new TypeError("fetch failed");
  };
  assert.deepEqual(await sendMessage(network, "t1", "x"), { result: "unreadable", sentence: UNREADABLE });
  assert.deepEqual(await sendMessage(async () => reply(403, { reason: "credential-refused" }), "t1", "x"), {
    result: "credential",
  });
  assert.deepEqual(await sendMessage(async () => reply(403, { reason: "origin-refused" }), "t1", "x"), {
    result: "not-sent",
  });
});

test("sendMessage takes a 503 for not sent only when the core says it couldn't read the session list", async () => {
  assert.deepEqual(await sendMessage(async () => reply(503, { reason: "sessions-unreadable" }), "t1", "x"), {
    result: "not-sent",
  });
  const unsure = { result: "unreadable", sentence: UNREADABLE };
  assert.deepEqual(await sendMessage(async () => reply(503, { reason: "something-else" }), "t1", "x"), unsure);
  assert.deepEqual(await sendMessage(async () => reply(503, {}), "t1", "x"), unsure);
  assert.deepEqual(await sendMessage(async () => new Response("busy, try again", { status: 503 }), "t1", "x"), unsure);
  assert.deepEqual(await sendMessage(async () => reply(500, { reason: "sessions-unreadable" }), "t1", "x"), unsure);
});

test("Send is off for an empty or whitespace box and while sending", () => {
  assert.equal(canSend("", false), false);
  assert.equal(canSend("  \n\t", false), false);
  assert.equal(canSend("heron", true), false);
  assert.equal(canSend("heron", false), true);
});

test("a delivery clears the box and shows the text as sent; other answers keep it", () => {
  assert.deepEqual(afterSend("heron", { result: "delivered", declined: [] }), {
    text: "",
    notice: { kind: "sent", text: "heron", declined: [] },
  });
  assert.deepEqual(afterSend("heron", { result: "refused", reason: "busy", sentence: "S", detail: "D" }), {
    text: "heron",
    notice: { kind: "refused", sentence: "S", detail: "D" },
  });
  assert.deepEqual(afterSend("heron", { result: "unreadable", sentence: UNREADABLE }), {
    text: "heron",
    notice: { kind: "unreadable", sentence: UNREADABLE },
  });
  assert.equal(afterSend("heron", { result: "credential" }), null);
});

test("notices show the sentence and niwa's detail as text", () => {
  const sent = renderToStaticMarkup(<NoticeView notice={{ kind: "sent", text: "heron", declined: [{ tool: "Bash", label: "run" }] }} />);
  assert.ok(sent.includes("Sent: heron"), sent);
  assert.ok(sent.includes("niwa declined a call to Bash (run)"), sent);
  const refused = renderToStaticMarkup(
    <NoticeView notice={{ kind: "refused", sentence: "niwa no longer knows this session.", detail: "<img src=x>" }} />,
  );
  assert.ok(refused.includes("niwa no longer knows this session."), refused);
  assert.ok(refused.includes("&lt;img src=x&gt;") && !refused.includes("<img"), refused);
});

// settle lets pending fetches answer and React commit.
async function settle(): Promise<void> {
  await act(async () => {
    for (let i = 0; i < 20; i++) {
      await new Promise<void>((resolve) => setImmediate(resolve));
    }
  });
}

// renderStart shows the page until the test ends, passed or failed. A page that
// waits for a credential keeps a timer, and one left mounted by a failed test
// would keep the run from ending.
async function renderStart(
  t: TestContext,
  core: { readonly fetch: Fetch },
  store: CredentialStore,
  code: string | null,
  laterCodes?: LaterCodes,
) {
  const container = dom.document.createElement("div");
  dom.document.body.appendChild(container);
  const root = createRoot(container as unknown as Element);
  t.after(() => act(() => root.unmount()));
  await act(async () => {
    root.render(<Start fetchFn={core.fetch} store={store} code={code} laterCodes={laterCodes} />);
  });
  await settle();
  return { container, text: () => container.textContent };
}

const errors = [OPEN_THE_LINK, LINK_USED, NOT_RESPONDING];

test("page: a stale stored credential and a fresh code in the address list the tasks with no error", async (t) => {
  const core = new FakeCore("code-2", "cred-2");
  const store = memoryStore("cred-from-an-earlier-start");
  const page = await renderStart(t, core, store, "code-2");
  assert.ok(page.text().includes("fix-report-export"), page.text());
  for (const e of errors) {
    assert.ok(!page.text().includes(e), `the page shows ${e}`);
  }
  assert.equal(store.value, "cred-2");
  assert.ok(
    core.calls.every((c) => c.credential !== "cred-from-an-earlier-start"),
    "the stale credential was sent",
  );
});

test("page: a spent code in the address and a valid stored credential list the tasks with no error", async (t) => {
  const core = new FakeCore("code-1", "cred-1");
  core.spent = true;
  const store = memoryStore("cred-1");
  const page = await renderStart(t, core, store, "code-1");
  assert.ok(page.text().includes("fix-report-export"), page.text());
  for (const e of errors) {
    assert.ok(!page.text().includes(e), `the page shows ${e}`);
  }
});

test("page: a reload on the bare address uses the stored credential", async (t) => {
  const core = new FakeCore("code-1", "cred-1");
  core.spent = true;
  const page = await renderStart(t, core, memoryStore("cred-1"), null);
  assert.ok(page.text().includes("fix-report-export"), page.text());
});

test("page: a spent code with no working credential says the link was used", async (t) => {
  const core = new FakeCore("code-1", "cred-1");
  core.spent = true;
  const page = await renderStart(t, core, memoryStore(), "code-1");
  assert.ok(page.text().includes(LINK_USED), page.text());
});

test("page: a credential the core refuses stays stored and the page asks for the link", async (t) => {
  const core = new FakeCore("code-1", "cred-1");
  const store = memoryStore("cred-from-an-earlier-start");
  const page = await renderStart(t, core, store, null);
  assert.ok(page.text().includes(OPEN_THE_LINK), page.text());
  assert.equal(store.value, "cred-from-an-earlier-start");
});

test("page: no code and no stored credential asks for the link", async (t) => {
  const page = await renderStart(t, new FakeCore("code-1", "cred-1"), memoryStore(), null);
  assert.ok(page.text().includes(OPEN_THE_LINK), page.text());
});

// tick lets the page look for another window's credential once.
async function tick(t: TestContext): Promise<void> {
  await act(async () => {
    t.mock.timers.tick(CREDENTIAL_WAIT_MS);
  });
  await settle();
}

test("page: a window whose link was already used takes the sign-in another window stored during the exchange", async (t) => {
  const core = new FakeCore("code-1", "cred-1");
  core.spent = true;
  const store = memoryStore();
  // The other window spent the code, and stores what it got while this one asks.
  const fetchFn: Fetch = async (input, init) => {
    const answer = await core.fetch(input, init);
    if (input === "/api/session") {
      store.set("cred-1");
    }
    return answer;
  };
  t.mock.timers.enable({ apis: ["setInterval"] });
  const page = await renderStart(t, { fetch: fetchFn }, store, "code-1");
  assert.ok(!page.text().includes(LINK_USED), "with a good sign-in stored, this window says that the link was used");
  assert.ok(page.text().includes("fix-report-export"), page.text());
});

test("page: a window whose link was already used takes the sign-in another window stores later, and never one it was refused with", async (t) => {
  const core = new FakeCore("code-1", "cred-1");
  core.spent = true;
  const store = memoryStore("cred-from-an-earlier-start");
  t.mock.timers.enable({ apis: ["setInterval"] });
  const page = await renderStart(t, core, store, "code-1");
  for (let i = 0; i < 3; i++) {
    await tick(t);
    assert.ok(page.text().includes(LINK_USED), page.text());
  }
  assert.equal(core.calls.filter((c) => c.credential === "cred-from-an-earlier-start").length, 1, "the refused one was asked with again");
  store.set("cred-1");
  await tick(t);
  assert.ok(!page.text().includes(LINK_USED), "with a good sign-in stored, this window says that the link was used");
  assert.ok(page.text().includes("fix-report-export"), page.text());
});

// A core that answers no exchange, as while bunki is starting again.
function noExchange(core: FakeCore): Fetch {
  return async (input, init) => {
    if (input === "/api/session") {
      throw new TypeError("fetch failed");
    }
    return core.fetch(input, init);
  };
}

test("page: a window whose link got no answer takes the sign-in another window stores later", async (t) => {
  const core = new FakeCore("code-1", "cred-1");
  const store = memoryStore();
  t.mock.timers.enable({ apis: ["setInterval"] });
  const page = await renderStart(t, { fetch: noExchange(core) }, store, "code-1");
  await tick(t);
  assert.ok(page.text().includes(NOT_RESPONDING), page.text());
  store.set("cred-1");
  await tick(t);
  assert.ok(page.text().includes("fix-report-export"), page.text());
});

test("page: a window opened while bunki doesn't answer takes the stored sign-in, and asks for the link once bunki refuses it", async (t) => {
  const core = new FakeCore("code-2", "cred-2");
  let down = true;
  const fetchFn: Fetch = async (input, init) => {
    if (down) {
      throw new TypeError("fetch failed");
    }
    return core.fetch(input, init);
  };
  const store = memoryStore("cred-from-an-earlier-start");
  t.mock.timers.enable({ apis: ["setInterval"] });
  const page = await renderStart(t, { fetch: fetchFn }, store, "code-2");
  assert.ok(page.text().includes("New session"), page.text());
  down = false;
  await act(async () => {
    t.mock.timers.tick(5000);
  });
  await settle();
  assert.ok(page.text().includes(OPEN_THE_LINK), page.text());
  for (let i = 0; i < 3; i++) {
    await tick(t);
    assert.ok(page.text().includes(OPEN_THE_LINK), page.text());
  }
});

// AddressBar stands for the address of an open tab: open is the start link
// opened there.
class AddressBar {
  private readonly heard = new Set<(code: string) => void>();
  readonly laterCodes: LaterCodes = (opened) => {
    this.heard.add(opened);
    return () => this.heard.delete(opened);
  };

  async open(code: string): Promise<void> {
    await act(async () => {
      for (const opened of this.heard) {
        opened(code);
      }
    });
    await settle();
  }
}

test("page: the start link opened in a tab that asks for it signs the tab in", async (t) => {
  const core = new FakeCore("code-1", "cred-1");
  const store = memoryStore();
  const bar = new AddressBar();
  const page = await renderStart(t, core, store, null, bar.laterCodes);
  assert.ok(page.text().includes(OPEN_THE_LINK), page.text());
  await bar.open("code-1");
  assert.ok(page.text().includes("fix-report-export"), page.text());
  assert.equal(store.value, "cred-1");
  assert.equal(core.calls.filter((c) => c.path === "/api/session").length, 1, "the code is exchanged once");
});

test("page: a link that gets no answer in a tab that waits leaves it waiting for another window's sign-in", async (t) => {
  const core = new FakeCore("code-1", "cred-1");
  const store = memoryStore();
  const bar = new AddressBar();
  t.mock.timers.enable({ apis: ["setInterval"] });
  const page = await renderStart(t, { fetch: noExchange(core) }, store, null, bar.laterCodes);
  await bar.open("code-1");
  assert.ok(page.text().includes(NOT_RESPONDING), page.text());
  store.set("cred-1");
  await tick(t);
  assert.ok(page.text().includes("fix-report-export"), page.text());
});

test("page: after bunki started again, its new link opened in the old tab signs the tab in", async (t) => {
  let core = new FakeCore("code-1", "cred-1");
  const store = memoryStore();
  const bar = new AddressBar();
  const page = await renderStart(t, { fetch: (input, init) => core.fetch(input, init) }, store, "code-1", bar.laterCodes);
  assert.ok(page.text().includes("fix-report-export"), page.text());
  core = new FakeCore("code-2", "cred-2");
  await bar.open("code-2");
  assert.ok(page.text().includes("fix-report-export"), page.text());
  assert.equal(store.value, "cred-2");
  assert.equal(core.calls.at(-1)?.credential, "cred-2", "the page asks with the new sign-in");
});

test("page: a used link opened in a tab that works changes nothing there", async (t) => {
  const core = new FakeCore("code-1", "cred-1");
  const store = memoryStore();
  const bar = new AddressBar();
  const page = await renderStart(t, core, store, "code-1", bar.laterCodes);
  const shown = page.container.childNodes[0];
  assert.ok(shown !== undefined && page.text().includes("fix-report-export"), page.text());
  await bar.open("code-1");
  assert.equal(core.calls.filter((c) => c.path === "/api/session").length, 2, "the page heard the link");
  assert.ok(page.text().includes("fix-report-export"), page.text());
  assert.equal(page.container.childNodes[0], shown, "the page was drawn anew");
});

for (const [what, answer] of [
  ["is refused as used", () => reply(403, { reason: "link-used" })],
  ["gets no answer", null],
] as const) {
  test(`page: a second link opened while the first one's exchange runs signs the tab in, and stays when the first ${what} later`, async (t) => {
    const core = new FakeCore("code-2", "cred-2");
    // The first exchange ends when the test says so.
    let end = (): void => assert.fail("the first link was never exchanged");
    const fetchFn: Fetch = (input, init) => {
      if (input !== "/api/session" || !String(init?.body).includes("code-1")) {
        return core.fetch(input, init);
      }
      return new Promise((resolve, reject) => {
        end = () => (answer === null ? reject(new TypeError("fetch failed")) : resolve(answer()));
      });
    };
    // Storage that keeps nothing, so only the page's own state can hold the sign-in.
    const store: CredentialStore = { get: () => null, set: () => {} };
    const bar = new AddressBar();
    const page = await renderStart(t, { fetch: fetchFn }, store, "code-1", bar.laterCodes);
    await bar.open("code-2");
    assert.ok(page.text().includes("fix-report-export"), page.text());
    const shown = page.container.childNodes[0];
    await act(async () => end());
    await settle();
    assert.ok(page.text().includes("fix-report-export"), page.text());
    assert.equal(page.container.childNodes[0], shown, "the page was drawn anew");
  });
}
