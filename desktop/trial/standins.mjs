// Trial only, never merged (bunki#531, bunki#486). A home folder with one
// workspace, one session and stand-ins for niwa, koto, shirabe and claude, and
// a way to have the session stop on a question.
import { execFileSync } from "node:child_process";
import { chmodSync, copyFileSync, mkdirSync, mkdtempSync, readFileSync, renameSync, writeFileSync } from "node:fs";
import { join } from "node:path";

const script = (path, body) => {
  writeFileSync(path, `#!/bin/sh\n${body}\n`);
  chmodSync(path, 0o755);
};
// The stand-ins read these files at any moment, so each is put in place whole.
const place = (path, doc) => {
  writeFileSync(`${path}.part`, JSON.stringify(doc));
  renameSync(`${path}.part`, path);
};

/**
 * Lays the home out in a new folder under root, from the repository's own
 * fixture. ownDirs says where the app keeps its files, given the home; each
 * gets a record that opens the one workspace. With none, the app opens on the
 * workspace chooser, as on a first start.
 */
export function lay(root, repo, ownDirs) {
  const work = mkdtempSync(join(root, "walk-"));
  const layout = JSON.parse(execFileSync("go", ["run", "./core/tools/fixturedir", join(work, "fixture")], { encoding: "utf8", cwd: repo }));
  const home = join(work, "home");
  const tools = join(home, ".tsuku", "tools", "current");
  mkdirSync(tools, { recursive: true });
  // Not a link: on macOS the stand-in would look for its answers beside the link.
  script(join(tools, "niwa"), `exec '${join(layout.NiwaDir, "niwa")}' "$@"`);
  script(join(tools, "koto"), `case "$*" in *version*) echo '{"version":"0.63.0"}';; *) exec '${join(layout.KotoDir, "koto")}' "$@";; esac`);
  script(join(tools, "shirabe"), "echo 'shirabe 0.79.1'");
  script(join(tools, "claude"), `if [ "$*" = "auth status" ]; then exit 0; fi\necho '2.1.358 (Claude Code)'`);
  mkdirSync(join(home, ".claude", "plugins"), { recursive: true });
  copyFileSync(join(layout.ClaudeHome, "plugins", "installed_plugins.json"), join(home, ".claude", "plugins", "installed_plugins.json"));
  for (const dir of ownDirs(home)) {
    mkdirSync(dir, { recursive: true, mode: 0o700 });
    writeFileSync(join(dir, "windows.json"), JSON.stringify({ version: 1, default: layout.Workspace, open: [layout.Workspace] }), { mode: 0o600 });
  }
  const env = { HOME: home, PATH: `${tools}:/usr/bin:/bin`, LANG: "en_US.UTF-8", CLAUDE_CONFIG_DIR: layout.ClaudeHome };
  return { work, home, layout, env };
}

/** Has the stand-in koto say the session is stopped on this question, raised just now, and on no other. n is one digit. */
export function raise(s, n, question) {
  const id = s.layout.SessionID;
  const anchor = `anchor-${id}`;
  const identity = `${anchor}/20261228000${n}`;
  const at = new Date().toISOString().replace(/\.\d+Z$/, "Z");
  place(join(s.layout.KotoDir, "wait.stdout.txt"), {
    v: 1, session: anchor, armed: true, reason: "koto",
    wait: { id: `w-walk-${n}`, source: "declared", recorded_at: at, harness_session: id, activity_hook: "seen", items: [{ kind: "need", needs: [identity], met: false }], ended_at: null, ended_reason: null },
    needs: [{ identity, need_kind: "ask", blocking: true }],
  });
  place(join(s.layout.KotoDir, "needs.stdout.txt"), {
    v: 1, unread: [], limits: [], covered: [anchor],
    items: [{ identity, question, need_kind: "ask", options: [], raised_by: anchor, machine: "fixture", age_seconds: 1, waiting_on: "person:owner", kind: "open", raiser_ended: false, key: null, links: [], anomalies: [] }],
  });
}
