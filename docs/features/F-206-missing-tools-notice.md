# F-206 — Say so when an agent ran without DHI's tools

Status: done (session 76) · runtime, clirun · builds on F-011, F-028, F-205

## Problem
- DHI starts a tool endpoint for a run and hands the CLI its address. If the CLI never loads the tools, nothing says so:
  the agent works without commit, card, memory or approval tools. F-205 was one cause.
- When DHI cannot write the per-run tool config, one branch also gave up without a word (ADR-0011).
- `/plan` then blames the agent: "plan_update was never called".

## Behaviour
- DHI counts tool-list requests and tool calls at its endpoint, for each run of the CLI. A run that ended well without
  one gets an alert in its thread that names the CLI and says what to do. At most one per turn.
- No note for a quiet run, for a run DHI stopped itself, or for a failed run, which has its own error.
- The note comes when the run ends: some CLIs connect in the background, so an earlier one could be wrong.
- `/plan` names the missing tools as the reason.
- An alert, because the chat hides plain notices. The older "tools unavailable this turn" notices are alerts now too.
- Only for CLIs seen to ask for the tool list at every start (`ListsToolsAtStart`).

| CLI | Asks before its first model request | Checked |
|---|---|---|
| claude 2.1.355, codex 0.167.0, copilot 1.0.88 | yes, fresh and resumed | macOS, fake model, throwaway home |
| opencode 1.19.0 | yes, fresh (macOS, Linux) and resumed (Linux) | fake model |
| cursor-agent 2026.10.22 | yes, fresh and resumed (`TestLiveCursorMCP`) | macOS, real account |
| antigravity | not known: needs a real account | no note for it |

## Acceptance
- [x] Never asked: one note. Asked, or failed: none (`TestRunWithoutDHIsToolsIsNamed`)
- [x] Once per turn (`TestMissedToolsIsSaidOncePerTurn`)
- [x] Counted per run on one endpoint; a handshake alone does not count (`TestMissedToolsCountsEachRun`)
- [x] `/plan` names the missing tools (`TestReadOnlyTurnPlanWithoutPlanUpdateSaysSo`)
- [x] Live on macOS, real DHI and opencode 1.19.0 with a fake model: 27 tools and no alert; with DHI's config hidden
  from opencode, 9 tools and the alert on screen
