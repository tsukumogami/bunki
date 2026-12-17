# bunki app walks: from install to a finished session (FV9, FV10, FV15)

This procedure walks the first-version roadmap's FV10 clauses, J1a to J4,
and FV15 clause 1, J5a to J5e, in the installed app on Ubuntu 24.04 or
macOS, and FV9, J6a to J6f, which walks the install itself on Ubuntu 24.04
only, since the owner cut macOS walks. It names no release: the walker
writes the release, its assets and digests in that release's results file
(`walks-<version>.md` next to this one), along with one line per clause.

The quoted words are bunki's as its source has them now. A later release
whose words differ isn't wrong on that account: record what the screen
showed.

## Result lines

Each clause gets one line in the results file's section for the system:

```text
- <clause>, <system>: <held|not held|not walked|cut by the owner (<date>)>. <what was seen>[ <issue link>]
```

`<system>` is `Ubuntu` or `macOS`. A line has one of four values: held, not
held, not walked, or cut by the owner (<date>). The fourth is for a route or
a system the roadmap's owner cut, and always carries the date of the
owner's decision; it never stands for a gap the walker left, which reads not
walked. A not-walked line says why. A not-held
line links its bunki issue. A held line may link a known open issue the
walker saw on the way (for example #71 or #88), as long as what the clause
expects was still seen.

Write what showed, never what identifies someone: no session ids, account
names, remote URLs, home-folder paths or screenshots. Before each commit or
comment, grep the text for lowercase UUIDs, paths under `/home` or `/Users`,
`github.com` links other than issues and pull requests in tsukumogami's
public repositories (bunki's, tsuku's and the rest), and token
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

## J5: A long conversation, newest first (FV15 clause 1)

J5a to J5e walk FV15 clause 1 as it stands since #157: a conversation reads
newest first, with no order control in its header, and the three ways a
long conversation reads: every agent message shows (J5c), agent messages
render as Markdown (J5d) and Earlier messages loads the window before the
one shown (J5e). Each gets a result line, as above, in the results file's
section for the system.

### J5 setup

1. **Install and open.** Close every bunki window left from an earlier
   walk with its close button and check no bunki process is left. Download,
   check and install the release's package as setup steps 1 to 4 say,
   quoting the install command run, and open bunki from the launcher as J1a
   does, naming the entry picked. Record whether a default web browser is
   set (`xdg-settings get default-web-browser`). Run `gh auth status`,
   `git config credential.helper` and `ssh-add -l`, and for J5, unlike
   setup step 5, record what each printed, so a reader can see nothing was
   there; if any output names an account, a scope or a path, write
   present instead. No credential is brought in: the conversation needs
   none, and the session runs on the Claude Code sign-in the walk machine
   already holds.
2. **Make the long conversation.** Press New session, pick a workspace,
   leave Run as on a Plain request, and ask for numbered notes, each a
   message of its own followed by one tool call that changes nothing, for
   example: "Write 30 short notes, 'Note 1 of 30' to 'Note 30 of 30', each
   as its own message, and after each one call Read on CLAUDE.md with a
   limit of 3. Then write a one-paragraph summary." When the session's
   turn ends, send the next batch through the Message box, numbering on
   from where it stopped, until at least 60 notes are written across at
   least two turns. A Read the session can't run, or one denied, still
   counts as a tool call. If the session has no tool the request names,
   ask again with one it has before any note is written. Allow each
   permission card once, or Deny it; both leave a tool call in the record.
3. **The Markdown message.** In the last turn, ask the session to end with
   one message holding a level-two heading, a bulleted list, bold text,
   inline code, a fenced code block, a small table, an https link (for
   example `[example](https://example.com)`) and the HTML tag
   `<kbd>Enter</kbd>`.
4. **Count from the record.** In the session's own record (its transcript
   file, not bunki), count the turns, the distinct numbered notes and the
   tool calls, and find a note written between two tool calls of one turn.
   Record the counts and that note's number, and any number skipped or asked
   for again.
5. **The header.** Open the conversation and record what its header holds.
   Record that Earlier messages shows at the old end, since the
   conversation is longer than the window bunki sends.
6. **The DevTools port, after the launcher checks.** J5a, J5d and the
   visual part of J5b are read in the window opened from the launcher.
   Then close it and start `/opt/bunki/bunki` from a shell with only the
   launcher's environment (`env -i` with `HOME`, `USER`, `LOGNAME`,
   `DISPLAY` and `PATH=/usr/bin:/bin`) plus `--remote-debugging-port=<port>`,
   and read the page over the DevTools protocol on the walk machine itself.
   J5b's scroll position and J5e's positions are read there. If no port
   listens, J5b reads not walked with that reason.

Before each check, open the conversation afresh: select another session,
then this one again, so it starts on the latest window.

### J5a: Newest first, with no order control

