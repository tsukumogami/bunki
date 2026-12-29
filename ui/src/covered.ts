import { createContext } from "react";

// Covered says that the list lies over the main area (Frame.tsx), so nothing in
// it can be reached. The header's menu closes then; the question before a removal
// stays, and Escape answers it once the list is put away.
export const Covered = createContext(false);
