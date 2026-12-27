// Records bunki found after a restart: a make or retry it didn't see finish
// shows its unknown repositories with Retry, one cut off before niwa listed
// the repositories shows the not-listed sentence and no Retry, and a record
// bunki couldn't read shows by its file name with dismiss only.
import { strict as assert } from "node:assert";
import { test, type TestContext } from "node:test";
import { act } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import type { Fetch } from "../src/api";
import { CUT_OFF, DISMISS, DISMISS_CONFIRM, folderLine, FORGET, GO_ON, NOT_LISTED, RecordView, RETRY, UNREADABLE_RECORD } from "../src/MakeView";
import { NewTask, NewTaskView, OPEN_RECORD, PLAIN, unreadableRecords } from "../src/NewTask";
import type { MakeRecord, MakeRecordLast, Makes, Workspaces } from "../src/types";
import { elements, FakeElement, FakeEvent, installDom } from "./dom";

Reflect.set(globalThis, "IS_REACT_ACT_ENVIRONMENT", true);
const dom = installDom();
const { createRoot } = await import("react-dom/client");

const cutOffLast: MakeRecordLast = { result: "unreadable", reason: "cut-off", sentence: CUT_OFF, detail: "", repo: "" };

function record(extra: Partial<MakeRecord> = {}): MakeRecord {
  return {
    id: "a000000000000001",
    name: "acme",
    folder: "/ws/acme",
    listed: true,
    repos: [
      { name: "api", state: "cloned", reason: "", detail: "" },
      { name: "web", state: "unknown", reason: "", detail: "" },
    ],
    running: "",
    retry_repo: "",
    no_retry: "",
    no_retry_sentence: "",
    last: cutOffLast,
    ...extra,
  };
}

const notListed = (extra: Partial<MakeRecord> = {}): MakeRecord =>
  record({ id: "a000000000000003", name: "gamma", folder: "/ws/gamma", listed: false, repos: [], no_retry: "not-listed", no_retry_sentence: NOT_LISTED, ...extra });

const unreadable: MakeRecord = {
  id: "b000000000000001",
  unreadable: true,
  file: "b000000000000001.json",
  name: "",
  folder: "",
  listed: false,
  repos: [],
  running: "",
  retry_repo: "",
  no_retry: "unreadable",
  no_retry_sentence: UNREADABLE_RECORD,
  last: { result: "", reason: "", sentence: "", detail: "", repo: "" },
};

function view(r: MakeRecord, confirming = false): string {
  return renderToStaticMarkup(
    <RecordView
      record={r}
      running={false}
      asking={false}
      confirming={confirming}
      notice={null}
      onRetry={() => {}}
      onGoOn={() => {}}
      onDismiss={() => {}}
      onConfirm={() => {}}
      onCancel={() => {}}
    />,
  );
}

function count(html: string, text: string): number {
  return html.split(text).length - 1;
}

const retryButton = `>${RETRY}</button>`;
const esc = (s: string) => s.replaceAll("'", "&#x27;");

test("a make bunki didn't see finish shows its unknown repository with Retry and says bunki ended", () => {
  const html = view(record());
  assert.ok(html.includes(CUT_OFF), html);
  assert.ok(html.includes("web</span> <span class=\"make-state\">unknown"), html);
  assert.equal(count(html, retryButton), 1, "Retry for web only");
  assert.ok(html.includes(GO_ON), html);
});

test("a make cut off before niwa listed the repositories shows the sentence, the folder, its lines as unknown, and no Retry", () => {
  const html = view(notListed({ lines: ["https://example.test/api.git", "https://example.test/web.git"] }));
  assert.ok(html.includes(esc(NOT_LISTED)), html);
  assert.ok(html.includes(folderLine("/ws/gamma")), html);
  assert.ok(html.includes("gamma"), html);
  assert.ok(html.includes("https://example.test/web.git</span> <span class=\"make-state\">unknown"), html);
  assert.equal(count(html, retryButton), 0, html);

  const bare = view(notListed());
  assert.ok(bare.includes(esc(NOT_LISTED)), bare);
  assert.ok(!bare.includes("make-repos"), "no repository list when the record has none");
  assert.equal(count(bare, retryButton), 0, bare);
});

test("the not-listed sentence stands in when the core sent none", () => {
  const html = view(notListed({ no_retry_sentence: "" }));
  assert.ok(html.includes(esc(NOT_LISTED)), html);
});

test("a record bunki couldn't read shows by its file name with dismiss only", () => {
  const html = view(unreadable);
  assert.ok(html.includes("b000000000000001.json"), html);
  assert.ok(html.includes(esc(UNREADABLE_RECORD)), html);
  assert.ok(html.includes(`>${DISMISS}</button>`), html);
  assert.ok(!html.includes(GO_ON), html);
  assert.equal(count(html, retryButton), 0, html);
  assert.ok(view(unreadable, true).includes(esc(DISMISS_CONFIRM)), "dismiss asks first");
});

const ready: Workspaces = { schema: "bunki.workspaces/v1", state: "ready", workspaces: [{ name: "tsuku", root: "/ws/tsuku" }] };

