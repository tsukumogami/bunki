---
schema: design/v1
status: Current
problem: |
  A session niwa runs can ask the person a question with Claude Code's
  `AskUserQuestion` tool. bunki's hook leaves every one in the session's own
  terminal, so a person reading that session in the window has to go there to
  answer.
decision: |
  While a window that says it draws questions has the session's conversation
  open, `permreq.Table` holds the question the hook brings, the conversation document carries it as `question`,
  and a click's answer goes back through the hook as the call's own input with
  `answers` added. In every other case the hook prints nothing and the question
  stays in the terminal. A question meant for a decision record is shown but not
  answered in the window.
rationale: |
  The terminal can always take the answer, so bunki never has to refuse or
  answer a question itself: when nobody is there to click, it steps aside.
  Keeping questions apart from permission requests leaves the way those are held
  untouched, and keeping what the hook prints in one package makes a change of
  hook event a small one.
---

# DESIGN: questions of the sessions niwa runs

## Status

Current

## Context and Problem Statement

A permission request of a session niwa runs reaches bunki through Claude Code's
`PermissionRequest` hook. `bunki-core hook` hands it to bunki-core over
`hook.sock`, `permreq.Table` holds it, and the hook prints allow or deny once the
person clicks. A question raises the same hook, and until now the hook left it
in the terminal without asking bunki-core.

[DESIGN-bunki-held-questions](DESIGN-bunki-held-questions.md) covers the sessions
whose process bunki holds itself. It settled what the page gets, what a click
sends and how picks become text. This design uses all three as they are.

[PRD-bunki-permission-requests](../../prds/PRD-bunki-permission-requests.md) left
answering a question in the page out of scope. This takes it in. The PRD's rule
that a question gets a hand-off notice and never a permission card still holds.

Two things are different here. The session has a terminal where the question can
still be answered, and the answer travels as a hook's output, not as a reply on
a stream bunki holds.

### What the documentation says, and what isn't known

Per Claude Code's public [hooks reference](https://code.claude.com/docs/en/hooks),
a `PermissionRequest` hook may return `decision.behavior` `"allow"` with an
`updatedInput`, which replaces the call's whole input. It says
`AskUserQuestion` needs that field, and that answering one means returning the
original questions with an `answers` object from each question's text to its
answer. These points aren't settled by it, and bunki's tests, which run a
scripted hook, can't settle them:

- whether a question in a terminal session takes the hook's answer;
- whether the hook runs for a question when permission prompts are skipped;
- what the terminal shows while the hook waits (see "The hold" below);
- what the session's status record says while a question waits on its hook;
- how Claude Code labels the result of a question a hook answered.

## Decision Drivers

- Only a click on that question may return an answer.
- A question nobody can see in a window waits no longer than it does without
  bunki, or a few seconds at most when bunki-core hangs or is starting.
- Permission requests behave exactly as before.
- A change of hook event is one small change in one place.

## Considered Options

### Decision 1: Which questions the window may answer

The label on a question a hook answered is unmeasured: the hook's output has no
field for one, and the public documentation doesn't say what is written. So this
design plans for the case where the answer reads as a hook's and not as the
person's. A tool that keeps a record of the person's own answers, such as the one
in tsukumogami/shirabe#3190, wouldn't take it.

#### Chosen: show a question meant for a record, and leave its answer to the terminal

It is served with `answer_in_session` set to `for_record`, so the page can show what was asked
and say to answer in the session's terminal. bunki-core refuses an answer to it.
The hook lets go at once, so the terminal has it with no wait. This holds
whichever label the real program turns out to write.

`forRecord` in `core/internal/permreq/asked.go` tells one apart, and is the only
place that does. It follows the two forms koto's decision questions are asked in:

- a question's `header` is `#` and eleven hex digits, the `prompt_header` koto
  gives for the question, so an ordinary header such as `#236` doesn't count;
- a question's text, header or option names one as `[need <identity>]`.

One such question in a call marks the whole call, since they are answered
together. This guards against a mistake, not against an agent working around it:
one that asks a recorded question and leaves out both forms gets an ordinary
card, and the record then has no answer it can take.

