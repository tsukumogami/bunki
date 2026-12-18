// The channels between bunki-core's page, through the preload, and the main
// process. The page sends its batches and listings; the main process sends
// a selection after a click and says when notifications are off; the page
// asks, as it mounts, whether they already are.

/** The name the preload's bridge has on the page's window. */
export const BRIDGE_NAME = "bunki";

export const OBSERVE = "bunki:observe";
export const LISTED = "bunki:listed";
export const SELECT = "bunki:select";
export const OFF = "bunki:off";
export const ASK_OFF = "bunki:ask-off";

/** The functions the bridge exposes, and nothing else. */
export const BRIDGE_KEYS = ["listed", "notificationsOff", "observe", "onNotificationsOff", "onSelect"] as const;
