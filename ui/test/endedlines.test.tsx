// The line a permission request or a question leaves in the conversation once
// it has ended: one sentence for each outcome and each reason bunki-core writes.
import { strict as assert } from "node:assert";
import { readFileSync } from "node:fs";
import { test } from "node:test";
import { renderToStaticMarkup } from "react-dom/server";
import { Conversation, permissionLine } from "../src/Conversation";
import { askWords } from "../src/toolWords";
import type { Item } from "../src/types";

const QUESTION = "AskUserQuestion";

// The words of each end, as [outcome, reason, question's line, Bash request's
// line], up to the text of what was asked.
const LINES: [string, string | undefined, string, string][] = [
  ["allowed", undefined, "Allowed a question", "Allowed a command"],
  ["denied", undefined, "Denied a question", "Denied a command"],
  ["answered", undefined, "You answered the question", "You answered the request to run a command"],
  ["dismissed", undefined, "You closed the question without an answer", "You closed the request to run a command without an answer"],
  ["declined", undefined, "Question closed by your message", "Request to run a command declined by your message"],
  [
    "withdrawn",
    undefined,
    "The session took back its question before an answer reached it",
    "The session took back its request to run a command before an answer reached it",
  ],
  ...(
    [
      ["not_open", "bunki saw nobody with this conversation open"],
      ["left", "bunki saw nobody return to this conversation in time"],
      ["no_answer", "nobody answered in time"],
      ["interrupted", "the session was being interrupted"],
      ["stopped", "the session was being stopped or ended"],
      ["bunki_closed", "bunki closed"],
      ["cannot_show", "bunki couldn't show it"],
    ] as const
  ).map(([reason, why]): [string, string, string, string] => [
    "refused",
    reason,
    `bunki refused the question because ${why}`,
    `bunki refused the request to run a command because ${why}`,
  ]),
];

// EXITED is the one end whose sentence comes before what was asked.
const EXITED = "No answer reached the session, because its process had exited or was ending.";

// ended is the line's item. The outcome and the reason are any words, since a
// newer bunki-core may send ones this page doesn't know.
function ended(tool: string, outcome: string | undefined, reason?: string, text: string | undefined = "Which <one>?"): Item {
  return { id: "p1", kind: "permission", time: "2026-12-01T10:05:00Z", tool, text, outcome, reason } as Item;
}

test("each end of a request or a question has its own words", () => {
  for (const [outcome, reason, question, request] of LINES) {
    assert.equal(permissionLine(ended(QUESTION, outcome, reason)), `${question}: Which <one>?`);
    assert.equal(permissionLine(ended("Bash", outcome, reason)), `${request}: Which <one>?`);
  }
  assert.equal(permissionLine(ended(QUESTION, "refused", "exited")), `${EXITED} The question was: Which <one>?`);
  assert.equal(permissionLine(ended("Bash", "refused", "exited")), `${EXITED} The request to run a command was: Which <one>?`);
});

test("a tool is named in the words of its card", () => {
  const said: [string, string, string][] = [
    ["Bash", "Allowed a command", "Request to run a command"],
    ["Read", "Allowed reading a file", "Request to read a file"],
    ["Edit", "Allowed changing a file", "Request to change a file"],
    ["Grep", "Allowed searching in files", "Request to search in files"],
    ["Glob", "Allowed finding files", "Request to find files"],
    ["WebSearch", "Allowed searching the web", "Request to search the web"],
    ["mcp__calendar__create_event", "Allowed create event (calendar)", "Request to use create event (calendar)"],
    ["ExitPlanMode", "Allowed exit plan mode", "Request to use exit plan mode"],
  ];
  for (const [tool, allowed, request] of said) {
    const { words, name } = askWords(tool);
    const asks = request.replace("Request", "Asks permission");
    assert.equal(name === undefined ? words : `${words} ${name}`, name === undefined ? `${asks}:` : asks);
    assert.equal(permissionLine(ended(tool, "allowed")), `${allowed}: Which <one>?`);
    assert.equal(permissionLine(ended(tool, "denied")), `${allowed.replace("Allowed", "Denied")}: Which <one>?`);
    assert.equal(permissionLine(ended(tool, "declined")), `${request} declined by your message: Which <one>?`);
  }
});

