import type { ReactNode } from "react";

// IconName is an icon of the session list's menu, the icon bar or the top bar,
// the three dots of a conversation's header, one of the pane's beside it, or one of a
// row for what a session ran.
export type IconName = "list" | "new" | "waiting" | "chat" | "overview" | "workspaces" | "find" | "refresh" | "new-window" | "down" | "more" | "pane" | "enlarge" | "shrink" | "file" | "run" | "on" | "up";

// The icons' strokes, on a grid of 20 units. Each takes the colour of the
// text beside it.
const shapes: Record<IconName, ReactNode> = {
  list: (
    <>
      <rect x="2.5" y="3.5" width="15" height="13" rx="2.5" />
      <path d="M8 3.5v13M4.8 7h1M4.8 10h1" />
    </>
  ),
  new: <path d="M10 4v12M4 10h12" />,
  waiting: (
    <>
      <path d="M10 2.5 17.5 10 10 17.5 2.5 10Z" />
      <path d="M10 6.8v3.8M10 13v.1" />
    </>
  ),
  chat: <path d="M3 5.5A2 2 0 0 1 5 3.5h10a2 2 0 0 1 2 2v6a2 2 0 0 1-2 2H9l-4 3.3v-3.3a2 2 0 0 1-2-2Z" />,
  overview: (
    <>
      <circle cx="4.5" cy="4.5" r="1.8" />
      <path d="M4.5 6.3V14a1.5 1.5 0 0 0 1.5 1.5h3M4.5 9.5h4.5M12 9.5h5M12 15.5h5M9.5 4.5H17" />
    </>
  ),
  workspaces: <path d="M2.5 6a1.5 1.5 0 0 1 1.5-1.5h3.5l1.8 2H16A1.5 1.5 0 0 1 17.5 8v6.5A1.5 1.5 0 0 1 16 16H4a1.5 1.5 0 0 1-1.5-1.5Z" />,
  find: (
    <>
      <circle cx="9" cy="9" r="5" />
      <path d="m13 13 4 4" />
    </>
  ),
  pane: (
    <>
      <rect x="2.5" y="3.5" width="15" height="13" rx="2.5" />
      <path d="M12 3.5v13" />
    </>
  ),
  enlarge: <path d="M11.5 3.5h5v5M8.5 16.5h-5v-5M16.5 3.5l-5 5M3.5 16.5l5-5" />,
  shrink: <path d="M16.5 8.5h-5v-5M3.5 11.5h5v5M11.5 8.5l5-5M8.5 11.5l-5 5" />,
  refresh: <path d="M16 10a6 6 0 1 1-1.8-4.3M16 3v3.5h-3.5" />,
  "new-window": (
    <>
      <rect x="2.5" y="6.5" width="11" height="10" rx="2" />
      <path d="M6.5 6.5v-1a2 2 0 0 1 2-2h7a2 2 0 0 1 2 2v6a2 2 0 0 1-2 2h-2" />
    </>
  ),
  down: <path d="m5 8 5 5 5-5" />,
  more: <path d="M5 10h.01M10 10h.01M15 10h.01" strokeWidth="2.6" />,
  file: <path d="M5 2.5h6.5L15.5 6.5v11H5ZM11.5 2.5v4h4" />,
  run: <path d="m4 6 4 4-4 4M10 14.5h6" />,
  on: <path d="m8 5 5 5-5 5" />,
  up: <path d="m5 12 5-5 5 5" />,
};

// Icon draws one icon. It's hidden from assistive technology: the control it's
// in has a name in words. A small one stands in a row of text.
export function Icon({ name, small = false }: { name: IconName; small?: boolean }) {
  const size = small ? 16 : 20;
  return (
    <svg
      className="icon"
      width={size}
      height={size}
      viewBox="0 0 20 20"
      fill="none"
      stroke="currentColor"
      strokeWidth={small ? 1.8 : 1.6}
      strokeLinecap="round"
      strokeLinejoin="round"
      aria-hidden="true"
      focusable="false"
    >
      {shapes[name]}
    </svg>
  );
}
