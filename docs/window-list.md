# What a person can do in the window

This is the list of what a person can see and do in bunki's window on a niwa session, whoever
started the session. Each entry names what proves it still works. Look here before you change
the window: whatever is listed has to keep working, or its entry has to change with it.

Continuous integration checks the list on every pull request, with
`go run ./core/tools/windowlist`. It fails when an entry has no proof, when a test an entry
names is gone, always skipped or run by no step, and when such a test has changed since
somebody last read it against the entry.

## How to change an entry

An entry is a heading holding its id, then a sentence or two saying what a person can do, then
its proofs. The id stays the same when the wording changes. The wording says what a person can
do, not how it looks. A proof is one of three:

- A `test:` line names an automated test by its file and its name as written there. The 12
  digits at the end stand for that one test's source.
- A `hand:` line says what is done with the real tools, what counts as a pass, and what hosted
  tests can't show. An entry has one at most. A release is refused until each has passed, or
  its failure is waived, in `docs/window-hand-run.md`, which an agent session writes by running
  `scripts/hand-run.sh`.
- An `eye:` line says why only a person looking can tell. It never holds up a release, and
  never stands beside a `hand:` line.

When you change a listed test, the check fails and shows the entry. If a person can still do
exactly what the entry says, run `go run ./core/tools/windowlist -refresh`, which writes the new
digits and nothing else. If what they can do has changed, first reword the entry to say what a
person does now, then run the same command. Commit the list with your change.

A new thing the window offers gets an entry of its own, with 12 zeros after each test's name
until the refresh fills them in. To retire an entry, delete it in the pull request that takes
the behaviour away, and say why in that pull request's description.

## What the check can't notice

Whoever writes or reviews a change has to watch for these:

- A behaviour that changed while its test still passes.
- A new thing the window offers that nobody listed.
- A change in a helper that a listed test calls, or a skip made there. The digits cover the
  test's own lines alone.
- Digits refreshed without rewording an entry that needed it.
- An entry deleted together with its test.

## Acting on a session

### send-a-message

Write a message to a session that has finished its turn and send it. The session gets exactly
that text, and the window says it was sent.

- test: `core/cmd/bunki-core/send_test.go` "TestSendMessage" 5fe13c88cfde
- test: `ui/test/session.test.tsx` "sendMessage posts the text now to the task's own path" 19ee0200515e
- test: `ui/test/session.test.tsx` "a delivery clears the box and shows the text as sent; other answers keep it" b224467b367c
- test: `ui/test/session.test.tsx` "notices show the sentence and niwa's detail as text" 394e4665f010
- hand: Send a message once the session's turn has ended. Passes when the send answers
  delivered and the session replies to that text. Hosted tests can't show it: their niwa is a
  stand-in, and no session answers.

### hold-a-message

Leave a message for a working session to get when its turn ends, or take it back before then.

- test: `core/cmd/bunki-core/held_test.go` "TestHeldMessages" b94d7570a2c3
- test: `core/cmd/bunki-core/held_test.go` "TestSendModes" fd66931dea37
- test: `ui/test/held.test.tsx` "while the task works the box offers holding, the default, and interrupting" 05a532ad9269
- test: `ui/test/held.test.tsx` "the held strip shows a waiting message with a withdraw control, and a sending one without" 9d42ccfec04b
- test: `ui/test/held.test.tsx` "withdrawing puts the held text back in the box" bda3b954e8f1
- hand: Hold a message while the session works, restart bunki-core, let the turn end. Passes
  when the message is still held after the restart and the session then answers it. Hosted
  tests can't show it: their niwa is a stand-in that decides itself when a session is busy.

### interrupt-a-session

Stop what a working session is doing and give it a message to act on instead.

- test: `core/cmd/bunki-core/held_test.go` "TestSendModes" fd66931dea37
- test: `core/internal/api/requests_test.go` "TestSendWhileWaiting" 635daeedd1bd
- test: `ui/test/held.test.tsx` "while the task works the box offers holding, the default, and interrupting" 05a532ad9269
- test: `ui/test/held.test.tsx` "once an interrupting send is ${answer.result}, the next one goes back to waiting for the turn's end" 379ba086e055
- hand: Interrupt the session with a message while a command it runs hasn't finished. Passes
  when the session replies to the message and the command was never let finish. Hosted tests
  can't show it: whether a turn really stops is up to niwa and Claude Code.

### told-why-not-sent

When a message can't be delivered, read why in the window and keep the text. A session that's
gone says so where the message would be written.

- test: `core/cmd/bunki-core/send_test.go` "TestSendMessageRefused" 27ff392ebe4f
- test: `core/cmd/bunki-core/held_test.go` "TestHeldMessageReturned" e4e2c1408ab0
- test: `ui/test/session.test.tsx` "sendMessage reads refusals, unreadable answers and a refused credential" 7c61ca0cc07b
- test: `ui/test/session.test.tsx` "a delivery clears the box and shows the text as sent; other answers keep it" b224467b367c
- test: `ui/test/session.test.tsx` "notices show the sentence and niwa's detail as text" 394e4665f010
- test: `ui/test/refusal.test.tsx` "after a refused send, the refusal sentence shows once, with niwa's detail, when the list then marks the session gone" 6606564ebbea
- test: `ui/test/held.test.tsx` "a returned message comes back to the box with its sentence, and is taken back" a7eeb0b62880
- test: `ui/test/held.test.tsx` "an unlisted task's returned message shows its sentence and text, and is cleared" 3e668f12ac92
- test: `ui/test/cannotmessage.test.tsx` "a gone session shows the cannot-message paragraph and no message box" 012434806dfe