#### Alternatives Considered

- **Answer it, and say the answer wasn't recorded.** The session would go on
  with an answer its record doesn't have, and the person would be asked again.
- **Don't show it.** The person would see a waiting session and not what it
  asked.

### Decision 2: When a question is held

#### Chosen: only while a window that draws questions has the conversation open

The page asks for its open conversation again every few seconds, from the window
it holds (`?from=`). A page that draws a question's card adds `questions=1` to
that read. `Table.Viewed` notes each read with both, and a conversation counts as
open for 15 seconds after the last (`ViewedFor`). `drawsQuestions` in
`core/internal/api/api.go` is the one place that reads the word, and any value but
`1` counts as none. The home view reads conversations too, without `from`, and
doesn't draw a question, so its reads don't count. When and how often the page
reads doesn't change.

So a page without the card, as bunki's was when this was written, holds nothing:
its questions go straight to the terminal, as without bunki.

A question that arrives with no open conversation goes back at once, before
bunki-core looks the session up, so it waits on nothing but one local
connection. A held one goes back when the reads stop.

#### Alternatives Considered

- **Hold every question, as permission requests are.** Someone working in the
  terminal would wait on a card nobody is looking at.
- **Any read of the open conversation.** A page that can't draw the question
  would keep it from the terminal for two minutes with nothing to click.
- **The page's presence word.** It says a person is at a window, not that the
  window shows this conversation.

### Decision 3: What closing a question does

#### Chosen: the hook prints nothing, and the question stays in the terminal

This differs on purpose from a session bunki runs, where closing sends a deny.
That session has no terminal, so without a deny it would wait forever. Here the
terminal still has the question, and a deny would end one the person only meant
to set aside in the window. The two must not be made to match.

#### Alternatives Considered

- **A deny, as for a session bunki runs.** The question would be gone from the
  terminal too.

## Decision Outcome

| What happened | The hook prints | Line in the conversation |
|---|---|---|
| The person picked options or typed a text | allow, with the answers | `answered` |
| The person closed the question | nothing | none |
| No window that draws questions has the conversation open, or it stopped being open | nothing | none |
| Two minutes passed; the page still shows it, marked `stood_too_long` | nothing | none |
| It is meant for a record; the page shows it, marked `for_record` | nothing, at once | none |
| bunki can't show it (`readQuestions`) | nothing, at once | none |
| It ended in the session | nothing | `ended_in_session` |
| The session asked a newer one | nothing | none |
| bunki-core stopped or isn't running | nothing | none |
| bunki-core hung before it said it holds the question, or is still starting | nothing, within 3 seconds | none |
| bunki-core said it holds the question and then hung | nothing, after 2 minutes 30 seconds | none while it hangs |

The hook never prints a deny for a question. In every row where it prints
nothing, the question stands in the session.

### The hold

The documentation doesn't say whether the terminal shows the question while the
hook is still waiting. If it doesn't, a person at the terminal sees a session
that has stalled. How long that can last:

- after the window leaves the conversation or closes, 15 seconds. The page reads
  every 5 seconds, and rests longer after a slow list, so a shorter limit would
  drop a question somebody is reading;
