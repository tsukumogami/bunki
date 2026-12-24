# Walk: a newcomer's first task, timed

Can someone who has never seen bunki go from the README to a running session in fifteen minutes, with nobody's help? This walk times one person doing it on a clean machine. It's done once on Ubuntu 24.04 and once on macOS 15, by hand.

[The timer's page](TIMER-first-task.md) is the walk itself, for both systems: who takes part, which machines count, the start state and its checks, the links to open, the walker's rules, the clock, when to stop and the blank record. Those rules live there and nowhere else. This page is for the person who arranges a walk: what to do before handing that page to a timer, and what to do with the record that comes back.

[The dry run's record](RECORD-first-task-dry-run.md) covers what could be shown without a person and without a Claude Code sign-in. It stopped before **Start**.

## Before a walk

**The release has to be out.** The README's install command takes the latest release, so publish the one the README names under "Status" before you hand out the page. This prints the address of the latest one:

```bash
curl -fsSLI -o /dev/null -w '%{url_effective}\n' https://github.com/tsukumogami/bunki/releases/latest
```

The timer checks it again on the day, in [Open the links](TIMER-first-task.md#4-open-the-links).

**Give the timer the page and nothing else.** It's written for someone who doesn't know the project. If a timer has to ask you something, the page has a gap: fix it there.

**The task** is the README's own: the plain request under "Start your first task", in a workspace made from `https://github.com/tsukumogami/bunki`. The repository is public, so the walk doesn't depend on anyone's GitHub account.

## After a walk

The timer sends you the filled-in record. Read it against [what it mustn't hold](TIMER-first-task.md#9-send-it-back) before it goes anywhere public.

Then put it in a new file under `docs/walks/` named for the walk, its system and its date, such as `RECORD-first-task-ubuntu-2027-01-15.md`, and add that file with a pull request. File a walk that was stopped early the same way.
