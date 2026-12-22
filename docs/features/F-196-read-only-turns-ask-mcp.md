# F-196 — Read-only turns ask before MCP tools

Status: done (session 75) · mcpbridge, runtime, approvals, settings · builds on F-034, F-144, F-193

## Problem
`/plan`, `/review` and `/ask` narrow DHI's own tools to reading, but connected MCP servers kept the
agent's normal network scope. On `auto`, or after one "always", a turn you started to look at something
could refund an order or close a ticket without asking; a script (F-193) could do it 50 times.

## Behaviour
- In these turns every MCP call asks first, direct or from a script, under the tool's real name. The card
  says it is a read-only turn.
- `deny` stays deny.
- The answer is remembered per tool, for read-only turns only (`mcp-read-only:<tool>`): "always" for a tool
  that reads does not cover one that changes things, and "always" for normal turns does not cover
  read-only ones. Settings → AGENTS lists each by name, and `r` revokes them.
- Normal turns are unchanged.

## Not done
MCP servers can mark a tool `readOnlyHint`. That is the server's own claim, so DHI does not skip the card
for it.

Known gaps, older than this change:
- The gate covers servers connected through DHI. Claude runs with only those (`--strict-mcp-config`); codex
  also reads the user's own `CODEX_HOME` config, and servers set up there do not pass through DHI.
- Plugin hooks (F-179) do not run in read-only turns, so a plugin's block on an MCP tool does not apply
  there. The approval card does.

## Acceptance
- [x] Asks on `ask` and `auto` and past an earlier "always"; "always" covers one tool; a refusal never reaches the server; `deny`
      asks nothing; normal turns unchanged, in direct and code mode (`TestReadOnlyTurnsAskBeforeMCPCalls`)
- [x] Settings names the remembered answer (`TestReadOnlyGrantHasAPlainName`)