test("the box lists a record bunki couldn't read, by file name, with a way to it", () => {
  const html = renderToStaticMarkup(
    <NewTaskView
      workspaces={ready}
      runAs={[PLAIN]}
      form={{ workspace: "/ws/tsuku", runAs: PLAIN.id, name: "", text: "" }}
      starting={false}
      notice={null}
      onChange={() => {}}
      onSubmit={() => {}}
      unreadable={[unreadable]}
    />,
  );
  assert.ok(html.includes("b000000000000001.json"), html);
  assert.ok(html.includes(esc(UNREADABLE_RECORD)), html);
  assert.ok(html.includes(`>${OPEN_RECORD}</button>`), html);
  const doc: Makes = { schema: "bunki.makes/v1", current: null, last: null, records: [record(), unreadable] };
  assert.deepEqual(unreadableRecords(doc), [unreadable]);
});

// fakeCore answers the box's reads with one make document and records each
// request.
function fakeCore(doc: Makes, workspaces: Workspaces = ready): { fetch: Fetch; calls: string[]; dismissed: () => void } {
  const calls: string[] = [];
  let current = doc;
  const reply = (status: number, body: unknown) => new Response(JSON.stringify(body), { status, headers: { "Content-Type": "application/json" } });
  return {
    calls,
    dismissed: () => {
      current = { ...current, records: (current.records ?? []).filter((r) => r.unreadable !== true) };
    },
    fetch: async (input, init) => {
      const method = init?.method ?? "GET";
      calls.push(`${method} ${input}`);
      if (method === "DELETE") {
        return reply(200, { result: "dismissed" });
      }
      if (input === "/api/makes") {
        return reply(200, current);
      }
      if (input === "/api/workspaces") {
        return reply(200, workspaces);
      }
      if (input === "/api/run-as") {
        return reply(200, { schema: "bunki.run-as/v1", options: [] });
      }
      return reply(404, {});
    },
  };
}

async function settle(): Promise<void> {
  await act(async () => {
    for (let i = 0; i < 20; i++) {
      await new Promise<void>((resolve) => setImmediate(resolve));
    }
  });
}

async function click(el: FakeElement | undefined): Promise<void> {
  assert.ok(el, "the button is there");
  await act(async () => {
    el.dispatchEvent(new FakeEvent("click"));
  });
  await settle();
}

function button(root: FakeElement, text: string): FakeElement | undefined {
  return elements(root).find((e) => e.localName === "button" && e.textContent === text);
}

test("page: a record bunki couldn't read opens to a view with dismiss only, and dismissing it removes it from the box", async (t: TestContext) => {
  t.mock.timers.enable({ apis: ["setInterval"] });
  const core = fakeCore({ schema: "bunki.makes/v1", current: null, last: null, records: [unreadable] });
  const container = dom.document.createElement("div");
  dom.document.body.appendChild(container);
  const root = createRoot(container as unknown as Element);
  await act(async () => {
    root.render(<NewTask fetchFn={core.fetch} />);
  });
  await settle();
  try {
    assert.ok(container.textContent.includes("b000000000000001.json"), container.textContent);
    await click(button(container, OPEN_RECORD));
    assert.ok(container.textContent.includes(UNREADABLE_RECORD), container.textContent);
    assert.equal(button(container, GO_ON), undefined, "no going on");
    assert.equal(button(container, RETRY), undefined, "no Retry");
    await click(button(container, DISMISS));
    assert.ok(container.textContent.includes(DISMISS_CONFIRM), container.textContent);
    core.dismissed();
    await click(button(container, FORGET));
    assert.deepEqual(
      core.calls.filter((c) => !c.startsWith("GET ")),
      ["DELETE /api/makes/b000000000000001"],
    );
    assert.ok(!container.textContent.includes("b000000000000001.json"), container.textContent);
  } finally {
    await act(async () => {
      root.unmount();
    });
    container.remove();
  }
});

for (const [what, kept, missing, says, retries] of [
  ["with its repositories known", record(), ["web"], CUT_OFF, true],
  ["before its repositories were known", notListed(), [], NOT_LISTED, false],
] as const) {
  test(`page: a make cut off ${what} opens from the box and says what bunki knows of it`, async () => {
    const root = kept.folder;
    const core = fakeCore(
      { schema: "bunki.makes/v1", current: null, last: null, records: [kept] },
      { ...ready, workspaces: [{ name: kept.name, root, not_finished: true, missing: [...missing], make_id: kept.id }] },
    );
    const container = dom.document.createElement("div");
    dom.document.body.appendChild(container);
    const page = createRoot(container as unknown as Element);
    await act(async () => {
      page.render(<NewTask fetchFn={core.fetch} workspace={root} />);
    });
    await settle();
    try {
      await click(button(container, RETRY));
      assert.ok(container.textContent.includes(says), container.textContent);
      assert.ok(container.textContent.includes(root), container.textContent);
      assert.equal(button(container, RETRY) !== undefined, retries, "Retry only where bunki knows what to retry");
      assert.ok(button(container, DISMISS), "it can be dismissed");
    } finally {
      await act(async () => {
        page.unmount();
      });
      container.remove();
    }
  });
}

test("a kept record says what bunki did to the config when the make was asked to trust", () => {
  const notCloned = { result: "not-finished" as const, reason: "not-cloned", sentence: "", detail: "", repo: "" };
  const added = view(record({ last: { ...notCloned, trust: "added", trust_sentence: "bunki added the trust line." } }));
  assert.ok(added.includes("bunki added the trust line.") && added.includes('role="status"'), added);
  const failed = view(record({ last: { ...notCloned, trust: "failed", trust_sentence: "bunki couldn't add it." } }));
  assert.ok(failed.includes(esc("bunki couldn't add it.")) && failed.includes("make-trust-notice"), failed);
  assert.ok(!view(record({ last: notCloned })).includes("make-trust-notice"));
});