### remove-a-session

Remove a session from the window after confirming it, or change your mind and keep it. When the
removal is refused, the window says why and the session stays.

- test: `core/internal/api/remove_test.go` "TestRemoveAnswers" 7a41b81ce075
- test: `ui/test/remove.test.tsx` "a listed ${mark} session's header offers Remove session, and the confirmation names it" c90bdb96b735
- test: `ui/test/remove.test.tsx` "Cancel closes the confirmation and sends nothing" 3936fbbb3d6b
- test: `ui/test/remove.test.tsx` "removed goes home and reads the session list at once" cc97fb0339eb
- test: `ui/test/remove.test.tsx` "refused shows the sentence and niwa's detail and leaves the session as it was" b8206c547530
- hand: Stop and clean up the session with niwa. Passes when niwa removes it and bunki's list
  drops it. niwa is called directly here, so this shows that niwa still accepts what bunki asks
  of it, not bunki asking. Hosted tests can't show it: their niwa is a stand-in that removes
  nothing.

### answer-a-permission-request

When a session bunki started asks to use a tool, allow it once or deny it from the window, and
the session goes on accordingly.

- test: `desktop/test/installed.test.mjs` "a permission request shows as a card in the window and Allow once, Deny and Decline and send reach its hook" b62c5c93ed52
- test: `core/internal/permreq/permreq_test.go` "TestDenyAndAllow" 3293a8cdef41
- test: `ui/test/permission.test.tsx` "Allow once posts allow and reads the conversation again" 08631bc05c8e
- test: `ui/test/permission.test.tsx` "Deny on a shortened card posts deny without Show all" 8cdf8121f221
- hand: Ask the session for a command that needs permission and allow it, then ask for another
  and deny it. Passes when neither runs before its answer, the allowed one then runs, and the
  denied one never does and its turn ends. Hosted tests can't show it: they raise the request
  themselves, with no Claude Code to act on the answer.

### read-what-is-asked

Before answering a permission request, read which tool the session wants to use and the whole of
what it would do. A long request can't be allowed until all of it has been shown.

- test: `core/internal/permreq/permreq_test.go` "TestCardText" e233ed2d254f
- test: `core/internal/permreq/edittext_test.go` "TestEditCardText" 0669c992cd08
- test: `core/internal/api/answer_shown_test.go` "TestAnswerShortenedNeedsWholeText" 76448ed6c6af
- test: `ui/test/permission.test.tsx` "the conversation shows the card's tool and command, escaped, with Allow once and Deny" 2a5fe4b740aa
- test: `ui/test/permission.test.tsx` "a shortened card keeps Allow once off until Show all, and Deny on throughout" 89608e56fcf7
- test: `ui/test/permission.test.tsx` "Allow once on a shortened card sends the digest of the whole text it showed" d4a883076e15

### decline-with-a-message

When a session waits on a permission request or a question, turn it down by sending a message that
says what to do instead.

- test: `desktop/test/installed.test.mjs` "a permission request shows as a card in the window and Allow once, Deny and Decline and send reach its hook" b62c5c93ed52
- test: `core/internal/api/requests_test.go` "TestSendWhileWaiting" 635daeedd1bd
- test: `ui/test/waiting.test.tsx` "for a Waiting task the box warns that sending now declines the wait, holding by default" c819738aac5f
- test: `ui/test/held.test.tsx` "Decline and send on a Waiting task sends without interrupting and says the request was declined" 349ea3f1b62f
- hand: Ask the session for a command that needs permission, then decline it with a message.
  Passes when the request goes from the window, the command never runs, and the session replies
  to the message. Hosted tests can't show it: only a real niwa and Claude Code end the prompt
  the session is stopped on.

### answer-in-the-terminal

When the window can't answer what a session waits on, read what kind of wait it is and copy the
command that opens the session in a terminal.

- test: `desktop/test/installed.test.mjs` "a task waiting on a question shows the hand-off notice, and Copy puts exactly its attach command on the clipboard" a3b4f3f70da5
- test: `core/cmd/bunki-core/handoff_test.go` "TestEndToEndHandOff" c98cfa45e076
- test: `ui/test/waiting.test.tsx` "a hand-off notice names the wait, says the page can't answer it and shows the command" a6633d3bc8df
- test: `ui/test/waiting.test.tsx` "Copy puts exactly the command on the clipboard and says so" ec268d779f93
- hand: Have the session put one question to the person. Passes when bunki shows it waiting on
  a question, with the notice and the command that attaches to it. Hosted tests can't show it:
  they write the record that says a session waits on a question, and Claude Code may change it.

### keep-sessions-after-quitting

Quit bunki and every session goes on without it. It can still be messaged from a terminal, and
what it did meanwhile shows when bunki is opened again.

- test: `core/cmd/bunki-core/terminal_test.go` "TestEndToEndTerminalSession" 83d053d26ded
- hand: Stop bunki-core, message the session with niwa, start bunki-core again. Passes when
  bunki-core stops cleanly and the session's reply shows after the restart. Hosted tests can't
  show it: the session they leave running is a stand-in process that answers nothing, and they
  never open bunki again on it.
