# Record: a dry run of the README's first task, macOS

On 2026-12-23 the README's recommended path was followed on macOS, from "Before you install" to the form ready for **Start**. Start wasn't pressed. This page says what each step did, how long it took, what the system asked, and where a reader would have had to guess.

It isn't the timed walk. Nobody read and typed at a newcomer's pace, and whoever followed the steps knew the app already, so a newcomer may meet guesses this page doesn't list. [The walk script](WALK-first-task.md) is for that.

## Where it ran

- **System:** macOS 27.0, login shell zsh.
- **Machine:** a desktop Mac with Apple silicon (M6).
- **Network:** Wi-Fi. Its speed wasn't measured.
- **Home:** a new private home folder made for the run, with a private Claude Code configuration folder inside it. Before the install it held only a small wrapper around `claude`, described below, and the `.claude.json` and `backups` that Claude Code's sign-in check had made in the configuration folder. Every command started from an empty environment that named those two. None of bunki, niwa, koto or shirabe was on the search path.
- **Not run:** Ubuntu. No clean Ubuntu machine, virtual machine or container was available. macOS 15 wasn't run either.

## How the run differs from the README

- **The release doesn't exist yet.** The README's command fetches `install.sh` from the latest release. The run piped the branch's own `install.sh` to `bash`, with `BUNKI_DOWNLOAD_BASE` naming a folder that held a package built from commit b0e3ed7 and its `checksums.txt`. The app's 122 MB package was read from the disk, so its download isn't in the times below.
- **The window came from a second build.** Another bunki was running on the machine. The second build is the same commit with its port and its application id changed and nothing else.
- **The program was started directly**, with its data folder given. The README's `open` would have used the machine's real home. Before that, a bare Electron program with a name of its own, the same environment and the same argument printed the folders it would use. The data folder and the others that hold an app's files were inside the private home; its temporary folder was the system's.
- **The controls were driven by a script**, through the window's DevTools connection.
- **The prerequisites were there already:** git, curl, Apple's command line tools and Claude Code 2.1.357. Nothing was installed for them.
- **Claude Code wasn't signed in.** The window's later steps used a stand-in for `claude`; the steps table says which screens those are.
- **The install ran inside a fence.** macOS's sandbox refused it any write to the machine's real home and any read of the SSH, Git and Claude Code files there. A first try, in another private home and without the fence, was set aside: see [the first try](#the-first-try).

## The steps

| README step | Result | Time | Prompts | Guess |
|-------------|--------|------|---------|-------|
| Before you install: the system | macOS 27.0 on Apple silicon, inside "macOS 15 or later" | none | none | none |
| Before you install: Claude Code, installed and signed in | installed, 2.1.357; signed out in the private folder, on purpose | none | none | none |
| Before you install: git and curl | both present; `xcode-select --install` wasn't run | none | not shown | none |
| Install: the one command | exit status 0, all five items `installed` | 17 s | none | two, both removed: [1 and 2](#guesses) |
| Open bunki | the window showed the chooser | about 1 s | none, but `open` wasn't used | none |
| 1. Press **Make a workspace** in the chooser | "Which workspace should this window show?" was there, and the button opened the New session view | at once | none | none |
| 2. Press the form's **Make a workspace** | the view said niwa has no workspace yet, with that one button; the make form opened | at once | none | none |
| 3. **Workspace name** | `first-task`; the folder field filled itself in, in the home folder | typing only | none | none |
| 4. **Repositories (one per line)** | `https://github.com/tsukumogami/bunki` | typing only | none | none |
| 5. Press **Make** | "bunki cloning" showed, then the New session form came back with `first-task` chosen | 2.1 s, about 1 s of it the clone | none | none |
| 6. **Run as**, **Plain request** | it was chosen already | at once | none | none |
| 7. **Request** | the README's text went in, and **Start** could be pressed | typing only | none | none |
| 8. Press **Start** | **not done** | not shown | not shown | not shown |

The README says the macOS install shows no prompt, and none showed.

### The install step

niwa's, koto's and shirabe's real installers ran, and put niwa 0.67.17, koto 0.60.1 and shirabe 0.76.1 in the private home. The command ended with:

```text
bunki: app       installed  b0e3ed7
bunki: niwa      installed  0.67.17
bunki: koto      installed  0.60.1
bunki: shirabe   installed  0.76.1
bunki: plugin    installed
bunki: next: open bunki from your applications (README, "Start your first task")
```

The app was in after 3 seconds, niwa after 6, koto after 9, shirabe after 11 and the plugin after 17.

These changed in the private home, and each is in the README's table:

- `~/Applications/bunki.app`
- `~/.niwa`, `~/.koto` and `~/.shirabe`: in each, the program under `bin` and an `env` file
- `~/.zshenv`, with a line for each of the three
- `~/.claude`: `settings.json` and `plugins`

The table also names `~/.claude.json`. The install didn't change that file here: the sign-in check had already made it, inside the configuration folder, where Claude Code keeps it when `CLAUDE_CONFIG_DIR` is set.

Before each plugin command ran, a small wrapper around `claude` checked that the home and the configuration folder it had been handed both resolved inside the private home. They did. The plugin and its marketplace landed in the private configuration folder, and neither command asked for a sign-in.

**A second run** of the command took 4 seconds. It put the app in again and reported niwa, koto, shirabe and the plugin as `skipped`. Nothing outside `~/Applications` changed.

### Which `claude` each screen came from

| Screen | `claude` |
|--------|----------|
| The window naming the missing sign-in | the real one, signed out |
| The chooser, the make form and the New session form (steps 1 to 7) | the stand-in |

With the real `claude`, the window said "Claude Code isn't signed in. Run claude auth login in a terminal, then press Check again.", with `claude auth login` to copy and a **Check again** button. It had no **New session** button and no **Make a workspace** button, so it offered no start. With the stand-in in place, **Check again** cleared the message and both buttons appeared, without a restart.

The stand-in answers the version and the sign-in check and refuses everything else. The real `claude` ran four things only: those two checks and the two plugin commands the install command calls. The workspace was made by the real niwa.

## Times

- **From the install command to the form ready for Start:** 2 minutes 16 seconds by the clock. That includes detours the README doesn't have: the second install, the signed-out window, a restart of the app and a mistake in the script driving the window. The steps before the install command took no time, since the prerequisites were there.
- **Waiting on the machine:** about 20 seconds in all: 17 for the install, about 1 for the window and 2 for the workspace.

Both leave out the time from pressing Start to the session showing as running, and the app's own download. They come from one run, on one system, on a fast machine. So this run **doesn't show** that the requirements' limits are met, fifteen minutes in all and five of them waiting on the machine. A person's timed walk is still owed.

## Guesses

1. **Removed.** niwa, koto and shirabe each print a line to run, such as `. "~/.niwa/env"`, or say to restart the shell. A reader can't tell whether that's a step. The README and the install script's guide now say bunki needs none of it.
2. **Removed.** The command's last line says to open bunki "from your applications", while the README opens it with a command. The README now says the next section shows how to open it.

No guess is left open.

## Not shown

- **Pressing Start, and the session showing as running.** Both need a Claude Code sign-in, and the run used no one's. They're left to the timed walk.
- **That a sign-in survives a status check that's cut short.** The design asks for this check by hand, and it needs a sign-in too.
- **macOS's answer to the README's `open` command.** The app was started without it, so whether macOS holds back an unverified app wasn't seen. The walk script has a line for it.
- **Installing the prerequisites**, Apple's window for `xcode-select --install` among them.
- **Ubuntu**, all of it.

## Findings

Gaps in the tools the route relies on. None of them is fixed here.

The install command doesn't keep the installers it runs, so these come from reading each tool's `install.sh` in a clone of its main branch made earlier the same day. **They aren't the copies the run fetched.** Those came from main too, some hours later.

| Tool | Commit read |
|------|-------------|
| niwa | 6ee51e3b08edbd609adaccde3a9f07b45c1b43cd |
| koto | 72751e80cfa6a2155851d7916cea8c232d0ad3dc |
| shirabe | 53f83eece4ee7e19b3781ffac005995eb035a8b1 |

Each file was the one its clone had checked out: its Git object id is the one in the clone's index, and nothing else had been checked out there since cloning. It wasn't compared with the commit itself.

| Tool | What's missing |
|------|----------------|
| niwa, shirabe | The installer takes no version and always installs the latest release. koto's takes `--version=`. |
| niwa, koto, shirabe | No checksum for the install script was found, in the script or in the repository's README and workflows. koto's workflows record one for an old version, for its own tests. |
| niwa, koto, shirabe | The installer checks the program it downloads against the release's `checksums.txt`, but when the machine has neither `sha256sum` nor `shasum` it only prints a warning and installs anyway. The run printed no such warning. |
| niwa, shirabe | With `INSTALL_DIR` set, the `env` file goes in the folder's parent when the folder's name is `bin`, and in the folder itself otherwise. It names the folder it was given. |
| koto | With `KOTO_INSTALL_DIR` set, the program goes in that folder's `bin` and the `env` file in the folder itself. The `env` file ignores the override: it names `bin` under `KOTO_HOME`, or under `~/.koto` when that isn't set. |

The run set no install folder, so it shows none of the last two.

The run itself found two more:

- **Claude Code** cloned the plugin's marketplace over SSH in the first try and over HTTPS in the run on this page, where the machine's SSH files couldn't be read. So it seems to use SSH when a key GitHub accepts is there; that's inferred from those two runs. Neither showed a prompt. A key locked with a passphrase might raise one, against the README's "no prompt", and that wasn't tried. The walk script has the timer look for a key first.
- **niwa** writes `~/.config/niwa` and more of `~/.niwa` when it makes a workspace, and adds a `niwa` folder to Claude Code's plugin marketplaces. The README's table covers the install command only, and doesn't claim otherwise.

## What changed outside the private home

The machine's own bunki kept running as the same process. Names, sizes and times were listed before and after for its app, its data folder, its tools, the shell startup files, the top of the home folder, the top of the Claude Code folder and the parts of the Library where macOS keeps apps' files, and the plugin and marketplace lists were compared by checksum. No file's contents were printed.

- The app was unchanged. Files elsewhere did change. A listing can't show which program wrote a file; apart from the three below, they're all files that the machine's own programs, in use throughout, keep writing, so the run is taken not to have caused them.
- The plugin list never changed. The marketplace list changed once, 55 seconds before the first install began, and not after. By then the run had asked the real `claude` only for its version and its sign-in, both with the private configuration folder, so another Claude Code session on the machine most likely wrote it.
- **The window did write outside the private home.** macOS kept a preferences file and a recent-documents list for the second build's application id in the real home's Library. Both were new, both belonged to this run alone, and both were removed.
- **So did the bare Electron program.** It rewrote Electron's own preferences file, which was there already. Its size stayed the same and its time changed.

So the requirement that nothing outside the private home changes was met for bunki's and Claude Code's files, but not for those three.

### The first try

The first install ran without the fence, and all five items were `installed` in 18 seconds. Its marketplace clone went over SSH, although the private home held no key. On macOS `ssh` looks for keys in the account's own folder and not in `HOME`, so that clone most likely used the machine's own key, to read a public repository. The run was to use no one's credentials, so that try doesn't count. The run on this page used a new private home and the fence, and its clone went over HTTPS.

## Afterwards

The app was stopped by its process number, and everything else the run started ended by itself. A listing of every process on the machine, searched for the run's folder, then found none left, and the second build's port was free. The one niwa observer in that listing was the machine's own, started hours before the run. The private homes, both builds and the packages were then removed.
