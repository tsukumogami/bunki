// The tool-check page's one script. The main process passes the report as
// JSON in the query string; everything from it is set as text, never as
// HTML, so a path or version can't become markup. Install addresses are text
// too: this page navigates nowhere.
import { describeToolCheck, type ToolCheckReport } from "../shared/toolcheck.ts";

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

function render(main: HTMLElement, report: ToolCheckReport): void {
  const text = describeToolCheck(report);
  main.append(el("h1", text.heading));
  if (text.shellNote !== null) {
    main.append(el("p", text.shellNote, "shell-note"));
  }
  if (text.plugin !== null) {
    // The commands are text in a <pre>, to select and copy; nothing runs them.
    const section = el("section", undefined, "plugin");
    section.append(el("p", text.plugin.note), el("pre", text.plugin.commands.join("\n"), "commands"), el("p", text.plugin.after));
    main.append(section);
  }
  if (text.rows.length === 0) {
    return;
  }
  const table = el("table");
  const head = el("tr");
  for (const label of ["Tool", "Problem", "Found", "Version", "Needed", "Install from"]) {
    head.append(el("th", label));
  }
  const thead = el("thead");
  thead.append(head);
  table.append(thead);
  const body = el("tbody");
  for (const row of text.rows) {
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
  main.append(table, el("p", "Fix the tools above, then open bunki again."));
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
