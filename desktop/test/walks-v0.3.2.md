# bunki v0.3.2 walks: FV10 results

The first-version roadmap's FV10 clauses, walked again on bunki v0.3.2 on
Ubuntu 24.04, after the fixes for the Started notice (#127) and for the
shirabe plugin in the toolkit check (#128). The steps are in
[app-walks.md](app-walks.md) (J1a to J4). macOS walks were cut from this
roadmap, so there's no macOS section.

## Release

Release v0.3.2. The digest is GitHub's `digest` for the uploaded asset,
checked equal to that asset's line in the release's `checksums.txt`.

| Asset | sha256 |
|-------|--------|
| `bunki_0.3.2_amd64.deb` | `6d2c29271871e3c9d531c8d2a5597c0cebfcb50c7dc1b10ad7d3071ff8711668` |

## Ubuntu 24.04

Setup: the Ubuntu 24.04.5 KVM guest of the v0.3.0 walk, with an Xvfb display
running openbox, so no GNOME app grid. The v0.3.0 window was closed first.
The deb and `checksums.txt` were downloaded from the release;
`sha256sum bunki_0.3.2_amd64.deb` printed the digest above and
`sha256sum --check --ignore-missing checksums.txt` said OK. The deb went in
with `sudo apt-get install -y ./bunki_0.3.2_amd64.deb`, and
`dpkg-query -W bunki` reports 0.3.2. Versions: niwa 0.56.0, koto 0.51.0
(`koto version`), shirabe 0.67.0, Claude Code 2.1.348. The launcher is
rofi's application window, `rofi -show drun -show-icons`, started from the
walker's shell; that start is the only shell action in J1a.

Credentials: gh isn't installed, git has no credential helper and no SSH
agent runs. Nothing was signed in or copied onto the guest. The walk
repository is a bare repository served over ssh to `localhost` by a git
user with a locked password, reached with a key generated on the guest for
that server alone, as setup step 6 says. ssh without that key was refused
with "Permission denied (publickey)".

The shirabe plugin: with it removed (`claude plugin uninstall` and
`claude plugin marketplace remove`), bunki opened from rofi showed "bunki
needs the shirabe plugin for Claude Code before it can start", said
Claude Code has no shirabe install listed, and gave
`claude plugin marketplace add "tsukumogami/shirabe" --scope user` and
`claude plugin install shirabe@shirabe --scope user`, then "Then open bunki
again." Both commands were run in a terminal before J1a.

- J1a, Ubuntu: held. rofi's window, `bunki` typed, one entry "bunki" with its icon, Enter; a bunki window opened showing the session list.
- J1b, Ubuntu: held. Make a workspace with a neutral name, the ssh repository line and the suggested folder, both boxes ticked; Make returned to New session with the workspace selected and no "Not finished" note, plus notes that bunki added `trust_instances` and shirabe to the workspace's configuration.
- J1c, Ubuntu: not held. Started from the window the workspace was made in, as a shirabe skill (`scope`): "Starting…" for about five seconds, then a second window opened on the new workspace's home view and the first went to its home view. Neither showed "Started. The session shows in the list in a moment." and neither opened the session, though it was in the second window's list. A start from the second window, into its own workspace, did show the notice over the new session (#127 holds there). The skill's first request showed raw command tags (#88). [#134](https://github.com/tsukumogami/bunki/issues/134)
- J1d, Ubuntu: held. After two cards for the skill's own setup were allowed, the step line read `scope-readme-description intake last activity <time>`.
- J2a, Ubuntu: held. A Plain request asking for `touch walk-j2a.txt` and then `git push origin HEAD:refs/heads/walk-j2b`, each as its own call; Deny on the touch card; "Denied Bash: touch walk-j2a.txt" showed, and the next card was the push.
- J2b, Ubuntu: held. The card's text was exactly `git push origin HEAD:refs/heads/walk-j2b`; Allow once; "Allowed Bash: git push origin HEAD:refs/heads/walk-j2b" showed, the closing message quoted `* [new branch] HEAD -> walk-j2b`, and the bare repository listed the branch. A stray backtick showed in the closing message (#67).
- J3a, Ubuntu: held. At Your turn, "Reply with only the name of the branch you just pushed." showed as "Sent: …" and the next turn answered `walk-j2b`. The prompt shown was niwa's worktree notice ahead of the reply (#71).
- J3b, Ubuntu: held, on a second session. A Plain request running `sleep 75`; while Working, a message with "Send when the turn ends" showed "Waiting to be sent when the turn ends" with Withdraw; four seconds after the turn closed it was sent, and the next turn acted on it. On J3a's session a reply sent at Your turn after that turn was held as if the session were working and was still held seven minutes later, niwa refusing it as busy. [#135](https://github.com/tsukumogami/bunki/issues/135)
- J3c, Ubuntu: held. Asked to use its question tool, the session showed "This session is waiting on a question." with `claude attach <id>` and Copy; Copy, paste into a terminal, the question came up there and was answered.
- J3d, Ubuntu: held. Back in bunki 12 seconds after the answer: the notice was gone, the mark read Your turn and the closing message held the answer.
- J4, Ubuntu: held. Points of leaving, J1b to J3d:

1. J3c: a terminal, ran the copied `claude attach` command, answered the question, detached.

## FV10's Evidence, clause by clause

> "A reviewer, on each system, from the package installed by FV9's steps and opened from the launcher, makes a workspace and starts a task in it as a shirabe skill, and sees its step."

Ubuntu: not held. The package from the release, opened from the launcher, made the workspace, and the skill's step showed. The start from the window the workspace was made in showed no Started notice in either window ([#134](https://github.com/tsukumogami/bunki/issues/134)).

> "The reviewer denies one permission request and allows the next, the allowed action being one that needs their git or GitHub credentials, and sees it succeed."

Ubuntu: held. The denied `touch` didn't run; the allowed `git push` over ssh, using the key made on the guest for its own git server, created the branch.

> "The reviewer replies at a turn's end and sends a message to the task while it works, and sees the session act on each. They follow one toolkit-question notice, answer where it says, return to the app, and see the notice gone and the task working."

Ubuntu: not held. Each step held as written, but a second reply at Your turn on the session that had been retasked into a niwa worktree stayed held without end ([#135](https://github.com/tsukumogami/bunki/issues/135)).

> "The reviewer notes each point where they had to leave the app, and the list holds only the hand-off."

Ubuntu: held. With the plugin missing, the toolkit check named it and gave the commands to add it. Set up that way, the list holds only the J3c terminal.

## Defects

- [#134](https://github.com/tsukumogami/bunki/issues/134): a start into another workspace's window shows no Started notice in either window.
- [#135](https://github.com/tsukumogami/bunki/issues/135): a reply at Your turn stays held when niwa reads the session as busy after a retask into a niwa worktree.
