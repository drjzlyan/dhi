# DHI — Architecture

DHI is one Go binary with a terminal interface (Bubble Tea). Agents are coding
CLIs you already have (Claude Code, Codex, opencode and others). DHI starts one
per turn, in a sandbox, and hands it DHI's own tools.

## Layers

```
cmd/dhi            entry point: builds the services and injects them
internal/tui       the interface; depends on service interfaces only
internal/agentkit  agents: who they are, what they know, how a turn runs
internal/*         services: git, workspace, tasks, review, sandbox, settings…
```

Services never import `tui`. Every package starts with a comment that says what
it is for; `go doc ./internal/<name>` prints it.

| Area | Start here |
|---|---|
| Interface shell, views | `internal/tui/app`, `internal/tui/surfaces` |
| Colours, spacing, glyphs | `internal/tui/theme` (the only place colours are made) |
| Reusable components | `internal/tui/kit` |
| Agent turns | `internal/agentkit/runtime`; one adapter per CLI in `clirun` |
| Roles, personas, skills | `internal/agentkit/library`, `behavior`, `skills` |
| Memory and recall | `internal/agentkit/memory`, `lessons`, `episode`, `recall` |
| Teams | `internal/agentkit/org`, `starter`, `teamgen` |
| DHI's tools for agents | `internal/agentkit/dhitools`, served by `internal/mcp` |
| Integrations | `internal/agentkit/install`, `mcpserver`, `mcpbridge` |
| Permissions | `internal/sandbox`, `internal/agentkit/scopes`, `tools` |
| Tasks, worktrees, review | `internal/tasks`, `worktrees`, `review`, `gitcore` |
| The user's environment and tools | `internal/hostenv`, `internal/hosttools` |

## An agent turn

1. A message on the bus names an agent (`bus`, `runtime`).
2. The prompt is built from its role, persona, instructions, memory and the
   thread. Text from anyone but the user is fenced as untrusted (`untrusted`).
3. DHI opens a tool endpoint on loopback for this turn only.
4. The CLI runs in the sandbox, in the task's worktree if it has one.
5. Its stream becomes the live view, the trace and the reply. A mutation outside
   the agent's scopes waits for an approval card.
6. For task work DHI runs the project's own checks and sends failures back.

## Where state lives

Everything about a workspace is in its `.dhi/` folder as plain TOML, JSON and
Markdown. User settings are in `<config>/dhi`. There is no server and no
telemetry; traces are exported only when you set `OTEL_EXPORTER_OTLP_*`.

## The interface

- A view implements `surfaces.Surface`. The shell owns the tab bar, global keys,
  overlays and the status line. Keys go to the shell first, then the view.
- Rendering depends only on state and size, never on the clock.
- Goldens in `testdata/goldens/` are the reference screens, and
  `internal/tui/layoutcontract` renders each view from 40 to 200 columns.

## Decisions

The reasons are in [`docs/adr/`](adr/), one short record each. The most useful
first: 0011 (no silent fallbacks), 0017 (tools served to agents), 0043 (standard
formats), 0044 (your system is read-only), 0046 (untrusted text).
