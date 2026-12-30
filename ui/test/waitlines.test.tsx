// Covers where a stopped session's wait is drawn: the line inside its rail
// row's button and the selected session's header (named by its name, mark word
// and line, with the whole wait and when it was recorded). A harness hold,
// Working and a read that can't tell are drawn too, and a wait answer never
// moves a row or changes the count over the list: identical answers draw the same rail, and one answer turned
// unreadable keeps every row and the count where they were.
import { strict as assert } from "node:assert";
import { test } from "node:test";
import { renderToStaticMarkup } from "react-dom/server";
import { Conversation } from "../src/Conversation";
import type { NeedsByTop } from "../src/lineage";
import { TaskList } from "../src/TaskList";
import type { Need, TaskEntry, TaskList as TaskListDoc, WaitDoc, WaitItem } from "../src/types";
import { CANT_TELL, CANT_TELL_UPDATE, sessionWaits, type SessionWaits, type WaitRead, type WaitsBySession } from "../src/waits";
import { WaitingCount } from "../src/WaitingScreen";
import { answered } from "./answered";
import { railFor } from "./railfor";

const NOW = Date.parse("2026-12-17T10:00:00Z");
const PORT = "a1b2c3d4-0000-4000-8000-000000000001";

function task(id: string, extra: Partial<TaskEntry> = {}): TaskEntry {
  return { id, name: id, created: new Date(NOW - 60_000).toISOString(), agent: "claude", workspace_root: "/ws", mark: "your_turn", ...extra };
}

const port: Need = { identity: PORT, need_kind: "ask", text: "Pick a port", shortened: false, notify_text: "Pick a port", choices: [], age_seconds: 60, raised_by: { name: "anchor-asker", task_id: "asker" } };

const list: TaskListDoc = {
  schema: "bunki.task-list/v1",
  mode: "listing",
  problems: [],
  tasks: [
    task("checker"),
    task("asker"),
    task("busy", { mark: "working" }),
    task("holder", { mark: "waiting", wait: { kind: "permission", card: true } }),
    task("stale"),
    task("plain"),
  ],
};

const needs: NeedsByTop = new Map(
  list.tasks.map((t) => [t.id, { state: "ok", needs: t.id === "asker" ? [port] : [], unread: false, familyUnread: false }] as const),
);

function armed(items: WaitItem[], over: Partial<WaitDoc> = {}): WaitRead {
  return {
    state: "read",
    doc: {
      status: "ok",
      armed: true,
      reason: "koto",
      session: "anchor-x",
      wait: { recorded_at: "2026-12-17T09:55:00Z", activity_hook: "seen", items, ended_at: null },
      needs: [],
      ...over,
    },
  };
}

const CHECKS: WaitItem = { kind: "checks", checks: ["build"], met: false };

// reads are the wait answers the page holds: every session has one, the
// Working one's and the held one's included.
const reads: WaitsBySession = new Map<string, WaitRead>([
  ["checker", armed([CHECKS, { kind: "event", event: "deploy-done", met: true }])],
  ["asker", armed([{ kind: "need", needs: [PORT], met: false }, CHECKS])],
  ["busy", armed([CHECKS])],
  ["holder", armed([CHECKS])],
  ["stale", { state: "read", doc: { status: "update_koto" } }],
  ["plain", armed([CHECKS], { armed: false })],
]);

function shown(r: WaitsBySession = reads): SessionWaits {
  return sessionWaits(list.tasks, r, { needs, names: new Map(list.tasks.map((t) => [t.id, t.name])), now: NOW, timeZone: "UTC" });
}

function rail(waits: SessionWaits): string {
  const from = railFor(list, { lineage: answered(list), needs });
  return renderToStaticMarkup(
    <>
      <WaitingCount waiting={from.waiting} lost={false} current={false} onOpen={() => {}} />
      <TaskList list={list} rail={from} waits={waits} selected={null} failed={false} onSelect={() => {}} now={NOW} />
    </>,
  );
}

// rows are the rail's session rows in the order drawn: each one's name and
// its button's html.
function rows(html: string): [string, string][] {
  return [...html.matchAll(/<button type="button" class="task[^"]*"[^>]*>.*?<\/button>/g)].map((m) => [
    /<span class="task-name">([^<]*)<\/span>/.exec(m[0])?.[1] ?? "",
    m[0],
  ]);
}

function row(html: string, name: string): string {
  const found = rows(html).find(([n]) => n === name);
  assert.ok(found !== undefined, `no row for ${name}`);
  return found[1];
}

