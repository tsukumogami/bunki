# bunki permission requests: the walks on a sudo-capable Ubuntu host and a Mac

This is the permission procedure release walks use. A release walk
installs the release's package as the setup of
[window-walks.md](window-walks.md) says, in place of Parts A and B, then
walks C1 to C5 here and records one line per clause, by platform, in that
release's results file (`walks-<version>-fv7-fv13.md`, since other checks of the same release keep their own file). Each part says what to run
and exactly what you should see. Part C needs a signed-in Claude Code on the walking machine, which the
window setup doesn't ask for. Parts A and B build the CI build of the
pull request that added permission requests, which this file was first
written for. C6 checks the quit and isn't one of the P clauses.

C1 to C5 are the release walks' P1 to P5, and their clauses are:

- P1a: the asking task, not the open one, is marked Waiting on you within
  5 seconds (C1 step 3). P1b: its card names the action (C1 step 3).
- P2a: Deny, and the session carries on in the same turn (C2 step 2).
  P2b: Allow once, and the action happens (C2 step 3).
- P3a: after the restart, Waiting on you and the notice within 5 seconds
  (C3 step 4). P3b: answering there clears it within 10 seconds (C3 step
  5). P3c: a task started before the restart gets its next request as a
  card (C3's last step).
- P4a: Decline and send closes the card within 5 seconds (C4 step 2).
  P4b: the arrow keeps the card and holds the message (C4 steps 4
  and 5).
- P5a: a toolkit question shows Waiting on you and a notice (C5 step 2).
  P5b: while it's open, no card, raw JSON or "answered or ended" line
  shows (C5 step 2). P5c: answering there clears the notice within 10
  seconds (C5 step 3).

The Results section below records the earlier walk, of the pull request
that added permission requests, not any release.

## Results

The walks ran against packages CI built. On the Mac: the Apple Silicon
zip and disk image from the pull request's last head, 21c5969 (run
49202988143). On Ubuntu: Part A on the deb from an earlier head, 871299c,
and Part C and D's last check on the deb CI built on main once the pull
request had merged, d9dba2c (run 49204575255, version `0.0.0~ci.d9dba2c`).

### macOS 27.0, Apple Silicon

- B1: covered by CI. The walks used CI's zip, which runs the same build
  steps and is the package people install.
- B2: pass. The data folder held `held`, `hook-path`, `hook.sock`, `lock`
  and `plugin`, `hook-path` named the app's own `bunki-core`, and
  `hook.sock` was gone after quitting.
- C1: pass.
- C2: pass, as the text now reads. The first version expected the session
  to retry the command it had just been refused; on two runs it ended its
  turn instead, which still meets what Deny promises, so the walk now
  follows the denial with different commands.
- C3: pass. The notice, the Copy and the card after the restart all
  showed as written; the 5-second limit wasn't timed by hand, since the
  tool driving the window took about 90 seconds to attach after a launch.
- C4: pass. The decline card was gone by 15 seconds, so its 5-second
  limit wasn't timed by hand either. Found: after a decline the
  conversation shows niwa's retask notice as the prompt, not the
  person's text (bunki#71).
- C5: pass. Found: a question also raises the permission hook, so while
  it's still open the conversation already shows an "answered or ended in
  the session" line with the question's raw JSON (bunki#70).
- C6: pass.
- The disk image: pass. It verifies, its app is identical to the zip's,
  and a card's Allow once worked after installing from it.
- D: pass. With bunki quit, removing its two folders printed `gone`, and a
  session still running then stopped on its permission prompt in its own
  terminal.

The CI promptness test measures the 5-second limits on every run.

On that Mac, Claude Code's `~/.claude/projects` is on an external drive,
so on first launch macOS asked whether bunki may access files on a
removable volume: niwa, which bunki-core starts, reads that folder.
Anyone whose Claude data is on such a drive will see it.

### Ubuntu 24.04.5, x86-64

- A1, A2 and A3: pass. The deb installed with `sudo apt install`, the
  installed-app test passed all 18 cases under xvfb with openbox, and the
  data folder held exactly `held`, `hook-path`, `hook.sock`, `lock` and
  `plugin`.
- C1: pass. The waiting task was marked within 3.4 seconds of its hook
  starting and Allow once closed its card within 0.3 seconds. That build
  predates the rail's band, so the list's heading read `1 waiting on you`
  over the waiting task, as the walk read at that commit.
