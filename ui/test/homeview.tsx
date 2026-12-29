// The views of what waits on the person, with the state App keeps for them
// (which questions are open, and the trees as drawn), for a test that renders
// one on its own.
import type { ComponentProps } from "react";
import { useAskStates, useShownTrees } from "../src/askStates";
import { Home as HomeAlone } from "../src/Home";
import { WaitingScreen as WaitingAlone } from "../src/WaitingScreen";

type Kept = "trees" | "asks";

export function Home(props: Omit<ComponentProps<typeof HomeAlone>, Kept>) {
  const asks = useAskStates();
  return <HomeAlone {...props} asks={asks} trees={useShownTrees(props.rail.band, asks)} />;
}

export function WaitingScreen(props: Omit<ComponentProps<typeof WaitingAlone>, Kept>) {
  const asks = useAskStates();
  return <WaitingAlone {...props} asks={asks} trees={useShownTrees(props.rail.band, asks)} />;
}
