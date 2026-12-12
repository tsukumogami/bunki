// The stopped-core page's one script. The main process passes the report as
// JSON in the query string; everything from it is set as text, never as
// HTML, so bunki-core's error output can't become markup.
import { describeCoreStopped, type CoreStoppedReport } from "../shared/corestopped.ts";

function el<K extends keyof HTMLElementTagNameMap>(tag: K, text: string, className?: string): HTMLElementTagNameMap[K] {
  const node = document.createElement(tag);
  node.textContent = text;
  if (className !== undefined) {
    node.className = className;
  }
  return node;
}

function render(main: HTMLElement, report: CoreStoppedReport): void {
  const text = describeCoreStopped(report);
  main.append(el("h1", text.heading));
  for (const line of text.lines) {
    main.append(el("p", line));
  }
  if (text.errorLine !== null) {
    main.append(el("pre", text.errorLine, "error-line"));
  }
  main.append(el("p", text.footer));
}

const main = document.querySelector("main");
if (main !== null) {
  try {
    const raw = new URLSearchParams(location.search).get("report");
    render(main, JSON.parse(raw ?? "") as CoreStoppedReport);
  } catch {
    main.replaceChildren(el("h1", "bunki-core isn't running"));
  }
}
