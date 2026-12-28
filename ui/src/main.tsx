import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import { storedCredentials } from "./api";
import { windowBridge } from "./notify";
import { browserHost } from "./presence";
import { storedRailView } from "./railView";
import { Start } from "./Start";
import { addressCodes, takeAddressCode } from "./startLink";
import "./styles.css";
import { addressWorkspace } from "./windowWorkspace";

const root = document.getElementById("root");
if (root === null) {
  throw new Error("the page has no #root element");
}

// Taken once, before React draws anything.
const code = takeAddressCode(window);

createRoot(root).render(
  <StrictMode>
    <Start
      fetchFn={(input, init) => window.fetch(input, init)}
      store={storedCredentials(window.localStorage)}
      code={code}
      laterCodes={addressCodes(window)}
      viewStore={storedRailView(window.localStorage)}
      frameStorage={window.localStorage}
      workspace={addressWorkspace(window)}
      bridge={windowBridge(window)}
      presence={browserHost(window)}
    />
  </StrictMode>,
);
