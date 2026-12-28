---
schema: design/v1
status: Current
problem: |
  A session whose process bunki holds itself can ask the person a question
  with Claude Code's `AskUserQuestion` tool. bunki refuses every one at once,
  so the agent never gets an answer. Answering means sending the tool call
  back with something added to it, while the rule for every other call is that
  an allow leaves the call exactly as the person read it.
decision: |
  `permreq.Hosted` holds a question as it holds a permission request, under the
  same time limits, and shows it as a `question` of its own in the
  conversation document. A click names the options by position, and
  `Hosted.AnswerQuestion` turns that into text. `child.Answer` carries the
  text in a field of its own, and `core/internal/child` puts it into the
  call's own input. An allow with any other changed input is still refused.
  Closing the question is a deny.
rationale: |
  With the answers in their own field, no caller ever hands over a changed
  input, so the old rule needs no exception that a permission request could
  slip through. Naming options by position means the text sent is the text
  the agent offered, whatever the page drew. A separate document field keeps a
  page that knows only permission cards from drawing Allow and Deny on a
  question.
---

# DESIGN: questions held for the sessions bunki runs

## Status

Current

## Context and Problem Statement

`core/internal/child` runs one Claude Code process for a session and reads its
stream. A permission request arrives there as a `can_use_tool` control request,
and so does a question, as a call of the tool `AskUserQuestion`.
`permreq.Hosted` holds the permission requests until a person clicks, a limit
passes or the session no longer needs an answer. It refuses a question at once.

Per Claude Code's public documentation, the call's input holds `questions`,
each with its `question` text, a short `header`, `options` (a `label`, a
`description` and sometimes a `preview`) and `multiSelect`. A host answers by
allowing the call with an `updatedInput` that repeats the questions and adds
`answers`, an object from each question's text to the text of its answer. An
`updatedInput` replaces the whole input.

Today a reply never changes a call's input. `child` sends an allow that sets
`Answer.Input` as a deny, because the person read the original call and not
the changed one. A question needs a way through that leaves this rule whole.

This design covers the sessions whose process bunki holds. For the sessions
niwa runs, see
[DESIGN-bunki-terminal-questions](DESIGN-bunki-terminal-questions.md).

## Decision Drivers

- Only a click on that question may produce a reply that says a person
  answered it.
- A permission request's allow never changes its input.
- The agent receives an option's label exactly as it wrote it.
- The person sees everything the agent asked, with invisible characters shown.
- Adding questions leaves the code that already calls `permreq.Hosted` compiling.

## Considered Options

### Decision 1: How an answer reaches the reply

#### Chosen: the answers in a field of their own

`child.Answer` gets `Answers map[string]string`, from a question's text to its
answer. `answerLine` builds the `updatedInput` from the request's own input and
these answers. `Answer.Input` stays refused for every tool.

#### Alternatives Considered

- **Let `Answer.Input` through for a question.** The caller could then change
  the questions too, and `child` would have to compare two inputs to notice.
- **Deny, with the answer in the message.** The agent would read the answer as
  a refusal, and the reply would say the person rejected the question.

### Decision 2: What a click carries

#### Chosen: positions, or typed text

A click names each question by its position, and its options by theirs.
bunki-core looks up the labels in the request it holds.

#### Alternatives Considered

- **The label's text.** The page only has the label with invisible characters
  escaped, so an unusual label would come back changed.

### Decision 3: Where the page's data holds a question

#### Chosen: a `question` field beside `card`

#### Alternatives Considered

- **A `card` with extra fields.** A page that doesn't know the fields would
  draw Allow once on a question, and `card`'s text would be raw JSON.

## Decision Outcome

### An answered question and an allowed command

| | Allowed command | Answered question |
|---|---|---|
| What the person decided | that this call may run | the text the agent gets back |
| `updatedInput` | the call's own input, unchanged | the call's own input, with `answers` set |
| Who builds it | `child`, from the request | `child`, from the request and the answers |
| The method | `Hosted.ApplyAnswer` | `Hosted.AnswerQuestion` |
| The line it leaves | `allowed` | `answered` |

The two never stand in for each other. `child` sends a deny, labelled as
bunki's own refusal, for each of these:

- an allow that sets `Input`, for any tool;
- an allow with `Answers` for a call that isn't a question;
- an allow of a question with no `Answers`;
- an allow whose `Answers` name a question the call doesn't ask.

The input an agent sends may already hold `answers`, `annotations` or
`response`, which are the answering side's fields. `child` drops all three
before it adds the person's answers, so nothing the agent wrote there goes back
as the person's words.

### Who may mark a reply as the person's

`child.Answer.ByPerson` says a person gave the answer. Two methods may set it,
each run by a click on the page: `Hosted.ApplyAnswer` and
`Hosted.AnswerQuestion`. `readonlycheck` fails any other code that sets the
field, and any code but the answer endpoint's handler that calls either method.

