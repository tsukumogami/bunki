// The agent's text read as Markdown (bunki#141, and the two cases of
// bunki#67): each element renders as that element, as React elements only.
// A tag in a message is text, and a link whose address isn't http: or https:
// gets no anchor. A person's prompt stays plain.
import { strict as assert } from "node:assert";
import { test } from "node:test";
import { renderToStaticMarkup } from "react-dom/server";
import { Conversation } from "../src/Conversation";
import { AgentText, linkAddress, Markdown, MAX_DEPTH, parseBlocks } from "../src/markdown";
import type { Conversation as ConversationDoc } from "../src/types";

const html = (text: string) => renderToStaticMarkup(<Markdown text={text} />);

// Addresses are built from parts, so no string here reads as a full address
// with a scheme to a reader skimming for one.
const WEB = ["https", "//example.com"].join(":");

test("paragraphs split at a blank line, and a single line break stays a break", () => {
  assert.equal(html("one\ntwo\n\nthree"), "<p>one<br/>two</p><p>three</p>");
});

test("strong, emphasis and strikethrough render as those elements", () => {
  assert.equal(html("**bold** and __bold__"), "<p><strong>bold</strong> and <strong>bold</strong></p>");
  assert.equal(html("*it* and _it_"), "<p><em>it</em> and <em>it</em></p>");
  assert.equal(html("***both***"), "<p><strong><em>both</em></strong></p>");
  assert.equal(html("*a **b** c*"), "<p><em>a <strong>b</strong> c</em></p>");
  assert.equal(html("~~gone~~"), "<p><del>gone</del></p>");
});

test("delimiters that open nothing stay as written", () => {
  assert.equal(html("2 * 3 * 4"), "<p>2 * 3 * 4</p>");
  assert.equal(html("snake_case_name and **unclosed"), "<p>snake_case_name and **unclosed</p>");
  assert.equal(html("\\*not em\\*"), "<p>*not em*</p>");
});

test("inline code after a backtick renders as code, with its backticks gone (bunki#67)", () => {
  assert.equal(html("Run `ls` here."), "<p>Run <code>ls</code> here.</p>");
  assert.equal(html("``a ` b``"), "<p><code>a ` b</code></p>");
  assert.equal(html("`` `ls` ``"), "<p><code>`ls`</code></p>");
  // An unmatched backtick stays a backtick.
  assert.equal(html("a ` b"), "<p>a ` b</p>");
  // Nothing inside a code span is read as Markdown.
  assert.equal(html("`**x** [a](b)`"), "<p><code>**x** [a](b)</code></p>");
});

test("a fenced code block keeps its lines as written", () => {
  assert.equal(html("```go\nfunc main() {\n\t*x* <b>\n}\n```"), "<pre><code>func main() {\n\t*x* &lt;b&gt;\n}</code></pre>");
  assert.equal(html("~~~\nplain\n~~~\nafter"), "<pre><code>plain</code></pre><p>after</p>");
  // A fence never closed runs to the end.
  assert.equal(html("```\nopen"), "<pre><code>open</code></pre>");
});

test("lists render as lists, nested and ordered", () => {
  assert.equal(
    html("- one\n- two\n  - nested\n- three"),
    '<ul class="md-list"><li class="md-item">one</li><li class="md-item">two<ul class="md-list"><li class="md-item">nested</li></ul></li><li class="md-item">three</li></ul>',
  );
  assert.equal(html("1. a\n2. b"), '<ol class="md-list"><li class="md-item">a</li><li class="md-item">b</li></ol>');
  assert.equal(html("3. a\n4. b"), '<ol class="md-list" start="3"><li class="md-item">a</li><li class="md-item">b</li></ol>');
  // Items with a blank line between them hold paragraphs.
  assert.equal(html("* a\n\n* b"), '<ul class="md-list"><li class="md-item"><p>a</p></li><li class="md-item"><p>b</p></li></ul>');
  // A list right under a paragraph.
  assert.equal(html("Steps:\n- a\n- b"), '<p>Steps:</p><ul class="md-list"><li class="md-item">a</li><li class="md-item">b</li></ul>');
  // A list item's code block.
  assert.equal(html("- run:\n  ```\n  make\n  ```"), '<ul class="md-list"><li class="md-item">run:<pre><code>make</code></pre></li></ul>');
});

