import { createContext } from "react";

// Covered says that the list lies over the main area or the pane has its place
// (Frame.tsx), so nothing in it can be reached. The header's menu closes then; the
// question before a removal stays, and while it's still asking it takes no Escape until
// the main area is back. Once the session is being removed it takes Escape there too.
export const Covered = createContext(false);

// MenuOpen says that a menu of the title bar is open. It lies over the main area
// too, and the question before a removal leaves the Escape that closes it to it.
export const MenuOpen = createContext(false);
