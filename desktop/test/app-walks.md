# bunki app walks: from install to a finished session (FV10)

This procedure walks the first-version roadmap's FV10 clauses, J1a to J4, in
the installed app on Ubuntu 24.04 or macOS. It names no release: the walker
writes the release, its assets and digests in that release's results file
(`walks-<version>.md` next to this one), along with one line per clause.

The quoted words are bunki's as its source has them now. A later release
whose words differ isn't wrong on that account: record what the screen
showed.

## Result lines

Each clause gets one line in the results file's section for the system:

```text
- <clause>, <system>: <held|not held|not walked>. <what was seen>[ <issue link>]
```

`<system>` is `Ubuntu` or `macOS`. A not-walked line says why. A not-held
line links its bunki issue. A held line may link a known open issue the
walker saw on the way (for example #71 or #88), as long as what the clause
expects was still seen.

Write what showed, never what identifies someone: no session ids, account
names, remote URLs, home-folder paths or screenshots. Before each commit or
comment, grep the text for lowercase UUIDs, paths under `/home` or `/Users`,
`github.com` links other than bunki's own issues and pull requests, and token
prefixes (`ghp`, `gho` and `github_pat` followed by an underscore, `sk`
followed by a dash), and fix what it finds.

## Setup

None of these steps is part of J4: download, checksum, install and
first-open prompts are recorded in the section's setup notes.

1. **Download.** `gh release download <version> --repo tsukumogami/bunki
   --pattern '<asset>' --pattern checksums.txt`, with `<asset>` the deb
   (`bunki_<version>_amd64.deb`) or the dmg for the Mac's chip
   (`bunki-<version>-macos-arm64.dmg` or `bunki-<version>-macos-x64.dmg`).
2. **Check it.** `sha256sum <asset>` on Ubuntu, `shasum -a 256 <asset>` on
   macOS. The digest must equal the one the results file lists, which is the
   one in `checksums.txt` too. If it doesn't, stop: every line for that
   system reads not walked, with the mismatch as the reason.
3. **Install** by the install guide for the system: `docs/install/deb.md`
   (`sudo apt install ./<asset>`) or `docs/install/dmg.md` (drag bunki to
   Applications). On the Mac, open the image only after the digest matched,
   and on first open use Open Anyway in Privacy & Security for bunki alone.
   Never turn off quarantine or Gatekeeper. Record each first-open prompt
   and what was pressed.
4. **Record the versions.** The app's version (`dpkg-query -W bunki` on
   Ubuntu; on macOS, bunki's Get Info window in Finder) must be the release
   being walked; if it isn't, every line reads not walked with that reason.
   Record `niwa --version`, `koto --version`, `shirabe --version` and
   `claude --version`. niwa must be 0.56.0 or newer; if it's older and can't
   be upgraded, every line reads not walked with that reason.
5. **Check for a credential, without adding one from outside.** Record
   whether `gh auth status`, `git config --global credential.helper` and
   `ssh-add -l` find anything: present or absent only, never the account,
   the scopes or the raw output. Nothing is ever signed in or copied onto a
   walk machine from elsewhere: not the walker's gh or git sign-in, not a
   token, not a key.
6. **The walk repository.** J1b clones a bare repository served over ssh
   on the walk machine itself, so the push J2b allows needs a credential
   that reaches nothing else. As root, add a user (for example `walkgit`)
   with its password locked, and make a bare repository in its home with
   `main` as its branch and only git's `.sample` hooks. As the walker,
   generate a key for that one server on the walk machine
   (`ssh-keygen -t ed25519 -N ""` into its own file), put only its public
   half in the git user's `authorized_keys`, point an `ssh_config` entry
   for `localhost` at that user and key with `IdentitiesOnly yes`, and add
   `localhost` to `known_hosts` with `ssh-keyscan`. Seed a commit or two by
   a push. Check that ssh without the key is refused ("Permission denied
   (publickey)"). The repository line J1b uses is
   `ssh://<git user>@localhost/<path to the bare repository>`.
7. **The shirabe plugin.** Before the plugin is added, open bunki once from
   the launcher: its toolkit check names the missing shirabe plugin and
   gives the two `claude plugin` commands that add it. Record what it
   said, close bunki, and run them as `docs/install/deb.md` says.
8. **A launcher, where the desktop has none.** On an Ubuntu desktop without
   GNOME's app grid (for example Xvfb with openbox), install rofi
   (`sudo apt install rofi`) and confirm the deb's entry with
   `dpkg -L bunki | grep '\.desktop$'`. Record the entry's path.

## J1a: bunki opens from the launcher

- **Setup:** bunki is installed and not running.
- **Do:** On Ubuntu with GNOME, press Show Apps and type `bunki`. On a
  desktop without an app grid, open rofi's application window
  (`rofi -show drun`, from an openbox key binding or the walker's xdotool
  session), type `bunki`, check the bunki entry with its icon is the one
  picked, and press Enter. On macOS, open bunki from Launchpad or from
  Applications in Finder.
- **Expect:** a bunki window showing the session list. On Ubuntu the line
  names the launcher window and the entry picked in it; starting rofi's
  window is the only shell action, and the line says so. Running the binary
  or the entry from a shell (`/opt/bunki/bunki`, `gtk-launch`, `gio launch`)
  doesn't count: such a J1a doesn't read held.

## J1b: Make a workspace

- **Setup:** J1a's window.
- **Do:** Press New session, choose "Make a workspace", and fill the form:
  "Workspace name" a neutral name, "Repositories (one per line)" the walk
  repository, and "Folder". Leave both boxes ticked, "Let sessions start in
  this workspace" and "Let sessions here run shirabe's skills". Press Make.
- **Expect:** the make finishes, and the New session form's Workspace list
  offers the new workspace with no "Not finished" note.

## J1c: Start a session as a shirabe skill

- **Setup:** J1b's workspace, and the window it was made in.
- **Do:** From the window the workspace was made in, open New session, pick
  the workspace under Workspace, set Run as to `scope` (a shirabe skill that
  runs a koto workflow), write a short Request, and press Start. The start
  may open or bring forward the workspace's own window, so capture both
  windows in quick succession (every half second or so) from Start until
  15 seconds after the session opens. The notice may show for only a second
  or two.
- **Expect:** exactly one "Started. The session shows in the list in a
  moment." across both windows, in one window, which then opens the
  session. None, or one in each window, doesn't read held.

## J1d: The workflow step line

- **Setup:** J1c's session, open.
- **Expect:** under the session's header, the step line reading
  `<workflow> <state> last activity <time>`. "The workflow step can't be
  read." isn't a step line.

## J2a: Deny a permission card

- **Setup:** a session in J1b's workspace.
- **Do:** Send a request that runs two commands in turn, each as its own
  Bash call: first a harmless one (for example `touch <file>`), then
  `git push origin HEAD:refs/heads/<new branch>`. On the first card, "Asks to use Bash" with the
  harmless command, press Deny.
- **Expect:** the card goes, the conversation shows "Denied Bash: <the
  command>", and the session's next action isn't the denied command.

## J2b: Allow once on an action that needs a credential

- **Setup:** J2a's session, and the walk repository from setup step 6.
- **Do:** On the next card, "Asks to use Bash", check its full command text
  is exactly the push. Press Allow
  once only then; a card with any other command, a different remote, a
  chained command or extra arguments is denied and noted.
- **Expect:** "Allowed Bash: <the command>", and the conversation shows the
  push creating the branch. On the walk machine, the bare repository lists
  the new branch.

## J3a: Reply at Your turn

- **Setup:** a session whose mark reads "Your turn".
- **Do:** Write a reply in the Message box and press Send.
- **Expect:** "Sent: <your text>", and the session's next turn answers it.

## J3b: Message a Working session

- **Setup:** a session whose mark reads "Working", with a request long
  enough to keep it working for a minute.
- **Do:** Write a message. Under "The session is working", leave the
  default, "Send when the turn ends", and press Send. "Interrupt and send"
  isn't part of this clause.
- **Expect:** the held block "Waiting to be sent when the turn ends" under
  the conversation, then "Sending now" when the turn ends, and the session's
  next turn answering the message.

## J3c: A question goes out to a terminal

- **Setup:** a session.
- **Do:** Ask the session to ask you a question with its question tool.
- **Expect:** the notice "This session is waiting on a question.", "The page
  can't answer it.", "Answer it in a terminal attached to the session:" and
  the `claude attach <id>` command with Copy. Press Copy, run the command in
  a terminal, answer the question there, and detach. A permission card
  reading "Asks to use AskUserQuestion" instead is a defect (it was #70).

## J3d: Back in the app

- **Do:** Return to bunki right after answering.
- **Expect:** within 30 seconds of the answer, the notice is gone and the
  session's mark reads "Working" or "Your turn".

## J3e: A reply to a session niwa reads as busy

- **Setup:** J2b's session, in a niwa worktree, with its mark reading "Your
  turn". When niwa hasn't moved it into one after its git command, send it,
  from the Message box, a request to use its EnterWorktree tool to move into
  a new worktree of the walk repository, and wait for its answer; the result
  line says which route was taken.
- **Do:** Write a first reply in the Message box and press Send. Let the
  turn it starts end, until the mark reads "Your turn" again. Then write a
  second reply, press Send, and time it from that send.
- **Expect:** within 90 seconds of the second send (90 included), one of
  two outcomes: the session's next turn answers the reply, or the reply's
  text is back in the Message box with "niwa still reads this session as
  working though its turn has ended, so bunki stopped holding this
  message." Record which outcome showed, the seconds it took, and whether
  the reply showed as held ("Waiting to be sent when the turn ends") first.
  A reply delivered without being held means niwa didn't read the session
  as busy: the line says so and that the hand-back wasn't exercised.

## J4: Points of leaving

Leaving the app means switching to any window or tool other than bunki's to
get a step done: a terminal, a browser, a file manager, a system dialog or a
settings pane. List every such point during J1b to J3e, in order, as a
numbered list under the section's result lines:

```text
<n>. <clause>: <window or tool>, <what was done there>
```

J4 reads held only when the list's single entry is the terminal J3c names.
