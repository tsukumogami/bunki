import type { ReactNode } from "react";
import type { Group, Placed, TreeNode } from "./lineage";
import type { TaskEntry } from "./types";

// TREE_UNREADABLE is shown in a workspace's group while its lineage can't be
// read. Its sessions are then all at the top level.
export const TREE_UNREADABLE = "The session tree can't be read for this workspace.";

// MAX_NESTING is how deep the page nests one list in another. A longer chain
// keeps every row: the rows past this level follow their parent in the
// deepest list, at its indent, and each still says its true level.
export const MAX_NESTING = 100;

// RowOf draws one session's button. The rail passes its own in, so the tree
// and the flat run draw the same row. workspace is given where rows of
// several workspaces share a list.
export type RowOf = (task: TaskEntry, workspace?: string) => ReactNode;

// below lists node's descendants, each parent before its children.
function below(node: TreeNode): TreeNode[] {
  const out: TreeNode[] = [];
  const pending = [...node.children].reverse();
  for (let next = pending.pop(); next !== undefined; next = pending.pop()) {
    out.push(next);
    pending.push(...[...next.children].reverse());
  }
  return out;
}

// items draws nodes as list items. A node above MAX_NESTING holds its
// children in a list of its own; a node at it is followed by everything
// below it as items of the same list.
function items(nodes: TreeNode[], row: RowOf): ReactNode[] {
  return nodes.flatMap((node) => {
    if (node.level >= MAX_NESTING) {
      return [node, ...below(node)].map((n) => (
        <li key={n.task.id} aria-level={n.level}>
          {row(n.task)}
        </li>
      ));
    }
    return [
      <li key={node.task.id} aria-level={node.level}>
        {row(node.task)}
        {node.children.length > 0 && <ul className="task-children">{items(node.children, row)}</ul>}
      </li>,
    ];
  });
}

// SessionTree draws one section per workspace, named for it, with its
// sessions nested under the sessions that dispatched them. The lists are
// plain lists, not a tree widget: each item says its level, and each row is
// an ordinary button reached with Tab.
export function SessionTree({ groups, row }: { groups: Group[]; row: RowOf }) {
  return (
    <>
      {groups.map((group) => (
        <section className="tree-group" key={group.root} aria-label={group.name}>
          <h3 className="tree-group-name">{group.name}</h3>
          {group.unreadable && <p className="tree-note">{TREE_UNREADABLE}</p>}
          <ul className="tree">{items(group.nodes, row)}</ul>
        </section>
      ))}
    </>
  );
}

// FlatList draws every session in one run, each row with its workspace's
// name, with no group, nesting or level.
export function FlatList({ entries, row }: { entries: Placed[]; row: RowOf }) {
  return (
    <ul className="flat">
      {entries.map(({ task, workspace }) => (
        <li key={task.id}>{row(task, workspace)}</li>
      ))}
    </ul>
  );
}
