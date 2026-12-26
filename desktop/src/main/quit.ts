// Quitting: the app holds a quit back until bunki-core has stopped.
//
// This module imports nothing from electron and uses only erasable
// TypeScript syntax, so `npm test` runs it under plain Node.
import type { CoreStoppedReport } from "../shared/corestopped.ts";
import type { RunningCore } from "./core.ts";

/** How long niwa may take to clean up before a window says what bunki waits for, so a quick one flashes none. */
export const CLEANING_WINDOW_MS = 500;

export interface Quit {
  /**
   * Answers one will-quit. The first, with a bunki-core running, starts its
   * stop. That one and every later one is held back until the stop has ended,
   * whether or not bunki-core has said by then that it waits for niwa, so a
   * second quit can't end the app early. The app is then quit once more, and
   * that quit goes through. The stop has limits of its own (stop in core.ts).
   */
  willQuit(event: { preventDefault(): void }, core: Pick<RunningCore, "stop"> | null): void;
  /** Opens the window that says bunki waits for niwa to clean up. It does nothing while no quit waits for that. */
  showCleaning(): void;
}

/** openCleaning opens the window that says what the quit waits for; quitApp quits the app. */
export function holdQuits(openCleaning: (report: CoreStoppedReport) => void, quitApp: () => void): Quit {
  let state: "running" | "stopping" | "stopped" = "running";
  let show: (() => void) | null = null;
  return {
    willQuit(event, core) {
      if (state === "stopping") {
        event.preventDefault();
        return;
      }
      if (state === "stopped" || core === null) {
        return;
      }
      event.preventDefault();
      state = "stopping";
      let opening: ReturnType<typeof setTimeout> | undefined;
      const onCleaning = (report: CoreStoppedReport): void => {
        // The workspace windows have closed by now.
        show = () => {
          clearTimeout(opening);
          openCleaning(report);
        };
        opening = setTimeout(show, CLEANING_WINDOW_MS);
      };
      void core.stop(onCleaning).finally(() => {
        clearTimeout(opening);
        show = null;
        state = "stopped";
        quitApp();
      });
    },
    showCleaning() {
      show?.();
    },
  };
}
