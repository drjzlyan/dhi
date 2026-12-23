# F-199 — Codex's config stays the user's; servers left running are named

Status: done (session 75) · clirun, runtime · builds on F-197, F-198 · ADR-0044, ADR-0047

## Problem
Open after F-198's live run:

1. `codex exec` saves `trust_level = "trusted"` for each new folder in the user's `config.toml`. The user's own
   codex would then load that repo's config without asking.
2. A server whose starting shell has exited belongs to init. DHI did not find it, and no later run may stop it,
   because each run is a sandbox of its own.

## Behaviour
- DHI trusts the run's folder for that run only (`-c projects={…}`), so codex saves nothing. If the user already
  chose a trust level for the folder or its main repo, DHI adds nothing and the choice stands.
- Each run carries a mark in its environment (`DHI_RUN_ID`), which everything it starts inherits.
- When DHI ends a run, it stops every process with that mark.
- When the CLI ends by itself, a server may be wanted. The thread says "still running after this run: go, api.
  To stop: kill 123 456". A run without a thread is cleaned up.
- macOS only: on Linux bubblewrap ends the whole run at once.

## Not a bug
The codex turn that sat idle in F-198 was stopped by hand under two minutes after the Mac woke. The stall
watchdog (`agents.stall_seconds`, 15 minutes) had not had its turn: its clock stands still while the Mac sleeps.

## Not covered
- macOS hides the environment of its own programs (`/bin/sleep`), so those are not found once detached.
- opencode 1.19.0 offers the user's own MCP servers to DHI's agents past the approval cards (seen live:
  three servers). Copilot was not checked for this. Cursor could not be: it was signed out.

## Acceptance
- [x] A run leaves the codex config byte for byte as it was, in a repo, a subfolder and a worktree
      (`TestCodexOffersOnlyDHIsServers`, real codex); the user's own choice stands
      (`TestCodexTrustsAFolderForTheRunOnly`)
- [x] `TestLeftoversFindsAndStopsADetachedProcess`, `TestLeftoversAreNamedInTheThread`
- [x] Live: codex with one card in `#api` and `#general` committed without a loop and its config did not change;
      claude left a server and the thread named it