- **Setup:** the long conversation, opened afresh.
- **Expect:** from the top under the header, the Message box and Send,
  then any permission card or hand-off notice, then Show tool calls, then
  the items with the newest at the top, and Earlier messages below them.
  The header holds no Oldest first / Newest first control. The line gives
  the order from the top, names the first and last note in the window and
  says whether a card or notice showed. It reads held only when the Message
  box comes first, the items run newest to oldest downward, Earlier
  messages is below them and the header has no order control.

### J5b: A conversation opens at the top

- **Do:** In the DevTools run, open another session, scroll the main region
  (the column the conversation sits in) one wheel step, select the long
  conversation, and read that region's `scrollTop` over the DevTools
  protocol right after the switch and again a second later. The visual
  reading comes from the launcher's window.
- **Expect:** `scrollTop` reads 0 both times, with the Message box and the
  newest note in view. The line gives both readings. It reads held only
  when both are 0.

### J5c: Every agent message shows

- **Do:** Press Earlier messages until it's gone and the record's first
  request shows at the bottom.
- **Expect:** every numbered note from 1 to the last written, in order,
  the one written between two tool calls included. The line gives how many
  notes were written (from the record), how many showed and which, if any,
  were missing. It reads held only if none was missing.

### J5d: Markdown renders

- **Setup:** the Markdown message from J5 setup step 3.
- **Do:** Look at each element, then click the link.
- **Expect:** the heading as larger text with no `#`, the list as bullets
  with no leading `-`, bold text without asterisks, inline code in the code
  face without backticks, the code block as a block without its fences, the
  table as a grid without pipes, and the link as its text without brackets
  or parentheses; `<kbd>Enter</kbd>` as literal text. After the click,
  bunki's window stays on the conversation; record what the system did with
  the link (a browser opened, or nothing opened because none is set). It
  reads held only if no element shows its marks, the tag shows as literal
  text and the window stays on the conversation.

### J5e: Earlier messages

- **Do:** Open the conversation afresh and press Earlier messages until
  it's gone. Note the numbers on either side of each seam, where the loaded
  items meet the ones already shown. In the DevTools run, read the main
  region's `scrollTop` right before and right after one press.
- **Expect:** each press loads the window before the one shown, at the old
  end below the items, and the numbers across each seam run on with no gap
  or repeat. The view doesn't move: `scrollTop` reads the same before and
  after the press. The line gives where the loaded items went, the numbers
  either side of the seam and both `scrollTop` readings. It reads held only
  if the loaded items went below, no seam has a gap or repeat and the view
  didn't move.

The FV15 clause 1 line under the results file's clause quote reads held
when J5a and J5b both held, not walked when either was not walked and
neither was not held, and not held otherwise, naming the sub-clause. FV15
clause 1 asked for a setting; since #157 the clause is read as newest first
being the only order, which J5a checks. Under
it go one line each for #140, #141 and #142, from J5c, J5d and J5e.

## J6: FV9, installing and opening on Ubuntu

J6a to J6f walk FV9: bunki installed by each written route on Ubuntu 24.04,
opened from the launcher, and read for its prompts, its renderer's sandbox,
the tsuku notice, a long conversation, the tool check and what's left after
the close. J6 is walked on Ubuntu only: the owner cut macOS walks, and the
routes the owner cut read `cut by the owner (<date>)` in the results file
rather than being walked. Each route's steps, its prompts and the toolkit
minimums are in its install guide under [`docs/install/`](../../docs/install/);
J6 points to them and copies none.

### J6 setup

1. **The machine.** A machine kept for walks, on Ubuntu 24.04, that didn't
   build the package: J6 changes sudo and niwa and puts both back, and
   purges bunki between routes. Record the point release, the kernel, the
   display and `sysctl kernel.apparmor_restrict_unprivileged_userns`.
