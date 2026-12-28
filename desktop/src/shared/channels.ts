// The channels between bunki-core's page, through the preload, and the main
// process. The page sends its batches and listings; the main process sends
// a selection after a click and says what the window's line about
// notifications is; the page asks for it as it mounts. A page also asks for a new
// setup check: bunki-core's page on RECHECK, the first-run (tool-check) page,
// through a preload of its own, on SETUP_RECHECK. bunki-core's page asks on
// GITHUB_SIGN_IN whether gh is signed in. None of the three sends anything
// with it.

/** The name the preload's bridge has on the page's window. */
export const BRIDGE_NAME = "bunki";

export const OBSERVE = "bunki:observe";
export const LISTED = "bunki:listed";
export const SELECT = "bunki:select";
/** What the window says about notifications: one word of NotifyLine (shared/permission.ts). */
export const NOTIFY_LINE = "bunki:notify-line";
export const ASK_NOTIFY_LINE = "bunki:ask-notify-line";

/** bunki-core's page asks for a new setup check; answered with nothing once bunki-core has been told the result. */
export const RECHECK = "bunki:recheck";
/** The tool-check page asks for one; answered with the new report. */
export const SETUP_RECHECK = "bunki:setup-recheck";

/** bunki-core's page asks whether gh is signed in to GitHub; answered with one word of GithubSignIn (main/setup.ts). */
export const GITHUB_SIGN_IN = "bunki:github-sign-in";

/** The functions the bridge exposes, and nothing else. */
export const BRIDGE_KEYS = ["githubSignIn", "listed", "notifyLine", "observe", "onNotifyLine", "onSelect", "recheck"] as const;
