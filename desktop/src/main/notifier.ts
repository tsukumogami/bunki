// The one place the app shows a desktop notification (NotifyState in
// shared/notify.ts decides when). A notification carries a title and a body
// and nothing else: no sound, no actions, no reply. The notifications test
// holds the app to that.
//
// A notification counts as refused when the system says it can't show
// them, when building or showing one throws, or when it reports failed. A
// missing show event isn't counted: a wrong guess there would silence
// notifications until the app restarts.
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
