# bunki

[![CI](https://github.com/tsukumogami/bunki/actions/workflows/ci.yml/badge.svg)](https://github.com/tsukumogami/bunki/actions/workflows/ci.yml)

A desktop app for starting agent tasks and following each one through, built on
[koto](https://github.com/tsukumogami/koto),
[shirabe](https://github.com/tsukumogami/shirabe) and
[niwa](https://github.com/tsukumogami/niwa).

## Status

This page describes
[bunki 0.16.0](https://github.com/tsukumogami/bunki/releases/tag/v0.16.0).
[The releases page](https://github.com/tsukumogami/bunki/releases/) lists
every release and its files.

bunki's window lists your agent sessions, one line each with its state in a
word: Working, Waiting on you, Replied, Will resume, Stuck, Not running, Session
gone or Can't tell. It shows each one's conversation. From it you can start a
session, send it a message, and answer its permission requests and its
questions. A `Bash` request shows the command, says when it asks to run outside
the sandbox, and has a labelled line for each of the background setting, the
timeout and the description that it sets. A `Write` request shows the file's
path and content, and either one lists last any field bunki doesn't know.
[How bunki works](docs/bunki-core.md) has the details.

## Before you install

You need:

- Ubuntu 24.04 desktop on x86-64, or macOS 15 or later on Apple silicon or
  Intel.
- Claude Code 2.1.183 or later, installed and signed in.
  [Its setup page](https://docs.anthropic.com/en/docs/claude-code/setup) shows
  how to install it. In a terminal, `claude --version` gives the version,
  `claude auth status` says whether you're signed in, and `claude auth login`
  signs you in. If you use a key or token from an environment variable, run
  `claude auth login` too: bunki doesn't pass it on to its sessions.
- git and curl. On Ubuntu this installs both:

  ```bash
  sudo apt-get update && sudo apt-get install -y git curl
  ```

  macOS comes with curl. This installs git, with Apple's command line tools:

  ```bash
  xcode-select --install
  ```

  It opens a window from Apple. Follow it, and wait until it says the software
  was installed before you go on, which can take a long time. If it says the
  tools are already installed instead, there's nothing to wait for.

### What the install changes

The install command brings the app and what it works with: niwa, koto,
shirabe, and shirabe's plugin for Claude Code. These are the places it can
write to:

| Path | What goes there |
|------|-----------------|
| `/opt/bunki` | on Ubuntu, the app, installed as the package `bunki`, which also adds an entry to the app grid, a `bunki` command and an AppArmor profile |
| `~/Applications/bunki.app` | on macOS, the app |
| `~/.niwa` | niwa, in `~/.niwa/bin` |
| `~/.koto` | koto, in `~/.koto/bin` |
| `~/.shirabe` | shirabe, in `~/.shirabe/bin` |
| `~/.claude` | the shirabe plugin, which Claude Code installs |
| `~/.claude.json` | Claude Code's own state, which it may write whenever it runs |
| `~/.zshenv` | a line for each of niwa, koto and shirabe, when your shell is zsh |
| `~/.bashrc` | the same lines, when your shell is bash and the file exists |
| `~/.bash_profile` | the same lines, when your shell is bash; created when neither it nor `~/.profile` exists |
| `~/.profile` | the same lines, when your shell is bash, the file exists and `~/.bash_profile` doesn't |

The lines in the shell startup files let a new terminal find the tools. bunki
finds them either way. A tool you already have at a version bunki accepts is
left as it is. On Ubuntu, if an earlier version of the script installed bunki
under `~/.local/share`, that copy is removed.

## Install

One command installs everything. It ends with a line each for the app, niwa,
koto, shirabe and the plugin, saying what happened to it. If a line says
`failed`, run the command on that line before you open bunki.

On the way, niwa, koto and shirabe may each tell you to restart your shell or
run a line. bunki doesn't need you to. The last line says to open bunki from
your applications; [Start your first task](#start-your-first-task) shows how.

### Ubuntu

In a terminal, run:

```bash
curl -fsSL https://github.com/tsukumogami/bunki/releases/latest/download/install.sh | bash
```

The only thing it asks for is your administrator password, which `sudo` needs
to install the app's package. Nothing shows as you type it, and `sudo` may ask
again if the download is slow.

### macOS

In Terminal, run:

```bash
curl -fsSL https://github.com/tsukumogami/bunki/releases/latest/download/install.sh | bash
```

It shows no prompt: no password, and no question from macOS.

### What the command checks

It compares the app's download with the release's `checksums.txt` and installs
nothing when they differ. niwa, koto and shirabe come through their own
install scripts, fetched over HTTPS from each project's main branch. Those
scripts aren't pinned to a version or checked against a checksum.

[The install script's guide](docs/install/install-script.md) shows everything
it prints, how to upgrade and how to uninstall.

## Start your first task

You'll make a workspace, a folder with its own copy of a repository, and start
a session in it that reads this README.

To open bunki on Ubuntu:

1. Press the Super key, which is the Windows key on most keyboards.
2. Type `bunki`.
3. Press Enter.

To open bunki on macOS, run this in Terminal. It opens the same app as the
bunki icon in your applications:

```bash
open ~/Applications/bunki.app
```

Then, on both:

1. The window asks "Which workspace should this window show?". Press
   **Make a workspace**.
2. The **New session** form opens. Press its **Make a workspace** button too:
   this one opens the fields for the new workspace.
3. In **Workspace name**, type `first-task`.
4. In **Repositories (one per line)**, type
   `https://github.com/tsukumogami/bunki`.
5. Leave the folder and the ticked boxes as they are, and press **Make**.
   bunki shows the repository being cloned. When it's done, the
   **New session** form comes back with your workspace chosen.
6. In **Run as**, choose **Plain request** if it isn't already chosen.
7. In **Request**, type
   `Read README.md and tell me in three sentences what this project does. Don't change any files.`
8. Press **Start**.

If a band across the window says Claude Code may not be signed in, you can
start a session all the same. If it doesn't start, or says it isn't signed in,
run `claude auth login` in a terminal.

A window for your workspace opens on the session. The word at the top of its
conversation is Working until the answer is in, then Replied, with the
answer below it. The list shows the same word beside the session's name.
Closing the window doesn't stop the session.

The other choices in **Run as** are shirabe's skills. Some of them finish by
opening a pull request, and for those bunki shows a notice when GitHub's `gh`
command is missing or signed out. The notice never stops a start.

## Alternatives to the install command

These routes install bunki alone. niwa, koto, shirabe and the plugin are then
yours to install, and each guide gives the commands and lists the prompts
you'll see.

- [The .deb](docs/install/deb.md), on Ubuntu: download the package and install
  it with apt.
- [The .dmg](docs/install/dmg.md), on macOS: drag bunki to Applications. macOS
  asks you to confirm the app the first time you open it.
- [tsuku](docs/install/tsuku.md), on both: installs for your user, without
  sudo. On Ubuntu 24.04 it runs bunki without Chromium's sandbox, and the
  guide says why.

Two more are written but not available yet:

- [The apt repository](docs/install/apt.md), on Ubuntu. It isn't published yet.
- [Homebrew](docs/install/homebrew.md), on macOS. The cask isn't published yet.

## Contributing

See the organization's
[contributing guide](https://github.com/tsukumogami/.github/blob/main/CONTRIBUTING.md).
Every pull request runs the checks in `.github/workflows/ci.yml`, a draft only
the Linux ones until it's marked ready.
[How bunki works](docs/bunki-core.md) says how to build and run it from a
clone. [The owner's checklist](docs/release/owner-setup.md) covers what the
project's owner sets up for releases.

## License

[Apache License 2.0](LICENSE)
