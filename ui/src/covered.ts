import { createContext } from "react";

// Covered says that the list lies over the main area or the pane has its place
// (Frame.tsx), so nothing in it can be reached. The header's menu closes then; the
// question before a removal stays, and Escape answers it once the main area is back.
export const Covered = createContext(false);