- with the conversation left open, 2 minutes (`QuestionTime`). A window can be
  left open at home while the person answers from a phone, and a question that
  showed nowhere else would be kept from them. For a permission request the
  terminal's own dialog was measured to stand during the hold
  ([DESIGN-bunki-permission-requests](DESIGN-bunki-permission-requests.md), "First
  answer wins"). For a question, on the same event, that's likely and not
  measured. Once it is, this limit can be `StandingTime`, the 45 minutes a
  permission request has.

The hook waits that long only for a question bunki-core said it's holding. When
`Table` holds one, it first sends the hook a line whose `decision` is `holding`.
Until that line comes the hook waits 2 seconds after connecting
(`hookclient.FirstWordTime`), and the connect itself has a limit of 1 second. So a
bunki-core that hangs, or one still starting, which opens its socket before its
first niwa runs and serves it after them, keeps a question no page can show for 3
seconds at most. A bunki-core that isn't holding the question closes the
connection at once. If the hook has already left when bunki-core gets to its
question, the line can't be sent and the question isn't shown. A line sent just as
the hook gives up can still go through: the question then shows for a moment and
leaves an `ended_in_session` line, and it stands in the session all the same.

After the line, the hook has its own limit, 2 minutes 30 seconds
(`hookclient.QuestionTime`), for a bunki-core that hangs while it holds one. It has
to stay longer than `permreq.QuestionTime`, so change the two together. For a
permission request there is no first line, the hook still waits 45 minutes 30
seconds, and the time the plugin gives the hook is the same for both.

After the two minutes the page still shows the question, with
`answer_in_session` set to `stood_too_long`, so the card can say to answer in the
session and why. Closing the question in the window hands it to the terminal at
once. The hold doesn't depend on the window being visible or in use.

## Solution Architecture

### The hook

`core/internal/hookclient` forwards a question as it does any other call, and
waits less long for its answer (see "The hold").
bunki-core's answer line gets one more field, `updated_input`. For a question,
the hook prints an allow only when that field is there, and prints nothing for a
deny; for any other tool, it prints nothing when the field is there. `render` is
the one place that knows the event's name and the shape of its output.

### The table

`core/internal/permreq/asked.go` holds one question per session, in a map of its
own beside the permission requests, so neither can push the other out.
`readQuestions`, `chosen` and `shownQuestion` are the ones
`permreq.Hosted` uses. The changed input is built by `child.AnsweredInput`, also
shared: it adds `answers`, and drops any the agent wrote there itself.

The harness doesn't end a hook whose question was answered in the terminal. As
for a permission request, two readings of the session's status record out of
waiting, at least a second apart and after the page first got the question,
close it. Any other reading keeps it: a waiting one whatever it says the wait is
for, and one that can't be read. If the record turns out not to say waiting while
a question waits on its hook, bunki takes the question off the page within
seconds, and the question stands in the terminal.

A session's newer question takes an older one's place, and the older one's hook
gets nothing. The older one was most likely answered in the terminal before a
reading said so, and a click must not go to a question that's over.

### The routes

`GET /api/tasks/{id}/conversation` fills in `question`, and the hand-off notice
stays beside it. The home view reads the same document and draws no question, and
a page without the question's card draws none either, so the notice has to say
where to answer. A page that draws a question it can answer may leave the notice
out.

`POST /api/tasks/{id}/requests/{request}` takes one more answer:

```json
{"answer": "choose", "picks": [{"question": 0, "options": [1], "text": ""}]}
```

A typed text may have 2,000 characters; a longer one is refused as a bad
request. So is a pick with no `question`, or a null place, which would otherwise
read as the first. `{"answer": "deny"}` closes a question, and `{"answer": "allow"}` is
refused with `not_chosen`, as are picks that aren't an answer. The question then
stays open. `ended` and `not_delivered` mean what they do for a permission
request.

## Security Considerations

An answer runs nothing: it gives the agent words. `readonlycheck` lets only the
answer endpoint's handler call `AnswerQuestion`, so no other code can return one.
The question's texts are the agent's, sent with invisible characters escaped and
drawn as text.

## Consequences

### Positive

- An ordinary question can be answered where it's being read.
- With no window open, a session behaves as it did.

### Negative

- The points under "What the documentation says, and what isn't known" need a
  check against the real program.
- A window left open on a conversation holds its question for up to 2 minutes,
  and a person who takes longer to answer has to go to the terminal.
- Until the page draws the question and says so (#234), no question is held, and
  none can be answered in the window.
- The first read after a conversation is opened has no `from`, so a question
  raised before the next, normally 5 seconds later, stays in the terminal.
- Where niwa's listing takes several seconds, the page's reads can come 15
  seconds or more apart, and a question somebody is reading then goes back to
  the terminal.
- A bunki-core that works but takes over 2 seconds to say it holds a question
  loses it to the terminal, and one that hangs or is starting keeps it from the
  terminal for up to 3 seconds.
