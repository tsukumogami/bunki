import { createContext, useContext, useSyncExternalStore } from "react";
import type { AgentsShown } from "./agentsShown";

// RowMarks is there for the rows of a session's own conversation (OpensRows in
// openOutput.tsx). An agent's conversation in the pane has none.
export const RowMarks = createContext<{ shown: AgentsShown; session: string } | null>(null);

const watchNothing = () => () => {};

// useRowMark says whether a row is drawn as the open one. In a session's
// conversation that's the row the person opened last and no other, and none while the
// pane is folded. open says that the row's text is the Output tab's, and agent is the
// agent a press on the row opens. Only a row whose mark changes is drawn again.
export function useRowMark(open: boolean, agent?: string): boolean {
  const marks = useContext(RowMarks);
  const get = () => (marks === null ? open : agent === undefined ? open && marks.shown.isLast(marks.session, "row") : marks.shown.isLast(marks.session, { agent }));
  return useSyncExternalStore(marks?.shown.watch ?? watchNothing, get, get);
}
