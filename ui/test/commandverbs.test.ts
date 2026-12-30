// How a command's own description is turned (src/commandVerbs.ts), and where the
// rows and the last line turn it. The expected words are written out here, not
// taken from the page's lists.
import { strict as assert } from "node:assert";
import { test } from "node:test";
import { joinCalls, nowWords, rowWords, type CallRow } from "../src/callRows";
import { NOUNS_TOO, VERBS } from "../src/commandVerbs";
import type { CallFact } from "../src/types";
import { call } from "./calls";

const ALWAYS = [
  ["Read", "Read", "Reading"],
  ["Check", "Checked", "Checking"],
  ["Run", "Ran", "Running"],
  ["Find", "Found", "Finding"],
  ["Look", "Looked", "Looking"],
  ["Write", "Wrote", "Writing"],
  ["Wait", "Waited", "Waiting"],
  ["Show", "Showed", "Showing"],
  ["Apply", "Applied", "Applying"],
  ["Confirm", "Confirmed", "Confirming"],
  ["Add", "Added", "Adding"],
  ["Compare", "Compared", "Comparing"],
  ["Save", "Saved", "Saving"],
  ["Make", "Made", "Making"],
  ["Take", "Took", "Taking"],
  ["Bring", "Brought", "Bringing"],
  ["Remove", "Removed", "Removing"],
  ["Prepare", "Prepared", "Preparing"],
  ["Fix", "Fixed", "Fixing"],
  ["Fetch", "Fetched", "Fetching"],
  ["Try", "Tried", "Trying"],
  ["Create", "Created", "Creating"],
  ["Install", "Installed", "Installing"],
  ["Verify", "Verified", "Verifying"],
  ["Delete", "Deleted", "Deleting"],
  ["Get", "Got", "Getting"],
  ["Register", "Registered", "Registering"],
  ["Submit", "Submitted", "Submitting"],
  ["Resolve", "Resolved", "Resolving"],
  ["Inspect", "Inspected", "Inspecting"],
  ["Tell", "Told", "Telling"],
] as const;

const BEFORE_A_SMALL_WORD = [
  ["List", "Listed", "Listing"],
  ["Record", "Recorded", "Recording"],
  ["Commit", "Committed", "Committing"],
  ["Update", "Updated", "Updating"],
  ["Push", "Pushed", "Pushing"],
  ["Build", "Built", "Building"],
  ["Test", "Tested", "Testing"],
  ["Watch", "Watched", "Watching"],
  ["Store", "Stored", "Storing"],
  ["Merge", "Merged", "Merging"],
  ["Measure", "Measured", "Measuring"],
  ["Open", "Opened", "Opening"],
  ["Move", "Moved", "Moving"],
  ["Print", "Printed", "Printing"],
  ["Count", "Counted", "Counting"],
  ["Mark", "Marked", "Marking"],
  ["Start", "Started", "Starting"],
  ["Search", "Searched", "Searching"],
  ["Post", "Posted", "Posting"],
  ["Copy", "Copied", "Copying"],
] as const;

const SMALL = ["the", "a", "an", "all", "every", "each", "both", "its", "this", "that", "these", "those", "whether", "what", "which", "how", "where", "one", "two", "three"];

const row = (about: string, state: CallFact["state"] = "done", kind: CallFact["kind"] = "command") => rowWords(joinCalls([call(kind, about, state)])[0] as CallRow).text;
const line = (about: string, kind: CallFact["kind"] = "command") => nowWords(call(kind, about, "running")).text;

test("each verb is put into the past in a row and into what goes on now in the last line", () => {
  for (const [written, past, now] of ALWAYS) {
    for (const rest of ["the import tests", "import tests", "Import tests 2 times"]) {
      assert.equal(row(`${written} ${rest}`), `${past} ${rest}`);
      assert.equal(line(`${written} ${rest}`), `${now} ${rest}`);
    }
  }
  assert.equal(VERBS.length, ALWAYS.length, "no verb the page knows is missing here");
});

test("a word that's often a noun is turned before each small word, and before no other", () => {
  for (const [written, past, now] of BEFORE_A_SMALL_WORD) {
    for (const small of SMALL) {
      assert.equal(row(`${written} ${small} results`), `${past} ${small} results`);
      assert.equal(line(`${written} ${small} results`), `${now} ${small} results`);
    }
    for (const kept of [`${written} results`, `${written} The results`, `${written} them all`]) {
      assert.equal(row(kept), kept);
      assert.equal(line(kept), kept);
    }
  }
  assert.equal(NOUNS_TOO.length, BEFORE_A_SMALL_WORD.length, "no word the page knows is missing here");
});

