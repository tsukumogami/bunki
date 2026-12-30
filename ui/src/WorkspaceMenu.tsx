import { useEffect, useId, useRef } from "react";
import { listSentence, WORKSPACES_HEADING } from "./Chooser";
import { Icon } from "./Icon";
import { useOpenMenu } from "./openMenu";
import { settles } from "./settle";
import type { Workspaces } from "./types";

// The menu's words.
export const NEW_WINDOW = "New window";
export const ALL_WORKSPACES = "All workspaces";

interface Props {
  // name and root are the workspace the window shows.
  name: string;
  root: string;
  // workspaces, notRead and none are the Workspaces screen's (Chooser.tsx).
  workspaces: Workspaces | null;
  notRead: boolean;
  none?: string | undefined;
  // onShown says when the menu opens and when it closes.
  onShown: (shown: boolean) => void;
  onChoose: (root: string) => void;
  // onNewWindow opens another window. A page that can't open one has none.
  onNewWindow?: (() => void) | undefined;
  // onAll leads to the Workspaces screen.
  onAll: () => void;
}

// WorkspaceMenu is the workspace's name in the title bar and the menu under it:
// the workspaces, with the window's own marked, and after a line what else the
// name leads to. Those stay whatever became of the list. How the menu opens,
// closes and is moved in is useOpenMenu's.
export function WorkspaceMenu({ name, root, workspaces, notRead, none, onShown, onChoose, onNewWindow, onAll }: Props) {
  const button = useRef<HTMLButtonElement | null>(null);
  const sentenceId = useId();
  const sentence = listSentence(workspaces, notRead, none);
  const rows = sentence === null ? (workspaces?.workspaces ?? []) : [];
  const ways = [
    ...(onNewWindow === undefined ? [] : [{ id: "menu:new-window", label: NEW_WINDOW, does: onNewWindow }]),
    { id: "menu:all", label: ALL_WORKSPACES, does: onAll },
  ];
  // A root is a path from the top folder, so no way's id is a workspace's.
  const entries = [...rows.map((w) => ({ id: `menu:${w.root}` })), ...ways];
  const { isOpen, buttonProps, menuProps, entryProps, pick, covered } = useOpenMenu(button, entries, { closesWithWindow: true });

  useEffect(() => {
    if (!isOpen) {
      return;
    }
    onShown(true);
    return () => onShown(false);
  }, [isOpen, onShown]);

  return (
    <div className="topbar-place">
      <button type="button" className="topbar-workspace" ref={button} title={`${name}, ${root}`} aria-label={`${name}, ${WORKSPACES_HEADING}`} {...buttonProps}>
        <span className="topbar-name">{name}</span>
        <Icon name="down" />
      </button>
      {isOpen && (
        // The sentence is there as the menu opens, which a screen reader doesn't
        // take for a change, so it describes the menu too.
        <div className="more-menu workspace-menu" aria-label={WORKSPACES_HEADING} aria-describedby={sentence === null ? undefined : sentenceId} {...menuProps}>
          {sentence !== null && (
            <p className="menu-sentence" role="status" id={sentenceId}>
              {sentence}
            </p>
          )}
          {rows.length > 0 && (
            <div className="menu-workspaces" role="group" aria-label={WORKSPACES_HEADING}>
              {rows.map((w, i) => (
                <button
                  key={w.root}
                  type="button"
                  role="menuitemradio"
                  aria-checked={w.root === root}
                  tabIndex={-1}
                  className="more-item"
                  title={w.root}
                  onClick={() => pick(() => w.root !== root && onChoose(w.root))}
                  {...settles(`menu:${w.root}`)}
                  {...entryProps(i)}
                >
                  <span className="menu-check">{w.root === root && <Icon name="check" />}</span>
                  <span className="menu-text">
                    {w.name}
                    {rows.some((other) => other !== w && other.name === w.name) && (
                      <>
                        {" "}
                        <span className="menu-root">{w.root}</span>
                      </>
                    )}
                  </span>
                </button>
              ))}
            </div>
          )}
          <div className="menu-line" role="separator" />
          {ways.map((way, i) => (
            <button
              key={way.id}
              type="button"
              role="menuitem"
              tabIndex={-1}
              className="more-item"
              onClick={() => pick(way.does)}
              {...settles(way.id)}
              {...entryProps(rows.length + i)}
            >
              <span className="menu-check" />
              <span className="menu-text">{way.label}</span>
            </button>
          ))}
        </div>
      )}
      {covered}
    </div>
  );
}
