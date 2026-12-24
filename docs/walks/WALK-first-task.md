# Walk: a newcomer's first task, timed

Can someone who has never seen bunki go from the README to a running session in fifteen minutes, with nobody's help? This walk times one person doing it on a clean machine. It's done once on Ubuntu 24.04 and once on macOS 15, by hand.

[The dry run's record](RECORD-first-task-dry-run.md) covers what could be shown without a person and without a Claude Code sign-in. It stopped before **Start**.

## Before a walk

**The release has to be out.** The README's install command takes the latest release, so the walk needs the release the README names under "Status", or a later patch of it, published first. This prints the address of the latest one:

```bash
curl -fsSLI -o /dev/null -w '%{url_effective}\n' https://github.com/tsukumogami/bunki/releases/latest
```

**Open the README's web links once.** They weren't checked in the dry run. The timer opens each one before the walk, on another machine so the clean one stays clean, and writes down any that doesn't open or isn't what the README says. Two depend on the release:

- the v0.10.0 release link under "Status", which can't open before 0.10.0 is published;
- `https://github.com/tsukumogami/bunki/releases/latest/download/install.sh`, the address in the install command, which before then gives an older release's script or none. It downloads the script; don't run it.

**Two people take part.**

- **The walker** has never installed or used bunki. They read the README, starting from the project's page on GitHub, and nothing else: no install guide, no other page of the project, no search. They may follow the README's own link to a tool's setup page if they think they need it.
- **The timer** sets up the machine, runs the clock and fills in the record. The timer doesn't help, doesn't point at the screen and doesn't answer questions about bunki. When the walker asks something, the timer says "do what you think the page means" and writes the question down.

Before the clock starts, ask the walker to say out loud what they're unsure of. Each time they choose between two readings of the page, or do something it doesn't say, that's a guess: write down the step and what they did.

**The task** is the README's own: the plain request under "Start your first task", in a workspace made from `https://github.com/tsukumogami/bunki`. The repository is public, so it needs no GitHub account and no GitHub sign-in.

## The clock

| Point | When to write the time |
|-------|------------------------|
| **README opened** (start, 0:00) | the README is on the walker's screen |
| Install finished | the terminal shows the line starting `bunki: next:` and the prompt is back |
| Window open | bunki's window asks "Which workspace should this window show?" |
| Workspace made | the **New session** form is back, with `first-task` chosen under **Workspace** |
| Start pressed | the walker presses **Start** |
| **Running** (stop) | a second window opens for the workspace, its list on the left shows the new session, and the session's mark is Working |

The list draws a mark as a small shape with no word beside it. Working is a ring with an arc turning round it. The word itself is at the top of the conversation, which opens beside the list.

A short answer can be in before anyone looks. If the first mark the timer sees is Your turn, a filled gold diamond, stop the clock then and write that down. If it's any other mark, write down its word and the time, keep the clock running, and stop it at Working or Your turn; the walker does what they think the page means.

Also write down how long the walker waited on the machine: from pressing Enter on the install command to the install's end, from opening bunki to its window, from **Make** to the form coming back, and from **Start** to Running. The aim is under fifteen minutes in all, and under five of them waiting.

**Stop the walk early** at the first of these, and write down which one and the step it happened on:

- thirty minutes have passed;
- the walker says they'd give up here;
- the same step has failed twice;
- the only way on is something the README doesn't give, such as an answer from the timer.

A walk stopped early is a result. Don't fix the machine and carry on.

**Where the record goes.** Each system below ends with a blank record. Copy it into a new file under `docs/walks/` named for the walk, its system and its date, such as `RECORD-first-task-ubuntu-2027-01-15.md`, and add that file with a pull request. The repository is public, so put no names, accounts, host names or home folder paths in it.

## Ubuntu 24.04

### Start state

A clean install of Ubuntu 24.04 desktop on x86-64, with Claude Code installed and signed in, git and curl present, and none of bunki, niwa, koto, shirabe or the shirabe plugin. The timer runs these in a terminal, writes down anything that differs, and closes the terminal before the walker sits down.

| What | Command | What it should print |
|------|---------|----------------------|
| The system | `. /etc/os-release; echo "$PRETTY_NAME"; uname -m` | `Ubuntu 24.04` with a patch number, then `x86_64` |
| Claude Code | `claude --version` | 2.1.183 or later |
| Signed in | `claude auth status >/dev/null 2>&1; echo $?` | `0` |
| git and curl | `git --version; curl --version \| head -1` | a version for each |
| No bunki package | `dpkg -s bunki` | that it isn't installed |
| No tools on the path | `bash -lic 'command -v bunki niwa koto shirabe'; echo $?` | nothing, then a number other than `0` |
| No tool folders | `ls -d ~/.niwa ~/.koto ~/.shirabe` | "No such file or directory" three times |
| No plugin | `grep -c shirabe ~/.claude/plugins/installed_plugins.json` | `0`, or that the file doesn't exist |
| No SSH key | `ls ~/.ssh` | no key file; if there is one, write that down |

### Record

Copy this for each walk. The README names one prompt for Ubuntu: the administrator password.

- Date:
- Ubuntu version, machine and network:
- bunki release:
- Claude Code version:
- Start state differed in:

| Point | Time | Guesses | Prompts the system showed |
|-------|------|---------|---------------------------|
| README opened | 0:00 | | |
| Install finished | | | |
| Window open | | | |
| Workspace made | | | |
| Start pressed | | | |
| Running | | | |

- Waiting on the machine, in all:
- Questions the walker asked:
- Stopped early, at which step and why:

## macOS 15

### Start state

A clean install of macOS 15 on Apple silicon or Intel, with Claude Code installed and signed in, Apple's command line tools (which bring git) and curl present, and none of bunki, niwa, koto, shirabe or the shirabe plugin. The timer runs these in Terminal, writes down anything that differs, and closes Terminal before the walker sits down.

| What | Command | What it should print |
|------|---------|----------------------|
| The system | `sw_vers -productVersion; uname -m` | `15` with a minor number, then `arm64` or `x86_64` |
| Claude Code | `claude --version` | 2.1.183 or later |
| Signed in | `claude auth status >/dev/null 2>&1; echo $?` | `0` |
| git and curl | `xcode-select -p; git --version; curl --version \| head -1` | a folder, then a version for each |
| No bunki app | `ls -d ~/Applications/bunki.app /Applications/bunki.app` | "No such file or directory" twice |
| No tools on the path | `zsh -lic 'command -v bunki niwa koto shirabe'; echo $?` | nothing, then a number other than `0` |
| No tool folders | `ls -d ~/.niwa ~/.koto ~/.shirabe` | "No such file or directory" three times |
| No plugin | `grep -c shirabe ~/.claude/plugins/installed_plugins.json` | `0`, or that the file doesn't exist |
| No SSH key | `ls ~/.ssh` | no key file; if there is one, write that down |

### Record

Copy this for each walk. The README names no prompt for macOS, so any prompt written here is a finding.

- Date:
- macOS version, machine and network:
- bunki release:
- Claude Code version:
- Start state differed in:

| Point | Time | Guesses | Prompts the system showed |
|-------|------|---------|---------------------------|
| README opened | 0:00 | | |
| Install finished | | | |
| Window open | | | |
| Workspace made | | | |
| Start pressed | | | |
| Running | | | |

- Did macOS refuse to open the app as unverified, or ask to confirm it? (yes or no, and its exact words):
- Waiting on the machine, in all:
- Questions the walker asked:
- Stopped early, at which step and why:
