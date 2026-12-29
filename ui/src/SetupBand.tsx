import { useEffect, useRef, useState } from "react";
import { clock } from "./times";
import type { SetupItem, Workspaces } from "./types";

// CHECK_AGAIN is the button that has the desktop app check the setup again.
// The tool-check page has the same words in desktop/src/shared/toolcheck.ts,
// whose sentences name this button by them.
export const CHECK_AGAIN = "Check again";

// CHECK_UNFINISHED is what the band says after a press that brought no new
// answer: the check failed, or the page couldn't read its result.
export const CHECK_UNFINISHED = "bunki couldn't get a new answer. Press Check again to retry.";

// checkedSentence says when a check that Check again asked for was over, and
// whether it found what the band already said: without it, the same answer
// looks like a press that did nothing.
export function checkedSentence(at: string, same: boolean): string {
  return `Checked at ${at}. ${same ? "The answer is the same as before." : "The answer has changed."}`;
}

// SETUP_LABEL names the band for assistive technology.
export const SETUP_LABEL = "Setup";

// setupItems is the setup list of the latest workspaces document: empty
// until one is read, when the read failed, and for a core that sends none.
export function setupItems(doc: Workspaces | "failed" | null): SetupItem[] {
  return doc === null || doc === "failed" ? [] : (doc.setup ?? []);
}

// startsWithheld says whether the page offers no way to start a session:
// while any setup item is failing, since the core refuses every start then.
// An item that can't be told withholds nothing.
export function startsWithheld(doc: Workspaces | "failed" | null): boolean {
  return setupItems(doc).some((item) => item.state === "failing");
}

// SetupBand runs over the main area under the top bar, whichever view shows
// and whether the list is open or folded: one entry per setup item, its
// sentence and then each line of its fix in a block of its own, which can be
// selected and copied. It draws nothing while the list is empty.
//
// The sentences and the fix lines come from outside the page, so they're
// drawn as text children only, which React escapes: a tag in one shows as
// its characters.
//
// It's a standing state rather than news, so it's a status and not an alert,
// as a workspace that isn't finished is in the form. It isn't the rail's
// band (Band.tsx), which holds what waits on the person and takes the gold;
// this one has no gold and no danger colour.
//
// onCheckAgain asks the desktop app for a new check and settles once the
// page has read the result, with the items it found, or null when there's no
// new answer. A page without the app has none, and the band then has no
// button.
//
// covered says that the session list lies over the band, which then takes no
// focus.
export function SetupBand({ items, covered = false, onCheckAgain }: { items: SetupItem[]; covered?: boolean; onCheckAgain?: (() => Promise<SetupItem[] | null>) | undefined }) {
  const [checking, setChecking] = useState(false);
  // checked is the sentence the last press ended with, written once: a later
  // read that changes the items doesn't change what that check found. Null
  // before one, and while one runs.
  const [checked, setChecked] = useState<string | null>(null);
  const mounted = useRef(true);
  useEffect(() => {
    mounted.current = true;
    return () => {
      mounted.current = false;
    };
  }, []);
  // A band that has gone and comes back says nothing of a check before that.
  useEffect(() => {
    if (items.length === 0 && checked !== null) {
      setChecked(null);
    }
  }, [items.length, checked]);
  if (items.length === 0) {
    return null;
  }
  return (
    <section className="setup-band" role="status" aria-label={SETUP_LABEL} inert={covered}>
      <ul className="setup-items">
        {items.map((item, i) => (
          // The index keeps two items that came with one id apart.
          <li key={`${i}:${item.id}`} className={`setup-item setup-${item.state}`} data-setup={item.id}>
            <p className="setup-sentence">{item.sentence}</p>
            {item.fix.map((line, n) => (
              <code key={n} className="setup-fix">
                {line}
              </code>
            ))}
          </li>
        ))}
      </ul>
      {onCheckAgain !== undefined && (
        <button
          type="button"
          className="setup-check"
          disabled={checking}
          onClick={() => {
            setChecking(true);
            setChecked(null);
            void onCheckAgain().then((found) => {
              if (mounted.current) {
                setChecking(false);
                setChecked(
                  found === null
                    ? CHECK_UNFINISHED
                    : checkedSentence(clock(Date.now()), JSON.stringify(found) === JSON.stringify(items)),
                );
              }
            });
          }}
        >
          {checking ? "Checking..." : CHECK_AGAIN}
        </button>
      )}
      {checked !== null && <span className="setup-checked">{checked}</span>}
    </section>
  );
}
