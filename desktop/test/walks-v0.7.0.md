# bunki v0.7.0 walks: FV11 results

The first-version roadmap's FV11, walked on bunki v0.7.0 on Ubuntu 24.04
against niwa 0.60.0: the page's tokens and type in light and dark, its marks
in greyscale, its words and its gold, the session tree beside niwa's own
lineage, a failed lineage read, the home view, the fonts offline, the
tree's order by dispatch role, its collapse controls, the tool calls'
shortcut and a renamed session. The steps are J7a to J7k in
[app-walks.md](app-walks.md). The owner cut macOS walks from this roadmap
on 2026-12-16, so every clause's macOS line reads cut by the owner, never
not held or not walked. Times are UTC, on 2026-12-18. Screenshots were
taken at each visual reading and kept outside the repository; what they
showed is written out below.

## Release

Release v0.7.0, published 2026-12-17 at 23:07:46. Each digest below equals
GitHub's `digest` for the uploaded asset.

| Asset | sha256 |
|-------|--------|
| `bunki-0.7.0-linux-x64.tar.gz` | `18c1bd566305cd6eea943b9f7d180f3319965da5a6fe5b33269af9941dce73c5` |
| `checksums.txt` | `1083a847f47c078d5edc69d2818c87624457ddad6ec4ae2de173f1c71031c375` |

The walk installed with tsuku, not the .deb: `tsuku install -y
tsukumogami/bunki@0.7.0` (tsuku 0.16.3), which checks the tarball against
`checksums.txt` itself. The walker also downloaded the tarball and
`checksums.txt` from the release and found the tarball's sha256 equal to
its line in `checksums.txt`, and the installed `bunki` and `bunki-core`
equal to the ones in the tarball. tsuku's install reported bunki 0.7.0;
`tsuku list` wasn't read separately.

## Ubuntu 24.04

