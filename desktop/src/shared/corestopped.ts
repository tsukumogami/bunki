// Why bunki-core isn't running, or what a quit is waiting for it to do, as
// data the main process hands the stopped-core page, and the words the page
// shows for it.
//
// Like toolcheck.ts, this file imports nothing, Node or DOM, and uses only
// erasable TypeScript syntax: the main process and the page bundle it, and
// the unit tests load it straight under plain Node.

/**
 * What happened to bunki-core.
 *
 * - `busy-port`: another program holds the port, so bunki-core couldn't listen.
 * - `finishing`: an earlier bunki-core is still waiting for niwa to clean up, so this one couldn't start.
 * - `start-failed`: it couldn't be started, or exited before printing its address.
 * - `start-timeout`: it printed nothing within the start limit and was killed.
 * - `exited`: it was running, the window showed its page, and it exited.
 * - `cleaning`: bunki is quitting, and niwa is still cleaning up a workspace it was making.
 */
export type CoreStopKind = "busy-port" | "finishing" | "start-failed" | "start-timeout" | "exited" | "cleaning";

export interface CoreStoppedReport {
  kind: CoreStopKind;
  /** The port bunki-core was told to listen on. */
  port: number;
  /** How long bunki-core had to print its address, in milliseconds. */
  startTimeoutMs: number;
  /** Its exit status, or null when it didn't exit with one. */
  exitCode: number | null;
  /** The signal that ended it, e.g. "SIGKILL", or null. */
  signal: string | null;
  /** The last non-empty line it wrote to its error output, or "". */
  lastErrorLine: string;
}

export interface CoreStoppedText {
  heading: string;
  /** Sentences shown in order, each as its own paragraph. */
  lines: string[];
  /** The last error line, shown as-is after the lines, or null when there was none. */
  errorLine: string | null;
  /** What to do next, shown last. */
  footer: string;
}

/** A limit in milliseconds as the page says it, e.g. "5 seconds". */
function seconds(ms: number): string {
  const n = ms / 1000;
  return n === 1 ? "1 second" : `${n} seconds`;
}

function howItEnded(report: CoreStoppedReport): string | null {
  if (report.exitCode !== null) {
    return `bunki-core exited with status ${report.exitCode}.`;
  }
  if (report.signal !== null) {
    return `bunki-core was ended by ${report.signal}.`;
  }
  return null;
}

/** Turns the report into the plain strings the stopped-core page shows. */
export function describeCoreStopped(report: CoreStoppedReport): CoreStoppedText {
  const errorLine = report.lastErrorLine === "" ? null : report.lastErrorLine;
  const lines: string[] = [];
  let heading: string;
  switch (report.kind) {
    case "busy-port":
      heading = `Port ${report.port} is busy`;
      lines.push(
        `bunki-core couldn't start because another program is already listening on 127.0.0.1 port ${report.port}.`,
      );
      return { heading, lines, errorLine, footer: "Close that program, then open bunki again." };
    case "cleaning":
      return {
        heading: "Waiting for niwa to clean up",
        lines: ["niwa was still working on a workspace when you quit, so bunki is giving it a few seconds to stop and clean up."],
        errorLine: null,
        footer: "bunki closes by itself when niwa is done. You can open it again after that.",
      };
    case "finishing":
      return {
        heading: "bunki is still cleaning up",
        lines: ["niwa was still working on a workspace when bunki closed, and it's still cleaning up. That can take a few seconds."],
        errorLine: null,
        footer: "Close this window, then open bunki again in a few seconds.",
      };
    case "start-failed":
      heading = "bunki-core didn't start";
      break;
    case "start-timeout":
      heading = "bunki-core didn't start";
      lines.push(`It printed nothing within ${seconds(report.startTimeoutMs)}, so bunki stopped it.`);
      break;
    case "exited":
      heading = "bunki-core stopped";
      lines.push("It stopped while bunki was showing its page.");
      break;
  }
  const ended = howItEnded(report);
  if (ended !== null) {
    lines.push(ended);
  }
  lines.push(errorLine === null ? "It wrote nothing to its error output." : "The last thing it wrote to its error output:");
  return { heading, lines, errorLine, footer: "Close this window and open bunki again to retry." };
}
