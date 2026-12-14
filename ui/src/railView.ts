// RailView is how the rail lists sessions below the band: as a tree per
// workspace, or as one flat run.
export type RailView = "tree" | "flat";

// RailViewStore keeps the person's choice across loads.
export interface RailViewStore {
  get(): RailView;
  set(view: RailView): void;
}

export const RAIL_VIEW_KEY = "bunki.rail.view";

// storedRailView keeps the choice in storage, such as localStorage, under a
// key of its own. Only the exact value "flat" reads as Flat: nothing stored,
// any other value and storage that throws all read as Tree, the first
// launch's view. A write that throws is dropped, so the choice still holds
// for this load.
export function storedRailView(storage: Pick<Storage, "getItem" | "setItem">): RailViewStore {
  return {
    get() {
      try {
        return storage.getItem(RAIL_VIEW_KEY) === "flat" ? "flat" : "tree";
      } catch {
        return "tree";
      }
    },
    set(view) {
      try {
        storage.setItem(RAIL_VIEW_KEY, view);
      } catch {
        // The view still changes; the next load opens on Tree.
      }
    },
  };
}