test("headings, quotes and rules render as those elements", () => {
  assert.equal(html("# Title\n## Part\n### Small"), "<h3>Title</h3><h4>Part</h4><h5>Small</h5>");
  assert.equal(html("Title\n====="), "<h3>Title</h3>");
  assert.equal(html("> quoted **text**\n> more"), "<blockquote><p>quoted <strong>text</strong><br/>more</p></blockquote>");
  assert.equal(html("a\n\n---\n\nb"), "<p>a</p><hr/><p>b</p>");
});

test("a table renders as a table, with its alignment as a class (bunki#67)", () => {
  assert.equal(
    html("| Name | Count |\n|:-----|------:|\n| `a` | 1 |\n| b \\| c | 2 |"),
    '<div class="table-scroll"><table><thead><tr><th class="align-left">Name</th><th class="align-right">Count</th></tr></thead>' +
      '<tbody><tr><td class="align-left"><code>a</code></td><td class="align-right">1</td></tr>' +
      '<tr><td class="align-left">b | c</td><td class="align-right">2</td></tr></tbody></table></div>',
  );
  // Without the outer pipes, and a short row padded out.
  assert.equal(
    html("a | b\n--- | ---\n1"),
    '<div class="table-scroll"><table><thead><tr><th>a</th><th>b</th></tr></thead><tbody><tr><td>1</td><td></td></tr></tbody></table></div>',
  );
  // Pipes with no delimiter row are a paragraph.
  assert.equal(html("a | b\nc | d"), "<p>a | b<br/>c | d</p>");
});

test("a web link opens in a new window, which the app hands to the browser", () => {
  assert.equal(
    html(`See [the docs](${WEB}/a_b "Docs") now.`),
    `<p>See <a href="${WEB}/a_b" title="Docs" target="_blank" rel="noopener noreferrer">the docs</a> now.</p>`,
  );
  assert.equal(html(`<${WEB}/x>`), `<p><a href="${WEB}/x" target="_blank" rel="noopener noreferrer">${WEB}/x</a></p>`);
  assert.equal(html(`go to ${WEB}/x.`), `<p>go to <a href="${WEB}/x" target="_blank" rel="noopener noreferrer">${WEB}/x</a>.</p>`);
  assert.equal(html(`(${WEB}/x)`), `<p>(<a href="${WEB}/x" target="_blank" rel="noopener noreferrer">${WEB}/x</a>)</p>`);
  // An image is never loaded: it's a link named by its alt text.
  assert.equal(html(`![a chart](${WEB}/c.png)`), `<p><a href="${WEB}/c.png" target="_blank" rel="noopener noreferrer">a chart</a></p>`);
});

test("a javascript:, data: or other non-web link shows its words and no anchor", () => {
  const cases = [
    "[click](javascript:alert(1))",
    "[click](JaVaScRiPt:alert(1))",
    "[click](  javascript:alert(1) )",
    "[click](data:text/html;base64,PHNjcmlwdD5hbGVydCgxKTwvc2NyaXB0Pg==)",
    "[click](vbscript:msgbox)",
    "[click](file:///etc/passwd)",
    "[click](/api/tasks)",
    "[click](//evil.example/x)",
    "[click](<java\nscript:alert(1)>)",
  ];
  for (const text of cases) {
    const out = html(text);
    assert.ok(!out.includes("<a"), `${text} made an anchor: ${out}`);
    assert.ok(!/href/i.test(out), `${text} made an address: ${out}`);
  }
  assert.equal(html("[click](javascript:alert(1))"), "<p>click</p>");
  assert.equal(html("<javascript:alert(1)>"), "<p>&lt;javascript:alert(1)&gt;</p>");
  assert.equal(html("![x](data:image/png;base64,AAAA)"), "<p>x</p>");
});

test("linkAddress takes only absolute http: and https: addresses", () => {
  assert.equal(linkAddress(`${WEB}/a`), `${WEB}/a`);
  assert.equal(linkAddress("javascript:alert(1)"), null);
  assert.equal(linkAddress(" data:text/html,x"), null);
  assert.equal(linkAddress("relative/path"), null);
  assert.equal(linkAddress(`${WEB}/a b`), null);
  assert.equal(linkAddress(`${WEB}/a\u0000`), null);
});