Setup: the Ubuntu 24.04.5 LTS KVM guest of the earlier walks, kernel
6.8.0-155-generic, with an Xvfb display (1600 by 1000) running openbox, so
no GNOME session. The guest didn't build the package. Versions: niwa 0.60.0
(installed with `tsuku install -y tsukumogami/niwa@0.60.0`, first on the
path, with the earlier niwa 0.56.0 left behind it under `~/.local/bin`),
shirabe 0.67.0, Claude Code 2.1.348 and tsuku 0.16.3; koto not read. The
v0.6.0 deb from the earlier walk was removed (`sudo apt-get remove -y
bunki`) and its data folder, `~/.config/bunki`, moved aside before the
install. tsuku printed bunki's sandbox notice and the two warnings and the
note already filed as [tsuku#2871](https://github.com/tsukumogami/tsuku/issues/2871)
and [tsuku#2872](https://github.com/tsukumogami/tsuku/issues/2872).

Credentials: none was brought into the guest, from the walker or anywhere
else. gh isn't installed there, `git config --global credential.helper`
was empty, and `ssh-add -l` found no agent. Nothing under `~/.claude` or
`~/.claude.json` was read. The sessions ran on the Claude Code sign-in the
guest already held from earlier walks, used as it was.

The launcher: bunki was opened at 01:08:02 from rofi's application window,
`rofi -show drun -show-icons`, started with an empty environment and
`PATH=/usr/bin:/bin`; `bunki` was typed and the one entry "bunki", tsuku's,
with its icon, picked. The window asked for a workspace, and the walk
workspace was picked. That launcher window gave the readings of J7d, J7f,
J7i and J7k and the first tree of J7h. At 01:13:29 it was closed and the
same entry's command started with the same empty environment plus
`--remote-debugging-port`, listening on the guest's loopback; DevTools
scripts on the guest read the page there for J7a, J7b, J7c, J7e, J7g, J7j
and the later tree of J7h. J7a's dark reading and J7g each started that
DevTools run again.

Retake after review: review questioned J7a, J7g and J7h, J7a for having
no system-level switch to dark, J7g for computed families the notes hadn't
kept, and J7h for an expected order worked out after the app was read. The
walker went back to the guest the same night, from 01:50 to 02:05, and
retook those three readings in DevTools runs started from the launcher's
command with the same empty environment; nothing else was walked again.
Every walk session was stopped with `niwa stop` at about 01:50 first.

The walk workspace: made with `niwa workspace make` from a bare repository
on the guest itself, with no remote, and `trust_instances = true` added
under its `[claude]`. Its sessions, in creation order:

- a director, top level, later stopped (the stopped director);
- a manager, top level, dispatched from the walker's shell so it has no
  parent (the older manager without a director);
- a second manager, top level, later stopped (the stopped manager);
- a worker, top level, later stopped (the stopped worker);
- a worker with no manager (the worker without a manager);
- a session dispatched with no `--dispatch-role`, which `niwa sessions
  --json` reports with `dispatch_role` `none` (the role-less session);
- a director, top level and kept running until about 01:50 (the running
  director), which
  dispatched a manager, which dispatched a worker: three levels;
- a manager, top level (the newer manager without a director), which
  dispatched two workers; the first of them dispatched a worker of its own,
  and the second was later renamed;
- from bunki's New session form, three plain requests, which niwa reports
  with no role: one that ran three Bash commands and stopped on a
  permission request (the permission session), one that runs a 20-minute
  `sleep` (the long-running session) and one that asks the person a
  question (the question session);
- for the retake, a director, top level, with no children, dispatched at
  01:54:58 with `niwa dispatch --dispatch-role director` in the default
  permission mode (the childless director). The walker first tried to wake
  the running director and the newer manager without a director with a
  `niwa retask`, and niwa refused both with `invalid-record`: their launch
  records carry the permission mode `auto`, which niwa says a resume can't
  order. That is niwa's behaviour for sessions launched in auto mode, not a
  bunki defect, and it changed no reading.

Every session but the role-less one and the three plain requests was
started with `niwa dispatch --detach --json --interactive
--keep-alive=false --permission-mode <mode> --name <name> --dispatch-role
<role>`. Each parent dispatched its children itself, by running a script of
its dispatch lines from its own Bash tool in auto permission mode, so niwa
recorded the link as observed. The question and the permission request
were raised by top-level sessions started from the form, not inside a tree
as the walk's workspace asks (J7 setup step 2 now says to start them from the
form, since only a start bunki makes carries its permission hook); J7j read
them there.
At the first reading the running managers' group held the two managers without a director,
made three minutes apart (01:01:42 and 01:04:51), and the running
workers' group, with the sessions of no role in it, held five made
between 01:02:44 and 01:19:22. At the retake the Not running directors'
group held the stopped director and the running director, made 01:01:38
and 01:03:13, and the running workers' group the role-less session and
the worker without a manager, made a second apart.

The states: Not running by `niwa stop` on the stopped director, the
stopped manager and the stopped worker, run over `ssh -tt` since it needs
a terminal (each printed that the session was busy though bunki showed it
at its turn). Unknown by pausing bunki-core with `SIGSTOP` from 01:23:03
to 01:23:33 and resuming it. Refused by moving the stopped manager's niwa
instance folder aside and sending it a message from its conversation at
01:21:06; the folder was put back at 01:29.

Left as found, after the retake: the four sessions it woke or dispatched
stopped with `niwa stop` at about 02:05, as every other walk session
already was; no GTK settings file left in the guest; the colour scheme at
`default`, its starting value; iptables' and ip6tables' output chains
accepting with no rule in them; and `niwa` the wrapper tsuku installed. The
childless director remains as a Not running session record in the walk
workspace.

- J7a, Ubuntu: held. Dark was set through `GTK_THEME=Adwaita:dark`, the
  GTK theme the app runs under, because the guest has no
  xdg-desktop-portal, so the gsettings route couldn't reach any app; a full
  desktop session with the portal wasn't tried. The manager read GTK_THEME
  as the system's theme for this clause. DevTools run. Second retake, at
  the manager's request, at about 03:00: `gsettings set
  org.gnome.desktop.interface color-scheme prefer-dark` (it read back
  `'prefer-dark'`), then the app quit and started again from the launcher's
  command, once with its empty environment and once with the session bus's
  `DBUS_SESSION_BUS_ADDRESS` and `XDG_RUNTIME_DIR` added: `prefers-color-scheme:
  dark` read false both times and every token kept its light value. The
  guest runs no GNOME session and has no xdg-desktop-portal installed, the
  service Chromium reads that setting through, so it never reached the app.
  The colour scheme was put back to `default`, and the app started again
  with `GTK_THEME=Adwaita:dark` in its environment: `prefers-color-scheme:
  dark` read true and all 61 custom properties of the page's token sheet
  computed to its dark block's values, which a page test holds to the
  design's, `--knock` to the dark surface `#141C30`. A last
  start with neither read light again, and the app was left running so.
  The app followed the GTK theme each time it was set and each time it
  was taken away. Light: the
  desktop's `org.gnome.desktop.interface color-scheme` at `default`, its
  starting value; the page's `prefers-color-scheme: dark` read false. Dark:
  at the retake, GTK 3's `settings.ini` with `gtk-theme-name=Adwaita-dark`
  and `gtk-application-prefer-dark-theme=1` was written and the app started
  again from the launcher's command with its empty environment at 01:57;
  `prefers-color-scheme: dark` still read false. GTK 4's `settings.ini`
  with the same lines was added and the app started again at 01:57:36: still
  false. The guest's Xvfb and openbox display runs no settings daemon
  (neither xsettingsd nor gnome-settings-daemon) and no
  xdg-desktop-portal, so GNOME's colour scheme can't reach Chromium there;
  `color-scheme` is `default` and unread without a portal, which is why
  GTK's theme set dark for the verdict. Both
  files were removed at 01:57:55. The dark readings below come from the
  earlier start at 01:25:50 with GTK's theme setting `GTK_THEME=Adwaita:dark`
  in the app's own environment, where `prefers-color-scheme: dark` read
  true; it was GTK's theme for the app's start, counted as the system's
  GTK theme under the manager's reading, not DevTools emulation. Light was the starting setting, not switched to. In each
  mode, 48 of the design's 49 tokens computed to exactly the design's
  value, and the 49th, `--knock`, which the design defines as
  `var(--surface)`, computed to the surface's value: `#FFFFFF` in light and
  `#141C30` in dark. The table below lists each colour token; the type and
  space tokens (`--f-display`, `--f-ui`, `--f-mono`, `--s-1` to `--s-7` and
  `--r-1` to `--r-3`) were equal in both modes. The body's family computed
  to Zen Kaku Gothic New (the design's `--f-ui`), the wordmark drew in
  Shippori Mincho B1 (`--f-display`), and M PLUS 1 Code (`--f-mono`) was
  among the faces the page loaded (J7g). Layout, compared from the walk's
  screenshots with the design's The window · tree, The window · nothing
  selected and The window · flat, dark: the rail with the band over the
  tree and its branch lines, the home view's counts and its Waiting on you
  list with New session under it, and the top bar with the wordmark and the
  workspace, as drawn; differences seen are parts of those views FV11
  doesn't ask for: no role chip beside a coordinator's name, no search
  field in the top bar, the Not running sessions listed one by one rather
  than folded into one line, and no running managers' rows on the home
  view. CI run 50162513102 on the v0.7.0 commit `ae9731c`: the ui job's
  steps "Contrast" (`npm run contrast`) and "Contrast check catches every
  planted failure" (its self-test) both succeeded.
- J7b, Ubuntu: held. DevTools run, read from greyscale crops of each
  header (screenshots converted with ImageMagick `-colorspace Gray`). Working,
  the long-running session: a ring with a heavier arc, "Working". Your turn,
  the permission session after its request was allowed: a solid diamond,
  "Your turn". Not running, the stopped director: a hollow circle, "Not
  running". Unknown, every session while bunki-core was paused: a dotted
  ring with a dot inside, "Unknown", with "Lost connection to bunki." over
  the page. Refused, the stopped manager after its instance folder was
  moved aside: a dashed circle with a slash, "Instance gone", with "This
  session's niwa instance is gone, so it can't take messages." and niwa's
  detail line under the header. The question session's Waiting on you, a
  diamond with an exclamation mark knocked out, read apart from all five.
  Five shapes, five words.
- J7c, Ubuntu: held. DevTools run. The page's visible text plus every
  `title`, `aria-label`, `placeholder`, `alt` and `aria-description`, the
  buttons' and fields' values and the document title, searched for `tasks?`
  as a whole word in any case on the home view, the conversation of the
  running director's worker, the New session form, the flat list and the
  home view again: no line found on any of them. The band, "Waiting on you"
  with its count, sat at the top of the rail's list, above the Sessions
  heading. With the permission session's request waiting, its card's top
  edge computed to `--waiting-fill` (`#F4B92B`), the fill of the band's
  count pill; the band's entries take `--rail-waiting` (`#F6C453`) on their
  left edge over `--rail-waiting-tint`. A sweep of every visible element's
  computed colours against the gold tokens, on that conversation and on the
  home view with the card in place, found gold on the band's heading, its
  count (fill and text), its entries' edges and tints, the permission
  card's top edge, and the Your turn and Waiting on you marks (in the rail,
  the conversation header and the home view's entries). Nothing else
  computed to a gold token. Gold appears only on the band, the card's edge
  and those two marks. FV11 names the visual design, which draws the Your
  turn and Waiting on you marks in gold as the same "waits on you" signal
  shown on one session, so the clause's "gold used nowhere else" is read as
  nowhere but those four places; the manager settled that reading after
  [bunki#174](https://github.com/tsukumogami/bunki/issues/174) asked it.
- J7d, Ubuntu: held. Launcher window, 01:08:35 and 01:08:46, and again in
  the DevTools run. Five links drawn, each with a branch line from parent
  to child: the running director over its manager, that manager over its
  worker, the newer manager without a director over both its workers, and
  the first of those workers over its own worker. At the retake,
  `niwa lineage list --json` run in the walk workspace at 01:55:50 named
  exactly those five parents and no parent for any other session, and the
  tree read over DevTools at 01:56:22 drew each of the five under the parent
  it names, at the levels J7h gives. (The plain `niwa lineage list` read at
  the walk's end named the same five, each `observed`.) The running director, at its turn, showed
  both in the band and at the head of its tree, as did the newer manager
  without a director. Flat listed every session in one run with the band
  still on top, and Tree brought the tree back.
- J7e, Ubuntu: held. DevTools run. With the tree on screen, tsuku's `niwa`
  wrapper was replaced from 01:21:25 to 01:22:01 by a stand-in that exits 1
  for `niwa lineage` and hands every other call to niwa 0.60.0 by its full
  path. The rail read "The session tree can't be read for this workspace."
  under the workspace's name, every session showed as a top-level row with
  no branch line and no collapse control, and nothing of the tree was left;
  the band's entries lost "started by you", and the band held every session
  at its turn, 12, since with no lineage no session at its turn is drawn
  under the one that dispatched it; with the tree read, the band leaves
  those out, which is why J7f's home view, at 01:12, counted 5. From 01:22:01 the same stand-in failed `niwa sessions`
  instead, a side reading: the page said it was reading niwa's session
  records directly, and didn't mark the sessions Unknown. The wrapper was
  put back at 01:22:43, byte for byte equal to the copy kept, and the tree
  returned with its branch lines and controls (screenshot just after).
- J7f, Ubuntu: held. Launcher window, around 01:12. With a session
  selected each time (the running director's worker, then the worker
  without a manager), Esc, a second click on the selected row and a click
  on the wordmark each brought back the home view. Its top read "0 working
  · 5 waiting on you", then the Waiting on you list of the five sessions at
  their turn, then New session. Some entries' closing lines were blank, the
  defect filed as [bunki#170](https://github.com/tsukumogami/bunki/issues/170).
- J7g, Ubuntu: held. DevTools run, at the retake. iptables and ip6tables
  rules accepting loopback and established traffic and rejecting every
  other outbound packet were added at 01:27:40 and again at 02:01:42, each
  time with their removal scheduled first; a request to github.com then
  failed. The app was started with them in place, at 01:27:42 and, as the
  only bunki process, at 02:01:58. Both times `document.fonts` reported
  loaded Zen Kaku Gothic New 400, 500 and 700, M PLUS 1 Code 400 and
  Shippori Mincho B1 700, the design's three families, and the page loaded
  no resource from outside bunki's own origin. Computed families at the
  retake: the body Zen Kaku Gothic New; the headings (the wordmark's
  heading, the band's heading, Sessions, a workspace group's name and the
  home view's heading) Zen Kaku Gothic New, and the conversation header's
  Shippori Mincho B1; the wordmark button Shippori Mincho B1; code text,
  the `<code>` "/rename" in the renamed worker's conversation (02:03) and
  the rows' ages, M PLUS 1 Code. Each is a loaded face. github.com was
  still unreachable at 02:03:12; the scheduled removal ran at about 02:04:12,
  leaving the output chains accepting with no rule, and github.com answered
  again.
- J7h, Ubuntu: held. DevTools run, at the retake. With every walk session
  stopped, the walker woke three top-level sessions with a `niwa retask`
  at 01:54 (the older manager without a director, the worker without a
  manager and the role-less session, each back at its turn) and dispatched
  the childless director at 01:54:58. Expected, written at 01:55:50 before
  the app was read, from `niwa sessions --json` (`dispatch_role` and
  creation time) and `niwa lineage list --json` (a session with no parent is
  top level), with a session counted running when a Claude Code process had
  its instance folder as its working folder, since niwa reports no process
  state: running, the childless director; the older manager without a
  director; the role-less session, then the worker without a manager; Not
  running, the director with its tree (the running director of the earlier
  readings), then the stopped director; the newer manager without a director
  with its tree, then the stopped manager; the question session, the
  long-running session and the permission session, then the stopped
  worker. Twelve top-level rows. Shown at 01:56:22, with the rail switched
  from its stored Flat to Tree: those twelve rows in exactly that order,
  the director's manager and that manager's worker under the director at
  levels two and three, and the manager's two workers under it at level
  two with the first worker's own worker at level three. They match. The
  role-less session sat in the workers' group, above the worker without a
  manager made a second before it. Newest first was seen in the running
  workers' group and in the Not running directors', managers' and workers'
  groups. The band held the four running sessions at their turn.
- J7i, Ubuntu: held. Launcher window, around 01:11. Collapse controls
  showed on every node with children and on no other: at the top level on
  the running director and the newer manager without a director, at the
  second level on the director's manager and on the manager's first worker;
  the third level's leaves had none. Collapsing the director hid its whole
  subtree and its row read "+2"; collapsing the manager's first worker hid
  its own worker and read "+1". Expanding each brought the subtree back as
  before.
- J7j, Ubuntu: held. DevTools run. The permission session's conversation,
  after it ran three Bash commands and stopped on a permission request,
  opened with "Show tool calls (Ctrl+O)" and no tool call shown. Ctrl+O at
  01:17:13 showed "3 tool calls: Bash" and turned the label to "Hide tool
  calls (Ctrl+O)"; Ctrl+O at 01:17:16 hid them. The permission card ("Asks
  to use Bash" with its command, Allow once and Deny, the gold top edge)
  showed both times. In the question session's conversation, Ctrl+O at
  01:20:09 turned the label to "Hide tool calls (Ctrl+O)" and at 01:20:12
  back, with the hand-off notice ("This session is waiting on a question. The page can't answer
  it.", with the `claude attach` command and Copy) shown both times.
- J7k, Ubuntu: held. Launcher window. A message sent through `niwa retask`
  reached the newer manager's second worker as text, not as the command, so
  the walker attached to it with `claude attach` in tmux and typed
  `/rename` with a new name, around 01:10; Claude Code answered that the
  session was renamed. `niwa sessions --json` then gave a `current_name`
  of the new name beside the unchanged `session_name`. At 01:10:33 its tree
  row under the manager and its conversation header both read the new name.

Colour tokens, design and page, per mode (each page value equal to the
design's, `--knock` by the value it refers to):

| Token | Light | Dark |
|-------|-------|------|
| `--canvas` | `#F1F3F7` | `#0C1222` |
| `--surface` | `#FFFFFF` | `#141C30` |
| `--sunken` | `#E5E9F0` | `#090E1A` |
| `--line` | `#CDD3DE` | `#2B3756` |
| `--line-strong` | `#7C879B` | `#6F7DA0` |
| `--ink` | `#131F3A` | `#E8ECF5` |
| `--ink-2` | `#404C66` | `#B6C0D6` |
| `--ink-3` | `#5A667E` | `#93A0BB` |
| `--accent` | `#2B4EAD` | `#9DB8FF` |
| `--on-accent` | `#FFFFFF` | `#0C1222` |
| `--accent-tint` | `#E3EAFB` | `#1E2C55` |
| `--working` | `#2B4EAD` | `#9DB8FF` |
| `--working-tint` | `#E3EAFB` | `#1E2C55` |
| `--waiting` | `#7A4E00` | `#F6C453` |
| `--waiting-mark` | `#B97A00` | `#F6C453` |
| `--waiting-fill` | `#F4B92B` | `#F4B92B` |
| `--on-waiting-fill` | `#2B1D00` | `#2B1D00` |
| `--waiting-tint` | `#FCEFCB` | `#3A2E10` |
| `--idle` | `#4B5A86` | `#AEB9DA` |
| `--idle-tint` | `#E8EBF3` | `#1C2640` |
| `--off` | `#5A667E` | `#93A0BB` |
| `--off-tint` | `#E5E9F0` | `#1C2640` |
| `--danger` | `#A52A22` | `#FF9486` |
| `--danger-tint` | `#FBE4E1` | `#45201D` |
| `--rail` | `#17274D` | `#101831` |
| `--rail-selected` | `#24376A` | `#1C2848` |
| `--rail-ink` | `#EEF1F8` | `#EEF1F8` |
| `--rail-ink-2` | `#B9C4DD` | `#B9C4DD` |
| `--rail-line` | `#3A4C7C` | `#33426B` |
| `--rail-working` | `#9DB8FF` | `#9DB8FF` |
| `--rail-waiting` | `#F6C453` | `#F6C453` |
| `--rail-idle` | `#C6CFEA` | `#C6CFEA` |
| `--rail-off` | `#A3AEC8` | `#A3AEC8` |
| `--rail-danger` | `#FF9486` | `#FF9486` |
| `--rail-waiting-tint` | `#29344D` | `#222634` |
| `--knock` | `var(--surface)`, `#FFFFFF` | `var(--surface)`, `#141C30` |

## FV11's Evidence, clause by clause

> "A reviewer opens the app with the system in light mode and again in dark,
> and sees each mode's tokens, type and layout match the design's views. A
> check in CI reads the page's tokens and fails any text pair under 4.5:1 or
> mark under 3:1."

Ubuntu: held. Rests on J7a, held: dark set through `GTK_THEME=Adwaita:dark`,
since the guest has no xdg-desktop-portal for GNOME's colour-scheme setting
to reach the app through (a full desktop session with the portal wasn't
tried). Light by the desktop's
colour scheme and dark by GTK's theme in the app's own environment gave
every token the design's in both modes and the design's families, and CI's
contrast check and its self-test were green on the v0.7.0 commit.

macOS: cut by the owner (2026-12-16).

> "The reviewer brings about a session in each state the app can show
> (working, your turn, not running, unknown, and one niwa refuses a message
> to) and names each from its shape and word with the page in greyscale."

Ubuntu: held. Rests on J7b, held: five shapes and five words, the refused
session reading Instance gone.

macOS: cut by the owner (2026-12-16).

> "The reviewer finds no "task" in the page's words, and sees the sessions
> waiting on them above the rest of the list, the permission card's gold edge
> (once FV7 has landed) matching that band, and gold used nowhere else."

Ubuntu: held. Rests on J7c, held: no "task" in five views, the band on top,
the card's edge the band's count gold, and gold only on the band, the card's
edge and the Your turn and Waiting on you marks, which the design draws gold
as the same "waits on you" signal
([bunki#174](https://github.com/tsukumogami/bunki/issues/174), settled).

macOS: cut by the owner (2026-12-16).

> "In a workspace where a manager has dispatched workers and one worker has
> dispatched its own, the reviewer sees each session under its parent, joined
> by branch lines, matching `niwa lineage list` run in that workspace. A
> session that waits on them shows both in the band on top and in its place
> in the tree. They switch to the flat list and back."

Ubuntu: held. Rests on J7d, held: the five links matched `niwa lineage list
--json` read beside the tree at the retake.

macOS: cut by the owner (2026-12-16).

> "With the lineage read made to fail, the reviewer sees the flat list and a
> line saying the tree can't be read, and no stale tree."

Ubuntu: held. Rests on J7e, held.

macOS: cut by the owner (2026-12-16).

> "The reviewer selects a session, then gets back to the home view with Esc,
> again by clicking the selected row, and again from the wordmark, and sees
> what waits on them at its top."

Ubuntu: held. Rests on J7f, held; the blank closing lines it saw are
[bunki#170](https://github.com/tsukumogami/bunki/issues/170).

macOS: cut by the owner (2026-12-16).

> "The packaged app shows the design's fonts with the network off."

Ubuntu: held. Rests on J7g, held: the design's three faces loaded offline,
and the body, the headings and code text each drew in one of them.

macOS: cut by the owner (2026-12-16).

> "In a workspace holding a director with its tree, a manager with no
> director and its tree, a worker with no manager, and a top-level session of
> each kind that is Not running, the reviewer opens the tree and sees
> directors with their trees first, then managers without a director with
> their trees, then workers without a manager (a session niwa reports with no
> role sits in this last group). Every top-level session that is Not running
> comes after all three groups, in the same group order, and within a group
> the newest comes first. This clause waits on tsukumogami/niwa#1005, which
> has niwa report the role a session was dispatched with."

Ubuntu: held. Rests on J7h, held: the tree's twelve top-level rows matched
the order written beforehand from niwa 0.60.0's `dispatch_role` and
lineage.

macOS: cut by the owner (2026-12-16).

> "In the same workspace the reviewer finds a control on every node that has
> children, at every level of the tree, collapses a node, sees its whole
> subtree hidden, and expands it again."

Ubuntu: held. Rests on J7i, held.

macOS: cut by the owner (2026-12-16).

> "The reviewer opens a conversation in which the session ran tools and sees
> no tool call shown. They press the one keyboard shortcut that toggles them,
> on either system, and see the tool calls; they press it again and see them
> hidden. With a question or a permission request waiting on them in that
> conversation, they see it shown with tool calls hidden and with them
> shown."

Ubuntu: held. Rests on J7j, held, for Ctrl+O on Ubuntu; "on either system"
leaves the macOS half to the line below.

macOS: cut by the owner (2026-12-16).

> "The reviewer renames a session after it was dispatched and sees its
> current name in its tree row and in its conversation header. This clause
> waits on tsukumogami/niwa#1003, which has niwa report a session's current
> name."

Ubuntu: held. Rests on J7k, held: niwa's `current_name` differed from its
`session_name`, and bunki showed the current name in both places.

macOS: cut by the owner (2026-12-16).

## Defects

Filed for this walk. Neither changes a verdict: #170's blank lines left
what each clause expects in view, and #174 was a question about J7c's
reading, settled for the marks keeping gold.

- [bunki#170](https://github.com/tsukumogami/bunki/issues/170): the home
  view leaves some sessions' closing lines blank, and the same ones stay
  blank, because it reads every entry's conversation at once and bunki-core
  answers 503 past two at a time (J7f, and seen on the home view through
  J7c, J7e and J7g). Searched first among bunki's open issues for the home
  view's conversation reads; the search found
  [bunki#103](https://github.com/tsukumogami/bunki/issues/103), which asks
  for a cap on those reads for load, not the blank lines, so #170 was filed
  apart and links it. Search terms: `home closing 503 OR conversation slots
  OR ConversationSlots` over all states, then a read of the titles of every
  open issue. Closed since as completed, by
  [bunki#172](https://github.com/tsukumogami/bunki/pull/172), after v0.7.0.
- [bunki#174](https://github.com/tsukumogami/bunki/issues/174): gold on the
  Your turn and Waiting on you marks, where FV11 asks for gold nowhere but
  the band and the permission card; the design draws those marks gold, so
  the issue asks whether the marks or the clause should change (J7c).
  Search terms: `gold marks OR "gold used nowhere else" OR "your turn gold"`,
  then the titles of the last 200 issues in every state for gold, mark,
  colour or band; #80, on the card and the band against the design, is the
  nearest and doesn't cover the marks. Settled by the manager: the marks
  keep gold, as the design draws them, and J7c reads held under that
  reading. Changes no verdict.
