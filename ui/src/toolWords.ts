// KNOWN is what a tool of the harness wants to do, in words. The card's text
// under it says with what: the command, the file, the address.
const KNOWN = new Map([
  ["Bash", "run a command"],
  ["PowerShell", "run a command"],
  ["Read", "read a file"],
  ["Write", "write a file"],
  ["Edit", "change a file"],
  ["MultiEdit", "change a file"],
  ["NotebookEdit", "change a notebook"],
  ["WebFetch", "open a web page"],
  ["WebSearch", "search the web"],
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
  const does = KNOWN.get(tool);
  if (does !== undefined) {
    return { words: `Asks permission to ${does}:` };
  }
  return { words: "Asks permission to use", name: readable(tool) };
}
