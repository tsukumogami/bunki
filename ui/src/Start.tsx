import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { startSession, withCredential, type CredentialStore, type Fetch, type StartResult } from "./api";
import { App } from "./App";
import type { FrameStorage } from "./Frame";
import type { Bridge } from "./notify";
import type { PresenceHost } from "./presence";
import type { RailViewStore } from "./railView";
import type { LaterCodes } from "./startLink";
import type { WindowWorkspace } from "./windowWorkspace";

// How often a page with no working credential looks for one another window
// of the app stored, in milliseconds.
export const CREDENTIAL_WAIT_MS = 500;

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
  // laterCodes tells of start codes that reach the address of a page already
  // open: the start link opened again in the same tab.
  laterCodes?: LaterCodes | undefined;
  // viewStore keeps the rail's Tree or Flat choice; it's handed to the page
  // as it is.
  viewStore?: RailViewStore | undefined;
  // frameStorage keeps the list's fold and width, handed to the page as it
  // is.
  frameStorage?: FrameStorage | undefined;
  // workspace is the window's workspace, handed to the page as it is.
  workspace?: WindowWorkspace | undefined;
  // bridge is the desktop app's channel to its main process, handed to the
  // page as it is.
  bridge?: Bridge | undefined;
  // presence is what the page's presence tracker reads, handed to the page
  // as it is.
  presence?: PresenceHost | undefined;
}

type State = { kind: "starting" } | StartResult | { ok: false; reason: "refused" };

// Start gets the page its credential, then shows the page. It exchanges the
// start code once per load, however often React runs its effects, and each
// later one once as it comes.
export function Start({ fetchFn, store, code, laterCodes, viewStore, frameStorage, workspace, bridge, presence }: Props) {
  const [state, setState] = useState<State>({ kind: "starting" });
  const started = useRef(false);
  // Every credential the core refused this page. bunki-core makes a new one
  // at each start, so none of these is ever taken again, and the wait for
  // another window's skips them all, whichever the storage shows.
  const turnedDown = useRef<Set<string>>(new Set());

  // A start that brings nothing never takes a working credential away. Two can
  // be under way at once, when a second link is opened during the first one's
  // exchange, and the one that fails may end last.
  const start = useCallback(
    async (startCode: string | null) => {
      const result = await startSession(fetchFn, store, startCode);
      if (!result.ok && result.turnedDown !== undefined) {
        turnedDown.current.add(result.turnedDown);
      }
      setState((now) => (!result.ok && "ok" in now && now.ok ? now : result));
    },
    [fetchFn, store],
  );
  useEffect(() => {
    if (started.current) {
      return;
    }
    started.current = true;
    void start(code);
  }, [start, code]);
  useEffect(() => laterCodes?.((later) => void start(later)), [laterCodes, start]);

  const credential = "ok" in state && state.ok ? state.credential : null;

  // A refused credential stays in the storage. Another window of the app may
  // be storing this start's at that very moment, and nothing makes a look and
  // a removal one step, so removing the old one could take the new one along.
  // Left there it opens nothing, and the next start's link writes over it.
  //
  // A refusal can come after the page took a newer credential, and then it
  // changes nothing. Each credential has its own refused and, by its key, its
  // own App, so even a caller that looks up its latest onRefused calls the one
  // of the credential it asked with.
  const refused = useCallback(() => {
    if (credential === null) {
      return;
    }
    turnedDown.current.add(credential);
    setState((now) => ("ok" in now && now.ok && now.credential === credential ? { ok: false, reason: "refused" } : now));
  }, [credential]);

  // With no working credential, whatever the reason, the page takes the first
  // one another window stores that it wasn't refused with. The app opens several
  // windows at a start, and only one gets the link. In a browser the link may
  // have been spent in another tab, or have got no answer in this one.
  const waiting = !("kind" in state) && !state.ok;
  useEffect(() => {
    if (!waiting) {
      return;
    }
    const look = () => {
      const stored = store.get();
      if (stored !== null && !turnedDown.current.has(stored)) {
        setState({ ok: true, credential: stored });
      }
    };
    look();
    const timer = setInterval(look, CREDENTIAL_WAIT_MS);
    return () => clearInterval(timer);
  }, [waiting, store]);
  const authed = useMemo(() => (credential === null ? null : withCredential(fetchFn, credential)), [fetchFn, credential]);

  if (authed !== null) {
    // The window holding the start code opened right after the app's own
    // check. Any other window's page asks for a new one, since it usually
    // opens later. The windows reopened at launch ask too; the app answers
    // them all from one check, its own when that finished moments ago.
    return (
      <App
        key={credential}
        fetchFn={authed}
        onRefused={refused}
        viewStore={viewStore}
        frameStorage={frameStorage}
        workspace={workspace}
        bridge={bridge}
        presence={presence}
        checkOnOpen={code === null}
      />
    );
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
