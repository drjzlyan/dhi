# F-216 — Your chat with one agent is private

Status: done (session 79) · bus, dhitools, sandbox, runtime · ADR-0058 · builds on F-071, F-214

## Problem
- Every agent could read your direct messages with the others.
- Exported chats were missing from `.dhi/.gitignore`, so a private one could be committed.

## Behaviour
- An agent reads group chats and its own direct messages. For another's it is told the chat is private.
- `channel_read` opens a thread by number, and by default the thread that started the turn.
- A post to another channel lands at its top level, not in a thread that is not there.
- A pull request opened from a private chat is reviewed in the team's channel, or `#general`; the request names only the
  card and the pull request. Before, it was posted in the private chat, where no reviewer was woken.
- `exports/` is ignored by git; DHI offers the addition to existing workspaces.

## Acceptance
- [x] `channel_read` refuses another agent's chat; group channels and threads work
- [x] Real sandbox, macOS and Linux: chat files, edits, exports and traces cannot be opened
- [x] A hand-off from a private chat carries the plan, not the words

## Known limits
- Task cards are shared, including the short summary of each run.
- See ADR-0058.
