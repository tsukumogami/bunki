// Overview and the Waiting screen with the state App keeps for them (the
// sessions by state, which questions are open, and the trees as drawn), for a
// test that renders one on its own.
import type { ComponentProps } from "react";
import { useAnswering } from "../src/answering";
import { useAskStates, useShownTrees } from "../src/askStates";
import { withoutAnswered } from "../src/lineage";
import { useGroups } from "../src/groups";
import { Overview as OverviewAlone } from "../src/Overview";
import { WaitingScreen as WaitingAlone } from "../src/WaitingScreen";

export function Overview(props: Omit<ComponentProps<typeof OverviewAlone>, "groups" | "untold">) {
  return <OverviewAlone {...props} {...useGroups(props.rail, null)} />;
}

export function WaitingScreen(props: Omit<ComponentProps<typeof WaitingAlone>, "trees" | "asks" | "answering">) {
  const asks = useAskStates();
  const { fetchFn, onRefused, onAnswered } = props;
  const answering = useAnswering(asks, { fetchFn, lost: props.rail.arranged.lost, onRefused, onAnswered });
  return <WaitingAlone {...props} asks={asks} answering={answering} trees={useShownTrees(withoutAnswered(props.rail.band, asks.settled), asks)} />;
}
