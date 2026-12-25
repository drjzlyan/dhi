# F-202 — cursor-agent runs with DHI's MCP servers only, and leaves the repo's file alone

Status: done (session 75) · clirun, runtime · builds on F-028, F-197, F-199 · ADR-0011, ADR-0044

## Problem
- To give cursor-agent its tools, DHI wrote `.cursor/mcp.json` into the project and deleted it after the turn. A
  project that had its own file there lost it.
- cursor-agent loads servers from `~/.cursor/mcp.json`, the repo's file, and plugins of Cursor and Claude Code.
  DHI passed `--approve-mcps`, which loads all of them, switched off or not. Their tools skipped DHI's approvals.

## Behaviour
- Each run gets its own folder in DHI's cache (`dhi/run/…`), removed afterwards, as `CURSOR_DATA_DIR`. Nothing in
  the repo is approved there, and the servers of the user and of plugins are listed there as switched off.
- DHI's endpoint comes as a plugin folder (`--plugin-dir`). DHI writes nothing into the repo, so the approval
  card for a `.git/info/exclude` line is gone.
- If the user's `~/.cursor/mcp.json` cannot be read, the run does not start and the thread says why.
- cursor-agent's `worker-server`, which serves that folder, is stopped after the run.

## Notes
- The folder is not in the workspace: past 83 characters cursor-agent uses `/tmp/.cursor`, which the sandbox denies.
- cursor-agent files its state under the path it is given, so a workspace reached through a link is listed under
  both names. Linked plugin folders are followed.
- Chats stay in `~/.cursor/chats`, so `--resume` works across runs.
- An `/.cursor/mcp.json` line DHI added to a repo's `.git/info/exclude` earlier stays; remove it if you want git to
  see that file.

## Not covered
- cursor-agent's built-in tools, and plugins a team pushes that are not on disk before the run.
- A server in the user's own `~/.cursor/mcp.json` was not part of a live run: this account has none. The same list
  kept an approved repo server and a plugin's server off in live runs, and its code compares the plain name.
- Linux: not run live.

## Acceptance
- [x] A repo's `.cursor/mcp.json` is the same after a turn (`TestCursorRunLeavesTheReposMCPFileAlone`)
- [x] Real cursor-agent 2026.10.22 calls DHI's tool, never contacts the repo's servers (one named `dhi`), and
      continues the chat in a second run (`TestLiveCursorMCP`, costs tokens)
- [x] Live in DHI's sandbox: only DHI's server, where a Claude Code plugin's was offered before
- [x] The helper is stopped, what the agent started is still reported (`TestTheCLIsOwnHelperIsStopped`)
