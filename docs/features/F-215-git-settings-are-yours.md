# F-215 — Git settings are yours

Status: done (session 78) · sandbox, gitcore, dhitools · ADR-0056, ADR-0057 · builds on F-086, F-214

## Problem
- An agent could plant a git setting or hook. The next git command DHI or you ran outside the sandbox then ran
  the agent's program, with your rights and no approval card.
- DHI's file tools checked a path and then opened it by name. An agent could swap a folder for a link in between.

## Behaviour
- Agents cannot change a member's git settings or hooks, or swap its `.git` or a task worktree's.
- Normal git work goes on: branch, commit, push, fetch, rebase, merge.
- DHI's file tools walk to a file folder by folder and refuse a link on the way, also after an approval card waited.
- A link in a member, worktree or session that leads to DHI's own files is refused, because the card would show
  another name.

## Acceptance
- [x] Every way we know to plant or swap a member's settings fails in the real sandbox, on macOS and Linux
- [x] Commits in the checkout and in a task's worktree work in the same sandbox
- [x] A folder swapped in a tight loop, and while a card waits, never leaks or changes a file outside
- [x] DHI's git does not run a program planted through a submodule, `commondir` or a fake repo

## Known limits
- The editor's own tools check the path just before use, but the editor opens it by name.
- See ADR-0057 for what is not covered.
