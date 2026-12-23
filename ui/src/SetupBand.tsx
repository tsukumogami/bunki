import type { SetupItem, Workspaces } from "./types";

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

// SetupBand runs across the page under the top bar, over the rail and the
// main area alike, whichever view shows: one entry per setup item, its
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
export function SetupBand({ items }: { items: SetupItem[] }) {
  if (items.length === 0) {
    return null;
  }
  return (
    <section className="setup-band" role="status" aria-label={SETUP_LABEL}>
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
    </section>
  );
}
