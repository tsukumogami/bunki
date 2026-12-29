import { createContext } from "react";

// What a part of the page can ask of the pane, and know of it, without the views
// between them passing it on. Frame.tsx gives both.

// OpenPane shows a tab of the pane, and opens the pane when it's folded. from is
// what the person pressed for it: when the pane has to take the conversation's
// place, the focus goes back there as the conversation does.
export const OpenPane = createContext<(tab: string, from: HTMLElement | null) => void>(() => {});

// Covered says that the pane lies over what's drawn here, so nobody sees it.
export const Covered = createContext(false);