2. **The tools.** niwa, koto, shirabe and Claude Code installed at or above
   the minimums the install guides list, the shirabe plugin added as the
   guides say, and tsuku installed (from [tsuku.dev](https://tsuku.dev)) at
   or above the version `docs/install/tsuku.md` names. Record each version;
   one that wasn't read is written "not read", never filled in.
3. **sudo asks for a password.** Where sudo is passwordless, as on a cloud
   image, add a sudoers drop-in that asks for a password for the walker and
   set one, then `sudo -k` and check `sudo -n true` says a password is
   required. Remove the drop-in once the last route is walked and check
   `sudo -n true` works again.
4. **The launcher.** On a desktop without GNOME's app grid (for example
   Xvfb with openbox), open rofi's application window, `rofi -show drun
   -show-icons`, started with an empty environment and
   `PATH=/usr/bin:/bin`, as a launcher starts it. Type `bunki`, check the
   one bunki entry with its icon is the one picked, and press Enter. That
   stands in for the guides' app grid step. Running the binary or the entry
   from a shell doesn't count.
5. **The reset, before the first route and between routes.** Check no
   bunki process is left (`ps`, as J6f reads it), purge the package or
   remove the tsuku install, remove `~/.config/bunki`, and check
   `/opt/bunki`, `/etc/apparmor.d/bunki`, the deb's and tsuku's launcher
   entries and `~/.local/share/bunki` are all absent.

Write no home path, user name or host name from the machine into the
results: a home path becomes its `~/` form, and a quoted prompt that names
the user, such as sudo's, is written with `<user>` in its place
(`[sudo] password for <user>:`). Summarize `ps`, journal and needrestart
output rather than quoting it.

### J6a: The tsuku route

- **Do:** In a login shell, run the install command in
  `docs/install/tsuku.md` and answer each question as the guide says.
  Read the system journal over the install's minutes for any `sudo` run.
  Then open bunki from the launcher (setup step 4).
- **Readings:** every question in the order it came, with the answer;
  every line the guide doesn't list; the notice printed at the end, beside
  the guide's; the journal; the launcher entry; the time the window
  opened; and the renderer's command line and `Seccomp` field
  (`/proc/<pid>/status`), with the sysctl's value.
- **Expect:** only the questions the guide lists, no sudo, the install
  command the only terminal step, the notice as the guide gives it, and a
  bunki window from the launcher. While the sysctl reads 1 the renderer
  runs with `--no-sandbox`, as `docs/install/tsuku.md` says this route
  does; the line says so and isn't read as sandboxed.
- **Result line:** `- J6a, the tsuku route, Ubuntu: <value>. <command>; <entry>; opened at <time>.`,
  then under it the three items J6b shows.

### J6b: The .deb

- **Do:** Download and check the package by `docs/install/deb.md`, install
  it with the guide's command, and open bunki from the launcher.
- **Readings:** the check's output; every question and prompt in the order
  it came, with the answer; every line the guide doesn't list; the launcher
  entry; the time the window opened; and the sandbox: no `--no-sandbox` on
  any bunki command line (`ps`), a broker or zygote process present, the
  renderer's `Seccomp` field reading 2 (`/proc/<pid>/status`), and its own
  user, pid and network namespaces (`/proc/<pid>/ns`, against the shell's).
- **Expect:** only the prompts the guide lists, a bunki window from the
  launcher, and all four sandbox readings.
- **Result line:**

  ```text
  - J6b, the .deb, Ubuntu: <value>. <command>; <entry>; opened at <time>.
    - Asked: <each question, in order, with the answer>.
    - The guide lists: <the guide's prompts, in order>.
    - Also printed: <output the guide doesn't list, each with its issue or "the machine's own">.
  ```

### J6c: The install script

- **Do:** Run the command in `docs/install/install-script.md` in a login
  shell, then open bunki from the launcher.
- **Readings:** as J6b, with the script's own lines, among them the one
  saying how it checked its download.
- **Expect:** as J6b.
- **Result line:** as J6b, with `the install script`.

A route reads held only when every question it asked is one its guide
lists. Output the guide doesn't list that asks nothing doesn't change the
verdict: it's named under "Also printed" with its issue, or as the
machine's own when it comes from the machine and not bunki or tsuku.
Output that asks something makes the route not held.

### J6d: A long conversation

- **Setup:** a session holding at least 300 numbered messages.
- **Do:** Open bunki from the launcher and see the session list in its own
  window. Open the session, press Earlier messages until it's gone and the
  record's start shows, then scroll from the first message to the last.
  Count the items with DevTools as J5 setup step 6 does.
- **Expect:** every numbered message drawn, in order, none missing. The
  line names the route, the count, how the session was scrolled, and the
  missing numbers or none.

### J6e: niwa missing and too old

- **Do:** Move niwa off the path and check it's absent from the login
  shell's path (`command -v niwa`) and from every folder bunki's tool check
  searches. Open bunki from the launcher and read the tool-check page's
  niwa row. Then put a niwa older than the minimum `docs/install/` gives in
  its place and do it again. Each time, check no bunki-core runs. Put the
  usual niwa back.
- **Expect:** each time, the page names niwa, what was found and the
  minimum, and no bunki-core process runs. The line quotes both rows,
  names the older niwa's version and the route, and says niwa was restored.

### J6f: The close

- **Do:** After each route, close the window with its close button and
  sample `ps` every half second for at least 2 seconds for a process whose
  command is `bunki` or `bunki-core`, leaving out `bunki-core hook`
  processes, which belong to a session.
- **Expect:** none. The line gives, per route, the close time and the first
  and last sample times; a time the notes lack reads "not read".

### J6 and FV9's clauses

The results file quotes each of FV9's six Evidence clauses and, under it,
an Ubuntu line naming the sub-clauses it rests on and a macOS line reading
cut by the owner with the decision's date. An Ubuntu line reads held when
each sub-clause it rests on reads held, not held naming each one that
doesn't, and names any part of the clause the owner cut.

| FV9 clause | Rests on |
|---|---|
| 1, asked for exactly what the steps say | J6a, J6b, J6c |
| 2, each route, the launcher, tsuku's one command | J6a, J6b, J6c, naming the routes cut |
| 3, a sandboxed renderer and the tsuku notice | J6a (the notice), J6b, J6c, naming the routes cut |
| 4, the long conversation | J6d |
| 5, niwa missing and too old | J6e |
| 6, no process after the close | J6f |
