// Trial only, never merged: lets desktop/trial/walk.mjs, on a hosted Mac,
// tell the packaged app to read macOS's answer about its notifications, to
// ask for the permission and to show one. It does nothing unless
// BUNKI_TRIAL_DIR names a folder: it takes <n>.ask there and writes
// <n>.answer.
import { existsSync, readdirSync, readFileSync, renameSync, unlinkSync, writeFileSync } from "node:fs";
import { join } from "node:path";
import { Notification } from "electron";

type Native = { status(): string };

function load(): Native {
  const mod = { exports: {} as Native };
  process.dlopen(mod, join(process.resourcesPath, "notify-status.node"));
  return mod.exports;
}

let native: Native | null = null;
const kept: Notification[] = [];

async function answer(ask: string, title: string, seen: string[]): Promise<unknown> {
  switch (ask) {
    case "status":
      native ??= load();
      return JSON.parse(native.status());
    case "ask":
      return { isSupported: Notification.isSupported() };
    case "show": {
      const note = new Notification({ title, body: "from the trial" });
      kept.push(note);
      note.on("show", () => seen.push(`show: ${title}`));
      note.on("failed", (_event, error) => seen.push(`failed: ${title}: ${error}`));
      note.show();
      return { asked: title };
    }
    case "events":
      return seen;
    case "history":
      return (await Notification.getHistory()).map((n) => n.title);
    default:
      throw new Error(`no such ask: ${ask}`);
  }
}

export function startTrial(): void {
  const dir = process.env.BUNKI_TRIAL_DIR;
  if (process.platform !== "darwin" || !dir || !existsSync(dir)) {
    return;
  }
  const seen: string[] = [];
  const put = (name: string, value: unknown): void => {
    writeFileSync(join(dir, `${name}.part`), JSON.stringify(value));
    renameSync(join(dir, `${name}.part`), join(dir, name));
  };
  const look = async (): Promise<void> => {
    for (const file of readdirSync(dir).filter((f) => f.endsWith(".ask"))) {
      const { ask, title = "" } = JSON.parse(readFileSync(join(dir, file), "utf8")) as { ask: string; title?: string };
      unlinkSync(join(dir, file));
      let value: unknown;
      try {
        value = await answer(ask, title, seen);
      } catch (e) {
        value = { error: String(e) };
      }
      put(file.replace(/\.ask$/, ".answer"), value);
    }
    setTimeout(() => void look(), 100);
  };
  put("ready", { pid: process.pid, electron: process.versions.electron, node: process.versions.node });
  void look();
}
