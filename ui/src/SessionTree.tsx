import type { ReactNode } from "react";
import type { Group, Placed, TreeNode } from "./lineage";
import { StuckShape } from "./Mark";
import { settles } from "./settle";
import type { TaskEntry } from "./types";
import { unarmedHidden, type SessionWaits } from "./waits";

// TREE_UNREADABLE is shown in a workspace's group while its lineage can't be
// read. Its sessions are then all at the top level.
export const TREE_UNREADABLE = "The session tree can't be read for this workspace.";

// MAX_NESTING is how deep the page nests one list in another. A longer chain
// keeps every row: the rows past this level follow their parent in the
// deepest list, at its indent, and each still says its true level.
export const MAX_NESTING = 100;

// RowOf draws one session's button. The rail passes its own in, so the tree
// and the flat run draw the same row. workspace is given in the flat run,
// whose rows sit under no group; the row shows it when the list holds several.
// folded is the number of sessions a collapsed node hides below it, and is
// given only for a collapsed node; holds says the selected session is among
// them, and stuck how many of them are Stuck. under is how many sessions are
// below a node of the tree, folded away or not.
export type RowOf = (task: TaskEntry, workspace?: string, folded?: number, holds?: boolean, stuck?: number, under?: number) => ReactNode;

// Fold is which tree nodes are collapsed, by session id, and how a toggle
// asks to change one. A node that isn't in collapsed is expanded, so every
// node opens expanded. selected is the selected session's id, so a collapsed
// node that hides it can say so. waits is what each session's wait says, so
// a collapsed node can count the Stuck sessions it hides.
export interface Fold {
  collapsed: ReadonlySet<string>;
  onToggle: (id: string) => void;
  selected?: string | null;
  waits?: SessionWaits | undefined;
}

// stuckLabel is what a collapsed node's stuck count says to assistive
// technology.
export function stuckLabel(n: number): string {
  return n === 1 ? "1 stuck session hidden below" : `${n} stuck sessions hidden below`;
}

// StuckCount is a collapsed node's small Stuck mark and the number of
// Stuck sessions it hides, in its row, so a fault folded away still shows.
// It's drawn only while the number is above zero.
export function StuckCount({ n }: { n: number }) {
  return (
    <span className="tree-stuck mark-stuck" role="img" aria-label={stuckLabel(n)}>
      <svg className="mark-shape" width="12" height="12" viewBox="0 0 16 16" aria-hidden="true" focusable="false">
        <StuckShape />
      </svg>
      <span aria-hidden="true">{n}</span>
    </span>
  );
}

// toggleLabel is what a node's toggle says to assistive technology.
export function toggleLabel(name: string, open: boolean): string {
  return `${open ? "Collapse" : "Expand"} ${name}`;
}

// below lists node's descendants, each parent before its children. With
// collapsed given, the descendants of a collapsed node are left out, the
// collapsed node itself kept.
function below(node: TreeNode, collapsed?: ReadonlySet<string>): TreeNode[] {
  const out: TreeNode[] = [];
  const open = (n: TreeNode) => (collapsed?.has(n.task.id) === true ? [] : n.children);
  const pending = [...open(node)].reverse();
  for (let next = pending.pop(); next !== undefined; next = pending.pop()) {
    out.push(next);
    pending.push(...[...open(next)].reverse());
  }
  return out;
}

// Toggle collapses and expands one node's subtree. It's an ordinary button,
// reached with Tab, and aria-expanded says which way it stands. Its chevron
// is drawn, not a character, so the page's font subsets need nothing new. The
// button lies over the row's last 24 pixels, as tall as the row, and its arrow
// takes the place of the state's word under the pointer and with the focus
// (styles.css).
function Toggle({ node, open, fold }: { node: TreeNode; open: boolean; fold: Fold }) {
  return (
    <button
      type="button"
      className="tree-toggle"
      aria-expanded={open}
      aria-label={toggleLabel(node.task.name, open)}
      title={toggleLabel(node.task.name, open)}
      onClick={() => fold.onToggle(node.task.id)}
      {...settles(`toggle:${node.task.id}`)}
    >
      <svg width="8" height="8" viewBox="0 0 16 16" aria-hidden="true" focusable="false">
        <path d="M6 3.5 10.5 8 6 12.5" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" />
      </svg>
    </button>
  );
}

// nodeRow draws a node's row, with its toggle over the row's end when it has
// children. A collapsed node says how many sessions it hides, whether the
// selected session is one of them, and how many of them are Stuck.
function nodeRow(node: TreeNode, row: RowOf, fold: Fold): ReactNode {
  const parent = node.children.length > 0;
  const open = !fold.collapsed.has(node.task.id);
  const under = below(node);
  const hidden = parent && !open ? under : undefined;
  const holds = hidden?.some((n) => n.task.id === fold.selected) === true;
  const stuck = hidden === undefined || fold.waits === undefined ? 0 : unarmedHidden(hidden.map((n) => n.task.id), fold.waits);
  return (
    <div className={parent ? "tree-node branch" : "tree-node"}>
      {row(node.task, undefined, hidden?.length, holds, stuck, under.length)}
      {parent && <Toggle node={node} open={open} fold={fold} />}
    </div>
  );
}

// items draws nodes as list items. A node above MAX_NESTING holds its
// children in a list of its own, drawn only while it's expanded; a node at
// it is followed by everything below it that no collapsed node hides, as
// items of the same list.
function items(nodes: TreeNode[], row: RowOf, fold: Fold): ReactNode[] {
  return nodes.flatMap((node) => {
    if (node.level >= MAX_NESTING) {
      return [node, ...below(node, fold.collapsed)].map((n) => (
        <li key={n.task.id} aria-level={n.level}>
          {nodeRow(n, row, fold)}
        </li>
      ));
    }
    const open = !fold.collapsed.has(node.task.id);
    return [
      <li key={node.task.id} aria-level={node.level}>
        {nodeRow(node, row, fold)}
        {node.children.length > 0 && open && <ul className="task-children">{items(node.children, row, fold)}</ul>}
      </li>,
    ];
  });
}

// SessionTree draws one section per workspace, named for it, with its
// sessions nested under the sessions that dispatched them. A list of one
// workspace has no line that names it: the title bar does. The lists are
// plain lists, not a tree widget: each item says its level, each row is an
// ordinary button reached with Tab, and each node with children has a
// toggle that hides its whole subtree and brings it back.
export function SessionTree({ groups, row, fold }: { groups: Group[]; row: RowOf; fold: Fold }) {
  return (
    <>
      {groups.map((group) => (
        <section className="tree-group" key={group.root} aria-label={group.name}>
          {groups.length > 1 && <h3 className="tree-group-name">{group.name}</h3>}
          {group.unreadable && <p className="tree-note">{TREE_UNREADABLE}</p>}
          <ul className="tree">{items(group.nodes, row, fold)}</ul>
        </section>
      ))}
    </>
  );
}

// FlatList draws every session in one run, with no group, nesting or level.
// Each row is given its workspace's name, which it shows when the list holds
// several.
export function FlatList({ entries, row }: { entries: Placed[]; row: RowOf }) {
  return (
    <ul className="flat">
      {entries.map(({ task, workspace }) => (
        <li key={task.id}>{row(task, workspace)}</li>
      ))}
    </ul>
  );
}
