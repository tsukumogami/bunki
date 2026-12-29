import { createContext } from "react";

// Covered says that the list lies over the main area (Frame.tsx), so nothing in
// it can be reached. What was open there closes, like the header's menu.
export const Covered = createContext(false);
