// The start link in the address: taking its code out of the fragment as the
// page loads, and again when the link is opened in a tab that already shows
// bunki. The last test loads src/main.tsx itself, with a window of the test's
// own standing in for the browser, so it fails when main.tsx stops listening.
import { strict as assert } from "node:assert";
import { test } from "node:test";
import { act } from "react";
import { addressCodes, takeAddressCode } from "../src/startLink";
import { installDom } from "./dom";

Reflect.set(globalThis, "IS_REACT_ACT_ENVIRONMENT", true);
const dom = installDom();

// Tab is a browser tab's address, history and events. entries is what Back
// would show.
class Tab {
  entries: string[];
  readonly location = { protocol: "http:", href: "", origin: "http://127.0.0.1", pathname: "/", search: "?workspace=%2Fws", hash: "" };
  readonly history = {
    replaceState: (_state: unknown, _title: string, url?: string | URL | null) => {
      this.entries[this.entries.length - 1] = String(url);
      this.show(String(url));
    },
  };
  private readonly listeners = new Map<string, Set<EventListenerOrEventListenerObject>>();

  constructor(address: string) {
    this.entries = [address];
    this.show(address);
  }

  private show(address: string): void {
    const at = address.indexOf("#");
    this.location.hash = at < 0 || at === address.length - 1 ? "" : address.slice(at);
    this.location.href = this.location.origin + address;
  }

  // open is the person opening an address that differs only in its fragment:
  // the browser adds an entry, loads nothing and says the fragment changed.
  open(address: string): void {
    this.entries.push(address);
    this.show(address);
    for (const fn of this.listeners.get("hashchange") ?? []) {
      (fn as EventListener)({ type: "hashchange" } as Event);
    }
  }

  addEventListener = (type: string, fn: EventListenerOrEventListenerObject): void => {
    this.listeners.set(type, (this.listeners.get(type) ?? new Set()).add(fn));
  };

  removeEventListener = (type: string, fn: EventListenerOrEventListenerObject): void => {
    this.listeners.get(type)?.delete(fn);
  };
}

test("the code is taken from the fragment, which leaves the address and the history", () => {
  const tab = new Tab("/?workspace=%2Fws#code-1");
  assert.equal(takeAddressCode(tab), "code-1");
  assert.deepEqual(tab.entries, ["/?workspace=%2Fws"]);
  assert.equal(takeAddressCode(tab), null, "it's taken once");
});

test("a link opened later is told once, with its code already out of the address", () => {
  const tab = new Tab("/?workspace=%2Fws");
  const told: string[] = [];
  const stop = addressCodes(tab)((code) => told.push(`${code} with ${tab.entries.join(" ")}`));
  tab.open("/?workspace=%2Fws#code-2");
  assert.deepEqual(told, ["code-2 with /?workspace=%2Fws /?workspace=%2Fws"]);
  tab.open("/?workspace=%2Fws#not a code");
  assert.equal(told.length, 1, "a fragment that's no code is told to nobody");
  assert.ok(!tab.entries.join(" ").includes("#"), tab.entries.join(" "));
  stop();
  tab.open("/?workspace=%2Fws#code-3");
  assert.equal(told.length, 1, "nothing is told after the page stopped listening");
});

test("a tab opened with the start link signs in as it loads, and once bunki has started again a new link opened there signs it in", async (t) => {
  // main.tsx gives nothing to take the page down with. Its timers are the
  // test's, and once over nothing it asks is answered, so it does no more.
  t.mock.timers.enable({ apis: ["setInterval", "setTimeout"] });
  let over = false;
  const tab = new Tab("/?workspace=%2Fws#code-1");
  const stored = new Map<string, string>();
  // Which start of bunki answers: each has its own code and sign-in.
  let bunki = 1;
  // Each exchange, with the address and history as they were when it was sent.
  const exchanged: string[] = [];
  const reply = (status: number, body: unknown) =>
    new Response(JSON.stringify(body), { status, headers: { "Content-Type": "application/json" } });
  const fetchFn = async (input: string, init?: RequestInit): Promise<Response> => {
    if (over) {
      return new Promise(() => {});
    }
    if (input === "/api/session") {
      exchanged.push(`${String(init?.body)} at ${tab.location.href}, history ${tab.entries.join(" ")}`);
      return String(init?.body).includes(`"code-${bunki}"`) ? reply(200, { credential: `cred-${bunki}` }) : reply(403, { reason: "link-used" });
    }
    if (new Headers(init?.headers).get("X-Bunki-Credential") !== `cred-${bunki}`) {
      return reply(403, { reason: "credential-refused" });
    }
    if (input === "/api/tasks") {
      const task = { id: "t-a", name: "fix-report-export", created: null, agent: "claude", workspace_root: "/ws", mark: "working" };
      return reply(200, { schema: "bunki.task-list/v1", mode: "listing", problems: [], tasks: [task] });
    }
    if (input === "/api/workspaces") {
      return reply(200, { schema: "bunki.workspaces/v1", state: "ready", workspaces: [{ name: "ws", root: "/ws", skills: true }] });
    }
    return reply(404, {});
  };
  Object.assign(dom.window, {
    addEventListener: tab.addEventListener,
    removeEventListener: tab.removeEventListener,
    location: tab.location,
    history: tab.history,
    localStorage: {
      getItem: (k: string) => stored.get(k) ?? null,
      setItem: (k: string, v: string) => stored.set(k, v),
      removeItem: (k: string) => stored.delete(k),
    },
    fetch: fetchFn,
    setTimeout: (fn: () => void, ms: number) => setTimeout(fn, ms),
    clearTimeout: (timer: ReturnType<typeof setTimeout>) => clearTimeout(timer),
  });
  const root = dom.document.createElement("div");
  dom.document.body.appendChild(root);
  Object.assign(dom.document, { getElementById: (id: string) => (id === "root" ? root : null), hasFocus: () => true, hidden: false });
  const settle = () =>
    act(async () => {
      for (let i = 0; i < 40; i++) {
        await new Promise<void>((resolve) => setImmediate(resolve));
      }
    });

  try {
    await act(async () => {
      await import("../src/main");
    });
    await settle();
    assert.deepEqual(exchanged, ['{"code":"code-1"} at http://127.0.0.1/?workspace=%2Fws, history /?workspace=%2Fws']);
    assert.ok(root.textContent.includes("fix-report-export"), root.textContent);

    bunki = 2;
    await act(async () => tab.open("/?workspace=%2Fws#code-2"));
    await settle();
    assert.deepEqual(exchanged.slice(1), ['{"code":"code-2"} at http://127.0.0.1/?workspace=%2Fws, history /?workspace=%2Fws /?workspace=%2Fws']);
    assert.ok(root.textContent.includes("fix-report-export"), root.textContent);
    assert.equal(stored.get("bunki.credential"), "cred-2");
  } finally {
    over = true;
    await settle();
  }
});
