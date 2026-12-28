import { takeCode } from "./api";

// AddressWindow is what the start link needs of the browser's window.
export type AddressWindow = Pick<Window, "addEventListener" | "removeEventListener"> & {
  readonly location: Pick<Location, "hash" | "pathname" | "search">;
  readonly history: Pick<History, "replaceState">;
};

// takeAddressCode takes the start code out of the address: the printed link
// carries it in the fragment, and nowhere else. The fragment is stripped at
// once, before the code is used, so it isn't left in the history, a bookmark
// or a copied address.
export function takeAddressCode(win: AddressWindow): string | null {
  const hash = win.location.hash;
  if (hash !== "") {
    win.history.replaceState(null, "", win.location.pathname + win.location.search);
  }
  return takeCode(hash);
}

// LaterCodes calls opened with each start code that reaches the page after it
// loaded, until the function it returns is called.
export type LaterCodes = (opened: (code: string) => void) => () => void;

// addressCodes watches the address for start links. One opened in a tab that
// already shows bunki changes only the fragment, so the browser doesn't load
// the page again and this is all the page hears of it.
export function addressCodes(win: AddressWindow): LaterCodes {
  return (opened) => {
    const changed = () => {
      const code = takeAddressCode(win);
      if (code !== null) {
        opened(code);
      }
    };
    win.addEventListener("hashchange", changed);
    return () => win.removeEventListener("hashchange", changed);
  };
}
