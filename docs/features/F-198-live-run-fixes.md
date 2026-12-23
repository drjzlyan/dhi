# F-198 — What a real run with Claude and Codex broke

Status: done (session 75) · tasks, runtime, clirun, sandbox, bus, board · builds on F-013, F-086, F-117

## Problem
The first full coding task given to the real CLIs, in a demo workspace. Claude finished. Codex found:

1. **An endless loop.** One card was worked on from two threads: the hand-off in `#api` and a message in
   `#general`. `work_branch` moved the card to the calling thread. The other thread's next run then started in
   the workspace root, `git_commit` said "not a git repository", and it took the card back. Five full runs in
   five minutes and no commit, until it was stopped by hand.
2. **Stop did not work there.** `#general` said "1 queued ^x stop", and `ctrl+x` said "nothing is running here".
3. **Agents could not stop what they started.** The macOS sandbox had no signal rule, so every `kill` failed,
   even after an approval. A `go run .` server kept port 8080 after its run ended.
4. **`@Forge` reached another agent.** Mentions matched lowercase only, so the message went to the default agent.
5. **Codex's edits had no file name.** Current codex sends `changes: [{path}]`; DHI read `path`, twice per edit.

## Behaviour
- A card keeps every thread that works on it (`also_thread`). Each one runs in the card's worktree, lights the
  card, and is stopped when the card is reassigned. A hand-off (`BindThread`) still moves the card.
- `ctrl+x` also drops a turn that is waiting for a busy agent.
- A sandboxed command may signal processes in its own sandbox, and no others.
- When DHI stops a CLI, the processes still below it are stopped too, whatever their process group. A
  continuation tells the agent to check a command it had left running.
- Mentions ignore case, and "@sage." at the end of a sentence is `sage`. An @word that is no agent and not
  lowercase (`@Override`) still leaves the post to the default agent.
- One codex edit is one row with its paths. A failed edit says so.

## Not covered
- A server whose starting shell has exited (`cmd & echo $!`), or whose CLI ended by itself, can outlive the run.
- A codex turn whose model connection probably died while the Mac slept sat idle until `ctrl+x`. Cause not confirmed.
- Two threads in different channels are covered by tests; the live rerun used three threads in `#general`.
- Codex reports tokens only at the end of a run, so a run DHI stops is recorded as 0 tokens.
- A DHI from before this change reports a card with more than one thread as malformed (strict cards).
- `codex exec` writes `trust_level = "trusted"` for each new folder into the user's `~/.codex/config.toml`, so
  every repo DHI runs codex in stays trusted for the user's own codex too. A per-run `-c projects={…}` stops
  the write (checked on 0.167.0), but it would also overrule a folder the user marked untrusted, and a worktree
  is recorded under its main repo. Open.

## Acceptance
- [x] Two threads share one card's worktree and neither restarts (`TestTwoThreadsShareOneCardsWorktree`,
      `TestJoinThreadKeepsTheOthers`)
- [x] Stop reaches a queued turn (`TestStopReachesAQueuedTurn`)
- [x] `@Override` still reaches the default agent (`TestTargetsWithMentionLookalikes`)
- [x] A sandboxed child stops its own command and cannot signal one outside (`TestSeatbeltSignalsOnlyItsOwn`)
- [x] Stopping a CLI stops a server in another process group (`TestKillTreeReachesOtherProcessGroups`)
- [x] `TestMentionsIgnoreCaseAndFullStop`, `TestCodexFileChangeNamesThePath`
