# F-185 — A crew that cannot start says why

Status: done (M39) · editor, workspace, shell

## Problem
One agent without an engine refuses the whole runtime (ADR-0011: no silent fallback). The reason went
to stderr, which the alternate screen hides until DHI quits. With four agents on the roster:
- `ctrl+a` said "No agents yet" and opened *Pick a team*, offering to build a second team;
- `@forge hello` in a channel was posted and answered by nobody, with no message;
- an assigned card was handed off to nobody, with no message.

Setup reaches this state on its own: the team step lets you decide the engine later.

## Behaviour
- `newAgentRuntime` returns the reason. A missing engine is `runtime.ErrNoEngine`.
- The reason reaches the UI once (`crew.Problem`): the editor, the Workspace and the tab bar.
- `ctrl+a`, `:suggest`, ctrl+k and the AI writer say "your agents can't start: <reason>", not "no
  agents yet". For a missing engine `ctrl+a` opens *Coding agent*, never *Pick a team*.
- The channel shows the reason above the composer for as long as it holds. A hand-off from the board
  says the card was assigned but nobody can start.
- The tab bar shows "agents can't start" where the "N agents working" chip goes.
- DHI never picks an engine by itself (ADR-0011).

## Acceptance
- [x] Roster without an engine: `ctrl+a` runs the `cli` step and names the reason
- [x] No roster: unchanged, *Pick a team*
- [x] Channel and hand-off name the reason
- [x] Live: after the step is saved, `@forge` answers
