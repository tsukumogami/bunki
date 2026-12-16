# bunki v0.3.0 walks: FV10 and FV14 results

The first-version roadmap's FV10 and FV14 clauses, walked on bunki v0.3.0
on Ubuntu 24.04; macOS was deferred (below). The steps are in
[app-walks.md](app-walks.md) (J1a to J4) and
[gone-and-remove-walks.md](gone-and-remove-walks.md) (G1a to G3b, and G4
from the merge record). The macOS walk was to travel through
[#115](https://github.com/tsukumogami/bunki/issues/115), which was closed as
not planned, so macOS wasn't walked.

## Release

Release v0.3.0. Each digest below is GitHub's `digest` for the uploaded
asset (`gh release view v0.3.0 --repo tsukumogami/bunki --json assets`),
checked equal to that asset's line in the release's `checksums.txt`.

| Asset | sha256 |
|-------|--------|
| `bunki_0.3.0_amd64.deb` | `ad99765a1a87d8fd16f0922e1f46620b76b4e448e4e7f512b5196afe8114877f` |
| `bunki-0.3.0-macos-arm64.dmg` | `76dbadd69dd4cd5a6552123a519076d74a467fe8ddd1c6f4005a14204422bf3b` |
| `bunki-0.3.0-macos-x64.dmg` | `b090e4a6e1d2c09e68d077cb2310f15f447e431413101cfdc17790edb05ffebe` |

The Ubuntu setup records the app's version (0.3.0) and the niwa, koto,
shirabe and Claude Code versions, with niwa at 0.56.0 or newer. The two
macOS images are listed for reference: macOS wasn't walked, so neither was
installed or checked.

## Ubuntu 24.04

Setup: an Ubuntu 24.04.5 KVM guest with an Xvfb display running openbox, so
no GNOME app grid. `sha256sum bunki_0.3.0_amd64.deb` printed
`ad99765a1a87d8fd16f0922e1f46620b76b4e448e4e7f512b5196afe8114877f`, the digest
the release lists, and `sha256sum -c --ignore-missing checksums.txt` said OK.
The deb went in with `sudo apt-get install -y ./bunki_0.3.0_amd64.deb`, the
apt-get spelling of the guide's `apt install`, over an earlier 0.2.0 whose
window was closed first. `dpkg-query -W bunki` reports 0.3.0, and
`dpkg -L bunki` gives the desktop entry `/usr/share/applications/bunki.desktop`
(Name bunki). Versions: niwa 0.56.0, koto 0.51.0 (`koto version`; this koto
has no `--version`), shirabe 0.67.0, Claude Code 2.1.348. The launcher is
rofi's application window, `rofi -show drun -show-icons`, started from the
walker's shell on the guest's display; that start was the only shell action
for J1a.

Credential check, recording only present or absent: `gh auth status` couldn't
run because gh isn't installed, and there's no git credential helper and no
ssh agent, so a credential is absent. No credential was added, so J2b reads
not walked. `git ls-remote` against the walk repository's remote succeeded
without one only because the FV10 walk repository was a local bare repository
on the guest, whose remote takes no credential; FV14's removals were walked
again against a public GitHub repository (below).

The shirabe binary was installed but shirabe wasn't installed as a Claude Code
plugin, so the first pass at J1b showed no "Let sessions here run shirabe's
skills" box and Run as offered only "Plain request". The walker installed the
plugin in a terminal (`claude plugin marketplace add` and
`claude plugin install`), quit bunki and opened it again from rofi the same way
as J1a. That's the first point of leaving below.

FV14's first pass came from a new throwaway workspace made with bunki's "Make a
workspace" form from the same local bare repository, with four Plain request
sessions, A to D, each asked to reply with one word. bunki left all four at
"Your turn" for over three minutes; none reached "Not running" on its own, so
the walker stopped each with `claude stop`. A was then made gone with
`claude rm`; B was left stopped and resumable; C got an unpushed commit,
`git commit --allow-empty -m 'walk: unpushed'` in its clone; D was left
stopped with nothing committed. `niwa sessions --json` then read `exists: no`
for A and `exists: yes` for B, C and D before any bunki step, and bunki's
Refresh showed the new state. bunki stayed open during this setup rather than
being opened after it.

That pass gave G1a and G1b. Its removals didn't count: niwa refused D, which
held nothing, because its unpushed-work scan couldn't reach the local bare
repository (git refused the `file` transport), so C's refusal couldn't be told
apart from the same failure.

G2a to G3b were walked again in a second throwaway workspace, made with the
same form from a public GitHub repository, which needs no credential to clone
or to scan. Two Plain request sessions, C and D, each replied with one word
and were stopped with `claude stop`. D's first removal was refused because
Claude Code's jobs folder and each session's job folder were group-writable
(mode 775, from a Claude Code daemon running under umask 0002); the walker ran
the `chmod go-w` niwa's refusal names on those folders, and that's a setup
fix, not the app's. C first got the procedure's empty commit,
`git commit --allow-empty -m 'walk: unpushed'`; niwa doesn't count an empty
commit as unpushed work, so confirming "Remove session" removed C
([#117](https://github.com/tsukumogami/bunki/issues/117)), and `niwa cleanup`
run by hand on a third session set up the same way removed it too. G3a and G3b
were then walked on a new session C whose clone got a commit adding a file,
which `git status -sb` showed one ahead of its remote branch. Before each bunki
step `niwa sessions --json` read `exists: yes` for the sessions it acted on.

Cleanup: the commits made for C were reset away, every session made for the walk was
removed (`claude stop`, `claude rm`, then `niwa cleanup`), all three walk
workspaces were removed with `niwa destroy --workspace`, and bunki was quit.

- J1a, Ubuntu: held. In rofi's application window (drun), typing `bunki` left one entry, bunki with its icon; Enter opened the bunki window showing the session list. Starting rofi's window was the only shell action.
- J1b, Ubuntu: held. New session, then "Make a workspace": a neutral name, the walk repository, and Folder filled in from the name, both boxes left ticked. Make returned to the New session form with the new workspace selected under Workspace and no "Not finished" note, plus the notes that bunki added trust_instances and shirabe to the workspace's configuration. The skills box showed only after the shirabe Claude Code plugin was installed outside the app, which is the first point of leaving below. [#116](https://github.com/tsukumogami/bunki/issues/116)
- J1c, Ubuntu: not held. Run as `shirabe:scope` with a one-line request: Start read "Starting…" for about four seconds, then bunki opened the new session's page itself, Working, with the session in the list. The session started, but bunki never said so: "Started. The session shows in the list in a moment." didn't show, because the page leaves the form for the session as soon as niwa answers. [#122](https://github.com/tsukumogami/bunki/issues/122) A first try with `shirabe:explore` started too but runs no koto workflow, so it can't show a step line; the procedure's example skill should be one that does. The first request showed raw command tags. [#88](https://github.com/tsukumogami/bunki/issues/88)
- J1d, Ubuntu: held. Under the scope session's header: "scope-readme-walk-fixture-description intake last activity 2026-12-16T14:11:50.040Z", later "… setup last activity 2026-12-16T14:12:09.997Z".
- J2a, Ubuntu: held. The instance's `.git/hooks` held only `.sample` files. A request ran `touch walk-j2a.txt`, then the dry-run push; on the first card, "Asks to use Bash" with `touch walk-j2a.txt`, Deny removed the card and the conversation showed "Denied Bash: touch walk-j2a.txt". The session didn't retry it and went on to the push.
- J2b, Ubuntu: not walked. No credential is present (gh isn't installed, no credential helper, no ssh agent), and none was added, so no push could authenticate. The next card did show the dry-run push to the walk repository, and Allow once gave "Allowed Bash: <the same command>", but that repository took no credential, so it doesn't stand for the clause.
- J3a, Ubuntu: held. At "Your turn" a reply in the Message box and Send showed "Sent: <the reply>", a PROMPT entry, and the session's next turn answered it.
- J3b, Ubuntu: held. While a session ran a 75-second sleep and read Working, a message sent under "The session is working" with "Send when the turn ends" showed the held block "Waiting to be sent when the turn ends" with Withdraw, then "Sending now" when the turn ended, then "Sent: <the message>" and a turn answering it. The closing messages render inline code with stray accent marks. [#67](https://github.com/tsukumogami/bunki/issues/67)
- J3c, Ubuntu: held. Asked to use its question tool, the session showed "This session is waiting on a question.", "The page can't answer it.", "Answer it in a terminal attached to the session:" and the `claude attach <id>` command with Copy; no "Asks to use AskUserQuestion" card. Copy, then a paste into a terminal ran the command (once that terminal, started bare by the walker, had Claude Code's folder on its PATH), the question was answered there and the terminal detached with ctrl+z.
- J3d, Ubuntu: held. Back in bunki 13 seconds after the answer, the notice was gone, the session read "Your turn", and its closing message held the answer.
- J4, Ubuntu: not held. The list has two entries: a terminal during J1b to install the shirabe Claude Code plugin, and J3c's terminal. [#116](https://github.com/tsukumogami/bunki/issues/116)
- G1a, Ubuntu: held. A read "Session gone" with a dashed mark, sorted after its three live siblings, and B read "Not running".
- G1b, Ubuntu: held. Opening A showed "This session was removed from Claude Code, so it can't be resumed or messaged." where the message box would be, and no Message box or Send button.
- G2a, Ubuntu: held. On the GitHub-backed D, reading "Not running", "Remove session" showed "Remove <D's name>? niwa removes this session's instance folder and its Claude Code entry. Sessions it started stay. If the instance holds work that isn't pushed, niwa refuses and nothing is removed." with "Remove session" and "Cancel". Pressing "Remove session" showed "Removing the session…".
- G2b, Ubuntu: held. D left the session list, leaving C alone under the workspace, its instance folder was gone, and `niwa sessions --json` no longer listed D's id.
- G3a, Ubuntu: held. On C, holding a commit that adds a file, the confirmation read as D's did; after "Remove session" the header showed "This session's instance holds work that isn't pushed, so niwa didn't remove the session." with niwa's detail line beneath it: "instance <C's instance> holds work that isn't pushed; nothing was removed. Pass --discard-unpushed to remove it anyway". The procedure's empty commit wasn't refused (setup notes). [#117](https://github.com/tsukumogami/bunki/issues/117)
- G3b, Ubuntu: held. C stayed in the list reading "Not running" as before, with its conversation unchanged, its Message box and Send in place, and "Remove session" offered again.

Points of leaving:

1. J1b: a terminal, installing the shirabe Claude Code plugin with `claude plugin marketplace add` and `claude plugin install`, then reopening bunki from rofi.
2. J3c: a terminal, running the copied `claude attach <id>` command, answering the question there and detaching.

## macOS

Setup: macOS wasn't walked. The repository owner deferred macOS testing to a
later setup, and
[#115](https://github.com/tsukumogami/bunki/issues/115), the macOS walk, was
closed as not planned on 2026-12-16 with no results posted; its one comment
is the note standing it down. The issue was filed at 2026-12-16T13:44:07Z,
its body never changed, and its link went to the Mac side at
2026-12-16T13:59Z.

- J1a, macOS: not walked. The owner deferred macOS testing to a later setup.
- J1b, macOS: not walked. The owner deferred macOS testing to a later setup.
- J1c, macOS: not walked. The owner deferred macOS testing to a later setup.
- J1d, macOS: not walked. The owner deferred macOS testing to a later setup.
- J2a, macOS: not walked. The owner deferred macOS testing to a later setup.
- J2b, macOS: not walked. The owner deferred macOS testing to a later setup.
- J3a, macOS: not walked. The owner deferred macOS testing to a later setup.
- J3b, macOS: not walked. The owner deferred macOS testing to a later setup.
- J3c, macOS: not walked. The owner deferred macOS testing to a later setup.
- J3d, macOS: not walked. The owner deferred macOS testing to a later setup.
- J4, macOS: not walked. The owner deferred macOS testing to a later setup.
- G1a, macOS: not walked. The owner deferred macOS testing to a later setup.
- G1b, macOS: not walked. The owner deferred macOS testing to a later setup.
- G2a, macOS: not walked. The owner deferred macOS testing to a later setup.
- G2b, macOS: not walked. The owner deferred macOS testing to a later setup.
- G3a, macOS: not walked. The owner deferred macOS testing to a later setup.
- G3b, macOS: not walked. The owner deferred macOS testing to a later setup.

Points of leaving: there's no macOS list, because macOS wasn't walked.

## Design order (G4)

- G4, record: held. #108, which carried the gone-and-remove design, merged at 2026-12-16T02:24:43Z as 0877bc3, with `docs/designs/DESIGN-bunki-gone-and-destroy.md` at Planned in that commit; #109, which built the removal, merged after it at 2026-12-16T05:39:01Z as 7162438.

## Defects

- [#116](https://github.com/tsukumogami/bunki/issues/116), Ubuntu: without the shirabe Claude Code plugin the page offers no skills, and only a terminal can add it (J1b, J4). Filed by this walk.
  Is the plugin part of the toolkit FV10 assumes? Not as FV9 documents it. Every
  install guide in `docs/install/` lists shirabe 0.66.0 among the tools bunki
  needs, and bunki checks that by the shirabe binary's version, but no guide
  mentions the Claude Code plugin. tsuku's shirabe recipe installs only the
  `shirabe` binary. Only shirabe's own README installs the plugin, with
  `claude plugin marketplace add` and `claude plugin install`. So a person
  who sets up the toolkit the way FV9's guides say reaches J1b without the
  plugin, as this walk did, and has to leave the app to add it.
  Since then, [#118](https://github.com/tsukumogami/bunki/pull/118) (merged
  2026-12-16T16:46:22Z as d5b6e76) has every install guide set up the
  plugin for Claude Code at user scope, so the guides now cover it. The rest
  of #116 stays open: bunki's own toolkit check still doesn't see whether
  the plugin is there. J4 wasn't walked again after #118.
- [#122](https://github.com/tsukumogami/bunki/issues/122), Ubuntu: a session start never shows its "Started" notice, because the page opens the session as soon as niwa answers (J1c). Filed by this walk.
- [#88](https://github.com/tsukumogami/bunki/issues/88), Ubuntu: a skill session's first request shows raw command tags (J1c). Already open.
- [#67](https://github.com/tsukumogami/bunki/issues/67), Ubuntu: inline code renders wrong in the conversation (J3b). Already open.
- [#117](https://github.com/tsukumogami/bunki/issues/117), Ubuntu: the walk procedure's empty commit isn't unpushed work to niwa, so following it removes C (G3a). Filed by this walk.
