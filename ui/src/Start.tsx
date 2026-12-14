import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { startSession, withCredential, type CredentialStore, type Fetch, type StartResult } from "./api";
import { App } from "./App";
import type { RailViewStore } from "./railView";

// The page's sentences for when it has no working credential.
export const OPEN_THE_LINK = "Open the link bunki printed when it started.";
export const LINK_USED =
  "This link was already used, perhaps by someone else. Restarting bunki prints a new one.";
export const NOT_RESPONDING = "bunki isn't responding.";

interface Props {
  fetchFn: Fetch;
  store: CredentialStore;
  // code is the start code taken from the address's fragment, or null.
  code: string | null;
  // viewStore keeps the rail's Tree or Flat choice; it's handed to the page
  // as it is.
  viewStore?: RailViewStore | undefined;
}

type State = { kind: "starting" } | StartResult | { ok: false; reason: "refused" };

// Start gets the page its credential, then shows the page. It exchanges the
// start code once per load, however often React runs its effects.
export function Start({ fetchFn, store, code, viewStore }: Props) {
  const [state, setState] = useState<State>({ kind: "starting" });
  const started = useRef(false);

  useEffect(() => {
    if (started.current) {
      return;
    }
    started.current = true;
    void startSession(fetchFn, store, code).then(setState);
  }, [fetchFn, store, code]);

  const refused = useCallback(() => {
    store.clear();
    setState({ ok: false, reason: "refused" });
  }, [store]);

  const credential = "ok" in state && state.ok ? state.credential : null;
  const authed = useMemo(() => (credential === null ? null : withCredential(fetchFn, credential)), [fetchFn, credential]);

  if (authed !== null) {
    return <App fetchFn={authed} onRefused={refused} viewStore={viewStore} />;
  }
  if ("kind" in state || state.ok) {
    return <p className="notice start">Starting...</p>;
  }
  switch (state.reason) {
    case "no-link":
    case "refused":
      return <p className="notice start">{OPEN_THE_LINK}</p>;
    case "link-used":
      return <p className="notice start">{LINK_USED}</p>;
    case "failed":
      return <p className="notice start">{NOT_RESPONDING}</p>;
  }
}
