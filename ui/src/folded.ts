import { createContext } from "react";

// Folded says that the session list is folded into the bar of icons, for what
// the main area shows only then. Frame gives it. It's false while the list is
// open, beside the main area or laid over it.
export const Folded = createContext(false);
