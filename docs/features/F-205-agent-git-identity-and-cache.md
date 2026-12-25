# F-205 — Agents' git identity and tool caches in the sandbox

Status: done (session 76) · gitcore, runtime, cmd · builds on F-029, F-086, F-113, F-204

## Problem
- Under bubblewrap ~/.gitconfig is not in the sandbox, so an agent's own `git commit` failed with "Author identity
  unknown".
- DHI points a tool cache the user does not have (npm, Go modules) at `.dhi/cache` (F-113), but the guard over `.dhi/`
  kept that folder read-only. A tool that needed it failed. Seen live: opencode could not install its plugin package
  (`EROFS … mkdir .dhi/cache`), and that run had none of DHI's tools.

## Behaviour
- Under bubblewrap agents' git reads a config DHI writes, through `GIT_CONFIG_GLOBAL`: the user's name and email and
  nothing else. No credential helper, token or alias crosses.
- It is the global level, so a repo's own identity still wins. A member that gets another identity through the user's
  `includeIf` keeps it.
- The file is `.dhi/hooks/agent-gitconfig`: agents cannot write it and it stays out of version control. It is refreshed
  before each run. With no identity set there is no file, and git says so itself.
- Where the sandbox shows ~/.gitconfig (macOS) nothing changes.
- `.dhi/cache` is writable for agents, on both systems.

## Not covered
- Commit signing: keys and signing settings are not in the sandbox, so these commits are unsigned.
- Open: with opencode a move into a task's worktree still took about a minute longer in the Docker run, also with an
  8 second model delay. opencode waits before its first model request. A lock of the run DHI just stopped is in
  ~/.local/state/opencode/locks each time; that it causes the wait is likely, not proven. Asking opencode to end
  (SIGTERM, SIGINT) leaves the lock too. Once a run came up without DHI's tools after such a wait. Not checked on macOS.
- DHI's `git_commit` tool was not run live on Linux.

## Acceptance
- [x] Global, `includeIf` and repo identities, read back by git; no secrets (`TestWriteSandboxConfig`)
- [x] Only under bubblewrap (`TestSandboxGitConfigReachesOnlyBubblewrap`)
- [x] The cache is writable, control files are not (`TestGuardOpensTheToolCache`)
- [x] Live in Docker: commits by an agent's shell carry the right name and email in two repos; the file is read-only