test("a description that could read wrong stays as it was written, byte for byte", () => {
  for (const kept of [
    // Another first word, another spelling, or no single space after it.
    "Drop the old  table ",
    "See if the tests pass",
    "Ran the import tests again",
    "run the import tests",
    "RUN the import tests",
    "Run",
    "Run ",
    "Run  the import tests",
    "Run: the import tests",
    "Run\tthe import tests",
    " Run the import tests",
    "Rerun the import tests",
    "",
    // What may be a second verb.
    "Check the log and list the files",
    "Check the log, list the files",
    "Check the log; list the files",
    "Check the log then list the files",
    "Check the log, then the files",
    "Check the log or list the files",
    "Check the log but skip the files",
    "Check the log and the files and list them",
    "Check the log\nand list the files",
    "Update the notes and élargir la marge",
    "Check the log. List the files",
    "Fetch the branch. Then list its files",
    "Check the log: list the files",
    "Run the tests & fix the lint",
    "Run the tests && push the branch",
    "Run the tests | sort the failures",
    "Run the tests - fix the lint",
    "Run the tests \u2013 fix the lint",
    "Run the tests \u2014 fix the lint",
    "Run the tests / fix the lint",
    "Run the tests (fix the lint)",
    "Run the tests\nfix the lint",
    "Run the tests -> fix the lint",
    "Run the tests --> fix the lint",
    "Run the tests -- fix the lint",
    "Run the tests\u2014fix the lint",
    "Run the tests \u2192 fix the lint",
    "Run the tests + fix the lint",
    "Run the tests [fix the lint]",
    "Run the tests\u2026 fix the lint",
    "Check the tests pass? Push the branch",
    "Run the tests! Push the branch",
    "Check the log, List the files",
    "Check the log; List the files",
    "Check the log and List the files",
    "Check the log, then List the files",
  ]) {
    assert.equal(row(kept), kept);
    assert.equal(line(kept), kept);
  }
});

test("a joining word before a small word, a name or a number holds nothing up", () => {
  for (const rest of ["the log and the files", "the log, the files or a folder", "the log and README.md", "the log; 2 files", "the android folder", "1,000 rows", "settings.tsx", "the log.", "the page at 10:30", "R&D notes", "the read-only files", "ui/src and the tests", "the log, README.md", "f(x)"]) {
    assert.equal(row(`Check ${rest}`), `Checked ${rest}`);
    assert.equal(line(`Check ${rest}`), `Checking ${rest}`);
  }
});

test("only a command that finished or failed is put into the past", () => {
  const written = "Run the import tests";
  assert.equal(row(written, "done"), "Ran the import tests");
  assert.equal(row(written, "failed"), "Ran the import tests");
  for (const state of ["running", "background", "denied", "stopped", "unknown"] as const) {
    assert.equal(row(written, state), written, state);
  }
});

test("a command that failed never says that it worked", () => {
  const either = ["Check", "Run", "Look", "Wait", "Compare", "Try", "Inspect", "Test", "Watch", "Search"];
  for (const [written, past] of [...ALWAYS, ...BEFORE_A_SMALL_WORD]) {
    const about = `${written} the import tests`;
    assert.equal(row(about, "failed"), either.includes(written) ? `${past} the import tests` : about);
    assert.equal(row(about, "done"), `${past} the import tests`);
  }
  assert.equal(row("Install the dependencies", "failed"), "Install the dependencies");
  assert.equal(row("Make sure the page builds", "failed"), "Make sure the page builds");
  assert.equal(row("Check the log and list the files", "failed"), "Check the log and list the files");
  for (const [about, past] of [
    ["Check out the release branch", "Checked out the release branch"],
    ["Check in the change", "Checked in the change"],
    ["Check off the last step", "Checked off the last step"],
    ["Check that the page builds", "Checked that the page builds"],
    ["Test that the page builds", "Tested that the page builds"]
  ] as const) {
    assert.equal(row(about, "failed"), about);
    assert.equal(row(about, "done"), past);
  }
  assert.equal(row("Check outdated packages", "failed"), "Checked outdated packages");
});

test("an agent's description and another tool's stay as written", () => {
  for (const kind of ["agent", "other", "read", "change"] as const) {
    assert.equal(row("Check the old format", "done", kind), "Check the old format", kind);
    assert.equal(line("Check the old format", kind), "Check the old format", kind);
  }
});
