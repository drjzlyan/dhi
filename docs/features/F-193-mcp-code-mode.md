# F-193 — Many MCP tools, two tool definitions

Status: done (session 75) · codemode, mcpbridge, hooks, runtime, settings · ADR-0053 · builds on F-034,
F-105, F-122, F-179

## Problem
Every tool of every connected MCP server went to the agent with its schema, on every turn. With a few
servers that is tens of thousands of tokens before any work. Each call was also a model round trip that
read the whole result.

## Behaviour
- When the connected servers' tool list is large (about 5,000 tokens), the agent gets two tools instead:
  **`mcp_search`** finds tools and their arguments by words, and **`mcp_execute`** runs a short
  JavaScript that calls them: `await tools.shop.list_orders({limit: 200})`, loops, filters, returns.
- **Settings → CONFIG → MCP tools:** `auto` (default), `direct` (every tool, as before), `code`.
- Each call a script makes shows in CREW and in the run's trace under its real name, and asks for
  approval by that name.
- The reply lists the calls made and how each ended, so a script that failed half way is not repeated
  blindly.

## Rules
- **A script gets nothing a direct call lacks.** Allowlist, capability scope, approval, plugin hooks
  and secret redaction run on every inner call. Where the CLI fires plugin hooks itself, DHI fires them
  for these calls, because the CLI only sees `mcp_execute`.
- The script runs in a separate process with an empty environment and no file, network, process, module
  or timer access. Limits: 5 s of its own time, 256 MB, 50 calls, 32 KB of source, 24 KB of result.
- Waiting for a tool, or for your approval, does not use the script's time.
- What a hook adds after a call goes to the agent, not into the data the script parses.
- The result is fenced as untrusted once; the list of calls is DHI's own and stands outside the fence.
- No fallback: if the runner cannot start, the reply says so and names the setting.

## Not covered
- Calls run one after another, `Promise.all` included.
- DHI's own tools stay direct.

## Acceptance
- [x] 120 tools: 59,410 characters direct, 1,203 in code mode (`TestFootprintStaysSmall`)
- [x] Approval, scope, hooks and redaction on each inner call, against a real MCP server through the
      turn's loopback endpoint, with a CLI that has native hooks (`TestAScriptsCallsPassEveryCheck`)
- [x] Endless loops, a stuck regular expression, memory growth, deep recursion and call floods each end
      with a named reason, and DHI carries on
- [x] Stopping the turn stops the script
- [x] Live: a stdio server, a script that filters 199 orders and refunds one, both calls approved from
      the CREW row
