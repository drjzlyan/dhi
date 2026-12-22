# ADR-0053: MCP code mode — search and execute instead of every schema

Date: 2026-12-22 · Status: accepted (user request, session 75) · Companion to: ADR-0005 (pure Go),
ADR-0011 (no silent fallback), ADR-0022 (third-party MCP trust), ADR-0043 (standard MCP servers),
ADR-0044 (the user's system), ADR-0046 (untrusted fence)
Serves: F-193.

## Context
Every tool of every connected MCP server is listed to the agent on every turn, with its schema. A few
servers cost tens of thousands of tokens before any work, and each call is a model round trip, with the
whole result passing through the context. Cloudflare's Code Mode shows another shape: two tools, one to
search the catalog and one that runs a short script against it.

## Decision
1. **Only third-party servers.** `mcp_search` and `mcp_execute` replace the bridged `mcp__…` tools. DHI's
   own tools stay direct: they are few, and the model should see them.
2. **JavaScript, in goja.** Models write it best, and goja is pure Go (ADR-0005). Starlark was the
   alternative: hermetic by design, but models write it less reliably, and it has the same gap as goja,
   no memory limit.
3. **The script runs in its own process.** An in-process interpreter cannot cap memory, and running out
   would take the editor and unsaved work with it. DHI starts its own binary under a private name (the
   way `editshim` does; not a subcommand), with an empty environment and an empty folder. The worker has
   no file, network, process or timer bindings: it can compute, log, and ask DHI for a tool call over a
   pipe. It stops itself at 256 MB and at 5 s of its own running time, and DHI kills it if it stops
   answering.
4. **DHI makes every call.** The worker names a tool; the host runs it through the same chain as a
   direct call: allowlist, capability scope, approval card with the real tool name, plugin hooks,
   secret redaction. Credentials never enter the worker. A script gets no permission a direct call lacks.
5. **Waiting for you is free.** The clock stops while a call, including its approval, is in flight.
6. **The result is fenced once.** Tool replies reach the script as plain data and leave as one
   `<untrusted_data>` block. The reply always lists the calls made and how each ended, so a script that
   fails half way is not run again blindly.
7. **`agents.mcp_tools = auto | direct | code`.** `auto` (default) uses code mode when the bridged
   schemas pass about 5,000 tokens; below that direct tools are simpler and cost little.

## Consequences
- The catalog costs about 500 tokens however many servers are connected, and a script can filter a large
  result before the model reads it.
- One dependency (goja and its regexp, source-map and text packages).
- A script's calls run one after another; `Promise.all` works but does not run them at once.
- If the worker cannot start, `mcp_execute` says so and names the setting. It never falls back to
  running the script inside DHI.