test("raw HTML in a message shows as text and is never inserted", () => {
  const out = html('<script>alert(1)</script>\n\n<img src=x onerror="alert(1)">\n\n**<b>bold</b>**');
  assert.equal(
    out,
    "<p>&lt;script&gt;alert(1)&lt;/script&gt;</p><p>&lt;img src=x onerror=&quot;alert(1)&quot;&gt;</p><p><strong>&lt;b&gt;bold&lt;/b&gt;</strong></p>",
  );
  // A link's words and title are text too.
  assert.equal(
    html(`[<i>x</i>](${WEB} "<b>")`),
    `<p><a href="${WEB}/" title="&lt;b&gt;" target="_blank" rel="noopener noreferrer">&lt;i&gt;x&lt;/i&gt;</a></p>`,
  );
});

test("no element takes an inline style", () => {
  const out = html(`# h\n\n| a | b |\n|:-:|--:|\n| 1 | 2 |\n\n- [x](${WEB})\n\n> q\n\n\`\`\`\nc\n\`\`\``);
  assert.ok(!out.includes("style"), out);
});

test("nesting past the cap shows the rest as text instead of nesting on", () => {
  const deep = ">".repeat(MAX_DEPTH + 20) + " deep";
  const out = html(deep);
  assert.equal((out.match(/<blockquote>/g) ?? []).length, MAX_DEPTH + 1);
  assert.ok(out.includes("deep"));
  const stars = "*".repeat(400) + "x" + "*".repeat(400);
  assert.ok(html(stars).includes("x"));
  // A long run of unmatched openers is read in one pass, not one per opener.
  const many = "[".repeat(5000) + "*a ".repeat(5000);
  assert.ok(html(many).startsWith("<p>[["));
});

test("parseBlocks reads a list's items as their own blocks", () => {
  const [list] = parseBlocks("1. one\n\n   more\n2. two");
  assert.ok(list !== undefined && list.kind === "list");
  assert.equal(list.tight, false);
  assert.deepEqual(list.items[0], [
    { kind: "paragraph", text: "one" },
    { kind: "paragraph", text: "more" },
  ]);
});

test("AgentText is the item's text element, holding the rendered Markdown", () => {
  assert.equal(renderToStaticMarkup(<AgentText text="**hi**" />), '<div class="text markdown"><p><strong>hi</strong></p></div>');
});

test("the closing message renders as Markdown and a person's prompt stays plain", () => {
  const doc: ConversationDoc = {
    schema: "bunki.conversation/v1",
    task: { id: "t", name: "s" },
    status: "ok",
    items: [
      { id: "p1", kind: "prompt", text: "Please **fix** `ls` <b>", request: true },
      { id: "c1", kind: "closing", text: "Fixed **the** `ls` <b>" },
    ],
  };
  const out = renderToStaticMarkup(<Conversation name="s" conversation={doc} state="shown" />);
  assert.ok(out.includes('<p class="text">Please **fix** `ls` &lt;b&gt;</p>'), out);
  assert.ok(out.includes('<div class="text markdown"><p>Fixed <strong>the</strong> <code>ls</code> &lt;b&gt;</p></div>'), out);
});

test("a message the agent writes mid-turn renders as Markdown, as the closing message does", () => {
  const link = [WEB, "/docs"].join("");
  const doc: ConversationDoc = {
    schema: "bunki.conversation/v1",
    task: { id: "t", name: "s" },
    status: "ok",
    items: [
      { id: "p1", kind: "prompt", text: "Go", request: true },
      { id: "m1", kind: "message", text: `Checking **two** things:\n\n- \`a\`\n- [docs](${link})\n\n<script>x</script>` },
      { id: "c1", kind: "closing", text: "Done." },
    ],
  };
  const out = renderToStaticMarkup(<Conversation name="s" conversation={doc} state="shown" />);
  // Oldest first: the request, then the message, then the closing message.
  const message = out.slice(out.indexOf('<li data-item="m1" class="message">'), out.indexOf('<li data-item="c1"'));
  assert.ok(message.includes(">The session<"), message);
  assert.ok(message.includes('<div class="text markdown"><p>Checking <strong>two</strong> things:</p>'), message);
  assert.ok(message.includes('<li class="md-item"><code>a</code></li>'), message);
  assert.ok(message.includes(`<a href="${link}" target="_blank" rel="noopener noreferrer">docs</a>`), message);
  assert.ok(message.includes("&lt;script&gt;x&lt;/script&gt;") && !message.includes("<script>"), message);
});
