# bunki v0.4.1 walks: FV10 results

The first-version roadmap's FV10 clauses, walked again on bunki v0.4.1 on
Ubuntu 24.04. The v0.3.2 walk ([walks-v0.3.2.md](walks-v0.3.2.md)) found two
clauses not held. v0.4.1 carries the fixes for both: the Started notice for a
start into another workspace's window (#134, fixed in #137) and a reply held
without end when niwa reads a finished turn as busy (#135, fixed in #138).
The steps are in [app-walks.md](app-walks.md) (J1a to J4). macOS walks were
cut from this roadmap, so there's no macOS section. Times are UTC, on
2026-12-17.

## Release

Release v0.4.1. The digest is GitHub's `digest` for the uploaded asset,
checked equal to that asset's line in the release's `checksums.txt`.

| Asset | sha256 |
|-------|--------|
| `bunki_0.4.1_amd64.deb` | `cd3dddef84bc6b0cc3f61c7528333e954e2a0db87716680bb5c3f171a7033cae` |

## Ubuntu 24.04

Setup: the Ubuntu 24.04.5 KVM guest of the v0.3.2 walk, with an Xvfb display
running openbox, so no GNOME app grid. Both v0.3.2 windows were closed with
their close buttons first, and no bunki process was left. gh isn't installed
on the guest, so the deb and `checksums.txt` were downloaded with curl from
the release's download addresses; `sha256sum bunki_0.4.1_amd64.deb` printed
the digest above and `sha256sum --check --ignore-missing checksums.txt` said
OK. The deb went in with `sudo apt-get install -y ./bunki_0.4.1_amd64.deb`,
and `dpkg-query -W bunki` reports 0.4.1; the deb's launcher entry is `/usr/share/applications/bunki.desktop`. Versions: niwa 0.56.0, koto 0.51.0
(`koto version`), shirabe 0.67.0, Claude Code 2.1.348. The launcher is rofi's
application window, `rofi -show drun -show-icons`, started from the walker's
shell with only the launcher's environment; that start is the only shell
action in J1a.

Credentials: gh isn't installed, git has no credential helper and no SSH
agent runs. Nothing was signed in or copied onto the guest. The walk
repository is the v0.3.2 walk's bare repository, served over ssh to
`localhost` by a git user whose password is locked, with only git's
`.sample` hooks, reached with a key generated on the guest for that server
alone, as setup step 6 says. Its `authorized_keys` holds only that key.
ssh without the key was refused with "Permission denied (publickey)". The
repository already held `main` and the v0.3.2 walk's `walk-j2b`; this walk
pushed `walk-v041`.

The shirabe plugin: with it removed (`claude plugin uninstall` and
`claude plugin marketplace remove`), bunki opened from rofi showed "bunki
needs the shirabe plugin for Claude Code before it can start", said Claude
Code has no shirabe install listed, and gave
`claude plugin marketplace add "tsukumogami/shirabe" --scope user` and
`claude plugin install shirabe@shirabe --scope user`, then "Then open bunki
again." The page was closed with its close button and both commands were
run in a terminal before J1a.

- J1a, Ubuntu: held. rofi's window, `bunki` typed, one entry "bunki" with its icon, Enter; one bunki window opened on the session list.
- J1b, Ubuntu: held. Make a workspace with a neutral name, the ssh repository line and the suggested folder, both boxes ticked; Make returned to New session with the workspace selected and no "Not finished" note, plus notes that bunki added `trust_instances` and shirabe to the workspace's configuration.
- J1c, Ubuntu: held. Started from the window the workspace was made in, as a shirabe skill (`scope`), at 07:49:31. Screenshots 0.3 to 0.6 seconds apart show "Starting…" until 07:49:36.1; at 07:49:36.5 a window on the new workspace showed "Started. The session shows in the list in a moment." above the new session's header, before anything was recorded in it, and the session in its list. The starting window went to its home view and showed no notice. The notice went once the session's first request showed. A start from the second window into its own workspace also showed the notice over its session. The skill's first request showed raw command tags (#88).
- J1d, Ubuntu: held. After four cards for the skill's own setup were allowed, the step line read `scope-readme-one-line-description intake last activity <time>`. The Step history fold said "The step history can't be read.", as expected with koto 0.51.0, which has no step history.
- J2a, Ubuntu: held. A Plain request asking for `touch walk-j2a.txt` and then `git push origin HEAD:refs/heads/walk-v041`, each as its own call; Deny on the touch card; "Denied Bash: touch walk-j2a.txt" showed at 07:52:36, the next card was the push, and no `walk-j2a.txt` was made anywhere in the workspace.
- J2b, Ubuntu: held. The card's text was exactly `git push origin HEAD:refs/heads/walk-v041`; Allow once; "Allowed Bash: git push origin HEAD:refs/heads/walk-v041" showed at 07:52:57, the closing message quoted `* [new branch] HEAD -> walk-v041`, and the bare repository listed the branch. Stray backticks showed in the closing message (#67).
- J3a, Ubuntu: held. At Your turn, "Reply with only the name of the branch you just pushed." showed as "Sent: …" and the next turn answered `walk-v041`. A second reply at Your turn 20 seconds later went in at once.
- J3b, Ubuntu: held. While that session ran `sleep 75`, a message with "Send when the turn ends" showed "Waiting to be sent when the turn ends" with Withdraw; the turn closed at 07:55:06.6, the message went in at 07:55:14.2, and the next turn acted on it. "Sending now" fell between screenshots taken about half a second apart; the delivery shows the message was sent. The busy case is J3e.
- J3c, Ubuntu: held. Asked to use its question tool, a new session showed "This session is waiting on a question.", "The page can't answer it.", `claude attach <id>` and Copy, and no permission card; Copy, paste into a terminal, the question came up there and was answered.
- J3d, Ubuntu: held. Back in bunki about 17 seconds after the answer: the notice was gone, the mark read Your turn and the closing message held the answer, its Markdown shown raw (#141).
- J3e, Ubuntu: held. niwa hadn't moved the session into a worktree after its push, so it was asked to through the Message box (details below). The second reply was sent at 07:56:50 and showed as held first ("Waiting to be sent when the turn ends"); it was still held at 07:57:59, and by 07:58:03, about 73 seconds after the send, its text was back in the Message box with "niwa still reads this session as working though its turn has ended, so bunki stopped holding this message." The mark read Your turn throughout. No point of leaving.
- J4, Ubuntu: held. Points of leaving, J1b to J3e:

1. J3c: a terminal, ran the copied `claude attach` command, answered the question, detached.

### #135's case, recreated

In the v0.3.2 walk a session had moved into a niwa worktree on its own, and
a second reply at Your turn after that was held for good. This walk's push
session didn't move on its own, so it was asked to, through the app:

1. At Your turn, "Use your EnterWorktree tool to move into a new worktree of the walk repository, then reply with the word moved." The session answered "moved" at 07:56:02, and niwa had made a worktree under the session's instance.
2. At Your turn, "Reply with only the word one." went in at 07:56:29 with niwa's worktree notice ahead of the text (#71's notice), and the session answered "one" at 07:56:30.
3. At Your turn, "Reply with only the word two." was sent at 07:56:50 with the mark reading Your turn. bunki held it ("Waiting to be sent when the turn ends", with Withdraw, and "The session is still working, so bunki is holding this message and sends it when the turn ends."). It was still held at 07:57:59. By 07:58:03 it was handed back: the text was in the Message box again, with "niwa still reads this session as working though its turn has ended, so bunki stopped holding this message." and niwa's refusal saying the session is in the middle of a turn and naming `niwa retask --interrupt`. The mark stayed Your turn.

That is the hand-back #138 added, seen about 73 seconds after the send.

## FV10's Evidence, clause by clause

> "A reviewer, on each system, from the package installed by FV9's steps and opened from the launcher, makes a workspace and starts a task in it as a shirabe skill, and sees its step."

Ubuntu: held. The package from the release, opened from rofi, made the workspace. The start as `scope` from the window the workspace was made in showed one Started notice, in the new workspace's window only, over the new session before anything was recorded in it, and the skill's step showed (#134 holds).

> "The reviewer denies one permission request and allows the next, the allowed action being one that needs their git or GitHub credentials, and sees it succeed."

Ubuntu: held. The denied `touch` didn't run; the allowed `git push` over ssh, using the key made on the guest for its own git server, created the branch.

> "The reviewer replies at a turn's end and sends a message to the task while it works, and sees the session act on each. They follow one toolkit-question notice, answer where it says, return to the app, and see the notice gone and the task working."

Ubuntu: held. The reply at Your turn was answered, and the message sent while the session worked was held and then delivered 7.6 seconds after the turn ended. With #135's case recreated, a reply niwa refused as busy came back to the Message box with bunki's reason about 73 seconds after it was sent, where v0.3.2 held it without end (#135 holds). The question notice led to a terminal, and back in the app the notice was gone.

> "The reviewer notes each point where they had to leave the app, and the list holds only the hand-off."

Ubuntu: held. With the plugin missing, the toolkit check named it and gave the commands to add it. Set up that way, the list holds only the J3c terminal.

## Defects

None new. Known issues seen on the way: raw command tags in a skill's first
request (#88), stray backticks in a closing message (#67), Markdown shown raw
(#141) and niwa's worktree notice ahead of a reply (#71).
