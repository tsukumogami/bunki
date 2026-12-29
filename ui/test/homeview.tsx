// Overview and the Waiting screen with the state App keeps for them (the
// sessions by state, which questions are open, and the trees as drawn), for a
// test that renders one on its own.
import type { ComponentProps } from "react";
import { useAskStates, useShownTrees } from "../src/askStates";
import { useGroups } from "../src/groups";
import { Overview as OverviewAlone } from "../src/Overview";
import { WaitingScreen as WaitingAlone } from "../src/WaitingScreen";

export function Overview(props: Omit<ComponentProps<typeof OverviewAlone>, "groups" | "untold">) {
  return <OverviewAlone {...props} {...useGroups(props.rail, null)} />;
}

export function WaitingScreen(props: Omit<ComponentProps<typeof WaitingAlone>, "trees" | "asks">) {
  const asks = useAskStates();
  return <WaitingAlone {...props} asks={asks} trees={useShownTrees(props.rail.band, asks)} />;
}
