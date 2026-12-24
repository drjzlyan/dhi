# F-200 — opencode runs with DHI's MCP servers only

Status: done (session 75) · clirun, runtime · builds on F-028, F-197 · ADR-0011, ADR-0044

## Problem
opencode loads MCP servers from the user's config, from every `opencode.json` up from the run's folder and from
`.opencode` folders. Their tools skipped DHI's allowlist, scopes and approval cards. A repo's file also outranks
the config DHI passed, so a repo that defined a server named `dhi` replaced DHI's own.

## Behaviour
- Before each run DHI asks opencode for its resolved config (`opencode debug config`, about a second), in the
  run's folder and sandbox.
- `OPENCODE_CONFIG_CONTENT`, which outranks the user's and the repo's files, switches every listed server off for
  that run and names DHI's. Nothing is written; providers, sign-in and plugins stay.
- If the config cannot be read, or has an MCP entry of a shape DHI does not know, the run does not start and the
  thread says why.
- A server you want agents to use goes in Settings → INTEGRATIONS, where DHI's approvals cover it.

## Not covered
- Settings an administrator manages rank higher than this override.
- Copilot loads the user's `~/.copilot/mcp-config.json` servers (listed, not seen in a run) and may load a
  repo's `.mcp.json`; `copilot mcp list` hides the latter. Cursor could not be checked: it was signed out.
- `TestLiveCopilotMCP` (opt-in, costs tokens) panics: it calls `MCPConfigFile`, which copilot no longer has.

## Acceptance
- [x] Real opencode with a fake model is offered DHI's tools only, in a repo and a subfolder, with servers in the
      user's config, `opencode.json` (one named `dhi`) and `.opencode` (`TestOpencodeOffersOnlyDHIsServers`)
- [x] Every run gets the override; an unreadable config stops it (`TestOpencodeRunsWithoutItsOwnMCPServers`)
- [x] Live in DHI with the user's real opencode config: only DHI's server, where F-199 saw four; the config is unchanged
