# How the page looks

Read this before changing the page's styles, colours, fonts, Markdown reader or marks.

## Tokens, colours and fonts

The page's colours, typefaces, spacing and radii are the tokens in
`ui/src/tokens.css`, light in `:root` and dark under
`prefers-color-scheme: dark`; a page test holds them to the token blocks of
`docs/wireframes/visual-design/index.html`. `ui/scripts/css.mjs` reads the
stylesheets with a strict reader of its own (a construct outside its subset
is an error naming the line), and two checks use it. `npm run lint` also runs
`scripts/lint-css.mjs` over `styles.css` and `fonts.css`: no colour value and
no spacing or radius length that isn't a token, zero or listed in
`ui/css-exceptions.json`, the gold tokens only on the Waiting on you
mark, a need's stop marks, the count, a card of the Waiting screen, the permission request and the question card, and the danger tokens only on error and
refusal selectors, the button that removes a session and the menu item before it (the class lists are
`GOLD_CLASSES` and `DANGER_CLASSES` in `css.mjs`; add a class there when a new selector needs one of those colours).
`npm run contrast` checks every pair in `ui/contrast.json`
in both modes (4.5:1 for text, 3:1 for a mark or the focus outline) and fails
on a colour token that is in no pair and not listed as decorative, so a new
colour token needs a pair, and the design page has to hold it too. The count
takes the design's gold pill, at `--t-bar`, only while somebody waits, and the
permission card and the question card the design's surface, border, buttons and
gold top edge, a card's only gold; `ui/test/cardband.test.ts` compares
those rules with the design's, and fails on gold in any part of a card, which the
lint lets through. A card's shadow is a solid colour, since the page has no
transparent ones: `--sheet-card-shade` is the sheet with 12% black over it. The four `.woff2` files under `ui/src/fonts/` are
committed subsets; `ui/src/fonts/README.md` records each one's source,
command, SHA-256 and characters, and a page test fails when the page's words
or bunki-core's sentences use a character a file lacks, so rebuild the
subsets as the README says when that happens. The build copies them to
`dist/assets` under hashed names and fetches nothing.

The interface is set in the system's own typeface: `--f-ui` names each system's,
since a Linux browser's `system-ui` can be another face than the desktop's, and
`npm run lint` holds the list and its order. The page brings only
M PLUS 1 Code, for machine values, and Shippori Mincho B1, for the wordmark.
`npm run lint` also fails on a type size under 12px, 12px anywhere, a
session's name in the list that isn't 14px, conversation text that isn't
15px, a size without its line height, and a typeface other than the system's
off the machine values and the wordmark. An agent's text in the pane is 14px
beside the conversation and 15px in its place: selectors that begin with
`.agent-view` are held to the first, and those that begin with `.pane.over` to
the second. Neither text may inherit its size.

One rule at the end of `styles.css` gives every button and row, and a link
that stands on its own, its look under the pointer and while pressed: the
fill turns to `--hover`, then `--press`, and nothing else changes, but for
controls with a rule of their own. The three dots in a conversation's header
(`.head-button`) and a row for what a session ran (`.call-row`), drawn in `--ink-2`,
turn to `--ink` too, by rules beside the shared one. They're grey so that they stay
behind the session's name and the messages, and take the text's ink once a person
reaches for them. A grey icon around the
sheet (the fold button, the icon bar with its words) does
the same with the rail's inks. The workspace's name in the title bar has the fill
alone. New session's edge turns to the accent under the pointer while its fill
stays, and a press changes the fill. `TURNS_TO_INK`, `TO_INK` and their tests
in `answers.test.tsx` hold which controls may. Of Tree and Flat
(`.rail-view-part`), the one that isn't chosen keeps its fill under the pointer,
and its word turns to `--rail-ink`. The button that removes a session has
`--danger-hover` and `--danger-press`: `--danger` 8% lighter under the pointer
and 8% darker while pressed, in light and dark alike, so that a press never
looks like more of the same. While it's pressed its words darken as much, from
`--on-danger` to `--on-danger-press`, as the design has it. A link in
running text (`.markdown a`) takes no fill: its underline thickens to 2px
under the pointer, and it turns to `--ink` while pressed. The name and the question
on a card of the Waiting screen look the same under the pointer and pressed, and
have only the focus outline. The selected row in
the rail has a pair of its own, `--rail-selected-hover` and
`--rail-selected-press`, its own fill mixed with a little of the ink, so it stays
apart from the other rows. What else is chosen around the sheet, which is an
entry at the top of the list or in the icon bar, Tree or Flat and the pane's tab,
turns to `--rail-current-press` while pressed, which goes a little further in dark. The grey number
of Waiting on you turns to the ink with it, in the list and in the icon bar, since
it would fall under 4.5 to 1 on that fill in dark. The word Stuck turns to `--rail-danger-lit` on the selected row's two fills. The open row
of what a session ran has `--open-hover` and `--open-press`. Each surface
names its own pair near the top of the file; a control with a fill of its own
names one too. Each text or mark colour drawn on those fills needs a pair in
`ui/contrast.json`. The light `--waiting-mark` is as dark as it is for that
reason: the gold before it fell under 3 to 1 on `--main-press`. The other inks
were chosen for the look, not because a pair failed.
`ui/test/answers.test.tsx` finds every control on the
views in `ui/test/views.tsx` and reads `ui/src` for one that no view draws, so
a new control needs a view there. It works the stylesheet out with
`ui/test/cascade.ts`, which throws on a selector it can't read, so a new kind
of selector is added there. It skips the rules for a low window, so it throws on
each that its `LOW_RULES` doesn't list whole: a new or changed one is listed
there with the reason why it hides nothing. For the dark setting it skips two
things, the sheet's own shadow, and the shadows drawn before and after what floats,
whose class names it holds, so a new box that floats is added there. Of the rules for
forced colours it skips only those that hand a round choice or a tick box back to
the browser, listed whole in `FORCED_RULES`; any other throws.

