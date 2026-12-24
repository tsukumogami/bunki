# Walk: a newcomer's first task

Can someone who has never seen bunki go from the README to a running session, with nobody's help? Two things answer that: a check that runs on GitHub's machines, and a walk by hand for the part the check can't reach. Neither has a time limit.

## What the hosted check covers

The [`Published install` workflow](../../.github/workflows/published-install.yml) runs the README's install command, as printed, against the latest published release, on a clean Ubuntu and a clean macOS runner. It passes when the app, niwa, koto, shirabe and the plugin are reported installed and the installed app's own check accepts them. It runs after each release, every day and by hand, and its summary says how long the command took. That's a figure to watch, not a limit.

Claude Code is a stand-in there, so it doesn't show a real sign-in, the plugin's real download, a session starting or how the README reads to a person. Its macOS runner is whichever version GitHub offers as the latest, which the summary names, so it may not be macOS 15.

[The dry run's record](RECORD-first-task-dry-run.md) covers the window's steps up to **Start**, on macOS.

## What is left to a person

Do this on a clean Ubuntu 24.04 or macOS 15 machine: a clean install, a new virtual machine or, on a Mac, a fresh user account with every other account logged out. It has git, curl and a Claude Code that's installed and signed in, and it has never had bunki, niwa, koto, shirabe or the plugin.

1. Open the [README](../../README.md) and do what it says, up to and including "Start your first task". Use no other page. The command installs the [latest release](https://github.com/tsukumogami/bunki/releases/latest), so if the README's "Status" names a newer version, read the README at the latest release's tag instead.
2. Write down each **guess**: a step where you chose between two readings, or did something the page doesn't say.
3. Write down each **prompt the system shows**. On Ubuntu the README names the administrator password. On macOS it names none, so note whether macOS refused to open the app as unverified, and its exact words.
4. Press **Start**. The walk is done when the window lists the new session as Working, or as Your turn if the answer came first.

Stop where the only way on is something the README doesn't give. A walk that stops early is a result too.

## The record

Put what happened in a new file under `docs/walks/` named for the walk, its system and its date, such as `RECORD-first-task-ubuntu-2027-01-15.md`, and add it with a pull request. Give the system and its version, the kind of machine, the bunki release, the Claude Code version, and for each README step the result, the guesses and the prompts.

The file is public: it holds no names, accounts, host names or home folder paths.
