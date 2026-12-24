# F-201 — copilot runs with DHI's MCP servers only

Status: done (session 75) · clirun, runtime, setup · builds on F-197, F-200 · ADR-0011, ADR-0044

## Problem
copilot loads MCP servers from `~/.copilot/mcp-config.json`, from installed plugins and, in a folder the user
trusted, from the repo's `.mcp.json`. Their tools skipped DHI's allowlist, scopes and approval cards. A run
without DHI's tools also kept copilot's built-in GitHub server.

## Behaviour
- Before each run DHI asks copilot which servers it would load there (`copilot mcp list --json`), in the run's
  folder and sandbox, and switches each off for that run by name (`--disable-mcp-server`).
- The built-in GitHub server is off in every run.
- If the list cannot be read, the run does not start and the thread says why.
- Nothing is written to copilot's config. A server you want agents to use goes in Settings → INTEGRATIONS.

## Also fixed
- The setup wizard saved one workspace's steps over the user's `setup.json` and dropped the workspace steps
  already there. It now changes only your own steps in that file, and does not overwrite one it cannot read.
- Finishing or resetting setup erased the git identity kept for one workspace (F-112). It stays now.
- `TestLiveCopilotMCP` (opt-in, costs tokens) no longer panics on a config file copilot stopped using. It has
  not been run since.

## Not covered
- Cursor: see STATE.

## Acceptance
- [x] Real copilot 1.0.88 with a fake model is offered DHI's tools only, in a trusted repo and a subfolder, with
      servers from the user, a plugin and the repo, two of them named `dhi` (`TestCopilotOffersOnlyDHIsServers`)
- [x] A run without DHI's tools is offered no server at all
- [x] A failed listing stops the run (`TestCopilotRunsWithoutItsOwnMCPServers`)
- [x] Saving setup keeps the user file's other entries (`TestForUserKeepsWhatTheRunDoesNotOwn`)
- [x] Saving setup keeps the workspace's git identity (`TestSavingProgressKeepsTheWorkspaceIdentity`)
