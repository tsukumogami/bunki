// The one place the app shows a desktop notification (NotifyState in
// shared/notify.ts decides when). A notification carries a title and a body
// and nothing else: bunki names no sound, no actions and no reply, and the
// notifications test holds the app to that. On macOS Electron gives each one
// the system's default sound.
//
// On macOS the first use of Notification here, isSupported() included, makes
// Electron ask macOS for the permission. So nothing gets here before bunki's
// own request has its answer (shared/permission.ts), unless bunki can't tell
// macOS's state: the native part that reads it is missing, or no reading has
// come yet.
//
// A notification counts as refused when the system says it can't show
// them, when building or showing one throws, or when it reports failed. A
// missing show event isn't counted: a wrong guess there would silence
// notifications until the app restarts. On macOS that's only so while bunki
// can't read whether macOS shows them.
import { Notification } from "electron";
import type { Notifier, Shown } from "../shared/notify.ts";

/**
 * Makes the notifier NotifyState shows through. onClick hears a click on a
 * notification, with what it showed; onFailed hears a failure the system
 * reports after the notification was shown. Each notification is kept
 * referenced until it closes, so its click still arrives.
 */
export function desktopNotifier(onClick: (n: Shown) => void, onFailed: () => void): Notifier {
  const live = new Set<object>();
  return {
    show(n) {
      if (!Notification.isSupported()) {
        return false;
      }
      try {
        const note = new Notification({ title: n.title, body: n.body });
        live.add(note);
        note.on("click", () => onClick(n));
        note.on("failed", () => {
          live.delete(note);
          onFailed();
        });
        note.on("close", () => live.delete(note));
        note.show();
      } catch {
        return false;
      }
      return true;
    },
  };
}
