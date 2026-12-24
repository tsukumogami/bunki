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
- **The install ran inside a fence, and only the install.** macOS's sandbox refused it any write to the machine's real home and any read of the SSH, Git and Claude Code files there. It didn't block the socket of an SSH agent. The windows, and the workspace niwa made and cloned from one of them, ran outside the fence. A first try, in another private home and without the fence, was set aside: see [the first try](#the-first-try).

## The steps

| README step | Result | Time | Prompts | Guess |
|-------------|--------|------|---------|-------|
| Before you install: the system | macOS 27.0 on Apple silicon, inside "macOS 15 or later" | none | none | none |
| Before you install: Claude Code, installed and signed in | installed, 2.1.357; signed out in the private folder, on purpose | none | none | none |
| Before you install: git and curl | both present; `xcode-select --install` wasn't run | none | not shown | none |
| Install: the one command | exit status 0, all five items `installed` | 17 s | none | two, both removed: [1 and 2](#guesses) |
| Open bunki | first the window naming the missing sign-in; after a restart with the stand-in, the chooser | about 3 s or more, then about 1 s: [how they were timed](#times) | none, but `open` wasn't used | none |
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

### The tools' installers on this machine

The three installers ran on this machine twice, in the first try and in the run on this page. The second run of the command skipped them. Times are UTC; the tools' are the log's start plus its count of whole seconds.

| Run | Command started | niwa | koto | shirabe |
|-----|-----------------|------|------|---------|
| First try | 19:11:31 | 19:11:34 | 19:11:36 | 19:11:39 |
| The run on this page | 19:13:51 | 19:13:54 | 19:13:57 | 19:14:01 |
| Second run of the command | 19:14:17 | skipped | skipped | skipped |

- **Shown by the logs and the listings:** each installer looked up its latest release, downloaded the version named above and said it was verifying the checksum. The programs and `env` files went into `.niwa`, `.koto` and `.shirabe` in the private home, and the lines into its `.zshenv`. The plugin's repository was cloned from GitHub into the private configuration folder.
- **Inferred from the scripts:** bunki's `install.sh` fetched each installer from the tool's main branch on `raw.githubusercontent.com`. Each installer asked `api.github.com` for the latest release and took the program and its `checksums.txt` from that release on `github.com`. Temporary files went to the run's own temporary folder.

At 19:17:09 a separate download of the three scripts, to read them, was refused by the machine's command rules. No installer ran after that, and nobody tried another way to download them.

**This run isn't the proof that the installers work.** That's the hosted `install-route` job, which runs `install.sh` with the tools' real installers in a fresh home. It passed in CI run 51418848441, jobs 158882345981 (Ubuntu) and 158882345834 (macOS), which tested commit a3cd0d46630f247462b9334f8fe7882892cb0d2e merged with `main` at b6e58fd. There `install.sh` ran each tool's own installer and got niwa 0.67.17, koto 0.60.1 and shirabe 0.76.1, the versions this run got. The app's own check accepted the three tools and the plugin, and a second run exited 0 and skipped them all.

That job's `claude` is a stand-in, so it proves the three installers and not the plugin step with a real Claude Code. The evidence for that step is the run on this page. If `install.sh` or anything under `packaging/` changes after a3cd0d4, a green run at the newer commit is needed. Neither had changed when this was written.

### Which `claude` each screen came from

| Screen | `claude` |
|--------|----------|
| The window naming the missing sign-in | the real one, signed out |
| The chooser, the make form and the New session form (steps 1 to 7) | the stand-in |

With the real `claude`, the window said "Claude Code isn't signed in. Run claude auth login in a terminal, then press Check again.", with `claude auth login` to copy and a **Check again** button. It had no **New session** button and no **Make a workspace** button, so it offered no start. With the stand-in in place, **Check again** cleared the message and both buttons appeared, without a restart.

The stand-in answers the version and the sign-in check and refuses everything else. The real `claude` ran four things only: those two checks and the two plugin commands the install command calls. The workspace was made by the real niwa.

No Claude Code session is known to have started, on evidence with two limits. The private configuration folder held no session files after either run of the install command, but those listings were taken before the windows opened. And the wrapper and the stand-in log only the calls that go through them; for the windows those were the version and the sign-in check, and Start wasn't pressed.

## Times

- **From the install command to the form ready for Start:** 2 minutes 16 seconds by the clock. That includes detours the README doesn't have: the second install, the signed-out window, a restart of the app and a mistake in the script driving the window. The steps before the install command took no time, since the prerequisites were there.
- **Waiting on the machine:** about 22 seconds or a little more: 17 for the install, about 3 or more for the first window and 2 for the workspace. The restart's 1 second isn't counted.
- **How the windows were timed:** from each start to the app's version and sign-in checks of `claude`, in whole seconds. The window itself wasn't timed, and it opens after those checks.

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
- **The web links** in the README and the guides. None was opened. The walk script has the timer open the README's.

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

- **Claude Code** looks at SSH before HTTPS when it adds the plugin's marketplace. In the first try it said it was cloning over SSH. In the run on this page, where the SSH files couldn't be read, it said SSH wasn't configured, cloned over HTTPS and finished, with no prompt and no stall: the whole plugin step took about 5 seconds.
  - **Someone with no SSH key at all:** not tested. The fenced run is the nearest thing to it, but there the files were unreadable, not missing. It suggests they'd get HTTPS and see nothing unusual.
  - **Someone whose key has a passphrase, or whose key GitHub doesn't know:** not tested. The first might see a prompt, against the README's "no prompt". The walk script has the timer look for a key first.
- **niwa** writes `~/.config/niwa` and more of `~/.niwa` when it makes a workspace, and adds a `niwa` folder to Claude Code's plugin marketplaces. The README's table covers the install command only, and doesn't claim otherwise.

## What changed outside the private home

The machine's own bunki kept running as the same process. Names, sizes and times were listed before and after for its app, its data folder, its tools, the shell startup files, the top of the home folder, the top of the Claude Code folder and the parts of the Library where macOS keeps apps' files, and the plugin and marketplace lists were compared by checksum. No file's contents were printed.

- The app was unchanged. Files elsewhere did change. A listing can't show which program wrote a file; apart from the three below, they're all files that the machine's own programs, in use throughout, keep writing, so the run is taken not to have caused them.
- The plugin list never changed. The marketplace list changed once, at 19:10:36 UTC, and not after. The first install began at 19:11:31. By the time of the change the run had asked the real `claude` only for its version and its sign-in, both with the private configuration folder. So it was most likely another Claude Code session on the machine that wrote it; that's inferred, not seen.
- **The window did write outside the private home.** macOS made a preferences file and a recent-documents list in the real home's Library under the second build's own application id, which was made up for this run. Both were removed. That the run had made them was known for the first by the listing, which didn't have it before, and by its time, while that build's window was open. For the second it was known by its name only: the listing didn't reach its folder, and its time wasn't written down.
- **So did the bare Electron program.** It rewrote Electron's own preferences file, which was there already. Its size stayed the same and its time changed. Every unpackaged Electron program shares that file, so a later run should leave this program out.

The run was meant to change nothing outside the private home. That was **not met** for those three files. For the machine's own bunki and Claude Code, no change that the run is known to have made was found in the names, sizes and times compared. That's as much as a listing can show.

### The first try

A first attempt most likely used an SSH key from outside the private home, and was discarded. That install ran without the fence, and all five items were `installed` in 18 seconds. Its marketplace clone went over SSH, although the private home held no key and `SSH_AUTH_SOCK`, which names an SSH agent, wasn't set. (In the run on this page that variable wasn't checked.) On macOS `ssh` looks for keys in the account's own folder and not in `HOME`, so the key was most likely the machine's own, used to read a public repository. That's inferred: no key file or SSH log was opened to check.

The run was to use no one's credentials, so that try doesn't count. The run on this page used a new private home and the fence, and its clone went over HTTPS.

## Afterwards

The app was stopped by its process number, and everything else the run started ended by itself. A listing of every process on the machine, searched for the run's folder, then found none left, and the second build's port was free. The one niwa observer in that listing was the machine's own, started hours before the run. The private homes, both builds and the packages were then removed.
