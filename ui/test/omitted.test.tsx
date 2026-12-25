// A conversation says where a part of the record was too long to show, and
// goes on without breaking at an item of a kind it doesn't know.
import assert from "node:assert/strict";
import test from "node:test";
import { renderToStaticMarkup } from "react-dom/server";
import { Conversation } from "../src/Conversation.tsx";
import type { Conversation as ConversationDoc, Item } from "../src/types.ts";

function page(items: Item[]): string {
  const doc: ConversationDoc = { schema: "bunki.conversation/v1", task: { id: "d1", name: "t" }, status: "ok", items };
  return renderToStaticMarkup(<Conversation name="t" conversation={doc} state="shown" />);
}

const prompt: Item = { id: "p1", kind: "prompt", text: "Go.", request: true };
const closing: Item = { id: "c1", kind: "closing", text: "Done." };
const ids = (html: string) => [...html.matchAll(/data-item="([^"]*)"/g)].map((m) => m[1]);

test("a part left out shows as a notice at its place", () => {
  const html = page([prompt, { id: "line@120", kind: "omitted" }, closing]);
  assert.deepEqual(ids(html), ["c1", "line@120", "p1"], "newest first");
  const sentence = "Something is left out here: this part of the session&#x27;s record is too long for bunki to show.";
  assert.ok(html.includes(`<li data-item="line@120" class="notice">${sentence}</li>`), html);
});

test("an item of a kind the page doesn't know shows nothing and breaks nothing", () => {
  const later = { id: "x1", kind: "some_later_kind", text: "from a newer bunki-core" } as unknown as Item;
  const html = page([prompt, later, closing]);
  assert.deepEqual(ids(html), ["c1", "p1"]);
  assert.ok(!html.includes("from a newer bunki-core"));
});
