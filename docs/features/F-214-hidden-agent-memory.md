# F-214 — Agents cannot open each other's memory

Status: done (session 78) · sandbox, dhitools · ADR-0056 · builds on F-071, F-192, F-213

## Problem
- Any agent's file tools could open another agent's memory, open work and run logs in `.dhi`.
- DHI's file, ideation and editor tools followed links out of the workspace, past the sandbox.
- On macOS, agents could not write in the workspace when DHI was opened through a linked folder.

## Behaviour
- No agent CLI, command, test run, hook or local MCP server can read or write those files.
- An agent still recalls its own memory with DHI's tools.
- DHI's file tools refuse a path that leads outside the workspace, naming it. Links inside it work.
- Search and glob leave the hidden files out.

## Acceptance
- [x] Real sandbox: direct read, hard link, symlink, other letter case, move and grep all fail; with a
      granted folder and offline too
- [x] Git in the sandbox still commits only what changed
- [x] Links out of the workspace refused for read, list, glob, write, patch, ideation files and the
      editor tools
- [x] The live test passes on Linux (Docker)
- [ ] It runs in Linux CI instead of skipping (tick once the Ubuntu job has passed)

## Known limits
- Direct messages stay readable with `channel_read`; `.dhi/tmp/<agent>` stays shared.
- Agents on the same CLI share its own session files (such as `~/.claude`).
- Nothing is hidden when the sandbox is off.
- A link in a repo that points outside the workspace is refused even if you made it on purpose.