The question card's round choices and tick boxes, and the make form's tick boxes,
have the page's look, not the browser's: 13 pixels, as the browser draws them, so
nothing beside them moves, an edge in `--line-strong` at rest, and the accent as
their fill once chosen, with the mark in `--on-accent`. One that's off is grey,
chosen or not.
Under forced colours the browser draws them itself. A field's example text is
`--ink-3` on the sheet and `--rail-ink-2` in the list's search field, both at full
opacity, which keeps it readable. `ui/test/fieldlooks.test.tsx` holds both on
every view in `views.tsx`: a colour of the page's own in each state, from a pair in
`ui/contrast.json`, and no two states alike. It reads `ui/src` for one that no
view draws, so a new one needs a view there. A click changes an input's `checked`
property and not its attribute, so a test that clicks asks `readLive` in
`cascade.ts`, which reads the property. The two round choices over the message box
still have the browser's look, and the test leaves them out by name
(`LEFT_OUT`); it fails once they're gone, and the name goes with them.

The agent's text in the conversation goes through `AgentText` in
`ui/src/markdown.tsx`, a hand-written reader of the Markdown agents write
that builds React elements only: a tag in the text stays text, a link is
an anchor (opening a new window, which the app hands to the browser) only
for an http: or https: address, and a person's prompt stays plain.

## Session marks

A session's state is drawn by `ui/src/Mark.tsx`, on the rail and in the
conversation's header alike: a 14 pixel inline SVG, hidden from assistive
technology, then the state's word. One table there maps each mark value to
its shape, word and class, so a new mark value is one row and one colour rule
in the mark block at the end of `styles.css`. There are eight states, each with
a word and a shape no other has. A session niwa refused a message to has no
state of its own: it reads Session gone when the reason says its instance, job
or record is gone (`goneReasons`), and Can't tell for any other, with the
reason's sentence in the card beside the row. A `gone` one reads Session gone whatever
niwa refused it with. Of the states only Waiting on you is gold (`mark-asks`,
the class `ui/scripts/css.mjs` lets take a gold token beside a need's stop
marks, the count's, a waiting session's, the permission card's and the question card's): its diamond and sign (`mark-gold`,
`mark-sign`) are the same pair on every surface. The parts knocked out of a
need's stop mark (`mark-knock`) take the surface the mark sits on.

A row of the list is one line, 30 pixels high whatever its session waits for:
the shape, the name and the state's word (`StateWord`), so its mark is
`compact` and `wordless`. The name gives way first when there's no room, but on a
collapsed row it keeps six letters (see "The tree" in `ui-views.md`). For
its sake an open branch's toggle takes no room from its row but where a finger can press, and from the tree's third level down a row has
its parts 4 pixels apart, not 8, and Waiting on you shows as
"Waiting", its last two words (`word-rest`) hidden from sight alone. The installed test measures that such a row shows at least 12 characters
of a long name, and all of a 20-character one before niwa's ending.
Everything else about the session is in the card beside the row, which has the sheet's
ground and edge (see "The card beside a row" in `ui-views.md`), and the shadow of what
floats over a conversation.

The focus outline is the accent on every surface, the panel too. The selected row and
the current item of the menu have their line round them, outside their fill, so the
list leaves a pixel free at its top and beside its rows, where it would be cut off.

The title bar, the left side and the window's ground are one panel (`--rail`),
which `.layout` draws, with no line between them;
`desktop/src/shared/titlebar.ts` holds the same colours for the window's own
controls.
The main area lies on the panel as a sheet, and every screen in it is drawn on
that; the "Starting" notice before there's a window to draw has none. The
sheet's look is the class `sheet`, which one element has at a time and no other
rule copies: its ground (`--sheet`), corners, edge and shadow. The edge is a
border, so it takes a pixel of room on each side and nothing on the sheet can cover
it. The class also gives what lies on it the sheet's colours under
the usual names (`--surface`, `--canvas`, `--line`, `--sunken`, `--hover`,
`--press`), so a card or a button is written as anywhere else, and each pair on a
main surface in `ui/contrast.json` has its twin on the sheet. `.main` holds only
the sheet's place: 8 pixels of panel beside and below it, and none below in a
window up to 420 pixels high, where the text needs the height. A list laid over the
page goes down to the window's lower end, and has the panel's line (`--rail-line`) for
an edge on every side but the window's own. The colour file
takes no transparency, so the shadows are solid colours worked out over the panel. In
dark the near shadow is 3 pixels soft instead of 2, and darker than the far one, since
the two would darken each other where they overlap.
Scrollbars have no track: where they take room a square one would cover the
sheet's corners. The conversation's and the pane's are thin and in the line of what they lie
on. A box that scrolls inside one of them takes its colour but not its width, so it's
named in the same rule; a new one needs its name there. On a low window the whole
conversation scrolls, so it's in that rule too, and the message box's part under it
takes the window's own colour back. The colour leaves the bars macOS lays over the page as they are.
`ui/test/sheet.test.tsx` holds the rules above, but not how macOS draws its bars or
how the shadows' colours were worked out.
What floats over a conversation, the header's menu, its two hints and the card of
the removal's question, has shadows with an opacity. They're two empty boxes of its
own, before and after it, since a solid colour can't be worked out over text. The
dimming under the card is a box of its own for the same reason, in `--dim`.
`ui/test/mark.test.tsx` fails when two of the drawings are equal
once class and colour are taken away, or differ from the design page's symbols.
