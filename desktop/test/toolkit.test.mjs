// Unit tests for the toolkit finder, run under plain Node with `npm test`;
// Node strips the types from the .ts module it imports.
//
// Each case gets a fresh temporary home. Stand-in shells are the real
// /bin/bash or /bin/sh reading startup files in that home, or /bin/sh
// scripts named after a shell; stand-in tools are /bin/sh scripts printing a
// version. systemDirs is empty so tools installed on the machine running the
// tests can't be found, which is also why the scripts name every program by
// its absolute path. Linux and macOS only.
import { describe, test } from "node:test";
import assert from "node:assert/strict";
import { spawnSync } from "node:child_process";
import { chmodSync, existsSync, mkdirSync, mkdtempSync, readFileSync, rmSync, symlinkSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import {
  buildPath,
  checkPlugin,
  compareVersions,
  findToolkit,
  INSTALL_URLS,
  MINIMUMS,
  parseVersion,
} from "../src/main/toolkit.ts";
import { describeToolCheck, INSTALL_COMMANDS, needsToolCheck } from "../src/shared/toolcheck.ts";

const platform = process.platform;
const sleep = (ms) => new Promise((resolve) => setTimeout(resolve, ms));

function newHome(t) {
  const home = mkdtempSync(join(tmpdir(), "bunki-toolkit-test-"));
  t.after(() => rmSync(home, { recursive: true, force: true }));
  return home;
}

function writeExec(path, body) {
  mkdirSync(join(path, ".."), { recursive: true });
  writeFileSync(path, `#!/bin/sh\n${body}\n`);
  chmodSync(path, 0o755);
}

/** The launcher environment: a desktop session's short PATH and the test's home. */
const launchEnv = (home, extra = {}) => ({ HOME: home, PATH: "/usr/bin:/bin", LANG: "C.UTF-8", ...extra });

/** What each tool's version command prints for version v. */
function versionOutput(name, v) {
  switch (name) {
    case "koto":
      return `printf '{"version":"%s","commit":"abc"}\\n' '${v}'`;
    case "claude":
      return `echo '${v} (Claude Code)'`;
    default:
      return `echo '${name} ${v}'`;
  }
}

/** Writes all four tools at their minimums into dir, with overrides by name. */
function writeTools(dir, overrides = {}) {
  for (const name of ["niwa", "koto", "shirabe", "claude"]) {
    if (overrides[name] === null) {
      continue;
    }
    writeExec(join(dir, name), overrides[name] ?? versionOutput(name, MINIMUMS[name]));
  }
}

const current = (home) => join(home, ".tsuku", "tools", "current");
const byName = (toolkit) => Object.fromEntries(toolkit.tools.map((t) => [t.name, t]));

/** Whether a process with this pid is still there (a zombie counts until reaped). */
function alive(pid) {
  try {
    process.kill(pid, 0);
    return true;
  } catch (err) {
    return err.code !== "ESRCH";
  }
}

async function gone(pid) {
  for (let i = 0; i < 20 && alive(pid); i++) {
    await sleep(50);
  }
  return !alive(pid);
}

test("parseVersion finds the first dotted version, with a suffix", () => {
  assert.equal(parseVersion("niwa 0.49.0\n"), "0.49.0");
  assert.equal(parseVersion("2.1.183 (Claude Code)"), "2.1.183");
  assert.equal(parseVersion("shirabe version 0.66.0-rc1 (abc)"), "0.66.0-rc1");
  assert.equal(parseVersion("hello"), null);
  assert.equal(parseVersion("v1.2"), null);
});

test("compareVersions compares numbers, not text, and ignores a suffix", () => {
  assert.equal(compareVersions("0.49.0", "0.48.10"), 1);
  assert.equal(compareVersions("0.10.0", "0.9.9"), 1);
  assert.equal(compareVersions("2.1.182", "2.1.183"), -1);
  assert.equal(compareVersions("0.49.0-rc1", "0.49.0"), 0);
  assert.equal(compareVersions("1.0.0", "1.0.0"), 0);
});

// The home folders buildPath searches, in order: the installers' own three
// come last, so a tool that's also in an earlier folder resolves there.
const HOME_DIRS = [
  "/h/.tsuku/bin",
  "/h/.tsuku/tools/current",
  "/h/.local/bin",
  "/h/.claude/local",
  "/h/.niwa/bin",
  "/h/.koto/bin",
  "/h/.shirabe/bin",
];

test("buildPath puts the shell's PATH first, then the fixed list, and drops empty, relative and repeated entries", () => {
  const p = buildPath("/a::rel/dir:/b:/a:.", "/h", "linux", ["/sys"]);
  assert.equal(
    p,
    ["/a", "/b", ...HOME_DIRS, "/sys"].join(":"),
  );
  assert.equal(buildPath(undefined, "/h", "linux", []), HOME_DIRS.join(":"));
  const linux = buildPath(undefined, "/h", "linux").split(":");
  assert.deepEqual(linux.slice(HOME_DIRS.length), [
    "/usr/local/bin",
    "/home/linuxbrew/.linuxbrew/bin",
    "/usr/local/sbin",
    "/usr/sbin",
    "/usr/bin",
    "/sbin",
    "/bin",
  ]);
  assert.ok(buildPath(undefined, "/h", "darwin").split(":").includes("/opt/homebrew/bin"));
});

describe("findToolkit", { concurrency: true }, () => {
  test("niwa, koto and shirabe are found in their installers' folders with an unread shell and PATH=/usr/bin:/bin", async (t) => {
    const home = newHome(t);
    writeTools(join(home, ".niwa", "bin"), { koto: null, shirabe: null, claude: null });
    writeTools(join(home, ".koto", "bin"), { niwa: null, shirabe: null, claude: null });
    writeTools(join(home, ".shirabe", "bin"), { niwa: null, koto: null, claude: null });
    writeTools(join(home, ".claude", "local"), { niwa: null, koto: null, shirabe: null });
    // fish isn't read, so only the fixed list is searched.
    const env = { ...launchEnv(home), PATH: "/usr/bin:/bin" };
    const kit = await findToolkit(env, { shell: "/usr/bin/fish", home, platform, systemDirs: [] });
    assert.equal(kit.shellRead, "unsupported-shell");
    assert.deepEqual(
      kit.tools.map((r) => [r.name, r.problem, r.path]),
      [
        ["niwa", "ok", join(home, ".niwa", "bin", "niwa")],
        ["koto", "ok", join(home, ".koto", "bin", "koto")],
        ["shirabe", "ok", join(home, ".shirabe", "bin", "shirabe")],
        ["claude", "ok", join(home, ".claude", "local", "claude")],
      ],
    );
  });

  test("a tool also in ~/.tsuku/bin or ~/.local/bin resolves there, before its installer's folder", async (t) => {
    const home = newHome(t);
    writeTools(join(home, ".niwa", "bin"), { koto: null, shirabe: null, claude: null });
    writeTools(join(home, ".koto", "bin"), { niwa: null, shirabe: null, claude: null });
    writeTools(join(home, ".tsuku", "bin"), { koto: null, shirabe: null, claude: null });
    writeTools(join(home, ".local", "bin"), { niwa: null, shirabe: null, claude: null });
    const kit = await findToolkit(launchEnv(home), { shell: "/usr/bin/fish", home, platform, systemDirs: [] });
    const tools = byName(kit);
    assert.equal(tools.niwa.path, join(home, ".tsuku", "bin", "niwa"));
    assert.equal(tools.koto.path, join(home, ".local", "bin", "koto"));
  });

  test("the shell's PATH finds a tool, and a shell function of its name doesn't count", async (t) => {
    const home = newHome(t);
    writeTools(join(home, "extra"), { koto: null, shirabe: null, claude: null });
    writeFileSync(
      join(home, ".bash_profile"),
      'export PATH="$HOME/extra:$PATH"\nniwa() { echo niwa 0.49.0; }\nexport -f niwa\nkoto() { echo "{\\"version\\":\\"0.48.0\\"}"; }\nexport -f koto\n',
    );
    const kit = await findToolkit(launchEnv(home), { shell: "/bin/bash", home, platform, systemDirs: [] });
    assert.equal(kit.shellRead, "ok");
    const tools = byName(kit);
    assert.equal(tools.niwa.path, join(home, "extra", "niwa"));
    assert.equal(tools.niwa.problem, "ok");
    // koto exists only as a function the startup file defines.
    assert.equal(tools.koto.problem, "missing");
    assert.equal(tools.koto.path, null);
    assert.ok(!Object.keys(kit.env).some((k) => k.startsWith("BASH_FUNC_")), "an exported function leaked into the environment");
    assert.ok(kit.env.PATH.startsWith(`${join(home, "extra")}:`));
  });

  test("sh as the login shell reads ~/.profile", async (t) => {
    const home = newHome(t);
    writeTools(join(home, "extra"));
    writeFileSync(join(home, ".profile"), 'PATH="$HOME/extra:$PATH"; export PATH\n');
    const kit = await findToolkit(launchEnv(home), { shell: "/bin/sh", home, platform, systemDirs: [] });
    assert.equal(kit.shellRead, "ok");
    assert.deepEqual(
      kit.tools.map((r) => [r.name, r.problem, r.path]),
      ["niwa", "koto", "shirabe", "claude"].map((n) => [n, "ok", join(home, "extra", n)]),
    );
  });

  test("a login shell that takes 30 seconds is killed with its process group after 5", async (t) => {
    const home = newHome(t);
    const bin = join(home, "shells");
    writeExec(
      join(bin, "bash"),
      '/bin/sleep 30 &\necho $! > "$HOME/bg.pid"\necho $$ > "$HOME/sh.pid"\n/bin/sleep 30\nexec /bin/sh -c "$4"',
    );
    writeTools(current(home));
    const started = Date.now();
    const kit = await findToolkit(launchEnv(home), { shell: join(bin, "bash"), home, platform, systemDirs: [] });
    const elapsed = Date.now() - started;
    assert.equal(kit.shellRead, "timeout");
    assert.equal(kit.shellTimeoutMs, 5000, "the page wouldn't be told the limit");
    assert.ok(elapsed >= 4500 && elapsed < 7000, `took ${elapsed} ms`);
    assert.equal(byName(kit).niwa.path, join(current(home), "niwa"));
    assert.equal(byName(kit).niwa.problem, "ok");
    assert.equal(kit.env.PATH, buildPath(undefined, home, platform, []));
    for (const f of ["sh.pid", "bg.pid"]) {
      const pid = Number(readFileSync(join(home, f), "utf8").trim());
      assert.ok(await gone(pid), `process ${pid} from ${f} is still running`);
    }
  });

  test("a login shell that isn't bash, zsh or sh is never run", async (t) => {
    const home = newHome(t);
    const fish = join(home, "shells", "fish");
    writeExec(fish, '/usr/bin/touch "$HOME/ran"\nexec /bin/sh -c "$4"');
    writeTools(current(home));
    const kit = await findToolkit(launchEnv(home), { shell: fish, home, platform, systemDirs: [] });
    assert.equal(kit.shellRead, "unsupported-shell");
    assert.equal(kit.shell, "fish");
    assert.ok(!existsSync(join(home, "ran")), "the fish stand-in ran");
    assert.equal(kit.env.PATH, buildPath(undefined, home, platform, []));
    assert.ok(kit.tools.every((r) => r.problem === "ok" && r.path === join(current(home), r.name)));
  });

  test("text around the block and a forged block don't change the environment", async (t) => {
    const home = newHome(t);
    const fake = "0123456789abcdef0123456789abcdef";
    writeFileSync(
      join(home, ".bash_profile"),
      [
        "echo before",
        "trap 'echo after' EXIT",
        "export BUNKI_T=from-shell",
        'export PATH="$HOME/fromprofile:$PATH"',
        `printf '__BUNKI_ENV_BEGIN_${fake}__\\0PATH=/tmp/evil\\0BUNKI_T=forged\\0__BUNKI_ENV_END_${fake}__\\n'`,
        'export BUNKI_SEEN_PATH="$PATH"',
        "",
      ].join("\n"),
    );
    const kit = await findToolkit(launchEnv(home), { shell: "/bin/bash", home, platform, systemDirs: [] });
    assert.equal(kit.shellRead, "ok");
    assert.equal(kit.env.BUNKI_T, "from-shell");
    assert.ok(kit.env.BUNKI_SEEN_PATH.startsWith(join(home, "fromprofile")));
    assert.equal(kit.env.PATH, buildPath(kit.env.BUNKI_SEEN_PATH, home, platform, []));
    assert.ok(!kit.env.PATH.split(":").includes("/tmp/evil"));
  });

  test("a login shell that prints more than 1 MiB is a failed read", async (t) => {
    const home = newHome(t);
    const bash = join(home, "shells", "bash");
    writeExec(bash, "/usr/bin/head -c 1100000 /dev/zero | /usr/bin/tr '\\0' x\nexec /bin/sh -c \"$4\"");
    const kit = await findToolkit(launchEnv(home), { shell: bash, home, platform, systemDirs: [] });
    assert.equal(kit.shellRead, "failed");
    assert.equal(kit.env.PATH, buildPath(undefined, home, platform, []));
  });

  test("the shell's variables reach the environment, loader variables and bad PATH entries don't", async (t) => {
    const home = newHome(t);
    writeFileSync(
      join(home, ".bash_profile"),
      [
        "export SSH_AUTH_SOCK=/tmp/agent.sock",
        'export GH_CONFIG_DIR="$HOME/.config/gh"',
        "export GIT_AUTHOR_NAME=someone",
        'export XDG_CONFIG_HOME="$HOME/cfg"',
        'export PATH="::relative/dir:$PATH:"',
        "",
      ].join("\n"),
    );
    const kit = await findToolkit(
      launchEnv(home, {
        LD_PRELOAD: "/nonexistent/libbunki.so",
        NODE_OPTIONS: "--max-http-header-size=16384",
        DYLD_INSERT_LIBRARIES: "/nonexistent/lib.dylib",
        ELECTRON_RUN_AS_NODE: "1",
        BUNKI_FROM_LAUNCHER: "yes",
      }),
      { shell: "/bin/bash", home, platform, systemDirs: [] },
    );
    assert.equal(kit.shellRead, "ok");
    assert.equal(kit.env.SSH_AUTH_SOCK, "/tmp/agent.sock");
    assert.equal(kit.env.GH_CONFIG_DIR, join(home, ".config", "gh"));
    assert.equal(kit.env.GIT_AUTHOR_NAME, "someone");
    assert.equal(kit.env.XDG_CONFIG_HOME, join(home, "cfg"));
    assert.equal(kit.env.BUNKI_FROM_LAUNCHER, "yes");
    for (const name of ["LD_PRELOAD", "NODE_OPTIONS", "DYLD_INSERT_LIBRARIES", "ELECTRON_RUN_AS_NODE"]) {
      assert.equal(kit.env[name], undefined, `${name} reached the environment`);
    }
    for (const dir of kit.env.PATH.split(":")) {
      assert.ok(dir.startsWith("/"), `PATH has an empty or relative entry: ${JSON.stringify(kit.env.PATH)}`);
    }
  });

  const below = { niwa: "0.70.9", koto: "0.55.9", shirabe: "0.65.9", claude: "2.1.182" };
  for (const [label, versionOf, problem] of [
    ["one patch below the minimum is too old", (n) => below[n], "too-old"],
    ["exactly the minimum is fine", (n) => MINIMUMS[n], "ok"],
    ["the minimum with -rc1 is fine", (n) => `${MINIMUMS[n]}-rc1`, "ok"],
  ]) {
    test(`each tool at ${label}`, async (t) => {
      const home = newHome(t);
      const names = ["niwa", "koto", "shirabe", "claude"];
      writeTools(current(home), Object.fromEntries(names.map((n) => [n, versionOutput(n, versionOf(n))])));
      const kit = await findToolkit(launchEnv(home), { shell: "/nonexistent/fish", home, platform, systemDirs: [] });
      for (const r of kit.tools) {
        assert.equal(r.problem, problem, `${r.name}: ${JSON.stringify(r)}`);
        assert.equal(r.version, versionOf(r.name));
        assert.equal(r.minimum, MINIMUMS[r.name]);
        assert.equal(r.installUrl, INSTALL_URLS[r.name]);
        assert.equal(r.path, join(current(home), r.name));
      }
    });
  }

  test("koto 0.55.0, without the wait and mode reads, is too old, and 0.56.0 is fine", async (t) => {
    assert.equal(MINIMUMS.koto, "0.56.0");
    for (const [version, problem] of [
      ["0.55.0", "too-old"],
      ["0.56.0", "ok"],
    ]) {
      const home = newHome(t);
      writeTools(current(home), { koto: versionOutput("koto", version) });
      const kit = await findToolkit(launchEnv(home), { shell: "/nonexistent/fish", home, platform, systemDirs: [] });
      const koto = byName(kit).koto;
      assert.equal(koto.version, version);
      assert.equal(koto.problem, problem, `koto ${version}: ${JSON.stringify(koto)}`);
    }
  });

  test("with niwa 0.70.0 the app opens its tool-check page, which says 0.71.0 is needed and how to get it", async (t) => {
    const home = newHome(t);
    writeTools(current(home), { niwa: "echo 'niwa version 0.70.0'" });
    const kit = await findToolkit(launchEnv(home), { shell: "/nonexistent/fish", home, platform, systemDirs: [] });
    assert.equal(needsToolCheck(kit), true);
    const { rows } = describeToolCheck(kit);
    assert.deepEqual(
      rows.map(({ name, version, needed, problem, fixNote, fix }) => ({ name, version, needed, problem, fixNote, fix })),
      [
        {
          name: "niwa",
          version: "0.70.0",
          needed: "0.71.0",
          problem: "too old",
          fixNote: "To install or update niwa, run this in a terminal:",
          fix: INSTALL_COMMANDS.niwa,
        },
      ],
    );
  });

  test("a tool with no file on the PATH is missing", async (t) => {
    const home = newHome(t);
    // A directory, and a file that isn't executable, don't count either.
    mkdirSync(join(current(home), "niwa"), { recursive: true });
    writeFileSync(join(current(home), "koto"), "#!/bin/sh\necho 0.48.0\n");
    const kit = await findToolkit(launchEnv(home), { shell: "/nonexistent/fish", home, platform, systemDirs: [] });
    assert.deepEqual(
      kit.tools.map((r) => [r.name, r.problem, r.path, r.version]),
      ["niwa", "koto", "shirabe", "claude"].map((n) => [n, "missing", null, null]),
    );
  });

  test("four hanging version commands time out together after about 5 seconds", async (t) => {
    const home = newHome(t);
    const hang = "exec /bin/sleep 30";
    writeTools(current(home), { niwa: hang, koto: hang, shirabe: hang, claude: hang });
    const started = Date.now();
    const kit = await findToolkit(launchEnv(home), { shell: "/nonexistent/fish", home, platform, systemDirs: [] });
    const elapsed = Date.now() - started;
    assert.ok(elapsed >= 4500 && elapsed < 7000, `took ${elapsed} ms`);
    for (const r of kit.tools) {
      assert.equal(r.problem, "unreadable");
      assert.equal(r.detail, "timeout");
      assert.equal(r.version, null);
    }
  });

  test("a version command that prints no version, or fails, is unreadable and says why", async (t) => {
    const home = newHome(t);
    writeTools(current(home), { niwa: "echo hello", koto: "echo '{\"version\":1}'", shirabe: "echo 0.66.0; exit 3" });
    const kit = await findToolkit(launchEnv(home), { shell: "/nonexistent/fish", home, platform, systemDirs: [] });
    const tools = byName(kit);
    assert.equal(tools.niwa.problem, "unreadable");
    assert.equal(tools.niwa.detail, "no version");
    assert.equal(tools.koto.problem, "unreadable");
    assert.equal(tools.koto.detail, "no version");
    assert.equal(tools.shirabe.problem, "unreadable");
    assert.equal(tools.shirabe.detail, "exit status 3");
    assert.equal(tools.claude.problem, "ok");
  });
});

/** Writes an installed-plugins record into the harness home dir. */
function writeRecord(dir, doc) {
  mkdirSync(join(dir, "plugins"), { recursive: true });
  writeFileSync(join(dir, "plugins", "installed_plugins.json"), typeof doc === "string" ? doc : JSON.stringify(doc));
}

const shirabeRecord = (installPath, key = "shirabe@shirabe") => ({
  version: 2,
  plugins: { [key]: [{ scope: "user", version: "0.67.0", installPath }] },
});

describe("checkPlugin", () => {
  test("a user-scope shirabe install in ~/.claude is fine", (t) => {
    const home = newHome(t);
    writeRecord(join(home, ".claude"), shirabeRecord(join(home, ".claude", "plugins", "cache", "shirabe")));
    assert.deepEqual(checkPlugin({}, home), {
      problem: "ok",
      record: join(home, ".claude", "plugins", "installed_plugins.json"),
    });
  });

  test("any marketplace and any scope count, as bunki-core's Run as list reads them", (t) => {
    const home = newHome(t);
    const doc = shirabeRecord("/opt/shirabe", "shirabe@mine");
    doc.plugins["shirabe@mine"][0].scope = "project";
    writeRecord(join(home, ".claude"), doc);
    assert.equal(checkPlugin({}, home).problem, "ok");
  });

  test("no record, no shirabe key, or only a relative install path is missing", (t) => {
    const home = newHome(t);
    assert.equal(checkPlugin({}, home).problem, "missing");
    writeRecord(join(home, ".claude"), { version: 2, plugins: { "other@shirabe": [{ installPath: "/opt/other" }], shirabe: [{ installPath: "/opt/s" }] } });
    assert.equal(checkPlugin({}, home).problem, "missing");
    writeRecord(join(home, ".claude"), shirabeRecord("relative/shirabe"));
    assert.equal(checkPlugin({}, home).problem, "missing");
  });

  test("a record that isn't the expected JSON is unreadable", (t) => {
    const home = newHome(t);
    writeRecord(join(home, ".claude"), "{not json");
    assert.equal(checkPlugin({}, home).problem, "unreadable");
    writeRecord(join(home, ".claude"), { version: 2, plugins: [] });
    assert.equal(checkPlugin({}, home).problem, "unreadable");
  });

  test("CLAUDE_CONFIG_DIR is the harness home when set, as for bunki-core", (t) => {
    const home = newHome(t);
    const config = join(home, "claude-config");
    writeRecord(config, shirabeRecord("/opt/shirabe"));
    const r = checkPlugin({ CLAUDE_CONFIG_DIR: config }, home);
    assert.equal(r.problem, "ok");
    assert.equal(r.record, join(config, "plugins", "installed_plugins.json"));
    // ~/.claude isn't read then, even with shirabe in it.
    writeRecord(join(home, ".claude"), shirabeRecord("/opt/shirabe"));
    assert.equal(checkPlugin({ CLAUDE_CONFIG_DIR: join(home, "empty") }, home).problem, "missing");
  });
});

/** install.sh's functions without its last line, which runs it. */
function functionsOnly(dir) {
  const script = readFileSync(join(import.meta.dirname, "..", "..", "install.sh"), "utf8");
  const last = 'main "$@"\n';
  assert.ok(script.endsWith(`\n${last}`), "install.sh no longer ends by calling main");
  const file = join(dir, "functions.sh");
  writeFileSync(file, script.slice(0, -last.length));
  return file;
}

// install.sh repeats buildPath's folders. A login shell it doesn't start (fish)
// leaves the fixed list alone.
describe("install.sh searches the folders buildPath does, in its order", () => {
  for (const [name, platform] of [["macos", "darwin"], ["linux", "linux"]]) {
    test(name, (t) => {
      const home = newHome(t);
      const r = spawnSync(
        "/bin/bash",
        ["-c", '. "$1"; platform=$2 tmp=$HOME login_shell=/usr/bin/fish; read_search_dirs; printf %s "$search_path"', "bash", functionsOnly(home), name],
        { env: { HOME: home, PATH: "/usr/bin:/bin" }, encoding: "utf8" },
      );
      assert.equal(r.stderr, "");
      assert.equal(r.stdout, buildPath(undefined, home, platform));
    });
  }
});

// install.sh decides for itself whether the plugin is there, before the app
// has run. Its plugin_listed must say yes for exactly the records checkPlugin
// accepts, with perl reading the JSON and with the text match it falls back to.
describe("install.sh judges the plugin's record as checkPlugin does", () => {
  const listed = [{ scope: "user", installPath: "/opt/shirabe" }];
  const cases = [
    ["present", shirabeRecord("/opt/shirabe"), "ok"],
    ["present, indented as Claude Code writes it", JSON.stringify(shirabeRecord("/opt/shirabe"), null, 2), "ok"],
    ["present from another marketplace", shirabeRecord("/opt/shirabe", "shirabe@mine"), "ok"],
    ["present beside another plugin", { version: 2, plugins: { "other@market": [{ installPath: "/opt/other" }], "shirabe@shirabe": listed } }, "ok"],
    ["present with a relative entry first", { plugins: { "shirabe@shirabe": [{ installPath: "here" }, ...listed] } }, "ok"],
    ["absent: no record", null, "missing"],
    ["absent: no plugins at all", { version: 2, plugins: {} }, "missing"],
    ["absent: no install left", { version: 2, plugins: { "shirabe@shirabe": [] } }, "missing"],
    ["absent: only a relative path", shirabeRecord("relative/shirabe"), "missing"],
    ["another plugin only", { version: 2, plugins: { "other@shirabe": [{ installPath: "/opt/other" }] } }, "missing"],
    ["another plugin whose name starts the same", shirabeRecord("/opt/shirabe", "shirabe-extra@shirabe"), "missing"],
    ["unreadable: not JSON", "{not json", "unreadable"],
    ["unreadable: cut short", JSON.stringify(shirabeRecord("/opt/shirabe")).slice(0, -4), "unreadable"],
    ["unreadable: plugins is a list", { version: 2, plugins: [] }, "unreadable"],
    ["unreadable: over 4 MiB", JSON.stringify(shirabeRecord("/opt/shirabe")) + " ".repeat(4 * 1024 * 1024), "unreadable"],
  ];

  /** A PATH holding what the text match needs and no perl. */
  function pathWithoutPerl(dir) {
    const bin = join(dir, "bin");
    mkdirSync(bin);
    for (const tool of ["wc", "tr", "grep"]) {
      symlinkSync(existsSync(`/usr/bin/${tool}`) ? `/usr/bin/${tool}` : `/bin/${tool}`, join(bin, tool));
    }
    return bin;
  }

  for (const [name, doc, problem] of cases) {
    test(name, (t) => {
      const home = newHome(t);
      if (doc !== null) {
        writeRecord(join(home, ".claude"), doc);
      }
      const { problem: found, record } = checkPlugin({}, home);
      assert.equal(found, problem);
      const script = functionsOnly(home);
      for (const [reader, path] of [["perl", "/usr/bin:/bin"], ["the text match", pathWithoutPerl(home)]]) {
        const r = spawnSync("/bin/bash", ["-c", '. "$1"; plugin_listed "$2"', "bash", script, record], {
          env: { HOME: home, PATH: path },
          encoding: "utf8",
        });
        assert.equal(r.stderr, "", reader);
        assert.equal(r.status, problem === "ok" ? 0 : 1, reader);
      }
    });
  }
});

describe("findToolkit and the shirabe plugin", { concurrency: true }, () => {
  test("every tool fine and the plugin missing: the toolkit says so", async (t) => {
    const home = newHome(t);
    writeTools(current(home));
    const kit = await findToolkit(launchEnv(home), { shell: "/bin/sh", home, platform, systemDirs: [] });
    assert.ok(kit.tools.every((r) => r.problem === "ok"));
    assert.equal(kit.plugin.problem, "missing");
  });

  test("every tool fine and the plugin present: nothing is missing", async (t) => {
    const home = newHome(t);
    writeTools(current(home));
    writeRecord(join(home, ".claude"), shirabeRecord("/opt/shirabe"));
    const kit = await findToolkit(launchEnv(home), { shell: "/bin/sh", home, platform, systemDirs: [] });
    assert.ok(kit.tools.every((r) => r.problem === "ok"));
    assert.equal(kit.plugin.problem, "ok");
  });

  test("CLAUDE_CONFIG_DIR from the login shell is the one read", async (t) => {
    const home = newHome(t);
    writeTools(current(home));
    writeRecord(join(home, "cfg"), shirabeRecord("/opt/shirabe"));
    writeFileSync(join(home, ".profile"), 'CLAUDE_CONFIG_DIR="$HOME/cfg"; export CLAUDE_CONFIG_DIR\n');
    const kit = await findToolkit(launchEnv(home), { shell: "/bin/sh", home, platform, systemDirs: [] });
    assert.equal(kit.plugin.problem, "ok");
    assert.equal(kit.plugin.record, join(home, "cfg", "plugins", "installed_plugins.json"));
  });
});
