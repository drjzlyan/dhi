# F-205 — Agents' git identity, tool caches, and opencode after a stopped run

Status: done (session 76) · gitcore, runtime, clirun, cmd · builds on F-029, F-086, F-113, F-204

## Problem
- Under bubblewrap ~/.gitconfig is not in the sandbox, so an agent's own `git commit` failed with "Author identity
  unknown".
- DHI points a tool cache the user does not have (npm, Go modules) at `.dhi/cache` (F-113), but the guard over `.dhi/`
  kept that folder read-only. A tool that needed it failed (opencode's plugin install, `EROFS … mkdir .dhi/cache`).
- DHI stops a run when its work moves into a task's worktree and continues in a fresh one. A stopped opencode leaves its
  `mcp-auth` lock behind. The next run waited 60 s for that lock and then started without any of DHI's tools: no
  commit, card or approval tools in the place where the code is written. Not specific to Linux.

## Behaviour
- Under bubblewrap agents' git reads a config DHI writes, through `GIT_CONFIG_GLOBAL`: the user's name and email and
  nothing else. No credential helper, token or alias crosses.
- It is the global level, so a repo's own identity still wins. A member that gets another identity through the user's
  `includeIf` keeps it.
- The file is `.dhi/hooks/agent-gitconfig`: agents cannot write it and it stays out of version control. It is refreshed
  before each run. With no identity set there is no file, and git says so itself.
- Where the sandbox shows ~/.gitconfig (macOS) nothing changes.
- `.dhi/cache` is writable for agents, on both systems.
- DHI's entry in opencode's per-run config says `oauth: false`. Its endpoint has no login, and without the lookup
  opencode does not take that lock.

## Not covered
- Commit signing: keys and signing settings are not in the sandbox, so these commits are unsigned.
- When a CLI starts without reaching DHI's endpoint, DHI does not notice, and the agent works without its tools. DHI owns
  the endpoint and could say so in the thread (open).
- opencode's plugin install has a lock of its own. A run stopped during the first install can still delay the next one.
- The opencode fix was measured on Linux with opencode 1.19.0 and a fake model, not on macOS.

## Acceptance
- [x] Global, `includeIf` and repo identities, read back by git; no secrets (`TestWriteSandboxConfig`)
- [x] Only under bubblewrap (`TestSandboxGitConfigReachesOnlyBubblewrap`)
- [x] The cache is writable, control files are not (`TestGuardOpensTheToolCache`)
- [x] Live in Docker: commits by an agent's shell and by DHI's `git_commit` carry the right name and email in two repos; the file is read-only
- [x] `oauth: false` in both places DHI names its server (`opencodemcp_test.go`)
- [x] Live, with the lock of a stopped run in place: 62.5 s and 0 of DHI's tools before, 2.6 s and all of them after
