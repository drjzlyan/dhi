# F-203 — Plugin hooks in read-only turns, and long prompts with DHI's tools

Status: done (session 75) · runtime, clirun · builds on F-014, F-144, F-179, F-196, F-197

## Problem
- `/plan`, `/review` and `/ask` ran no plugin hooks, so a plugin's block on a tool did not hold there.
- A prompt too long for the command line goes to claude through stdin. That path left out DHI's endpoint,
  `--strict-mcp-config`, the model and the workdir: the run had no DHI tools and loaded the user's own MCP servers.

## Behaviour
- Read-only turns run the hooks a normal turn does: at the start and end of the run, for claude's own tools and
  for every tool DHI serves. A hook that blocks the message stops the turn before the CLI starts, and the thread says why.
- Hooks are the user's commands, so the agent's usual exec scope decides whether they run. The turn's own limits
  still apply to the agent.
- With a long prompt claude gets the same flags as with a short one.

## Not covered
- codex takes no hooks per run (F-179), so its own tools are not hooked in these turns either.
- A hook can write files, in the agent's sandbox: "read-only" limits the agent, not the user's plugins.

## Acceptance
- [x] Hooks run at the edges and reach claude's settings (`TestReadOnlyTurnsRunPluginHooks`)
- [x] A served tool a plugin blocks is blocked (`TestReadOnlyTurnHooksBlockServedTools`)
- [x] A blocked message starts nothing (`TestBlockedReadOnlyTurnNeverStartsTheCLI`)
- [x] Same flags either way (`TestClaudeStdinKeepsEveryOtherFlag`)
