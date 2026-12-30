import { createContext } from "react";

// OpenPane shows a tab of the pane, and opens the pane when it's folded. from is
// what the person pressed for it: when the pane has to take the conversation's
// place, the focus goes back there as the conversation does. Frame.tsx gives it,
// so the views between needn't pass it on.
export const OpenPane = createContext<(tab: string, from: HTMLElement | null) => void>(() => {});
