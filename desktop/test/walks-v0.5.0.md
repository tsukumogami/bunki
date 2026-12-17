# bunki v0.5.0 walks: FV15 clause 1 results

The first-version roadmap's FV15 clause 1, walked on bunki v0.5.0 on Ubuntu
24.04, together with checks of the three conversation changes v0.5.0 ships:
every agent message shows
([#140](https://github.com/tsukumogami/bunki/issues/140)), agent messages
render as Markdown
([#141](https://github.com/tsukumogami/bunki/issues/141)) and a long
conversation loads in windows through Earlier messages
([#142](https://github.com/tsukumogami/bunki/issues/142)). The steps are J5a
to J5e in [app-walks.md](app-walks.md). FV15 clause 2 isn't judged here, and
there's no macOS section. Times are UTC, on 2026-12-17.

## Release

Release v0.5.0. The digest below equals GitHub's `digest` for the uploaded
asset and that asset's line in the release's `checksums.txt`
(`sha256sum --check --ignore-missing checksums.txt` said OK). After the
install, `dpkg-query -W bunki` reported 0.5.0.

| Asset | sha256 |
|-------|--------|
| `bunki_0.5.0_amd64.deb` | `6cc3a77df3724a239ee619722ae0b18bf4ae41a3ebdbd9c83bdc8f3e2420f3b6` |

## Ubuntu 24.04

Setup: the Ubuntu 24.04.5 KVM guest of the earlier walks, with an Xvfb
display (1600 by 1000) running openbox, so no GNOME app grid. Two bunki
v0.4.1 windows were still open from the FV10 walk; both were closed with
their close buttons first, and no bunki process was left. gh isn't installed
on the guest, so the deb and `checksums.txt` were downloaded with curl from
the release's download addresses. The deb went in over v0.4.1 with
`sudo apt-get install -y ./bunki_0.5.0_amd64.deb` (the install guide's
`sudo apt install ./<asset>`, without the prompt), and its launcher entry is
`/usr/share/applications/bunki.desktop`. Versions: niwa 0.56.0, koto 0.51.0,
shirabe 0.69.1-dev (as Claude Code's plugin list names it), Claude Code
2.1.348. No default web browser is set: `xdg-settings get
default-web-browser` printed nothing, and no browser's entry is installed.
bunki was opened from rofi's application window, `rofi -show drun
-show-icons`, started from the walker's shell with only the launcher's
environment: `bunki` typed, the one entry "bunki" (the installed entry
above) picked, Enter. One window opened on the session list and was
maximized.

Credentials: `gh auth status` printed "gh: command not found",
`git config credential.helper` printed nothing (exit 1) and `ssh-add -l`
printed "Could not open a connection to your authentication agent." No git
or GitHub credential was brought onto the guest, and Claude Code's existing
sign-in was left as it was. The conversation needs no credential.

The conversation: a real session, started from bunki's New session form in
the workspace the earlier walks made, as a Plain request with no skill, and
every later turn sent through bunki's message box. The session's own record
holds 4 turns, 62 numbered agent messages ("Note 1" to "Note 62", each
number once) and 62 tool calls (`Read`), plus 4 other agent messages. The
first request asked for numbered notes with a Glob call each; the session
had no Glob tool and wrote no note, so the second turn asked for a `Read`
call per note instead and wrote Notes 1 to 30, each followed by a `Read`, and
a closing summary. The third turn wrote Notes 31 to 50, each `Read` allowed
once on its permission card (20 cards), and the fourth wrote Notes 51 to 62,
each followed by a `Read` that failed with no card, then a closing message,
"Markdown check". Note 2 is written between the first and second tool calls
(and so is every note after it). The Markdown message holds a level-two
heading, a bulleted list of three items, bold text, inline code, a two-line
fenced code block, a two-by-two table, an https link
(`[example](https://example.com)`) and the HTML tag `<kbd>Enter</kbd>`. No
number was skipped or asked for again; only the first request was re-asked,
before any note existed. The third turn's prompt showed in the conversation
with niwa's notice that the session was stopped and woken with a new task
ahead of the text; it's niwa's wording, noted only. Earlier messages showed
at the old end when the conversation opened, once it passed the 40-item
window.

The order control: when the conversation first opened, the order control
read Newest first, the choice stored by the FV10 walk's install. Oldest
first was picked before J5a.

DevTools: after the launcher-opened checks, the launcher's window was closed
and `/opt/bunki/bunki` started with only the launcher's environment plus
`--remote-debugging-port=9222`. The page was read with a small DevTools
protocol script run on the guest itself. J5b's third try, J5e's second try
and J5c's 62-note count ran in that window; the other tries ran in the
launcher-opened one.

Outside J5a to J5e, the home view's line under the session, at its turn,
showed the closing message's last table row with its pipes
([#154](https://github.com/tsukumogami/bunki/issues/154)).

- J5a, Ubuntu: held. First try at 10:21, with 50 notes written: Oldest first, the session selected afresh; from the top, Show tool calls, Earlier messages, Note 31 to Note 50 downward, the closing message "Done:", then the Message box and Send at the foot. Second try after the fourth turn (the conversation grown to 62 notes, to reach 60), the launcher's window, the session selected afresh: from the top, Show tool calls, Earlier messages, Note 44 to Note 62 downward, the closing "Markdown check", then the Message box and Send at the foot; the page's text read in that order too.
- J5b, Ubuntu: held. First try at 10:22:07, 50 notes, Newest first picked on the same conversation: from the top under the header, the Message box and Send, Show tool calls, then the closing "Done:", the "Allowed Read" line and Note 50 down to Note 31, with Earlier messages below Note 31; no scroll read. Second try at 10:53:52, 62 notes, the launcher's window: the Message box and Send, Show tool calls, then "Markdown check" and Note 62 down to Note 44, with Earlier messages below Note 44; no permission card or hand-off notice showed (the session was at Your turn). Third try in the DevTools run: opened Oldest first, scrolled one wheel step (scroll position 120, the order control out of view), then Newest first picked; the scroll position read 0 two frames after the switch and 0 a second later, and the page's order was the Message box, Show tool calls, "Markdown check", Note 62 to Note 44, then Earlier messages.
- J5c, Ubuntu: held. 62 numbered messages written, as counted in the session's record; after Earlier messages was pressed until the record's start showed, 62 showed in both orders, in order, none missing, Note 2 (written between two tool calls) included. An earlier try at 50 notes showed all 50 and the 3 other agent messages then written.
- J5d, Ubuntu: held. In "Markdown check" the heading showed as larger bold text with no `#`, the list as bullets with no `-`, the bold text without asterisks, the inline code in the code face without backticks, the code block as a block without its fences, the table as a grid without pipes, and the link as the underlined word "example" without brackets or parentheses; `<kbd>Enter</kbd>` showed as literal text. Clicking the link opened nothing, since no browser is set, and bunki's window stayed on the conversation. The second turn's closing summary, which had every element but the HTML tag, had rendered the same way.
- J5e, Ubuntu: held. First try at 50 notes, not opened afresh before Newest first: Earlier messages at the bottom loaded the third turn's prompt, the summary and Note 30 to Note 12 below Note 31 (seam 31 | 30), and a second press Note 11 to Note 1 and the first prompts, no control left; Oldest first, opened afresh: the first press put Note 12 to Note 30, the summary and the prompt above Note 31 (seam 30 | 31, with the summary and prompt between), the second Note 1 to Note 11 and the first prompts above them. Second try at 62 notes, each order opened afresh (another session selected, then this one again). Newest first at 10:59:40: three presses appended Note 43 to 25 (seam 44 | 43), Note 24 to 5 (seam 25 | 24) and Note 4 to 1 with the earlier prompts, below the items each time, the control then gone, and the lowest note shown stayed where it was in the view. Oldest first at 11:01:05: three presses put Note 25 to 43 (seam 43 | 44), Note 5 to 24 (seam 24 | 25) and Note 1 to 4 (seam 4 | 5) above the items, the control then gone. No gap or repeat in either order or either try. Reading oldest first, the view stayed at the top after each load, so the item read before moved down (Note 44 from 210 to 2168 pixels below the region's top): v0.5.0 shows [#151](https://github.com/tsukumogami/bunki/issues/151), which [#153](https://github.com/tsukumogami/bunki/pull/153) fixed after the release. It's about the reading position, not where the items go, so it doesn't block this line or FV15 clause 1.

## FV15 clause 1

> "A reviewer opens a conversation with the setting off and sees it read oldest first, as it does today. They turn the setting on and see the same conversation read newest first, with the message box and the conversation's other controls at the top."

Ubuntu: held. With Oldest first (J5a) the 62-note conversation ran Note 44 to Note 62 downward with Earlier messages above and the Message box at the foot; with Newest first (J5b) the same conversation showed the Message box first under the header, then Show tool calls, then Note 62 down to Note 44 with Earlier messages below, and the scroll position read 0 right after the switch.

- [#140](https://github.com/tsukumogami/bunki/issues/140): held. All 62 numbered messages showed in order once loaded to the start, the one written between two tool calls included (J5c).
- [#141](https://github.com/tsukumogami/bunki/issues/141): held. Each Markdown element rendered without its marks, the HTML tag stayed literal text and a link click left the window on the conversation (J5d). The home view's line under a session still shows marks ([#154](https://github.com/tsukumogami/bunki/issues/154)).
- [#142](https://github.com/tsukumogami/bunki/issues/142): held. Earlier messages loaded each older window at the old end in both orders, with no gap or repeat across the seams, until the record's start (J5e). Reading oldest first the view doesn't keep the item read before in place on v0.5.0 ([#151](https://github.com/tsukumogami/bunki/issues/151), fixed after the release by [#153](https://github.com/tsukumogami/bunki/pull/153)).

## Defects

- [#151](https://github.com/tsukumogami/bunki/issues/151), filed in this walk: Earlier messages loses the reading position when reading oldest first (J5e). [#153](https://github.com/tsukumogami/bunki/pull/153) fixed it after v0.5.0; v0.5.0 shows it.
- [#154](https://github.com/tsukumogami/bunki/issues/154), filed in this walk after searches of open issues for "closing line home" and "markdown home view" found no match: the home view's closing line shows Markdown marks (seen outside J5a to J5e). Open.
