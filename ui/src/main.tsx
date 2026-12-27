import "./planted-page-that-does-not-build";
import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import { storedCredentials, takeCode } from "./api";
import { windowBridge } from "./notify";
import { browserHost } from "./presence";
import { storedRailView } from "./railView";
import { Start } from "./Start";
import "./styles.css";
import { addressWorkspace } from "./windowWorkspace";

const root = document.getElementById("root");
if (root === null) {
  throw new Error("the page has no #root element");
}

// The start code travels only in the printed address's fragment. It's taken
// once and stripped from the address bar at once, so it isn't left in the
// history, a bookmark or a copied address.
const code = takeCode(window.location.hash);
if (window.location.hash !== "") {
  window.history.replaceState(null, "", window.location.pathname + window.location.search);
}

createRoot(root).render(
  <StrictMode>
    <Start
      fetchFn={(input, init) => window.fetch(input, init)}
      store={storedCredentials(window.localStorage)}
      code={code}
      viewStore={storedRailView(window.localStorage)}
      workspace={addressWorkspace(window)}
      bridge={windowBridge(window)}
      presence={browserHost(window)}
    />
  </StrictMode>,
);