| What happened | Reply | Label | Line |
|---|---|---|---|
| The person picked options or typed a text | allow, with the answers | `user_temporary` | `answered` |
| The person answered some of the questions | allow, with those answers only | `user_temporary` | `answered` |
| The person closed the question | deny, saying so | `user_reject` | `dismissed` |
| Nobody had it open, the person left, or nobody answered in time | deny, saying so | `config` | `refused`, with the reason |
| The session was interrupted or stopped, or bunki closed | deny, saying so | `config` | `refused`, with the reason |
| The person sent a message with "Decline and send" | deny, saying that the message comes next | `config` | `declined` |
| bunki can't show the question | deny, saying so | `config` | `refused`, `cannot_show` |
| The session took the question back | none | none | `withdrawn` |

A question left out of a partial answer is left out of `answers`. Nothing is
sent in its place. A closed question sends no answer and records none: its line
says `dismissed`. These are the rules of shirabe's
[design for hosted session answers](https://github.com/tsukumogami/shirabe/blob/main/docs/designs/DESIGN-hosted-session-answers.md).
That design also covers a person who sends a chat message while a question is
open. The session manager has the act for it (`Manager.DeclineAndSend`), and the
line then says that the message closed the question. The route that sends messages
uses it for every message sent while something is open, but for "Send when the turn
ends", which waits and leaves the question open.

## Solution Architecture

### What the page gets

The conversation document (`bunki.conversation/v1`) gets an optional
`question`, the oldest open one of the session. A `card` can be there too, for
a permission request; each is answered by its own id.

```json
{
  "id": "5b0c...",
  "raised_at": "2026-01-02T03:04:05Z",
  "questions": [
    {
      "header": "Database",
      "text": "Which database should this use?",
      "multiple": false,
      "options": [
        {"label": "SQLite", "description": "One file, no server"},
        {"label": "Postgres", "description": "A server", "preview": "docker run postgres"}
      ]
    }
  ]
}
```

Every text has its invisible characters shown as escapes, as a card's has.
None is cut, so there is no `shortened` and no digest to send back. A question
whose input is larger than 64 KiB is refused as one bunki can't show. So is one
that isn't in the documented shape, has two keys that differ only in case, asks
the same text twice, since answers are keyed by that text, or offers the same
label twice for one question, since the agent couldn't tell which was picked.
Two texts count as the same when they differ only in white space, or in an
invisible character and its escape spelled out. Letters that only resemble each
other aren't caught, nor is an accented letter written two ways. Each question
needs its text and at least one option, and each option its label; `header`,
`multiSelect`, `description` and `preview` may be missing. A field outside the documented shape is ignored: it isn't shown, and it goes
back in the input as it came, but for the three `child` drops.

The `question` field is documented and generated into the schema here. Filling it in is
the API's part, and drawing it is the page's. The page draws it in one
self-contained component file with one mount point, given the document's
`question` and one callback for the answer. The component fetches nothing
itself, so it doesn't depend on how the page gets its data.

### What a click gives back

```go
type Pick struct {
	Question int    // position in questions, from 0
	Options  []int  // positions in that question's options, from 0
	Text     string // what the person typed instead of, or beside, the options
}

func (h *Hosted) AnswerQuestion(ctx context.Context, taskID, id string, picks []Pick) string
```

A question that takes one answer needs one option or a text. One with
`multiple` takes any number of options and a text as well, joined with `", "`
in the order the agent offered them, the text last. Labels that hold `", "`
themselves can then read as another choice. That's a limit of the protocol,
which has one string per question. A question the person skipped has no `Pick`.

The result is `""` once the reply is on its way, `ended` when the question is
no longer open, and `not_chosen` when the picks aren't an answer: none at all,
a position that doesn't exist or is named twice, two options for a single
choice, or no option and a text with nothing in it a person could see. It's
also the result when the id is a permission request's. After `not_chosen` the question
stays open. `AnswerQuestion` doesn't limit how long a text is; the API route
that takes one has to.

`ApplyAnswer` closes a question with its deny, and its allow gives `not_chosen`.
Both methods take the HTTP request's context, and give `not_known` when it ends, or
5 seconds pass, before the reply is on its way or dropped.

## Implementation Approach

1. `child`: the `Answers` field and the reply built from it.
2. `pagedata` and `schemagen`: the `question` shape and the outcomes `answered`
   and `dismissed`. The refusal reason `question` goes, since nothing gives it
   any more.
3. `permreq.Hosted`: reading, holding, answering and closing a question.
4. `readonlycheck`: both rules cover `AnswerQuestion`, with planted violations.
5. `fakeclaude`: asks a question in the documented shape and reads the chosen
   option out of the reply.

## Security Considerations

A label, a description or a preview is the agent's text and may try to mislead.
It is sent as text with invisible characters escaped, and the page must draw it
as text. An answer runs nothing by itself: it gives the agent words, and a
command the agent then wants to run raises its own permission request.

## Consequences

### Positive

- An agent in a session bunki runs can get an answer and go on.
- The rule against changed input has no exception.

### Negative

- The shapes come from Claude Code's public documentation. The tests use a
  scripted child, so no real Claude Code has been seen to accept them. The
  header of `core/internal/child/protocol.go` lists each one.
- A question shares the permission request's ten-minute limit, which may be
  short for one that needs thought.
