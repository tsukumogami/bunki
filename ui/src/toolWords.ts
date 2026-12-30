// KNOWN is what a tool of the harness wants to do, in words: does goes after
// "Asks permission to", and doing after "Allowed" and "Denied". The text beside
// them says with what: the command, the file, the address.
const KNOWN = new Map([
  ["Bash", { does: "run a command", doing: "a command" }],
  ["PowerShell", { does: "run a command", doing: "a command" }],
  ["Read", { does: "read a file", doing: "reading a file" }],
  ["Write", { does: "write a file", doing: "writing a file" }],
  ["Edit", { does: "change a file", doing: "changing a file" }],
  ["MultiEdit", { does: "change a file", doing: "changing a file" }],
  ["NotebookEdit", { does: "change a notebook", doing: "changing a notebook" }],
  ["Grep", { does: "search in files", doing: "searching in files" }],
  ["Glob", { does: "find files", doing: "finding files" }],
  ["WebFetch", { does: "open a web page", doing: "opening a web page" }],
  ["WebSearch", { does: "search the web", doing: "searching the web" }],
]);

// spaced puts a name written as one word, with capitals or underscores, into
// words: "create_event" and "createEvent" read "create event".
function spaced(name: string): string {
  return name
    .replace(/([a-z0-9])([A-Z])/g, "$1 $2")
    .replace(/[_-]+/g, " ")
    .trim()
    .toLowerCase();
}

// readable is a tool's name for a person. An MCP server's tool comes as
// mcp__calendar__create_event and reads "create event (calendar)". A name that
// comes out empty stays as it is.
export function readable(tool: string): string {
  const [, server = "", name = ""] = /^mcp__(.+?)__(.+)$/.exec(tool) ?? [];
  if (spaced(server) !== "" && spaced(name) !== "") {
    return `${spaced(name)} (${spaced(server)})`;
  }
  const words = spaced(tool);
  return words === "" ? tool : words;
}

// AskWords is the sentence over a permission request. name is set for a tool
// bunki has no words for: the sentence ends with it, and the tool's own name has
// to be at hand beside it.
export interface AskWords {
  words: string;
  name?: string;
}

export function askWords(tool: string): AskWords {
  const known = KNOWN.get(tool);
  if (known !== undefined) {
    return { words: `Asks permission to ${known.does}:` };
  }
  return { words: "Asks permission to use", name: readable(tool) };
}

// ASKS_PERMISSION is asksPermission's sentence when it can't say what for.
export const ASKS_PERMISSION = "Asks for permission.";

// asksPermission is the card's sentence for a place that shows nothing of the
// request beside it. The name of a tool bunki has no words for isn't shown there:
// it can be long, and only the card has the rest of the request to explain it.
export function asksPermission(tool: string | undefined): string {
  const known = tool === undefined ? undefined : KNOWN.get(tool);
  return known === undefined ? ASKS_PERMISSION : `Asks permission to ${known.does}.`;
}

// EndedWords names a request that ended, in the card's words: doing is what was
// allowed or denied, "a command", and request the request itself, "request to run
// a command".
export interface EndedWords {
  doing: string;
  request: string;
}

export function endedWords(tool: string): EndedWords {
  // A call without a tool's name is refused, and still has its line.
  if (tool === "") {
    return { doing: "the request", request: "request" };
  }
  const known = KNOWN.get(tool);
  if (known !== undefined) {
    return { doing: known.doing, request: `request to ${known.does}` };
  }
  const name = readable(tool);
  return { doing: name, request: `request to use ${name}` };
}