test("a call without a tool's name leaves no gap in its line", () => {
  assert.equal(permissionLine(ended("", "refused", "cannot_show", "")), "bunki refused the request because bunki couldn't show it.");
  assert.equal(permissionLine(ended("", "refused", "exited", "")), EXITED);
  assert.equal(permissionLine(ended("", "withdrawn", undefined, "")), "The session took back its request before an answer reached it.");
  assert.equal(permissionLine(ended("", "declined", undefined, "")), "Request declined by your message.");
  assert.equal(permissionLine(ended("", "new_one", undefined, "")), "Request ended.");
  assert.equal(permissionLine(ended("", "allowed", undefined, "")), "Allowed the request.");
  assert.equal(permissionLine(ended("", "denied", undefined, "")), "Denied the request.");
  assert.equal(permissionLine(ended("", "ended_in_session")), "Request answered or ended in the session: Which <one>?");
});

test("a line without a text, as one read back from the log, ends after its words", () => {
  const bare = (tool: string, outcome: string, reason?: string) => {
    const item = ended(tool, outcome, reason, "");
    const without = { ...item };
    delete without.text;
    assert.equal(permissionLine(item), permissionLine(without));
    return permissionLine(item);
  };
  for (const [outcome, reason, question, request] of LINES) {
    assert.equal(bare(QUESTION, outcome, reason), `${question}.`);
    assert.equal(bare("Bash", outcome, reason), `${request}.`);
  }
  assert.equal(bare(QUESTION, "refused", "exited"), EXITED);
  assert.equal(bare("Bash", "refused", "exited"), EXITED);
  assert.equal(bare(QUESTION, "new_one"), "Question ended.");
  assert.equal(bare("Bash", "new_one"), "Request to run a command ended.");
  assert.equal(bare(QUESTION, "refused", "new_one"), "bunki refused the question.");
  assert.equal(bare("Bash", "refused", "new_one"), "bunki refused the request to run a command.");
});

// constructor is a name every object has, so a plain object's lookup finds it.
test("an outcome or a reason the page doesn't know says only that it ended or was refused", () => {
  for (const outcome of ["new_one", "constructor", "", undefined]) {
    assert.equal(permissionLine(ended(QUESTION, outcome)), "Question ended: Which <one>?");
    assert.equal(permissionLine(ended("Bash", outcome)), "Request to run a command ended: Which <one>?");
  }
  for (const reason of ["new_one", "constructor", "", undefined]) {
    assert.equal(permissionLine(ended(QUESTION, "refused", reason)), "bunki refused the question: Which <one>?");
    assert.equal(permissionLine(ended("Bash", "refused", reason)), "bunki refused the request to run a command: Which <one>?");
  }
});

test("a request or a question that ended in its terminal says so", () => {
  assert.equal(permissionLine(ended("Bash", "ended_in_session")), "Request to run a command answered or ended in the session: Which <one>?");
  assert.equal(permissionLine(ended(QUESTION, "ended_in_session")), "Question ended in the session: Which <one>?");
});

test("the conversation draws the line with its reason, as text", () => {
  const html = renderToStaticMarkup(
    <Conversation
      name="fix-report"
      conversation={{
        schema: "bunki.conversation/v1",
        task: { id: "d1", name: "fix-report" },
        status: "ok",
        items: [ended(QUESTION, "refused", "no_answer")],
      }}
      state="shown"
    />,
  );
  assert.ok(html.includes(">bunki refused the question because nobody answered in time: Which &lt;one&gt;?</span> <time "), html);
});

test("every outcome and reason bunki-core names has words here", () => {
  // The schema is generated from the core's own lists, and CI checks that it's current.
  const item = JSON.parse(readFileSync("../schema/bunki.conversation.v1.json", "utf8")).properties.items.items.properties;
  const todo = "give each new one words in permissionLine (ui/src/Conversation.tsx) and a row in LINES here";
  const outcomes = new Set([...LINES.map(([outcome]) => outcome), "ended_in_session"]);
  const reasons = LINES.flatMap(([, reason]) => (reason === undefined ? [] : [reason]));
  assert.deepEqual([...outcomes].sort(), [...item.outcome.enum].sort(), todo);
  assert.deepEqual([...reasons, "exited"].sort(), [...item.reason.enum].sort(), todo);
});
