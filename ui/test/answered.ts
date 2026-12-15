// answered is the lineage a page holds once every root of list has answered
// with no link, so a test about the band isn't held by the band's wait for
// a first lineage read.
import { lineageRoots, type LineageByRoot, type RootLineage } from "../src/lineage";
import type { TaskList } from "../src/types";

export function answered(list: TaskList | null): LineageByRoot {
  return new Map(lineageRoots(list).map((root): [string, RootLineage] => [root, { state: "ok", links: [] }]));
}