// text undoes the escapes React writes into text.
function text(html: string | undefined): string | undefined {
  return html?.replace(/&#x27;/g, "'").replace(/&quot;/g, '"').replace(/&lt;/g, "<").replace(/&gt;/g, ">").replace(/&amp;/g, "&");
}

// line is what a row's description says its session waits for: all that stands
// before when it was started.
function line(rowHtml: string): string | undefined {
  const said = text(/ aria-description="([^"]*)"/.exec(rowHtml)?.[1]) ?? "";
  const start = said.indexOf("Started ");
  assert.ok(start >= 0, `no word of when it started: ${said}`);
  const about = said.slice(0, start).trim();
  if (about === "") {
    return undefined;
  }
  // The row itself has no room for it, so it doesn't draw it.
  assert.ok(!(text(rowHtml.replace(/ aria-description="[^"]*"/g, "")) ?? "").includes(about), `the row draws ${about}`);
  return about;
}

function markClass(html: string): string | undefined {
  return /<span class="mark (?:compact )?(mark-[a-z-]+)"/.exec(html)?.[1];
}

test("a rail row says its wait in its description, not on the row, with the wait's mark", () => {
  const html = rail(shown());
  assert.equal(line(row(html, "checker")), "Goes on by itself when the checks finish.");
  assert.equal(markClass(row(html, "checker")), "mark-wait");
  assert.equal(line(row(html, "asker")), "Asks you a question.");
  assert.equal(markClass(row(html, "asker")), "mark-asks");
});

test("a harness hold keeps Waiting on you and says what it holds on, whatever its wait answer", () => {
  const html = rail(shown());
  assert.equal(line(row(html, "holder")), "Asks for permission.");
  assert.equal(markClass(row(html, "holder")), "mark-asks");
});

test("a Working session has no line and keeps the Working mark, even with an armed answer", () => {
  const html = rail(shown());
  assert.equal(line(row(html, "busy")), undefined);
  assert.equal(markClass(row(html, "busy")), "mark-working");
});

test("a read that can't tell says so under the harness mark; an unarmed wait shows nothing", () => {
  const html = rail(shown());
  assert.equal(line(row(html, "stale")), CANT_TELL_UPDATE);
  assert.equal(markClass(row(html, "stale")), "mark-replied");
  assert.equal(line(row(html, "plain")), undefined);
  assert.equal(markClass(row(html, "plain")), "mark-replied");
  const failed = rail(shown(new Map([...reads, ["stale", { state: "failed" }]])));
  assert.equal(line(row(failed, "stale")), `${CANT_TELL}.`);
});

test("the header is named by the session's name, its mark word and its line, and the whole wait is listed after the messages, right before the cards", () => {
  const wait = shown().get("checker");
  const html = renderToStaticMarkup(<Conversation name="checker" mark="your_turn" wait={wait} conversation={null} state="loading" card={<section>A card</section>} />);
  const header = /<header[^>]*>.*<\/header>/.exec(html)?.[0] ?? "";
  const ids = (/aria-labelledby="([^"]*)"/.exec(header)?.[1] ?? "").split(" ");
  assert.equal(ids.length, 3);
  // The line stands under the header, and names the list of the items.
  const lines = /<div class="conversation-top".*/.exec(html)?.[0] ?? "";
  const byId = (id: string) => new RegExp(`id="${id.replace(/[:]/g, "\\$&")}"[^>]*>([^<]*)<`).exec(header + lines)?.[1];
  assert.deepEqual(ids.map(byId), ["checker", "Will resume", "Waiting on checks: build"]);
  assert.match(header, /role="group"/);
  assert.match(lines, new RegExp(`<div class="conversation-own"></div><div class="conversation-texts"></div><ul class="conversation-wait-items" aria-labelledby="${ids[2]}">.*?</ul><div class="conversation-cards"><section>A card</section>`));
  assert.ok(lines.indexOf("conversation-column") < lines.indexOf("conversation-wait-items"), "it scrolls with the messages");
  const items = [...lines.matchAll(/<li[^>]*>([^<]*)<\/li>/g)].map((m) => m[1]);
  assert.deepEqual(items, ["Waiting on checks: build", "Waiting on: deploy-done (done)", "Recorded 5 min"]);
  assert.match(lines, /<li class="conversation-wait-recorded">Recorded 5 min<\/li>/);
});

test("a header with no wait line is named by its name and mark word alone", () => {
  for (const wait of [undefined, shown().get("plain"), shown().get("busy")]) {
    const html = renderToStaticMarkup(<Conversation name="plain" mark="your_turn" wait={wait} conversation={null} state="loading" />);
    assert.equal((/aria-labelledby="([^"]*)"/.exec(html)?.[1] ?? "").split(" ").length, 2);
    assert.doesNotMatch(html, /conversation-wait/);
  }
});

test("wait answers never move a row or change the count over the list", () => {
  const order = (html: string) => rows(html).map(([n]) => n);
  const count = (html: string) => /<span class="rail-count[^"]*">([^<]*)<\/span>/.exec(html)?.[1];
  const first = rail(shown());
  assert.equal(count(first), "2", "the one that asks and the one held on a permission prompt");
  // Identical answers draw the same rail.
  assert.equal(rail(shown(new Map(reads))), first);
  // Answers turned unreadable, failed, or not yet read keep the order and the count.
  for (const changed of [
    new Map([...reads, ["asker", { state: "read", doc: { status: "unreadable" } } as WaitRead]]),
    new Map([...reads, ["checker", { state: "failed" } as WaitRead]]),
    new Map<string, WaitRead>(),
  ]) {
    const html = rail(shown(changed));
    assert.deepEqual(order(html), order(first));
    assert.equal(rows(html).length, list.tasks.length);
    assert.equal(count(html), count(first));
  }
  const unreadable = rail(shown(new Map([...reads, ["asker", { state: "read", doc: { status: "unreadable" } } as WaitRead]])));
  assert.equal(line(row(unreadable, "asker")), `${CANT_TELL}.`);
});
