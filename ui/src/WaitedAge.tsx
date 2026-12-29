import type { Waited } from "./waits";

// WaitedAge is how long something has waited, "4 min". A screen reader hears it
// in full, "4 minutes", where the two differ.
export function WaitedAge({ waited, className, title }: { waited: Waited; className: string; title?: string | undefined }) {
  if (waited.short === waited.full) {
    return (
      <span className={className} title={title}>
        {waited.short}
      </span>
    );
  }
  return (
    <>
      <span className={className} title={title} aria-hidden="true">
        {waited.short}
      </span>
      <span className="only-heard">{waited.full}</span>
    </>
  );
}
