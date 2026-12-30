// A command's own description mostly begins with a verb, as in "Run the import
// tests". The first word is turned into "Ran" once the command ended, and into
// "Running" while it's at work, but only for the verbs listed here, each form
// written out. Anything that could read wrong stays as it was written.

type Verb = readonly [written: string, past: string, now: string];

// VERBS are turned whatever follows them.
export const VERBS: readonly Verb[] = [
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
];

// NOUNS_TOO are often nouns, as in "Test results", so they're turned only before
// one of SMALL.
export const NOUNS_TOO: readonly Verb[] = [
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
];

// TRUE_IF_FAILED are the verbs whose past form is true of a command that failed as
// well: "Ran the import tests" is, and "Installed the dependencies" isn't.
const TRUE_IF_FAILED = new Set(["Check", "Run", "Look", "Wait", "Compare", "Try", "Inspect", "Test", "Watch", "Search"]);

// CLAIMS finds a failed command's description where one of those would still say that
// it worked: "Checked out the branch", "Checked in the change", "Tested that it builds".
const CLAIMS = /^(?:Check (?:out|in|off)|[A-Z][a-z]+ that)\b/;

const SMALL = new Set("the a an all every each both its this that these those whether what which how where one two three".split(" "));

const plain = new Map(VERBS.map((verb) => [verb[0], verb]));
const nounsToo = new Map(NOUNS_TOO.map((verb) => [verb[0], verb]));

// NEXT finds what comes after a comma, a semicolon or a joining word.
const NEXT = /(?:[,;]\s*|\b(?:and|then|or|but)\s+)(\p{L}[\p{L}'-]*)/gu;

// mayBeVerb says that a word NEXT found may be a second verb, which would be left
// behind: "Checked the log and list the files". One in lower case may, unless it's
// one of SMALL. A capital mostly begins a name, as in "the log and README.md", so
// there only a listed verb does.
const mayBeVerb = (word: string) => (/^\p{Ll}/u.test(word) ? !SMALL.has(word) : plain.has(word) || nounsToo.has(word));

// GOES_ON finds a second sentence or command, whatever it begins with: more words
// after a stop, a colon, a "&" or a bar with a space, after a dash, an arrow, a "+"
// or a slash between spaces, after a long dash or an arrow sign, in brackets, or on a
// new line. A stop within a word, as in a file's name, isn't one.
const GOES_ON = /[.:&|?!\u2026]\s+\S|\s(?:-{1,3}|[\u2013/+]|[-=]+>)\s|\s[([]|[\u2014\u2192]|\n/;

// turned gives a command's description with its first word in the past, or as
// what goes on now. For a command that failed, a past form that would say it worked
// isn't used.
export function turned(about: string, to: "past" | "failed" | "now"): string {
  const [, word = "", rest = ""] = /^([A-Z][a-z]+) (\S.*)$/s.exec(about) ?? [];
  const verb = plain.get(word) ?? (SMALL.has(/^\S+/.exec(rest)?.[0] ?? "") ? nounsToo.get(word) : undefined);
  if (to === "failed" && (!TRUE_IF_FAILED.has(word) || CLAIMS.test(about))) {
    return about;
  }
  if (verb === undefined || GOES_ON.test(rest) || [...rest.matchAll(NEXT)].some(([, next = ""]) => mayBeVerb(next))) {
    return about;
  }
  return `${verb[to === "now" ? 2 : 1]} ${rest}`;
}
