# ADR-0057: Agents cannot write a repo's git settings

Date: 2026-12-26 · Status: accepted · Extends: ADR-0035, ADR-0056. F-215.

## Context

Git runs programs its settings name: hooks, `core.fsmonitor`, diff and filter drivers. Agents could write
`.git/config` and `.git/hooks`, or swap `.git` for a file pointing at settings of their own. DHI, and you in
your terminal, run git outside the agents' sandbox, so the next `git status` ran the agent's program there.

## Decision

1. `.git/config`, `.git/config.worktree` and `.git/hooks` of every member, and of its submodules, are read-only
   to agents.
2. What decides which settings git reads is pinned: it cannot be changed, renamed or replaced. That is the
   member's folder and `.git`, each DHI worktree's folder and `.git` file, and its record in `.git/worktrees`.
   The list is made at each start of a child, so new worktrees are covered.
3. Seatbelt denies writes to those exact paths. Bubblewrap mounts each on itself, because a mount point cannot be
   renamed. A worktree is pinned only inside the folders agents may already write in.
4. DHI's own `status` and `diff` stay out of submodules, whose settings agents can write.
5. Agents get `branch.autoSetupMerge=false`: saving the upstream branch would need `.git/config`.

## Rejected

- Running all of DHI's git in the sandbox: signing, SSH keys and Git LFS need your home folder, and your own
  terminal would still be exposed.
- Overriding dangerous settings on each call: the list is open-ended.

## Consequences

- Committing, branching, pushing, fetching, rebasing and merging work as before. `git config`, `git remote add` and
  `git push -u` (the push itself works) fail for agents.
- Not covered: hook scripts kept in the repo itself (`core.hooksPath` such as `.husky`), which are project code like a
  test script; repos an agent makes itself; a worktree made while another agent is already running, until that
  agent's next start.