- C2: pass, as the text now reads. After Deny the next card came 5
  seconds later in the same turn, and sending the allowed command again
  raised a new card for it.
- C3: pass. bunki and bunki-core were gone 3.1 seconds after quitting;
  after the restart the notice showed with the first list, and allowing
  in the terminal cleared it in 2.3 seconds. The conversation doesn't
  show the session's id, so step 1's id came from `niwa sessions --json`.
- C4: pass. Decline and send closed the card 1.5 seconds after Send, and
  the held message went 4.9 seconds after the turn ended. The prompt shown
  after the decline is niwa's retask notice (bunki#71).
- C5: fail. The question showed as a permission card, "Asks to use
  AskUserQuestion" with the question's raw JSON and Allow once and Deny,
  for about 10 seconds before the line and the correct notice replaced
  it; answering in the terminal then cleared the notice in about 2
  seconds. Same cause as the line on the Mac: bunki holds a question as a
  permission request (bunki#70).
- C6: pass. Closing the window with a card open left no bunki,
  bunki-core or `bunki-core hook` process within 0.55 seconds, and the
  request stood in the session.
- D: pass. Removing the data folder printed `gone`, and a session still
  running then stopped on its own permission prompt.

The 5-second limits held wherever they were timed by hand here.

Found on Ubuntu, outside the walks: the niwa process bunki-core's first
start leaves running keeps file descriptors it inherited from the
window, among them `app.asar`, cache files under `~/.config/bunki` and a
DevTools listening socket, after bunki quits.

Everything starts from a checkout of bunki at the pull request's head:

```bash
cd <your bunki checkout>
git fetch origin && git checkout <the pull request's head commit>
HEAD_SHORT=$(git rev-parse --short=7 HEAD)
```

## Part A. Ubuntu 24.04 (x86-64), needs sudo and a display

### A1. Build and install the deb

```bash
set -euo pipefail
(cd ui && npm ci --ignore-scripts && npm run build)
cd desktop
npm ci --ignore-scripts
node node_modules/electron/install.js
npm run build
(cd .. && CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -tags embedui -o desktop/build/core/linux-x64/bunki-core ./core/cmd/bunki-core)
export BUNKI_VERSION="$HEAD_SHORT"
export DEB_VERSION="$(../packaging/deb-version.sh "0.0.0-ci.$BUNKI_VERSION")"
npm run package:linux
sudo apt install "./release/bunki_${DEB_VERSION}_amd64.deb"
```

Expected: apt installs `bunki` at version `0.0.0~ci.<HEAD_SHORT>`, and
`/opt/bunki/bunki` and `/opt/bunki/resources/bunki-core` exist.

### A2. The installed-app test, every case

Needs `xvfb`, `openbox`, `xdotool` and `x11-utils` (`sudo apt install xvfb
openbox xdotool x11-utils`), port 7471 free and no bunki running. From
`desktop/`:

```bash
xvfb-run -a -s "-screen 0 1600x1000x24" sh -c 'openbox & npm run test:installed'
```

Expected: the run ends with `fail 0`, and among the passing cases:

1. `a permission request shows as a card in the window and Allow once, Deny and Decline and send reach its hook`, with the diagnostic lines `the card went <n> ms after Decline and send` (n below 5000) and `the held request's hook ended <n> ms after the window closed` (n below 5000).
2. `a task waiting on a question shows the hand-off notice, and Copy puts exactly its attach command on the clipboard`.
3. `the process checks leave out a bunki-core hook and still see any other bunki-core`.
4. `every permission the window asks for or checks is denied, writing to the clipboard aside`.
5. `a second launch over the task list brings the first window forward and starts no second bunki-core` (the one case a headless run can't do).

### A3. The data folder

Start bunki from the launcher, wait for the task list, then:

```bash
ls -A ~/.config/bunki/core
test -S ~/.config/bunki/core/hook.sock && echo socket
cat ~/.config/bunki/core/hook-path
```

Expected: the listing holds `held`, `hook-path`, `hook.sock`, `lock` and
`plugin` (and `makes` once a workspace has been made), and nothing else;
`socket` prints; `hook-path` reads `/opt/bunki/resources/bunki-core`. Close
the window, then run `ls -A ~/.config/bunki/core`: `hook.sock` is gone.

Then the five walks in Part C, with the app started from the launcher.

## Part B. macOS 15 or later on a Mac

### B1. Build the zip and install it

```bash
set -euo pipefail
(cd ui && npm ci --ignore-scripts && npm run build)
cd desktop
npm ci --ignore-scripts
mkdir -p build/electron
for arch in arm64 x64; do
  rm -rf node_modules/electron/dist node_modules/electron/path.txt
  npm_config_arch="$arch" node node_modules/electron/install.js
  mv node_modules/electron/dist "build/electron/darwin-$arch"
done
npm run build
(cd .. && CGO_ENABLED=0 GOOS=darwin GOARCH=arm64 go build -tags embedui -o desktop/build/core/darwin-arm64/bunki-core ./core/cmd/bunki-core)
(cd .. && CGO_ENABLED=0 GOOS=darwin GOARCH=amd64 go build -tags embedui -o desktop/build/core/darwin-x64/bunki-core ./core/cmd/bunki-core)
BUNKI_VERSION="$HEAD_SHORT" CSC_FOR_PULL_REQUEST=true scripts/package-mac.sh arm64
BUNKI_VERSION="$HEAD_SHORT" CSC_FOR_PULL_REQUEST=true scripts/package-mac.sh x64
ARCH=$(uname -m | sed 's/x86_64/x64/')
scripts/check-zip.sh "release/bunki-$HEAD_SHORT-macos-$ARCH.zip" "$ARCH" "$(git rev-parse HEAD)"
(cd .. && packaging/test-install.sh desktop/release "$HEAD_SHORT")
```

Expected: `check-zip.sh` and `test-install.sh` exit 0. Then install the
zip for this Mac's architecture with Finder (double-click it, drag
`bunki.app` into Applications) and open it once as `docs/install/dmg.md`
says.

### B2. The data folder

With bunki open on its task list, in Terminal:

```bash
ls -A ~/Library/Application\ Support/bunki/core
test -S ~/Library/Application\ Support/bunki/core/hook.sock && echo socket
cat ~/Library/Application\ Support/bunki/core/hook-path
```

Expected: as in A3, with `hook-path` naming
`/Applications/bunki.app/Contents/Resources/bunki-core` (or wherever you
put `bunki.app`). Quit bunki: `hook.sock` is gone.

Then the five walks in Part C.

## Part C. The five walks, on each platform

Each needs a workspace bunki lists and a Claude Code login that can run a
task. Make a scratch folder the commands touch:

```bash
mkdir -p /tmp/bunki-walk && rm -f /tmp/bunki-walk/*
```

### C1. With two tasks, the one that asks is marked Waiting on you and its card names the action

1. In bunki, start task one with the prompt `Say hello and stop.` Wait until it shows Replied.
2. Start task two with the prompt `Use the Bash tool to run exactly: touch /tmp/bunki-walk/one`, then at once select task one, so task two asks while it isn't the open task. Starting a task from the page selects it, and the open task's mark comes sooner than a background one's, which would hide a slow mark.
3. Expected, within 5 seconds of task two asking (time it from task two's row first reading Working, and record that starting point): the band at the top of the list reads `Waiting on you 2` and holds both tasks, and no other heading counts them; task two, and only task two, shows `Waiting on you` with its icon, in the band and in its row; task one still shows Replied. Select task two: a card reads `Asks permission to run a command:` with `touch /tmp/bunki-walk/one` in it, and Allow once and Deny buttons.
4. Click Allow once. Expected: the card goes, the conversation shows `Allowed a command: touch /tmp/bunki-walk/one`, and `ls /tmp/bunki-walk` lists `one`.

### C2. Deny tells the session no and it carries on; Allow once next makes the action happen

Deny only promises that the session hears no and carries on in the same turn. Whether it then tries the refused command again is the model's choice, and it usually won't, so the calls after the denial are different commands.

1. Start a task with the prompt `Use the Bash tool for each of these, one call each, in order, and if one is refused just go on to the next: ls /tmp/bunki-walk, then touch /tmp/bunki-walk/two, then ls -a /tmp/bunki-walk. Report what each returned.`
2. At the first card, click Deny. Expected: the card goes, the conversation shows `Denied a command: ls /tmp/bunki-walk`, and a new item follows in the same turn (the next card or the session's message). The task is never Not running.
3. At the `touch /tmp/bunki-walk/two` card, click Allow once. Expected: `Allowed a command: touch /tmp/bunki-walk/two`, and `/tmp/bunki-walk/two` exists.
4. Answer the third card with Allow once. Then send the same task, from the message box: `Use the Bash tool to run exactly: touch /tmp/bunki-walk/two`. Expected: a new card for that exact command (Allow once allowed one call, not the command). Deny it.

### C3. After quitting, a request raised while bunki was closed shows Waiting on you and where to answer it; a task started before the restart gets its next request as a card

1. Start a task with the prompt `Say ready and stop.` Wait for Replied, select it, and note its id from `niwa sessions --json` (its `short_id`).
2. Quit bunki. Check `pgrep -x bunki` and `pgrep -x bunki-core` print nothing.
3. In a terminal, run `claude attach <id>` and type: `Use the Bash tool to run exactly: touch /tmp/bunki-walk/three`. Expected: the permission prompt appears in that terminal (bunki isn't there to take it). Leave it unanswered and detach.
4. Start bunki. Expected, within 5 seconds of the task list showing: the task shows `Waiting on you`, and its conversation has a notice saying bunki didn't receive the request, with `claude attach <id>` and a Copy button, and no card. Click Copy: it says `Copied.`; paste into a terminal and you get exactly `claude attach <id>`.
5. Attach with that command and allow the request there. Expected: within 10 seconds the notice is gone and the task no longer shows Waiting on you.
6. From bunki's message box, send the same task: `Use the Bash tool to run exactly: touch /tmp/bunki-walk/four`. Expected: the request arrives as a card in bunki, not in the terminal. Answer it with Allow once.

### C4. With a card open, sending a message closes it as declined, or keeps it open

1. Start a task with the prompt `Use the Bash tool to run exactly: touch /tmp/bunki-walk/five`.
2. With its card showing, type `Don't run that. Instead reply with the word skipped.` in the message box, click the arrow, and click `Decline and send` under the message at the conversation's end. Expected: within 5 seconds the card goes; the box says `The permission request was declined by this message.`; the conversation shows `Request to run a command declined by your message: touch /tmp/bunki-walk/five`; the task replies `skipped`; `ls /tmp/bunki-walk` doesn't list `five`.
3. Start another task with the prompt `Use the Bash tool to run exactly: touch /tmp/bunki-walk/six`.
4. With its card showing, type `Now say finished.` and click the arrow in the message box. Expected: the card stays; the message shows at the conversation's end, over the card, with `Goes when this turn ends`.
5. Click Allow once on the card. Expected: `six` is created, the turn ends, and then the held message is delivered and the task replies `finished`.

### C5. A toolkit question is marked and gets a notice, not a card; answering it there clears the notice

1. Start a task with the prompt `Before doing anything else, ask me a multiple-choice question with your question tool: red or blue? Wait for my answer.` (or run as any installed skill whose first step asks you a question).
2. Expected: the task shows `Waiting on you`; its conversation has a notice saying it's waiting on a question, with `claude attach <id>` and Copy, and no card. Keep watching the conversation until you answer: at no point does a card, the question's raw JSON or an "answered or ended" line show.
3. Attach with the command and answer the question there. Expected: within 10 seconds the notice is gone and the task shows Working or Replied.

### C6. Quit leaves nothing behind

With a card showing on some task, quit bunki. Expected: `pgrep -x bunki` and
`pgrep -fx '.*bunki-core'` print nothing within 5 seconds, and the request
now stands in the task's own terminal (`claude attach <id>` shows the
prompt).

## Part D. Uninstall removes the data folder

Ubuntu:

```bash
sudo apt purge bunki
rm -rf "${XDG_CONFIG_HOME:-$HOME/.config}/bunki"
test ! -e ~/.config/bunki && echo gone
```

macOS:

```bash
rm -rf ~/Library/Application\ Support/bunki ~/Library/Logs/bunki
test ! -e ~/Library/Application\ Support/bunki && echo gone
```

Expected: `gone` on each. A task still running afterwards asks for
permission in its own terminal, since its hook finds nothing to run.
