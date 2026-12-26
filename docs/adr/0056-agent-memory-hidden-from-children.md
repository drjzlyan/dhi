# ADR-0056: Agents' memory and run logs are hidden from every wrapped child

Date: 2026-12-26 · Status: accepted · Extends: ADR-0035 (control files are read-only). F-214.

## Context

ADR-0035 stopped children writing `.dhi/`, but they could read all of it. An agent's own file tools could
open another agent's memory, open work and run logs. DHI's served `read` tool followed links, so a link
made in the workspace led it to any file you can read, outside the sandbox.

## Decision

1. `.dhi/memory/agents`, `.dhi/episodes` and `.dhi/agents/*/runs` can be neither read nor written by any
   wrapped child, the owner included. An agent gets its own memory through DHI's tools, which already know
   who is asking. One list for all children needs no per-agent rules in the runner, hooks or MCP servers.
2. Only paths git ignores are hidden. On Linux a hidden folder looks empty, so a tracked file would look deleted.
3. Seatbelt: a deny after the broad read rule, names still visible. Bubblewrap: an empty read-only mount.
4. DHI's served file, ideation, editor and language-server tools check the real path. It must lie in the
   workspace and not in a hidden folder. File tools then walk to it one folder at a time and refuse a link,
   because an agent can swap a folder after the check.
5. Every sandbox rule names both the path DHI was opened with and the real one. Seatbelt matches real paths,
   so on macOS agents could not write anything when DHI was opened through a link; bubblewrap binds the
   path as named, so covering only the real one would leave the other open.
6. A guard that cannot be built starts nothing, instead of running with less.

## Consequences

- With `security.sandbox = off` nothing is hidden from a child.
- Shared on purpose: channels, direct messages, tasks, knowledge, your preferences.
- Not covered: `.dhi/tmp/<agent>`, and a CLI's own session files (such as `~/.claude`), which agents on the
  same CLI share.
