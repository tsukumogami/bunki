// The tool-check page's one script. The main process passes the report as
// JSON in the query string; everything from it is set as text, never as
// HTML, so a path or version can't become markup. Commands and install
// addresses are text to select and copy: this page runs nothing and
// navigates nowhere. "Check again" asks the main process for a new report
// (preload/setup.ts) and draws the page again from it; when nothing is wrong
// any more the main process opens bunki's windows and closes this one.
import { BRIDGE_NAME } from "../shared/channels.ts";
import { CHECK_AGAIN, describeToolCheck, needsToolCheck, type ToolCheckReport, type ToolCheckRow } from "../shared/toolcheck.ts";

/** The preload's one function, or undefined on a page opened without it. */
function recheck(): (() => Promise<ToolCheckReport>) | undefined {
  const bridge = (window as unknown as Record<string, unknown>)[BRIDGE_NAME] as { recheck?: () => Promise<ToolCheckReport> } | undefined;
  return bridge?.recheck;
}

function el<K extends keyof HTMLElementTagNameMap>(tag: K, text?: string, className?: string): HTMLElementTagNameMap[K] {
  const node = document.createElement(tag);
  if (text !== undefined) {
    node.textContent = text;
  }
  if (className !== undefined) {
    node.className = className;
  }
  return node;
}

/** The "Check again" button and, under it, the line saying how a check is going. */
function checkAgain(main: HTMLElement): HTMLElement[] {
  const ask = recheck();
  if (ask === undefined) {
    return [];
  }
  const button = el("button", CHECK_AGAIN, "check-again");
  button.type = "button";
  const said = el("p", "", "check-said");
  said.setAttribute("role", "status");
  button.addEventListener("click", () => {
    button.disabled = true;
    said.textContent = "Checking...";
    ask().then(
      (report) => {
        if (!needsToolCheck(report)) {
          said.textContent = "Everything is in order. Starting bunki...";
          return;
        }
        render(main, report);
        const drawn = main.querySelector(".check-said");
        if (drawn !== null) {
          drawn.textContent = "Checked again. What's listed above still needs fixing.";
        }
        main.querySelector<HTMLButtonElement>(".check-again")?.focus();
      },
      () => {
        button.disabled = false;
        said.textContent = "The check failed. Press Check again to retry.";
      },
    );
  });
  return [button, said];
}

/** Draws the whole page from report, in place of what it showed. */
function render(main: HTMLElement, report: ToolCheckReport): void {
  const text = describeToolCheck(report);
  main.replaceChildren(el("h1", text.heading));
  if (text.shellNote !== null) {
    main.append(el("p", text.shellNote, "shell-note"));
  }
  if (text.plugin !== null) {
    // The commands are text in a <pre>, to select and copy; nothing runs them.
    const section = el("section", undefined, "plugin");
    section.append(el("p", text.plugin.note), el("pre", text.plugin.commands.join("\n"), "commands"), el("p", text.plugin.after));
    main.append(section);
  }
  if (text.signIn !== null) {
    const section = el("section", undefined, "sign-in");
    section.append(el("p", text.signIn.note), el("pre", text.signIn.command, "commands"));
    main.append(section);
  }
  if (text.rows.length > 0) {
    main.append(toolTable(text.rows));
    for (const row of text.rows) {
      const section = el("section", undefined, "tool-fix");
      section.append(el("p", row.fixNote), el("pre", row.fix, "commands"));
      main.append(section);
    }
  }
  main.append(el("p", text.closing), ...checkAgain(main));
}

function toolTable(rows: ToolCheckRow[]): HTMLElement {
  const table = el("table");
  const head = el("tr");
  for (const label of ["Tool", "Problem", "Found", "Version", "Needed", "Install from"]) {
    head.append(el("th", label));
  }
  const thead = el("thead");
  thead.append(head);
  table.append(thead);
  const body = el("tbody");
  for (const row of rows) {
    const tr = el("tr");
    tr.append(
      el("td", row.name),
      el("td", row.problem),
      el("td", row.found, "path"),
      el("td", row.version),
      el("td", row.needed),
      el("td", row.install, "install"),
    );
    body.append(tr);
  }
  table.append(body);
  return table;
}

const main = document.querySelector("main");
if (main !== null) {
  try {
    const raw = new URLSearchParams(location.search).get("report");
    render(main, JSON.parse(raw ?? "") as ToolCheckReport);
  } catch {
    main.replaceChildren(el("h1", "bunki couldn't check its tools"));
  }
}
